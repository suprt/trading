package grpc

import (
	"context"

	spotv1 "github.com/suprt/trading/proto/spot/v1"
	"github.com/suprt/trading/spot-service/internal/core/auth"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/dto"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
	"github.com/suprt/trading/spot-service/internal/core/ports/inbound"
	"google.golang.org/grpc/metadata"
)

type Handler struct {
	spotv1.UnimplementedSpotInstrumentServiceServer
	spotService inbound.SpotService
}

func New(spotService inbound.SpotService) *Handler {
	return &Handler{spotService: spotService}
}

func (h *Handler) ViewMarkets(ctx context.Context, req *spotv1.ViewMarketsRequest) (*spotv1.ViewMarketsResponse, error) {
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}

	out, err := h.spotService.ViewMarkets(ctx, dto.ViewMarketsInput{
		CallerRoles: callerRoles,
		PageSize:    req.GetPageSize(),
		PageToken:   req.GetPageToken()})
	if err != nil {
		return nil, mapError(err)
	}

	markets := make([]*spotv1.Market, len(out.Markets))
	for i, market := range out.Markets {
		markets[i] = marketToProto(market)
	}
	return &spotv1.ViewMarketsResponse{Markets: markets, NextPageToken: out.NextPageToken}, nil
}

func (h *Handler) GetMarket(ctx context.Context, req *spotv1.GetMarketRequest) (*spotv1.GetMarketResponse, error) {
	out, err := h.spotService.GetMarket(ctx, dto.GetMarketInput{
		ID: domain.MarketID(req.GetMarketId()),
	})
	if err != nil {
		return nil, mapError(err)
	}

	return &spotv1.GetMarketResponse{Market: marketToProto(out.Market)}, nil
}

func (h *Handler) CreateMarket(ctx context.Context, req *spotv1.CreateMarketRequest) (*spotv1.CreateMarketResponse, error) {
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

	roles, err := rolesFromProto(req.GetRequiredRoles())
	if err != nil {
		return nil, mapError(err)
	}
	out, err := h.spotService.CreateMarket(ctx, dto.CreateMarketInput{
		CallerRoles:   callerRoles,
		Name:          req.GetName(),
		IdempotencyKey: idemKey,
		RequiredRoles: roles,
		Enabled:       req.GetEnabled(),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &spotv1.CreateMarketResponse{Market: marketToProto(out.Market)}, nil
}

func (h *Handler) UpdateMarketDetails(ctx context.Context,
	req *spotv1.UpdateMarketDetailsRequest) (*spotv1.UpdateMarketDetailsResponse, error) {
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}

	out, err := h.spotService.UpdateMarketDetails(ctx, dto.UpdateMarketDetailsInput{
		CallerRoles: callerRoles,
		ID:          domain.MarketID(req.GetMarketId()),
		Name:        req.Name,
		Enabled:     req.Enabled,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &spotv1.UpdateMarketDetailsResponse{Market: marketToProto(out.Market)}, nil
}

func (h *Handler) UpdateMarketRoles(ctx context.Context,
	req *spotv1.UpdateMarketRolesRequest) (*spotv1.UpdateMarketRolesResponse, error) {
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	roles, err := rolesFromProto(req.RequiredRoles)
	if err != nil {
		return nil, mapError(err)
	}
	out, err := h.spotService.UpdateMarketRoles(ctx, dto.UpdateMarketRolesInput{
		CallerRoles:   callerRoles,
		ID:            domain.MarketID(req.MarketId),
		RequiredRoles: roles,
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &spotv1.UpdateMarketRolesResponse{Market: marketToProto(out.Market)}, nil
}

func (h *Handler) DeleteMarket(ctx context.Context, req *spotv1.DeleteMarketRequest) (*spotv1.DeleteMarketResponse, error) {
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	err := h.spotService.DeleteMarket(ctx, dto.DeleteMarketInput{
		CallerRoles: callerRoles,
		ID:          domain.MarketID(req.MarketId),
	})
	if err != nil {
		return nil, mapError(err)
	}
	return &spotv1.DeleteMarketResponse{}, nil
}

func (h *Handler) ListAllMarkets(ctx context.Context, req *spotv1.ListAllMarketsRequest) (*spotv1.ListAllMarketsResponse, error) {
	callerRoles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return nil, mapError(er.ErrUnauthenticated)
	}
	out, err := h.spotService.ListAllMarkets(ctx, dto.ListAllMarketsInput{
		CallerRoles:     callerRoles,
		IncludeDeleted:  req.IncludeDeleted,
		IncludeDisabled: req.IncludeDisabled,
		PageSize:        req.GetPageSize(),
		PageToken:       req.GetPageToken(),
	})
	if err != nil {
		return nil, mapError(err)
	}

	markets := make([]*spotv1.Market, len(out.Markets))
	for i, m := range out.Markets {
		markets[i] = marketToProto(m)
	}
	return &spotv1.ListAllMarketsResponse{Markets: markets, NextPageToken: out.NextPageToken}, nil
}
