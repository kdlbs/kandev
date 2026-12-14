package models

import (
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

// SessionNotice is the committed presentation of one session advisory.
type SessionNotice struct {
	Key      string    `json:"key" db:"notice_key"`
	FirstAt  time.Time `json:"first_at" db:"first_at"`
	Revision int64     `json:"revision" db:"revision"`
	streams.SessionNotice
}

// SessionNoticeProjection reports the committed state of one session notice.
// Withheld is true when the occurrence was accepted but is not yet visible to
// the transcript.
type SessionNoticeProjection struct {
	Notice   SessionNotice
	Changed  bool
	Skipped  bool
	Withheld bool
}

// SessionNoticeVisibilityDecision is the lifecycle-owned visibility hint for
// one accepted session notice. Zero values keep ordinary visible delivery.
type SessionNoticeVisibilityDecision struct {
	// Pending stores the occurrence as pending for AttemptKey.
	Pending bool
	// Suppress stores the occurrence without exposing it.
	Suppress bool
	// Token scopes the decision to one startup notice window.
	Token uint64
	// AttemptKey scopes pending and suppressed rows to one startup attempt.
	AttemptKey string
	// RecordedModel is the provider-reported model that owns the occurrence.
	RecordedModel string
}
