package rediscache

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	shareredis "github.com/suprt/trading/shared/redis"
	"github.com/suprt/trading/user-service/internal/core/domain"
)

type RolesVersionStore struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRolesVersionStore(client *redis.Client, ttl time.Duration) *RolesVersionStore {
	return &RolesVersionStore{client: client, ttl: ttl}
}

func (s *RolesVersionStore) Get(ctx context.Context, userID domain.UserID) (int64, bool, error) {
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

func (s *RolesVersionStore) Set(ctx context.Context, userID domain.UserID, rv int64) error {
	return s.client.Set(
		ctx,
		shareredis.RoleVersionKey(string(userID)),
		strconv.FormatInt(rv, 10),
		s.ttl,
	).Err()
}
