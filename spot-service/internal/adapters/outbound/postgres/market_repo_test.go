package postgres_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/spot-service/internal/core/domain"

	"github.com/suprt/trading/spot-service/internal/adapters/outbound/postgres"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
)

func TestMarketRepo_CreateAndByID(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	m := &domain.Market{
		ID:            domain.MarketID(uuid.NewString()),
		Name:          "BTC/USDT",
		RequiredRoles: []domain.Role{domain.RoleUser, domain.RoleTrader},
		Enabled:       true,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}

	require.NoError(t, repo.Create(ctx, m))

	got, err := repo.GetByID(ctx, m.ID)
	require.NoError(t, err)
	require.Equal(t, m.Name, got.Name)
	require.ElementsMatch(t, m.RequiredRoles, got.RequiredRoles)
}

func TestMarketRepo_Create_NameTaken(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	m1 := &domain.Market{ID: domain.MarketID(uuid.NewString()), Name: "BTC/USDT", Enabled: true}
	require.NoError(t, repo.Create(ctx, m1))

	m2 := &domain.Market{ID: domain.MarketID(uuid.NewString()), Name: "BTC/USDT", Enabled: true}
	err := repo.Create(ctx, m2)
	require.ErrorIs(t, err, er.ErrMarketNameTaken)
}

func TestMarketRepo_UpdateRoles(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	m := &domain.Market{
		ID:            domain.MarketID(uuid.NewString()),
		Name:          "TEST/USDT",
		RequiredRoles: []domain.Role{domain.RoleUser},
		Enabled:       true,
	}
	require.NoError(t, repo.Create(ctx, m))

	// Обновляем роли
	m.RequiredRoles = []domain.Role{domain.RoleTrader}
	m.UpdatedAt = time.Now()
	require.NoError(t, repo.UpdateRoles(ctx, m))

	got, err := repo.GetByID(ctx, m.ID)
	require.NoError(t, err)
	require.ElementsMatch(t, []domain.Role{domain.RoleTrader}, got.RequiredRoles)
}

func TestMarketRepo_SoftDelete(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	m := &domain.Market{ID: domain.MarketID(uuid.NewString()), Name: "BTC/USDT", Enabled: true}
	require.NoError(t, repo.Create(ctx, m))

	now := time.Now()
	require.NoError(t, repo.SoftDelete(ctx, m.ID, now))

	got, err := repo.GetByID(ctx, m.ID)
	require.NoError(t, err)
	require.NotNil(t, got.DeletedAt)

}

func TestMarketRepo_List_Pagination(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	baseTime := time.Now().Truncate(time.Second)
	// Создаем 5 рынков, время создания идет по возрастанию
	for i := 0; i < 5; i++ {
		m := &domain.Market{
			ID:        domain.MarketID(uuid.NewString()),
			Name:      fmt.Sprintf("TEST%d/USDT", i),
			Enabled:   true,
			CreatedAt: baseTime.Add(time.Duration(i) * time.Minute),
			UpdatedAt: baseTime.Add(time.Duration(i) * time.Minute),
		}
		require.NoError(t, repo.Create(ctx, m))
	}

	// 1. Первая страница (2 элемента)
	// Передаем пустые роли (все рынки без required_roles будут доступны)
	page1, err := repo.List(ctx, []domain.Role{}, 2, time.Time{}, "")
	require.NoError(t, err)
	require.Len(t, page1, 2)
	require.Equal(t, "TEST4/USDT", page1[0].Name)
	require.Equal(t, "TEST3/USDT", page1[1].Name)

	// 2. Вторая страница (2 элемента)
	last1 := page1[1]
	page2, err := repo.List(ctx, []domain.Role{}, 2, last1.CreatedAt, last1.ID)
	require.NoError(t, err)
	require.Len(t, page2, 2)
	require.Equal(t, "TEST2/USDT", page2[0].Name)
	require.Equal(t, "TEST1/USDT", page2[1].Name)

	// 3. Третья страница (1 элемент)
	last2 := page2[1]
	page3, err := repo.List(ctx, []domain.Role{}, 2, last2.CreatedAt, last2.ID)
	require.NoError(t, err)
	require.Len(t, page3, 1)
	require.Equal(t, "TEST0/USDT", page3[0].Name)

	// 4. Четвертая страница (пусто)
	last3 := page3[0]
	page4, err := repo.List(ctx, []domain.Role{}, 2, last3.CreatedAt, last3.ID)
	require.NoError(t, err)
	require.Empty(t, page4)
}

func TestMarketRepo_CreateAfterSoftDelete(t *testing.T) {
	pool, cleanup := setupPostgres(t)
	defer cleanup()

	repo := postgres.NewMarketRepo(pool)
	ctx := context.Background()

	// 1. Создаем рынок
	m1 := &domain.Market{
		ID:        domain.MarketID(uuid.NewString()),
		Name:      "BTC/USDT",
		Enabled:   true,
		CreatedAt: time.Now(),
	}
	require.NoError(t, repo.Create(ctx, m1))

	// 2. Удаляем его
	require.NoError(t, repo.SoftDelete(ctx, m1.ID, time.Now()))

	// 3. Пытаемся создать новый с тем же именем (должно пройти)
	m2 := &domain.Market{
		ID:        domain.MarketID(uuid.NewString()),
		Name:      "BTC/USDT", // То же имя
		Enabled:   true,
		CreatedAt: time.Now(),
	}
	err := repo.Create(ctx, m2)
	require.NoError(t, err) // <-- Ожидаем успех

	// 4. Пытаемся создать еще один (должна быть ошибка)
	m3 := &domain.Market{
		ID:        domain.MarketID(uuid.NewString()),
		Name:      "BTC/USDT",
		Enabled:   true,
		CreatedAt: time.Now(),
	}
	err = repo.Create(ctx, m3)
	require.ErrorIs(t, err, er.ErrMarketNameTaken) // <-- Ожидаем ошибку
}
