package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/order-service/internal/application"
	"github.com/suprt/trading/order-service/internal/core/domain"
	"github.com/suprt/trading/shared/events"
)

func TestHandleMarketDeactivated_CancelsOnlyCreatedOrders(t *testing.T) {
	orders := newMockOrderRepo()
	inbox := newMockInboxRepo()
	uc := application.NewHandleMarketDeactivatedUseCase(inbox, orders, &mockUoW{})

	orders.orders["o-created"] = &domain.Order{ID: "o-created", MarketID: "m-1", Status: domain.OrderStatusCreated}
	orders.orders["o-filled"] = &domain.Order{ID: "o-filled", MarketID: "m-1", Status: domain.OrderStatusFilled}
	orders.orders["o-other"] = &domain.Order{ID: "o-other", MarketID: "m-2", Status: domain.OrderStatusCreated}

	evt := events.MarketDeactivatedEvent{
		EventID:    "evt-1",
		EventType:  events.EventMarketDeleted,
		OccurredAt: time.Now(),
		MarketID:   "m-1",
	}

	require.NoError(t, uc.Handle(context.Background(), evt))
	require.Equal(t, domain.OrderStatusCancelled, orders.orders["o-created"].Status)
	require.Equal(t, domain.OrderStatusFilled, orders.orders["o-filled"].Status)
	require.Equal(t, domain.OrderStatusCreated, orders.orders["o-other"].Status)
}

func TestHandleMarketDeactivated_IdempotentDuplicate(t *testing.T) {
	orders := newMockOrderRepo()
	inbox := newMockInboxRepo()
	uc := application.NewHandleMarketDeactivatedUseCase(inbox, orders, &mockUoW{})

	evt := events.MarketDeactivatedEvent{
		EventID:    "evt-dup",
		EventType:  events.EventMarketDisabled,
		OccurredAt: time.Now(),
		MarketID:   "m-1",
	}

	// Первая обработка запоминает evt-dup в inbox
	require.NoError(t, uc.Handle(context.Background(), evt))

	// Появляется новый ордер на том же рынке, а Kafka присылает дубликат того же события
	orders.orders["o-new"] = &domain.Order{ID: "o-new", MarketID: "m-1", Status: domain.OrderStatusCreated}
	require.NoError(t, uc.Handle(context.Background(), evt))

	// Дубликат пропущен — новый ордер НЕ затронут
	require.Equal(t, domain.OrderStatusCreated, orders.orders["o-new"].Status)
}
