package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
)

// PersistSessionCatalogAvailability updates only provider availability. Host
// notice eligibility is deliberately checked by the separate settlement CAS.
func (r *Repository) PersistSessionCatalogAvailability(ctx context.Context, sessionID string, owner sessioncatalog.Owner, result sessioncatalog.Discovery) (*sessioncatalog.ProviderCatalog, error) {
	if err := sessioncatalog.ValidateDiscovery(&result); err != nil {
		return nil, err
	}
	if owner.ExecutionID == "" || owner.SourceGeneration == 0 {
		return nil, errors.New("invalid provider catalog owner")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	profileID, metadata, err := r.lockCatalogProviderOwner(ctx, tx, sessionID, &owner)
	if err != nil || metadata == nil {
		return nil, err
	}
	snapshot := make(map[string]json.RawMessage)
	if err := json.Unmarshal(metadata[models.SessionMetaKeyACPModelState], &snapshot); err != nil {
		return nil, err
	}
	provider, err := nextSessionProviderCatalog(snapshot[sessioncatalog.ProviderMetadataField], profileID, &owner, &result)
	if err != nil || provider == nil {
		return nil, err
	}
	encoded, err := json.Marshal(provider)
	if err != nil {
		return nil, err
	}
	snapshot[sessioncatalog.ProviderMetadataField] = encoded
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return nil, err
	}
	if len(payload) > 2<<20 {
		return nil, errors.New("provider catalog snapshot exceeds metadata limit")
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), models.SessionMetaKeyACPModelState, string(payload), r.nowUTC(), sessionID)...)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return provider, nil
}

func (r *Repository) lockCatalogProviderOwner(ctx context.Context, tx *sqlx.Tx, sessionID string, owner *sessioncatalog.Owner) (string, map[string]json.RawMessage, error) {
	var profileID string
	err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT execution_profile_id FROM executors_running WHERE session_id = ? AND agent_execution_id = ?`), sessionID, owner.ExecutionID).Scan(&profileID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && profileID == "" {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	metadata, err := r.lockCatalogSessionOwner(ctx, tx, sessionID, owner.ExecutionID, profileID, catalogOwnerTerminal)
	if err != nil || metadata == nil {
		return "", nil, err
	}
	source, err := catalogSettingsSource(metadata)
	if err != nil {
		return "", nil, err
	}
	if source.ExecutionID != owner.ExecutionID || source.AttemptID != owner.AttemptID || source.Generation != owner.SourceGeneration {
		return "", nil, nil
	}
	return profileID, metadata, nil
}

func nextSessionProviderCatalog(raw json.RawMessage, profileID string, owner *sessioncatalog.Owner, result *sessioncatalog.Discovery) (*sessioncatalog.ProviderCatalog, error) {
	var previous sessioncatalog.ProviderCatalog
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &previous); err != nil {
			return nil, err
		}
		if previous.Owner == *owner && previous.Result.Generation >= result.Generation {
			return nil, nil
		}
	}
	if previous.Revision == math.MaxUint64 {
		return nil, errors.New("provider catalog revision is exhausted")
	}
	return &sessioncatalog.ProviderCatalog{Revision: previous.Revision + 1, Owner: *owner, ProfileID: profileID, Result: *result}, nil
}

// removeSessionMetadataKeysKeepingProviderCatalog removes keys from the
// session's current metadata. When acp_model_state is removed, its provider
// catalog record survives alone, keeping its revision and owner provenance:
// the revision stays monotonic across source rotations, and the next owner's
// record supersedes it. The caller's row write has already locked the session,
// so the record is the current stored one.
func (r *Repository) removeSessionMetadataKeysKeepingProviderCatalog(ctx context.Context, tx *sqlx.Tx, sessionID string, keys []string, updatedAt time.Time) error {
	var record json.RawMessage
	if slices.Contains(keys, models.SessionMetaKeyACPModelState) {
		var err error
		if record, err = r.storedSessionProviderCatalog(ctx, tx, sessionID); err != nil {
			return err
		}
	}
	if err := r.removeSessionMetadataKeys(ctx, tx, sessionID, keys, updatedAt); err != nil || record == nil {
		return err
	}
	payload, err := json.Marshal(map[string]json.RawMessage{sessioncatalog.ProviderMetadataField: record})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), models.SessionMetaKeyACPModelState, string(payload), updatedAt, sessionID)...)
	return err
}

// SetSessionModelStateKeepingProviderCatalog replaces acp_model_state with
// state while keeping the stored provider catalog record, read under the
// session row lock in the same transaction. Provider availability persistence
// is the record's only author: a record carried by state is ignored, so a
// concurrently committed revision is never replaced by an older copy.
func (r *Repository) SetSessionModelStateKeepingProviderCatalog(ctx context.Context, sessionID string, state any) error {
	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("failed to serialize metadata value: %w", err)
	}
	var snapshot map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &snapshot); err != nil || snapshot == nil {
		return errors.New("acp model state must be a JSON object")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	found, err := lockTaskSessionRow(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("agent session not found: %s", sessionID)
	}
	record, err := r.storedSessionProviderCatalog(ctx, tx, sessionID)
	if err != nil {
		return err
	}
	delete(snapshot, sessioncatalog.ProviderMetadataField)
	if record != nil {
		snapshot[sessioncatalog.ProviderMetadataField] = record
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(metadataKeyUpdateQuery("task_sessions", r.db.DriverName())), metadataKeyUpdateArgs(r.db.DriverName(), models.SessionMetaKeyACPModelState, string(payload), r.nowUTC(), sessionID)...); err != nil {
		return err
	}
	return tx.Commit()
}

// storedSessionProviderCatalog returns the stored provider record, or nil when
// acp_model_state is absent or carries no record object.
func (r *Repository) storedSessionProviderCatalog(ctx context.Context, tx *sqlx.Tx, sessionID string) (json.RawMessage, error) {
	var raw string
	if err := tx.QueryRowContext(ctx, r.db.Rebind(`SELECT COALESCE(metadata, '{}') FROM task_sessions WHERE id = ?`), sessionID).Scan(&raw); err != nil {
		return nil, err
	}
	metadata := make(map[string]json.RawMessage)
	if raw != "" && raw != jsonNull {
		if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
			return nil, err
		}
	}
	var state map[string]json.RawMessage
	if json.Unmarshal(metadata[models.SessionMetaKeyACPModelState], &state) != nil {
		return nil, nil
	}
	record := bytes.TrimSpace(state[sessioncatalog.ProviderMetadataField])
	if len(record) == 0 || record[0] != '{' {
		return nil, nil
	}
	return record, nil
}
