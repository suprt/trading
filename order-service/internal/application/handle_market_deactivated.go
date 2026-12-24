package application

import (
	"context"
	"time"

	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	"github.com/suprt/trading/shared/events"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type HandleMarketDeactivatedUseCase struct {
	inbox  outbound.InboxRepository
	orders outbound.OrderRepository
	uow    outbound.UnitOfWork
}

func NewHandleMarketDeactivatedUseCase(
	inbox outbound.InboxRepository,
	orders outbound.OrderRepository,
	uow outbound.UnitOfWork,
) *HandleMarketDeactivatedUseCase {
	return &HandleMarketDeactivatedUseCase{inbox: inbox, orders: orders, uow: uow}
}

func (uc *HandleMarketDeactivatedUseCase) Handle(ctx context.Context, event events.MarketDeactivatedEvent) error {
	span := trace.SpanFromContext(ctx)

	return uc.uow.Do(ctx, func(ctx context.Context) error {
		inserted, err := uc.inbox.TryInsert(ctx, event.EventID, event.EventType)
		if err != nil {
			return err
		}
		if !inserted {
			span.SetAttributes(attribute.Bool("inbox.duplicate", true))
			return nil
		}

		cancelled, err := uc.orders.CancelByMarketID(ctx, domain.MarketID(event.MarketID), time.Now())
		if err != nil {
			return err
		}
		span.SetAttributes(
			attribute.Bool("inbox.duplicate", false),
			attribute.Int64("orders.cancelled", cancelled),
		)
		return nil
	})
}
