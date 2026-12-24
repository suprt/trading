package app

import (
	"context"
	"log"
	"os"
	"sync"

	"buf.build/go/protovalidate"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	grpchand "github.com/suprt/trading/order-service/internal/adapters/inbound/grpc"
	orderinters "github.com/suprt/trading/order-service/internal/adapters/inbound/interceptors"
	orderkafka "github.com/suprt/trading/order-service/internal/adapters/inbound/kafka"
	orderjwt "github.com/suprt/trading/order-service/internal/adapters/outbound/jwt"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/postgres"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/rediscache"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/spotclient"
	"github.com/suprt/trading/order-service/internal/application"
	"github.com/suprt/trading/order-service/internal/core/ports/inbound"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	orderconfig "github.com/suprt/trading/order-service/internal/infrastructure/config"
	"github.com/suprt/trading/order-service/internal/infrastructure/migrations"
	orderv1 "github.com/suprt/trading/proto/order/v1"
	spotv1 "github.com/suprt/trading/proto/spot/v1"
	sharedconfig "github.com/suprt/trading/shared/config"
	"github.com/suprt/trading/shared/db"
	"github.com/suprt/trading/shared/events"
	"github.com/suprt/trading/shared/grpcServer"
	"github.com/suprt/trading/shared/idgen"
	sharedinters "github.com/suprt/trading/shared/interceptors"
	sharedkafka "github.com/suprt/trading/shared/kafka"
	"github.com/suprt/trading/shared/logger"
	shareredis "github.com/suprt/trading/shared/redis"
	sharedtracing "github.com/suprt/trading/shared/tracing"
	"github.com/suprt/trading/shared/zaperror"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

func Module(cfg orderconfig.Config) fx.Option {
	return fx.Module("order",
		fx.Provide(func() orderconfig.Config { return cfg }),
		// -- gRPC Server Config---
		fx.Provide(func() grpcServer.Addr {
			return grpcServer.Addr(cfg.GRPC.Addr)
		}),
		fx.Provide(func() grpcServer.MaxRecvMsgSize {
			return grpcServer.MaxRecvMsgSize(cfg.GRPC.MaxRecvMsgSize)
		}),
		fx.Provide(func() grpcServer.MaxSendMsgSize {
			return grpcServer.MaxSendMsgSize(cfg.GRPC.MaxSendMsgSize)
		}),
		// --- ErrorReporter ---
		fx.Provide(zaperror.NewReporter),
		fx.Provide(func(r *zaperror.Reporter) outbound.ErrorReporter { return r }),
		fx.Provide(func(r *zaperror.Reporter) sharedinters.ErrorReporter { return r }),
		fx.Provide(func(r *zaperror.Reporter) shareredis.ErrorReporter { return r }),
		fx.Provide(func(r *zaperror.Reporter) db.ErrorReporter { return r }),
		// --- Postgres ---
		fx.Provide(
			func(cfg orderconfig.Config) db.Config {
				return db.Config{
					DSN:             cfg.Postgres.DSN,
					MaxConns:        cfg.Postgres.MaxConns,
					MinConns:        cfg.Postgres.MinConns,
					MaxConnLifetime: cfg.Postgres.MaxConnLifetime,
					MaxConnIdleTime: cfg.Postgres.MaxConnIdleTime,
					ConnectTimeout:  cfg.Timeouts.PostgresConnect,
				}
			},
			db.NewPostgres,
			fx.Annotate(db.NewUoW, fx.As(new(outbound.UnitOfWork))),
		),

		// --- Redis (только для rate limiter) ---
		fx.Provide(
			func(cfg orderconfig.Config) shareredis.Config {
				return shareredis.Config{Redis: cfg.Redis}
			},
			shareredis.NewClient,
		),

		// --- Tracing ---
		fx.Invoke(func(lc fx.Lifecycle, cfg orderconfig.Config) error {
			ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeouts.TracingInit)
			defer cancel()

			shutdown, err := sharedtracing.Init(ctx, cfg.Tracing)
			if err != nil {
				return err
			}
			lc.Append(fx.Hook{
				OnStop: func(ctx context.Context) error {
					return shutdown(ctx)
				},
			})
			return nil
		}),
		// --- Миграции ---
		fx.Invoke(func(lc fx.Lifecycle, cfg orderconfig.Config) {
			lc.Append(fx.Hook{
				OnStart: func(ctx context.Context) error {
					return migrations.Up(ctx, cfg.Postgres.DSN)
				},
			})
		}),

		// --- Kafka ---
		fx.Provide(application.NewHandleMarketDeactivatedUseCase),
		fx.Provide(fx.Annotate(func(s *application.HandleMarketDeactivatedUseCase) inbound.MarketEventHandler { return s })),

		fx.Provide(
			func(lc fx.Lifecycle, cfg orderconfig.Config) (*kgo.Client, error) {
				cl, err := sharedkafka.NewConsumer(
					cfg.Kafka.Brokers,
					cfg.KafkaConsumer.MarketEventsGroup,
					events.TopicMarketEvents,
				)
				if err != nil {
					return nil, err
				}
				lc.Append(fx.Hook{
					OnStop: func(_ context.Context) error {
						cl.Close()
						return nil
					},
				})
				return cl, nil
			},
			fx.Annotate(postgres.NewInboxRepo, fx.As(new(outbound.InboxRepository))),
			func(cfg orderconfig.Config) orderkafka.MarketConsumerConfig {
				return orderkafka.MarketConsumerConfig{
					MaxRetries: cfg.KafkaConsumer.MaxRetries,
				}
			},
			orderkafka.NewMarketConsumer,
		),
		fx.Invoke(func(lc fx.Lifecycle, c *orderkafka.MarketConsumer) {
			ctx, cancel := context.WithCancel(context.Background())
			var wg sync.WaitGroup
			lc.Append(fx.Hook{
				OnStart: func(_ context.Context) error {
					wg.Add(1)
					go func() {
						defer wg.Done()
						c.Run(ctx)
					}()
					return nil
				},
				OnStop: func(_ context.Context) error {
					cancel()
					wg.Wait()
					return nil
				},
			})
		}),

		// --- JWT ---
		fx.Provide(
			func(cfg orderconfig.Config) []byte {
				return []byte(cfg.JWT.Secret)
			},
			orderjwt.NewParser,
			fx.Annotate(orderjwt.NewParser, fx.As(new(outbound.TokenIssuer))),
		),
		// AuthInfo
		fx.Provide(func() sharedinters.AuthInfo { return orderinters.NewAuthInfo() }),

		// --- RateLimiter config ---
		fx.Provide(func(cfg orderconfig.Config) sharedinters.CategoryRateLimiterConfig {
			return sharedinters.CategoryRateLimiterConfig{
				Premium: sharedconfig.CategoryLimits{
					PerIPRPM:  cfg.Premium.PerIPRPM,
					BudgetRPS: cfg.Premium.BudgetRPS,
				},
				Basic: sharedconfig.CategoryLimits{
					PerIPRPM:  cfg.Basic.PerIPRPM,
					BudgetRPS: cfg.Basic.BudgetRPS,
				},
			}
		}),
		// -- Validator
		fx.Provide(protovalidate.New),
		// --- RVStore ---
		fx.Provide(
			fx.Annotate(rediscache.NewRVStore, fx.As(new(outbound.RVStore))),
		),
		// --- Interceptors ---
		fx.Provide(

			func(
				logger *zap.Logger,
				tokens outbound.TokenIssuer,
				redisClient *redis.Client,
				rvStore outbound.RVStore,
				rlCfg sharedinters.CategoryRateLimiterConfig,
				errReporter outbound.ErrorReporter,
				validator protovalidate.Validator,
				authInfo sharedinters.AuthInfo,
			) []grpc.UnaryServerInterceptor {
				return []grpc.UnaryServerInterceptor{
					sharedinters.PanicRecovery(logger),
					sharedinters.XRequestID(),
					sharedinters.UnaryValidation(validator),
					sharedinters.Logger(logger),
					orderinters.UnaryAuth(tokens, rvStore, errReporter, cfg.Timeouts.RedisRVCheck),
					sharedinters.UnaryCategoryRateLimiter(redisClient, rlCfg, authInfo, errReporter),
				}
			},
		),

		// --- Outbound clients ---
		fx.Provide(
			func(cfg orderconfig.Config) (spotv1.SpotInstrumentServiceClient, error) {
				conn, err := grpc.NewClient(
					cfg.SpotService.Addr,
					grpc.WithTransportCredentials(insecure.NewCredentials()),
					grpc.WithStatsHandler(otelgrpc.NewClientHandler()),
					grpc.WithDefaultCallOptions(
						grpc.MaxCallRecvMsgSize(cfg.GRPC.MaxRecvMsgSize),
						grpc.MaxCallSendMsgSize(cfg.GRPC.MaxSendMsgSize),
					),
				)
				if err != nil {
					return nil, err
				}
				return spotv1.NewSpotInstrumentServiceClient(conn), nil
			},

			fx.Annotate(
				func(c spotv1.SpotInstrumentServiceClient) outbound.SpotClient {
					return spotclient.NewSpotClient(c)
				},
			),
		),
		//-- IdempotencyStore --
		fx.Provide(
			func(cfg orderconfig.Config) application.CreateOrderCfg {
				return application.CreateOrderCfg{
					IdemTTL: cfg.Idempotency.TTL,
				}
			},
		),
		fx.Provide(
			func(cfg orderconfig.Config) application.CancelOrderCfg {
				return application.CancelOrderCfg{
					IdemTTL: cfg.Idempotency.TTL,
				}
			},
		),

		// --- Outbound adapters ---
		fx.Provide(
			fx.Annotate(postgres.NewOrderRepo, fx.As(new(outbound.OrderRepository))),
			fx.Annotate(idgen.NewUUIDGen, fx.As(new(outbound.IDGenerator))),
			fx.Annotate(rediscache.NewIdempotencyStore, fx.As(new(outbound.IdempotencyStore))),
		),

		// --- Use cases ---
		fx.Provide(
			application.NewCreateOrderUseCase,
			application.NewGetOrderUseCase,
			application.NewCancelOrderUseCase,
			application.NewListOrdersUseCase,
			application.NewService,
		),

		fx.Provide(fx.Annotate(func(s *application.Service) inbound.OrderService { return s })),

		fx.Provide(grpchand.New),
		fx.Invoke(registerGRPCHandlers),
	)
}

