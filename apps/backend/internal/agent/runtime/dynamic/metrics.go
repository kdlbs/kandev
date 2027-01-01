package dynamic

import (
	"expvar"
	"strings"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

// Shared routing metrics use the same expvar names the Office router
// published for route attempts and fallbacks. Circuit and waiting metrics
// replace the retired provider-degraded/recovered and parked-run counters.
var (
	routingRouteAttemptsTotal     = expvar.NewMap("routing_route_attempts_total")
	routingFallbackTotal          = expvar.NewMap("routing_fallback_total")
	routingResourceCircuitOpened  = expvar.NewMap("routing_resource_circuit_opened_total")
	routingResourceCircuitClosed  = expvar.NewMap("routing_resource_circuit_closed_total")
	routingWaitingSessionsTotal   = expvar.NewMap("routing_waiting_sessions_total")
	routingDecisionsTotal         = expvar.NewMap("routing_decisions_total")
	routingRetriesTotal           = expvar.NewMap("routing_retries_total")
	routingProbesTotal            = expvar.NewMap("routing_probes_total")
	routingContinuationsTotal     = expvar.NewMap("routing_continuations_total")
	routingRestartReconciliations = expvar.NewMap("routing_restart_reconciliations_total")
	routingStaleEventsTotal       = expvar.NewMap("routing_stale_events_total")
	routingUtilityOutcomesTotal   = expvar.NewMap("routing_utility_outcomes_total")
)

const (
	routingMetricRouteAttempt     = "routing.metric.route_attempt"
	routingMetricRouteDecision    = "routing.metric.route_decision"
	routingMetricRouteFallback    = "routing.metric.route_fallback"
	routingMetricRetry            = "routing.metric.retry"
	routingMetricWaitingSession   = "routing.metric.waiting_session"
	routingMetricCircuitOpened    = "routing.metric.resource_circuit_opened"
	routingMetricCircuitClosed    = "routing.metric.resource_circuit_closed"
	routingMetricProbe            = "routing.metric.probe"
	routingMetricContinuation     = "routing.metric.continuation"
	routingMetricRestartReconcile = "routing.metric.restart_reconcile"
	routingMetricStaleEvent       = "routing.metric.stale_event"
	routingMetricUtilityOutcome   = "routing.metric.utility_outcome"
)

func routingMetricLabel(pairs ...string) string {
	if len(pairs)%2 != 0 {
		return ""
	}
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, pairs[i]+"="+pairs[i+1])
	}
	return strings.Join(parts, ";")
}

func routingResourceScope(key string) string {
	if index := strings.IndexByte(key, ':'); index > 0 {
		return key[:index]
	}
	return "unknown"
}

func logRoutingMetric(logger *zap.Logger, event string, fields ...zap.Field) {
	if logger == nil {
		return
	}
	logger.Info(event, fields...)
}

// RecordRouteAttempt emits one route-attempt outcome with its bounded
// workspace, provider, and outcome labels.
func RecordRouteAttempt(logger *zap.Logger, workspaceID, providerID, outcome, errorCode string) {
	routingRouteAttemptsTotal.Add(routingMetricLabel(
		"workspace", workspaceID, "provider", providerID, "outcome", outcome), 1)
	logRoutingMetric(logger, routingMetricRouteAttempt,
		zap.String("workspace_id", workspaceID),
		zap.String("provider_id", providerID),
		zap.String("outcome", outcome),
		zap.String("error_code", errorCode))
}

// RecordRouteDecision records one selected or unavailable route decision.
func RecordRouteDecision(logger *zap.Logger, sessionID, logicalProfileID, executionProfileID, reason, outcome string, generation int64) {
	routingDecisionsTotal.Add(routingMetricLabel("reason", reason, "outcome", outcome), 1)
	logRoutingMetric(logger, routingMetricRouteDecision,
		zap.String("session_id", sessionID),
		zap.String("logical_profile_id", logicalProfileID),
		zap.String("execution_profile_id", executionProfileID),
		zap.String("reason", reason),
		zap.String("outcome", outcome),
		zap.Int64("route_generation", generation))
}

// RecordRouteRetry records one same-candidate retry scheduling decision.
func RecordRouteRetry(logger *zap.Logger, sessionID, executionProfileID, reason string, generation int64, ordinal int64) {
	routingRetriesTotal.Add(routingMetricLabel("outcome", "scheduled"), 1)
	logRoutingMetric(logger, routingMetricRetry,
		zap.String("session_id", sessionID),
		zap.String("execution_profile_id", executionProfileID),
		zap.String("reason", reason),
		zap.Int64("route_generation", generation),
		zap.Int64("retry_ordinal", ordinal))
}

