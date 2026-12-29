package backendapp

import (
	"context"
	"errors"
	"strings"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type resourceWorkloadLister interface {
	ListBackgroundWorkloadsBySession(ctx context.Context, sessionID string) ([]*taskmodels.BackgroundWorkload, error)
}

// sessionResourceReader reads the live execution of an already authorized
// session. It never starts one.
type sessionResourceReader struct {
	executions interface {
		GetExecutionBySessionID(sessionID string) (*agentruntime.AgentExecution, bool)
	}
	workloads resourceWorkloadLister
}

func (r sessionResourceReader) ReadSessionResources(
	ctx context.Context,
	sessionID string,
) (metrics.ResourceReading, error) {
	execution, found := r.executions.GetExecutionBySessionID(sessionID)
	if !found || execution == nil {
		return metrics.ResourceReading{}, metrics.ErrResourceSessionNotRunning
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return metrics.ResourceReading{}, errors.New("agentctl client is unavailable")
	}
	counters, err := client.ResourceCounters(ctx, r.candidates(ctx, sessionID))
	if err != nil {
		return metrics.ResourceReading{}, err
	}
	// The execution may have been replaced while the read was in flight.
	if current, ok := r.executions.GetExecutionBySessionID(sessionID); !ok || current.ID != execution.ID {
		return metrics.ResourceReading{}, metrics.ErrResourceSessionNotRunning
	}
	return metrics.ResourceReading{TaskID: execution.TaskID, ExecutionID: execution.ID, Counters: counters}, nil
}

// candidates are the running shell workloads that may label a process group.
// A lookup failure only costs the labels.
func (r sessionResourceReader) candidates(
	ctx context.Context,
	sessionID string,
) []streams.TurnProcessGroupMatchCandidate {
	if r.workloads == nil {
		return nil
	}
	workloads, err := r.workloads.ListBackgroundWorkloadsBySession(ctx, sessionID)
	if err != nil {
		return nil
	}
	var out []streams.TurnProcessGroupMatchCandidate
	for _, work := range workloads {
		if work == nil || work.StartedAt == nil || strings.TrimSpace(work.Command) == "" ||
			streams.NormalizeWorkloadKind(work.Kind) != streams.WorkloadKindShell ||
			!streams.WorkloadActionableState(streams.RunState(work.State)) {
			continue
		}
		out = append(out, streams.TurnProcessGroupMatchCandidate{
			WorkID: work.ID, Command: work.Command, StartedAt: *work.StartedAt,
		})
	}
	return out
}
