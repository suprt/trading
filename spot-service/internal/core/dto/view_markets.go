package dto

import (
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type ViewMarketsInput struct {
	CallerRoles []domain.Role
	PageSize    int32
	PageToken   string
}

type ViewMarketsOutput struct {
	Markets       []*domain.Market
	NextPageToken string
}
