package application

import (
	"context"
	"slices"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
)

type DeleteMarketUseCase struct {
	markets outbound.MarketRepository
}

func NewDeleteMarketUseCase(m outbound.MarketRepository) *DeleteMarketUseCase {
	return &DeleteMarketUseCase{markets: m}
}

func (uc *DeleteMarketUseCase) DeleteMarket(ctx context.Context, in dto.DeleteMarketInput) error {
	if !slices.Contains(in.CallerRoles, domain.RoleAdmin) {
		return er.ErrForbidden
	}

	return uc.markets.SoftDelete(ctx, in.ID, time.Now())
}
