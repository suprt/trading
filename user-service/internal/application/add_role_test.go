package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/user-service/internal/application"
	"github.com/suprt/trading/user-service/internal/core/auth"
	"github.com/suprt/trading/user-service/internal/core/domain"
	"github.com/suprt/trading/user-service/internal/core/dto"
	er "github.com/suprt/trading/user-service/internal/core/errors"
)

func setupRoleTest() (*mockUserRepo, *mockSessionRepo, *mockRolesVersionStore, *application.AddRoleUseCase, *application.RemoveRoleUseCase) {
	users := newMockUserRepo()
	sessions := newMockSessionRepo()
	rvStore := newMockRolesVersionStore()
	reporter := &mockErrorReporter{}
	uow := &mockUoW{}

	addUC := application.NewAddRoleUseCase(users, rvStore, reporter, uow)
	removeUC := application.NewRemoveRoleUseCase(users, sessions, rvStore, reporter, uow)
	return users, sessions, rvStore, addUC, removeUC
}

func createUser(t *testing.T, users *mockUserRepo, id domain.UserID, roles []domain.Role) {
	t.Helper()
	err := users.Create(context.Background(), &domain.User{
		ID:           id,
		Email:        string(id) + "@local",
		Username:     string(id),
		Roles:        roles,
		RolesVersion: 1,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	})
	if err != nil {
		t.Fatalf("failed to create user %s: %v", id, err)
	}
}

func TestAddRole_Success(t *testing.T) {
	users, _, rvStore, uc, _ := setupRoleTest()

	adminID := domain.UserID("admin")
	targetID := domain.UserID("user")
	createUser(t, users, adminID, []domain.Role{domain.RoleAdmin})
	createUser(t, users, targetID, []domain.Role{domain.RoleUser})

	ctx := auth.WithUserID(context.Background(), adminID)

	// Передаем CallerRoles, чтобы checkAdmin не ходил в БД (используем роли из токена)
	err := uc.AddRole(ctx, dto.AddRoleInput{
		CallerID:    adminID,
		CallerRoles: []domain.Role{domain.RoleAdmin},
		UserID:      targetID,
		Role:        domain.RoleTrader,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Проверяем, что rv обновился в Redis (было 1, стало 2)
	rv, found, _ := rvStore.Get(context.Background(), targetID)
	require.True(t, found)
	require.Equal(t, int64(2), rv)

	// (Опционально) проверяем, что роль действительно добавилась в репозиторий
	u, _ := users.GetByID(context.Background(), targetID)
	require.True(t, u.HasRole(domain.RoleTrader))
}

func TestAddRole_Forbidden(t *testing.T) {
	users, _, _, uc, _ := setupRoleTest()

	userID := domain.UserID("user")
	createUser(t, users, userID, []domain.Role{domain.RoleUser})
	createUser(t, users, "other", []domain.Role{domain.RoleUser})

	ctx := auth.WithUserID(context.Background(), userID)

	err := uc.AddRole(ctx, dto.AddRoleInput{
		CallerID: userID,
		UserID:   "other",
		Role:     domain.RoleAdmin,
	})
	if !errors.Is(err, er.ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestAddRole_Idempotent(t *testing.T) {
	users, _, _, uc, _ := setupRoleTest()

	adminID := domain.UserID("admin")
	targetID := domain.UserID("user")
	createUser(t, users, adminID, []domain.Role{domain.RoleAdmin})
	createUser(t, users, targetID, []domain.Role{domain.RoleUser, domain.RoleTrader})

	ctx := auth.WithUserID(context.Background(), adminID)

	err := uc.AddRole(ctx, dto.AddRoleInput{
		CallerID: adminID,
		UserID:   targetID,
		Role:     domain.RoleTrader,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	u, _ := users.GetByID(context.Background(), targetID)
	if u.RolesVersion != 1 {
		t.Fatalf("expected RolesVersion 1 (no change), got %d", u.RolesVersion)
	}
}

func TestAddRole_FallbackToDB(t *testing.T) {
	users, _, _, uc, _ := setupRoleTest()
	adminID := domain.UserID("admin")
	targetID := domain.UserID("user")
	createUser(t, users, adminID, []domain.Role{domain.RoleAdmin})
	createUser(t, users, targetID, []domain.Role{domain.RoleUser})

	err := uc.AddRole(context.Background(), dto.AddRoleInput{
		CallerID:    adminID,
		CallerRoles: nil,
		UserID:      targetID,
		Role:        domain.RoleTrader,
	})
	require.NoError(t, err)
}
