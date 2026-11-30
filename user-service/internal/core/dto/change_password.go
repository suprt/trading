package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type ChangePasswordInput struct {
	CallerID        domain.UserID
	CurrentPassword string
	NewPassword     string
}
