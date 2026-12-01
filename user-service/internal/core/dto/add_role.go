package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type AddRoleInput struct {
	CallerID    domain.UserID
	CallerRoles []domain.Role
	UserID      domain.UserID
	Role        domain.Role
}
