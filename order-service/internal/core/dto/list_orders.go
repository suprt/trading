package dto

import "github.com/suprt/trading/order-service/internal/core/domain"

type ListOrdersInput struct {
	CallerID    domain.UserID
	CallerRoles []domain.Role
	UserID      *domain.UserID
	PageSize    int32
	PageToken   string
}

type ListOrdersOutput struct {
	Orders        []*domain.Order
	NextPageToken string
}
