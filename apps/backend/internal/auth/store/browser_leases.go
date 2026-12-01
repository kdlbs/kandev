package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const (
	BrowserLeaseMaxAge          = 90 * 24 * time.Hour
	browserLeaseConfirmationTTL = 10 * time.Minute
)

var ErrBrowserLeaseRequired = errors.New("auth: confirmed browser lease required")

type BrowserOwner struct {
	Revision   int64     `db:"revision"`
	SessionID  string    `db:"session_id"`
	LeaseUntil time.Time `db:"lease_until"`
	Revoked    bool      `db:"revoked"`
}

// IssueBrowserLease assumes the transport has checked browser binding and slot
// residue. It never advances the confirmed deadline or changes credentials.
func (s *Store) IssueBrowserLease(ctx context.Context, ownerID string, now time.Time) (string, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_browser_owners (id, lease_until)
		VALUES (?, ?) ON CONFLICT (id) DO NOTHING`), ownerID, time.Unix(0, 0).UTC())
	if err != nil {
		return "", err
	}
	owner, err := lockBrowserOwner(ctx, tx, ownerID)
	if err != nil {
		return "", err
	}
	if owner.Revoked {
		return "", ErrBrowserLeaseRequired
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_browser_leases WHERE owner_id = ? AND confirm_until <= ?`), ownerID, now)
	if err != nil {
		return "", err
	}
	leaseID := uuid.NewString()
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_browser_leases (id, owner_id, confirm_until, delivery_until)
		VALUES (?, ?, ?, ?)`), leaseID, ownerID, now.Add(browserLeaseConfirmationTTL), now.Add(BrowserLeaseMaxAge))
	if err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return leaseID, nil
}

// ConfirmBrowserLease advances the durable deadline only for the exact issued
// lease within its confirmation window. A verified older envelope may still
// prove ownership, provided the owner already has a current confirmed lease.
func (s *Store) ConfirmBrowserLease(ctx context.Context, ownerID, leaseID string, now time.Time) (BrowserOwner, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return BrowserOwner{}, err
	}
	defer func() { _ = tx.Rollback() }()
	owner, err := lockBrowserOwner(ctx, tx, ownerID)
	if err != nil {
		return BrowserOwner{}, err
	}
	if owner.Revoked {
		return BrowserOwner{}, ErrBrowserLeaseRequired
	}
	var deadline time.Time
	err = tx.GetContext(ctx, &deadline, tx.Rebind(`SELECT delivery_until FROM auth_browser_leases
		WHERE owner_id = ? AND id = ? AND confirm_until > ?`), ownerID, leaseID, now)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return BrowserOwner{}, err
	}
	if deadline.After(owner.LeaseUntil) {
		_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners SET lease_until = ? WHERE id = ?`), deadline, ownerID)
		if err != nil {
			return BrowserOwner{}, err
		}
		owner.LeaseUntil = deadline
	}
	if !owner.LeaseUntil.After(now) {
		return BrowserOwner{}, ErrBrowserLeaseRequired
	}
	if err := retireExpiredOwnerSession(ctx, tx, ownerID, &owner, now); err != nil {
		return BrowserOwner{}, err
	}
	if err := tx.Commit(); err != nil {
		return BrowserOwner{}, err
	}
	return owner, nil
}

// BrowserOwner reads durable readiness without touching the owner or session.
func (s *Store) BrowserOwner(ctx context.Context, ownerID string, now time.Time) (BrowserOwner, error) {
	owner, err := readBrowserOwner(ctx, s.ro, ownerID)
	if err != nil {
		return BrowserOwner{}, err
	}
	if owner.Revoked || !owner.LeaseUntil.After(now) {
		return BrowserOwner{}, ErrBrowserLeaseRequired
	}
	return owner, nil
}

// The no-op update takes a row write lock in PostgreSQL and admits the SQLite
// writer before any guard inputs are read.
func lockBrowserOwner(ctx context.Context, tx *sqlx.Tx, ownerID string) (BrowserOwner, error) {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners SET revision = revision WHERE id = ?`), ownerID)
	if err != nil {
		return BrowserOwner{}, err
	}
	return readBrowserOwner(ctx, tx, ownerID)
}

func readBrowserOwner(ctx context.Context, tx sqlx.ExtContext, ownerID string) (BrowserOwner, error) {
	var owner BrowserOwner
	err := sqlx.GetContext(ctx, tx, &owner, tx.Rebind(`SELECT revision, session_id, lease_until, revoked
		FROM auth_browser_owners WHERE id = ?`), ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return BrowserOwner{}, ErrBrowserLeaseRequired
	}
	return owner, err
}
