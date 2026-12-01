package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type UpdateProfileInput struct {
	CallerID    domain.UserID
	CallerRoles []domain.Role
	UserID      *domain.UserID
	Email       *string
	Username    *string
}
