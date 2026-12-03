package models

import "time"

// SessionTurnTimingFilter selects retained agent turns for one plugin read.
// Exactly one of TaskID or SessionID is required. StartedFrom is inclusive
// and StartedBefore is exclusive; nil bounds are omitted. Limit is the maximum
// number of turn rows to return; zero asks the repository for target
// visibility only.
type SessionTurnTimingFilter struct {
	WorkspaceID   string
	TaskID        string
	SessionID     string
	StartedFrom   *time.Time
	StartedBefore *time.Time
	Limit         int
}

// SessionTurnTiming is one retained agent turn's public timing projection.
// CompletedAt stays nil for an open turn.
type SessionTurnTiming struct {
	TurnID      string
	SessionID   string
	StartedAt   time.Time
	CompletedAt *time.Time
}

// SessionTurnTimingResult reports the bounded timing rows plus whether the
// authorized target exists in the selected workspace. A visible target without
// matching turns returns no items rather than a not-found result.
type SessionTurnTimingResult struct {
	Items         []SessionTurnTiming
	TargetVisible bool
}
