package events

import "time"

const (
	TopicMarketEvents    = "spot.market.events"
	TopicMarketEventsDLQ = "spot.market.events.dlq"

	EventMarketDeleted  = "market.deleted"
	EventMarketDisabled = "market.disabled"
)

type MarketDeactivatedEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	OccurredAt time.Time `json:"occurred_at"`
	MarketID   string    `json:"market_id"`
}
