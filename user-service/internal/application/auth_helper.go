package application

import (
	"context"
	"errors"
	"slices"

	"github.com/suprt/trading/user-service/internal/core/domain"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
)

func checkAdmin(
	ctx context.Context,
	users outbound.UserRepository,
	callerID domain.UserID,
	callerRoles []domain.Role,
) error {
	// Роли в контексте, редис доступен токен валиден
	if len(callerRoles)>0 {
		if !slices.Contains(callerRoles, domain.RoleAdmin) {
			return er.ErrForbidden
		}
		return nil
	}

	// Ролей нет - идем в БД
	caller, err := users.GetByID(ctx, callerID)
	if err != nil {
		if errors.Is(err, er.ErrUserNotFound) {
			return er.ErrUnauthenticated
		}
		return err
	}

	if !caller.HasRole(domain.RoleAdmin) {
		return er.ErrForbidden
	}
	return nil
}
