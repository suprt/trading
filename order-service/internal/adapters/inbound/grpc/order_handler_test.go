package grpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/order-service/internal/core/auth"
	sharedtypes "github.com/suprt/trading/shared/types"
	"go.uber.org/mock/gomock"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	grpchand "github.com/suprt/trading/order-service/internal/adapters/inbound/grpc"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/inbound/mocks"
	orderv1 "github.com/suprt/trading/proto/order/v1"
)

func usdt(units int64, nanos int32) sharedtypes.Money {
	return sharedtypes.MoneyFromProto(&money.Money{CurrencyCode: "USDT", Units: units, Nanos: nanos})
}

func dec(val string) sharedtypes.Decimal {
	return sharedtypes.DecimalFromProto(&decimal.Decimal{Value: val})
}

func newTestOrder() *domain.Order {
	return &domain.Order{
		ID:       "00000000-0000-0000-0000-000000000001",
		UserID:   "00000000-0000-0000-0000-000000000002",
		MarketID: "00000000-0000-0000-0000-000000000003",
		Side:     domain.OrderSideBuy,
		Type:     domain.OrderTypeLimit,
		Price:    usdt(60000, 0),
		Quantity: dec("2"),
		Status:   domain.OrderStatusCreated,
	}
}

func TestHandler_CreateOrder_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().
		CreateOrder(gomock.Any(), dto.CreateOrderInput{
			CallerID:    "00000000-0000-0000-0000-000000000005",
			CallerRoles: []domain.Role{domain.RoleAdmin},
			MarketID:    "00000000-0000-0000-0000-000000000003",
			Side:        domain.OrderSideBuy,
			Type:        domain.OrderTypeLimit,
			Price:       usdt(60000, 0),
			Quantity:    dec("2"),
		}).
		Return(&dto.CreateOrderOutput{Order: newTestOrder()}, nil)

	h := grpchand.New(svc)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleAdmin})
	resp, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		MarketId: "00000000-0000-0000-0000-000000000003",
		Side:     orderv1.OrderSide_ORDER_SIDE_BUY,
		Type:     orderv1.OrderType_ORDER_TYPE_LIMIT,
		Price:    usdt(60000, 0).ToProto(),
		Quantity: dec("2").ToProto(),
	})
	require.NoError(t, err)
	require.Equal(t, "00000000-0000-0000-0000-000000000001", resp.Order.Id)
	require.Equal(t, orderv1.OrderStatus_ORDER_STATUS_CREATED, resp.Order.Status)
}

func TestHandler_CreateOrder_InvalidSide(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	h := grpchand.New(svc)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleAdmin})
	_, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		MarketId: "00000000-0000-0000-0000-000000000003",
		Side:     orderv1.OrderSide_ORDER_SIDE_UNSPECIFIED,
		Type:     orderv1.OrderType_ORDER_TYPE_LIMIT,
		Quantity: dec("2").ToProto(),
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestHandler_CreateOrder_InvalidPrice(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().
		CreateOrder(gomock.Any(), gomock.Any()).
		Return(nil, er.ErrInvalidPrice)

	h := grpchand.New(svc)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleAdmin})
	_, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{
		MarketId: "00000000-0000-0000-0000-000000000003",
		Side:     orderv1.OrderSide_ORDER_SIDE_BUY,
		Type:     orderv1.OrderType_ORDER_TYPE_LIMIT,
		Quantity: dec("2").ToProto(),
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestHandler_GetOrder_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	callerID := domain.UserID("00000000-0000-0000-0000-000000000005")
	roles := []domain.Role{domain.RoleAdmin}

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().
		GetOrder(gomock.Any(), dto.GetOrderInput{
			CallerID:    callerID, // <-- добавили
			CallerRoles: roles,    // <-- добавили
			OrderID:     "00000000-0000-0000-0000-000000000001",
		}).
		Return(&dto.GetOrderOutput{Order: newTestOrder()}, nil)

	ctx := context.Background()
	ctx = auth.WithUserID(ctx, callerID)
	ctx = auth.WithRoles(ctx, roles)
	h := grpchand.New(svc)
	resp, err := h.GetOrder(ctx, &orderv1.GetOrderRequest{
		OrderId: "00000000-0000-0000-0000-000000000001",
	})
	require.NoError(t, err)
	require.Equal(t, "00000000-0000-0000-0000-000000000001", resp.Order.Id)
}

