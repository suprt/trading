package redis

import (
	"context"
	"errors"
	"fmt"

	"github.com/redis/go-redis/extra/redisotel/v9"
	"github.com/redis/go-redis/v9"
	"github.com/suprt/trading/shared/config"
)

type Config struct {
	config.Redis
}
type ErrorReporter interface {
	Report(ctx context.Context, err error, attrs map[string]string)
}

var ErrClientUnavailable = errors.New("redis client unavailable")

func NewClient(cfg Config, reporter ErrorReporter) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         cfg.Addr,
		Username:     cfg.Username,
		Password:     cfg.Password,
		DB:           cfg.DB,
		PoolSize:     cfg.PoolSize,
		MinIdleConns: cfg.MinIdleConns,
	})

	if err := redisotel.InstrumentTracing(client, redisotel.WithDBStatement(false)); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.PingTimeout)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {

		reporter.Report(ctx, fmt.Errorf("%w: %v", ErrClientUnavailable, err), map[string]string{
			"op": "redis_newClient_ping",
		})
	}

	return client, nil
}

func RoleVersionKey(userID string) string {
	return fmt.Sprintf("user:rv:%s", userID)
}
