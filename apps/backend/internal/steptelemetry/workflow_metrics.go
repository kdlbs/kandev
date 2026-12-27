package steptelemetry

import (
	"expvar"
	"time"
)

var (
	workflowWakesTotal                = expvar.NewMap("telemetry_workflow_wakes_total")
	workflowDuplicateRequestsTotal    = expvar.NewMap("telemetry_workflow_duplicate_requests_total")
	workflowCorrectionLatencyBuckets  = expvar.NewMap("telemetry_workflow_correction_latency_buckets")
	workflowCorrectionLatencyCount    = expvar.NewInt("telemetry_workflow_correction_latency_count")
	workflowCorrectionLatencySumMilli = expvar.NewInt("telemetry_workflow_correction_latency_sum_ms")
)

var (
	workflowWakeKinds = map[string]bool{
		"ci": true, "process": true, "lock": true, "reviewer_reply": true,
		"verification": true, "unknown": true,
	}
	workflowWakeOutcomes = map[string]bool{
		"dispatched": true, "coalesced": true, "superseded": true, "cancelled": true,
		"observer_unsupported": true, "observer_lost": true, "rejected": true,
	}
	workflowDuplicateSources = map[string]bool{
		"provider": true, "peer": true, "queue": true, "review_message": true, "operation": true,
	}
	workflowDuplicateOutcomes = map[string]bool{
		"coalesced": true, "replayed": true, "conflict": true,
	}
	workflowLatencyBuckets = []struct {
		label string
		limit int64
	}{
		{"le=100", 100},
		{"le=500", 500},
		{"le=2000", 2000},
		{"le=10000", 10000},
		{"le=30000", 30000},
		{"le=inf", 1<<62 - 1},
	}
)

func boundedWorkflowLabel(value string, allowed map[string]bool) string {
	if allowed[value] {
		return value
	}
	return "other"
}

// RecordWorkflowWake counts one bounded wake decision without message content,
// paths, identities or provider payloads.
func RecordWorkflowWake(kind, outcome string) {
	key := metricLabel(
		"kind", boundedWorkflowLabel(kind, workflowWakeKinds),
		"outcome", boundedWorkflowLabel(outcome, workflowWakeOutcomes),
	)
	workflowWakesTotal.Add(key, 1)
}

// RecordWorkflowDuplicateRequest counts one bounded duplicate/coalesce
// decision by source and outcome only.
func RecordWorkflowDuplicateRequest(source, outcome string) {
	key := metricLabel(
		"source", boundedWorkflowLabel(source, workflowDuplicateSources),
		"outcome", boundedWorkflowLabel(outcome, workflowDuplicateOutcomes),
	)
	workflowDuplicateRequestsTotal.Add(key, 1)
}

// RecordWorkflowCorrectionLatency records correction enqueue-to-safe-dispatch
// latency into fixed buckets. Negative durations are clamped to zero.
func RecordWorkflowCorrectionLatency(enqueuedAt, deliveredAt time.Time) {
	if enqueuedAt.IsZero() || deliveredAt.IsZero() {
		return
	}
	milliseconds := deliveredAt.Sub(enqueuedAt).Milliseconds()
	if milliseconds < 0 {
		milliseconds = 0
	}
	for _, bucket := range workflowLatencyBuckets {
		if milliseconds <= bucket.limit {
			workflowCorrectionLatencyBuckets.Add(bucket.label, 1)
		}
	}
	workflowCorrectionLatencyCount.Add(1)
	workflowCorrectionLatencySumMilli.Add(milliseconds)
}
