package handlers

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

const preparedSpawnProfile = "agent-profile-seeded"

// preparedSpawnRuntime is the agent-runtime boundary for starting an agent on
// an already prepared workspace, and for any number of full launches.
type preparedSpawnRuntime struct {
	*peerLaunchAgentManager

	mu           sync.Mutex
	launches     []*executor.LaunchAgentRequest
	descriptions map[string]string
	started      []string
	release      chan struct{}
}

func (r *preparedSpawnRuntime) LaunchAgent(ctx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
	select {
	case <-r.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	executionID := "execution-" + req.SessionID
	if err := r.runtimeStore.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "runtime-" + req.SessionID, TaskID: req.TaskID, SessionID: req.SessionID,
		Status: models.ExecutorRunningStatusPrepared, AgentExecutionID: executionID,
	}); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.launches = append(r.launches, req)
	if req.StartAgent {
		r.descriptions[executionID] = req.TaskDescription
	}
	return &executor.LaunchAgentResponse{AgentExecutionID: executionID}, nil
}

func (r *preparedSpawnRuntime) GetExecutionIDForSession(_ context.Context, sessionID string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, launch := range r.launches {
		if launch.SessionID == sessionID {
			return "execution-" + sessionID, nil
		}
	}
	return "", nil
}

func (r *preparedSpawnRuntime) IsAgentCommandConfigured(string) bool { return true }

func (r *preparedSpawnRuntime) SetExecutionEnv(context.Context, string, map[string]string) error {
	return nil
}

func (r *preparedSpawnRuntime) SetExecutionDescription(_ context.Context, executionID, description string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.descriptions[executionID] = description
	return nil
}

func (r *preparedSpawnRuntime) RegisterInitialPromptAdmissionCallbacks(
	string, func(context.Context, string, []v1.MessageAttachment) error, func(), func(),
) error {
	return nil
}

func (r *preparedSpawnRuntime) StartAgentProcess(_ context.Context, executionID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.started = append(r.started, executionID)
	return nil
}

func (r *preparedSpawnRuntime) IsAgentRunningForSession(context.Context, string) bool { return false }

func (r *preparedSpawnRuntime) promptFor(sessionID string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, executionID := range r.started {
		if executionID == "execution-"+sessionID {
			return r.descriptions[executionID], true
		}
	}
	return "", false
}

type preparedSpawnFixture struct {
	handler      *Handlers
	orchestrator *orchestrator.Service
	repo         *sqliterepo.Repository
	runtime      *preparedSpawnRuntime
	steps        *peerMessageWorkflowStepGetter
	sender, task *models.Task
	prepared     *models.TaskSession
}

// newPreparedSpawnFixture opens a never-started task the way the task page does:
// a prepare launch that consumes the task's one-time runtime seed.
func newPreparedSpawnFixture(t *testing.T, preparationBlocked bool) preparedSpawnFixture {
	t.Helper()
	ctx := context.Background()
	svc, repo, _, _, _, eventBus := newTestTaskServiceWithWorkflowDBAndEventBus(t)
	sender, seeded, _ := seedTaskWithSession(t, svc, repo, models.TaskSessionStateCreated)
	created, err := svc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: seeded.WorkspaceID, WorkflowID: seeded.WorkflowID, Title: "Unstarted task",
		Metadata: map[string]interface{}{
			models.MetaKeyInitialSessionRuntimeConfig:          models.SessionRuntimeConfig{Model: "seeded-model"},
			models.MetaKeyInitialSessionRuntimeConfigProfileID: preparedSpawnProfile,
		},
	})
	require.NoError(t, err)
	task := created.Task

	peer := &peerLaunchAgentManager{runtimeStore: repo}
	runtime := &preparedSpawnRuntime{
		peerLaunchAgentManager: peer, descriptions: map[string]string{}, release: make(chan struct{}),
	}
	if !preparationBlocked {
		close(runtime.release)
	}
	orch := orchestrator.NewService(orchestrator.DefaultServiceConfig(), eventBus, runtime,
		&mcpReadinessSchedulerTaskRepo{repo: repo}, repo, nil, nil, nil, testLogger(t))
	steps := &peerMessageWorkflowStepGetter{steps: map[string]*wfmodels.WorkflowStep{}}
	orch.SetWorkflowStepGetter(steps)
	handler := &Handlers{taskSvc: svc, taskRepo: repo, sessionRepo: repo, sessionLauncher: orch, logger: testLogger(t)}

	response, err := orch.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID: task.ID, Intent: orchestrator.IntentPrepare,
		AgentProfileID: preparedSpawnProfile, LaunchWorkspace: true,
	})
	require.NoError(t, err)
	if !preparationBlocked {
		require.Eventually(t, func() bool {
			id, _ := runtime.GetExecutionIDForSession(ctx, response.SessionID)
			return id != ""
		}, 5*time.Second, 10*time.Millisecond)
	}
	prepared, err := repo.GetTaskSession(ctx, response.SessionID)
	require.NoError(t, err)
	return preparedSpawnFixture{handler, orch, repo, runtime, steps, sender, task, prepared}
}

