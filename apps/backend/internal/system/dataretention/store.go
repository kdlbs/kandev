package dataretention

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jmoiron/sqlx"
)

const settingsKey = "archived_data_retention"

const (
	unreadableRevisionBase int64 = 1 << 51
	unreadableRevisionMask       = unreadableRevisionBase - 1
)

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
		r.Policy.Revision = unreadablePolicyRevision(raw)
		r.StoredPolicyReset = true
	}
	return r, nil
}

// unreadablePolicyRevision keeps a stable revision while the unreadable row
// remains stored. Its high, JavaScript-safe range prevents ordinary pre-reset
// revisions from matching the first replacement save.
func unreadablePolicyRevision(raw string) int64 {
	digest := sha256.Sum256([]byte(raw))
	return unreadableRevisionBase | int64(binary.BigEndian.Uint64(digest[:8])&uint64(unreadableRevisionMask))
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
	known := map[string]struct{}{"revision": {}}
	for _, target := range DefaultPolicy().targets() {
		known[target.name] = struct{}{}
	}
	for key := range fields {
		if _, ok := known[key]; !ok {
			return Policy{}, errors.New("invalid_stored_policy")
		}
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
	if r.Preparation.State == stateReady && !approved(&r) {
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
	for _, result := range op.Results {
		if result == nil {
			return errors.New("invalid_operation")
		}
	}
	if op.State != stateRunning || op.Kind == choiceBackup {
		return nil
	}
	if !r.Progress.Started || op.StartedAt.IsZero() || len(op.Targets) == 0 || r.Progress.Phase == "" ||
		!slices.Contains(op.Targets, r.Progress.Phase) || op.PolicyRevision != r.Policy.Revision ||
		r.Progress.Revision != r.Policy.Revision || !validOperationTargets(op.Targets) {
		return errors.New("invalid_operation")
	}
	if op.Kind == kindCleanup && (!approved(&r) ||
		!equalStrings(op.Targets, r.Policy.enabledTargets()) ||
		!equalCutoffs(op.Cutoffs, r.Policy.cutoffs(op.StartedAt))) {
		return errors.New("invalid_operation")
	}
	return nil
}

func validOperationTargets(targets []string) bool {
	known := DefaultPolicy().allTargets()
	for i, target := range targets {
		if !slices.Contains(known, target) || slices.Contains(targets[:i], target) {
			return false
		}
	}
	return true
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func equalCutoffs(actual, expected map[string]time.Time) bool {
	if len(actual) != len(expected) {
		return false
	}
	for target, cutoff := range expected {
		stored, ok := actual[target]
		if !ok || !stored.Equal(cutoff) {
			return false
		}
	}
	return true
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
	if s.opts.AdoptionProbeTx != nil {
		if s.opts.AdoptionProbeTx(ctx, tx) {
			return record{}, errCleanupPolicyAdopted
		}
	} else if s.opts.AdoptionProbe != nil && s.opts.AdoptionProbe(ctx) {
		return record{}, errCleanupPolicyAdopted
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
