package application

import (
	"context"
	"time"

	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/outbound"
	"google.golang.org/genproto/googleapis/type/money"
)

type CreateOrderUseCase struct {
	orders outbound.OrderRepository
	users  outbound.UserClient
	spots  outbound.SpotClient
	ids    outbound.IDGenerator
}

func NewCreateOrderUseCase(
	orders outbound.OrderRepository,
	users outbound.UserClient,
	spots outbound.SpotClient,
	ids outbound.IDGenerator,
) *CreateOrderUseCase {
	return &CreateOrderUseCase{
		orders: orders,
		users:  users,
		spots:  spots,
		ids:    ids,
	}
}

func (uc *CreateOrderUseCase) CreateOrder(ctx context.Context, in dto.CreateOrderInput) (*dto.CreateOrderOutput, error) {
	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, er.ErrUnauthenticated
	}

	market, err := uc.spots.GetMarket(ctx, in.MarketID)
	if err != nil {
		return nil, err
	}

	roles, _, err := uc.users.GetUserRoles(ctx, callerID)
	if err != nil {
		return nil, err
	}

	status := domain.OrderStatusCreated
	if !market.AvailableFor(roles) {
		status = domain.OrderStatusRejected
	}

	var price *money.Money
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
		UserID:    callerID,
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

	return &dto.CreateOrderOutput{Order: order}, nil
}
