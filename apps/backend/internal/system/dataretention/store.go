package dataretention

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"
)

const settingsKey = "archived_data_retention"

type queryerContextWithRebind interface {
	sqlx.QueryerContext
	Rebind(string) string
}

// readRecord returns the stored record, or the default record when none is
// stored. A stored record this code cannot read (malformed JSON, an older
// shape, or a state no code path writes) also yields the default record, with
// StoredPolicyReset set: a retention setting that cannot be read must remove
// nothing and must stay replaceable by a new save, instead of failing every
// read and save.
func readRecord(ctx context.Context, q queryerContextWithRebind) (record, error) {
	var raw string
	err := sqlx.GetContext(ctx, q, &raw, q.Rebind(`SELECT value FROM settings WHERE key=?`), settingsKey)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultRecord(), nil
	}
	if err != nil {
		return record{}, err
	}
	r, err := decodeRecord(raw)
	if err != nil {
		r = defaultRecord()
		r.StoredPolicyReset = true
	}
	return r, nil
}

func decodeRecord(raw string) (record, error) {
	var stored struct {
		Policy json.RawMessage `json:"policy"`
	}
	if json.Unmarshal([]byte(raw), &stored) != nil || len(stored.Policy) == 0 {
		return record{}, errors.New("invalid_stored_policy")
	}
	var r record
	if json.Unmarshal([]byte(raw), &r) != nil || r.Version != recordVersion || r.Policy.Revision < 0 {
		return record{}, errors.New("invalid_stored_policy")
	}
	var err error
	r.Policy, err = decodeStoredPolicy(stored.Policy)
	if err != nil || r.Policy.Revision < 0 {
		return record{}, errors.New("invalid_stored_policy")
	}
	if r.Policy.validate() != nil {
		return record{}, errors.New("invalid_stored_policy")
	}
	if err := validateRecord(r); err != nil {
		return record{}, err
	}
	r.Supported = true
	r.Active = approved(&r)
	return r, nil
}

func decodeStoredPolicy(raw json.RawMessage) (Policy, error) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return Policy{}, errors.New("invalid_stored_policy")
	}
	for _, target := range DefaultPolicy().targets() {
		value, exists := fields[target.name]
		if !exists {
			defaultValue, err := json.Marshal(target.policy)
			if err != nil {
				return Policy{}, err
			}
			fields[target.name] = defaultValue
			continue
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return Policy{}, errors.New("invalid_stored_policy")
		}
	}
	defaulted, err := json.Marshal(fields)
	if err != nil {
		return Policy{}, err
	}
	var policy Policy
	if json.Unmarshal(defaulted, &policy) != nil {
		return Policy{}, errors.New("invalid_stored_policy")
	}
	return policy, nil
}

func validateRecord(r record) error {
	if err := validatePreparation(r); err != nil {
		return err
	}
	return validateOperation(r)
}

func validatePreparation(r record) error {
	switch r.Preparation.State {
	case stateNone, statePending, stateRunning, stateFailed, stateReady:
	default:
		return errors.New("invalid_preparation")
	}
	if r.Preparation.State != stateNone && r.Preparation.Choice != choiceBackup && r.Preparation.Choice != choiceSkip {
		return errors.New("invalid_preparation")
	}
	// A ready preparation approves exactly the saved revision; anything else is a
	// record no code path writes.
	if r.Preparation.State == stateReady && (r.ApprovedRevision != r.Policy.Revision || !r.Policy.anyEnabled()) {
		return errors.New("invalid_preparation")
	}
	return nil
}

func validateOperation(r record) error {
	op := r.Operation
	if op == nil {
		return nil
	}
	if op.ID == "" {
		return errors.New("invalid_operation")
	}
	switch op.Kind {
	case kindAnalysis, kindCleanup, choiceBackup:
	default:
		return errors.New("invalid_operation")
	}
	switch op.State {
	case stateRunning, stateSucceeded, stateFailed, statePartial, stateCancelled:
	default:
		return errors.New("invalid_operation")
	}
	if op.State == stateRunning && op.Kind != choiceBackup && !r.Progress.Started {
		return errors.New("invalid_operation")
	}
	return nil
}

func writeRecord(ctx context.Context, tx *sqlx.Tx, r record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,CURRENT_TIMESTAMP)
	 ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`), settingsKey, string(b))
	return err
}

func (s *Service) change(ctx context.Context, fn func(*record, *sqlx.Tx) error) (record, error) {
	if !s.supported() {
		return record{}, errors.New("unsupported")
	}
	tx, err := s.pool.Writer().BeginTxx(ctx, nil)
	if err != nil {
		return record{}, err
	}
	defer tx.Rollback() //nolint:errcheck // A committed transaction is already closed.
	// Acquire the writer lock before reading the policy, so saves, cancels, and
	// cleanup batches serialize through it.
	if _, err = tx.ExecContext(ctx, tx.Rebind(`UPDATE settings SET key=key WHERE key=?`), settingsKey); err != nil {
		return record{}, err
	}
	r, err := readRecord(ctx, tx)
	if err != nil {
		return r, err
	}
	if err = fn(&r, tx); err != nil {
		return r, err
	}
	r.Active = approved(&r)
	// A written record is readable, so it replaces any unreadable one.
	r.StoredPolicyReset = false
	if err = writeRecord(ctx, tx, r); err != nil {
		return r, err
	}
	return r, tx.Commit()
}
