package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

const maxSSOAttemptLifetime = 5 * time.Minute

const (
	ssoAttemptStatusPending  = "pending"
	ssoAttemptStatusReserved = "reserved"
	ssoAttemptStatusExpired  = "expired"
)

type ssoAttemptRow struct {
	ID                   string     `db:"id"`
	BindingID            string     `db:"binding_id"`
	StateSHA256          string     `db:"state_sha256"`
	BrowserSHA256        string     `db:"browser_sha256"`
	Intent               string     `db:"intent"`
	BindingRevision      int64      `db:"binding_revision"`
	PackageDigest        string     `db:"package_digest"`
	RuntimeGeneration    uint64     `db:"runtime_generation"`
	Nonce                string     `db:"nonce"`
	ExpiresAt            time.Time  `db:"expires_at"`
	BrowserGeneration    int64      `db:"browser_generation"`
	PredecessorSessionID string     `db:"predecessor_session_id"`
	PredecessorUserID    string     `db:"predecessor_user_id"`
	CredentialRevision   string     `db:"credential_revision"`
	AnonymousMarker      string     `db:"anonymous_marker"`
	ConsumedAt           *time.Time `db:"consumed_at"`
	Status               string     `db:"status"`
	StartSequence        int64      `db:"start_sequence"`
}

// CreateSSOAttempt stores only digests of the browser secret and state. A
// newer accepted start retires pending attempts for that browser only.
func (s *Store) CreateSSOAttempt(ctx context.Context, attempt *SSOAttempt, now time.Time) error {
	if attempt.ID == "" {
		attempt.ID = uuid.NewString()
	}
	if err := validateSSOAttemptForCreation(*attempt, now); err != nil {
		return err
	}
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		return createSSOAttemptInTransaction(ctx, tx, attempt, now)
	})
}

// AllocateSSOSequence assigns the next monotonic attempt/revocation ordering
// value under the shared auth mutation guard before any adapter I/O.
func (s *Store) AllocateSSOSequence(ctx context.Context) (int64, error) {
	var sequence int64
	err := s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		var err error
		sequence, err = AllocateSSOSequenceInTransaction(ctx, tx)
		return err
	})
	return sequence, err
}

func AllocateSSOSequenceInTransaction(ctx context.Context, tx *sqlx.Tx) (int64, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE auth_mutation_guard SET sequence = sequence + 1 WHERE id = 1`); err != nil {
		return 0, err
	}
	var sequence int64
	if err := tx.GetContext(ctx, &sequence, `SELECT sequence FROM auth_mutation_guard WHERE id = 1`); err != nil {
		return 0, err
	}
	if sequence <= 0 {
		return 0, errors.New("auth mutation sequence is not initialized")
	}
	return sequence, nil
}

func validateSSOAttemptForCreation(attempt SSOAttempt, now time.Time) error {
	if err := validateSSOAttempt(attempt); err != nil {
		return err
	}
	if attempt.Intent != SSOAttemptSignIn && attempt.Intent != SSOAttemptConnect {
		return ErrSSOAttemptExpired
	}
	if !attempt.ExpiresAt.After(now) || attempt.ExpiresAt.After(now.Add(maxSSOAttemptLifetime)) {
		return ErrSSOAttemptExpired
	}
	return nil
}

func createSSOAttemptInTransaction(ctx context.Context, tx *sqlx.Tx, attempt *SSOAttempt, now time.Time) error {
	var mode SSOMode
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	if mode != SSOModeActive {
		return ErrSSOModeUnavailable
	}
	binding, err := getSSOProviderBinding(ctx, tx, `b.id = ?`, attempt.BindingID)
	if err != nil {
		return err
	}
	if !binding.Enabled || binding.Suspended || binding.Revision != attempt.BindingRevision {
		return ErrSSOProviderBindingChanged
	}
	generation, err := ensureSSOBrowserGeneration(ctx, tx, attempt.BrowserSHA256, now)
	if err != nil {
		return err
	}
	if generation != attempt.BrowserGeneration {
		return ErrSSOAttemptExpired
	}
	if attempt.StartSequence <= 0 {
		sequence, err := AllocateSSOSequenceInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		attempt.StartSequence = sequence
	}
	var newestPendingSequence int64
	if err := tx.GetContext(ctx, &newestPendingSequence, tx.Rebind(`SELECT COALESCE(MAX(start_sequence), 0)
		FROM auth_sso_attempts WHERE browser_sha256 = ? AND status IN ('pending', 'reserved')`),
		attempt.BrowserSHA256); err != nil {
		return err
	}
	if newestPendingSequence > attempt.StartSequence {
		attempt.Status = ssoAttemptStatusExpired
	} else {
		if err := expirePendingSSOAttempts(ctx, tx, attempt.BrowserSHA256, attempt.StartSequence); err != nil {
			return err
		}
		attempt.Status = ssoAttemptStatusPending
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM auth_sso_attempts WHERE expires_at < ?`), now.Add(-24*time.Hour)); err != nil {
		return err
	}
	attempt.BrowserGeneration = generation
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_attempts
		(id, binding_id, state_sha256, browser_sha256, intent, binding_revision, package_digest, runtime_generation,
		 nonce, expires_at, browser_generation, predecessor_session_id, predecessor_user_id, credential_revision,
		 anonymous_marker, status, start_sequence)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), attempt.ID, attempt.BindingID,
		attempt.StateSHA256, attempt.BrowserSHA256, attempt.Intent, attempt.BindingRevision, attempt.PackageDigest,
		attempt.RuntimeGeneration, attempt.Nonce, attempt.ExpiresAt, attempt.BrowserGeneration,
		attempt.PredecessorSessionID, attempt.PredecessorUserID, attempt.CredentialRevision, attempt.AnonymousMarker,
		attempt.Status, attempt.StartSequence)
	return err
}

