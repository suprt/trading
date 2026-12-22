package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type AdminResetPasswordUseCase struct {
	users   outbound.UserRepository
	cred    outbound.CredentialsRepository
	session outbound.SessionRepository
	hasher  outbound.PasswordHasher
	uow     outbound.UnitOfWork
}

func NewAdminResetPasswordUseCase(
	users outbound.UserRepository,
	cred outbound.CredentialsRepository,
	session outbound.SessionRepository,
	hasher outbound.PasswordHasher,
	uow outbound.UnitOfWork) *AdminResetPasswordUseCase {
	return &AdminResetPasswordUseCase{
		users:   users,
		cred:    cred,
		session: session,
		hasher:  hasher,
		uow:     uow,
	}
}

const tempPasswordLength = 16

func (uc *AdminResetPasswordUseCase) AdminResetPassword(ctx context.Context,
	in dto.AdminResetPasswordInput) (*dto.AdminResetPasswordOutput, error) {
	ctx, span := appTracer.Start(ctx, "AdminResetPasswordUseCase.AdminResetPassword")
	defer span.End()

	span.SetAttributes(
		attribute.String("caller.id", string(in.CallerID)),
		attribute.String("target.user_id", string(in.UserID)),
	)

	tempPass, err := generateTempPass(tempPasswordLength)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}

	err = uc.uow.Do(ctx, func(ctx context.Context) error {
		if err := checkAdmin(ctx, uc.users, in.CallerID, in.CallerRoles); err != nil {
			return err
		}

		if _, err := uc.users.GetByID(ctx, in.UserID); err != nil {
			return err
		}

		_, hashSpan := appTracer.Start(ctx, "bcrypt.Hash")
		hash, err := uc.hasher.Hash(tempPass)
		if err != nil {
			hashSpan.RecordError(err)
			hashSpan.SetStatus(codes.Error, err.Error())
		}
		hashSpan.End()
		if err != nil {
			return err
		}

		if err := uc.cred.Save(ctx, &domain.Credentials{
			UserID:       in.UserID,
			PasswordHash: hash,
		}); err != nil {
			return err
		}

		return uc.session.DeleteByUserID(ctx, in.UserID)
	})
	if err != nil {
		if errors.Is(err, er.ErrForbidden) ||
			errors.Is(err, er.ErrUnauthenticated) ||
			errors.Is(err, er.ErrUserNotFound) {
			span.SetAttributes(attribute.String("error.kind", "client"))
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		return nil, err
	}

	return &dto.AdminResetPasswordOutput{TemporaryPassword: tempPass}, nil

}

func generateTempPass(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
