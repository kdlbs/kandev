package lifecycle

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// fakeMistralVibeProfileResolver resolves every profile to a fixed agent
// type name, or fails when err is set.
type fakeMistralVibeProfileResolver struct {
	agentName string
	err       error
}

func (r *fakeMistralVibeProfileResolver) ResolveProfile(ctx context.Context, profileID string) (*AgentProfileInfo, error) {
	if r.err != nil {
		return nil, r.err
	}
	return &AgentProfileInfo{ProfileID: profileID, AgentName: r.agentName}, nil
}

// newMistralVibeLaunchTestManager builds a manager whose Launch flow reaches
// the login guard inside launchInternal, with the login resolver faked to the
// given state.
func newMistralVibeLaunchTestManager(t *testing.T, loginState agents.MistralVibeLoginState) *Manager {
	t.Helper()
	log := newTestLogger()
	execRegistry := NewExecutorRegistry(log)
	execRegistry.Register(&MockExecutor{name: executor.NameStandalone})
	mgr := NewManager(
		newTestRegistry(), &MockEventBus{}, execRegistry,
		&MockCredentialsManager{}, &fakeMistralVibeProfileResolver{agentName: "mistral-vibe-acp"}, nil,
		ExecutorFallbackWarn, "", log,
	)
	cleanupManagerStopCh(t, mgr)
	mgr.mistralVibeLogin = func() agents.MistralVibeLogin {
		return agents.MistralVibeLogin{State: loginState, Token: "super-secret-token"}
	}
	return mgr
}

func TestMistralVibeLaunchGuardBlocksLaunchWithoutReadyLogin(t *testing.T) {
	for _, state := range []agents.MistralVibeLoginState{
		agents.MistralVibeLoginSetup,
		agents.MistralVibeLoginReauth,
		agents.MistralVibeLoginUnavailable,
	} {
		t.Run(string(state), func(t *testing.T) {
			mgr := newMistralVibeLaunchTestManager(t, state)
			_, err := mgr.Launch(context.Background(), &LaunchRequest{
				TaskID:         "task-1",
				SessionID:      "session-1",
				AgentProfileID: "profile-1",
				ExecutorType:   string(models.ExecutorTypeLocal),
				IsEphemeral:    true,
			})
			var loginErr *MistralVibeLoginRequiredError
			if !errors.As(err, &loginErr) {
				t.Fatalf("expected MistralVibeLoginRequiredError, got %v", err)
			}
			if loginErr.State != state {
				t.Errorf("state = %q, want %q", loginErr.State, state)
			}
			if !errors.Is(err, ErrMistralVibeReauthRequired) {
				t.Errorf("errors.Is(ErrMistralVibeReauthRequired) = false, err = %v", err)
			}
			if strings.Contains(err.Error(), "super-secret-token") {
				t.Errorf("error exposes the credential: %v", err)
			}
			if len(mgr.ListExecutions()) != 0 {
				t.Errorf("blocked launch created executions: %v", mgr.ListExecutions())
			}
		})
	}
}

func TestMistralVibeLaunchGuardPassesReadyLogin(t *testing.T) {
	mgr := &Manager{
		mistralVibeLogin: func() agents.MistralVibeLogin {
			return agents.MistralVibeLogin{Kind: agents.MistralVibeLoginEnv, State: agents.MistralVibeLoginReady, Token: "super-secret-token"}
		},
	}
	if err := mgr.validateMistralVibeLoginAdmission("mistral-vibe-acp", string(models.ExecutorTypeLocal)); err != nil {
		t.Fatalf("ready login blocked the launch: %v", err)
	}
}

func TestMistralVibeLaunchGuardIgnoresOtherAgents(t *testing.T) {
	mgr := &Manager{
		mistralVibeLogin: func() agents.MistralVibeLogin {
			return agents.MistralVibeLogin{State: agents.MistralVibeLoginSetup}
		},
	}
	if err := mgr.validateMistralVibeLoginAdmission("auggie", string(models.ExecutorTypeLocal)); err != nil {
		t.Fatalf("non-Vibe agent blocked by Vibe login state: %v", err)
	}
}

func TestMistralVibeLaunchGuardPassesWhenResolverUnconfigured(t *testing.T) {
	mgr := &Manager{}
	if err := mgr.validateMistralVibeLoginAdmission("mistral-vibe-acp", string(models.ExecutorTypeLocal)); err != nil {
		t.Fatalf("unconfigured resolver blocked the launch: %v", err)
	}
}

// Remote and containerized executors do not share the controller's login:
// their credentials come from the executor auth-mode resolution and env
// preparation that run later in the launch path. The controller-login guard
// must not block (or wave through) those launches based on controller-only
// state.
func TestMistralVibeLaunchGuardSkipsRemoteExecutors(t *testing.T) {
	for _, executorType := range []models.ExecutorType{
		models.ExecutorTypeSSH,
		models.ExecutorTypeKubernetes,
		models.ExecutorTypeLocalDocker,
		models.ExecutorTypeRemoteDocker,
		models.ExecutorTypeSprites,
	} {
		t.Run(string(executorType), func(t *testing.T) {
			mgr := &Manager{
				mistralVibeLogin: func() agents.MistralVibeLogin {
					return agents.MistralVibeLogin{State: agents.MistralVibeLoginSetup}
				},
			}
			if err := mgr.validateMistralVibeLoginAdmission("mistral-vibe-acp", string(executorType)); err != nil {
				t.Fatalf("remote executor blocked by controller-only login state: %v", err)
			}
		})
	}
}

// Host-local executors share the controller's environment and login, so the
// guard keeps blocking them when no usable login exists.
func TestMistralVibeLaunchGuardKeepsBlockingHostLocalExecutors(t *testing.T) {
	for _, executorType := range []models.ExecutorType{
		models.ExecutorTypeLocal,
		models.ExecutorTypeLocalPC,
		models.ExecutorTypeWorktree,
	} {
		t.Run(string(executorType), func(t *testing.T) {
			mgr := &Manager{
				mistralVibeLogin: func() agents.MistralVibeLogin {
					return agents.MistralVibeLogin{State: agents.MistralVibeLoginSetup}
				},
			}
			err := mgr.validateMistralVibeLoginAdmission("mistral-vibe-acp", string(executorType))
			var loginErr *MistralVibeLoginRequiredError
			if !errors.As(err, &loginErr) {
				t.Fatalf("expected MistralVibeLoginRequiredError, got %v", err)
			}
		})
	}
}

func TestMistralVibeLaunchGuardLeavesActiveSessionsUnchanged(t *testing.T) {
	mgr := newMistralVibeLaunchTestManager(t, agents.MistralVibeLoginReauth)
	active := &AgentExecution{ID: "exec-1", TaskID: "task-1", SessionID: "session-active", Status: v1.AgentStatusRunning}
	mgr.executionStore.Add(active)

	_, err := mgr.Launch(context.Background(), &LaunchRequest{
		TaskID:         "task-2",
		SessionID:      "session-2",
		AgentProfileID: "profile-1",
		ExecutorType:   string(models.ExecutorTypeLocal),
		IsEphemeral:    true,
	})
	var loginErr *MistralVibeLoginRequiredError
	if !errors.As(err, &loginErr) {
		t.Fatalf("expected MistralVibeLoginRequiredError, got %v", err)
	}
	got, found := mgr.GetExecution("exec-1")
	if !found {
		t.Fatal("active execution disappeared after a blocked launch")
	}
	if got.Status != v1.AgentStatusRunning {
		t.Errorf("active execution status = %v, want %v", got.Status, v1.AgentStatusRunning)
	}
}
