package application

import (
	"context"
	"time"

	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	sharedtypes "github.com/suprt/trading/shared/types"
	"go.opentelemetry.io/otel/attribute"
)

type CreateOrderUseCase struct {
	orders    outbound.OrderRepository
	spots     outbound.SpotClient
	ids       outbound.IDGenerator
	idemStore outbound.IdempotencyStore
	reporter  outbound.ErrorReporter
	idemTTL   time.Duration
}
type CreateOrderCfg struct {
	IdemTTL time.Duration
}

func NewCreateOrderUseCase(
	orders outbound.OrderRepository,
	spots outbound.SpotClient,
	ids outbound.IDGenerator,
	idemStore outbound.IdempotencyStore,
	reporter outbound.ErrorReporter,
	cfg CreateOrderCfg,
) *CreateOrderUseCase {
	return &CreateOrderUseCase{
		orders:    orders,
		spots:     spots,
		ids:       ids,
		idemStore: idemStore,
		reporter:  reporter,
		idemTTL:   cfg.IdemTTL,
	}
}

func (uc *CreateOrderUseCase) CreateOrder(ctx context.Context, in dto.CreateOrderInput) (*dto.CreateOrderOutput, error) {
	ctx, span := appTracer.Start(ctx, "CreateOrderUseCase.CreateOrder")
	defer span.End()

	span.SetAttributes(
		attribute.String("market.id", string(in.MarketID)),
		attribute.String("order.side", string(in.Side)),
		attribute.String("order.type", string(in.Type)),
		attribute.Bool("idempotency.key_present", in.IdempotencyKey != ""),
	)

	if in.IdempotencyKey != "" {
		rec, err := uc.idemStore.Get(ctx, "create_order", in.IdempotencyKey)
		if err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_get", "key": in.IdempotencyKey})
		}
		if rec != nil && rec.Order != nil {
			span.SetAttributes(
				attribute.Bool("idempotency.hit", true),
				attribute.String("order.id", string(rec.Order.ID)),
			)
			return &dto.CreateOrderOutput{Order: rec.Order}, nil
		}
	}

	market, err := uc.spots.GetMarket(ctx, in.MarketID)
	if err != nil {
		return nil, err
	}

	status := domain.OrderStatusCreated
	if !market.AvailableFor(in.CallerRoles) {
		status = domain.OrderStatusRejected
	}

	price := sharedtypes.Money{}
	if in.Type == domain.OrderTypeLimit {
		price = in.Price
	}
	now := time.Now()
	id, err := uc.ids.New()
	if err != nil {
		return nil, err
	}
	order := &domain.Order{
		ID:        domain.OrderID(id),
		UserID:    in.CallerID,
		MarketID:  in.MarketID,
		Side:      in.Side,
		Type:      in.Type,
		Price:     price,
		Quantity:  in.Quantity,
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := uc.orders.Create(ctx, order); err != nil {
		return nil, err
	}

	if in.IdempotencyKey != "" {
		rec := &domain.IdempotencyRecord{Order: order}
		if err := uc.idemStore.Set(ctx, "create_order", in.IdempotencyKey, rec, uc.idemTTL); err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_set", "key": in.IdempotencyKey})
		}
	}
	span.SetAttributes(
		attribute.String("order.id", string(order.ID)),
		attribute.String("order.status", string(order.Status)),
	)
	return &dto.CreateOrderOutput{Order: order}, nil
}
