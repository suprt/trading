package application

import (
	"context"
	"time"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type RemoveRoleUseCase struct {
	users    outbound.UserRepository
	ses      outbound.SessionRepository
	rvStore  outbound.RolesVersionStore
	reporter outbound.ErrorReporter
	uow      outbound.UnitOfWork
}

func NewRemoveRoleUseCase(
	users outbound.UserRepository,
	ses outbound.SessionRepository,
	rvStore outbound.RolesVersionStore,
	reporter outbound.ErrorReporter,
	uow outbound.UnitOfWork,
) *RemoveRoleUseCase {
	return &RemoveRoleUseCase{
		users:    users,
		ses:      ses,
		rvStore:  rvStore,
		reporter: reporter,
		uow:      uow,
	}
}

func (uc *RemoveRoleUseCase) RemoveRole(ctx context.Context, in dto.RemoveRoleInput) error {
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(
		attribute.String("target.user_id", string(in.UserID)),
		attribute.String("role.name", string(in.Role)),
	)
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

		if !target.HasRole(in.Role) {
			return nil
		}

		newRoles := make([]domain.Role, 0, len(target.Roles))
		for _, role := range target.Roles {
			if role != in.Role {
				newRoles = append(newRoles, role)
			}
		}

		target.Roles = newRoles
		target.RolesVersion++
		target.UpdatedAt = time.Now()

		if err := uc.users.UpdateRoles(ctx, target); err != nil {
			return err
		}

		//Понижение - принудительный релогин, удаляем рефреш токен
		if err := uc.ses.DeleteByUserID(ctx, target.ID); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return err
	}
	span.SetAttributes(attribute.Bool("role.updated", updated))
	if updated {
		if err := uc.rvStore.Set(ctx, target.ID, target.RolesVersion); err != nil {
			span.SetAttributes(attribute.Bool("rv.sync_failed", true))
			uc.reporter.Report(ctx, err, map[string]string{
				"op":      "rv_store_set",
				"user_id": string(target.ID),
			})
		}
	}
	return nil
}
