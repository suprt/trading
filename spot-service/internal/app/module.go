package app

import (
	"context"
	"log"
	"os"

	"buf.build/go/protovalidate"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"github.com/suprt/trading/shared/bootstrap"
	sharedconfig "github.com/suprt/trading/shared/config"
	"github.com/suprt/trading/shared/grpcServer"
	"github.com/suprt/trading/shared/logger"
	sharedtracing "github.com/suprt/trading/shared/tracing"
	"github.com/suprt/trading/shared/zaperror"
	"github.com/suprt/trading/spot-service/internal/adapters/outbound/cached"
	"github.com/suprt/trading/spot-service/internal/adapters/outbound/rediscache"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"

	spotv1 "github.com/suprt/trading/proto/spot/v1"
	userv1 "github.com/suprt/trading/proto/user/v1"
	"github.com/suprt/trading/shared/db"
	"github.com/suprt/trading/shared/idgen"
	sharedinters "github.com/suprt/trading/shared/interceptors"
	shareredis "github.com/suprt/trading/shared/redis"
	grpchand "github.com/suprt/trading/spot-service/internal/adapters/inbound/grpc"
	spotinters "github.com/suprt/trading/spot-service/internal/adapters/inbound/interceptors"
	spotjwt "github.com/suprt/trading/spot-service/internal/adapters/outbound/jwt"
	"github.com/suprt/trading/spot-service/internal/adapters/outbound/postgres"
	"github.com/suprt/trading/spot-service/internal/adapters/outbound/userclient"
	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/ports/inbound"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	spotconfig "github.com/suprt/trading/spot-service/internal/infrastructure/config"
	"github.com/suprt/trading/spot-service/internal/infrastructure/migrations"
)

var defaultAdminMethods = map[string]struct{}{
	"/spot.v1.SpotInstrumentService/CreateMarket":        {},
	"/spot.v1.SpotInstrumentService/UpdateMarketDetails": {},
	"/spot.v1.SpotInstrumentService/UpdateMarketRoles":   {},
	"/spot.v1.SpotInstrumentService/DeleteMarket":        {},
	"/spot.v1.SpotInstrumentService/ListAllMarkets":      {},
}

func Module(cfg spotconfig.Config) fx.Option {
	return fx.Module("spot",
		fx.Provide(func() spotconfig.Config { return cfg }),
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
		fx.Provide(func(r *zaperror.Reporter) db.ErrorReporter { return r }),

		// --- Postgres ---
		fx.Provide(
			func(cfg spotconfig.Config) db.Config {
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

		// --- Redis ---
		fx.Provide(
			func(cfg spotconfig.Config) shareredis.Config {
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
		fx.Provide(
			func(client *redis.Client, cfg spotconfig.Config) outbound.MarketCache {
				return rediscache.NewMarketCache(client, cfg.Cache.MarketsTTL, cfg.Cache.LockTTL)
			},
		),

		// --- Tracing ---
		fx.Invoke(func(lc fx.Lifecycle, cfg spotconfig.Config) error {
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
		fx.Invoke(func(lc fx.Lifecycle, cfg spotconfig.Config) {
			lc.Append(fx.Hook{
				OnStart: func(ctx context.Context) error {
					return migrations.Up(ctx, cfg.Postgres.DSN)
				},
			})
		}),

		// --- Client user-service ---
		fx.Provide(
			func(cfg spotconfig.Config) (userv1.UserServiceClient, error) {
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
			fx.Annotate(
				func(c userv1.UserServiceClient, cfg spotconfig.Config) outbound.UserClient {
					return userclient.NewUserClient(c, cfg.Internal.Secret)
				},
			),
		),

		// --- JWT ---
		fx.Provide(
			func(cfg spotconfig.Config) []byte {
				return []byte(cfg.JWT.Secret)
			},
			spotjwt.NewParser,
			fx.Annotate(spotjwt.NewParser, fx.As(new(outbound.TokenIssuer))),
		),

		// --- RateLimiter ---
		fx.Provide(
			func(cfg spotconfig.Config) sharedinters.RateLimiterConfig {
				methods := make(map[string]sharedconfig.RateLimiterRule, len(cfg.RateLimiter.Methods))
				for k, v := range cfg.RateLimiter.Methods {
					methods[k] = sharedconfig.RateLimiterRule{
						Limit:  v.Limit,
						Window: v.Window,
					}
				}
				return sharedinters.RateLimiterConfig{
					Default: sharedconfig.RateLimiterRule{
						Limit:  cfg.RateLimiter.Default.Limit,
						Window: cfg.RateLimiter.Default.Window,
					},
					Methods: methods,
				}
			},
		),
		// -- Validator
		fx.Provide(protovalidate.New),

		fx.Provide(func(cfg spotconfig.Config) map[string]struct{} {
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
				rlCfg sharedinters.RateLimiterConfig,
				errReporter outbound.ErrorReporter,
				validator protovalidate.Validator,
				adminCfg map[string]struct{},
			) []grpc.UnaryServerInterceptor {
				return []grpc.UnaryServerInterceptor{
					sharedinters.PanicRecovery(logger),
					sharedinters.XRequestID(),
					sharedinters.UnaryValidation(validator),
					sharedinters.Logger(logger),
					spotinters.UnaryAuth(tokens, cfg.Auth.Whitelist),
					spotinters.UnaryAdmin(userClient, adminCfg),
					sharedinters.UnaryRateLimiter(redisClient, rlCfg, errReporter),
				}
			},
		),

		//-- Outbound adapters --
		fx.Provide(
			postgres.NewMarketRepo,
			fx.Annotate(idgen.NewUUIDGen, fx.As(new(outbound.IDGenerator))),
			fx.Annotate(
				func(repo *postgres.MarketRepo, cache outbound.MarketCache, rep outbound.ErrorReporter) outbound.MarketRepository {
					return cached.NewMarketRepo(repo, cache, rep)
				},
			),
		),

		// --- Use cases ---
		fx.Provide(
			application.NewViewMarketsUseCase,
			application.NewGetMarketUseCase,
			application.NewCreateMarketUseCase,
			application.NewUpdateMarketDetailsUseCase,
			application.NewUpdateMarketRolesUseCase,
			application.NewDeleteMarketUseCase,
			application.NewListAllMarketsUseCase,
			application.NewService,
		),

		fx.Provide(fx.Annotate(func(s *application.Service) inbound.SpotService { return s })),

		fx.Provide(grpchand.New),
		fx.Invoke(registerGRPCHandlers),

		fx.Provide(application.NewSeed),
		fx.Invoke(RunSeeder),
	)
}

func registerGRPCHandlers(srv *grpc.Server, h *grpchand.Handler) {
	spotv1.RegisterSpotInstrumentServiceServer(srv, h)
	reflection.Register(srv)
}

func Start() {
	_ = godotenv.Load()

	yamlPath := os.Getenv("CONFIG_YAML_PATH")
	if yamlPath == "" {
		yamlPath = "config.yaml"
	}
	cfg, err := spotconfig.Load(yamlPath)
	if err != nil {
		log.Fatal(err)
	}

	zapLogger, err := logger.New(logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
	})
	if err != nil {
		log.Fatal(err)
	}
	sugar := zapLogger.Sugar()
	sugar.Infow("service starting",
		"name", "spot-service",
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
