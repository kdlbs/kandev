package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
)

// A session of a dynamic profile keeps the dynamic profile's ID and records
// the profile that runs. Only the latter has an environment to compare.
func TestTaskEnvironmentPendingUsesTheProfileADynamicProfileSelected(t *testing.T) {
	const dynamicID, selectedID, otherID = "dynamic", "selected", "other"
	for _, tc := range []struct {
		name, agentProfileID, executionProfileID, changedProfile string
		wantChange, wantErr                                      bool
	}{
		{name: "unchanged", agentProfileID: dynamicID, executionProfileID: selectedID},
		{name: "selected profile changed", agentProfileID: dynamicID, executionProfileID: selectedID, changedProfile: selectedID, wantChange: true},
		{name: "fixed profile ignores another candidate", agentProfileID: selectedID, executionProfileID: otherID, changedProfile: otherID},
		{name: "nothing selected", agentProfileID: dynamicID, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, reader, _, req := launchRecordManager(t)
			env := map[string]string{selectedID: "before", otherID: "before"}
			m.registry = newTestRegistry()
			m.profileResolver = dynamicProfileResolver(m.registry, env)

			launch := req
			launch.AgentProfileID = selectedID
			recordLaunch(t, m, launch)

			reader.task = &models.Task{ID: "task-1", WorkspaceID: "ws-1"}
			reader.session = &models.TaskSession{
				ID: "session-1", TaskID: "task-1", ExecutorProfileID: "exec-1",
				AgentProfileID: tc.agentProfileID, ExecutionProfileID: tc.executionProfileID,
			}
			env[tc.changedProfile] = "after"

			changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
			if tc.wantErr {
				require.ErrorIs(t, err, ErrVirtualProfile)
				return
			}
			require.NoError(t, err)
			require.True(t, recorded)
			if !tc.wantChange {
				require.Empty(t, changes)
				return
			}
			require.Len(t, changes, 1)
			require.Equal(t, "LOG_LEVEL", changes[0].Key)
		})
	}
}

// dynamicProfileResolver resolves "dynamic" to a routing profile and any other
// ID to a concrete profile whose DB_URL and LOG_LEVEL come from values.
func dynamicProfileResolver(agentRegistry *registry.Registry, values map[string]string) ProfileResolver {
	return NewStoreProfileResolver(&MockRepository{
		GetAgentProfileFn: func(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
			if id == "dynamic" {
				return &settingsmodels.AgentProfile{ID: id, AgentID: agents.DynamicAgentID}, nil
			}
			return &settingsmodels.AgentProfile{ID: id, AgentID: "claude-acp", EnvVars: []settingsmodels.ProfileEnvVar{
				{Key: "LOG_LEVEL", Value: values[id]},
			}}, nil
		},
		GetAgentFn: func(_ context.Context, id string) (*settingsmodels.Agent, error) {
			return &settingsmodels.Agent{ID: id, Name: id}, nil
		},
	}, agentRegistry)
}

// @covers AC-WORKSPACES-TASK-ENV-MANAGER-009.4
func TestTaskEnvironmentConflictsUsesTheProfileADynamicProfileSelected(t *testing.T) {
	reader := newConflictReader()
	reader.profiles["exec-1"].EnvVars = []models.ProfileEnvVar{{Key: "LOG_LEVEL", Value: "executor"}}
	m := newConflictManager(reader, "claude-acp", nil)
	m.profileResolver = dynamicProfileResolver(m.registry, map[string]string{"selected": "agent"})
	req := conflictRequest()
	req.AgentProfileID, req.ExecutionProfileID = "dynamic", "selected"

	result, err := m.TaskEnvironmentConflicts(context.Background(), req)

	require.NoError(t, err)
	var origins []string
	for _, source := range result.Sources {
		if source.Key == "LOG_LEVEL" {
			origins = append(origins, source.Origin)
		}
	}
	require.Contains(t, origins, runtimeenv.OriginAgentProfile)
}
