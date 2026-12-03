package orchestrator

import (
	"context"
	"testing"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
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

func (s *sandboxRecoveryStore) GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error) {
	return s.record, nil
}