// RecordRouteFallback records movement from one candidate to another.
func RecordRouteFallback(logger *zap.Logger, workspaceID, fromProvider, toProvider, errorCode string) {
	routingFallbackTotal.Add(routingMetricLabel(
		"workspace", workspaceID, "from", fromProvider, "to", toProvider, "code", errorCode), 1)
	logRoutingMetric(logger, routingMetricRouteFallback,
		zap.String("workspace_id", workspaceID),
		zap.String("from_provider", fromProvider),
		zap.String("to_provider", toProvider),
		zap.String("error_code", errorCode))
}

// RecordWaitingSession records a route entering a waiting state.
func RecordWaitingSession(logger *zap.Logger, workspaceID, status string) {
	routingWaitingSessionsTotal.Add(routingMetricLabel("workspace", workspaceID, "status", status), 1)
	logRoutingMetric(logger, routingMetricWaitingSession,
		zap.String("workspace_id", workspaceID),
		zap.String("status", status))
}

func recordResourceCircuitOpened(logger *zap.Logger, key string, code routingerr.Code) {
	scope := routingResourceScope(key)
	routingResourceCircuitOpened.Add(routingMetricLabel("scope", scope, "code", string(code)), 1)
	logRoutingMetric(logger, routingMetricCircuitOpened,
		zap.String("scope", scope), zap.String("code", string(code)))
}

func recordResourceCircuitClosed(logger *zap.Logger, key, reason string) {
	scope := routingResourceScope(key)
	routingResourceCircuitClosed.Add(routingMetricLabel("scope", scope, "reason", reason), 1)
	logRoutingMetric(logger, routingMetricCircuitClosed,
		zap.String("scope", scope), zap.String("reason", reason))
}

func recordRouteProbe(logger *zap.Logger, key, outcome string) {
	scope := routingResourceScope(key)
	routingProbesTotal.Add(routingMetricLabel("scope", scope, "outcome", outcome), 1)
	logRoutingMetric(logger, routingMetricProbe,
		zap.String("scope", scope), zap.String("outcome", outcome))
}

// RecordContinuation records bounded continuation persistence.
func RecordContinuation(logger *zap.Logger, sessionID, outcome string, generation int64) {
	routingContinuationsTotal.Add(routingMetricLabel("outcome", outcome), 1)
	logRoutingMetric(logger, routingMetricContinuation,
		zap.String("session_id", sessionID),
		zap.String("outcome", outcome),
		zap.Int64("route_generation", generation))
}

// RecordRestartReconciliation records restart recovery of a durable route.
func RecordRestartReconciliation(logger *zap.Logger, sessionID, outcome string, generation int64) {
	routingRestartReconciliations.Add(routingMetricLabel("outcome", outcome), 1)
	logRoutingMetric(logger, routingMetricRestartReconcile,
		zap.String("session_id", sessionID),
		zap.String("outcome", outcome),
		zap.Int64("route_generation", generation))
}

// RecordStaleRouteEvent records a dropped late frame or action.
func RecordStaleRouteEvent(logger *zap.Logger, sessionID, event string, generation int64) {
	routingStaleEventsTotal.Add(routingMetricLabel("event", event), 1)
	logRoutingMetric(logger, routingMetricStaleEvent,
		zap.String("session_id", sessionID),
		zap.String("event", event),
		zap.Int64("route_generation", generation))
}

// RecordUtilityOutcome records one utility routing outcome with a bounded
// reason/outcome label and optional semantic error code.
func RecordUtilityOutcome(logger *zap.Logger, outcome, code string) {
	routingUtilityOutcomesTotal.Add(routingMetricLabel("outcome", outcome, "code", code), 1)
	logRoutingMetric(logger, routingMetricUtilityOutcome,
		zap.String("outcome", outcome), zap.String("error_code", code))
}

// RecordCircuitOpened records one shared resource circuit opening. The key is
// used only to derive the bounded scope label and is never logged.
func RecordCircuitOpened(logger *zap.Logger, resourceKey, code string) {
	recordResourceCircuitOpened(logger, resourceKey, routingerr.Code(code))
}

// RecordCircuitClosed records one shared resource circuit closing. The key is
// used only to derive the bounded scope label and is never logged.
func RecordCircuitClosed(logger *zap.Logger, resourceKey, reason string) {
	recordResourceCircuitClosed(logger, resourceKey, reason)
}
