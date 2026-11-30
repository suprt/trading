package application

import (
	"context"
	"errors"

	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
)

type GetSelfProfileUseCase struct {
	users outbound.UserRepository
}

func NewGetSelfProfileUseCase(users outbound.UserRepository) *GetSelfProfileUseCase {
	return &GetSelfProfileUseCase{users: users}
}

func (uc *GetSelfProfileUseCase) GetSelfProfile(ctx context.Context, in dto.GetSelfProfileInput) (*dto.GetSelfProfileOutput, error) {

	user, err := uc.users.GetByID(ctx, in.CallerID)
	if err != nil {
		if errors.Is(err, er.ErrUserNotFound) {
			// Если по токену не находит юзера -> токен не валидный
			return nil, er.ErrInvalidToken
		}
		return nil, err
	}

	return &dto.GetSelfProfileOutput{User: user}, nil
}
