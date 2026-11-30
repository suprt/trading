package application

import (
	"context"
	"slices"
	"time"

	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
)

type CancelOrderUseCase struct {
	orders outbound.OrderRepository
}

func NewCancelOrderUseCase(orders outbound.OrderRepository) *CancelOrderUseCase {
	return &CancelOrderUseCase{orders: orders}
}

func (uc *CancelOrderUseCase) CancelOrder(ctx context.Context, in dto.CancelOrderInput) (*dto.CancelOrderOutput, error) {
	isAdmin := slices.Contains(in.CallerRoles, domain.RoleAdmin)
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
	return &dto.CancelOrderOutput{Order: order}, nil
}
