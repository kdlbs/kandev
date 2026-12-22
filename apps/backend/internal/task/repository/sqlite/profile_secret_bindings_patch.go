package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// PatchProfileSecretBindings atomically compares every revision before committing.
func (r *Repository) PatchProfileSecretBindings(ctx context.Context, workspaceID string, patches []models.ProfileSecretBindingPatch) ([]models.ProfileSecretBinding, error) {
	return r.PatchProfileSecretBindingsAuthorized(ctx, workspaceID, patches, nil)
}

// PatchProfileSecretBindingsAuthorized rechecks authority after writer admission.
// authorize must read through independent reader pools and must not mutate storage.
func (r *Repository) PatchProfileSecretBindingsAuthorized(ctx context.Context, workspaceID string, patches []models.ProfileSecretBindingPatch, authorize func(context.Context) error) ([]models.ProfileSecretBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateProfileSecretBindingPatches(workspaceID, patches); err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := r.lockProfileBindingExecutorOwners(ctx, tx, patches); err != nil {
		return nil, err
	}
	if dialect.IsPostgres(r.db.DriverName()) {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, db.WorkspaceSecretLockKey(workspaceID)); err != nil {
			return nil, err
		}
	}
	if err := r.lockManagedWriteAuthority(ctx, tx); err != nil {
		return nil, err
	}
	if authorize != nil {
		if err := authorize(db.WithAuthorityReader(ctx, r.ro, tx)); err != nil {
			return nil, err
		}
	}
	results := make([]models.ProfileSecretBinding, 0, len(patches))
	for _, patch := range patches {
		row, err := patchProfileSecretBinding(ctx, tx, workspaceID, patch)
		if err != nil {
			return nil, err
		}
		results = append(results, *row)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return results, nil
}

func validateProfileSecretBindingPatches(workspaceID string, patches []models.ProfileSecretBindingPatch) error {
	if workspaceID == "" {
		return fmt.Errorf("%w: workspace ID is required", models.ErrInvalidProfileSecretBinding)
	}
	seen := make(map[string]bool, len(patches))
	for _, patch := range patches {
		if patch.SlotID == "" || patch.ProfileID == "" || (patch.ProfileKind != models.ProfileSecretKindAgent && patch.ProfileKind != models.ProfileSecretKindExecutor) || patch.ExpectedRevision < 0 {
			return models.ErrInvalidProfileSecretBinding
		}
		if seen[patch.SlotID] {
			return fmt.Errorf("%w: duplicate slot", models.ErrInvalidProfileSecretBinding)
		}
		seen[patch.SlotID] = true
	}
	return nil
}

func patchProfileSecretBinding(ctx context.Context, tx *sqlx.Tx, workspaceID string, patch models.ProfileSecretBindingPatch) (*models.ProfileSecretBinding, error) {
	current, err := getProfileSecretBinding(ctx, tx, workspaceID, patch.SlotID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		if patch.ExpectedRevision != 0 {
			return nil, profileBindingConflict(patch.SlotID)
		}
	} else {
		if current.Revision != patch.ExpectedRevision || current.ProfileKind != patch.ProfileKind || current.ProfileID != patch.ProfileID {
			return nil, profileBindingConflict(patch.SlotID)
		}
		if current.SecretID == patch.SecretID {
			return current, nil
		}
	}
	if current == nil && patch.SecretID == "" {
		return &models.ProfileSecretBinding{WorkspaceID: workspaceID, SlotID: patch.SlotID, ProfileKind: patch.ProfileKind, ProfileID: patch.ProfileID}, nil
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO workspace_profile_secret_bindings
 (workspace_id, slot_id, profile_kind, profile_id, secret_id, revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 1, ?, ?)
 ON CONFLICT (workspace_id, slot_id) DO UPDATE SET secret_id = excluded.secret_id, revision = workspace_profile_secret_bindings.revision + 1, updated_at = excluded.updated_at
 WHERE workspace_profile_secret_bindings.revision = ? AND workspace_profile_secret_bindings.profile_kind = ? AND workspace_profile_secret_bindings.profile_id = ?`), workspaceID, patch.SlotID, patch.ProfileKind, patch.ProfileID, patch.SecretID, now, now, patch.ExpectedRevision, patch.ProfileKind, patch.ProfileID)
	if err != nil {
		return nil, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if count != 1 {
		return nil, profileBindingConflict(patch.SlotID)
	}
	return getProfileSecretBinding(ctx, tx, workspaceID, patch.SlotID)
}

func profileBindingConflict(slotID string) error {
	return &models.ProfileSecretBindingError{SlotID: slotID, Err: models.ErrProfileSecretBindingConflict}
}

// Parent admission precedes workspace binding admission, matching profile deletion.
func (r *Repository) lockProfileBindingExecutorOwners(ctx context.Context, tx *sqlx.Tx, patches []models.ProfileSecretBindingPatch) error {
	parents := make(map[string]string)
	for _, patch := range patches {
		if patch.ProfileKind != models.ProfileSecretKindExecutor {
			continue
		}
		var parent string
		if err := tx.GetContext(ctx, &parent, tx.Rebind(`SELECT executor_id FROM executor_profiles WHERE id = ?`), patch.ProfileID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return models.ErrProfileSecretBindingConflict
			}
			return err
		}
		parents[patch.ProfileID] = parent
	}
	ordered := make([]string, 0, len(parents))
	for _, parent := range parents {
		ordered = append(ordered, parent)
	}
	sort.Strings(ordered)
	last := ""
	for _, parent := range ordered {
		if parent != last {
			if err := r.lockExecutorOwnershipTx(ctx, tx, parent); err != nil {
				return err
			}
			last = parent
		}
	}
	for profileID, parent := range parents {
		var current string
		err := tx.GetContext(ctx, &current, tx.Rebind(`SELECT executor_id FROM executor_profiles WHERE id = ?`), profileID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current != parent) {
			return models.ErrProfileSecretBindingConflict
		}
		if err != nil {
			return err
		}
	}
	return nil
}
