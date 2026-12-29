package db

import (
	"errors"
	"sync"

	"github.com/jmoiron/sqlx"
)

// Pool provides separate read and write database connections.
//
// For SQLite with WAL mode, this enables concurrent reads while serializing
// writes through a single connection. Factory-created writer transactions acquire
// the writer at BEGIN, including transactions which only read. Independent writers
// can contend; the separate reader pool supports concurrent WAL snapshots.
//
// For PostgreSQL, both Writer and Reader return the same *sqlx.DB since pgx
// handles connection pooling internally.
type Pool struct {
	writer     *sqlx.DB
	reader     *sqlx.DB
	afterClose func() error
	closeOnce  sync.Once
	closeErr   error
}

// NewPool creates a Pool from separate writer and reader connections.
func NewPool(writer, reader *sqlx.DB) *Pool {
	return &Pool{writer: writer, reader: reader}
}

// NewPoolWithCloseHook creates a Pool whose hook runs after both connection
// pools close. The hook runs once, including when Close is called repeatedly.
func NewPoolWithCloseHook(writer, reader *sqlx.DB, afterClose func() error) *Pool {
	return &Pool{writer: writer, reader: reader, afterClose: afterClose}
}

// Writer returns the connection pool used for INSERT, UPDATE, DELETE, and
// transactions. For SQLite this is limited to a single connection.
func (p *Pool) Writer() *sqlx.DB { return p.writer }

// Reader returns the connection pool used for SELECT queries. For SQLite
// this opens multiple read-only connections that can operate concurrently
// with the writer via WAL snapshots.
func (p *Pool) Reader() *sqlx.DB { return p.reader }

// Close closes both the writer and reader pools.
func (p *Pool) Close() error {
	p.closeOnce.Do(func() {
		var closeErrs []error
		closeErrs = append(closeErrs, p.writer.Close())
		// Avoid double-close when both pools share the same *sqlx.DB (Postgres).
		if p.reader != p.writer {
			closeErrs = append(closeErrs, p.reader.Close())
		}
		if p.afterClose != nil {
			closeErrs = append(closeErrs, p.afterClose())
		}
		p.closeErr = errors.Join(closeErrs...)
	})
	return p.closeErr
}
