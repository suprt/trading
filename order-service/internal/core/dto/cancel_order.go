package dto

import "github.com/suprt/trading/order-service/internal/core/domain"

type CancelOrderInput struct {
	CallerID       domain.UserID
	CallerRoles    []domain.Role
	OrderID        domain.OrderID
	IdempotencyKey string
}

type CancelOrderOutput struct {
	Order *domain.Order
}
