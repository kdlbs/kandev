package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestPassiveSandboxRecoveryRequiresExplicitActivation(t *testing.T) {
	for _, test := range []struct {
		name        string
		rootKind    string
		state       models.TaskSessionState
		wantBlocked bool
	}{
		{name: "stopped Sandbox", rootKind: kubeexecutor.SandboxKind, state: models.TaskSessionStateCancelled, wantBlocked: true},
		{name: "stopped SandboxClaim", rootKind: kubeexecutor.SandboxClaimKind, state: models.TaskSessionStateCompleted, wantBlocked: true},
		{name: "active Sandbox", rootKind: kubeexecutor.SandboxKind, state: models.TaskSessionStateWaitingForInput},
		{name: "plain Pod", state: models.TaskSessionStateCancelled},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &sandboxRecoveryStore{
				task: &models.Task{ID: "task"},
				session: &models.TaskSession{
					ID: "session", TaskID: "task", TaskEnvironmentID: "environment",
					ExecutionRuntime: string(agentruntime.RuntimeKubernetes), State: test.state,
				},
				record: &models.KubernetesEnvironment{
					EnvironmentID: "environment", TaskID: "task",
					Metadata: map[string]any{kubeexecutor.MetadataKeySandboxRootKind: test.rootKind},
				},
			}
			service := &Service{repo: repo}
			allowed, reason := service.autoResumeEligibility(t.Context(), repo.task, repo.session)
			require.Equal(t, !test.wantBlocked, allowed)
			for _, intent := range []SessionIntent{IntentResume, IntentRestoreWorkspace} {
				request := &LaunchSessionRequest{TaskID: "task", SessionID: "session", Intent: intent, ActivationSource: LaunchActivationSourceSessionOpen}
				response := service.passiveLaunchResponse(t.Context(), request, intent)
				if test.wantBlocked {
					require.Equal(t, autoResumeBlockedStoppedSandbox, reason)
					require.NotNil(t, response)
					require.Equal(t, activationDispositionSuppressed, response.ActivationDisposition)
				} else {
					require.Nil(t, response)
				}
				request.ActivationSource = LaunchActivationSourceUserAction
				require.Nil(t, service.passiveLaunchResponse(t.Context(), request, intent))
			}
		})
	}
}

type sandboxRecoveryStore struct {
	sessionExecutorStore
	task    *models.Task
	session *models.TaskSession
	record  *models.KubernetesEnvironment
}

func (s *sandboxRecoveryStore) GetTask(context.Context, string) (*models.Task, error) {
	return s.task, nil
}

func (s *sandboxRecoveryStore) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return s.session, nil
}

func (s *sandboxRecoveryStore) GetExecutorRunningBySessionID(context.Context, string) (*models.ExecutorRunning, error) {
	return nil, models.ErrExecutorRunningNotFound
}

func (s *sandboxRecoveryStore) GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error) {
	return s.record, nil
}

// @covers AC-EXECUTORS-K8S-SANDBOX-001.4
func TestPassiveSandboxIdleSuspensionPreservesSession(t *testing.T) {
	for _, rootKind := range []string{kubeexecutor.SandboxKind, kubeexecutor.SandboxClaimKind} {
		for _, source := range []LaunchActivationSource{LaunchActivationSourceSessionOpen, LaunchActivationSourceSessionFocus} {
			t.Run(rootKind+"/"+string(source), func(t *testing.T) {
				svc, repo, launches := newSandboxIdleResumeFixture(t, rootKind)
				ctx := t.Context()
				before, err := repo.GetTaskSession(ctx, "session1")
				require.NoError(t, err)
				inventory, err := repo.GetExecutorRunningBySessionID(ctx, "session1")
				require.NoError(t, err)
				for range 2 {
					response, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
						TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: source,
					})
					require.NoError(t, err)
					require.True(t, response.Success)
					require.Equal(t, activationDispositionSuppressed, response.ActivationDisposition)
					require.Equal(t, autoResumeBlockedStoppedSandbox, response.ActivationReason)
					after, err := repo.GetTaskSession(ctx, "session1")
					require.NoError(t, err)
					require.Equal(t, before, after)
					afterInventory, err := repo.GetExecutorRunningBySessionID(ctx, "session1")
					require.NoError(t, err)
					require.Equal(t, inventory, afterInventory)
					// A new service must make the same decision from durable records.
					svc = createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), svc.agentManager)
					svc.executor = withTestCapabilities(executor.NewExecutor(svc.agentManager, repo, testLogger(), executor.ExecutorConfig{}))
					svc.turnService = &inactiveTurnService{}
				}
				require.Equal(t, 0, *launches)
			})
		}
	}
}

