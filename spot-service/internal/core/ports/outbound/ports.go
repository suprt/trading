package outbound

import (
	"context"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type MarketRepository interface {
	List(ctx context.Context, roles []domain.Role, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error)
	ListAll(ctx context.Context, includeDeleted, includeDisabled bool, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error)
	GetByID(ctx context.Context, id domain.MarketID) (*domain.Market, error)
	GetByName(ctx context.Context, name string) (*domain.Market, error)
	Create(ctx context.Context, m *domain.Market) error
	UpdateDetails(ctx context.Context, m *domain.Market) error
	UpdateRoles(ctx context.Context, m *domain.Market) error
	SoftDelete(ctx context.Context, id domain.MarketID, deletedAt time.Time) error
}

type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type IDGenerator interface {
	New() (string, error)
}

type UserClient interface {
	GetUserRoles(ctx context.Context, userID domain.UserID) ([]domain.Role, int64, error)
}

type TokenIssuer interface {
	ParseAccess(token domain.AccessToken) (domain.UserID, []domain.Role, int64, error)
}

type MarketCache interface {
	GetByID(ctx context.Context, id domain.MarketID) (*domain.Market, error)
	SetByID(ctx context.Context, m *domain.Market) error
	InvalidateByID(ctx context.Context, id domain.MarketID) error

	AcquireLock(ctx context.Context, id domain.MarketID) (bool, error)
	IsLocked(ctx context.Context, id domain.MarketID) (bool, error)
	ReleaseLock(ctx context.Context, id domain.MarketID) error
}

type ErrorReporter interface {
	Report(ctx context.Context, err error, attrs map[string]string)
}

type IdempotencyStore interface {
	Get(ctx context.Context, scope string, key string) (*domain.IdempotencyRecord, error)
	Set(ctx context.Context, scope string, key string, rec *domain.IdempotencyRecord, ttl time.Duration) error
}

type RVStore interface {
	Get(ctx context.Context, userID domain.UserID) (rv int64, found bool, err error)
}

type OutboxRepository interface {
	Save(ctx context.Context, e *domain.OutboxEvent) error
	FetchPendingForUpdate(ctx context.Context, limit int) ([]*domain.OutboxEvent, error)
	MarkSent(ctx context.Context, id string, sentAt time.Time) error
	MarkFailed(ctx context.Context, id string, errMsg string, nextRetryAt time.Time, permanent bool) error
}

type EventPublisher interface {
	Publish(ctx context.Context, topic, key string, payload []byte, headers map[string]string) error
}
