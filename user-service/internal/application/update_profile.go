package application

import (
	"context"
	"time"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
)

type UpdateProfileUseCase struct {
	users outbound.UserRepository
	uow   outbound.UnitOfWork
}

func NewUpdateProfileUseCase(
	users outbound.UserRepository,
	uow outbound.UnitOfWork,
) *UpdateProfileUseCase {
	return &UpdateProfileUseCase{
		users: users,
		uow:   uow,
	}
}

func (uc *UpdateProfileUseCase) UpdateProfile(ctx context.Context, in dto.UpdateProfileInput) error {

	if in.UserID != nil && *in.UserID != in.CallerID {
		caller, err := uc.users.GetByID(ctx, in.CallerID)
		if err != nil {
			return err
		}
		if !caller.HasRole(domain.RoleAdmin) {
			return er.ErrForbidden
		}
	}

	targetID := in.CallerID
	if in.UserID != nil {
		targetID = *in.UserID
	}
	return uc.uow.Do(ctx, func(ctx context.Context) error {
		user, err := uc.users.GetByID(ctx, targetID)
		if err != nil {
			return err
		}

		if in.Email != nil {
			user.Email = *in.Email
		}
		if in.Username != nil {
			user.Username = *in.Username
		}
		user.UpdatedAt = time.Now()

		return uc.users.UpdateProfile(ctx, user)
	})
}
