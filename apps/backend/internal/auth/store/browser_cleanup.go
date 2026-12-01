package store

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const browserCleanupTTL = 5 * time.Minute

var ErrBrowserCleanupProof = errors.New("auth: current browser cleanup challenge required")

type BrowserCleanup struct {
	ID    string
	Names []string
}

// BeginBrowserCleanup records first delivery from exact credential hashes.
// Only observed, retired slots can be included in the causal challenge.
func (s *Store) BeginBrowserCleanup(ctx context.Context, ownerID string, cookieHashes map[string]string, now time.Time) (BrowserCleanup, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return BrowserCleanup{}, err
	}
	defer func() { _ = tx.Rollback() }()
	owner, err := lockBrowserOwner(ctx, tx, ownerID)
	if err != nil {
		return BrowserCleanup{}, err
	}
	if owner.Revoked || !owner.LeaseUntil.After(now) {
		return BrowserCleanup{}, ErrBrowserLeaseRequired
	}
	cleanup, err := collectBrowserCleanup(ctx, tx, ownerID, owner, cookieHashes)
	if err != nil {
		return BrowserCleanup{}, err
	}
	if len(cleanup.Names) == 0 {
		return BrowserCleanup{}, tx.Commit()
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners
		SET cleanup_id = ?, cleanup_until = ? WHERE id = ?`), cleanup.ID, now.Add(browserCleanupTTL), ownerID)
	if err != nil {
		return BrowserCleanup{}, err
	}
	if err := tx.Commit(); err != nil {
		return BrowserCleanup{}, err
	}
	return cleanup, nil
}

// ConfirmBrowserCleanup requires a full cookie snapshot made by the request
// carrying the one-use challenge. Grant no capacity for names still present.
func (s *Store) ConfirmBrowserCleanup(ctx context.Context, ownerID, challenge string, cookieHashes map[string]string, now time.Time) error {
	if challenge == "" {
		return ErrBrowserCleanupProof
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	owner, err := lockBrowserOwner(ctx, tx, ownerID)
	if err != nil {
		return err
	}
	if owner.Revoked || !owner.LeaseUntil.After(now) {
		return ErrBrowserLeaseRequired
	}
	var deadline time.Time
	err = tx.GetContext(ctx, &deadline, tx.Rebind(`SELECT cleanup_until
		FROM auth_browser_owners WHERE id = ? AND cleanup_id = ? AND cleanup_until > ?`), ownerID, challenge, now)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrBrowserCleanupProof
	}
	if err != nil {
		return err
	}
	var names []string
	if err := tx.SelectContext(ctx, &names, tx.Rebind(`SELECT name FROM auth_browser_slots
		WHERE owner_id = ? AND cleanup_id = ? AND observed = TRUE AND revision < ? AND session_id <> ?`), ownerID, challenge, owner.Revision, owner.SessionID); err != nil {
		return err
	}
	for _, name := range names {
		if _, present := cookieHashes[name]; present {
			continue
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_browser_slots WHERE owner_id = ? AND name = ?`), ownerID, name); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_owners SET cleanup_id = '', cleanup_until = NULL WHERE id = ?`), ownerID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func collectBrowserCleanup(ctx context.Context, tx *sqlx.Tx, ownerID string, owner BrowserOwner, cookieHashes map[string]string) (BrowserCleanup, error) {
	slots, err := browserSlots(ctx, tx, ownerID)
	if err != nil {
		return BrowserCleanup{}, err
	}
	cleanup := BrowserCleanup{ID: uuid.NewString()}
	for _, slot := range slots {
		observed := slot.Observed || subtle.ConstantTimeCompare([]byte(cookieHashes[slot.Name]), []byte(slot.TokenHash)) == 1
		if !observed {
			continue
		}
		var challenge string
		if slot.Revision < owner.Revision && slot.SessionID != owner.SessionID {
			challenge = cleanup.ID
			cleanup.Names = append(cleanup.Names, slot.Name)
		}
		if challenge != "" || !slot.Observed {
			if err := recordBrowserSlotObservation(ctx, tx, ownerID, slot.Revision, challenge); err != nil {
				return BrowserCleanup{}, err
			}
		}
	}
	return cleanup, nil
}

func browserSlots(ctx context.Context, tx *sqlx.Tx, ownerID string) ([]BrowserSlot, error) {
	var slots []BrowserSlot
	err := tx.SelectContext(ctx, &slots, tx.Rebind(`SELECT revision, name, session_id, token_sha256, observed
		FROM auth_browser_slots WHERE owner_id = ? ORDER BY revision`), ownerID)
	return slots, err
}

func recordBrowserSlotObservation(ctx context.Context, tx *sqlx.Tx, ownerID string, revision int64, challenge string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_browser_slots SET observed = TRUE, cleanup_id = ? WHERE owner_id = ? AND revision = ?`), challenge, ownerID, revision)
	return err
}
