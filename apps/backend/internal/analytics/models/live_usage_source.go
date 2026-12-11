package models

// LiveUsageSource identifies the source checked for a single authorized action.
// The scope and incarnations are internal evidence used to recheck the result.
type LiveUsageSource struct {
	ScopeID              string
	TaskIncarnationID    string
	SessionIncarnationID string
	TranscriptID         string
	Ineligible           bool
}
