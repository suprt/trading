package cached

import (
	"context"
	"errors"
	"time"

	"github.com/suprt/trading/user-service/internal/core/domain"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type UserRepo struct {
	next     outbound.UserRepository
	cache    outbound.UserCache
	reporter outbound.ErrorReporter
}

func NewUserRepo(next outbound.UserRepository, cache outbound.UserCache,
	reporter outbound.ErrorReporter) *UserRepo {
	return &UserRepo{
		next:     next,
		cache:    cache,
		reporter: reporter,
	}
}

func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	if err := r.next.Create(ctx, u); err != nil {
		return err
	}
	if err := r.cache.DeleteNotFound(ctx, u.ID); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_delete_not_found", "user_id": string(u.ID)})
	}
	return nil
}

func (r *UserRepo) UpdateProfile(ctx context.Context, u *domain.User) error {
	if err := r.next.UpdateProfile(ctx, u); err != nil {
		return err
	}

	// При апдейте инвалидируем всё связанное с юзером
	if err := r.cache.DeleteAllUsersKeys(ctx, u.ID); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_delete_all_keys", "user_id": string(u.ID)})
	}
	return nil
}
func (r *UserRepo) UpdateRoles(ctx context.Context, u *domain.User) error {
	if err := r.next.UpdateRoles(ctx, u); err != nil {
		return err
	}
	if err := r.cache.Delete(ctx, u.ID); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_delete", "user_id": string(u.ID)})
	}
	return nil
}
func (r *UserRepo) GetByID(ctx context.Context, id domain.UserID) (*domain.User, error) {
	span := trace.SpanFromContext(ctx)

	u, err := r.cache.Get(ctx, id)
	if err == nil {
		span.SetAttributes(attribute.Bool("user_cache.hit", true))
		return u, nil
	}
	if errors.Is(err, er.ErrUserNotFound) {
		span.SetAttributes(
			attribute.Bool("user_cache.hit", true),
			attribute.Bool("user_cache.negative_hit", true),
		)
		return nil, err
	}
	span.SetAttributes(attribute.Bool("user_cache.hit", false))
	if !errors.Is(err, er.ErrCacheMiss) {
		span.SetAttributes(attribute.Bool("user_cache.error", true))
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_get", "user_id": string(id)})
	}

	u, err = r.next.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, er.ErrUserNotFound) {
			if err := r.cache.SetNotFound(ctx, id); err != nil {
				r.reporter.Report(ctx, err, map[string]string{"op": "cache_set_not_found", "user_id": string(id)})
			}
		}
		return nil, err
	}

	if err := r.cache.Set(ctx, u); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_set", "user_id": string(id)})
	}
	return u, nil
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	span := trace.SpanFromContext(ctx)

	u, err := r.cache.GetByEmail(ctx, email)
	if err == nil {
		span.SetAttributes(attribute.Bool("user_email_cache.hit", true))
		return u, nil
	}
	span.SetAttributes(attribute.Bool("user_email_cache.hit", false))
	if !errors.Is(err, er.ErrCacheMiss) {
		span.SetAttributes(attribute.Bool("user_email_cache.error", true))
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_get_by_email", "email": email})
	}

	u, err = r.next.GetByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if err := r.cache.Set(ctx, u); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_set", "user_id": string(u.ID)})
	}
	if err := r.cache.SetByEmail(ctx, u); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_set_by_email", "user_id": string(u.ID), "email": email})
	}
	return u, nil
}

func (r *UserRepo) List(ctx context.Context, limit int, afterCreatedAt time.Time, afterID domain.UserID) ([]*domain.User, error) {
	// Не кэшируем - пагинация и фильтры делают кэш бесполезным + инвалидация всего списка при любом изменении
	return r.next.List(ctx, limit, afterCreatedAt, afterID)
}
