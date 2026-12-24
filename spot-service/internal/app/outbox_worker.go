package app

import (
	"context"
	"sync"
	"time"

	"github.com/suprt/trading/spot-service/internal/application"
	spotconfig "github.com/suprt/trading/spot-service/internal/infrastructure/config"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type outboxWorkerParams struct {
	fx.In
	LC     fx.Lifecycle
	Cfg    spotconfig.Config
	Relay  *application.OutboxRelay
	Logger *zap.Logger
}

func RunOutboxWorker(p outboxWorkerParams) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	if p.Cfg.Outbox.PollInterval <= 0 {
		p.Cfg.Outbox.PollInterval = time.Second
	}
	p.LC.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ticker := time.NewTicker(p.Cfg.Outbox.PollInterval)
				defer ticker.Stop()

				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						n, err := p.Relay.ProcessBatch(ctx)
						if err != nil {
							if ctx.Err() != nil {
								return
							}
							p.Logger.Error("outbox relay failed", zap.Error(err))
							continue
						}
						if n > 0 {
							p.Logger.Debug("outbox relay sent events", zap.Int("count", n))
						}
					}
				}
			}()
			return nil
		},
		OnStop: func(_ context.Context) error {
			cancel()
			wg.Wait()
			return nil
		},
	})
}
