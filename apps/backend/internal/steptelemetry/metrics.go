package steptelemetry

import (
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
)

// Metric event names live under the telemetry.metric.* namespace so a
// log-aggregation rule can match on the event name without scanning free
// text — the routing.metric.* precedent in internal/office/scheduler.
const (
	metricStepTransitionInserted = "telemetry.metric.step_transition_inserted"
	metricTurnStamped            = "telemetry.metric.turn_stamped"
	metricUsageWithoutStepStamp  = "telemetry.metric.usage_without_step_stamp"
	metricStepUsageMismatch      = "telemetry.metric.step_usage_reconciliation_failed"
)

// RecordLedgerRow bumps the expvar counter for trigger AND emits a
// telemetry.metric.step_transition_inserted log line. Called once the INSERT
// succeeds, before the owning transaction commits — see the call site's
// comment for why this is a liveness signal, not a commit-confirmed count.
func RecordLedgerRow(log *logger.Logger, trigger Trigger) {
	incStepTransition(trigger)
	if log == nil {
		return
	}
	log.Info(metricStepTransitionInserted, zap.String("trigger", string(trigger)))
}

// RecordUsageWithoutStepStamp counts usage events accepted with no workflow
// step stamp. The label separates events without a turn from unstamped turns.
func RecordUsageWithoutStepStamp(log *logger.Logger, hasTurn bool) {
	reason := "no_turn"
	if hasTurn {
		reason = "unstamped_turn"
	}
	usageWithoutStepStamp.Add(reason, 1)
	if log == nil {
		return
	}
	log.Debug(metricUsageWithoutStepStamp, zap.String("reason", reason))
}

// RecordStepUsageUnresolved counts step rows that hold work no visit can be
// named for.
func RecordStepUsageUnresolved(rows int) {
	stepUsageUnresolved.Add(int64(rows))
}

// RecordStepUsageMismatch counts breakdowns that failed reconciliation. The
// report label is "task" or "workspace"; err carries both sets of amounts.
func RecordStepUsageMismatch(log *logger.Logger, report string, err error) {
	stepUsageMismatch.Add(report, 1)
	if log == nil {
		return
	}
	log.Error(metricStepUsageMismatch, zap.String("report", report), zap.Error(err))
}

// RecordTurnStamp bumps the expvar counter keyed by whether a turn carried
// the workflow_step_id_at_start stamp, AND emits a telemetry.metric.
// turn_stamped log line. Called once per turn created.
func RecordTurnStamp(log *logger.Logger, present bool) {
	incTurnStamp(present)
	if log == nil {
		return
	}
	log.Info(metricTurnStamped, zap.Bool("present", present))
}