func TestHandler_GetOrder_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().GetOrder(gomock.Any(), gomock.Any()).Return(nil, er.ErrOrderNotFound)

	h := grpchand.New(svc)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleAdmin})
	_, err := h.GetOrder(ctx, &orderv1.GetOrderRequest{
		OrderId: "00000000-0000-0000-0000-000000000099",
	})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestHandler_GetOrder_Forbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().GetOrder(gomock.Any(), gomock.Any()).Return(nil, er.ErrForbidden)

	h := grpchand.New(svc)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleUser})
	_, err := h.GetOrder(ctx, &orderv1.GetOrderRequest{
		OrderId: "00000000-0000-0000-0000-000000000001",
	})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}
func TestHandler_CancelOrder_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	callerID := domain.UserID("00000000-0000-0000-0000-000000000005")
	roles := []domain.Role{domain.RoleAdmin}

	svc := mocks.NewMockOrderService(ctrl)
	cancelled := newTestOrder()
	cancelled.Status = domain.OrderStatusCancelled
	svc.EXPECT().
		CancelOrder(gomock.Any(), dto.CancelOrderInput{
			CallerID:    callerID, // <-- добавили
			CallerRoles: roles,    // <-- добавили
			OrderID:     "00000000-0000-0000-0000-000000000001",
		}).
		Return(&dto.CancelOrderOutput{Order: cancelled}, nil)

	ctx := context.Background()
	ctx = auth.WithUserID(ctx, callerID)
	ctx = auth.WithRoles(ctx, roles)
	h := grpchand.New(svc)
	resp, err := h.CancelOrder(ctx, &orderv1.CancelOrderRequest{
		OrderId: "00000000-0000-0000-0000-000000000001",
	})
	require.NoError(t, err)
	require.Equal(t, orderv1.OrderStatus_ORDER_STATUS_CANCELLED, resp.Order.Status)
}
func TestHandler_CancelOrder_NotCancellable(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().CancelOrder(gomock.Any(), gomock.Any()).Return(nil, er.ErrOrderNotCancellable)
	ctx := context.Background()
	ctx = auth.WithUserID(ctx, "00000000-0000-0000-0000-000000000005")
	ctx = auth.WithRoles(ctx, []domain.Role{domain.RoleAdmin})
	h := grpchand.New(svc)
	_, err := h.CancelOrder(ctx, &orderv1.CancelOrderRequest{
		OrderId: "00000000-0000-0000-0000-000000000001",
	})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}
func TestHandler_ListOrders_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	callerID := domain.UserID("00000000-0000-0000-0000-000000000005")
	roles := []domain.Role{domain.RoleAdmin}

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().
		ListOrders(gomock.Any(), dto.ListOrdersInput{
			CallerID:    callerID, // <-- добавили
			CallerRoles: roles,    // <-- добавили
			PageSize:    10,
		}).
		Return(&dto.ListOrdersOutput{
			Orders:        []*domain.Order{newTestOrder()},
			NextPageToken: "next",
		}, nil)

	ctx := context.Background()
	ctx = auth.WithUserID(ctx, callerID)
	ctx = auth.WithRoles(ctx, roles)
	h := grpchand.New(svc)
	resp, err := h.ListOrders(ctx, &orderv1.ListOrdersRequest{PageSize: 10})
	require.NoError(t, err)
	require.Len(t, resp.Orders, 1)
	require.Equal(t, "next", resp.NextPageToken)
}
func TestHandler_ListOrders_WithUserID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	callerID := domain.UserID("00000000-0000-0000-0000-000000000005")
	roles := []domain.Role{domain.RoleAdmin}
	uid := domain.UserID("00000000-0000-0000-0000-000000000002")

	svc := mocks.NewMockOrderService(ctrl)
	svc.EXPECT().
		ListOrders(gomock.Any(), dto.ListOrdersInput{
			CallerID:    callerID, // <-- добавили
			CallerRoles: roles,    // <-- добавили
			UserID:      &uid,
			PageSize:    10,
		}).
		Return(&dto.ListOrdersOutput{Orders: []*domain.Order{newTestOrder()}}, nil)

	ctx := context.Background()
	ctx = auth.WithUserID(ctx, callerID)
	ctx = auth.WithRoles(ctx, roles)
	h := grpchand.New(svc)
	userIdStr := "00000000-0000-0000-0000-000000000002"
	resp, err := h.ListOrders(ctx, &orderv1.ListOrdersRequest{
		UserId:   &userIdStr,
		PageSize: 10,
	})
	require.NoError(t, err)
	require.Len(t, resp.Orders, 1)
}
