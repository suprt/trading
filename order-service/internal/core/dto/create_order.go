package dto

import (
	"github.com/suprt/trading/order-service/internal/core/domain"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/genproto/googleapis/type/money"
)

type CreateOrderInput struct {
	CallerID       domain.UserID
	CallerRoles    []domain.Role
	MarketID       domain.MarketID
	Side           domain.OrderSide
	Type           domain.OrderType
	Price          *money.Money
	Quantity       *decimal.Decimal
	IdempotencyKey string
}

type CreateOrderOutput struct {
	Order *domain.Order
}
