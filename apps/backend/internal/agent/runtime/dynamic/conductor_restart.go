package dynamic

import (
	"context"
	"errors"
	"strings"
	"time"
)

const ReasonOrphanedStartingRoute = "orphaned_starting_route"

// RestartSessionSnapshot is the session-owned portion of startup
// reconciliation. State is the persisted task-session state string.
type RestartSessionSnapshot struct {
	SessionID          string
	State              string
	RouteGeneration    int64
	ExecutionProfileID string
	AgentExecutionID   string
	HasExecutorRow     bool
	ExecutorLookupFail bool
}

type RestartOrphan struct {
	SessionID  string
	Generation int64
}

type RestartFailedRetry struct {
	SessionID string
	Pending   PendingFailedRouteRetry
}

type RestartRecoveryPlan struct {
	PendingWaits        []RouteState
	FailedRetryRestores []RestartFailedRetry
	FailedRetryExpired  []RouteState
}

// ReconcileOrphanedStartingRoutes owns the startup classification of a route
// left at "starting" without a launch owner and records the durable
// action_required transition. Callers supply snapshots read under their
// persistence layer; the conductor owns which sessions are orphaned and the
// generation-fenced state write.
func (c *Conductor) ReconcileOrphanedStartingRoutes(
	ctx context.Context,
	states []RouteState,
	snapshots map[string]RestartSessionSnapshot,
) ([]RestartOrphan, error) {
	var orphans []RestartOrphan
	for _, state := range states {
		snapshot, ok := snapshots[state.SessionID]
		if !ok || snapshot.RouteGeneration != state.Generation {
			continue
		}
		if !orphanableRestartSessionState(snapshot) {
			continue
		}
		if c.engine != nil {
			if _, err := c.engine.MarkActionRequired(
				ctx, state.SessionID, state.Generation, ReasonOrphanedStartingRoute,
			); err != nil {
				if errors.Is(err, ErrStaleGeneration) || errors.Is(err, ErrRouteStateNotFound) {
					continue
				}
				return orphans, err
			}
		}
		orphans = append(orphans, RestartOrphan{SessionID: state.SessionID, Generation: state.Generation})
	}
	return orphans, nil
}

func orphanableRestartSessionState(snapshot RestartSessionSnapshot) bool {
	switch strings.ToLower(snapshot.State) {
	case "starting", "idle":
		return true
	case "waiting_for_input":
		return !snapshot.HasExecutorRow && !snapshot.ExecutorLookupFail
	default:
		return false
	}
}

// PlanStartupRecovery classifies durable wait states and automatic failed-route
// retries for a restart. It only plans what the caller must re-arm; it does not
// schedule timers or dispatch work.
func (c *Conductor) PlanStartupRecovery(
	_ context.Context,
	pending []RouteState,
	recovery []RouteState,
) RestartRecoveryPlan {
	var plan RestartRecoveryPlan
	plan.PendingWaits = append(plan.PendingWaits, pending...)
	for _, state := range recovery {
		if retry, ok := FailedRouteRetryPending(state); ok {
			plan.FailedRetryRestores = append(plan.FailedRetryRestores, RestartFailedRetry{
				SessionID: state.SessionID, Pending: retry,
			})
			continue
		}
		plan.FailedRetryExpired = append(plan.FailedRetryExpired, state)
	}
	return plan
}

// StartupRecoveryTimeout reports whether a planned retry is due yet or should
// be armed for its recorded time. It keeps clock handling in the conductor.
func (c *Conductor) StartupRecoveryTimeout(due time.Time) time.Duration {
	now := time.Now().UTC()
	if c != nil && c.engine != nil && c.engine.now != nil {
		now = c.engine.now().UTC()
	}
	delay := due.Sub(now)
	if delay < 0 {
		return 0
	}
	return delay
}
