package models

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	WorkflowReviewMessageVersion  = 1
	WorkflowReviewMessageMaxBytes = 8192
	WorkflowReviewMaxFindingIDs   = 32
	WorkflowReviewMaxIDBytes      = 128
)

const (
	WorkflowReviewKindCorrection = "correction"
	WorkflowReviewKindEvidence   = "evidence"
	WorkflowReviewKindVerdict    = "verdict"
	WorkflowReviewKindReply      = "reply"
)

const (
	WorkflowReviewDispositionPass             = "pass"
	WorkflowReviewDispositionChangesRequested = "changes_requested"
	WorkflowReviewDispositionBlocked          = "blocked"
)

const (
	WorkflowReviewStateRequested        = "requested"
	WorkflowReviewStateChangesRequested = "changes_requested"
	WorkflowReviewStateApproved         = "approved"
	WorkflowReviewStateBlocked          = "blocked"
	WorkflowReviewStateStale            = "stale"
	WorkflowReviewStateSkipped          = "skipped"
	WorkflowReviewFindingStateOpen      = "open"
	WorkflowReviewFindingStateResolved  = "resolved"
	WorkflowReviewFindingStateDismissed = "dismissed"
)

var (
	ErrWorkflowReviewMessageInvalid = errors.New("workflow review message is invalid")
	ErrWorkflowReviewNotFound       = errors.New("workflow review candidate not found")
	ErrWorkflowReviewStale          = errors.New("workflow review candidate is stale")
	ErrWorkflowReviewForbidden      = errors.New("workflow review actor is not authorized")
)

// WorkflowReviewMessage is the bounded trusted metadata attached to a peer
// message about one review candidate. Actor, target task and reviewer identity
// are resolved server-side and never come from this payload.
type WorkflowReviewMessage struct {
	Version           int      `json:"version"`
	Kind              string   `json:"kind"`
	RequestID         string   `json:"request_id"`
	CandidateRef      string   `json:"candidate_ref"`
	RelatedFindingIDs []string `json:"related_finding_ids,omitempty"`
	EvidenceVersion   int64    `json:"evidence_version,omitempty"`
	Disposition       string   `json:"disposition,omitempty"`
}

