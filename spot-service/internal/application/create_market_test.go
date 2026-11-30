package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
)

func setupCreateMarketTest() (*mockMarketRepo, *application.CreateMarketUseCase) {
	repo := newMockMarketRepo()
	ids := &mockIDGen{id: "new-id"}
	idemStore := &mockIdempotencyStore{}
	reporter := &mockErrorReporter{}
	uc := application.NewCreateMarketUseCase(repo, ids, idemStore, reporter, application.CreateMarketConfig{IdempotencyTTL: time.Hour}) // без users
	return repo, uc
}

func TestCreateMarket_Success(t *testing.T) {
	repo, uc := setupCreateMarketTest()

	out, err := uc.CreateMarket(context.Background(), dto.CreateMarketInput{
		CallerRoles:   []domain.Role{domain.RoleAdmin},
		Name:          "NEW/USDT",
		RequiredRoles: []domain.Role{domain.RoleUser},
		Enabled:       true,
	})
	require.NoError(t, err)
	require.Equal(t, "new-id", string(out.Market.ID))
	require.Equal(t, "NEW/USDT", out.Market.Name)

	_, ok := repo.markets["new-id"]
	require.True(t, ok)
}

func TestCreateMarket_Forbidden(t *testing.T) {
	repo, uc := setupCreateMarketTest()

	_, err := uc.CreateMarket(context.Background(), dto.CreateMarketInput{
		CallerRoles: []domain.Role{domain.RoleUser},
		Name:        "NEW/USDT",
		Enabled:     true,
	})
	require.ErrorIs(t, err, er.ErrForbidden)
	require.Empty(t, repo.markets)
}

func TestCreateMarket_NameTaken(t *testing.T) {
	repo, uc := setupCreateMarketTest()
	repo.markets["existing"] = &domain.Market{ID: "existing", Name: "BTC/USDT"}

	_, err := uc.CreateMarket(context.Background(), dto.CreateMarketInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		Name:        "BTC/USDT",
		Enabled:     true,
	})
	require.ErrorIs(t, err, er.ErrMarketNameTaken)
}

func TestCreateMarket_Idempotency(t *testing.T) {
	repo := newMockMarketRepo()
	ids := &mockIDGen{id: "new-id"}
	idemStore := newMockIdempotencyStore()
	uc := application.NewCreateMarketUseCase(repo, ids, idemStore, &mockErrorReporter{}, application.CreateMarketConfig{IdempotencyTTL: 10 * time.Minute})

	input := dto.CreateMarketInput{
		CallerRoles:    []domain.Role{domain.RoleAdmin},
		IdempotencyKey: "key-1",
		Name:           "BTC/USDT",
		Enabled:        true,
	}

	// 1. Первый вызов — создает
	out1, err := uc.CreateMarket(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, "new-id", string(out1.Market.ID))

	// 2. Второй вызов с тем же ключом — возвращает из кэша (ids.New() не вызывается, так как mockIDGen всегда вернет "new-id", но мы проверяем, что репо не изменилось)
	// Чтобы точно убедиться, что это из кэша, поменяем ID в моке (если бы он создавал заново, был бы "another-id")
	ids.id = "another-id"

	out2, err := uc.CreateMarket(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, "new-id", string(out2.Market.ID)) // Вернулся старый ID
}
