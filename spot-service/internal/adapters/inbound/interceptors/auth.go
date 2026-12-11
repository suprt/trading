package interceptors

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	shareredis "github.com/suprt/trading/shared/redis"
	"github.com/suprt/trading/spot-service/internal/core/auth"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UnaryAuth(
	tokens outbound.TokenIssuer,
	redisClient *redis.Client,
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
		if err := checkRolesVersionFailOpen(ctx, userID, rv, redisClient, reporter, rvCheckTimeout); err != nil {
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
	redisClient *redis.Client, //TODO: передать redis через интерфейс
	reporter outbound.ErrorReporter,
	rvCheckTimeout time.Duration,
) error {
	rvCtx, cancel := context.WithTimeout(ctx, rvCheckTimeout)
	val, err := redisClient.Get(rvCtx, shareredis.RoleVersionKey(string(userID))).Result()
	cancel()

	if errors.Is(err, redis.Nil) {
		return nil
	}
	if err != nil {
		reporter.Report(ctx, err, map[string]string{
			"op":      "rv_redis_get",
			"user_id": string(userID),
		})
		return nil // fail-open
	}

	redisRV, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		reporter.Report(ctx, err, map[string]string{
			"op":      "rv_parse",
			"user_id": string(userID),
		})
		return nil // fail-open
	}

	if tokenRV < redisRV {
		return status.Error(codes.Unauthenticated, "roles outdated")
	}
	return nil
}
