package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var uowTracer = otel.Tracer("shared/db")

type UoW struct {
	pool     *pgxpool.Pool
	reporter ErrorReporter
}
type ErrorReporter interface {
	Report(ctx context.Context, err error, attrs map[string]string)
}

func NewUoW(pool *pgxpool.Pool, reporter ErrorReporter) *UoW {
	return &UoW{pool: pool, reporter: reporter}
}

func (u *UoW) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	ctx, span := uowTracer.Start(ctx, "uow.Do")
	defer span.End()
	tx, err := u.pool.Begin(ctx)
	if err != nil {
		return err
	}

	defer func() {
		bgCtx := context.WithoutCancel(ctx)
		if r := recover(); r != nil {
			span.RecordError(fmt.Errorf("panic: %v", r))
			span.SetStatus(codes.Error, "panic")
			if rbErr := tx.Rollback(bgCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				u.reporter.Report(bgCtx, rbErr, map[string]string{
					"op": "uow_rollback_after_panic",
				})
			}
			panic(r) //пробрасываем панику дальше - panic interceptor поймает и логирует её
		}

		if rbErr := tx.Rollback(context.Background()); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			u.reporter.Report(context.Background(), rbErr, map[string]string{
				"op": "uow_rollback",
			})
		}
	}()

	ctx = WithTx(ctx, tx)

	if err := fn(ctx); err != nil {
		span.RecordError(err)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return err
	}
	return nil
}

type txKey struct{}

func WithTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

func TxFromContext(ctx context.Context) (pgx.Tx, bool) {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	return tx, ok
}

func DBFromContext(ctx context.Context, pool *pgxpool.Pool) DBTX {
	if tx, ok := TxFromContext(ctx); ok {
		return tx
	}
	return pool
}
