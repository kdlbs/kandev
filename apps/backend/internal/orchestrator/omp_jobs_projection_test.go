package orchestrator

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const (
	ompTaskID      = "task-omp"
	ompSessionID   = "session-omp"
	ompExecutionID = "execution-omp"
	ompWorkID      = "omp-job"
)

func ompJob(state streams.RunState) streams.WorkloadRunObservation {
	job := streams.WorkloadRunObservation{
		WorkID: ompWorkID, RunID: ompWorkID, Kind: streams.WorkloadKindShell,
		Title: "make e2e", Command: "make e2e", State: state, SourceCallID: "call-launch",
		Capabilities: streams.WorkloadCapabilities{Discovery: "events_only", Output: "snapshot"},
	}
	if state.IsTerminal() {
		finished := time.Now().UTC()
		job.FinishedAt, job.Output = &finished, "result text"
	}
	return job
}

// newOMPProjection wires the real task store behind the stream handler.
func newOMPProjection(
	t *testing.T, state models.TaskSessionState, manager *mockAgentManager,
) (*Service, *sqliterepo.Repository) {
	t.Helper()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, ompTaskID, ompSessionID, state)
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.turnService = &inactiveTurnService{}
	svc.SetBackgroundWorkObserver(taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	))
	return svc, repo
}

func feedOMPJob(svc *Service, job streams.WorkloadRunObservation) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: ompTaskID, SessionID: ompSessionID, ExecutionID: ompExecutionID,
		Data: &lifecycle.AgentStreamEventData{Type: streams.EventTypeBackgroundWorkUpdated, BackgroundWork: &job},
	})
}

