package metrics

import "time"

type Snapshot struct {
	Timestamp       time.Time        `json:"timestamp"`
	IntervalSeconds int              `json:"interval_seconds"`
	Sources         []SourceSnapshot `json:"sources"`
}

type SourceSnapshot struct {
	ID             string                  `json:"id"`
	Label          string                  `json:"label"`
	Kind           string                  `json:"kind"`
	ExecutorType   string                  `json:"executor_type,omitempty"`
	SessionID      string                  `json:"session_id,omitempty"`
	TaskID         string                  `json:"task_id,omitempty"`
	Metrics        []MetricSample          `json:"metrics"`
	MemoryPressure *MemoryPressureEvidence `json:"memory_pressure,omitempty"`
}

type MetricSample struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Unit      string   `json:"unit,omitempty"`
	Value     *float64 `json:"value,omitempty"`
	Available bool     `json:"available"`
	Error     string   `json:"error,omitempty"`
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
