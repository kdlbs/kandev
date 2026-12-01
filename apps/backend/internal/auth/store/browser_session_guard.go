package store

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"
)

// BrowserSessionExpectation carries the admitted owner and exact credential.
// A password or identity mutation never upgrades it to a newer session.
type BrowserSessionExpectation struct {
	OwnerID   string
	Revision  int64
	SessionID string
	UserID    string
	TokenHash string
	Clock     func() time.Time
}

// WithBrowserSession serializes a non-issuing mutation with replacement,
// revocation and expiry of the browser session that authorized it.
func (s *Store) WithBrowserSession(ctx context.Context, expected BrowserSessionExpectation, apply func(*sqlx.Tx) error) error {
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		owner, err := lockBrowserOwner(ctx, tx, expected.OwnerID)
		if err != nil {
			return err
		}
		now := expected.Clock().UTC()
		if owner.Revoked || !owner.LeaseUntil.After(now) ||
			owner.Revision != expected.Revision || owner.SessionID != expected.SessionID {
			return ErrBrowserPredecessorChanged
		}
		var present bool
		if err := tx.GetContext(ctx, &present, tx.Rebind(`SELECT EXISTS (
			SELECT 1 FROM auth_browser_slots AS slot
			JOIN auth_sessions AS sess ON sess.id = slot.session_id AND sess.token_sha256 = slot.token_sha256
			WHERE slot.owner_id = ? AND slot.revision = ? AND sess.id = ?
				AND sess.user_id = ? AND sess.token_sha256 = ? AND sess.expires_at > ?
		)`), expected.OwnerID, expected.Revision, expected.SessionID, expected.UserID, expected.TokenHash, now); err != nil {
			return err
		}
		if !present {
			return ErrBrowserPredecessorChanged
		}
		return apply(tx)
	})
}
