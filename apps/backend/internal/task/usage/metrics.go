package usage

import (
	"expvar"
	"strings"

	"go.uber.org/zap"
)

// expvar maps published at package init, exposed via stdlib's /debug/vars
// handler (dev mode). Mirrors internal/office/service/cost_metrics.go's
// shape for the same reason: this ledger's writer has no other observable
// failure surface between "an event arrived on the bus" and "a row exists",
// so every terminal outcome bumps exactly one of these (AC-27).
var (
	eventsWrittenTotal = expvar.NewMap("task_usage_events_written_total")
	eventsDroppedTotal = expvar.NewMap("task_usage_events_dropped_total")
	eventsGapTotal     = expvar.NewMap("task_usage_events_gap_total")
)

// Reasons a session-prompt-usage event never became a stored
// task_usage_events row (AC-27). Every terminal state-machine transition
// increments exactly one of these, via whichever of the fixed
// decode/admit/validate/ownership/insert stages the event fails first.
const (
	dropReasonDecodeError    = "decode_error"
	dropReasonUnattributable = "unattributable"
	dropReasonInvalid        = "invalid"
	dropReasonDuplicate      = "duplicate"
	dropReasonOverflow       = "overflow"
	dropReasonDrainTimeout   = "drain_timeout"
	dropReasonShutdown       = "shutdown"
	dropReasonError          = "error"
	dropReasonStagedExpired  = "staged_expired"
	dropReasonStagedFull     = "staged_full"
	dropReasonStoreError     = "store_error"
)

const (
	metricEventWritten = "task_usage.metric.event_written"
	metricEventDropped = "task_usage.metric.event_dropped"
)

func usageMetricLabel(pairs ...string) string {
	if len(pairs)%2 != 0 {
		return ""
	}
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+"="+pairs[i+1])
	}
	return strings.Join(parts, ";")
}

// recordWritten bumps task_usage_events_written_total, keyed by the row's
// resolved cost source and provider.
func (w *Writer) recordWritten(source, provider string) {
	eventsWrittenTotal.Add(usageMetricLabel("source", source, "provider", provider), 1)
	if w.log == nil {
		return
	}
	w.log.Debug(metricEventWritten, zap.String("cost_source", source), zap.String("provider", provider))
}

// recordDropped bumps task_usage_events_dropped_total, keyed by reason.
func (w *Writer) recordDropped(reason, _ string) {
	eventsDroppedTotal.Add(usageMetricLabel("reason", reason), 1)
}

func (w *Writer) recordDroppedForPayload(reason string, p *usageEventPayload) {
	if p == nil {
		w.recordStageOutcome("queue", "dropped", reason, "", "")
		w.recordDropped(reason, "")
		return
	}
	w.recordStageOutcome("queue", "dropped", reason, p.usageTransport(), correlationForPayload(p))
	w.recordDropped(reason, p.TaskID)
}

// recordStageOutcome emits one sanitized structured log line keyed by an
// opaque correlation ID. It never logs payloads, paths, credentials, raw
// provider identifiers, or task/session identifiers.
func (w *Writer) recordStageOutcome(stage, outcome, reason, transport, correlationID string) {
	if w.log == nil {
		return
	}
	fields := []zap.Field{
		zap.String("stage", stage),
		zap.String("outcome", outcome),
		zap.String("reason", reason),
		zap.String("transport", transport),
		zap.String("correlation_id", correlationID),
	}
	if outcome == "accepted" || outcome == "gap" {
		w.log.Info("usage admission outcome", fields...)
		return
	}
	w.log.Warn("usage admission outcome", fields...)
}
