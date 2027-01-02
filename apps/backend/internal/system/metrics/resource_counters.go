package metrics

import "time"

// ResourceProcessCounters is one owned process in an authenticated agentctl read.
type ResourceProcessCounters struct {
	PID       int    `json:"pid"`
	ParentPID int    `json:"parent_pid,omitempty"`
	GroupID   int    `json:"group_id,omitempty"`
	Birth     int64  `json:"birth"`
	Name      string `json:"name"`
	// Command is set only on request, with likely secrets masked.
	Command string `json:"command,omitempty"`
	// Program and Arguments split Command for display, from argv[0] and the rest
	// of argv. Each is set only on request, with likely secrets masked.
	Program   string `json:"program,omitempty"`
	Arguments string `json:"arguments,omitempty"`
	// WorkID is set only for a unique match with a background workload.
	WorkID     string  `json:"work_id,omitempty"`
	AgeSeconds float64 `json:"age_seconds"`
	// Overhead marks the agent, its launch chain and MCP servers. Their memory
	// does not count towards automatic visibility.
	Overhead      bool     `json:"overhead"`
	CPUSeconds    *float64 `json:"cpu_seconds"`
	ResidentBytes *uint64  `json:"resident_bytes"`
	ReadBytes     *uint64  `json:"read_bytes"`
	WriteBytes    *uint64  `json:"write_bytes"`

	// Args and StartedAt support matching inside agentctl and never leave it.
	Args      []string  `json:"-"`
	StartedAt time.Time `json:"-"`
}

// ResourceTreeCounters is the set of processes owned by one execution.
type ResourceTreeCounters struct {
	ObservedAt  time.Time `json:"observed_at"`
	MemoryBasis string    `json:"memory_basis"`
	Partial     bool      `json:"partial"`
	// CPUCores and MemoryLimitBytes are the execution environment's effective
	// capacity. Nil means unknown.
	CPUCores         *float64                  `json:"cpu_cores,omitempty"`
	MemoryLimitBytes *uint64                   `json:"memory_limit_bytes,omitempty"`
	Processes        []ResourceProcessCounters `json:"processes"`
}
