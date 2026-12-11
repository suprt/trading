package dto

import (
	"github.com/suprt/trading/order-service/internal/core/domain"
	sharedtypes "github.com/suprt/trading/shared/types"
)

type CreateOrderInput struct {
	CallerID       domain.UserID
	CallerRoles    []domain.Role
	MarketID       domain.MarketID
	Side           domain.OrderSide
	Type           domain.OrderType
	Price          sharedtypes.Money
	Quantity       sharedtypes.Decimal
	IdempotencyKey string
}

type CreateOrderOutput struct {
	Order *domain.Order
}
