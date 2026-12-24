package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/shared/types"

	"github.com/suprt/trading/order-service/internal/application"
	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
)

func setupCreateOrderTest() (*mockOrderRepo, *mockUserClient, *mockSpotClient, *application.CreateOrderUseCase) {
	repo := newMockOrderRepo()
	users := &mockUserClient{roles: []domain.Role{domain.RoleUser}}
	spots := &mockSpotClient{market: &domain.Market{
		ID:            "market-1",
		Name:          "BTC/USDT",
		RequiredRoles: nil, // доступен всем
	}}
	ids := &mockIDGen{id: "order-1"}
	reporter := &mockErrorReporter{}
	idemStore := newMockIdempotencyStore()
	uc := application.NewCreateOrderUseCase(repo, spots, ids, idemStore, reporter, application.CreateOrderCfg{IdemTTL: time.Hour})
	return repo, users, spots, uc
}

func TestCreateOrder_LimitSuccess(t *testing.T) {
	repo, _, _, uc := setupCreateOrderTest()
	ctx := auth.WithUserID(context.Background(), "user-1")

	out, err := uc.CreateOrder(ctx, dto.CreateOrderInput{
		MarketID: "market-1",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeLimit,
		Price:    usdt(60000, 0), // <-- новый формат
		Quantity: dec("2.5"),     // <-- новый формат
	})
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusCreated, out.Order.Status)

	// Проверки
	require.Equal(t, int64(60000), out.Order.Price.Units())
	require.Equal(t, "2.5", out.Order.Quantity.Value())

	_, ok := repo.orders["order-1"]
	require.True(t, ok)
}
func TestCreateOrder_MarketPriceNil(t *testing.T) {
	_, _, _, uc := setupCreateOrderTest()
	ctx := auth.WithUserID(context.Background(), "user-1")

	out, err := uc.CreateOrder(ctx, dto.CreateOrderInput{
		MarketID: "market-1",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeMarket,
		Quantity: dec("2"),
	})
	require.NoError(t, err)
	require.Equal(t, types.Money{}, out.Order.Price) // для MARKET price = nil
}

func TestCreateOrder_MarketIgnoresPrice(t *testing.T) {
	_, _, _, uc := setupCreateOrderTest()
	ctx := auth.WithUserID(context.Background(), "user-1")

	out, err := uc.CreateOrder(ctx, dto.CreateOrderInput{
		MarketID: "market-1",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeMarket,
		Price:    usdt(60000, 0), // передан, но должен игнорироваться
		Quantity: dec("2"),
	})
	require.NoError(t, err)
	require.Equal(t, types.Money{}, out.Order.Price)
}

func TestCreateOrder_MarketNotFound(t *testing.T) {
	repo, _, spots, uc := setupCreateOrderTest()
	spots.err = er.ErrMarketNotFound
	ctx := auth.WithUserID(context.Background(), "user-1")

	_, err := uc.CreateOrder(ctx, dto.CreateOrderInput{
		MarketID: "missing",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeMarket,
		Quantity: dec("1"),
	})
	require.ErrorIs(t, err, er.ErrMarketNotFound)
	require.Empty(t, repo.orders) // заказ не создан
}

func TestCreateOrder_RejectedNoRole(t *testing.T) {
	repo, users, spots, uc := setupCreateOrderTest()
	users.roles = []domain.Role{domain.RoleUser}
	spots.market.RequiredRoles = []domain.Role{domain.RoleAdmin} // только админ
	ctx := auth.WithUserID(context.Background(), "user-1")

	out, err := uc.CreateOrder(ctx, dto.CreateOrderInput{
		MarketID: "market-1",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeMarket,
		Quantity: dec("1"),
	})
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusRejected, out.Order.Status)

	// REJECTED сохраняется в БД
	saved, ok := repo.orders["order-1"]
	require.True(t, ok)
	require.Equal(t, domain.OrderStatusRejected, saved.Status)
}

func TestCreateOrder_Idempotency(t *testing.T) {
	repo, _, _, uc := setupCreateOrderTest()

	input := dto.CreateOrderInput{
		CallerID:       "user-1",
		CallerRoles:    []domain.Role{domain.RoleUser},
		IdempotencyKey: "key-create-1",
		MarketID:       "market-1",
		Side:           domain.OrderSideBuy,
		Type:           domain.OrderTypeMarket,
		Quantity:       dec("1"),
	}

	out1, err := uc.CreateOrder(context.Background(), input)
	require.NoError(t, err)

	// Проверяем, что в репо 1 заказ
	require.Len(t, repo.orders, 1)

	// Повторный вызов
	out2, err := uc.CreateOrder(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, out1.Order.ID, out2.Order.ID)

	// Проверяем, что в репо все еще 1 заказ (не создался дубль)
	require.Len(t, repo.orders, 1)
}