func (f preparedSpawnFixture) spawn(t *testing.T, profileID, prompt string) orchestrator.LaunchSessionResponse {
	t.Helper()
	payload := spawnPayload(f.task.ID, prompt, f.sender.ID, "sender-sess-1")
	payload["agent_profile_id"], payload["name"] = profileID, "reviewer "+prompt
	response, err := f.handler.handleSpawnSession(context.Background(), makeWSMessage(t, ws.ActionMCPSpawnSession, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))
	var out orchestrator.LaunchSessionResponse
	require.NoError(t, json.Unmarshal(response.Payload, &out))
	return out
}

func (f preparedSpawnFixture) requirePrompt(t *testing.T, sessionID, prompt string) {
	t.Helper()
	require.Eventually(t, func() bool {
		delivered, ok := f.runtime.promptFor(sessionID)
		return ok && delivered != ""
	}, 5*time.Second, 10*time.Millisecond)
	delivered, _ := f.runtime.promptFor(sessionID)
	require.Contains(t, delivered, prompt)
}

func (f preparedSpawnFixture) sessions(t *testing.T) []*models.TaskSession {
	t.Helper()
	sessions, err := f.repo.ListTaskSessions(context.Background(), f.task.ID)
	require.NoError(t, err)
	return sessions
}

// @covers AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.11
func TestHandleSpawnSession_StartsUnusedPreparedSession(t *testing.T) {
	for _, preparing := range []bool{false, true} {
		name := "prepared"
		if preparing {
			name = "preparation in progress"
		}
		t.Run(name, func(t *testing.T) {
			f := newPreparedSpawnFixture(t, preparing)
			before := f.prepared.Metadata[models.SessionMetaKeyRuntimeConfigOverrides]
			require.NotNil(t, before, "prepare must consume the runtime seed")
			if preparing {
				time.AfterFunc(100*time.Millisecond, func() { close(f.runtime.release) })
			}

			out := f.spawn(t, preparedSpawnProfile, "implement it")

			require.Equal(t, f.prepared.ID, out.SessionID)
			require.Equal(t, preparedSpawnProfile, out.AgentProfileID)
			f.requirePrompt(t, f.prepared.ID, "implement it")
			sessions := f.sessions(t)
			require.Len(t, sessions, 1)
			require.True(t, sessions[0].IsPrimary)
			require.Equal(t, "reviewer implement it", sessions[0].Name)
			require.Equal(t, before, sessions[0].Metadata[models.SessionMetaKeyRuntimeConfigOverrides])
		})
	}
}

