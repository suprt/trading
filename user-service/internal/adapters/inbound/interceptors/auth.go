package interceptors

import (
	"context"
	"strings"
	"time"

	"github.com/suprt/trading/user-service/internal/core/auth"
	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UnaryAuth(
	tokens outbound.TokenIssuer,
	rvStore outbound.RolesVersionStore,
	reporter outbound.ErrorReporter,
	wl map[string]struct{},
	internalSecret string,
	rvCheckTimeout time.Duration,
) grpc.UnaryServerInterceptor {

	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		span := trace.SpanFromContext(ctx)
		if info.FullMethod == "/user.v1.UserService/GetUserRoles" {
			md, _ := metadata.FromIncomingContext(ctx)
			if vals := md.Get("x-internal-secret"); len(vals) > 0 && vals[0] == internalSecret {
				return handler(ctx, req)
			}
			return nil, status.Error(codes.PermissionDenied, "internal only")
		}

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
		ctx = auth.WithUserID(ctx, userID)

		// Проверка rv
		rvCtx, cancel := context.WithTimeout(ctx, rvCheckTimeout)
		cachedRV, found, err := rvStore.Get(rvCtx, userID)
		cancel()

		if err != nil {
			// Redis упал - роли проверим из бд
			span.SetAttributes(attribute.Bool("auth.rv_fallback_db", true))
			reporter.Report(ctx, err, map[string]string{
				"op":      "rv_store_get",
				"user_id": string(userID),
			})
		} else if found && rv < cachedRV {
			// Роли в токене не актуальны, вернём ошибку -> клиент обработает и запросит новый токен
			span.SetAttributes(attribute.Bool("auth.rv_outdated", true))
			return nil, status.Error(codes.Unauthenticated, "roles outdated")
		} else {
			// Ключ есть и rv актуален, либо ключа нет => роли давно не менялись и актуальны

			ctx = auth.WithRoles(ctx, roles)
		}

		return handler(ctx, req)
	}
}
