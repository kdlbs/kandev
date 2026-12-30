package metrics

import "time"

const SourceKindBackend = "backend"

type Snapshot struct {
	Timestamp        time.Time        `json:"timestamp"`
	IntervalSeconds  int              `json:"interval_seconds"`
	CollectExecution bool             `json:"collect_execution"`
	Sources          []SourceSnapshot `json:"sources"`
}

type SourceSnapshot struct {
	ID             string                  `json:"id"`
	Label          string                  `json:"label"`
	Kind           string                  `json:"kind"`
	ExecutorType   string                  `json:"executor_type,omitempty"`
	SessionID      string                  `json:"session_id,omitempty"`
	TaskID         string                  `json:"task_id,omitempty"`
	ObservedAt     time.Time               `json:"observed_at,omitempty"`
	Metrics        []MetricSample          `json:"metrics"`
	Machine        *MachineFacts           `json:"machine,omitempty"`
	MemoryPressure *MemoryPressureEvidence `json:"memory_pressure,omitempty"`
}

type MetricSample struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Unit       string   `json:"unit,omitempty"`
	Value      *float64 `json:"value,omitempty"`
	TotalBytes *uint64  `json:"total_bytes,omitempty"`
	UsedBytes  *uint64  `json:"used_bytes,omitempty"`
	Available  bool     `json:"available"`
	Error      string   `json:"error,omitempty"`
}

// MachineFacts describes the environment that produced one execution sample.
// It is carried by authenticated agentctl responses and task-scoped reads only.
type MachineFacts struct {
	ProcessorModel      string   `json:"processor_model,omitempty"`
	CPUFamily           string   `json:"cpu_family,omitempty"`
	Architecture        string   `json:"architecture,omitempty"`
	OperatingSystem     string   `json:"operating_system,omitempty"`
	LogicalCPUCount     int      `json:"logical_cpu_count,omitempty"`
	CPUQuotaEquivalents *float64 `json:"cpu_quota_equivalents,omitempty"`
}

// ExecutionMetricsSnapshot is one recent sample retained for an authorized
// task environment read. Machine identity never enters the global broadcast.
type ExecutionMetricsSnapshot struct {
	TaskID          string         `json:"task_id"`
	SessionID       string         `json:"session_id"`
	ExecutionID     string         `json:"agent_execution_id"`
	Timestamp       time.Time      `json:"timestamp"`
	IntervalSeconds int            `json:"interval_seconds"`
	Source          SourceSnapshot `json:"source"`
}

type MemoryPressureEvidence struct {
	ObservedAt          time.Time `json:"observed_at"`
	AssessmentAvailable bool      `json:"assessment_available"`
	Sustained           bool      `json:"sustained"`
	MemoryCurrentBytes  *uint64   `json:"memory_current_bytes,omitempty"`
	MemoryLimitBytes    *uint64   `json:"memory_limit_bytes,omitempty"`
	MemoryHighBytes     *uint64   `json:"memory_high_bytes,omitempty"`
	PSISomeAvg10Percent *float64  `json:"psi_some_avg10_percent,omitempty"`
	ReclaimEventsDelta  *uint64   `json:"reclaim_events_delta,omitempty"`
	OOMKillDelta        *uint64   `json:"oom_kill_delta,omitempty"`
}
