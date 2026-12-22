package cached

import (
	"context"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type MarketRepo struct {
	next     outbound.MarketRepository
	cache    outbound.MarketCache
	reporter outbound.ErrorReporter
}

func NewMarketRepo(next outbound.MarketRepository, cache outbound.MarketCache, reporter outbound.ErrorReporter) *MarketRepo {
	return &MarketRepo{next: next, cache: cache, reporter: reporter}
}

func (r *MarketRepo) List(ctx context.Context, roles []domain.Role, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error) {
	// Не кэшируем - пагинация и фильтры делают кэш бесполезным + инвалидация всего списка при любом изменении
	return r.next.List(ctx, roles, limit, afterCreatedAt, afterID)
}

func (r *MarketRepo) ListAll(ctx context.Context, includeDeleted, includeDisabled bool, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error) {
	return r.next.ListAll(ctx, includeDeleted, includeDisabled, limit, afterCreatedAt, afterID)
}
func (r *MarketRepo) GetByID(ctx context.Context, id domain.MarketID) (*domain.Market, error) {
	span := trace.SpanFromContext(ctx)

	locked, err := r.cache.IsLocked(ctx, id)
	if err != nil {
		span.SetAttributes(attribute.Bool("market_cache.lock_error", true))
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_is_locked", "market_id": string(id)})
		locked = true
	}
	if locked {
		span.SetAttributes(attribute.Bool("market_cache.locked", true))
		return r.next.GetByID(ctx, id)
	}

	cached, err := r.cache.GetByID(ctx, id)
	if err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_get_by_id", "market_id": string(id)})
	} else if cached != nil {
		span.SetAttributes(attribute.Bool("market_cache.hit", true))
		return cached, nil
	}
	span.SetAttributes(attribute.Bool("market_cache.hit", false))
	markets, err := r.next.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := r.cache.SetByID(ctx, markets); err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_set_by_id", "market_id": string(id)})
	}
	return markets, nil
}

func (r *MarketRepo) GetByName(ctx context.Context, name string) (*domain.Market, error) {
	return r.next.GetByName(ctx, name)
}

func (r *MarketRepo) Create(ctx context.Context, m *domain.Market) error {
	if err := r.next.Create(ctx, m); err != nil {
		return err
	}
	r.invalidate(ctx, m.ID)
	return nil
}

func (r *MarketRepo) UpdateDetails(ctx context.Context, m *domain.Market) error {
	if err := r.next.UpdateDetails(ctx, m); err != nil {
		return err
	}
	r.invalidate(ctx, m.ID)
	return nil
}

func (r *MarketRepo) UpdateRoles(ctx context.Context, m *domain.Market) error {
	if err := r.next.UpdateRoles(ctx, m); err != nil {
		return err
	}
	r.invalidate(ctx, m.ID)
	return nil
}

func (r *MarketRepo) SoftDelete(ctx context.Context, id domain.MarketID, deletedAt time.Time) error {
	if err := r.next.SoftDelete(ctx, id, deletedAt); err != nil {
		return err
	}
	r.invalidate(ctx, id)
	return nil
}

func (r *MarketRepo) invalidate(ctx context.Context, id domain.MarketID) {
	isLocked, err := r.cache.AcquireLock(ctx, id)
	if err != nil {
		r.reporter.Report(ctx, err, map[string]string{"op": "cache_acquire_lock", "market_id": string(id)})
	}

	defer func() {
		if isLocked {
			if err := r.cache.ReleaseLock(ctx, id); err != nil {
				r.reporter.Report(ctx, err, map[string]string{"op": "cache_release_lock", "market_id": string(id)})
			}
		}
	}()

	if err := r.cache.InvalidateByID(ctx, id); err != nil {
		r.reporter.Report(ctx, err, map[string]string{
			"op":        "cache_invalidate_by_id",
			"market_id": string(id),
		})
	}

}
