package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"

	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type RegisterUseCase struct {
	users       outbound.UserRepository
	credentials outbound.CredentialsRepository
	sessions    outbound.SessionRepository
	hasher      outbound.PasswordHasher
	tokens      outbound.TokenIssuer
	ids         outbound.IDGenerator
	uow         outbound.UnitOfWork
	idemStore   outbound.IdempotencyStore
	idemTTL     time.Duration
	reporter    outbound.ErrorReporter
	accessTTL   time.Duration
	refreshTTL  time.Duration
}
type RegisterConfig struct {
	IdempotencyTTL time.Duration
	AccessTTL      time.Duration
	RefreshTTL     time.Duration
}

func NewRegisterUseCase(
	users outbound.UserRepository,
	credentials outbound.CredentialsRepository,
	sessions outbound.SessionRepository,
	hasher outbound.PasswordHasher,
	tokens outbound.TokenIssuer,
	ids outbound.IDGenerator,
	uow outbound.UnitOfWork,
	idemStore outbound.IdempotencyStore,
	reporter outbound.ErrorReporter,
	cfg RegisterConfig,
) *RegisterUseCase {

	idemTTL := cfg.IdempotencyTTL
	if cfg.AccessTTL > 0 && idemTTL > cfg.AccessTTL {
		idemTTL = cfg.AccessTTL
	}

	return &RegisterUseCase{
		users:       users,
		credentials: credentials,
		sessions:    sessions,
		hasher:      hasher,
		tokens:      tokens,
		ids:         ids,
		uow:         uow,
		idemStore:   idemStore,
		reporter:    reporter,
		idemTTL:     idemTTL,
		accessTTL:   cfg.AccessTTL,
		refreshTTL:  cfg.RefreshTTL,
	}
}

const registerIdemScope = "register"

func (r *RegisterUseCase) Register(ctx context.Context, in dto.RegisterInput) (*dto.RegisterOutput, error) {
	ctx, span := appTracer.Start(ctx, "RegisterUseCase.Register")
	defer span.End()
	span.SetAttributes(attribute.Bool("idempotency.key_present", in.IdempotencyKey != ""))

	var reqHash string
	if in.IdempotencyKey != "" {
		reqHash = hashRegisterInput(in)
		rec, err := r.idemStore.Get(ctx, registerIdemScope, in.IdempotencyKey)
		if err != nil {
			r.reporter.Report(ctx, err, map[string]string{
				"op":  "idempotency_get",
				"key": in.IdempotencyKey,
			})
		}

		if rec != nil {
			if rec.RequestHash != reqHash {
				span.SetAttributes(attribute.Bool("idempotency.conflict", true))
				return nil, er.ErrIdempotencyConflict
			}

			span.SetAttributes(attribute.Bool("idempotency.hit", true))
			expiresIn := int64(time.Until(rec.AccessExpiresAt).Seconds())
			if expiresIn < 0 {
				expiresIn = 0
			}
			return &dto.RegisterOutput{
				UserID:          domain.UserID(rec.UserID),
				AccessToken:     domain.AccessToken(rec.AccessToken),
				RefreshToken:    domain.RefreshToken(rec.RefreshToken),
				AccessExpiresIn: expiresIn,
			}, nil
		}
		span.SetAttributes(attribute.Bool("idempotency.hit", false))
	}

	out, accessExpiresAt, err := r.doRegister(ctx, in)
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	span.SetAttributes(attribute.String("user.id", string(out.UserID)))

	if in.IdempotencyKey != "" {
		rec := &domain.IdempotencyRecord{
			UserID:          string(out.UserID),
			RequestHash:     reqHash,
			AccessToken:     out.AccessToken.String(),
			RefreshToken:    out.RefreshToken.String(),
			AccessExpiresAt: accessExpiresAt,
		}
		if err := r.idemStore.Set(ctx, registerIdemScope, in.IdempotencyKey, rec, r.idemTTL); err != nil {
			r.reporter.Report(ctx, err, map[string]string{
				"op":  "idempotency_set",
				"key": in.IdempotencyKey,
			})
		}
	}
	return out, nil
}

func (r *RegisterUseCase) doRegister(ctx context.Context, in dto.RegisterInput) (*dto.RegisterOutput, time.Time, error) {
	_, err := r.users.GetByEmail(ctx, in.Email)
	if err == nil {
		return nil, time.Time{}, er.ErrEmailTaken
	}
	if !errors.Is(err, er.ErrUserNotFound) {
		return nil, time.Time{}, err
	}
	_, hashSpan := appTracer.Start(ctx, "bcrypt.Hash")
	hash, err := r.hasher.Hash(in.Password)
	if err != nil {
		hashSpan.RecordError(err)
		hashSpan.SetStatus(codes.Error, err.Error())
		hashSpan.End()
		return nil, time.Time{}, err
	}
	hashSpan.End()
	now := time.Now()
	id, err := r.ids.New()
	if err != nil {
		return nil, time.Time{}, err
	}

	user := &domain.User{
		ID:           domain.UserID(id),
		Email:        in.Email,
		Username:     in.Username,
		Roles:        []domain.Role{domain.RoleUser}, // всегда создаётся с User, другие роли могут быть выданы через AddRole
		RolesVersion: 1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	creds := &domain.Credentials{UserID: user.ID, PasswordHash: hash}

	var (
		access          domain.AccessToken
		refresh         domain.RefreshToken
		accessExpiresAt time.Time
	)

	err = r.uow.Do(ctx, func(ctx context.Context) error {
		if err := r.users.Create(ctx, user); err != nil {
			return err
		}
		if err := r.credentials.Save(ctx, creds); err != nil {
			return err
		}

		var err error
		access, err = r.tokens.IssueAccess(user.ID, user.Roles, user.RolesVersion)
		if err != nil {
			return err
		}
		accessExpiresAt = time.Now().Add(r.accessTTL)

		refresh, err = r.tokens.NewRefresh()
		if err != nil {
			return err
		}

		sessionNow := time.Now()
		session := &domain.RefreshSession{
			Token:     refresh,
			UserID:    user.ID,
			ExpiresAt: sessionNow.Add(r.refreshTTL),
			IssuedAt:  sessionNow,
		}
		return r.sessions.Save(ctx, session)
	})
	if err != nil {
		return nil, time.Time{}, err
	}

	return &dto.RegisterOutput{
		UserID:          user.ID,
		AccessToken:     access,
		RefreshToken:    refresh,
		AccessExpiresIn: int64(r.accessTTL.Seconds()),
	}, accessExpiresAt, nil
}

func hashRegisterInput(in dto.RegisterInput) string {
	h := sha256.New()
	writeField := func(s string) {
		lenStr := strconv.Itoa(len(s))
		_, _ = h.Write([]byte(lenStr))
		_, _ = h.Write([]byte(":"))
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte("|"))
	}
	writeField(in.Email)
	writeField(in.Username)
	writeField(in.Password)
	return hex.EncodeToString(h.Sum(nil))
}
