package db

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

// Queryer is the read boundary shared by *sqlx.DB and *sqlx.Tx. It exists so
// stores can run their ordinary SQL on a guarded transaction when one is bound
// to the context, and on their own reader pool otherwise.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryxContext(ctx context.Context, query string, args ...any) (*sqlx.Rows, error)
	QueryRowxContext(ctx context.Context, query string, args ...any) *sqlx.Row
}

type authorityReaderKey struct{}

type authorityReader struct {
	pool   *sql.DB
	reader Queryer
}

// WithAuthorityReader binds reader to ctx for reads that must share the
// guarded transaction's connection. The binding is scoped to pool, so a store
// reading through a different pool keeps its own reader.
func WithAuthorityReader(ctx context.Context, pool *sqlx.DB, reader Queryer) context.Context {
	if ctx == nil || pool == nil || pool.DB == nil || reader == nil {
		return ctx
	}
	return context.WithValue(ctx, authorityReaderKey{}, authorityReader{pool: pool.DB, reader: reader})
}

// AuthorityReader returns the reader bound to ctx when its originating pool
// matches pool. A nil result means the caller keeps its ordinary reader.
func AuthorityReader(ctx context.Context, pool *sqlx.DB) Queryer {
	if ctx == nil || pool == nil || pool.DB == nil {
		return nil
	}
	bound, ok := ctx.Value(authorityReaderKey{}).(authorityReader)
	if !ok || bound.pool != pool.DB {
		return nil
	}
	return bound.reader
}

// QueryerFor selects the context-bound authority reader for pool when one is
// present, and the pool itself otherwise. Stores keep their own SQL, rebinding
// and row handling; only the connection changes.
func QueryerFor(ctx context.Context, pool *sqlx.DB) Queryer {
	if reader := AuthorityReader(ctx, pool); reader != nil {
		return reader
	}
	return pool
}
