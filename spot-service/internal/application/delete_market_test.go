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

func setupDeleteMarketTest() (*mockMarketRepo, *mockOutboxRepo, *application.DeleteMarketUseCase) {
	repo := newMockMarketRepo()
	outbox := newMockOutboxRepo()
	ids := &mockIDGen{id: "event-1"}
	uow := &mockUoW{}

	uc := application.NewDeleteMarketUseCase(repo, outbox, ids, uow)
	return repo, outbox, uc
}

func TestDeleteMarket_Success(t *testing.T) {
	repo, outbox, uc := setupDeleteMarketTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	err := uc.DeleteMarket(context.Background(), dto.DeleteMarketInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "1",
	})
	require.NoError(t, err)

	m := repo.markets["1"]
	require.NotNil(t, m.DeletedAt)

	require.Len(t, outbox.events, 1)
	require.Equal(t, events.TopicMarketEvents, outbox.events[0].Topic)
	require.Equal(t, events.EventMarketDeleted, outbox.events[0].EventType)
	require.Equal(t, "1", outbox.events[0].Key)
}

func TestDeleteMarket_Forbidden(t *testing.T) {
	repo, outbox, uc := setupDeleteMarketTest()
	repo.markets["1"] = &domain.Market{ID: "1", Name: "BTC/USDT", Enabled: true}

	err := uc.DeleteMarket(context.Background(), dto.DeleteMarketInput{
		CallerRoles: []domain.Role{domain.RoleUser},
		ID:          "1",
	})
	require.ErrorIs(t, err, er.ErrForbidden)
	require.Empty(t, outbox.events)
}

func TestDeleteMarket_NotFound(t *testing.T) {
	_, outbox, uc := setupDeleteMarketTest()

	err := uc.DeleteMarket(context.Background(), dto.DeleteMarketInput{
		CallerRoles: []domain.Role{domain.RoleAdmin},
		ID:          "missing",
	})
	require.ErrorIs(t, err, er.ErrMarketNotFound)
	require.Empty(t, outbox.events)
}
