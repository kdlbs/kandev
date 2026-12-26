package environmentsetup

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/authz"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type readinessExecutorTasks struct {
	TaskGateway
	workspace *taskmodels.Workspace
	profiles  map[string]*taskmodels.ExecutorProfile
	executors map[string]*taskmodels.Executor
}

func (t *readinessExecutorTasks) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return nil
}

func (t *readinessExecutorTasks) GetWorkspace(context.Context, string) (*taskmodels.Workspace, error) {
	return t.workspace, nil
}

func (t *readinessExecutorTasks) ListExecutorProfiles(_ context.Context, executorID string) ([]*taskmodels.ExecutorProfile, error) {
	profiles := make([]*taskmodels.ExecutorProfile, 0)
	for _, profile := range t.profiles {
		if profile.ExecutorID == executorID {
			profiles = append(profiles, profile)
		}
	}
	return profiles, nil
}

func (t *readinessExecutorTasks) GetExecutorProfile(_ context.Context, profileID string) (*taskmodels.ExecutorProfile, error) {
	profile := t.profiles[profileID]
	if profile == nil {
		return nil, errors.New("profile not found")
	}
	return profile, nil
}

func (t *readinessExecutorTasks) GetExecutor(_ context.Context, executorID string) (*taskmodels.Executor, error) {
	executor := t.executors[executorID]
	if executor == nil {
		return nil, errors.New("executor not found")
	}
	return executor, nil
}

func TestReadinessUsesRequestedExecutorWhenProfileIsOmitted(t *testing.T) {
	remote := &taskmodels.Executor{ID: "remote", Type: taskmodels.ExecutorTypeMockRemote}
	local := &taskmodels.Executor{ID: "local", Type: taskmodels.ExecutorTypeLocal}
	remoteProfile := &taskmodels.ExecutorProfile{ID: "remote-profile", ExecutorID: remote.ID}
	localProfile := &taskmodels.ExecutorProfile{ID: "local-profile", ExecutorID: local.ID}
	profiles := map[string]*taskmodels.ExecutorProfile{
		remoteProfile.ID: remoteProfile,
		localProfile.ID:  localProfile,
	}
	agents := &stubAgents{profiles: map[string]*models.AgentProfile{
		"agent-1": {ID: "agent-1", AgentID: "claude", Name: "Claude", Enabled: true},
	}}
	validator := &stubValidator{errByProfile: map[string]error{"agent-1": errors.New("credentials are missing")}}

	tests := []struct {
		name             string
		defaultExecutor  string
		selectedExecutor string
		wantBlocked      bool
		wantAgentCount   int
	}{
		{
			name:            "local task does not inherit the remote workspace default",
			defaultExecutor: remote.ID, selectedExecutor: local.ID,
			wantBlocked: false, wantAgentCount: 0,
		},
		{
			name:            "remote task checks its sole profile instead of the local default",
			defaultExecutor: local.ID, selectedExecutor: remote.ID,
			wantBlocked: true, wantAgentCount: 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tasks := &readinessExecutorTasks{
				workspace: &taskmodels.Workspace{ID: "workspace-1", DefaultExecutorID: &test.defaultExecutor},
				profiles:  profiles,
				executors: map[string]*taskmodels.Executor{remote.ID: remote, local.ID: local},
			}
			svc := newSetupTestService(&stubStore{activeRevision: &taskmodels.EnvironmentSetupRevision{ID: "active-setup"}}, tasks, Dependencies{
				AgentProfiles:  agents,
				AgentValidator: validator,
			})
			response, err := svc.EvaluateReadiness(context.Background(), ReadinessRequest{
				WorkspaceID: "workspace-1", AgentProfileID: "agent-1", ExecutorID: test.selectedExecutor,
			})
			if err != nil {
				t.Fatalf("EvaluateReadiness: %v", err)
			}
			if response.Blocked != test.wantBlocked || len(response.Agents) != test.wantAgentCount {
				t.Fatalf("readiness = %+v, want blocked=%t with %d agents", response, test.wantBlocked, test.wantAgentCount)
			}
		})
	}
}
