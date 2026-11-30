package dto

import "github.com/suprt/trading/user-service/internal/core/domain"

type GetSelfProfileInput struct {
	CallerID domain.UserID
}

type GetSelfProfileOutput struct {
	User *domain.User
}
