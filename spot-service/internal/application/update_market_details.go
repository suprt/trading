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

type UpdateMarketDetailsUseCase struct {
	markets outbound.MarketRepository
	outbox  outbound.OutboxRepository
	ids     outbound.IDGenerator
	uow     outbound.UnitOfWork
}

func NewUpdateMarketDetailsUseCase(
	m outbound.MarketRepository,
	outbox outbound.OutboxRepository,
	ids outbound.IDGenerator,
	uow outbound.UnitOfWork,
) *UpdateMarketDetailsUseCase {
	return &UpdateMarketDetailsUseCase{markets: m, outbox: outbox, ids: ids, uow: uow}
}

func (uc *UpdateMarketDetailsUseCase) UpdateMarketDetails(ctx context.Context,
	in dto.UpdateMarketDetailsInput) (*dto.UpdateMarketDetailsOutput, error) {

	if !slices.Contains(in.CallerRoles, domain.RoleAdmin) {
		return nil, er.ErrForbidden
	}
	var m *domain.Market
	err := uc.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		m, err = uc.markets.GetByID(ctx, in.ID)
		if err != nil {
			return err
		}
		if !m.IsActive() {
			return er.ErrMarketNotFound
		}

		wasEnabled := m.Enabled
		if in.Name != nil {
			m.Name = *in.Name
		}
		if in.Enabled != nil {
			m.Enabled = *in.Enabled
		}
		now := time.Now()
		m.UpdatedAt = now

		if err = uc.markets.UpdateDetails(ctx, m); err != nil {
			return err
		}

		if wasEnabled && !m.Enabled {
			event, err := buildMarketDeactivatedOutbox(ctx, uc.ids, m.ID, events.EventMarketDisabled, now)
			if err != nil {
				return err
			}
			return uc.outbox.Save(ctx, event)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &dto.UpdateMarketDetailsOutput{Market: m}, nil
}
