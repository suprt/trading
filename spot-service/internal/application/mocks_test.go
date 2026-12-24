package application_test

import (
	"context"
	"sort"
	"time"

	"github.com/suprt/trading/spot-service/internal/core/domain"
	er "github.com/suprt/trading/spot-service/internal/core/errors"
)

// ==========================================
// MockUserClient
// ==========================================

// ==========================================
// MockMarketRepo
// ==========================================

type mockMarketRepo struct {
	markets map[domain.MarketID]*domain.Market
}

func newMockMarketRepo() *mockMarketRepo {
	return &mockMarketRepo{markets: make(map[domain.MarketID]*domain.Market)}
}

func (m *mockMarketRepo) List(ctx context.Context, roles []domain.Role, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error) {
	var result []*domain.Market
	for _, mk := range m.markets {
		// 1. Фильтрация по ролям (как в SQL)
		if !mk.AvailableFor(roles) {
			continue
		}

		// 2. Фильтрация по курсору (DESC)
		if afterID != "" {
			if mk.CreatedAt.After(afterCreatedAt) || (mk.CreatedAt.Equal(afterCreatedAt) && mk.ID >= afterID) {
				continue
			}
		}
		result = append(result, mk)
	}

	// 3. Сортировка DESC
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID > result[j].ID
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	// 4. Отрезаем limit
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (m *mockMarketRepo) ListAll(ctx context.Context, includeDeleted, includeDisabled bool, limit int, afterCreatedAt time.Time, afterID domain.MarketID) ([]*domain.Market, error) {
	var result []*domain.Market
	for _, mk := range m.markets {
		if !includeDeleted && mk.DeletedAt != nil {
			continue
		}
		if !includeDisabled && !mk.Enabled {
			continue
		}
		if afterID != "" {
			if mk.CreatedAt.After(afterCreatedAt) || (mk.CreatedAt.Equal(afterCreatedAt) && mk.ID >= afterID) {
				continue
			}
		}
		result = append(result, mk)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].ID > result[j].ID
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})

	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (m *mockMarketRepo) GetByID(_ context.Context, id domain.MarketID) (*domain.Market, error) {
	mk, ok := m.markets[id]
	if !ok {
		return nil, er.ErrMarketNotFound
	}
	return mk, nil
}

func (m *mockMarketRepo) GetByName(_ context.Context, name string) (*domain.Market, error) {
	for _, mk := range m.markets {
		if mk.Name == name {
			return mk, nil
		}
	}
	return nil, er.ErrMarketNotFound
}

func (m *mockMarketRepo) Create(_ context.Context, mk *domain.Market) error {
	for _, existing := range m.markets {
		if existing.Name == mk.Name {
			return er.ErrMarketNameTaken
		}
	}
	m.markets[mk.ID] = mk
	return nil
}

func (m *mockMarketRepo) UpdateDetails(_ context.Context, mk *domain.Market) error {
	if _, ok := m.markets[mk.ID]; !ok {
		return er.ErrMarketNotFound
	}
	for id, existing := range m.markets {
		if existing.Name == mk.Name && id != mk.ID {
			return er.ErrMarketNameTaken
		}
	}
	m.markets[mk.ID] = mk
	return nil
}

func (m *mockMarketRepo) UpdateRoles(_ context.Context, mk *domain.Market) error {
	if _, ok := m.markets[mk.ID]; !ok {
		return er.ErrMarketNotFound
	}
	m.markets[mk.ID] = mk
	return nil
}

func (m *mockMarketRepo) SoftDelete(_ context.Context, id domain.MarketID, deletedAt time.Time) error {
	mk, ok := m.markets[id]
	if !ok || mk.DeletedAt != nil {
		return er.ErrMarketNotFound
	}
	mk.DeletedAt = &deletedAt
	mk.UpdatedAt = deletedAt
	return nil
}

// ==========================================
// MockIDGenerator
// ==========================================

type mockIDGen struct {
	id string
}

func (m *mockIDGen) New() (string, error) {
	return m.id, nil
}

// ==========================================
// Хелперы
// ==========================================

func marketNames(markets []*domain.Market) []string {
	names := make([]string, len(markets))
	for i, m := range markets {
		names[i] = m.Name
	}
	return names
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

type mockErrorReporter struct{}

func (m *mockErrorReporter) Report(ctx context.Context, err error, attrs map[string]string) {}

type mockOutboxRepo struct {
	events []*domain.OutboxEvent
}

func newMockOutboxRepo() *mockOutboxRepo {
	return &mockOutboxRepo{}
}

func (m *mockOutboxRepo) Save(_ context.Context, e *domain.OutboxEvent) error {
	m.events = append(m.events, e)
	return nil
}

func (m *mockOutboxRepo) FetchPendingForUpdate(_ context.Context, limit int) ([]*domain.OutboxEvent, error) {
	var out []*domain.OutboxEvent
	for _, e := range m.events {
		if e.Status == domain.OutboxStatusPending {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *mockOutboxRepo) MarkSent(_ context.Context, id string, sentAt time.Time) error {
	for _, e := range m.events {
		if e.ID == id {
			e.Status = domain.OutboxStatusSent
			e.SentAt = &sentAt
			return nil
		}
	}
	return nil
}

func (m *mockOutboxRepo) MarkFailed(_ context.Context, id string, errMsg string, nextRetryAt time.Time, permanent bool) error {
	for _, e := range m.events {
		if e.ID == id {
			e.Attempts++
			e.LastError = &errMsg
			e.NextRetryAt = nextRetryAt
			if permanent {
				e.Status = domain.OutboxStatusFailed
			}
			return nil
		}
	}
	return nil
}

type mockUoW struct{}

func (m *mockUoW) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}
