package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/suprt/trading/order-service/internal/core/ports/inbound"
	"github.com/suprt/trading/shared/events"
	sharedkafka "github.com/suprt/trading/shared/kafka"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

var consumerTracer = otel.Tracer("order-service/kafka")

type MarketConsumerConfig struct {
	MaxRetries int
}

type MarketConsumer struct {
	client     *kgo.Client
	handler    inbound.MarketEventHandler
	logger     *zap.Logger
	maxRetries int
}

func NewMarketConsumer(
	client *kgo.Client,
	handler inbound.MarketEventHandler,
	logger *zap.Logger,
	cfg MarketConsumerConfig,
) *MarketConsumer {
	return &MarketConsumer{
		client:     client,
		handler:    handler,
		logger:     logger,
		maxRetries: cfg.MaxRetries,
	}
}
func (c *MarketConsumer) Run(ctx context.Context) {
	for {
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return
		}
		if errs := fetches.Errors(); len(errs) > 0 {
			for _, fe := range errs {
				c.logger.Error("kafka fetch error",
					zap.String("op", "kafka_fetch"),
					zap.String("topic", fe.Topic),
					zap.Int32("partition", fe.Partition),
					zap.Error(fe.Err),
				)
			}
		}

		iter := fetches.RecordIter()
		for !iter.Done() {
			rec := iter.Next()
			c.processRecord(ctx, rec)
		}
	}
}

func (c *MarketConsumer) processRecord(ctx context.Context, rec *kgo.Record) {
	recCtx := sharedkafka.ExtractTraceContext(ctx, rec.Headers)
	recCtx, span := consumerTracer.Start(recCtx, "kafka.consume.market_events")
	defer span.End()

	span.SetAttributes(
		attribute.String("kafka.topic", rec.Topic),
		attribute.Int64("kafka.offset", rec.Offset),
		attribute.Int("kafka.partition", int(rec.Partition)),
	)

	evt, err := parseAndValidate(rec.Value)
	if err != nil {
		// Битое сообщение (poison pill) — ретраить бессмысленно, сразу в DLQ
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.Bool("kafka.dlq", true))
		if c.sendToDLQ(recCtx, rec, err, 0) {
			c.commit(recCtx, rec)
		}
		return
	}

	span.SetAttributes(
		attribute.String("event.id", evt.EventID),
		attribute.String("event.type", evt.EventType),
		attribute.String("market.id", evt.MarketID),
	)

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := c.handler.Handle(recCtx, evt); err == nil {
			c.commit(recCtx, rec)
			return
		} else {
			lastErr = err
			fields := append(traceFields(recCtx),
				zap.String("event_id", evt.EventID),
				zap.Int("attempt", attempt+1),
				zap.Error(err),
			)
			c.logger.Warn("failed to handle market event, retrying", fields...)
		}

		if attempt < c.maxRetries {
			backoff := time.Duration(100*(1<<attempt)) * time.Millisecond
			select {
			case <-ctx.Done():
				return // не коммитим — обработаем при следующем старте
			case <-time.After(backoff):
			}
		}
	}

	// Все ретраи исчерпаны -> отправляем в DLQ
	span.RecordError(lastErr)
	span.SetStatus(codes.Error, lastErr.Error())
	span.SetAttributes(attribute.Bool("kafka.dlq", true))
	if c.sendToDLQ(recCtx, rec, lastErr, c.maxRetries) {
		c.commit(ctx, rec)
	}
}

func parseAndValidate(data []byte) (events.MarketDeactivatedEvent, error) {
	var event events.MarketDeactivatedEvent
	if err := json.Unmarshal(data, &event); err != nil {
		return event, fmt.Errorf("invalid json: %w", err)
	}
	if _, err := uuid.Parse(event.EventID); err != nil {
		return event, fmt.Errorf("invalid event_id: %w", err)
	}
	if _, err := uuid.Parse(event.MarketID); err != nil {
		return event, fmt.Errorf("invalid market_id: %w", err)
	}
	if event.EventType != events.EventMarketDeleted && event.EventType != events.EventMarketDisabled {
		return event, errors.New("unsupported event_type: " + event.EventType)
	}
	return event, nil
}

func (c *MarketConsumer) sendToDLQ(ctx context.Context, orig *kgo.Record, reason error, retries int) bool {
	headers := append([]kgo.RecordHeader{}, orig.Headers...)
	headers = append(headers,
		kgo.RecordHeader{Key: "x-error", Value: []byte(reason.Error())},
		kgo.RecordHeader{Key: "x-original-topic", Value: []byte(orig.Topic)},
		kgo.RecordHeader{Key: "x-retry-count", Value: []byte(strconv.Itoa(retries))},
		kgo.RecordHeader{Key: "x-failed-at", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
	)
	dlqRec := &kgo.Record{
		Topic:   events.TopicMarketEventsDLQ,
		Key:     orig.Key,
		Value:   orig.Value,
		Headers: headers,
	}
	if err := c.client.ProduceSync(ctx, dlqRec).FirstErr(); err != nil {

		fields := append(traceFields(ctx),
			zap.String("op", "kafka_dlq_produce_failed"),
			zap.String("dlq_topic", events.TopicMarketEventsDLQ),
			zap.String("original_topic", orig.Topic),
			zap.Int32("partition", orig.Partition),
			zap.Int64("offset", orig.Offset),
			zap.Error(err),
		)
		c.logger.Error("failed to send message to DLQ", fields...)
		return false
	}

	fields := append(traceFields(ctx),
		zap.String("op", "kafka_sent_to_dlq"),
		zap.String("dlq_topic", events.TopicMarketEventsDLQ),
		zap.String("original_topic", orig.Topic),
		zap.Int32("partition", orig.Partition),
		zap.Int64("offset", orig.Offset),
		zap.Int("retries", retries),
		zap.Error(reason),
	)
	c.logger.Error("message sent to DLQ", fields...)
	return true
}

func (c *MarketConsumer) commit(ctx context.Context, rec *kgo.Record) {
	if err := c.client.CommitRecords(ctx, rec); err != nil {
		fields := append(traceFields(ctx),
			zap.String("op", "kafka_commit_failed"),
			zap.String("topic", rec.Topic),
			zap.Int32("partition", rec.Partition),
			zap.Int64("offset", rec.Offset),
			zap.Error(err),
		)
		c.logger.Error("failed to commit kafka offset", fields...)
	}
}
func traceFields(ctx context.Context) []zap.Field {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return nil
	}
	return []zap.Field{
		zap.String("trace_id", sc.TraceID().String()),
		zap.String("span_id", sc.SpanID().String()),
	}
}