func ensureSSOBrowserGeneration(ctx context.Context, tx *sqlx.Tx, browserSHA256 string, now time.Time) (int64, error) {
	var generation int64
	err := tx.GetContext(ctx, &generation, tx.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), browserSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		_, insertErr := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sso_browser_generations
			(browser_id, generation, updated_at) VALUES (?, 0, ?)`), browserSHA256, now)
		return 0, insertErr
	}
	return generation, err
}

func expirePendingSSOAttempts(ctx context.Context, tx *sqlx.Tx, browserSHA256 string, sequence int64) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE browser_sha256 = ? AND status IN ('pending', 'reserved') AND start_sequence < ?`),
		browserSHA256, sequence)
	return err
}

// ReserveSSOAttempt claims a callback once before adapter I/O and verifies the
// browser generation and selected binding captured by Start.
func (s *Store) ReserveSSOAttempt(
	ctx context.Context, id, stateSHA256, browserSHA256, bindingID string,
	revision int64, now time.Time,
) (SSOAttempt, error) {
	return s.reserveSSOAttempt(ctx, id, stateSHA256, browserSHA256, bindingID, revision, now, false)
}

// ReserveSSOAttemptByState resolves a callback using the secret state digest,
// never a caller-selected attempt identifier.
func (s *Store) ReserveSSOAttemptByState(
	ctx context.Context, stateSHA256, browserSHA256, bindingID string, revision int64, now time.Time,
) (SSOAttempt, error) {
	return s.reserveSSOAttempt(ctx, stateSHA256, stateSHA256, browserSHA256, bindingID, revision, now, true)
}

func (s *Store) reserveSSOAttempt(
	ctx context.Context, id, stateSHA256, browserSHA256, bindingID string, revision int64, now time.Time, byState bool,
) (SSOAttempt, error) {
	var result SSOAttempt
	err := s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		var err error
		result, err = reserveSSOAttemptInTransaction(ctx, tx, id, stateSHA256, browserSHA256, bindingID, revision, now, byState)
		return err
	})
	if err != nil {
		return SSOAttempt{}, err
	}
	return result, nil
}

func reserveSSOAttemptInTransaction(
	ctx context.Context, tx *sqlx.Tx, id, stateSHA256, browserSHA256, bindingID string,
	revision int64, now time.Time, byState bool,
) (SSOAttempt, error) {
	row, err := loadSSOAttemptForReservation(ctx, tx, id, byState)
	if err != nil {
		return SSOAttempt{}, err
	}
	if row.Status != ssoAttemptStatusPending || !row.ExpiresAt.After(now) || row.StateSHA256 != stateSHA256 ||
		row.BrowserSHA256 != browserSHA256 || row.BindingID != bindingID || row.BindingRevision != revision {
		return SSOAttempt{}, ErrSSOAttemptExpired
	}
	if err := validateReservationGeneration(ctx, tx, row, browserSHA256); err != nil {
		return SSOAttempt{}, err
	}
	if err := markSSOAttemptReserved(ctx, tx, row.ID, now); err != nil {
		return SSOAttempt{}, err
	}
	row.Status = ssoAttemptStatusReserved
	return attemptFromRow(row), nil
}

