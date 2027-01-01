package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

// Task origins reserved for environment setup tasks. They are server-owned
// provenance: request bodies cannot select them, and boards, quick-chat
// restore and ordinary history exclude them.
const (
	TaskOriginEnvironmentSetup = "environment_setup"
	TaskOriginEnvironmentCheck = "environment_check"
)

// IsEnvironmentSetupOrigin reports whether origin belongs to the ephemeral
// environment setup and check lifecycle.
func IsEnvironmentSetupOrigin(origin string) bool {
	return origin == TaskOriginEnvironmentSetup || origin == TaskOriginEnvironmentCheck
}

// EnvironmentSetupRevisionStatus tracks one proposed or saved setup version.
type EnvironmentSetupRevisionStatus string

const (
	EnvironmentSetupRevisionProposed   EnvironmentSetupRevisionStatus = "proposed"
	EnvironmentSetupRevisionChecking   EnvironmentSetupRevisionStatus = "checking"
	EnvironmentSetupRevisionFailed     EnvironmentSetupRevisionStatus = "failed"
	EnvironmentSetupRevisionActive     EnvironmentSetupRevisionStatus = "active"
	EnvironmentSetupRevisionSuperseded EnvironmentSetupRevisionStatus = "superseded"
	EnvironmentSetupRevisionDiscarded  EnvironmentSetupRevisionStatus = "discarded"
)

// IsOpenEnvironmentSetupRevisionStatus reports whether status occupies the
// profile's single open revision slot.
func IsOpenEnvironmentSetupRevisionStatus(status EnvironmentSetupRevisionStatus) bool {
	return status == EnvironmentSetupRevisionProposed ||
		status == EnvironmentSetupRevisionChecking ||
		status == EnvironmentSetupRevisionFailed
}

// EnvironmentSetupRepository is the per-repository part of a revision.
type EnvironmentSetupRepository struct {
	RepositoryID string `json:"repository_id"`
	BaseBranch   string `json:"base_branch,omitempty"`
	Script       string `json:"script"`
	CheckCommand string `json:"check_command,omitempty"`
}

// EnvironmentSetupRequiredSecret is a secret name the scripts need, declared
// by the agent without its value.
type EnvironmentSetupRequiredSecret struct {
	Key     string `json:"key"`
	Purpose string `json:"purpose"`
}

// EnvironmentSetupSecretBinding binds a required key to a stored secret at
// approval time.
type EnvironmentSetupSecretBinding struct {
	Key      string `json:"key"`
	SecretID string `json:"secret_id"`
}

// EnvironmentSetupRevision is one immutable script proposal or saved version.
type EnvironmentSetupRevision struct {
	ID                string                           `json:"id"`
	ExecutorProfileID string                           `json:"executor_profile_id"`
	RunID             string                           `json:"run_id,omitempty"`
	SourceTaskID      string                           `json:"source_task_id,omitempty"`
	SourceSessionID   string                           `json:"source_session_id,omitempty"`
	PrepareScript     *string                          `json:"prepare_script,omitempty"`
	BasePrepareScript *string                          `json:"base_prepare_script,omitempty"`
	Source            string                           `json:"source"` // agent or manual
	Status            EnvironmentSetupRevisionStatus   `json:"status"`
	SharedScript      string                           `json:"shared_script"`
	Repositories      []EnvironmentSetupRepository     `json:"repositories"`
	RequiredSecrets   []EnvironmentSetupRequiredSecret `json:"required_secrets"`
	SecretBindings    []EnvironmentSetupSecretBinding  `json:"secret_bindings"`
	Summary           string                           `json:"summary"`
	Digest            string                           `json:"digest"`
	ApprovedBy        string                           `json:"approved_by,omitempty"`
	ApprovedAt        *time.Time                       `json:"approved_at,omitempty"`
	CreatedAt         time.Time                        `json:"created_at"`
	UpdatedAt         time.Time                        `json:"updated_at"`
}

// EnvironmentSetupDigestInput is the canonical digest payload. It deliberately
// excludes IDs, summaries, timestamps and user attribution so the digest binds
// only to the content the user reviewed.
type EnvironmentSetupDigestInput struct {
	SharedScript      string                           `json:"shared_script"`
	Repositories      []EnvironmentSetupRepository     `json:"repositories"`
	RequiredSecrets   []EnvironmentSetupRequiredSecret `json:"required_secrets"`
	PrepareScript     *string                          `json:"prepare_script,omitempty"`
	BasePrepareScript *string                          `json:"base_prepare_script,omitempty"`
}

