package application

import (
	"context"
	"time"

	"github.com/suprt/trading/user-service/internal/core/ports/outbound"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

type CleanupSessionsUseCase struct {
	sessions outbound.SessionRepository
	uow      outbound.UnitOfWork
}

var cleanupTracer = otel.Tracer("user-service/jobs")

func NewCleanupSessionsUseCase(sessions outbound.SessionRepository, uow outbound.UnitOfWork) *CleanupSessionsUseCase {
	return &CleanupSessionsUseCase{sessions: sessions, uow: uow}
}

func (uc *CleanupSessionsUseCase) CleanupExpired(ctx context.Context) (int64, error) {
	ctx, span := cleanupTracer.Start(ctx, "CleanupSessions.Run")
	defer span.End()

	var n int64
	err := uc.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		n, err = uc.sessions.DeleteExpired(ctx, time.Now())
		return err
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return 0, err
	}
	span.SetAttributes(attribute.Int64("sessions.deleted", n))
	return n, nil
}
