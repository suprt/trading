package rediscache

import (
	"context"
	"errors"
	"strconv"

	"github.com/redis/go-redis/v9"
	"github.com/suprt/trading/order-service/internal/core/domain"
	shareredis "github.com/suprt/trading/shared/redis"
)

type RVStore struct {
	client *redis.Client
}

func NewRVStore(client *redis.Client) *RVStore {
	return &RVStore{client: client}
}

func (s *RVStore) Get(ctx context.Context, userID domain.UserID) (int64, bool, error) {
	val, err := s.client.Get(ctx, shareredis.RoleVersionKey(string(userID))).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}

	rv, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, false, err
	}
	return rv, true, nil
}
