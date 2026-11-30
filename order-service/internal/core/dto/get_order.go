package dto

import "github.com/suprt/trading/order-service/internal/core/domain"

type GetOrderInput struct {
	CallerID    domain.UserID
	CallerRoles []domain.Role
	OrderID     domain.OrderID
}

type GetOrderOutput struct {
	Order *domain.Order
}
