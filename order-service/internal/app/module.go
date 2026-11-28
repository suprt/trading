package app

import (
	"context"
	"log"
	"os"

	"buf.build/go/protovalidate"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	grpchand "github.com/suprt/trading/order-service/internal/adapters/inbound/grpc"
	orderinters "github.com/suprt/trading/order-service/internal/adapters/inbound/interceptors"
	orderjwt "github.com/suprt/trading/order-service/internal/adapters/outbound/jwt"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/postgres"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/spotclient"
	"github.com/suprt/trading/order-service/internal/adapters/outbound/userclient"
	"github.com/suprt/trading/order-service/internal/application"
	"github.com/suprt/trading/order-service/internal/core/ports/inbound"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	orderconfig "github.com/suprt/trading/order-service/internal/infrastructure/config"
	"github.com/suprt/trading/order-service/internal/infrastructure/migrations"
	orderv1 "github.com/suprt/trading/proto/order/v1"
	spotv1 "github.com/suprt/trading/proto/spot/v1"
	userv1 "github.com/suprt/trading/proto/user/v1"
	"github.com/suprt/trading/shared/bootstrap"
	sharedconfig "github.com/suprt/trading/shared/config"
	"github.com/suprt/trading/shared/db"
	"github.com/suprt/trading/shared/grpcServer"
	"github.com/suprt/trading/shared/idgen"
	sharedinters "github.com/suprt/trading/shared/interceptors"
	"github.com/suprt/trading/shared/logger"
	shareredis "github.com/suprt/trading/shared/redis"
	sharedtracing "github.com/suprt/trading/shared/tracing"
	"github.com/suprt/trading/shared/zaperror"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

var defaultAdminMethods = map[string]struct{}{
	"/order.v1.OrderService/CreateOrder":    {},
	"/order.v1.OrderService/GetOrder":       {},
	"/order.v1.OrderService/GetOrderStatus": {},
	"/order.v1.OrderService/CancelOrder":    {},
	"/order.v1.OrderService/ListOrders":     {},
}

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
		fx.Provide(grpcServer.New),
		// --- ErrorReporter ---
		fx.Provide(zaperror.NewReporter),
		fx.Provide(func(r *zaperror.Reporter) outbound.ErrorReporter { return r }),
		fx.Provide(func(r *zaperror.Reporter) sharedinters.ErrorReporter { return r }),
		fx.Provide(func(r *zaperror.Reporter) shareredis.ErrorReporter { return r }),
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
				return shareredis.Config{
					Addr:        cfg.Redis.Addr,
					Username:    cfg.Redis.Username,
					Password:    cfg.Redis.Password,
					DB:          cfg.Redis.DB,
					PingTimeout: cfg.Redis.PingTimeout,
				}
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

		fx.Provide(func(cfg orderconfig.Config) map[string]struct{} {
			if len(cfg.Admin.Methods) == 0 {
				return defaultAdminMethods
			}
			return cfg.Admin.Methods
		}),
		// --- Interceptors ---
		fx.Provide(

			func(
				logger *zap.Logger,
				tokens outbound.TokenIssuer,
				redisClient *redis.Client,
				userClient outbound.UserClient,
				rlCfg sharedinters.CategoryRateLimiterConfig,
				errReporter outbound.ErrorReporter,
				validator protovalidate.Validator,
				adminCfg map[string]struct{},
				authInfo sharedinters.AuthInfo,
			) []grpc.UnaryServerInterceptor {
				return []grpc.UnaryServerInterceptor{
					sharedinters.PanicRecovery(logger),
					sharedinters.XRequestID(),
					sharedinters.UnaryValidation(validator),
					sharedinters.Logger(logger),
					orderinters.UnaryAuth(tokens),
					orderinters.UnaryAdmin(userClient, adminCfg),
					sharedinters.UnaryCategoryRateLimiter(redisClient, rlCfg, authInfo, errReporter),
				}
			},
		),

		// --- Outbound clients ---
		fx.Provide(
			func(cfg orderconfig.Config) (userv1.UserServiceClient, error) {
				conn, err := grpc.NewClient(
					cfg.UserService.Addr,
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
				return userv1.NewUserServiceClient(conn), nil
			},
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
				func(c userv1.UserServiceClient, cfg orderconfig.Config) outbound.UserClient {
					return userclient.NewUserClient(c, cfg.Internal.Secret)
				},
			),
			fx.Annotate(
				func(c spotv1.SpotInstrumentServiceClient) outbound.SpotClient {
					return spotclient.NewSpotClient(c)
				},
			),
		),

		// --- Outbound adapters ---
		fx.Provide(
			fx.Annotate(postgres.NewOrderRepo, fx.As(new(outbound.OrderRepository))),
			fx.Annotate(idgen.NewUUIDGen, fx.As(new(outbound.IDGenerator))),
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
	bootstrap.NewApp(
		fx.Provide(func() *zap.Logger {
			return zapLogger
		}),
		fx.StartTimeout(cfg.GRPC.StartTimeout),
		fx.StopTimeout(cfg.GRPC.StopTimeout),
		Module(*cfg),
	).Run()
	sugar.Info("service stopped")
}