func requireOMPRow(t *testing.T, repo *sqliterepo.Repository, want streams.RunState) *models.BackgroundWorkload {
	t.Helper()
	row, err := repo.GetBackgroundWorkload(context.Background(), ompSessionID, ompWorkID)
	require.NoError(t, err)
	require.NotNil(t, row)
	require.Equal(t, string(want), row.State)
	runs, err := repo.ListBackgroundRunsByWorkload(context.Background(), ompSessionID, ompWorkID)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, string(want), runs[0].State)
	return row
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPJobStoreAcceptsUnknownThenLiveEvidence(t *testing.T) {
	svc, repo := newOMPProjection(t, models.TaskSessionStateWaitingForInput, &mockAgentManager{isAgentRunning: true})
	previous := int64(0)
	for _, state := range []streams.RunState{
		streams.RunStateRunning, streams.RunStateUnknown, streams.RunStateRunning,
		streams.RunStateUnknown, streams.RunStateCompleted,
	} {
		feedOMPJob(svc, ompJob(state))
		row := requireOMPRow(t, repo, state)
		require.Greater(t, row.Revision, previous, "the client orders updates by revision")
		previous = row.Revision
	}
	for _, late := range []streams.RunState{streams.RunStateRunning, streams.RunStateUnknown} {
		feedOMPJob(svc, ompJob(late))
		row := requireOMPRow(t, repo, streams.RunStateCompleted)
		require.Equal(t, "result text", row.Output)
		require.Equal(t, "make e2e", row.Command)
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPJobEndsWithItsProcess(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *Service, *mockAgentManager){
		"session stopped": func(t *testing.T, svc *Service, _ *mockAgentManager) {
			svc.settleBackgroundWork(context.Background(), ompSessionID, ompExecutionID)
		},
		"process stopped by its owner": func(t *testing.T, svc *Service, _ *mockAgentManager) {
			svc.RegisterExecutionStopOwner(ompSessionID, ompExecutionID, true)
			svc.handleAgentStopped(context.Background(), watcher.AgentEventData{
				TaskID: ompTaskID, SessionID: ompSessionID, AgentExecutionID: ompExecutionID,
			})
		},
		"process failed": func(t *testing.T, svc *Service, _ *mockAgentManager) {
			svc.updateTaskSessionState(context.Background(), ompTaskID, ompSessionID, models.TaskSessionStateFailed, "exit 1", false)
		},
		"backend restarted without the process": func(t *testing.T, svc *Service, _ *mockAgentManager) {
			svc.settleOrphanedBackgroundWorkOnStartup(context.Background())
		},
	} {
		t.Run(name, func(t *testing.T) {
			manager := &mockAgentManager{isAgentRunning: true}
			svc, repo := newOMPProjection(t, models.TaskSessionStateRunning, manager)
			feedOMPJob(svc, ompJob(streams.RunStateRunning))
			requireOMPRow(t, repo, streams.RunStateRunning)

			manager.isAgentRunning = false
			end(t, svc, manager)
			row := requireOMPRow(t, repo, streams.RunStateEnded)
			require.NotNil(t, row.FinishedAt)
			require.Nil(t, row.ExitCode)

			feedOMPJob(svc, ompJob(streams.RunStateUnknown))
			requireOMPRow(t, repo, streams.RunStateEnded)
		})
	}
}

// A crash while no prompt is open leaves the session waiting for input, a state
// that normally keeps background work open.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPJobEndsWhenAnIdleProcessCrashes(t *testing.T) {
	manager := &mockAgentManager{isAgentRunning: true}
	svc, repo := newOMPProjection(t, models.TaskSessionStateWaitingForInput, manager)
	feedOMPJob(svc, ompJob(streams.RunStateRunning))

	manager.isAgentRunning = false
	svc.handleAgentFailed(context.Background(), watcher.AgentEventData{
		TaskID: ompTaskID, SessionID: ompSessionID, AgentExecutionID: ompExecutionID,
		ErrorMessage: "Agent process exited with code 1",
	})
	require.Eventually(t, func() bool {
		row, err := repo.GetBackgroundWorkload(context.Background(), ompSessionID, ompWorkID)
		return err == nil && row != nil && row.State == string(streams.RunStateEnded)
	}, 5*time.Second, 10*time.Millisecond)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPJobSurvivesABackendRestartWithItsProcess(t *testing.T) {
	manager := &mockAgentManager{
		isAgentRunning: true,
		rowLivenessFn:  lifecycle.RowProcessLiveness,
	}
	svc, repo := newOMPProjection(t, models.TaskSessionStateRunning, manager)
	require.NoError(t, repo.UpsertExecutorRunning(context.Background(), &models.ExecutorRunning{
		ID: ompSessionID, SessionID: ompSessionID, TaskID: ompTaskID, AgentExecutionID: ompExecutionID,
		Status: models.ExecutorRunningStatusRunning, LocalPID: os.Getpid(),
	}))
	feedOMPJob(svc, ompJob(streams.RunStateRunning))

	svc.settleOrphanedBackgroundWorkOnStartup(context.Background())
	requireOMPRow(t, repo, streams.RunStateRunning)
	feedOMPJob(svc, ompJob(streams.RunStateFailed))
	requireOMPRow(t, repo, streams.RunStateFailed)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.6
func TestOMPJobIsRemovedWithItsSession(t *testing.T) {
	ctx := context.Background()
	svc, repo := newOMPProjection(t, models.TaskSessionStateRunning, &mockAgentManager{isAgentRunning: true})
	feedOMPJob(svc, ompJob(streams.RunStateRunning))
	session, err := repo.GetTaskSession(ctx, ompSessionID)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteTaskSession(ctx, session))

	rows, err := repo.ListBackgroundWorkloadsBySession(ctx, ompSessionID)
	require.NoError(t, err)
	require.Empty(t, rows)
	feedOMPJob(svc, ompJob(streams.RunStateCompleted))
	rows, err = repo.ListBackgroundWorkloadsBySession(ctx, ompSessionID)
	require.NoError(t, err)
	require.Empty(t, rows, "a late update cannot recreate the row")
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.3
func TestBackgroundJobUpdateIsNotForegroundActivity(t *testing.T) {
	svc, _ := newOMPProjection(t, models.TaskSessionStateRunning, &mockAgentManager{isAgentRunning: true})
	svc.clarificationWatchdogTimeout = time.Minute
	t.Cleanup(svc.cancelAllClarificationWatchdogs)
	require.NoError(t, svc.handleClarificationPrimaryAnswered(context.Background(),
		bus.NewEvent("clarification.primary_answered", "test", map[string]any{
			"session_id": ompSessionID, "task_id": ompTaskID, "pending_id": "p1",
			"question": "Which approach?", "answer_text": "User selected: Option A",
		})))
	require.Equal(t, 1, countClarificationWatchdogs(svc))

	feedOMPJob(svc, ompJob(streams.RunStateRunning))
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: ompTaskID, SessionID: ompSessionID, ExecutionID: ompExecutionID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkOutput,
			BackgroundWorkOutput: &streams.WorkloadOutputChunk{
				WorkID: ompWorkID, RunID: ompWorkID, Chunk: "stdout line",
			},
		},
	})
	feedOMPJob(svc, ompJob(streams.RunStateCompleted))
	require.Equal(t, 1, countClarificationWatchdogs(svc),
		"a job update does not show that the agent resumed after the answer")
}
