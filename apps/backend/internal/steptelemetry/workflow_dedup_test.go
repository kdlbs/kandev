package steptelemetry

import (
	"strings"
	"testing"
	"time"
)

func TestWorkflowDedup(t *testing.T) {
	t.Run("dedup-1/counters_use_bounded_labels_only", func(t *testing.T) {
		wakeBefore := expvarMapValue(t, workflowWakesTotal, metricLabel("kind", "ci", "outcome", "coalesced"))
		RecordWorkflowWake("ci", "coalesced")
		RecordWorkflowWake("/secret/path?token=x", "user-prompt-content")
		if got := expvarMapValue(t, workflowWakesTotal, metricLabel("kind", "ci", "outcome", "coalesced")); got != wakeBefore+1 {
			t.Fatalf("ci coalesced wake count = %d, want %d", got, wakeBefore+1)
		}
		for _, key := range [][2]string{
			{"kind", "other"}, {"outcome", "other"},
		} {
			if key[0] == "kind" {
				if expvarMapValue(t, workflowWakesTotal, metricLabel("kind", "other", "outcome", "other")) == 0 {
					t.Fatal("unbounded labels should map to other/other")
				}
			}
		}

		dupBefore := expvarMapValue(t, workflowDuplicateRequestsTotal, metricLabel("source", "peer", "outcome", "coalesced"))
		RecordWorkflowDuplicateRequest("peer", "coalesced")
		RecordWorkflowDuplicateRequest("raw prompt text", "coalesced")
		if got := expvarMapValue(t, workflowDuplicateRequestsTotal, metricLabel("source", "peer", "outcome", "coalesced")); got != dupBefore+1 {
			t.Fatalf("peer coalesced duplicate count = %d, want %d", got, dupBefore+1)
		}
	})

	t.Run("dedup-1/correction_latency_histogram_uses_fixed_buckets", func(t *testing.T) {
		base := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)
		beforeCount := workflowCorrectionLatencyCount.Value()
		before100 := expvarMapValue(t, workflowCorrectionLatencyBuckets, "le=100")
		before500 := expvarMapValue(t, workflowCorrectionLatencyBuckets, "le=500")
		RecordWorkflowCorrectionLatency(base, base.Add(80*time.Millisecond))
		if got := workflowCorrectionLatencyCount.Value(); got != beforeCount+1 {
			t.Fatalf("latency count = %d, want %d", got, beforeCount+1)
		}
		if got := expvarMapValue(t, workflowCorrectionLatencyBuckets, "le=100"); got != before100+1 {
			t.Fatalf("le=100 bucket = %d, want %d", got, before100+1)
		}
		if got := expvarMapValue(t, workflowCorrectionLatencyBuckets, "le=500"); got != before500+1 {
			t.Fatalf("le=500 bucket = %d, want %d", got, before500+1)
		}
		RecordWorkflowCorrectionLatency(base, base.Add(30*time.Second))
		if got := expvarMapValue(t, workflowCorrectionLatencyBuckets, "le=30000"); got < 1 {
			t.Fatal("inf bucket should count the 30s latency")
		}
		encoded := workflowCorrectionLatencyBuckets.String()
		if strings.Contains(encoded, "prompt") || strings.Contains(encoded, "/") {
			t.Fatalf("latency labels leaked content: %s", encoded)
		}
	})
}
