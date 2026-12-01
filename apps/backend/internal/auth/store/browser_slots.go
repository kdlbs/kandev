package store

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jmoiron/sqlx"
)

const browserSlotLimit = 8

var (
	ErrBrowserPredecessorChanged = errors.New("auth: browser predecessor changed")
	ErrBrowserSlotLimit          = errors.New("auth: browser delivery capacity exhausted")
)

type BrowserSlot struct {
	Revision  int64  `db:"revision"`
	Name      string `db:"name"`
	SessionID string `db:"session_id"`
	TokenHash string `db:"token_sha256"`
	Observed  bool   `db:"observed"`
}

// CommitBrowserCredential atomically consumes the presented predecessor and
// reserves a never-reused name for the successor. Apply may only perform the
// bounded account or policy transaction; keep adapter I/O outside it.
func (s *Store) CommitBrowserCredential(
	ctx context.Context, ownerID string, expectedRevision int64, presentedHash string,
	session *Session, slotName string, clock func() time.Time, apply func(context.Context, *sqlx.Tx) error,
) (BrowserSlot, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return BrowserSlot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := LockAuthMutation(ctx, tx); err != nil {
		return BrowserSlot{}, err
	}
	owner, err := lockBrowserOwner(ctx, tx, ownerID)
	if err != nil {
		return BrowserSlot{}, err
	}
	now := clock().UTC()
	ttl := session.ExpiresAt.Sub(session.CreatedAt)
	session.CreatedAt, session.LastSeenAt, session.ExpiresAt = now, now, now.Add(ttl)
	if owner.Revoked || !session.ExpiresAt.After(now) || owner.LeaseUntil.Before(session.ExpiresAt) {
		return BrowserSlot{}, ErrBrowserLeaseRequired
	}
	if owner.Revision != expectedRevision || owner.Revision == math.MaxInt64 {
		return BrowserSlot{}, ErrBrowserPredecessorChanged
	}
	var used int
	if err := tx.GetContext(ctx, &used, tx.Rebind(`SELECT COUNT(*) FROM auth_browser_slots WHERE owner_id = ?`), ownerID); err != nil {
		return BrowserSlot{}, err
	}
	if used >= browserSlotLimit {
		return BrowserSlot{}, ErrBrowserSlotLimit
	}
	if err := consumeBrowserPredecessor(ctx, tx, owner, presentedHash, now); err != nil {
		return BrowserSlot{}, err
	}
	if apply != nil {
		if err := apply(ctx, tx); err != nil {
			return BrowserSlot{}, err
		}
	}
	return commitBrowserSuccessor(ctx, tx, ownerID, owner.Revision+1, session, slotName)
}

func consumeBrowserPredecessor(ctx context.Context, tx *sqlx.Tx, owner BrowserOwner, hash string, now time.Time) error {
	if hash == "" {
		if owner.SessionID != "" {
			return ErrBrowserPredecessorChanged
		}
		return nil
	}
	if owner.SessionID == "" && owner.Revision != 0 {
		return ErrBrowserPredecessorChanged
	}
	query := `DELETE FROM auth_sessions WHERE token_sha256 = ? AND expires_at > ?`
	var args []any
	if owner.SessionID == "" {
		query += ` AND NOT EXISTS (SELECT 1 FROM auth_browser_slots WHERE session_id = auth_sessions.id)`
		args = []any{hash, now}
	} else {
		query += ` AND id = ?`
		args = []any{hash, now, owner.SessionID}
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err == nil && affected != 1 {
		return ErrBrowserPredecessorChanged
	}
	return err
}

func commitBrowserSuccessor(ctx context.Context, tx *sqlx.Tx, ownerID string, revision int64, session *Session, name string) (BrowserSlot, error) {
	if err := insertSession(ctx, tx, session); err != nil {
		return BrowserSlot{}, err
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_browser_slots
		(owner_id, revision, name, session_id, token_sha256) VALUES (?, ?, ?, ?, ?)`), ownerID, revision, name, session.ID, session.TokenHash)
	if err != nil {
		return BrowserSlot{}, err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners SET revision = ?, session_id = ? WHERE id = ?`), revision, session.ID, ownerID)
	if err != nil {
		return BrowserSlot{}, err
	}
	if err := tx.Commit(); err != nil {
		return BrowserSlot{}, err
	}
	return BrowserSlot{Revision: revision, Name: name, SessionID: session.ID, TokenHash: session.TokenHash}, nil
}
