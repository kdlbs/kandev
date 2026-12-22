package models

import (
	"bytes"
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
	CreatedAt         time.Time
	UpdatedAt         time.Time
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