// @covers AC-EXECUTORS-K8S-SANDBOX-001.4
func TestPassiveSandboxAgentStoppedIdleSuspensionPreservesSession(t *testing.T) {
	svc, repo, launches := newSandboxIdleResumeFixtureWithState(t, kubeexecutor.SandboxKind, models.ExecutorIdleSuspensionAgentStopped)
	ctx := t.Context()
	beforeSession, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	beforeRuntime, err := repo.GetExecutorRunningBySessionID(ctx, "session1")
	require.NoError(t, err)

	response, err := svc.LaunchSession(ctx, &LaunchSessionRequest{
		TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceSessionOpen,
	})
	require.NoError(t, err)
	require.True(t, response.Success)
	require.Equal(t, activationDispositionSuppressed, response.ActivationDisposition)
	require.Equal(t, autoResumeBlockedStoppedSandbox, response.ActivationReason)

	afterSession, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	require.Equal(t, beforeSession, afterSession)
	afterRuntime, err := repo.GetExecutorRunningBySessionID(ctx, "session1")
	require.NoError(t, err)
	require.Equal(t, beforeRuntime, afterRuntime)
	require.Equal(t, 0, *launches)
}

// @covers AC-EXECUTORS-K8S-SANDBOX-001.4
func TestPassiveSandboxIdleSuspensionRetainsActionableResume(t *testing.T) {
	for _, suspensionState := range []string{models.ExecutorIdleSuspensionSuspended, models.ExecutorIdleSuspensionAgentStopped} {
		for _, origin := range []launchOrigin{launchOriginManual, launchOriginAutomatic} {
			t.Run(suspensionState+"/"+string(origin), func(t *testing.T) {
				svc, repo, launches := newSandboxIdleResumeFixtureWithState(t, kubeexecutor.SandboxKind, suspensionState)
				response, err := svc.LaunchSession(t.Context(), &LaunchSessionRequest{
					TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceSessionFocus,
				})
				require.NoError(t, err)
				require.Equal(t, activationDispositionSuppressed, response.ActivationDisposition)
				var execution *executor.TaskExecution
				if origin == launchOriginManual {
					response, err = svc.LaunchSession(t.Context(), &LaunchSessionRequest{
						TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceUserAction,
					})
					require.NoError(t, err)
					require.True(t, response.Success)
				} else {
					// Actionable event wake uses automatic admission without passive browser access.
					execution, err = svc.ResumeTaskSessionWithOptions(t.Context(), "task1", "session1", executor.ResumeOptions{Origin: string(origin)})
					require.NoError(t, err)
					require.NotNil(t, execution)
				}
				require.Equal(t, 1, *launches)
				after, err := repo.GetTaskSession(t.Context(), "session1")
				require.NoError(t, err)
				require.Equal(t, "native-conversation", after.DownstreamACPSessionID)
				require.Equal(t, "environment", after.TaskEnvironmentID)
			})
		}
	}
}

func newSandboxIdleResumeFixture(t *testing.T, rootKind string) (*Service, *sqliterepo.Repository, *int) {
	return newSandboxIdleResumeFixtureWithState(t, rootKind, models.ExecutorIdleSuspensionSuspended)
}

