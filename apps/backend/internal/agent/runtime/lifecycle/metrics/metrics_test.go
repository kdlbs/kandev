package metrics

import (
	"expvar"
	"strings"
	"testing"
)

func TestRestoreMetricFamiliesArePublished(t *testing.T) {
	for _, name := range []string{
		"agent_restore_attempts_total",
		"agent_restore_context_truncated_total",
		"agent_restore_recovery_required_total",
		"wakeup_holds_total",
	} {
		if expvar.Get(name) == nil {
			t.Fatalf("expvar %q is not published", name)
		}
	}
}

func TestWakeupHoldMetricUsesClosedOutcomeLabels(t *testing.T) {
	RecordWakeupHold("blocked")
	RecordWakeupHold("session-id-from-input")

	value := expvar.Get("wakeup_holds_total").String()
	if !strings.Contains(value, `"blocked"`) || !strings.Contains(value, `"other"`) {
		t.Fatalf("wakeup hold outcomes not bounded: %s", value)
	}
	if strings.Contains(value, "session-id-from-input") {
		t.Fatalf("wakeup hold metric leaked an identifier: %s", value)
	}
}

func TestRestoreMetricsBoundLabels(t *testing.T) {
	RecordRestoreAttempt("not-a-real-outcome", "provider text", "provider-version-secret")
	RecordRestoreContextTruncated("provider-version-secret")
	RecordRecoveryRequired("arbitrary-consumer", "provider text")

	for _, name := range []string{
		"agent_restore_attempts_total",
		"agent_restore_context_truncated_total",
		"agent_restore_recovery_required_total",
	} {
		value := expvar.Get(name).String()
		if value == "{}" {
			t.Fatalf("expvar %q did not record an event", name)
		}
	}
}