func loadSSOAttemptForReservation(ctx context.Context, tx *sqlx.Tx, id string, byState bool) (ssoAttemptRow, error) {
	lookupColumn := "id"
	if byState {
		lookupColumn = "state_sha256"
	}
	var row ssoAttemptRow
	if err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT * FROM auth_sso_attempts WHERE `+lookupColumn+` = ?`), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ssoAttemptRow{}, ErrSSOAttemptExpired
		}
		return ssoAttemptRow{}, err
	}
	return row, nil
}

func validateReservationGeneration(ctx context.Context, tx *sqlx.Tx, row ssoAttemptRow, browserSHA256 string) error {
	var generation int64
	err := tx.GetContext(ctx, &generation, tx.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), browserSHA256)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && generation != row.BrowserGeneration) {
		return ErrSSOAttemptExpired
	}
	return err
}

func markSSOAttemptReserved(ctx context.Context, tx *sqlx.Tx, id string, now time.Time) error {
	updated, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'reserved'
		WHERE id = ? AND status = 'pending' AND expires_at > ?`), id, now)
	if err != nil {
		return err
	}
	rows, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrSSOAttemptExpired
	}
	return nil
}

// ConsumeSSOAttempt is called inside the account transaction after all
// ownership and generation checks pass.
func ConsumeSSOAttempt(ctx context.Context, tx *sqlx.Tx, attempt SSOAttempt, now time.Time) error {
	var generation int64
	err := tx.GetContext(ctx, &generation, tx.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), attempt.BrowserSHA256)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && generation != attempt.BrowserGeneration) {
		return ErrSSOAttemptExpired
	}
	if err != nil {
		return err
	}
	updated, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'consumed', consumed_at = ?
		WHERE id = ? AND status = 'reserved' AND expires_at > ? AND browser_generation = ?`),
		now, attempt.ID, now, attempt.BrowserGeneration)
	if err != nil {
		return err
	}
	rows, err := updated.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrSSOAttemptExpired
	}
	return nil
}

// LatestSSOAttemptForBrowser returns the newest pending or reserved attempt
// owned by one browser for a binding, without consuming it.
func LatestSSOAttemptForBrowser(
	ctx context.Context, tx *sqlx.Tx, bindingID, browserSHA256 string, now time.Time,
) (SSOAttempt, bool, error) {
	var row ssoAttemptRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT * FROM auth_sso_attempts
		WHERE binding_id = ? AND browser_sha256 = ? AND status IN ('pending', 'reserved')
		ORDER BY start_sequence DESC, id DESC LIMIT 1`), bindingID, browserSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOAttempt{}, false, nil
	}
	if err != nil {
		return SSOAttempt{}, false, err
	}
	if !row.ExpiresAt.After(now) {
		return attemptFromRow(row), false, nil
	}
	if err := validateReservationGeneration(ctx, tx, row, browserSHA256); err != nil {
		return attemptFromRow(row), false, nil
	}
	return attemptFromRow(row), true, nil
}

// CancelSSOAttemptInTransaction consumes one owned attempt exactly once.
func CancelSSOAttemptInTransaction(ctx context.Context, tx *sqlx.Tx, attemptID string, now time.Time) (bool, error) {
	updated, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE id = ? AND status IN ('pending', 'reserved')`), attemptID)
	if err != nil {
		return false, err
	}
	rows, err := updated.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows == 1, nil
}

// LookupSSOAttemptByState returns one attempt for a binding/state/browser
// without changing its state. Used by provider terminal denial handling.
func LookupSSOAttemptByState(
	ctx context.Context, tx *sqlx.Tx, bindingID, stateSHA256, browserSHA256 string,
) (SSOAttempt, bool, error) {
	var row ssoAttemptRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT * FROM auth_sso_attempts
		WHERE binding_id = ? AND state_sha256 = ? AND browser_sha256 = ?`), bindingID, stateSHA256, browserSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOAttempt{}, false, nil
	}
	if err != nil {
		return SSOAttempt{}, false, err
	}
	return attemptFromRow(row), true, nil
}

