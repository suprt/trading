package dto

import (
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type ListAllMarketsInput struct {
	CallerRoles     []domain.Role
	IncludeDeleted  bool
	IncludeDisabled bool
}

type ListAllMarketsOutput struct {
	Markets []*domain.Market
}
