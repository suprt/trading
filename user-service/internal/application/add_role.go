package application

import (
	"context"
	"time"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
)

type AddRoleUseCase struct {
	users    outbound.UserRepository
	rvStore  outbound.RolesVersionStore
	reporter outbound.ErrorReporter
	uow      outbound.UnitOfWork
}

func NewAddRoleUseCase(users outbound.UserRepository, rvStore outbound.RolesVersionStore,
	reporter outbound.ErrorReporter, uow outbound.UnitOfWork) *AddRoleUseCase {
	return &AddRoleUseCase{
		users:    users,
		rvStore:  rvStore,
		reporter: reporter,
		uow:      uow}
}

func (uc *AddRoleUseCase) AddRole(ctx context.Context, in dto.AddRoleInput) error {

	var (
		target  = &domain.User{}
		updated bool
	)

	err := uc.uow.Do(ctx, func(ctx context.Context) error {
		if err := checkAdmin(ctx, uc.users, in.CallerID, in.CallerRoles); err != nil {
			return err
		}
		var err error
		target, err = uc.users.GetByID(ctx, in.UserID)
		if err != nil {
			return err
		}

		if target.HasRole(in.Role) {
			return nil
		}

		target.Roles = append(target.Roles, in.Role)
		target.RolesVersion++
		target.UpdatedAt = time.Now()

		if err := uc.users.UpdateRoles(ctx, target); err != nil {
			return err
		}
		updated = true
		return nil
	})

	if err != nil {
		return err
	}

	if updated {
		if err := uc.rvStore.Set(ctx, target.ID, target.RolesVersion); err != nil {
			uc.reporter.Report(ctx, err, map[string]string{
				"op":      "rv_store_set",
				"user_id": string(target.ID),
			})
		}
	}
	return nil
}
