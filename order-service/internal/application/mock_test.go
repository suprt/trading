package application_test

import (
	"context"
	"time"

	"github.com/suprt/trading/order-service/internal/core/auth"
	"github.com/suprt/trading/order-service/internal/core/domain"
	er "github.com/suprt/trading/order-service/internal/core/errors"
	sharedtypes "github.com/suprt/trading/shared/types"
	"google.golang.org/genproto/googleapis/type/decimal"
	"google.golang.org/genproto/googleapis/type/money"
)

func ctxWithUser(id domain.UserID) context.Context {
	return auth.WithUserID(context.Background(), id)
}

// ==========================================
// MockOrderRepo
// ==========================================

type mockOrderRepo struct {
	orders map[domain.OrderID]*domain.Order
}

func (m *mockOrderRepo) CancelByMarketID(_ context.Context, marketID domain.MarketID, now time.Time) (int64, error) {
	var count int64
	for _, o := range m.orders {
		if o.MarketID == marketID && o.Status == domain.OrderStatusCreated {
			o.Status = domain.OrderStatusCancelled
			o.UpdatedAt = now
			count++
		}
	}
	return count, nil
}
func newMockOrderRepo() *mockOrderRepo {
	return &mockOrderRepo{orders: make(map[domain.OrderID]*domain.Order)}
}

func (m *mockOrderRepo) Create(_ context.Context, o *domain.Order) error {
	m.orders[o.ID] = o
	return nil
}

func (m *mockOrderRepo) GetByID(_ context.Context, id domain.OrderID) (*domain.Order, error) {
	o, ok := m.orders[id]
	if !ok {
		return nil, er.ErrOrderNotFound
	}
	return o, nil
}

func (m *mockOrderRepo) Cancel(_ context.Context, id domain.OrderID, userID *domain.UserID, now time.Time) (*domain.Order, bool, error) {
	o, ok := m.orders[id]
	if !ok {
		return nil, false, nil
	}
	if userID != nil && o.UserID != *userID {
		return nil, false, nil
	}
	if o.Status != domain.OrderStatusCreated {
		return nil, false, nil
	}
	o.Status = domain.OrderStatusCancelled
	o.UpdatedAt = now
	return o, true, nil
}

func (m *mockOrderRepo) ListAll(_ context.Context, userID *domain.UserID, limit int,
	_ time.Time, _ domain.OrderID) ([]*domain.Order, error) {
	var result []*domain.Order
	for _, o := range m.orders {
		if userID == nil || o.UserID == *userID {
			result = append(result, o)
		}
	}
	return result, nil
}

// ==========================================
// MockUserClient
// ==========================================

type mockUserClient struct {
	roles []domain.Role
	err   error
}

func (m *mockUserClient) GetUserRoles(_ context.Context, _ domain.UserID) ([]domain.Role, int64, error) {
	return m.roles, 1, m.err
}

// ==========================================
// MockSpotClient
// ==========================================

type mockSpotClient struct {
	market *domain.Market
	err    error
}

func (m *mockSpotClient) GetMarket(_ context.Context, _ domain.MarketID) (*domain.Market, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.market, nil
}

// ==========================================
// MockIDGen
// ==========================================

type mockIDGen struct {
	id string
}

func (m *mockIDGen) New() (string, error) {
	return m.id, nil
}

// ==========================================
// MockErrorReporter
// ==========================================

type mockErrorReporter struct{}

func (m *mockErrorReporter) Report(_ context.Context, _ error, _ map[string]string) {}

// ==========================================
// Хелперы
// ==========================================

func ptr[T any](v T) *T {
	return &v
}

func orderNames(orders []*domain.Order) []string {
	ids := make([]string, len(orders))
	for i, o := range orders {
		ids[i] = string(o.ID)
	}
	return ids
}

func usdt(units int64, nanos int32) sharedtypes.Money {
	return sharedtypes.MoneyFromProto(&money.Money{CurrencyCode: "USDT", Units: units, Nanos: nanos})
}

func dec(val string) sharedtypes.Decimal {
	return sharedtypes.DecimalFromProto(&decimal.Decimal{Value: val})
}

type mockIdempotencyStore struct {
	data map[string]*domain.IdempotencyRecord
}

func newMockIdempotencyStore() *mockIdempotencyStore {
	return &mockIdempotencyStore{data: make(map[string]*domain.IdempotencyRecord)}
}

func (m *mockIdempotencyStore) Get(_ context.Context, scope string, key string) (*domain.IdempotencyRecord, error) {
	return m.data[scope+":"+key], nil
}

func (m *mockIdempotencyStore) Set(_ context.Context, scope string, key string, rec *domain.IdempotencyRecord, _ time.Duration) error {
	m.data[scope+":"+key] = rec
	return nil
}

type mockInboxRepo struct {
	seen map[string]struct{}
}

func newMockInboxRepo() *mockInboxRepo {
	return &mockInboxRepo{seen: make(map[string]struct{})}
}

func (m *mockInboxRepo) TryInsert(_ context.Context, eventID string, _ string) (bool, error) {
	if _, exists := m.seen[eventID]; exists {
		return false, nil
	}
	m.seen[eventID] = struct{}{}
	return true, nil
}

type mockUoW struct{}

func (m *mockUoW) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
