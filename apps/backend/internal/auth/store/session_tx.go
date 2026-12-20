package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
)

var ErrSSOControlSessionInvalid = errors.New("auth: SSO control session is not current local password authority")

const forUpdateClause = " FOR UPDATE"

// InsertSessionInTransaction inserts the session digest into the caller's
// account transaction.
func InsertSessionInTransaction(ctx context.Context, tx *sqlx.Tx, session *Session) error {
	if session.ID == "" {
		session.ID = uuid.NewString()
	}
	if session.CreatedAt.IsZero() {
		session.CreatedAt = time.Now().UTC()
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO auth_sessions
		(id, user_id, token_sha256, sso_browser_sha256, sso_generation, credential_provenance,
		 created_at, expires_at, last_seen_at, user_agent, ip)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`), session.ID, session.UserID, session.TokenHash,
		session.SSOBrowserSHA256, session.SSOGeneration, session.CredentialProvenance, session.CreatedAt, session.ExpiresAt,
		session.LastSeenAt, session.UserAgent, session.IP)
	return err
}

// CurrentSSOBrowserGeneration returns the credential generation for an
// established browser owner. An absent row is the legacy generation zero.
func (s *Store) CurrentSSOBrowserGeneration(ctx context.Context, browserSHA256 string) (int64, error) {
	var generation int64
	err := s.ro.GetContext(ctx, &generation, s.ro.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), browserSHA256)
	if err == nil {
		return generation, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return 0, err
}

// IsCurrentSSOBrowserSession refuses an active-mode cookie from a superseded
// browser generation while preserving unbound generation-zero legacy rows.
func (s *Store) IsCurrentSSOBrowserSession(ctx context.Context, session *Session) (bool, error) {
	if session == nil {
		return false, nil
	}
	if session.SSOBrowserSHA256 == "" {
		return session.SSOGeneration == 0, nil
	}
	generation, err := s.CurrentSSOBrowserGeneration(ctx, session.SSOBrowserSHA256)
	if err != nil {
		return false, err
	}
	return generation == session.SSOGeneration, nil
}

// UpdateSessionGenerationInTransaction preserves the currently authenticated
// local session when a same-browser SSO connect consumes its generation.
func UpdateSessionGenerationInTransaction(ctx context.Context, tx *sqlx.Tx, sessionID, userID, browserSHA256 string, generation int64) error {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sessions SET sso_browser_sha256 = ?, sso_generation = ?
		WHERE id = ? AND user_id = ?`), browserSHA256, generation, sessionID, userID)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrSSOAttemptExpired
	}
	return nil
}

func ValidateSSOPredecessorSessionInTransaction(ctx context.Context, tx *sqlx.Tx, attempt SSOAttempt, now time.Time) error {
	if attempt.PredecessorSessionID == "" {
		return validateAnonymousSSOPredecessor(attempt)
	}
	session, err := loadSSOPredecessorSession(ctx, tx, attempt.PredecessorSessionID)
	if err != nil {
		return err
	}
	return validateSSOPredecessor(session, attempt, now)
}

func validateAnonymousSSOPredecessor(attempt SSOAttempt) error {
	if attempt.PredecessorUserID != "" || attempt.AnonymousMarker != attempt.BrowserSHA256 {
		return ErrSSOAttemptExpired
	}
	return nil
}

type ssoPredecessorSession struct {
	UserID               string    `db:"user_id"`
	CredentialProvenance string    `db:"credential_provenance"`
	BrowserSHA256        string    `db:"sso_browser_sha256"`
	Generation           int64     `db:"sso_generation"`
	ExpiresAt            time.Time `db:"expires_at"`
}