// WorkflowReviewCandidate is one offered candidate under review.
type WorkflowReviewCandidate struct {
	CandidateRef      string
	TaskID            string
	WorkspaceID       string
	WorkflowID        string
	SourceStepID      string
	DestinationStepID string
	SourceEntryID     int64
	SourceSessionID   string
	ReviewerSessionID string
	RequestID         string
	LineageID         string
	SourceSignalID    string
	Generation        int64
	EvidenceVersion   int64
	ReviewState       string
	Disposition       string
	InputDigest       string
	// InputGeneration is the durable monotonic generation of the candidate's
	// observed provider/local inputs when this review was offered.
	InputGeneration int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// WorkflowReviewFinding is an unresolved or resolved structured review item.
type WorkflowReviewFinding struct {
	FindingID       string
	TaskID          string
	LineageID       string
	CandidateRef    string
	RequestID       string
	AuthorSessionID string
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// WorkflowReviewReference is the bounded reference carried in handoff metadata.
type WorkflowReviewReference struct {
	CandidateRef      string   `json:"candidate_ref"`
	RequestID         string   `json:"request_id"`
	LineageID         string   `json:"lineage_id"`
	Generation        int64    `json:"generation"`
	EvidenceVersion   int64    `json:"evidence_version"`
	ReviewerSessionID string   `json:"reviewer_session_id,omitempty"`
	OpenFindingIDs    []string `json:"open_finding_ids,omitempty"`
}

// WorkflowReviewMessageResult is the compact result of an accepted review
// message. It records review judgement only and never advances a step.
type WorkflowReviewMessageResult struct {
	CandidateRef    string
	RequestID       string
	Generation      int64
	EvidenceVersion int64
	ReviewState     string
	Disposition     string
	FindingID       string
	OpenFindingIDs  []string
}

// ParseWorkflowReviewMessage strictly decodes and validates one bounded
// workflow_message object. Unknown fields and unsupported versions fail before
// enqueue.
func ParseWorkflowReviewMessage(raw json.RawMessage) (*WorkflowReviewMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if len(trimmed) > WorkflowReviewMessageMaxBytes {
		return nil, fmt.Errorf("%w: workflow_message exceeds %d bytes", ErrWorkflowReviewMessageInvalid, WorkflowReviewMessageMaxBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var message WorkflowReviewMessage
	if err := decoder.Decode(&message); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrWorkflowReviewMessageInvalid, err)
	}
	if decoder.More() {
		return nil, fmt.Errorf("%w: trailing data", ErrWorkflowReviewMessageInvalid)
	}
	if err := message.Validate(); err != nil {
		return nil, err
	}
	return &message, nil
}

// Validate enforces the closed message contract.
func (m *WorkflowReviewMessage) Validate() error {
	if m == nil {
		return fmt.Errorf("%w: message is missing", ErrWorkflowReviewMessageInvalid)
	}
	if m.Version != WorkflowReviewMessageVersion {
		return fmt.Errorf("%w: unsupported version", ErrWorkflowReviewMessageInvalid)
	}
	if err := validateWorkflowReviewMessageKind(m.Kind); err != nil {
		return err
	}
	if err := validateWorkflowReviewMessageIdentity(m); err != nil {
		return err
	}
	return validateWorkflowReviewMessagePayload(m)
}

func validateWorkflowReviewMessageKind(kind string) error {
	switch kind {
	case WorkflowReviewKindCorrection, WorkflowReviewKindEvidence, WorkflowReviewKindVerdict, WorkflowReviewKindReply:
		return nil
	default:
		return fmt.Errorf("%w: unsupported kind", ErrWorkflowReviewMessageInvalid)
	}
}

func validateWorkflowReviewMessageIdentity(m *WorkflowReviewMessage) error {
	if err := validateWorkflowReviewID("request_id", m.RequestID); err != nil {
		return err
	}
	if err := validateWorkflowReviewID("candidate_ref", m.CandidateRef); err != nil {
		return err
	}
	if len(m.RelatedFindingIDs) > WorkflowReviewMaxFindingIDs {
		return fmt.Errorf("%w: too many related finding ids", ErrWorkflowReviewMessageInvalid)
	}
	for _, id := range m.RelatedFindingIDs {
		if err := validateWorkflowReviewID("related_finding_ids", id); err != nil {
			return err
		}
	}
	return nil
}

func validateWorkflowReviewMessagePayload(m *WorkflowReviewMessage) error {
	if m.Kind == WorkflowReviewKindEvidence && m.EvidenceVersion <= 0 {
		return fmt.Errorf("%w: evidence requires evidence_version", ErrWorkflowReviewMessageInvalid)
	}
	if m.Kind == WorkflowReviewKindVerdict {
		if !ValidWorkflowReviewDisposition(m.Disposition) {
			return fmt.Errorf("%w: verdict requires a supported disposition", ErrWorkflowReviewMessageInvalid)
		}
	} else if m.Disposition != "" {
		return fmt.Errorf("%w: disposition is only valid for verdicts", ErrWorkflowReviewMessageInvalid)
	}
	if m.Kind != WorkflowReviewKindEvidence && m.EvidenceVersion < 0 {
		return fmt.Errorf("%w: evidence_version must be positive", ErrWorkflowReviewMessageInvalid)
	}
	return nil
}

// ValidWorkflowReviewDisposition reports whether disposition is supported.
func ValidWorkflowReviewDisposition(value string) bool {
	switch value {
	case WorkflowReviewDispositionPass, WorkflowReviewDispositionChangesRequested, WorkflowReviewDispositionBlocked:
		return true
	default:
		return false
	}
}

func validateWorkflowReviewID(field, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed != value || len(value) > WorkflowReviewMaxIDBytes || !utf8.ValidString(value) ||
		strings.ContainsAny(value, "\r\n\t") {
		return fmt.Errorf("%w: %s is invalid", ErrWorkflowReviewMessageInvalid, field)
	}
	return nil
}

// CanonicalJSON returns a stable bounded encoding used by operation replay
// comparisons and evidence digests.
func (m *WorkflowReviewMessage) CanonicalJSON() string {
	if m == nil {
		return ""
	}
	copyMessage := *m
	if len(copyMessage.RelatedFindingIDs) > 0 {
		ids := append([]string(nil), copyMessage.RelatedFindingIDs...)
		sort.Strings(ids)
		copyMessage.RelatedFindingIDs = ids
	}
	encoded, _ := json.Marshal(copyMessage)
	return string(encoded)
}

// Digest returns a stable SHA-256 digest of the canonical message.
func (m *WorkflowReviewMessage) Digest() string {
	canonical := m.CanonicalJSON()
	if canonical == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(digest[:])
}

// NewWorkflowReviewID mints an opaque public review identifier.
func NewWorkflowReviewID(prefix string) string {
	return prefix + uuid.NewString()
}

// WorkflowReviewReferenceFor builds the bounded handoff reference.
func WorkflowReviewReferenceFor(candidate *WorkflowReviewCandidate, openFindingIDs []string) *WorkflowReviewReference {
	if candidate == nil {
		return nil
	}
	return &WorkflowReviewReference{
		CandidateRef: candidate.CandidateRef, RequestID: candidate.RequestID,
		LineageID: candidate.LineageID, Generation: candidate.Generation,
		EvidenceVersion: candidate.EvidenceVersion, ReviewerSessionID: candidate.ReviewerSessionID,
		OpenFindingIDs: append([]string(nil), openFindingIDs...),
	}
}

// WorkflowReviewPRInput is the semantic identity of one linked change request
// used for review input binding. Evidence-only provider updates such as check
// rollups, comments and observation timestamps are deliberately excluded.
type WorkflowReviewPRInput struct {
	CandidateID string `json:"candidate_id"`
	State       string `json:"state,omitempty"`
	HeadSHA     string `json:"head_sha,omitempty"`
	BaseSHA     string `json:"base_sha,omitempty"`
}

// WorkflowReviewLocalInput is one session's latest local workspace content
// digest. Session identity stays opaque; only the digest binds material edits.
type WorkflowReviewLocalInput struct {
	SessionID string `json:"session_id"`
	Digest    string `json:"digest"`
}

// WorkflowReviewInputSnapshot is the canonical input set compared across
// review renewal, evidence updates and transition admission.
type WorkflowReviewInputSnapshot struct {
	TaskID      string                     `json:"task_id"`
	WorkflowID  string                     `json:"workflow_id,omitempty"`
	StepID      string                     `json:"step_id,omitempty"`
	EntryID     int64                      `json:"entry_id,omitempty"`
	PRs         []WorkflowReviewPRInput    `json:"prs,omitempty"`
	Locals      []WorkflowReviewLocalInput `json:"locals,omitempty"`
	CandidateID string                     `json:"fallback_candidate_id,omitempty"`
	HeadSHA     string                     `json:"fallback_head_sha,omitempty"`
	BaseSHA     string                     `json:"fallback_base_sha,omitempty"`
	ExtraDigest string                     `json:"extra_digest,omitempty"`
}

// WorkflowReviewInputDigest computes the bounded stable digest for the supplied
// semantic inputs. Arrays are sorted so provider read order cannot churn a
// review request.
func WorkflowReviewInputDigest(input WorkflowReviewInputSnapshot) string {
	snapshot := input
	snapshot.PRs = append([]WorkflowReviewPRInput(nil), input.PRs...)
	for i := range snapshot.PRs {
		snapshot.PRs[i] = WorkflowReviewPRInput{
			CandidateID: strings.TrimSpace(snapshot.PRs[i].CandidateID),
			State:       strings.ToLower(strings.TrimSpace(snapshot.PRs[i].State)),
			HeadSHA:     strings.TrimSpace(snapshot.PRs[i].HeadSHA),
			BaseSHA:     strings.TrimSpace(snapshot.PRs[i].BaseSHA),
		}
	}
	sort.Slice(snapshot.PRs, func(i, j int) bool {
		return snapshot.PRs[i].CandidateID < snapshot.PRs[j].CandidateID
	})
	snapshot.Locals = append([]WorkflowReviewLocalInput(nil), input.Locals...)
	for i := range snapshot.Locals {
		snapshot.Locals[i].SessionID = strings.TrimSpace(snapshot.Locals[i].SessionID)
		snapshot.Locals[i].Digest = strings.TrimSpace(snapshot.Locals[i].Digest)
	}
	sort.Slice(snapshot.Locals, func(i, j int) bool {
		return snapshot.Locals[i].SessionID < snapshot.Locals[j].SessionID
	})
	snapshot.ExtraDigest = strings.TrimSpace(snapshot.ExtraDigest)
	encoded, _ := json.Marshal(snapshot)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

// WorkflowReviewPRBaseSHA extracts the observation-only base SHA persisted in
// inbox evidence without depending on provider package types.
func WorkflowReviewPRBaseSHA(inboxEvidence string) string {
	trimmed := strings.TrimSpace(inboxEvidence)
	if trimmed == "" {
		return ""
	}
	var evidence struct {
		BaseSHA string `json:"base_sha"`
	}
	if err := json.Unmarshal([]byte(trimmed), &evidence); err != nil {
		return ""
	}
	return strings.TrimSpace(evidence.BaseSHA)
}

type workflowReviewMoveDigestKey struct{}

type workflowReviewMoveDigest struct {
	taskID     string
	stepID     string
	digest     string
	generation int64
}

// WithWorkflowReviewMoveDigest binds the current semantic review inputs to a
// transition commit so the repository can reject stale review authority.
func WithWorkflowReviewMoveDigest(ctx context.Context, taskID, stepID, digest string) context.Context {
	return WithWorkflowReviewMoveGuard(ctx, taskID, stepID, digest, 0)
}

// WithWorkflowReviewMoveGuard binds the current semantic review inputs and
// their durable monotonic observation generation to a transition commit.
func WithWorkflowReviewMoveGuard(
	ctx context.Context,
	taskID, stepID, digest string,
	generation int64,
) context.Context {
	return context.WithValue(ctx, workflowReviewMoveDigestKey{}, workflowReviewMoveDigest{
		taskID: taskID, stepID: stepID, digest: strings.TrimSpace(digest), generation: generation,
	})
}

// WorkflowReviewMoveDigestFromContext returns the review input digest bound
// to one automatic transition admission.
func WorkflowReviewMoveDigestFromContext(ctx context.Context, taskID, stepID string) (string, bool) {
	_, digest, ok := WorkflowReviewMoveGuardFromContext(ctx, taskID, stepID)
	return digest, ok
}

// WorkflowReviewMoveGuardFromContext returns the bound review digest and
// durable observation generation. Generation zero is valid until the first
// observed input write.
func WorkflowReviewMoveGuardFromContext(ctx context.Context, taskID, stepID string) (int64, string, bool) {
	value, ok := ctx.Value(workflowReviewMoveDigestKey{}).(workflowReviewMoveDigest)
	if !ok || value.taskID != taskID || value.stepID != stepID || value.digest == "" {
		return 0, "", false
	}
	return value.generation, value.digest, true
}

// WorkflowReviewWaitGeneration is the generation-and-disposition identity of
// one review candidate used by durable reviewer_reply waits.
func WorkflowReviewWaitGeneration(candidate *WorkflowReviewCandidate) string {
	if candidate == nil {
		return ""
	}
	return candidate.RequestID + ":" + fmt.Sprintf("%d:%d:%s",
		candidate.Generation, candidate.EvidenceVersion, candidate.ReviewState)
}

// WorkflowReviewWaitCursor adds the candidate update observation to the
// generation identity so a reply that records no state transition still wakes
// a subscribed waiter.
func WorkflowReviewWaitCursor(candidate *WorkflowReviewCandidate) string {
	if candidate == nil {
		return ""
	}
	updatedAt := ""
	if !candidate.UpdatedAt.IsZero() {
		updatedAt = candidate.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%d:%d:%s:%s",
		candidate.Generation, candidate.EvidenceVersion, candidate.ReviewState, updatedAt)
}
