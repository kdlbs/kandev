package dataretention

// Operation kinds and lifecycle states. They are persisted in the settings
// record and match the tool payload retention vocabulary, so the settings
// surface reads both policies the same way.
const (
	kindAnalysis = "analysis"
	kindCleanup  = "cleanup"
	choiceBackup = "backup"
	choiceSkip   = "skip"

	stateNone      = "none"
	statePending   = "pending"
	stateRunning   = "running"
	stateReady     = "ready"
	stateFailed    = "failed"
	stateSucceeded = "succeeded"
	statePartial   = "partial"
	stateCancelled = "cancelled"
)
