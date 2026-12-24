package config

import "time"

type Log struct {
	Level              string `env:"LOG_LEVEL" envDefault:"info"`
	Format             string `env:"LOG_FORMAT" envDefault:"console"`
	SamplingInitial    int    `env:"LOG_SAMPLING_INITIAL" envDefault:"100"`
	SamplingThereafter int    `env:"LOG_SAMPLING_THEREAFTER" envDefault:"100"`
}
type GRPC struct {
	Addr           string        `env:"GRPC_ADDR"`
	StopTimeout    time.Duration `env:"GRPC_STOP_TIMEOUT" envDefault:"15s"`
	StartTimeout   time.Duration `env:"GRPC_START_TIMEOUT" envDefault:"30s"`
	MaxRecvMsgSize int           `env:"GRPC_MAX_RECV_MSG_SIZE" envDefault:"1048576"`
	MaxSendMsgSize int           `env:"GRPC_MAX_SEND_MSG_SIZE" envDefault:"1048576"`
}
type Metrics struct {
	Enabled bool   `env:"METRICS_ENABLED" envDefault:"false"`
	Addr    string `env:"METRICS_ADDR" envDefault:":9090"`
}

type Redis struct {
	Addr         string        `env:"REDIS_ADDR" envDefault:"localhost:6379"`
	Username     string        `env:"REDIS_USER" envDefault:"redis_user"`
	Password     string        `env:"REDIS_PASSWORD"`
	DB           int           `env:"REDIS_DB" envDefault:"0"`
	PingTimeout  time.Duration `env:"REDIS_PING_TIMEOUT" envDefault:"5s"`
	PoolSize     int           `env:"REDIS_POOL_SIZE" envDefault:"25"`
	MinIdleConns int           `env:"REDIS_MIN_IDLE_CONNS" envDefault:"5"`
}

type JWTSecret struct {
	Secret string `env:"JWT_SECRET" envDefault:"dev-secret"`
}

type RateLimiterRule struct {
	Limit  int           `yaml:"limit"`
	Window time.Duration `yaml:"window"`
}

type RateLimiter struct {
	Default RateLimiterRule            `yaml:"default"`
	Methods map[string]RateLimiterRule `yaml:"methods"`
}

type CategoryLimits struct {
	PerIPRPM  int `yaml:"per_ip_rpm"`
	BudgetRPS int `yaml:"budget_rps"`
}

type CategoryRateLimiter struct {
	Premium CategoryLimits `yaml:"premium"`
	Basic   CategoryLimits `yaml:"basic"`
}

type Tracing struct {
	Enabled     bool    `env:"TRACING_ENABLED" envDefault:"false"`
	Endpoint    string  `env:"TRACING_ENDPOINT" envDefault:"otel-collector:4317"`
	ServiceName string  `env:"TRACING_SERVICE_NAME"`
	SampleRate  float64 `env:"TRACING_SAMPLE_RATE" envDefault:"1.0"`
}

type Kafka struct {
	Brokers []string `env:"KAFKA_BROKERS" envSeparator:"," envDefault:"localhost:9092"`
}
