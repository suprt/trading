package config

import (
	"time"

	sharedconfig "github.com/suprt/trading/shared/config"
)

type Postgres struct {
	DSN             string        `env:"POSTGRES_DSN,required"`
	MaxConns        int32         `env:"POSTGRES_MAX_CONNS" envDefault:"25"`
	MinConns        int32         `env:"POSTGRES_MIN_CONNS" envDefault:"5"`
	MaxConnLifetime time.Duration `env:"POSTGRES_MAX_CONN_LIFETIME" envDefault:"5m"`
	MaxConnIdleTime time.Duration `env:"POSTGRES_MAX_CONN_IDLE_TIME" envDefault:"1m"`
}

type JWT struct {
	Secret string `env:"JWT_SECRET" envDefault:"dev-secret"`
}

type Internal struct {
	Secret string `env:"INTERNAL_SECRET" envDefault:"dev-internal-secret"`
}

type UserService struct {
	Addr string `env:"USER_SERVICE_ADDR" envDefault:"localhost:50051"`
}

type SpotService struct {
	Addr string `env:"SPOT_SERVICE_ADDR" envDefault:"localhost:50052"`
}

type Timeouts struct {
	PostgresConnect time.Duration `env:"TIMEOUT_POSTGRES_CONNECT" envDefault:"10s"`
	TracingInit     time.Duration `env:"TIMEOUT_TRACING_INIT" envDefault:"10s"`
	RedisRVCheck    time.Duration `env:"TIMEOUT_REDIS_RV_CHECK" envDefault:"500ms"`
}

type Idempotency struct {
	TTL time.Duration `env:"Idempotency_TTL" envDefault:"1h"`
}

type KafkaConsumer struct {
	MarketEventsGroup string `env:"KAFKA_MARKET_EVENTS_GROUP" envDefault:"order-service.market-events"`
	MaxRetries        int    `env:"KAFKA_MAX_RETRIES"         envDefault:"3"`
}
type Config struct {
	sharedconfig.Log
	sharedconfig.Redis
	sharedconfig.GRPC
	sharedconfig.Kafka
	Postgres                         Postgres
	JWT                              JWT
	Internal                         Internal
	UserService                      UserService
	SpotService                      SpotService
	Timeouts                         Timeouts
	Idempotency                      Idempotency
	KafkaConsumer                    KafkaConsumer
	sharedconfig.CategoryRateLimiter `yaml:"rate_limiter"`
	sharedconfig.Tracing
}

func Load(yamlPath string) (*Config, error) {
	return sharedconfig.Load[Config](yamlPath)
}
