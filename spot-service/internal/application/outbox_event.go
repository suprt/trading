package application

import (
	"context"
	"encoding/json"
	"time"

	"github.com/suprt/trading/shared/events"
	sharedkafka "github.com/suprt/trading/shared/kafka"
	"github.com/suprt/trading/spot-service/internal/core/domain"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
)

func buildMarketDeactivatedOutbox(
	ctx context.Context,
	ids outbound.IDGenerator,
	marketID domain.MarketID,
	eventType string,
	now time.Time,
) (*domain.OutboxEvent, error) {
	eventID, err := ids.New()
	if err != nil {
		return nil, err
	}

	payload, err := json.Marshal(events.MarketDeactivatedEvent{
		EventID:    eventID,
		EventType:  eventType,
		OccurredAt: now.UTC(),
		MarketID:   string(marketID),
	})
	if err != nil {
		return nil, err
	}

	headers := map[string]string{
		"event_id":   eventID,
		"event_type": eventType,
	}
	sharedkafka.InjectTraceHeaders(ctx, headers)

	return &domain.OutboxEvent{
		ID:          eventID,
		Topic:       events.TopicMarketEvents,
		Key:         string(marketID),
		EventType:   eventType,
		Payload:     payload,
		Headers:     headers,
		Status:      domain.OutboxStatusPending,
		NextRetryAt: now,
		CreatedAt:   now,
	}, nil
}
