package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	shareddb "github.com/suprt/trading/shared/db"
)

type InboxRepo struct {
	pool *pgxpool.Pool
}

func NewInboxRepo(pool *pgxpool.Pool) *InboxRepo {
	return &InboxRepo{pool: pool}
}

func (r *InboxRepo) TryInsert(ctx context.Context, eventID string, eventType string) (bool, error) {
	db := shareddb.DBFromContext(ctx, r.pool)
	res, err := db.Exec(ctx, `
		INSERT INTO inbox_events (event_id, event_type)
		VALUES ($1, $2)
		ON CONFLICT (event_id) DO NOTHING`,
		eventID, eventType,
	)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}
