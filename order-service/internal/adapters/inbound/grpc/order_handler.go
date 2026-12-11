package grpc

import (
	"context"

	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/order-service/internal/core/dto"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	"github.com/suprt/trading/order-service/internal/core/ports/inbound"
	orderv1 "github.com/suprt/trading/proto/order/v1"
	sharedtypes "github.com/suprt/trading/shared/types"
	"google.golang.org/grpc/metadata"
)

type Handler struct {
	orderv1.UnimplementedOrderServiceServer
	orderService inbound.OrderService
}

func New(orderService inbound.OrderService) *Handler {
	return &Handler{orderService: orderService}
}

func (h *Handler) CreateOrder(ctx context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderResponse, error) {
	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	side, err := sideFromProto(req.GetSide())
	if err != nil {
		return nil, mapError(err)
	}
	orderType, err := typeFromProto(req.GetType())
	if err != nil {
		return nil, mapError(err)
	}

	var idemKey string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get("idempotency-key"); len(vals) > 0 {
			idemKey = vals[0]
		}
	}
	out, err := h.orderService.CreateOrder(ctx, dto.CreateOrderInput{
		CallerID:       callerID,
		CallerRoles:    callerRoles,
		MarketID:       domain.MarketID(req.GetMarketId()),
		Side:           side,
		Type:           orderType,
		Price:          sharedtypes.MoneyFromProto(req.GetPrice()),
		Quantity:       sharedtypes.DecimalFromProto(req.GetQuantity()),
		IdempotencyKey: idemKey,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.CreateOrderResponse{Order: orderToProto(out.Order)}, nil
}

func (h *Handler) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	out, err := h.orderService.GetOrder(ctx, dto.GetOrderInput{
		CallerID:    callerID,
		CallerRoles: callerRoles,
		OrderID:     domain.OrderID(req.GetOrderId()),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.GetOrderResponse{Order: orderToProto(out.Order)}, nil
}

func (h *Handler) CancelOrder(ctx context.Context, req *orderv1.CancelOrderRequest) (*orderv1.CancelOrderResponse, error) {
	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	var idemKey string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get("idempotency-key"); len(vals) > 0 {
			idemKey = vals[0]
		}
	}
	out, err := h.orderService.CancelOrder(ctx, dto.CancelOrderInput{
		CallerID:       callerID,
		CallerRoles:    callerRoles,
		OrderID:        domain.OrderID(req.GetOrderId()),
		IdempotencyKey: idemKey,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &orderv1.CancelOrderResponse{Order: orderToProto(out.Order)}, nil
}

func (h *Handler) ListOrders(ctx context.Context, req *orderv1.ListOrdersRequest) (*orderv1.ListOrdersResponse, error) {
	callerID, ok := auth.UserIDFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	in := dto.ListOrdersInput{
		CallerID:    callerID,
		CallerRoles: callerRoles,
		PageSize:    req.GetPageSize(),
		PageToken:   req.GetPageToken(),
	}
	if req.UserId != nil {
		uid := domain.UserID(req.GetUserId())
		in.UserID = &uid
	}

	out, err := h.orderService.ListOrders(ctx, in)
	if err != nil {
		return nil, mapError(err)
	}

	orders := make([]*orderv1.Order, len(out.Orders))
	for i, o := range out.Orders {
		orders[i] = orderToProto(o)
	}
	return &orderv1.ListOrdersResponse{
		Orders:        orders,
		NextPageToken: out.NextPageToken,
	}, nil
}