func loadSSOPredecessorSession(ctx context.Context, tx *sqlx.Tx, sessionID string) (ssoPredecessorSession, error) {
	query := `SELECT user_id, credential_provenance, sso_browser_sha256, sso_generation, expires_at
		FROM auth_sessions WHERE id = ?`
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var session ssoPredecessorSession
	if err := tx.GetContext(ctx, &session, tx.Rebind(query), sessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ssoPredecessorSession{}, ErrSSOAttemptExpired
		}
		return ssoPredecessorSession{}, err
	}
	return session, nil
}

func validateSSOPredecessor(session ssoPredecessorSession, attempt SSOAttempt, now time.Time) error {
	if session.UserID != attempt.PredecessorUserID || !session.ExpiresAt.After(now) {
		return ErrSSOAttemptExpired
	}
	if session.BrowserSHA256 != "" && (session.BrowserSHA256 != attempt.BrowserSHA256 || session.Generation != attempt.BrowserGeneration) {
		return ErrSSOAttemptExpired
	}
	if session.BrowserSHA256 == "" && session.Generation != 0 {
		return ErrSSOAttemptExpired
	}
	if attempt.Intent == SSOAttemptConnect && session.CredentialProvenance != CredentialProvenanceLocalPassword {
		return ErrSSOAttemptExpired
	}
	return nil
}

// ValidateSSOControlSessionInTransaction requires the current authenticated
// session to retain local-password provenance at the serialized control read.
func ValidateSSOControlSessionInTransaction(ctx context.Context, tx *sqlx.Tx, sessionID, userID string, now time.Time) error {
	query := `SELECT user_id, credential_provenance, sso_browser_sha256, sso_generation, expires_at
		FROM auth_sessions WHERE id = ?`
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var session struct {
		UserID               string    `db:"user_id"`
		CredentialProvenance string    `db:"credential_provenance"`
		BrowserSHA256        string    `db:"sso_browser_sha256"`
		Generation           int64     `db:"sso_generation"`
		ExpiresAt            time.Time `db:"expires_at"`
	}
	if err := tx.GetContext(ctx, &session, tx.Rebind(query), sessionID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSSOControlSessionInvalid
		}
		return err
	}
	if session.UserID != userID || session.CredentialProvenance != CredentialProvenanceLocalPassword || !session.ExpiresAt.After(now) {
		return ErrSSOControlSessionInvalid
	}
	if session.BrowserSHA256 == "" {
		if session.Generation != 0 {
			return ErrSSOControlSessionInvalid
		}
		return nil
	}
	var generation int64
	if err := tx.GetContext(ctx, &generation, tx.Rebind(`SELECT generation FROM auth_sso_browser_generations WHERE browser_id = ?`), session.BrowserSHA256); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSSOControlSessionInvalid
		}
		return err
	}
	if generation != session.Generation {
		return ErrSSOControlSessionInvalid
	}
	return nil
}

func ExpireOtherSSOAttemptsInTransaction(ctx context.Context, tx *sqlx.Tx, browserSHA256, keepAttemptID string) error {
	_, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE browser_sha256 = ? AND id <> ? AND status IN ('pending', 'reserved')`), browserSHA256, keepAttemptID)
	return err
}

// AdvanceSSOBrowserGeneration advances the browser credential epoch and
// retires any callback that captured the previous epoch.
func AdvanceSSOBrowserGeneration(ctx context.Context, tx *sqlx.Tx, browserSHA256, keepAttemptID string, now time.Time) (int64, error) {
	var generation int64
	err := tx.GetContext(ctx, &generation, tx.Rebind(`INSERT INTO auth_sso_browser_generations (browser_id, generation, updated_at)
		VALUES (?, 1, ?)
		ON CONFLICT (browser_id) DO UPDATE SET generation = auth_sso_browser_generations.generation + 1, updated_at = excluded.updated_at
		RETURNING generation`), browserSHA256, now)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_sso_attempts SET status = 'expired'
		WHERE browser_sha256 = ? AND id <> ? AND status IN ('pending', 'reserved')`), browserSHA256, keepAttemptID); err != nil {
		return 0, err
	}
	return generation, nil
}
