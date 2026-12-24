package inbound

import (
	"context"

	"github.com/suprt/trading/shared/events"
)

type MarketEventHandler interface {
	Handle(ctx context.Context, evt events.MarketDeactivatedEvent) error
}
