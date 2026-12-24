package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/suprt/trading/spot-service/internal/application"
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type mockPublisher struct {
	err       error
	published int
}

func (p *mockPublisher) Publish(_ context.Context, _, _ string, _ []byte, _ map[string]string) error {
	if p.err != nil {
		return p.err
	}
	p.published++
	return nil
}

func TestOutboxRelay_ProcessBatch_Success(t *testing.T) {
	outbox := newMockOutboxRepo()
	pub := &mockPublisher{}
	relay := application.NewOutboxRelay(outbox, pub, &mockUoW{}, &mockErrorReporter{}, application.OutboxRelayConfig{
		BatchSize:   10,
		MaxAttempts: 3,
	})

	_ = outbox.Save(context.Background(), &domain.OutboxEvent{
		ID:          "evt-1",
		Topic:       "spot.market.events",
		Key:         "market-1",
		EventType:   "market.deleted",
		Payload:     []byte(`{}`),
		Status:      domain.OutboxStatusPending,
		NextRetryAt: time.Now(),
	})

	n, err := relay.ProcessBatch(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, n)
	require.Equal(t, 1, pub.published)
	require.Equal(t, domain.OutboxStatusSent, outbox.events[0].Status)
}

func TestOutboxRelay_ProcessBatch_RetryAndPermanentFail(t *testing.T) {
	outbox := newMockOutboxRepo()
	pub := &mockPublisher{err: errors.New("kafka down")}
	relay := application.NewOutboxRelay(outbox, pub, &mockUoW{}, &mockErrorReporter{}, application.OutboxRelayConfig{
		BatchSize:   10,
		MaxAttempts: 2,
	})

	_ = outbox.Save(context.Background(), &domain.OutboxEvent{
		ID:          "evt-1",
		Topic:       "spot.market.events",
		Key:         "market-1",
		EventType:   "market.deleted",
		Payload:     []byte(`{}`),
		Status:      domain.OutboxStatusPending,
		NextRetryAt: time.Now(),
	})

	// 1-я неудачная попытка -> остаётся pending
	n, err := relay.ProcessBatch(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, n)
	require.Equal(t, domain.OutboxStatusPending, outbox.events[0].Status)
	require.Equal(t, 1, outbox.events[0].Attempts)

	// 2-я неудачная попытка (достигли MaxAttempts=2) -> failed
	n, err = relay.ProcessBatch(context.Background())
	require.NoError(t, err)
	require.Equal(t, 0, n)
	require.Equal(t, domain.OutboxStatusFailed, outbox.events[0].Status)
	require.Equal(t, 2, outbox.events[0].Attempts)
}
