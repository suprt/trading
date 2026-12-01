package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/suprt/trading/user-service/internal/application"
	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
)

func TestRegister_Success(t *testing.T) {
	users := newMockUserRepo()
	creds := newMockCredentialsRepo()
	sessions := newMockSessionRepo()
	hasher := &mockHasher{hash: "hashed"}
	tokens := &mockTokenIssuer{access: "access-tok", refresh: "refresh-tok"}
	ids := &mockIDGen{id: "user-1"}
	uow := &mockUoW{}
	idemStore := newMockIdempotencyStore()
	reporter := &mockErrorReporter{}

	uc := application.NewRegisterUseCase(
		users, creds, sessions, hasher, tokens, ids, uow, idemStore, reporter,
		application.RegisterConfig{
			IdempotencyTTL: 10 * time.Minute,
			AccessTTL:      15 * time.Minute,
			RefreshTTL:     24 * time.Hour,
		},
	)

	out, err := uc.Register(context.Background(), dto.RegisterInput{
		Email:    "test@local",
		Username: "test_user",
		Password: "secret123",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.UserID != "user-1" {
		t.Fatalf("expected user-1, got %s", out.UserID)
	}
	if out.AccessToken != "access-tok" {
		t.Fatalf("expected access-tok, got %s", out.AccessToken)
	}
	if out.RefreshToken != "refresh-tok" {
		t.Fatalf("expected refresh-tok, got %s", out.RefreshToken)
	}
	if out.AccessExpiresIn != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("expected AccessExpiresIn=900, got %d", out.AccessExpiresIn)
	}

	// Проверяем, что юзер в репозитории
	u, err := users.GetByEmail(context.Background(), "test@local")
	if err != nil {
		t.Fatalf("user not found: %v", err)
	}
	if u.Username != "test_user" {
		t.Fatalf("expected test_user, got %s", u.Username)
	}

	if _, err := creds.GetByID(context.Background(), "user-1"); err != nil {
		t.Fatalf("credentials not saved: %v", err)
	}

	// Проверяем, что refresh-сессия сохранилась
	sess, err := sessions.GetByToken(context.Background(), out.RefreshToken)
	if err != nil {
		t.Fatalf("session not saved: %v", err)
	}
	if sess.UserID != "user-1" {
		t.Fatalf("expected session user-1, got %s", sess.UserID)
	}
}

func TestRegister_EmailTaken(t *testing.T) {
	users := newMockUserRepo()
	_ = users.Create(context.Background(), &domain.User{
		ID:       "existing",
		Email:    "taken@local",
		Username: "existing_user",
	})

	uc := application.NewRegisterUseCase(
		users, newMockCredentialsRepo(), newMockSessionRepo(),
		&mockHasher{}, &mockTokenIssuer{}, &mockIDGen{id: "new"},
		&mockUoW{}, newMockIdempotencyStore(), &mockErrorReporter{},
		application.RegisterConfig{
			IdempotencyTTL: 10 * time.Minute,
			AccessTTL:      15 * time.Minute,
			RefreshTTL:     24 * time.Hour,
		},
	)

	_, err := uc.Register(context.Background(), dto.RegisterInput{
		Email:    "taken@local",
		Username: "new_user",
		Password: "secret123",
	})
	if !errors.Is(err, er.ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}
}

func TestRegister_UsernameTaken(t *testing.T) {
	users := newMockUserRepo()
	_ = users.Create(context.Background(), &domain.User{
		ID:       "existing",
		Email:    "existing@local",
		Username: "taken_user",
	})

	uc := application.NewRegisterUseCase(
		users, newMockCredentialsRepo(), newMockSessionRepo(),
		&mockHasher{}, &mockTokenIssuer{}, &mockIDGen{id: "new"},
		&mockUoW{}, newMockIdempotencyStore(), &mockErrorReporter{},
		application.RegisterConfig{
			IdempotencyTTL: 10 * time.Minute,
			AccessTTL:      15 * time.Minute,
			RefreshTTL:     24 * time.Hour,
		},
	)

	_, err := uc.Register(context.Background(), dto.RegisterInput{
		Email:    "new@local",
		Username: "taken_user",
		Password: "secret123",
	})
	if !errors.Is(err, er.ErrUsernameTaken) {
		t.Fatalf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestRegister_Idempotency_CacheHit(t *testing.T) {
	users := newMockUserRepo()
	creds := newMockCredentialsRepo()
	sessions := newMockSessionRepo()
	tokens := &mockTokenIssuer{access: "access-tok", refresh: "refresh-tok"}
	idemStore := newMockIdempotencyStore()

	uc := application.NewRegisterUseCase(
		users, creds, sessions,
		&mockHasher{hash: "hashed"},
		tokens,
		&mockIDGen{id: "user-1"},
		&mockUoW{}, idemStore, &mockErrorReporter{},
		application.RegisterConfig{
			IdempotencyTTL: 10 * time.Minute,
			AccessTTL:      15 * time.Minute,
			RefreshTTL:     24 * time.Hour,
		},
	)

	in := dto.RegisterInput{
		Email:          "test@local",
		Username:       "test_user",
		Password:       "secret123",
		IdempotencyKey: "idem-key-1",
	}

	first, err := uc.Register(context.Background(), in)
	if err != nil {
		t.Fatalf("first register failed: %v", err)
	}

	// Меняем токены в моке — при попадании в кэш должны вернуться именно старые токены
	tokens.access = "another-access"
	tokens.refresh = "another-refresh"

	second, err := uc.Register(context.Background(), in)
	if err != nil {
		t.Fatalf("second register failed: %v", err)
	}

	if second.UserID != first.UserID {
		t.Fatalf("expected UserID %s, got %s", first.UserID, second.UserID)
	}
	if second.AccessToken != first.AccessToken {
		t.Fatalf("expected cached AccessToken %s, got %s", first.AccessToken, second.AccessToken)
	}
	if second.RefreshToken != first.RefreshToken {
		t.Fatalf("expected cached RefreshToken %s, got %s", first.RefreshToken, second.RefreshToken)
	}
	if second.AccessExpiresIn <= 0 || second.AccessExpiresIn > first.AccessExpiresIn {
		t.Fatalf("unexpected AccessExpiresIn: %d", second.AccessExpiresIn)
	}
	if len(sessions.data) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions.data))
	}
}

