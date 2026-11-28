package rediscache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/suprt/trading/user-service/internal/core/domain"
	er "github.com/suprt/trading/user-service/internal/core/errors"
)

type UserCacheConfig struct {
	UserTTL         time.Duration
	UserNotFoundTTL time.Duration
}

type UserCache struct {
	client          *redis.Client
	userTTL         time.Duration
	userNotFoundTTL time.Duration
}

func NewUserCache(client *redis.Client, cfg UserCacheConfig) *UserCache {
	return &UserCache{
		client:          client,
		userTTL:         cfg.UserTTL,
		userNotFoundTTL: cfg.UserNotFoundTTL,
	}
}

func (c *UserCache) Get(ctx context.Context, id domain.UserID) (*domain.User, error) {
	exists, err := c.client.Exists(ctx, notFoundKey(id)).Result()
	if err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, er.ErrUserNotFound
	} //TODO: убрать exists

	data, err := c.client.Get(ctx, userKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, er.ErrCacheMiss
	}
	if err != nil {
		return nil, err
	}

	var user domain.User
	if err := json.Unmarshal(data, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

func (c *UserCache) Set(ctx context.Context, u *domain.User) error {

	data, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, userKey(u.ID), data, c.userTTL).Err()
}

func (c *UserCache) SetNotFound(ctx context.Context, id domain.UserID) error {
	return c.client.Set(ctx, notFoundKey(id), "1", c.userNotFoundTTL).Err()
}

func (c *UserCache) Delete(ctx context.Context, id domain.UserID) error {
	return c.client.Del(ctx, userKey(id)).Err()
}
func (c *UserCache) DeleteNotFound(ctx context.Context, id domain.UserID) error {
	return c.client.Del(ctx, notFoundKey(id)).Err()
}

func (c *UserCache) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	data, err := c.client.Get(ctx, emailKey(email)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, er.ErrCacheMiss
	}
	if err != nil {
		return nil, err
	}

	id := domain.UserID(data)
	return c.Get(ctx, id)
}

func (c *UserCache) SetByEmail(ctx context.Context, u *domain.User) error {
	if err := c.client.Set(ctx, emailKey(u.Email), string(u.ID), c.userTTL).Err(); err!=nil{
		return err
	}

	userSetKet := userKeysSetKey(u.ID)
	if err := c.client.SAdd(ctx, userSetKet, emailKey(u.Email)).Err(); err != nil {
		return err
	}

	return c.client.Expire(ctx, userSetKet, c.userTTL).Err()
}

func (c *UserCache) DeleteByEmail(ctx context.Context, email string) error {
	return c.client.Del(ctx, emailKey(email)).Err()
}

func (c *UserCache) DeleteAllUsersKeys(ctx context.Context, id domain.UserID) error {
	userSetKey := userKeysSetKey(id)

	keys, err := c.client.SMembers(ctx, userSetKey).Result()
	if err != nil {
		return err
	}

	keys = append(keys, userKey(id))

	if len(keys) > 0 {
		if err := c.client.Del(ctx, keys...).Err(); err != nil {
			return err
		}
	}
	return c.client.Del(ctx, userSetKey).Err()
}

func userKey(id domain.UserID) string     { return fmt.Sprintf("user:%s", string(id)) }
func notFoundKey(id domain.UserID) string { return fmt.Sprintf("user:%s:missing", string(id)) }
func emailKey(email string) string        { return fmt.Sprintf("user:%s:email", email) }
func userKeysSetKey(id domain.UserID) string { return fmt.Sprintf("user:%s:keys", string(id)) }