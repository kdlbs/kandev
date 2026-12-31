package dynamic

import (
	"expvar"
	"testing"
)

func TestRecordRestartReconciliationPublishesCounter(t *testing.T) {
	name := "routing_restart_reconciliations_total"
	before := expvar.Get(name).String()
	RecordRestartReconciliation(nil, "session-metric", "pending_wait_restored", 3)
	after := expvar.Get(name).String()
	if before == after {
		t.Fatalf("%s did not change: %s", name, after)
	}
}
