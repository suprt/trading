package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/shared/events"

	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
)

func setupUpdateMarketDetailsTest() (*mockMarketRepo, *mockOutboxRepo, *application.UpdateMarketDetailsUseCase) {
	repo := newMockMarketRepo()
	outbox := newMockOutboxRepo()
	ids := &mockIDGen{id: "event-1"}
	uow := &mockUoW{}

	uc := application.NewUpdateMarketDetailsUseCase(repo, outbox, ids, uow)
	return repo, outbox, uc
}

func TestUpdateMarketDetails_Success(t *testing.T) {
	repo, outbox, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	newName := "BTC/USDC"
	out, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1",
		Name:        &newName,
	})
	require.NoError(t, err)
	require.Equal(t, "BTC/USDC", out.Market.Name)
	require.Empty(t, outbox.events) // имя поменяли, enabled не трогали -> события нет
}

func TestUpdateMarketDetails_DisableEmitsOutbox(t *testing.T) {
	repo, outbox, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	disabled := false
	out, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1",
		Enabled:     &disabled,
	})
	require.NoError(t, err)
	require.False(t, out.Market.Enabled)

	require.Len(t, outbox.events, 1)
	require.Equal(t, events.EventMarketDisabled, outbox.events[0].EventType)
	require.Equal(t, "1", outbox.events[0].Key)
}

func TestUpdateMarketDetails_Forbidden(t *testing.T) {
	repo, outbox, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	newName := "HACK"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleUser},
		ID:          "1",
		Name:        &newName,
	})
	require.ErrorIs(t, err, er.ErrForbidden)
	require.Empty(t, outbox.events)
}

func TestUpdateMarketDetails_NotFound(t *testing.T) {
	_, _, uc := setupUpdateMarketDetailsTest()

	newName := "X"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "missing",
		Name:        &newName,
	})
	require.ErrorIs(t, err, er.ErrMarketNotFound)
}

func TestUpdateMarketDetails_Disabled(t *testing.T) {
	repo, outbox, uc := setupUpdateMarketDetailsTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: false}

	newName := "X"
	_, err := uc.UpdateMarketDetails(context.Background(), dto.UpdateMarketDetailsInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1",
		Name:        &newName,
	})
	require.ErrorIs(t, err, er.ErrMarketNotFound) // !IsActive() -> NotFound
	require.Empty(t, outbox.events)
}
