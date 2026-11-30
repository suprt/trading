package application

import (
	"context"
	"slices"

	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
)

type GetOrderUseCase struct {
	orders outbound.OrderRepository
}

func NewGetOrderUseCase(orders outbound.OrderRepository) *GetOrderUseCase {
	return &GetOrderUseCase{orders: orders}
}

func (uc *GetOrderUseCase) GetOrder(ctx context.Context, in dto.GetOrderInput) (*dto.GetOrderOutput, error) {
	order, err := uc.orders.GetByID(ctx, in.OrderID)
	if err != nil {
		return nil, err
	}
	isAdmin := slices.Contains(in.CallerRoles, domain.RoleAdmin)
	if order.UserID != in.CallerID && !isAdmin {
		return nil, er.ErrForbidden
	}
	return &dto.GetOrderOutput{Order: order}, nil
}
