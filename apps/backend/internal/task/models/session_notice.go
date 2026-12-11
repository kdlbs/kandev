package models

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// SessionNotice is the committed presentation of one session advisory.
type SessionNotice struct {
	Key      string    `json:"key" db:"notice_key"`
	FirstAt  time.Time `json:"first_at" db:"first_at"`
	Revision int64     `json:"revision" db:"revision"`
	streams.SessionNotice
}

type SessionNoticeProjection struct {
	Notice  SessionNotice
	Changed bool
	Skipped bool
}
