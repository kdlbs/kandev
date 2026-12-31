package models

// LiveUsageSource identifies the source checked for a single authorized action.
// The scope and incarnations are internal evidence used to recheck the result.
type LiveUsageSource struct {
	ScopeID              string
	TaskIncarnationID    string
	SessionIncarnationID string
	TranscriptID         string
	Ineligible           bool
	// AgentReportedUsage is the complete first-row agent report through the
	// last finished turn, computed under the same authorization as the source.
	AgentReportedUsage *AgentReportedUsage
}

// AgentReportedUsage is read-only native usage evidence. Reported is true
// only when every finished turn has positive tokens and reported cost.
type AgentReportedUsage struct {
	Reported         bool
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	ReasoningTokens  int64
	TotalTokens      int64
	CostSubcents     int64
	Currency         string
}