// CancelSSOAttemptByStateInTransaction consumes a terminal provider denial
// once when it still matches the owned browser generation and binding revision.
func CancelSSOAttemptByStateInTransaction(
	ctx context.Context, tx *sqlx.Tx, attempt SSOAttempt, bindingRevision int64, now time.Time,
) (bool, error) {
	if attempt.Status != "pending" || !attempt.ExpiresAt.After(now) ||
		attempt.BindingRevision != bindingRevision {
		return false, nil
	}
	var row ssoAttemptRow
	if err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT * FROM auth_sso_attempts WHERE id = ?`), attempt.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if validateReservationGeneration(ctx, tx, row, attempt.BrowserSHA256) != nil {
		return false, nil
	}
	return CancelSSOAttemptInTransaction(ctx, tx, attempt.ID, now)
}

// PendingSSOAttemptForBrowser returns the browser's current usable attempt.
func (s *Store) PendingSSOAttemptForBrowser(
	ctx context.Context, bindingID, browserSHA256 string, now time.Time,
) (SSOAttempt, error) {
	if bindingID == "" || browserSHA256 == "" {
		return SSOAttempt{}, nil
	}
	var row ssoAttemptRow
	err := s.ro.GetContext(ctx, &row, s.ro.Rebind(`SELECT * FROM auth_sso_attempts
		WHERE binding_id = ? AND browser_sha256 = ? AND status IN ('pending', 'reserved')
		ORDER BY start_sequence DESC, id DESC LIMIT 1`), bindingID, browserSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return SSOAttempt{}, nil
	}
	if err != nil {
		return SSOAttempt{}, err
	}
	if !row.ExpiresAt.After(now) {
		return SSOAttempt{}, nil
	}
	var generation int64
	if err := s.ro.GetContext(ctx, &generation, s.ro.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), browserSHA256); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SSOAttempt{}, nil
		}
		return SSOAttempt{}, err
	}
	if generation != row.BrowserGeneration {
		return SSOAttempt{}, nil
	}
	return attemptFromRow(row), nil
}

// ExpireSSOAttempt retires a failed adapter exchange without changing any
// browser credential or account row.
func (s *Store) ExpireSSOAttempt(ctx context.Context, id string) error {
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
			WHERE id = ? AND status IN ('pending', 'reserved')`), id)
		return err
	})
}

// ExpireSSOAttemptsForBindingInTransaction invalidates pending and reserved
// attempts after a policy, suspension or binding retirement mutation.
func ExpireSSOAttemptsForBindingInTransaction(ctx context.Context, tx *sqlx.Tx, bindingID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE binding_id = ? AND status IN ('pending', 'reserved')`), bindingID)
	return err
}

// ExpireSSOAttemptsForUserInTransaction retires attempts owned by a disabled
// predecessor account; anonymous subject attempts are fenced by the user
// watermark sequence at commit.
func ExpireSSOAttemptsForUserInTransaction(ctx context.Context, tx *sqlx.Tx, userID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE predecessor_user_id = ? AND status IN ('pending', 'reserved')`), userID)
	return err
}

func attemptFromRow(row ssoAttemptRow) SSOAttempt {
	return SSOAttempt{
		ID: row.ID, BindingID: row.BindingID, StateSHA256: row.StateSHA256, BrowserSHA256: row.BrowserSHA256,
		Intent: SSOAttemptIntent(row.Intent), BindingRevision: row.BindingRevision, Nonce: row.Nonce,
		PackageDigest: row.PackageDigest, RuntimeGeneration: row.RuntimeGeneration,
		ExpiresAt: row.ExpiresAt, BrowserGeneration: row.BrowserGeneration,
		PredecessorSessionID: row.PredecessorSessionID, PredecessorUserID: row.PredecessorUserID,
		CredentialRevision: row.CredentialRevision,
		AnonymousMarker:    row.AnonymousMarker, ConsumedAt: row.ConsumedAt, Status: row.Status,
		StartSequence: row.StartSequence,
	}
}

func validateSSOAttempt(attempt SSOAttempt) error {
	if attempt.ID == "" || attempt.BindingID == "" || attempt.StateSHA256 == "" || attempt.BrowserSHA256 == "" ||
		attempt.BindingRevision <= 0 || attempt.Nonce == "" {
		return fmt.Errorf("%w: malformed attempt", ErrSSOAttemptExpired)
	}
	return nil
}
