package application

import (
	"context"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
)

type GetUserByIDUseCase struct {
	users outbound.UserRepository
}

func NewGetUserByIDUseCase(users outbound.UserRepository) *GetUserByIDUseCase {
	return &GetUserByIDUseCase{users: users}
}

func (uc *GetUserByIDUseCase) GetUserByID(ctx context.Context, in dto.GetUserByIDInput) (*dto.GetUserByIDOutput, error) {

	var target *domain.User
	if err := checkAdmin(ctx, uc.users, in.CallerID, in.CallerRoles); err != nil {
		return nil, err
	}

	target, err := uc.users.GetByID(ctx, in.UserID)
	if err != nil {
		return nil, err // NotFound - можем сообщить админу, что юзера нет
	}

	return &dto.GetUserByIDOutput{User: target}, nil
}
