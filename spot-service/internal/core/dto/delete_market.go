package dto

import (
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type DeleteMarketInput struct {
	CallerRoles []domain.Role
	ID          domain.MarketID
}
