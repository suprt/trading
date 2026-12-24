package application

import (
	"context"
	"math"
	"time"

	sharedkafka "github.com/suprt/trading/shared/kafka"
	"github.com/suprt/trading/spot-service/internal/core/ports/outbound"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

var outboxTracer = otel.Tracer("spot-service/outbox")

type OutboxRelayConfig struct {
	BatchSize   int
	MaxAttempts int
}

type OutboxRelay struct {
	outbox      outbound.OutboxRepository
	publisher   outbound.EventPublisher
	uow         outbound.UnitOfWork
	reporter    outbound.ErrorReporter
	batchSize   int
	maxAttempts int
}

func NewOutboxRelay(
	outbox outbound.OutboxRepository,
	publisher outbound.EventPublisher,
	uow outbound.UnitOfWork,
	reporter outbound.ErrorReporter,
	cfg OutboxRelayConfig,
) *OutboxRelay {
	return &OutboxRelay{
		outbox:      outbox,
		publisher:   publisher,
		uow:         uow,
		reporter:    reporter,
		batchSize:   cfg.BatchSize,
		maxAttempts: cfg.MaxAttempts,
	}
}

func (r *OutboxRelay) ProcessBatch(ctx context.Context) (int, error) {
	sent := 0
	err := r.uow.Do(ctx, func(ctx context.Context) error {
		events, err := r.outbox.FetchPendingForUpdate(ctx, r.batchSize)
		if err != nil {
			return err
		}
		for _, e := range events {
			headers := make([]kgo.RecordHeader, 0, len(e.Headers))
			for k, v := range e.Headers {
				headers = append(headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
			}
			eventCtx := sharedkafka.ExtractTraceContext(ctx, headers)
			eventCtx, span := outboxTracer.Start(eventCtx, "outbox.publish")
			span.SetAttributes(
				attribute.String("event.id", e.ID),
				attribute.String("event.type", e.EventType),
				attribute.String("kafka.topic", e.Topic),
			)

			pubErr := r.publisher.Publish(eventCtx, e.Topic, e.Key, e.Payload, e.Headers)
			if pubErr != nil {
				attempts := e.Attempts + 1
				permanent := attempts >= r.maxAttempts
				backoff := time.Duration(math.Min(60, math.Pow(2, float64(attempts)))) * time.Second
				span.RecordError(pubErr)
				span.SetStatus(codes.Error, pubErr.Error())
				span.SetAttributes(attribute.Bool("outbox.permanent_failure", permanent))
				span.End()

				r.reporter.Report(eventCtx, pubErr, map[string]string{
					"op":       "outbox_publish",
					"event_id": e.ID,
				})

				if err := r.outbox.MarkFailed(ctx, e.ID, pubErr.Error(), time.Now().Add(backoff), permanent); err != nil {
					return err
				}
				continue
			}

			if err := r.outbox.MarkSent(ctx, e.ID, time.Now()); err != nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
				span.End()
				return err
			}
			span.End()
			sent++
		}
		return nil

	})
	return sent, err
}
