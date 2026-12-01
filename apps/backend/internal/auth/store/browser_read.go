package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ReadBrowserSlot returns only the slot of the current live database owner.
// A retired or missing session is not an alternate credential candidate.
func (s *Store) ReadBrowserSlot(ctx context.Context, ownerID string, now time.Time) (BrowserSlot, error) {
	var slot BrowserSlot
	err := s.ro.GetContext(ctx, &slot, s.ro.Rebind(`SELECT slot.revision, slot.name, slot.session_id, slot.token_sha256, slot.observed
		FROM auth_browser_owners AS owner
		JOIN auth_browser_slots AS slot ON slot.owner_id = owner.id AND slot.revision = owner.revision
		JOIN auth_sessions AS sess ON sess.id = owner.session_id AND sess.id = slot.session_id AND sess.token_sha256 = slot.token_sha256
		WHERE owner.id = ? AND owner.revoked = FALSE AND owner.lease_until > ? AND sess.expires_at > ?`), ownerID, now, now)
	if errors.Is(err, sql.ErrNoRows) {
		return BrowserSlot{}, ErrNotFound
	}
	return slot, err
}
