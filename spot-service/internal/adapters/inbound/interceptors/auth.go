package interceptors

import (
	"context"
	"strings"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/auth"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UnaryAuth(
	tokens outbound.TokenIssuer,
	rvStore outbound.RVStore,
	reporter outbound.ErrorReporter,
	wl map[string]struct{},
	rvCheckTimeout time.Duration,
) grpc.UnaryServerInterceptor {

	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {

		if _, exist := wl[info.FullMethod]; exist {
			return handler(ctx, req)
		}

		meta, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing metadata")
		}

		values := meta.Get("authorization")
		if len(values) == 0 {
			return nil, status.Error(codes.Unauthenticated, "missing token")
		}

		raw := strings.TrimPrefix(values[0], "Bearer ")
		if raw == "" {
			return nil, status.Error(codes.Unauthenticated, "invalid authorization header")
		}

		userID, roles, rv, err := tokens.ParseAccess(domain.AccessToken(raw))
		if err != nil {
			return nil, status.Error(codes.Unauthenticated, "invalid token")
		}
		if err := checkRolesVersionFailOpen(ctx, userID, rv, rvStore, reporter, rvCheckTimeout); err != nil {
			return nil, err
		}
		ctx = auth.WithUserID(ctx, userID)
		ctx = auth.WithRoles(ctx, roles)
		return handler(ctx, req)
	}
}

func checkRolesVersionFailOpen(
	ctx context.Context,
	userID domain.UserID,
	tokenRV int64,
	rvStore outbound.RVStore,
	reporter outbound.ErrorReporter,
	rvCheckTimeout time.Duration,
) error {
	rvCtx, cancel := context.WithTimeout(ctx, rvCheckTimeout)
	cachedRV, found, err := rvStore.Get(rvCtx, userID)
	cancel()
	span := trace.SpanFromContext(ctx)
	if err != nil {
		span.SetAttributes(attribute.Bool("auth.rv_fail_open", true))
		reporter.Report(ctx, err, map[string]string{
			"op":      "rv_store_get",
			"user_id": string(userID),
		})
		return nil // fail-open
	}

	if found && tokenRV < cachedRV {
		span.SetAttributes(attribute.Bool("auth.rv_outdated", true))
		return status.Error(codes.Unauthenticated, "roles outdated")
	}
	return nil
}
