package lifecycle

import (
	"context"
	"errors"
	"strings"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	"go.uber.org/zap"
)

// errPluginExecutorAgentStopped reports that a recorded plugin environment exists
// but is parked or stopped, so recovery leaves it untouched for a later resume.
var errPluginExecutorAgentStopped = errors.New("plugin executor environment is parked or stopped")

// Canonical quiescent reasons under the documented "suspended" environment
// state. Empty reason is accepted because the plugin SDK defines "suspended" as
// a non-running compute state without requiring a reason string. Transitional
// reasons (e.g. "parking", "starting", "stopping", "suspending", "resuming")
// are not proof that the agent process has stopped.
const (
	pluginExecutorReasonIdle       = "idle"
	pluginExecutorReasonPaused     = "paused"
	pluginExecutorReasonHibernated = "hibernated"
	pluginExecutorReasonParked     = "parked"
	pluginExecutorReasonStopped    = "stopped"
)

func pluginExecutorInspectionProvesAgentStopped(inspection *pluginsdk.InspectExecutorEnvironmentResponse) bool {
	if !strings.EqualFold(strings.TrimSpace(inspection.GetState()), pluginExecutorStateSuspended) {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(inspection.GetReason())) {
	case "", pluginExecutorStateSuspended, pluginExecutorReasonIdle,
		pluginExecutorReasonPaused, pluginExecutorReasonHibernated,
		pluginExecutorReasonParked, pluginExecutorReasonStopped:
		return true
	default:
		return false
	}
}

// RecoverInstancesDetailed attaches recoverable plugin environments and classifies the
// rest. Only a parked or stopped environment is AgentStopped; every other unrecovered
// candidate is Unknown and stays guarded.
func (r *PluginRemoteExecutor) RecoverInstancesDetailed(
	ctx context.Context,
	records []*models.ExecutorRunning,
) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
	if err := r.recoveryDependencyError(); err != nil {
		return nil, nil, err
	}
	instances := make([]*ExecutorInstance, 0)
	outcomes := make(map[string]RecoveryCandidateOutcome)
	for _, record := range records {
		if record == nil || record.Runtime != agentruntime.RuntimePluginRemote {
			continue
		}
		instance, err := r.RecoverInstanceForOwner(ctx, record)
		switch {
		case errors.Is(err, errPluginExecutorAgentStopped):
			outcomes[record.SessionID] = RecoveryOutcomeAgentStopped
		case err != nil:
			r.logger.Warn("plugin executor recovery deferred", zap.String("session_id", record.SessionID), zap.Error(err))
			outcomes[record.SessionID] = RecoveryOutcomeUnknown
		case instance != nil:
			instances = append(instances, instance)
		default:
			outcomes[record.SessionID] = RecoveryOutcomeUnknown
		}
	}
	return instances, outcomes, nil
}

var _ DetailedRecoveryBackend = (*PluginRemoteExecutor)(nil)
