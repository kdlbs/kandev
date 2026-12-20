package reconcile

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
)

func applyRetainedProjectionCorrectionTx(
	ctx context.Context, db *sqlx.DB, tx *sqlx.Tx, opts Options, entry usagecorrection.Entry, remove bool,
) error {
	if !remove && entry.Kind == entryKindAdjust && entry.Delta() == (usagecorrection.Values{}) {
		return nil
	}
	installed, err := relationExists(ctx, tx, "usage_scopes")
	if err != nil || !installed {
		return err
	}
	var retained bool
	if err := tx.GetContext(ctx, &retained, tx.Rebind(`SELECT EXISTS(SELECT 1 FROM usage_scopes WHERE workspace_id = ?)`), opts.WorkspaceID); err != nil {
		return err
	}
	if !retained {
		return nil
	}
	if opts.RetainedCorrection == nil {
		return errors.New("retained native correction requires the analytics writer")
	}
	return opts.RetainedCorrection(ctx, db, tx, opts.WorkspaceID, entry, remove)
}
