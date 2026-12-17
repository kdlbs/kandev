package projects

import "strings"

const (
	DelegationModeAdvisory = "advisory"
	DelegationModeEnforced = "enforced"

	WorkerStateWorking        = "working"
	WorkerStateReviewable     = "reviewable"
	WorkerStateAccepted       = "accepted"
	WorkerStateArchivePending = "archive_pending"
	WorkerStateArchived       = "archived"
	WorkerStateArchiveBlocked = "archive_blocked"

	ReportDeliveryPending   = "pending"
	ReportDeliveryQueued    = "queued"
	ReportDeliveryDelivered = "delivered"

	EventKindReport   = "report"
	EventKindQuestion = "question"

	ActionAccept         = "accept"
	ActionRequestChanges = "request_changes"
	ActionCancelCleanup  = "cancel_cleanup"
	ActionRetryCleanup   = "retry_cleanup"

	ActionAllowedAccept         = "accept"
	ActionAllowedRequestChanges = "request_changes"
	ActionAllowedCancelCleanup  = "cancel_cleanup"
	ActionAllowedRetryCleanup   = "retry_cleanup"
	ActionAllowedArchive        = "archive"
)

// WorkerReview is the durable review and cleanup state for one direct worker.
type WorkerReview struct {
	WorkerTaskID   string `db:"worker_task_id"`
	ProjectID      string `db:"project_id"`
	Generation     int64  `db:"generation"`
	AutoArchive    bool   `db:"auto_archive"`
	State          string `db:"state"`
	LatestReportID string `db:"latest_report_id"`
	BlockedReason  string `db:"blocked_reason"`
	CleanupEpoch   int64  `db:"cleanup_epoch"`
	UpdatedAt      int64  `db:"updated_at"`
}

// WorkerReport is one immutable worker submission tied to a generation and turn.
type WorkerReport struct {
	ID           string   `json:"id" db:"id"`
	WorkerTaskID string   `json:"worker_task_id" db:"worker_task_id"`
	ProjectID    string   `json:"project_id" db:"project_id"`
	Generation   int64    `json:"generation" db:"generation"`
	TurnID       string   `json:"turn_id" db:"turn_id"`
	SubmissionID string   `json:"submission_id" db:"submission_id"`
	Summary      string   `json:"summary" db:"summary"`
	Artifacts    []string `json:"artifacts" db:"-"`
	CreatedAt    int64    `json:"created_at" db:"created_at"`
}

// ProjectWorkerEvent is one durable delivery outbox entry for a report or question.
type ProjectWorkerEvent struct {
	ID          string `db:"id"`
	ProjectID   string `db:"project_id"`
	Seq         int64  `db:"seq"`
	SessionID   string `db:"session_id"`
	Incarnation string `db:"incarnation"`
	Kind        string `db:"kind"`
	SourceID    string `db:"source_id"`
	Delivery    string `db:"delivery"`
	Attempts    int64  `db:"attempts"`
	LastError   string `db:"last_error"`
	PayloadJSON string `db:"payload_json"`
	CreatedAt   int64  `db:"created_at"`
	UpdatedAt   int64  `db:"updated_at"`
}

// HistoryItem is one accepted worker handoff exposed in project history.
type HistoryItem struct {
	WorkerTaskID string   `json:"worker_task_id"`
	Generation   int64    `json:"generation"`
	ReportID     string   `json:"report_id"`
	Summary      string   `json:"summary"`
	Artifacts    []string `json:"artifacts"`
	AcceptedAt   int64    `json:"accepted_at"`
	ArchiveState string   `json:"archive_state"`
	HistoryLink  string   `json:"history_link"`
}

// WorkerActionRequest carries the optimistic identity of a review mutation.
type WorkerActionRequest struct {
	WorkerTaskID string `json:"worker_task_id,omitempty"`
	ReportID     string `json:"report_id"`
	Generation   int64  `json:"generation"`
	RequestID    string `json:"request_id"`
	Message      string `json:"message,omitempty"`
}

// WorkerReportRequest is a worker-authored report. Worker identity and turn come
// from the authenticated caller, never from this payload.
type WorkerReportRequest struct {
	SubmissionID string   `json:"submission_id"`
	Summary      string   `json:"summary"`
	Artifacts    []string `json:"artifacts"`
}

// WorkerReportResult is returned by report_agent_project_worker_kandev.
type WorkerReportResult struct {
	ReportID   string `json:"report_id"`
	Generation int64  `json:"generation"`
	Delivery   string `json:"delivery"`
}

// MessageWorkerRequest is the coordinator follow-up or question answer payload.
type MessageWorkerRequest struct {
	WorkerTaskID      string `json:"worker_task_id"`
	Message           string `json:"message"`
	ReplyToQuestionID string `json:"reply_to_question_id,omitempty"`
	RequestID         string `json:"-"`
}

// MessageWorkerResult is returned by message_agent_project_worker_kandev.
type MessageWorkerResult struct {
	Status string `json:"status"`
}

// WorkerHandoff is the durable accepted report projection.
type WorkerHandoff struct {
	ReportID     string   `db:"report_id"`
	ProjectID    string   `db:"project_id"`
	WorkerTaskID string   `db:"worker_task_id"`
	Generation   int64    `db:"generation"`
	Summary      string   `db:"summary"`
	Artifacts    []string `db:"-"`
	AcceptedAt   int64    `db:"accepted_at"`
	ArchiveState string   `db:"archive_state"`
}

func normalizeDelegationMode(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", DelegationModeAdvisory:
		return DelegationModeAdvisory, true
	case DelegationModeEnforced:
		return DelegationModeEnforced, true
	default:
		return "", false
	}
}
