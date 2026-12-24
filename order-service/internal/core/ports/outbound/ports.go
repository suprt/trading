package outbound

import (
	"context"
	"time"

	"github.com/suprt/trading/order-service/internal/core/domain"
)

type OrderRepository interface {
	Create(ctx context.Context, o *domain.Order) error
	GetByID(ctx context.Context, id domain.OrderID) (*domain.Order, error)
	// Cancel возвращает (order, true, nil) при успехе, (nil, false, nil) если строка не обновлена.
	Cancel(ctx context.Context, id domain.OrderID, userID *domain.UserID, now time.Time) (*domain.Order, bool, error)
	ListAll(ctx context.Context, userID *domain.UserID, limit int, afterCreatedAt time.Time, afterID domain.OrderID) ([]*domain.Order, error)
	CancelByMarketID(ctx context.Context, marketID domain.MarketID, now time.Time) (int64, error)
}

type UserClient interface {
	GetUserRoles(ctx context.Context, userID domain.UserID) ([]domain.Role, int64, error)
}

type SpotClient interface {
	GetMarket(ctx context.Context, marketID domain.MarketID) (*domain.Market, error)
}

type TokenIssuer interface {
	ParseAccess(token domain.AccessToken) (domain.UserID, []domain.Role, int64, error)
}

type IDGenerator interface {
	New() (string, error)
}

type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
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

type InboxRepository interface {
	// TryInsert возвращает (true, nil), если событие новое, и (false, nil), если уже обработано.
	TryInsert(ctx context.Context, eventID string, eventType string) (bool, error)
}
