package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/suprt/trading/order-service/internal/application"
	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
)

func setupCancelOrderTest() (*mockOrderRepo, *application.CancelOrderUseCase) {
	repo := newMockOrderRepo()
	idemStore := newMockIdempotencyStore()
	reporter := &mockErrorReporter{}
	uc := application.NewCancelOrderUseCase(repo, idemStore, reporter, application.CancelOrderCfg{IdemTTL: time.Hour})
	return repo, uc
}

func TestCancelOrder_Success(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID:     "order-1",
		UserID: "user-1",
		Status: domain.OrderStatusCreated,
	}

	out, err := uc.CancelOrder(context.Background(), dto.CancelOrderInput{
		CallerID:    "user-1",
		CallerRoles: []domain.Role{domain.RoleUser},
		OrderID:     "order-1"})
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusCancelled, out.Order.Status)

	saved := repo.orders["order-1"]
	require.Equal(t, domain.OrderStatusCancelled, saved.Status)
}

func TestCancelOrder_NotFound(t *testing.T) {
	_, uc := setupCancelOrderTest()
	ctx := auth.WithUserID(context.Background(), "user-1")

	_, err := uc.CancelOrder(ctx, dto.CancelOrderInput{OrderID: "missing"})
	require.ErrorIs(t, err, er.ErrOrderNotFound)
}

func TestCancelOrder_Forbidden(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID:     "order-1",
		UserID: "other-user",
		Status: domain.OrderStatusCreated,
	}
	ctx := auth.WithUserID(context.Background(), "user-1")

	_, err := uc.CancelOrder(ctx, dto.CancelOrderInput{OrderID: "order-1"})
	require.ErrorIs(t, err, er.ErrForbidden)

	// статус не изменился
	require.Equal(t, domain.OrderStatusCreated, repo.orders["order-1"].Status)
}

func TestCancelOrder_NotCancellable_AlreadyCancelled(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID:     "order-1",
		UserID: "user-1",
		Status: domain.OrderStatusCancelled,
	}

	_, err := uc.CancelOrder(context.Background(), dto.CancelOrderInput{
		CallerID:    "user-1",
		CallerRoles: []domain.Role{domain.RoleUser},
		OrderID:     "order-1"})
	require.ErrorIs(t, err, er.ErrOrderNotCancellable)
}

func TestCancelOrder_NotCancellable_Filled(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID:     "order-1",
		UserID: "user-1",
		Status: domain.OrderStatusFilled,
	}

	_, err := uc.CancelOrder(context.Background(), dto.CancelOrderInput{
		CallerID:    "user-1",
		CallerRoles: []domain.Role{domain.RoleUser},
		OrderID:     "order-1"})
	require.ErrorIs(t, err, er.ErrOrderNotCancellable)
}

func TestCancelOrder_NotCancellable_Rejected(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID:     "order-1",
		UserID: "user-1",
		Status: domain.OrderStatusRejected,
	}

	_, err := uc.CancelOrder(context.Background(), dto.CancelOrderInput{
		CallerID:    "user-1",
		CallerRoles: []domain.Role{domain.RoleUser},
		OrderID:     "order-1"})
	require.ErrorIs(t, err, er.ErrOrderNotCancellable)
}

func TestCancelOrder_AdminCanCancelOthers(t *testing.T) {
	repo, uc := setupCancelOrderTest()
	repo.orders["order-1"] = &domain.Order{
		ID: "order-1", UserID: "other-user", Status: domain.OrderStatusCreated,
	}

	out, err := uc.CancelOrder(context.Background(), dto.CancelOrderInput{
		CallerID:    "user-1",
		CallerRoles: []domain.Role{domain.RoleAdmin},
		OrderID:     "order-1"})
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusCancelled, out.Order.Status)
	require.Equal(t, domain.OrderStatusCancelled, repo.orders["order-1"].Status)
}

func TestCancelOrder_Idempotency(t *testing.T) {
	repo, uc := setupCancelOrderTest()

	repo.orders["order-1"] = &domain.Order{ID: "order-1", UserID: "user-1", Status: domain.OrderStatusCreated}

	input := dto.CancelOrderInput{
		CallerID:       "user-1",
		CallerRoles:    []domain.Role{domain.RoleUser},
		OrderID:        "order-1",
		IdempotencyKey: "key-cancel-1",
	}

	out1, err := uc.CancelOrder(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusCancelled, out1.Order.Status)

	// Удаляем заказ из репо (чтобы проверить, что второй вызов не пойдет в БД)
	delete(repo.orders, "order-1")

	out2, err := uc.CancelOrder(context.Background(), input)
	require.NoError(t, err)
	require.Equal(t, domain.OrderStatusCancelled, out2.Order.Status) // Вернулся из кэша
}
