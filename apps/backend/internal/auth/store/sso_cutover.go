package store

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db"
)

func (s *Store) SetupCompleted(ctx context.Context) (bool, error) {
	return readSetupCompleted(ctx, s.ro)
}

func SetupCompletedInTransaction(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	return readSetupCompleted(ctx, tx)
}

func readSetupCompleted(ctx context.Context, reader sqlx.ExtContext) (bool, error) {
	var complete bool
	err := sqlx.GetContext(ctx, reader, &complete, `SELECT completed FROM auth_setup_state WHERE id = 1`)
	return complete, err
}

// ClaimSetupCompletion claims the singleton within a guarded setup mutation.
// Legacy local identities are sufficient to refuse a second first-admin flow.
func ClaimSetupCompletion(ctx context.Context, tx *sqlx.Tx) (bool, error) {
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE auth_setup_state SET completed = TRUE
		WHERE id = 1 AND completed = FALSE AND NOT EXISTS (
			SELECT 1 FROM auth_identities WHERE provider = ?
		)`), ProviderLocal)
	if err != nil {
		return false, err
	}
	written, err := result.RowsAffected()
	return written == 1, err
}

// CommitSSOV2Cutover is safe to retry after an ambiguous commit. Ordinary
// schema initialization must never create the independent marker.
func (s *Store) CommitSSOV2Cutover(ctx context.Context, bootstrapUserID string) error {
	return s.WithAuthMutation(ctx, func(tx *sqlx.Tx) error { return applySSOV2Cutover(ctx, tx, bootstrapUserID) })
}

func applySSOV2Cutover(ctx context.Context, tx *sqlx.Tx, bootstrapUserID string) error {
	marked, err := ssoCutoverMarker(ctx, tx)
	if err != nil || marked {
		return err
	}
	if err := backfillSetupCompletion(ctx, tx, bootstrapUserID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM auth_sessions WHERE NOT EXISTS (
		SELECT 1 FROM auth_browser_slots AS slot
		WHERE slot.session_id = auth_sessions.id AND slot.token_sha256 = auth_sessions.token_sha256
	)`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `CREATE TABLE auth_sso_v2_cutover_completed (id INTEGER PRIMARY KEY)`)
	return err
}

func ssoCutoverMarker(ctx context.Context, conn db.ContextSchemaQuerier) (bool, error) {
	return db.BaseTableExistsContext(ctx, conn, "auth_sso_v2_cutover_completed")
}

func backfillSetupCompletion(ctx context.Context, tx *sqlx.Tx, bootstrapUserID string) error {
	if bootstrapUserID == "" {
		return errors.New("auth: cannot establish legacy bootstrap account")
	}
	var complete, hasBootstrap, hasLocal bool
	if err := tx.QueryRowContext(ctx, tx.Rebind(`SELECT completed,
		EXISTS (SELECT 1 FROM auth_identities WHERE user_id = ? AND provider = ? AND password_hash <> ''),
		EXISTS (SELECT 1 FROM auth_identities WHERE provider = ?)
		FROM auth_setup_state WHERE id = 1`), bootstrapUserID, ProviderLocal, ProviderLocal).Scan(&complete, &hasBootstrap, &hasLocal); err != nil {
		return err
	}
	if complete {
		return nil
	}
	if !hasBootstrap {
		if hasLocal {
			return errors.New("auth: legacy login identities exist without a committed bootstrap identity")
		}
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE auth_setup_state SET completed = TRUE WHERE id = 1`)
	return err
}