func TestRegister_Idempotency_Conflict(t *testing.T) {
	users := newMockUserRepo()
	creds := newMockCredentialsRepo()
	sessions := newMockSessionRepo()
	idemStore := newMockIdempotencyStore()

	uc := application.NewRegisterUseCase(
		users, creds, sessions,
		&mockHasher{hash: "hashed"},
		&mockTokenIssuer{access: "access-tok", refresh: "refresh-tok"},
		&mockIDGen{id: "user-1"},
		&mockUoW{}, idemStore, &mockErrorReporter{},
		application.RegisterConfig{
			IdempotencyTTL: 10 * time.Minute,
			AccessTTL:      15 * time.Minute,
			RefreshTTL:     24 * time.Hour,
		},
	)

	_, err := uc.Register(context.Background(), dto.RegisterInput{
		Email:          "test@local",
		Username:       "test_user",
		Password:       "secret123",
		IdempotencyKey: "idem-key-1",
	})
	if err != nil {
		t.Fatalf("first register failed: %v", err)
	}

	t.Run("different email", func(t *testing.T) {
		_, err := uc.Register(context.Background(), dto.RegisterInput{
			Email:          "other@local",
			Username:       "test_user",
			Password:       "secret123",
			IdempotencyKey: "idem-key-1",
		})
		if !errors.Is(err, er.ErrIdempotencyConflict) {
			t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
		}
	})

	t.Run("different password", func(t *testing.T) {
		_, err := uc.Register(context.Background(), dto.RegisterInput{
			Email:          "test@local",
			Username:       "test_user",
			Password:       "wrongpass123",
			IdempotencyKey: "idem-key-1",
		})
		if !errors.Is(err, er.ErrIdempotencyConflict) {
			t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
		}
	})
}
