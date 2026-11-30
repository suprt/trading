package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type GetUserRolesInput struct {
	CallerID domain.UserID
	UserID   domain.UserID
}

type GetUserRolesOutput struct {
	Roles        []domain.Role
	RolesVersion int64
}