func newSandboxIdleResumeFixtureWithState(t *testing.T, rootKind, idleSuspensionState string) (*Service, *sqliterepo.Repository, *int) {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task1", "session1", models.TaskSessionStateWaitingForInput)
	session, err := repo.GetTaskSession(ctx, "session1")
	require.NoError(t, err)
	require.NoError(t, repo.CreateExecutor(ctx, &models.Executor{
		ID: "executor-kubernetes", Name: "Kubernetes", Type: models.ExecutorTypeKubernetes,
		Status: models.ExecutorStatusActive, Resumable: true,
		Config: map[string]string{"auth_mode": "in_cluster", "namespace": "kandev-agents"},
	}))
	session.AgentProfileID = "claude-acp"
	session.ExecutionRuntime = string(agentruntime.RuntimeKubernetes)
	session.TaskEnvironmentID = "environment"
	session.DownstreamACPSessionID = "native-conversation"
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	metadata, err := json.Marshal(map[string]any{kubeexecutor.MetadataKeySandboxRootKind: rootKind})
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `INSERT INTO task_environment_kubernetes (environment_id, task_id, ownership_generation, metadata) VALUES (?, ?, ?, ?)`, "environment", "task1", 1, string(metadata))
	require.NoError(t, err)
	now := time.Now().UTC()
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "session1", SessionID: "session1", TaskID: "task1", AgentExecutionID: "execution-before",
		ExecutorID: "executor-kubernetes", Runtime: agentruntime.RuntimeKubernetes, Status: models.ExecutorRunningStatusStopped,
		IdleSuspensionState: idleSuspensionState, Resumable: true, ResumeToken: "native-conversation", CreatedAt: now, UpdatedAt: now,
		Metadata: sandboxIdleResumeMetadata(t),
	}))
	launches := 0
	agent := &mockAgentManager{repoForExecutionLookup: repo, isAgentReadyFn: func(context.Context, string) bool { return true }}
	agent.launchAgentFunc = func(ctx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launches++
		require.Equal(t, "native-conversation", req.ACPSessionID)
		if agentruntime.IsPassiveSandboxAccess(ctx) && rootKind != "" {
			return nil, errors.New("workspace Sandbox is paused")
		}
		current, err := repo.GetTaskSession(ctx, req.SessionID)
		if err != nil {
			return nil, err
		}
		current.State = models.TaskSessionStateWaitingForInput
		if err := repo.UpdateTaskSession(ctx, current); err != nil {
			return nil, err
		}
		return &executor.LaunchAgentResponse{AgentExecutionID: "execution-resumed"}, nil
	}
	tasks := newMockTaskRepo()
	tasks.tasks["task1"] = &v1.Task{ID: "task1", State: v1.TaskStateInProgress}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), tasks, agent)
	svc.executor = withTestCapabilities(executor.NewExecutor(agent, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &inactiveTurnService{}
	return svc, repo, &launches
}

func TestPassiveSandboxIdleSuspensionPlainPodStillResumesOnFocus(t *testing.T) {
	svc, _, launches := newSandboxIdleResumeFixture(t, "")
	response, err := svc.LaunchSession(t.Context(), &LaunchSessionRequest{
		TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceSessionFocus,
	})
	require.NoError(t, err)
	require.True(t, response.Success)
	require.NotEqual(t, activationDispositionSuppressed, response.ActivationDisposition)
	require.Equal(t, 1, *launches)
}

func sandboxIdleResumeMetadata(t *testing.T) map[string]interface{} {
	t.Helper()
	profile := kubeexecutor.ProfileConfig{
		Platform: kubeexecutor.PlatformLinuxAMD64, MainContainer: kubeexecutor.DefaultMainContainerName,
		PodTemplateYAML: "apiVersion: v1\nkind: PodTemplate\ntemplate:\n  spec:\n    containers:\n      - name: kandev-agent\n        image: example.test/agent:latest\n",
		Workspace:       kubeexecutor.WorkspaceConfig{Mode: kubeexecutor.WorkspaceModeEmptyDir},
	}
	snapshot, err := json.Marshal(profile)
	require.NoError(t, err)
	return map[string]interface{}{
		lifecycle.MetadataKeyExecutorProfileID:               "recorded-profile",
		lifecycle.MetadataKeyKubernetesInventoryState:        lifecycle.KubernetesInventoryStateReady,
		lifecycle.MetadataKeyKubernetesNamespace:             "kandev-agents",
		lifecycle.MetadataKeyKubernetesPodName:               "recorded-pod",
		lifecycle.MetadataKeyKubernetesPodUID:                "recorded-pod-uid",
		lifecycle.MetadataKeyKubernetesMainContainer:         "kandev-agent",
		lifecycle.MetadataKeyKubernetesRuntimeWorkspaceMode:  "empty_dir",
		lifecycle.MetadataKeyKubernetesAgentctlRemotePort:    "41001",
		lifecycle.MetadataKeyKubernetesAgentctlInstanceID:    "execution-before",
		lifecycle.MetadataKeyKubernetesResourceExecutorID:    "executor-kubernetes",
		lifecycle.MetadataKeyKubernetesResourceProfileID:     "recorded-profile",
		lifecycle.MetadataKeyKubernetesResourceInstanceID:    "execution-before",
		lifecycle.MetadataKeyKubernetesResourceTaskID:        "task1",
		lifecycle.MetadataKeyKubernetesResourceSessionID:     "session1",
		lifecycle.MetadataKeyKubernetesResourceEnvironmentID: "environment",
		lifecycle.MetadataKeyKubernetesExecutorConfigHash:    "recorded-executor-hash",
		lifecycle.MetadataKeyKubernetesProfileConfigHash:     fmt.Sprintf("%x", sha256.Sum256(snapshot)),
		lifecycle.MetadataKeyKubernetesTemplateHash:          fmt.Sprintf("%x", sha256.Sum256([]byte(profile.PodTemplateYAML))),
		lifecycle.MetadataKeyKubernetesProfileSnapshot:       string(snapshot),
		lifecycle.MetadataKeyAuthTokenSecret:                 "recorded-auth-secret",
		lifecycle.MetadataKeyBootstrapNonceSecret:            "recorded-nonce-secret",
	}
}

func TestPassiveSandboxFocusDoesNotPreemptQueuedPodAdmission(t *testing.T) {
	svc, repo, _ := newSandboxIdleResumeFixture(t, "")
	record := models.CeilingRecordKeys(models.CeilingDeferral{
		Kind: models.CeilingLaunchResume, Origin: string(launchOriginAutomatic), QueuedAt: time.Now().UTC(),
		Payload: map[string]interface{}{metaKeySessionID: "session1", resumePayloadIdleProvenanceKey: true},
	})
	require.NoError(t, repo.SetTaskMetadataKey(t.Context(), "task1", models.MetaKeyDeferredLaunch, record))
	request := &LaunchSessionRequest{TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceSessionFocus}
	require.Nil(t, svc.passiveLaunchResponse(t.Context(), request, IntentResume), "focus must reach its existing admission path")
	request.ActivationSource = LaunchActivationSourceSessionOpen
	response := svc.passiveLaunchResponse(t.Context(), request, IntentResume)
	require.NotNil(t, response)
	require.Equal(t, activationDispositionQueued, response.ActivationDisposition)
}

func TestPassiveSandboxProvenanceReadFailurePreservesSession(t *testing.T) {
	for _, source := range []LaunchActivationSource{LaunchActivationSourceSessionOpen, LaunchActivationSourceSessionFocus} {
		t.Run(string(source), func(t *testing.T) {
			svc, repo, launches := newSandboxIdleResumeFixture(t, kubeexecutor.SandboxKind)
			before, err := repo.GetTaskSession(t.Context(), "session1")
			require.NoError(t, err)
			inventory, err := repo.GetExecutorRunningBySessionID(t.Context(), "session1")
			require.NoError(t, err)
			// Fail eligibility reads but allow the intervening candidate read.
			svc.repo = &sandboxProvenanceFailureStore{Repository: repo, failReads: map[int]bool{1: true, 3: true}}
			response, err := svc.LaunchSession(t.Context(), &LaunchSessionRequest{
				TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: source,
			})
			require.NoError(t, err)
			require.Equal(t, activationDispositionSuppressed, response.ActivationDisposition)
			require.Equal(t, autoResumeBlockedStoppedSandbox, response.ActivationReason)
			after, err := repo.GetTaskSession(t.Context(), "session1")
			require.NoError(t, err)
			require.Equal(t, before, after)
			afterInventory, err := repo.GetExecutorRunningBySessionID(t.Context(), "session1")
			require.NoError(t, err)
			require.Equal(t, inventory, afterInventory)
			require.Zero(t, *launches)
		})
	}
}

func TestPassiveSandboxProvenanceReadFailureDoesNotClassifyPlainPod(t *testing.T) {
	svc, repo, _ := newSandboxIdleResumeFixture(t, "")
	svc.repo = &sandboxProvenanceFailureStore{Repository: repo, failReads: map[int]bool{1: true}}
	response := svc.passiveLaunchResponse(t.Context(), &LaunchSessionRequest{
		TaskID: "task1", SessionID: "session1", Intent: IntentResume, ActivationSource: LaunchActivationSourceSessionOpen,
	}, IntentResume)
	require.Nil(t, response, "only canonical Sandbox inventory can establish the Sandbox activation boundary")
}

type sandboxProvenanceFailureStore struct {
	*sqliterepo.Repository
	failReads map[int]bool
	reads     atomic.Int64
}

func (s *sandboxProvenanceFailureStore) GetExecutorRunningBySessionID(ctx context.Context, id string) (*models.ExecutorRunning, error) {
	read := int(s.reads.Add(1))
	if s.failReads[read] {
		return nil, errors.New("runtime inventory temporarily unavailable")
	}
	return s.Repository.GetExecutorRunningBySessionID(ctx, id)
}
