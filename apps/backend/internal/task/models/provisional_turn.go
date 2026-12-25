package models

// ProvisionalTurnRelease reports what happened to a turn that a refused message
// opened before its prompt was admitted.
type ProvisionalTurnRelease string

const (
	// ProvisionalTurnKept means another prompt can own the turn, the turn is
	// already complete, or the turn no longer exists.
	ProvisionalTurnKept ProvisionalTurnRelease = "kept"
	// ProvisionalTurnRemoved means that no message referenced the turn.
	ProvisionalTurnRemoved ProvisionalTurnRelease = "removed"
	// ProvisionalTurnClosed means that messages reference the turn, so it was
	// closed with zero duration.
	ProvisionalTurnClosed ProvisionalTurnRelease = "closed"
)
