package application

import (
	"context"
	"slices"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type CreateMarketUseCase struct {
	markets   outbound.MarketRepository
	ids       outbound.IDGenerator
	idemStore outbound.IdempotencyStore
	reporter  outbound.ErrorReporter
	idemTTL   time.Duration
}

type CreateMarketConfig struct {
	IdempotencyTTL time.Duration
}

func NewCreateMarketUseCase(m outbound.MarketRepository, ids outbound.IDGenerator,
	idemStore outbound.IdempotencyStore, reporter outbound.ErrorReporter, cfg CreateMarketConfig) *CreateMarketUseCase {
	return &CreateMarketUseCase{markets: m, ids: ids, idemStore: idemStore, reporter: reporter, idemTTL: cfg.IdempotencyTTL}
}

const scopeCreateMarket = "create_market"

func (uc *CreateMarketUseCase) CreateMarket(ctx context.Context, in dto.CreateMarketInput) (*dto.CreateMarketOutput, error) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		attribute.Bool("idempotency.key_present", in.IdempotencyKey != ""),
		attribute.Bool("market.enabled", in.Enabled),
	)

	if in.IdempotencyKey != "" {
		rec, err := uc.idemStore.Get(ctx, scopeCreateMarket, in.IdempotencyKey)
		if err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_get", "key": in.IdempotencyKey})
		}
		if rec != nil && rec.Market != nil {
			span.SetAttributes(
				attribute.Bool("idempotency.hit", true),
				attribute.String("market.id", string(rec.Market.ID)),
			)
			return &dto.CreateMarketOutput{Market: rec.Market}, nil
		}
		span.SetAttributes(attribute.Bool("idempotency.hit", false))
	}

	if !slices.Contains(in.CallerRoles, domain.RoleAdmin) {
		return nil, er.ErrForbidden
	}

	now := time.Now()
	id, err := uc.ids.New()
	if err != nil {
		return nil, err
	}
	m := &domain.Market{
		ID:            domain.MarketID(id),
		Name:          in.Name,
		RequiredRoles: in.RequiredRoles,
		Enabled:       in.Enabled,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := uc.markets.Create(ctx, m); err != nil {
		return nil, err
	}
	span.SetAttributes(attribute.String("market.id", string(m.ID)))
	if in.IdempotencyKey != "" {
		rec := &domain.IdempotencyRecord{Market: m}
		if err := uc.idemStore.Set(ctx, scopeCreateMarket, in.IdempotencyKey, rec, uc.idemTTL); err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_set", "key": in.IdempotencyKey})
		}
	}
	return &dto.CreateMarketOutput{Market: m}, nil
}
