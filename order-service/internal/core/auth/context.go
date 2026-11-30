package auth

import (
	"context"
	"slices"

	"github.com/suprt/trading/order-service/internal/core/domain"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	rolesKey
)

func WithUserID(ctx context.Context, id domain.UserID) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func UserIDFromContext(ctx context.Context) (domain.UserID, bool) {
	id, ok := ctx.Value(userIDKey).(domain.UserID)
	return id, ok
}

func WithRoles(ctx context.Context, roles []domain.Role) context.Context {
	return context.WithValue(ctx, rolesKey, roles)
}
func RolesFromContext(ctx context.Context) ([]domain.Role, bool) {
	roles, ok := ctx.Value(rolesKey).([]domain.Role)
	return roles, ok
}

func CategoryFromRoles(roles []domain.Role) string {
	if slices.Contains(roles, domain.RoleTrader) {
		return "premium"
	}
	return "basic"
}
