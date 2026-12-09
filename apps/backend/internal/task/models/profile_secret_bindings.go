package models

import (
	"errors"
	"time"
)

const (
	// ProfileSecretKindAgent identifies an Agent profile slot owner.
	ProfileSecretKindAgent = "agent"
	// ProfileSecretKindExecutor identifies an Executor profile slot owner.
	ProfileSecretKindExecutor = "executor"
)

// ErrProfileSecretBindingConflict reports a stale revision or changed slot owner.
var ErrProfileSecretBindingConflict = errors.New("profile secret binding changed; reload and retry")

// ErrInvalidProfileSecretBinding identifies a rejected binding request.
var ErrInvalidProfileSecretBinding = errors.New("invalid workspace profile credential change")

// ProfileSecretBindingError identifies an authorized input without exposing its credential.
type ProfileSecretBindingError struct {
	SlotID string
	Err    error
}

func (e *ProfileSecretBindingError) Error() string { return e.Err.Error() }
func (e *ProfileSecretBindingError) Unwrap() error { return e.Err }

// ProfileSecretBinding stores binding metadata for one immutable profile slot.
// Eligibility and consuming-workspace authorization remain with their native owners.
// An empty SecretID retains an unbound tombstone and its monotonic revision.
type ProfileSecretBinding struct {
	WorkspaceID string    `json:"workspace_id" db:"workspace_id"`
	SlotID      string    `json:"slot_id" db:"slot_id"`
	ProfileKind string    `json:"profile_kind" db:"profile_kind"`
	ProfileID   string    `json:"profile_id" db:"profile_id"`
	SecretID    string    `json:"secret_id" db:"secret_id"`
	Revision    int64     `json:"revision" db:"revision"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

// ProfileSecretBindingPatch carries a server-verified owner and revision intent.
type ProfileSecretBindingPatch struct {
	SlotID           string `json:"slot_id"`
	ProfileKind      string `json:"profile_kind"`
	ProfileID        string `json:"profile_id"`
	SecretID         string `json:"secret_id"`
	ExpectedRevision int64  `json:"expected_revision"`
}
