package application

import (
	"context"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
)

type ViewMarketsUseCase struct {
	markets outbound.MarketRepository
}

func NewViewMarketsUseCase(markets outbound.MarketRepository) *ViewMarketsUseCase {
	return &ViewMarketsUseCase{markets: markets}
}

func (uc *ViewMarketsUseCase) ViewMarkets(ctx context.Context, in dto.ViewMarketsInput) (*dto.ViewMarketsOutput, error) {
	limit := int(in.PageSize)
	if limit <= 0 {
		limit = 20
	}

	var afterCreatedAt time.Time
	var afterID domain.MarketID
	if in.PageToken != "" {
		var err error
		afterCreatedAt, afterID, err = decode(in.PageToken)
		if err != nil {
			return nil, er.ErrInvalidPageToken
		}
	}

	all, err := uc.markets.List(ctx, limit+1, afterCreatedAt, afterID)
	if err != nil {
		return nil, err
	}
	var nextPageToken string
	if len(all) > limit {
		all = all[:limit]
		last := all[len(all)-1]
		nextPageToken = encode(last.CreatedAt, last.ID)
	}

	var result []*domain.Market
	for _, market := range all {
		if market.AvailableFor(in.CallerRoles) {
			result = append(result, market)
		}
	}

	return &dto.ViewMarketsOutput{Markets: result, NextPageToken: nextPageToken}, nil
}

//TODO: проверить пагинацию с фильтрами и т.д.
