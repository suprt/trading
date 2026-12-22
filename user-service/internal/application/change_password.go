package application

import (
	"context"
	"errors"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type ChangePasswordUseCase struct {
	credentials outbound.CredentialsRepository
	sessions    outbound.SessionRepository
	hasher      outbound.PasswordHasher
	uow         outbound.UnitOfWork
}

func NewChangePasswordUseCase(
	credentials outbound.CredentialsRepository,
	sessions outbound.SessionRepository,
	hasher outbound.PasswordHasher,
	uow outbound.UnitOfWork,
) *ChangePasswordUseCase {
	return &ChangePasswordUseCase{
		credentials: credentials,
		sessions:    sessions,
		hasher:      hasher,
		uow:         uow,
	}
}

func (uc *ChangePasswordUseCase) ChangePassword(ctx context.Context, in dto.ChangePasswordInput) error {
	ctx, span := appTracer.Start(ctx, "ChangePasswordUseCase.ChangePassword")
	defer span.End()

	span.SetAttributes(attribute.String("user.id", string(in.CallerID)))

	err := uc.uow.Do(ctx, func(ctx context.Context) error {
		creds, err := uc.credentials.GetByID(ctx, in.CallerID)
		if err != nil {
			return err
		}
		_, cmpSpan := appTracer.Start(ctx, "bcrypt.Compare")
		cmpErr := uc.hasher.Compare(creds.PasswordHash, in.CurrentPassword)
		cmpSpan.End()
		if cmpErr != nil {
			return er.ErrInvalidCredentials
		}
		_, hashSpan := appTracer.Start(ctx, "bcrypt.Hash")
		newHash, err := uc.hasher.Hash(in.NewPassword)
		if err != nil {
			hashSpan.RecordError(err)
			hashSpan.SetStatus(codes.Error, err.Error())
		}
		hashSpan.End()
		if err != nil {
			return err
		}

		if err := uc.credentials.Save(ctx, &domain.Credentials{
			UserID:       in.CallerID,
			PasswordHash: newHash,
		}); err != nil {
			return err
		}

		return uc.sessions.DeleteByUserID(ctx, in.CallerID) //юзеру требуется перелогинится после смены пароля
	})
	
	if err != nil {
		if errors.Is(err, er.ErrInvalidCredentials) || errors.Is(err, er.ErrUserNotFound) {
			span.SetAttributes(attribute.String("error.kind", "client"))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return err
	}

	return nil
}
