package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
)

func setupUpdateMarketDetailsTest() (*mockMarketRepo, *application.UpdateMarketDetailsUseCase) {
	repo := newMockMarketRepo()
	uc := application.NewUpdateMarketDetailsUseCase(repo) // без users, без ids (если ids не нужен)
	return repo, uc
}

func TestUpdateMarketDetails_Success(t *testing.T) {
	repo, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	newName := "BTC/USDC"
	out, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1",
		Name:        &newName,
	})
	require.NoError(t, err)
	require.Equal(t, "BTC/USDC", out.Market.Name)
}

func TestUpdateMarketDetails_Forbidden(t *testing.T) {
	repo, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	newName := "HACK"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleUser},
		ID:          "1", Name: &newName})
	require.ErrorIs(t, err, er.ErrForbidden)
}

func TestUpdateMarketDetails_NotFound(t *testing.T) {
	_, uc := setupUpdateMarketDetailsTest()

	newName := "X"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "missing", Name: &newName})
	require.ErrorIs(t, err, er.ErrMarketNotFound)
}

func TestUpdateMarketDetails_Disabled(t *testing.T) {
	repo, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: false}

	newName := "X"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1", Name: &newName})
	require.ErrorIs(t, err, er.ErrMarketNotFound) // !IsActive() → NotFound
}
