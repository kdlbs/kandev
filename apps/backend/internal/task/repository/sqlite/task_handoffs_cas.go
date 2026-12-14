package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// GetTaskHandoffsRaw returns the current raw JSON value of the task's
// handoffs metadata array ("" if absent), for use as the expected value in a
// subsequent SetTaskHandoffsIfUnchanged call.
func (r *Repository) GetTaskHandoffsRaw(ctx context.Context, taskID string) (string, error) {
	var raw sql.NullString
	query := r.db.Rebind("SELECT metadata FROM tasks WHERE id = ?")
	if err := r.db.QueryRowxContext(ctx, query, taskID).Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return "", repoerrors.ErrTaskNotFound
		}
		return "", err
	}
	if !raw.Valid {
		return "", nil
	}
	return handoffsRawValue(raw.String)
}

// SetTaskHandoffsIfUnchanged stores newHandoffsJSON as the task's handoffs
// metadata value only if the current raw JSON for that key still equals
// expectedHandoffsJSON. On a mismatch it returns the current raw JSON (and
// stored=false, err=nil) so the caller can recompute its append against the
// latest value and retry, per the tool's bounded optimistic-CAS retry loop.
func (r *Repository) SetTaskHandoffsIfUnchanged(
	ctx context.Context,
	taskID, expectedHandoffsJSON, newHandoffsJSON string,
) (stored bool, currentHandoffsJSON string, err error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer func() { _ = tx.Rollback() }()

	metadata, err := r.lockTaskRowForHandoffs(ctx, tx, taskID)
	if err != nil {
		return false, "", err
	}
	current, err := handoffsRawValue(metadata)
	if err != nil {
		return false, "", err
	}
	if current != expectedHandoffsJSON {
		if err := tx.Commit(); err != nil {
			return false, "", err
		}
		return false, current, nil
	}

	query := metadataKeyUpdateQuery("tasks", r.db.DriverName())
	args := metadataKeyUpdateArgs(r.db.DriverName(), models.MetaKeyHandoffs, newHandoffsJSON, r.nowUTC(), taskID)
	result, err := tx.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return false, "", err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, "", err
	}
	if rows == 0 {
		return false, "", repoerrors.ErrTaskNotFound
	}
	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	return true, newHandoffsJSON, nil
}

// forUpdateSuffix locks the row for the duration of the transaction on
// Postgres; SQLite has no row-level locking and relies on its own
// transaction serialization instead (matching lockMetadataRow's precedent).
const forUpdateSuffix = " FOR UPDATE"

func (r *Repository) lockTaskRowForHandoffs(ctx context.Context, tx *sqlx.Tx, taskID string) (string, error) {
	query := "SELECT metadata FROM tasks WHERE id = ?"
	if dialect.IsPostgres(r.db.DriverName()) {
		query += forUpdateSuffix
	}
	var raw sql.NullString
	if err := tx.QueryRowxContext(ctx, r.db.Rebind(query), taskID).Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return "", repoerrors.ErrTaskNotFound
		}
		return "", err
	}
	if !raw.Valid {
		return "{}", nil
	}
	return raw.String, nil
}

// protectedLiveMetadataKeys are task metadata keys with their own conditional
// writers that must never regress to a stale in-memory value. Handoff
// provenance is written by SetTaskHandoffsIfUnchanged outside any
// *models.Task snapshot; turn-error attention is written by the stamped
// record/acknowledge operations. A full-row writer holding a snapshot from
// before either commit must not clear or overwrite them.
var protectedLiveMetadataKeys = []string{
	models.MetaKeyHandoffs,
	models.MetaKeyHandoffSource,
	models.MetaKeyLastTurnError,
}

// preserveProtectedLiveMetadata overwrites protectedLiveMetadataKeys in
// outgoing (the metadata a full-row task write is about to persist) with
// whatever is currently committed for the task, so that write can never
// revert a newer value to the one held when the caller's snapshot was read.
// It must run inside the same transaction and after the same row lock
// (readTaskStepInTx) as the write it protects, so on Postgres it observes any
// conditional write that committed first; SQLite gets the same ordering from
// single-writer transaction serialization.
func (r *Repository) preserveProtectedLiveMetadata(ctx context.Context, tx *sql.Tx, taskID string, outgoing []byte) ([]byte, error) {
	var raw sql.NullString
	err := tx.QueryRowContext(ctx, r.db.Rebind("SELECT metadata FROM tasks WHERE id = ?"), taskID).Scan(&raw)
	if err == sql.ErrNoRows {
		return outgoing, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read current metadata for handoff provenance: %w", err)
	}

	merged := make(map[string]json.RawMessage)
	if len(outgoing) > 0 {
		if err := json.Unmarshal(outgoing, &merged); err != nil {
			return nil, fmt.Errorf("parse outgoing metadata for handoff provenance: %w", err)
		}
		if merged == nil {
			// A JSON null payload decodes to a nil map; the live protected keys
			// must still be spliced into an object.
			merged = make(map[string]json.RawMessage)
		}
	}

	var current map[string]json.RawMessage
	if raw.Valid && strings.TrimSpace(raw.String) != "" {
		if err := json.Unmarshal([]byte(raw.String), &current); err != nil {
			return nil, fmt.Errorf("parse current metadata for handoff provenance: %w", err)
		}
	}

	for _, key := range protectedLiveMetadataKeys {
		if value, ok := current[key]; ok {
			merged[key] = value
		} else {
			delete(merged, key)
		}
	}
	return json.Marshal(merged)
}

// handoffsRawValue extracts the raw JSON bytes stored under MetaKeyHandoffs
// from a task's metadata JSON blob, returning "" only when the key is
// genuinely absent (including when the whole metadata blob is absent or
// null). Per AC-27, an absent key compares equal to the empty array, but a
// key that is *present* with an explicit null value is a distinct, corrupt
// shape ("present but not an array") — so a present null is returned as the
// literal string "null" rather than being collapsed into the same "" that
// means "absent", letting the caller (parseHandoffEntries) tell the two
// apart.
func handoffsRawValue(metadataJSON string) (string, error) {
	if strings.TrimSpace(metadataJSON) == "" || strings.TrimSpace(metadataJSON) == jsonNull {
		return "", nil
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal([]byte(metadataJSON), &metadata); err != nil {
		return "", fmt.Errorf("failed to parse metadata: %w", err)
	}
	raw, ok := metadata[models.MetaKeyHandoffs]
	if !ok {
		return "", nil
	}
	return string(raw), nil
}
