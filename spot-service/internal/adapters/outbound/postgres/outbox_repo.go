package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	shareddb "github.com/suprt/trading/shared/db"
	"github.com/suprt/trading/spot-service/internal/core/domain"
)

type OutboxRepo struct {
	pool *pgxpool.Pool
}

func NewOutboxRepo(pool *pgxpool.Pool) *OutboxRepo {
	return &OutboxRepo{pool: pool}
}

func (r *OutboxRepo) Save(ctx context.Context, e *domain.OutboxEvent) error {
	db := shareddb.DBFromContext(ctx, r.pool)
	headersJSON, err := json.Marshal(e.Headers)
	if err != nil {
		return err
	}

	_, err = db.Exec(ctx, `
			INSERT INTO outbox_events (id, topic, message_key, event_type, payload, headers, status, attempts, 
					next_retry_at, created_at)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		e.ID, e.Topic, e.Key, e.EventType, e.Payload, headersJSON, string(domain.OutboxStatusPending), 0,
		e.NextRetryAt, e.CreatedAt)
	return err
}

func (r *OutboxRepo) FetchPendingForUpdate(ctx context.Context, limit int) ([]*domain.OutboxEvent, error) {
	db := shareddb.DBFromContext(ctx, r.pool)
	rows, err := db.Query(ctx, `
		SELECT id, topic, message_key, event_type, payload, headers, status, attempts, last_error, next_retry_at, created_at, sent_at
		FROM outbox_events
		WHERE status = 'pending' AND next_retry_at <= NOW()
		ORDER BY created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*domain.OutboxEvent
	for rows.Next() {
		var e domain.OutboxEvent
		var status string
		var headersJSON []byte
		if err := rows.Scan(
			&e.ID, &e.Topic, &e.Key, &e.EventType, &e.Payload, &headersJSON, &status,
			&e.Attempts, &e.LastError, &e.NextRetryAt, &e.CreatedAt, &e.SentAt); err != nil {
			return nil, err
		}
		e.Status = domain.OutboxStatus(status)
		if len(headersJSON) > 0 {
			if err := json.Unmarshal(headersJSON, &e.Headers); err != nil {
				return nil, err
			}
		}
		events = append(events, &e)
	}
	return events, rows.Err()
}

func (r *OutboxRepo) MarkSent(ctx context.Context, id string, sentAt time.Time) error {
	db := shareddb.DBFromContext(ctx, r.pool)
	_, err := db.Exec(ctx, `
		UPDATE outbox_events
		SET status = 'sent', sent_at = $2, last_error = NULL
		WHERE id = $1`, id, sentAt)
	return err
}

func (r *OutboxRepo) MarkFailed(ctx context.Context, id string, errMsg string, nextRetryAt time.Time, permanent bool) error {
	db := shareddb.DBFromContext(ctx, r.pool)
	status := domain.OutboxStatusPending
	if permanent {
		status = domain.OutboxStatusFailed
	}
	_, err := db.Exec(ctx, `
		UPDATE outbox_events
		SET status = $2, attempts = attempts + 1, last_error = $3, next_retry_at = $4
		WHERE id = $1`, id, string(status), errMsg, nextRetryAt)
	return err
}
