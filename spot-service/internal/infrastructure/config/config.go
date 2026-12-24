package config

import (
	"time"

	sharedconfig "github.com/suprt/trading/shared/config"
)

type Config struct {
	sharedconfig.Log
	sharedconfig.Redis
	sharedconfig.Tracing
	sharedconfig.Kafka

	UserService UserService
	Internal    Internal
	JWT         JWT
	sharedconfig.GRPC
	Postgres                 Postgres
	Cache                    Cache
	Timeouts                 Timeouts
	Idempotency              Idempotency
	sharedconfig.RateLimiter `yaml:"rate_limiter"`
	Auth                     Auth `yaml:"auth"`
	Seed                     Seed `yaml:"seed"`
	Outbox                   Outbox
}

type Timeouts struct {
	PostgresConnect time.Duration `env:"TIMEOUT_POSTGRES_CONNECT" envDefault:"10s"`
	TracingInit     time.Duration `env:"TIMEOUT_TRACING_INIT" envDefault:"10s"`
	RedisRVCheck    time.Duration `env:"TIMEOUT_REDIS_RV_CHECK" envDefault:"500ms"`
}
type UserService struct {
	Addr string `env:"USER_SERVICE_ADDR" envDefault:"user-service:50051"`
}
type Idempotency struct {
	TTL time.Duration `env:"Idempotency_TTL" envDefault:"1h"`
}

type Internal struct {
	Secret string `env:"INTERNAL_SECRET" envDefault:"dev-internal-secret"`
}

type Postgres struct {
	DSN             string        `env:"POSTGRES_DSN,required"`
	MaxConns        int32         `env:"POSTGRES_MAX_CONNS" envDefault:"25"`
	MinConns        int32         `env:"POSTGRES_MIN_CONNS" envDefault:"5"`
	MaxConnLifetime time.Duration `env:"POSTGRES_MAX_CONN_LIFETIME" envDefault:"5m"`
	MaxConnIdleTime time.Duration `env:"POSTGRES_MAX_CONN_IDLE_TIME" envDefault:"1m"`
}

type Cache struct {
	MarketsTTL time.Duration `env:"CACHE_MARKETS_TTL" envDefault:"24h"`
	LockTTL    time.Duration `env:"CACHE_LOCK_TTL" envDefault:"5s"`
}

type Auth struct {
	Whitelist map[string]struct{}
}

type SeedMarket struct {
	Name          string   `yaml:"name"`
	RequiredRoles []string `yaml:"required_roles"`
	Enabled       bool     `yaml:"enabled"`
}

type Seed struct {
	Enabled bool         `yaml:"enabled"`
	Markets []SeedMarket `yaml:"markets"`
}

type JWT struct {
	Secret string `env:"JWT_SECRET,required"`
}

func Load(yamlPath string) (*Config, error) {
	return sharedconfig.Load[Config](yamlPath)
}

type Outbox struct {
	PollInterval time.Duration `env:"OUTBOX_POLL_INTERVAL" envDefault:"1s"`
	BatchSize    int           `env:"OUTBOX_BATCH_SIZE"    envDefault:"50"`
	MaxAttempts  int           `env:"OUTBOX_MAX_ATTEMPTS"  envDefault:"5"`
}
