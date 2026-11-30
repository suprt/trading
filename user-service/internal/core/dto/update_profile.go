package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type UpdateProfileInput struct {
	CallerID domain.UserID
	UserID   *domain.UserID
	Email    *string
	Username *string
}
