package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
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

	tempPass, err := generateTempPass(tempPasswordLength)
	if err != nil {
		return nil, err
	}

	err = uc.uow.Do(ctx, func(ctx context.Context) error {
		if err := checkAdmin(ctx, uc.users, in.CallerID, in.CallerRoles); err != nil {
			return err
		}

		if _, err := uc.users.GetByID(ctx, in.UserID); err != nil {
			return err
		}

		hash, err := uc.hasher.Hash(tempPass)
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
