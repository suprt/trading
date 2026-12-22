package application

import (
	"context"
	"slices"
	"time"

	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type CancelOrderUseCase struct {
	orders    outbound.OrderRepository
	idemStore outbound.IdempotencyStore
	reporter  outbound.ErrorReporter
	idemTTL   time.Duration
}
type CancelOrderCfg struct {
	IdemTTL time.Duration
}

func NewCancelOrderUseCase(orders outbound.OrderRepository, idemStore outbound.IdempotencyStore,
	reporter outbound.ErrorReporter,
	cfg CancelOrderCfg) *CancelOrderUseCase {
	return &CancelOrderUseCase{orders: orders, idemStore: idemStore, reporter: reporter, idemTTL: cfg.IdemTTL}
}

func (uc *CancelOrderUseCase) CancelOrder(ctx context.Context, in dto.CancelOrderInput) (*dto.CancelOrderOutput, error) {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		attribute.String("order.id", string(in.OrderID)),
		attribute.Bool("idempotency.key_present", in.IdempotencyKey != ""),
	)

	if in.IdempotencyKey != "" {
		rec, err := uc.idemStore.Get(ctx, "cancel_order", in.IdempotencyKey)
		if err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_get", "key": in.IdempotencyKey})
		}
		if rec != nil && rec.Order != nil {
			span.SetAttributes(attribute.Bool("idempotency.hit", true))
			return &dto.CancelOrderOutput{Order: rec.Order}, nil
		}
		span.SetAttributes(attribute.Bool("idempotency.hit", false))
	}

	isAdmin := slices.Contains(in.CallerRoles, domain.RoleAdmin)
	span.SetAttributes(attribute.Bool("cancel.by_admin", isAdmin))
	var userID *domain.UserID
	if !isAdmin {
		userID = &in.CallerID
	}

	order, updated, err := uc.orders.Cancel(ctx, in.OrderID, userID, time.Now())
	if err != nil {
		return nil, err
	}
	if !updated {
		order, err := uc.orders.GetByID(ctx, in.OrderID)
		if err != nil {
			return nil, err
		}
		if !isAdmin && order.UserID != in.CallerID {
			return nil, er.ErrForbidden
		}
		return nil, er.ErrOrderNotCancellable
	}

	if in.IdempotencyKey != "" {
		rec := &domain.IdempotencyRecord{Order: order}
		if err := uc.idemStore.Set(ctx, "cancel_order", in.IdempotencyKey, rec, uc.idemTTL); err != nil {
			uc.reporter.Report(ctx, err, map[string]string{"op": "idempotency_set", "key": in.IdempotencyKey})
		}
	}
	return &dto.CancelOrderOutput{Order: order}, nil
}
