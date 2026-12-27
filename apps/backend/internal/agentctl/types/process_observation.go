package types

const (
	// ProcessObservationCapability advertises that this agentctl build retains
	// terminal process results with bounded output and accepts identity-bound
	// observation reads for a surviving instance.
	ProcessObservationCapability = "process-observation-v1"

	// ExecutorLockObservationCapability advertises an optional executor
	// capability to observe an owned lock ticket by queue, ticket, incarnation
	// and cursor. The default build does not implement a lock queue.
	ExecutorLockObservationCapability = "executor-lock-observation-v1"
)