// ComputeEnvironmentSetupDigest returns the SHA-256 hex digest of a revision's
// scripts, repository checks, and required secret names.
func ComputeEnvironmentSetupDigest(shared string, repositories []EnvironmentSetupRepository, secrets []EnvironmentSetupRequiredSecret) string {
	return computeEnvironmentSetupDigest(shared, repositories, secrets, nil, nil)
}

func computeEnvironmentSetupDigest(
	shared string,
	repositories []EnvironmentSetupRepository,
	secrets []EnvironmentSetupRequiredSecret,
	prepareScript, basePrepareScript *string,
) string {
	repos := append([]EnvironmentSetupRepository(nil), repositories...)
	required := append([]EnvironmentSetupRequiredSecret(nil), secrets...)
	sort.SliceStable(required, func(i, j int) bool { return required[i].Key < required[j].Key })
	encoded, err := json.Marshal(EnvironmentSetupDigestInput{
		SharedScript:      shared,
		Repositories:      repos,
		RequiredSecrets:   required,
		PrepareScript:     prepareScript,
		BasePrepareScript: basePrepareScript,
	})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// RefreshDigest recomputes and stores the revision digest.
func (r *EnvironmentSetupRevision) RefreshDigest() {
	if r == nil {
		return
	}
	r.Digest = computeEnvironmentSetupDigest(
		r.SharedScript, r.Repositories, r.RequiredSecrets, r.PrepareScript, r.BasePrepareScript,
	)
}

// EnvironmentSetupRunStatus tracks one setup agent run.
type EnvironmentSetupRunStatus string

const (
	EnvironmentSetupRunStarting  EnvironmentSetupRunStatus = "starting"
	EnvironmentSetupRunActive    EnvironmentSetupRunStatus = "active"
	EnvironmentSetupRunFailed    EnvironmentSetupRunStatus = "failed"
	EnvironmentSetupRunFinished  EnvironmentSetupRunStatus = "finished"
	EnvironmentSetupRunCancelled EnvironmentSetupRunStatus = "cancelled"
)

// EnvironmentSetupRun links a setup task and session to a profile. It is the
// only authority that lets that task propose a setup for the profile.
type EnvironmentSetupRun struct {
	ID                string                    `json:"id"`
	ExecutorProfileID string                    `json:"executor_profile_id"`
	WorkspaceID       string                    `json:"workspace_id"`
	TaskID            string                    `json:"task_id"`
	SessionID         string                    `json:"session_id"`
	AgentProfileIDs   []string                  `json:"agent_profile_ids"`
	ExtraInstructions string                    `json:"extra_instructions,omitempty"`
	CreatedBy         string                    `json:"created_by,omitempty"`
	Status            EnvironmentSetupRunStatus `json:"status"`
	LaunchError       string                    `json:"error_message,omitempty"`
	CleanupError      string                    `json:"cleanup_error,omitempty"`
	CreatedAt         time.Time                 `json:"created_at"`
	UpdatedAt         time.Time                 `json:"updated_at"`
}

// EnvironmentSetupCheckKind distinguishes candidate clean checks, saved-setup
// verification, and agent-only checks.
type EnvironmentSetupCheckKind string

const (
	EnvironmentSetupCheckCandidate EnvironmentSetupCheckKind = "candidate"
	EnvironmentSetupCheckVerify    EnvironmentSetupCheckKind = "verify"
	EnvironmentSetupCheckAgents    EnvironmentSetupCheckKind = "agents"
)

// EnvironmentSetupCheckStatus tracks one environment check.
type EnvironmentSetupCheckStatus string

const (
	EnvironmentSetupCheckRunning     EnvironmentSetupCheckStatus = "running"
	EnvironmentSetupCheckPassed      EnvironmentSetupCheckStatus = "passed"
	EnvironmentSetupCheckFailed      EnvironmentSetupCheckStatus = "failed"
	EnvironmentSetupCheckCancelled   EnvironmentSetupCheckStatus = "cancelled"
	EnvironmentSetupCheckInterrupted EnvironmentSetupCheckStatus = "interrupted"
)

// EnvironmentSetupStepStatus tracks one step inside a check.
type EnvironmentSetupStepStatus string

const (
	EnvironmentSetupStepPending EnvironmentSetupStepStatus = "pending"
	EnvironmentSetupStepRunning EnvironmentSetupStepStatus = "running"
	EnvironmentSetupStepPassed  EnvironmentSetupStepStatus = "passed"
	EnvironmentSetupStepFailed  EnvironmentSetupStepStatus = "failed"
	EnvironmentSetupStepSkipped EnvironmentSetupStepStatus = "skipped"
)

// EnvironmentSetupCheckStep is one script or check command outcome.
type EnvironmentSetupCheckStep struct {
	Name         string                     `json:"name"`
	Kind         string                     `json:"kind"` // create, shared, repository, check, cleanup
	RepositoryID string                     `json:"repository_id,omitempty"`
	Command      string                     `json:"command,omitempty"`
	Status       EnvironmentSetupStepStatus `json:"status"`
	ExitCode     *int                       `json:"exit_code,omitempty"`
	Output       string                     `json:"output,omitempty"`
	Error        string                     `json:"error,omitempty"`
	DurationMs   int64                      `json:"duration_ms,omitempty"`
}

// EnvironmentSetupCheck is one clean check or agent check run.
type EnvironmentSetupCheck struct {
	ID                string                      `json:"id"`
	ExecutorProfileID string                      `json:"executor_profile_id"`
	RevisionID        string                      `json:"revision_id,omitempty"`
	Kind              EnvironmentSetupCheckKind   `json:"kind"`
	Status            EnvironmentSetupCheckStatus `json:"status"`
	TaskID            string                      `json:"task_id,omitempty"`
	AgentProfileIDs   []string                    `json:"agent_profile_ids,omitempty"`
	Steps             []EnvironmentSetupCheckStep `json:"steps"`
	CleanupError      string                      `json:"cleanup_error,omitempty"`
	ErrorMessage      string                      `json:"error_message,omitempty"`
	CreatedAt         time.Time                   `json:"created_at"`
	UpdatedAt         time.Time                   `json:"updated_at"`
	StartedAt         *time.Time                  `json:"started_at,omitempty"`
	FinishedAt        *time.Time                  `json:"finished_at,omitempty"`
}

// Agent check level values.
const (
	EnvironmentSetupAgentPassed = "passed"
	EnvironmentSetupAgentFailed = "failed"
	EnvironmentSetupAgentNotRun = "not_run"
)

// EnvironmentSetupAgentResult is the latest check evidence for one agent
// profile on one executor profile.
type EnvironmentSetupAgentResult struct {
	ExecutorProfileID string    `json:"executor_profile_id"`
	AgentProfileID    string    `json:"agent_profile_id"`
	Installed         string    `json:"installed"`
	SignedIn          string    `json:"signed_in"`
	Prompted          string    `json:"prompted"`
	Unsupported       bool      `json:"unsupported"`
	Message           string    `json:"message,omitempty"`
	ConfigFingerprint string    `json:"config_fingerprint"`
	CheckedAt         time.Time `json:"checked_at"`
}

// Environment setup persistence sentinels. HTTP handlers map them to stable
// conflict codes and not-found responses.
var (
	ErrEnvironmentSetupRevisionNotFound      = errors.New("environment setup revision not found")
	ErrEnvironmentSetupRunNotFound           = errors.New("environment setup run not found")
	ErrEnvironmentSetupCheckNotFound         = errors.New("environment setup check not found")
	ErrEnvironmentSetupRevisionChanged       = errors.New("environment setup revision changed")
	ErrEnvironmentSetupActiveRevisionChanged = errors.New("active environment setup revision changed")
	ErrEnvironmentSetupProposalOpen          = errors.New("environment setup proposal is already open")
	ErrEnvironmentSetupPrepareScriptChanged  = errors.New("prepare_script_changed")
	ErrEnvironmentSetupRunActive             = errors.New("environment setup run already active")
	ErrEnvironmentSetupRunInactive           = errors.New("environment setup run is no longer active")
	ErrEnvironmentSetupRunNotStarting        = errors.New("environment setup run is no longer starting")
	ErrEnvironmentSetupCheckRunning          = errors.New("environment setup check already running")
)