// @covers AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.12
func TestHandleSpawnSession_KeepsIneligiblePreparedSession(t *testing.T) {
	ctx := context.Background()
	for name, arrange := range map[string]func(t *testing.T, f preparedSpawnFixture){
		"different profile": nil,
		"different executor": func(t *testing.T, f preparedSpawnFixture) {
			require.NoError(t, f.repo.SetTaskMetadataKey(ctx, f.task.ID, models.MetaKeyExecutorID, models.ExecutorIDWorktree))
		},
		"conversation": func(t *testing.T, f preparedSpawnFixture) {
			require.NoError(t, f.repo.CreateTurn(ctx, &models.Turn{
				ID: "prior-turn", TaskID: f.task.ID, TaskSessionID: f.prepared.ID, StartedAt: time.Now().UTC(),
			}))
		},
		"sibling session": func(t *testing.T, f preparedSpawnFixture) {
			require.NoError(t, f.repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: "sibling", TaskID: f.task.ID, AgentProfileID: preparedSpawnProfile,
				State: models.TaskSessionStateWaitingForInput,
			}))
		},
		"workflow route recipient": func(t *testing.T, f preparedSpawnFixture) {
			require.NoError(t, f.repo.SetTaskMetadataKey(ctx, f.task.ID, models.MetaKeyWorkflowSessionRoute,
				models.WorkflowSessionRoute{
					OperationID: "route", EntryIdentity: "entry", DestinationStepID: "work",
					TargetKind: "initial", AgentProfileID: preparedSpawnProfile,
					DestinationID: f.prepared.ID, Phase: "committed",
				}))
		},
		"workflow source binding": func(t *testing.T, f preparedSpawnFixture) {
			task, err := f.repo.GetTask(ctx, f.task.ID)
			require.NoError(t, err)
			task.WorkflowStepID = "work"
			require.NoError(t, f.repo.UpdateTask(ctx, task))
			f.steps.steps["work"] = &wfmodels.WorkflowStep{
				ID: "work", WorkflowID: task.WorkflowID, AgentProfileID: preparedSpawnProfile,
			}
			updated, err := f.repo.UpsertWorkflowSessionBinding(ctx, &models.WorkflowSessionBinding{
				TaskID: task.ID, WorkflowID: task.WorkflowID, TargetKey: "step:work",
				AgentProfileID: preparedSpawnProfile, SessionID: f.prepared.ID, OperationID: "entry",
			})
			require.NoError(t, err)
			require.True(t, updated)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newPreparedSpawnFixture(t, false)
			profileID := preparedSpawnProfile
			if arrange == nil {
				profileID = "other-profile"
			} else {
				arrange(t, f)
			}
			count := len(f.sessions(t))

			out := f.spawn(t, profileID, "inspect independently")

			require.NotEqual(t, f.prepared.ID, out.SessionID)
			require.Len(t, f.sessions(t), count+1)
			f.requirePrompt(t, out.SessionID, "inspect independently")
			_, started := f.runtime.promptFor(f.prepared.ID)
			require.False(t, started, "the prepared session must stay unstarted")
			unchanged, err := f.repo.GetTaskSession(ctx, f.prepared.ID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateCreated, unchanged.State)
			require.Equal(t, f.prepared.Name, unchanged.Name)
		})
	}
}

// @covers AC-AGENTS-SPAWN-SESSION-EFFECTIVE-PROFILE-001.13
func TestHandleSpawnSession_ConcurrentSpawnsClaimPreparedSessionOnce(t *testing.T) {
	f := newPreparedSpawnFixture(t, false)
	prompts := []string{"first prompt", "second prompt"}
	results := make([]orchestrator.LaunchSessionResponse, len(prompts))
	var wg sync.WaitGroup
	for i, prompt := range prompts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = f.spawn(t, preparedSpawnProfile, prompt)
		}()
	}
	wg.Wait()

	require.NotEqual(t, results[0].SessionID, results[1].SessionID)
	require.Contains(t, []string{results[0].SessionID, results[1].SessionID}, f.prepared.ID)
	require.Len(t, f.sessions(t), 2)
	for i, prompt := range prompts {
		f.requirePrompt(t, results[i].SessionID, prompt)
		delivered, _ := f.runtime.promptFor(results[i].SessionID)
		require.NotContains(t, delivered, prompts[1-i])
	}
}
