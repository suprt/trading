package application

import (
	"context"
	"slices"
	"time"

	"github.com/suprt/trading/shared/events"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
)

type DeleteMarketUseCase struct {
	markets outbound.MarketRepository
	outbox  outbound.OutboxRepository
	ids     outbound.IDGenerator
	uow     outbound.UnitOfWork
}

func NewDeleteMarketUseCase(
	m outbound.MarketRepository,
	outbox outbound.OutboxRepository,
	ids outbound.IDGenerator,
	uow outbound.UnitOfWork,
) *DeleteMarketUseCase {
	return &DeleteMarketUseCase{markets: m, outbox: outbox, ids: ids, uow: uow}
}

func (uc *DeleteMarketUseCase) DeleteMarket(ctx context.Context, in dto.DeleteMarketInput) error {
	if !slices.Contains(in.CallerRoles, domain.RoleAdmin) {
		return er.ErrForbidden
	}

	return uc.uow.Do(ctx, func(ctx context.Context) error {
		now := time.Now()
		if err := uc.markets.SoftDelete(ctx, in.ID, now); err != nil {
			return err
		}
		event, err := buildMarketDeactivatedOutbox(ctx, uc.ids, in.ID, events.EventMarketDeleted, now)
		if err != nil {
			return err
		}
		return uc.outbox.Save(ctx, event)
	})
}
