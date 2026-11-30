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

type ListAllMarketsUseCase struct {
	markets outbound.MarketRepository
}

func NewListAllMarketsUseCase(markets outbound.MarketRepository) *ListAllMarketsUseCase {
	return &ListAllMarketsUseCase{markets: markets}
}

func (uc *ListAllMarketsUseCase) ListAllMarkets(ctx context.Context, in dto.ListAllMarketsInput) (*dto.ListAllMarketsOutput, error) {

	if !slices.Contains(in.CallerRoles, domain.RoleAdmin) {
		return nil, er.ErrForbidden
	}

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
	for _, m := range all {
		if !in.IncludeDeleted && m.DeletedAt != nil {
			continue
		}
		if !in.IncludeDisabled && !m.Enabled {
			continue
		}
		result = append(result, m)
	}

	return &dto.ListAllMarketsOutput{Markets: result, NextPageToken: nextPageToken}, nil
}
