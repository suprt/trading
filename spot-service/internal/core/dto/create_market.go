package dto

import (
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type CreateMarketInput struct {
	CallerRoles    []domain.Role
	IdempotencyKey string
	Name           string
	RequiredRoles  []domain.Role
	Enabled        bool
}

type CreateMarketOutput struct {
	Market *domain.Market
}
