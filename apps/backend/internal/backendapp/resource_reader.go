package backendapp

import (
	"context"
	"errors"
	"strings"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type resourceWorkloadStore interface {
	GetTurn(ctx context.Context, id string) (*taskmodels.Turn, error)
	ListBackgroundWorkloadsBySession(ctx context.Context, sessionID string) ([]*taskmodels.BackgroundWorkload, error)
}

// sessionResourceReader reads the live execution of an already authorized
// session. It never starts one.
type sessionResourceReader struct {
	executions interface {
		GetExecutionBySessionID(sessionID string) (*agentruntime.AgentExecution, bool)
	}
	workloads resourceWorkloadStore
}

func (r sessionResourceReader) ReadSessionResources(
	ctx context.Context,
	sessionID string,
	commands bool,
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
	counters, err := client.ResourceCounters(ctx, streams.ResourceCountersRequest{
		Candidates: r.candidates(ctx, sessionID), Commands: commands,
	})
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
	turns := make(map[string]time.Time)
	var out []streams.TurnProcessGroupMatchCandidate
	for _, work := range workloads {
		if work == nil || strings.TrimSpace(work.Command) == "" ||
			streams.NormalizeWorkloadKind(work.Kind) != streams.WorkloadKindShell ||
			!streams.WorkloadActionableState(streams.RunState(work.State)) {
			continue
		}
		if started := r.earliestStart(ctx, work, turns); !started.IsZero() {
			out = append(out, streams.TurnProcessGroupMatchCandidate{
				WorkID: work.ID, Command: work.Command, StartedAt: started,
			})
		}
	}
	return out
}

// earliestStart is the earliest time the workload's process can have started.
// Some providers report a command only after it is running, so the turn that
// launched it is the safe bound.
func (r sessionResourceReader) earliestStart(
	ctx context.Context,
	work *taskmodels.BackgroundWorkload,
	turns map[string]time.Time,
) time.Time {
	started, known := turns[work.OriginTurnID]
	if !known && work.OriginTurnID != "" {
		if turn, err := r.workloads.GetTurn(ctx, work.OriginTurnID); err == nil && turn != nil {
			started = turn.StartedAt
		}
		turns[work.OriginTurnID] = started
	}
	if started.IsZero() && work.StartedAt != nil {
		return *work.StartedAt
	}
	return started
}