func registerGRPCHandlers(srv *grpc.Server, h *grpchand.Handler) {
	orderv1.RegisterOrderServiceServer(srv, h)
	reflection.Register(srv)
}

func Start() {
	_ = godotenv.Load()

	yamlPath := os.Getenv("CONFIG_YAML_PATH")
	if yamlPath == "" {
		yamlPath = "config.yaml"
	}
	cfg, err := orderconfig.Load(yamlPath)
	if err != nil {
		log.Fatal(err)
	}

	zapLogger, err := logger.New(logger.Config{
		Level:              cfg.Log.Level,
		Format:             cfg.Log.Format,
		SamplingInitial:    cfg.Log.SamplingInitial,
		SamplingThereafter: cfg.Log.SamplingThereafter,
	})
	if err != nil {
		log.Fatal(err)
	}
	sugar := zapLogger.Sugar()
	sugar.Infow("service starting",
		"name", "order-service",
		"addr", cfg.GRPC.Addr,
		"log_level", cfg.Log.Level,
		"log_format", cfg.Log.Format,
	)
	fx.New(
		fx.Provide(func() *zap.Logger {
			return zapLogger
		}),
		fx.StartTimeout(cfg.GRPC.StartTimeout),
		fx.StopTimeout(cfg.GRPC.StopTimeout),
		fx.Provide(grpcServer.New),
		Module(*cfg),
	).Run()
	sugar.Info("service stopped")
}
