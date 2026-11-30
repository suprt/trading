package dto

import (
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type UpdateMarketRolesInput struct {
	CallerRoles   []domain.Role
	ID            domain.MarketID
	RequiredRoles []domain.Role
}
type UpdateMarketRolesOutput struct {
	Market *domain.Market
}
