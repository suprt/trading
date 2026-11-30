package interceptors

import (
	"context"
	"slices"

	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
)

// AuthInfo реализует интерфейс AuthInfo для RateLimiter
type AuthInfo struct{}

func NewAuthInfo() *AuthInfo {
	return &AuthInfo{}
}

func (a *AuthInfo) IsAdmin(ctx context.Context) bool {
	roles, _ := auth.RolesFromContext(ctx)
	return slices.Contains(roles, domain.RoleAdmin)
}

func (a *AuthInfo) Category(ctx context.Context) (string, bool) {
	roles, ok := auth.RolesFromContext(ctx)
	if !ok {
		return "", false
	}
	return auth.CategoryFromRoles(roles), true
}
