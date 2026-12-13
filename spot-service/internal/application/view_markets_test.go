package application_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/auth"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
)

func TestViewMarkets_RoleHierarchy(t *testing.T) {
	repo := newMockMarketRepo()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}
	repo.markets["2"] = &domain.Market{ID: "2", Name: "SOL/USDT", RequiredRoles: []domain.Role{domain.RoleTrader}, Enabled: true}
	repo.markets["3"] = &domain.Market{ID: "3", Name: "DOGE/USDT", RequiredRoles: []domain.Role{domain.RoleAdmin}, Enabled: true}

	uc := application.NewViewMarketsUseCase(repo)

	// USER
	ctx := auth.WithRoles(context.Background(), []domain.Role{domain.RoleUser})
	out, err := uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleUser}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"BTC/USDT"}, marketNames(out.Markets))

	// TRADER
	ctx = auth.WithRoles(context.Background(), []domain.Role{domain.RoleTrader})
	out, err = uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleTrader}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"BTC/USDT", "SOL/USDT"}, marketNames(out.Markets))

	// ADMIN
	ctx = auth.WithRoles(context.Background(), []domain.Role{domain.RoleAdmin})
	out, err = uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleAdmin}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"BTC/USDT", "SOL/USDT", "DOGE/USDT"}, marketNames(out.Markets))
}

func TestViewMarkets_DisabledAndDeleted(t *testing.T) {
	repo := newMockMarketRepo()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "ACTIVE", Enabled: true}
	repo.markets["2"] = &domain.Market{ID: "2", Name: "DISABLED", Enabled: false}

	uc := application.NewViewMarketsUseCase(repo)
	ctx := auth.WithRoles(context.Background(), []domain.Role{domain.RoleUser})
	out, err := uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleUser}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ACTIVE"}, marketNames(out.Markets))
}

func TestViewMarkets_Deleted(t *testing.T) {
	repo := newMockMarketRepo()
	now := time.Now()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "DELETED", Enabled: true, DeletedAt: &now}
	repo.markets["2"] = &domain.Market{ID: "2", Name: "ACTIVE", Enabled: true}

	uc := application.NewViewMarketsUseCase(repo)
	ctx := auth.WithRoles(context.Background(), []domain.Role{domain.RoleUser})
	out, err := uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleUser}})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ACTIVE"}, marketNames(out.Markets))
}

func TestViewMarkets_Pagination(t *testing.T) {
	repo := newMockMarketRepo()
	baseTime := time.Now()

	// Создаем 3 рынка
	for i := 0; i < 3; i++ {
		id := domain.MarketID(fmt.Sprintf("%d", i))
		repo.markets[id] = &domain.Market{
			ID:            id,
			Name:          fmt.Sprintf("TEST%d", i),
			CreatedAt:     baseTime.Add(time.Duration(i) * time.Minute),
			Enabled:       true,
			RequiredRoles: nil, // доступен всем
		}
	}

	uc := application.NewViewMarketsUseCase(repo)
	ctx := auth.WithRoles(context.Background(), []domain.Role{domain.RoleUser})

	// 1. Первая страница (limit=2)
	out1, err := uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleUser}, PageSize: 2})
	require.NoError(t, err)
	require.Len(t, out1.Markets, 2)
	require.Equal(t, "TEST2", out1.Markets[0].Name) // Самый новый
	require.Equal(t, "TEST1", out1.Markets[1].Name)
	require.NotEmpty(t, out1.NextPageToken)

	// 2. Вторая страница (limit=2, с токеном)
	out2, err := uc.ViewMarkets(ctx, dto.ViewMarketsInput{CallerRoles: []domain.Role{domain.RoleUser}, PageSize: 2, PageToken: out1.NextPageToken})
	require.NoError(t, err)
	require.Len(t, out2.Markets, 1)
	require.Equal(t, "TEST0", out2.Markets[0].Name)
	require.Empty(t, out2.NextPageToken)
}
