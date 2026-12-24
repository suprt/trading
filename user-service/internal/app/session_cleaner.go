package app

import (
	"context"
	"sync"
	"time"

	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	userconfig "github.com/suprt/trading/user-service/internal/infrastructure/config"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

type sessionCleanerParams struct {
	fx.In
	LC      fx.Lifecycle
	Cfg     userconfig.Config
	Cleanup outbound.Cleaner
	Logger  *zap.Logger
}

func RunSessionCleaner(p sessionCleanerParams) {
	if !p.Cfg.Sessions.CleanupEnabled {
		p.Logger.Info("session cleaner disabled")
		return
	}

	interval := p.Cfg.Sessions.CleanupInterval
	timeout := p.Cfg.Timeouts.SessionCleanup

	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	p.LC.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ticker := time.NewTicker(interval)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						runCtx, cancel := context.WithTimeout(context.Background(), timeout)
						n, err := p.Cleanup.CleanupExpired(runCtx)
						cancel()
						if err != nil {
							p.Logger.Warn("session cleanup failed", zap.Error(err))
							continue
						}
						if n > 0 {
							p.Logger.Info("expired sessions cleaned", zap.Int64("count", n))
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
