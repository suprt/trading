package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type MarketCache struct {
	client  *redis.Client
	ttl     time.Duration
	lockTTL time.Duration
}

func NewMarketCache(client *redis.Client, ttl time.Duration, lockTTL time.Duration) *MarketCache {
	return &MarketCache{client: client, ttl: ttl, lockTTL: lockTTL}
}

func (c *MarketCache) GetByID(ctx context.Context, id domain.MarketID) (*domain.Market, error) {
	data, err := c.client.Get(ctx, "market:"+string(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m domain.Market
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (c *MarketCache) SetByID(ctx context.Context, m *domain.Market) error {
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, "market:"+string(m.ID), data, c.ttl).Err()
}

func (c *MarketCache) InvalidateByID(ctx context.Context, id domain.MarketID) error {
	return c.client.Del(ctx, "market:"+string(id)).Err()
}

func (c *MarketCache) AcquireLock(ctx context.Context, id domain.MarketID) (bool, error) {
	ok, err := c.client.SetNX(ctx, fmt.Sprintf("markets:%s:lock", id), "1", c.lockTTL).Result() //TODO: Lock конкретного маркета
	return ok, err
}

func (c *MarketCache) IsLocked(ctx context.Context, id domain.MarketID) (bool, error) {
	n, err := c.client.Exists(ctx, fmt.Sprintf("markets:%s:lock", id)).Result() //TODO: Lock конкретного маркета
	return n > 0, err
}

func (c *MarketCache) ReleaseLock(ctx context.Context, id domain.MarketID) error {
	return c.client.Del(ctx, fmt.Sprintf("markets:%s:lock", id)).Err() //TODO: Lock конкретного маркета
}
