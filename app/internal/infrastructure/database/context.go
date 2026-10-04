package database

import (
	"context"
	"database/sql"
)

type ContextualQueryExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type queryExecutorWithContext struct {
	context context.Context
	q       ContextualQueryExecutor
}

// WithContext binds existing database operations to the lifecycle of a caller.
func WithContext(ctx context.Context, q ContextualQueryExecutor) QueryExecutor {
	return queryExecutorWithContext{context: ctx, q: q}
}

func (q queryExecutorWithContext) Exec(query string, args ...any) (sql.Result, error) {
	return q.q.ExecContext(q.context, query, args...)
}

func (q queryExecutorWithContext) Query(query string, args ...any) (*sql.Rows, error) {
	return q.q.QueryContext(q.context, query, args...)
}

func (q queryExecutorWithContext) QueryRow(query string, args ...any) *sql.Row {
	return q.q.QueryRowContext(q.context, query, args...)
}
