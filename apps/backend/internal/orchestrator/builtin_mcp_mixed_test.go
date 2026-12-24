package orchestrator

import (
	"context"
	"testing"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/stretchr/testify/require"
)

type mixedApplicationManager struct {
	*applicationManager
	controls map[string]*applicationControl
}

func (m *mixedApplicationManager) WithProviderMCPReplacement(_ context.Context, sessionID, executionID string, fn func(agentruntime.ProviderMCPControl) error) error {
	c := m.controls[sessionID]
	if c == nil || c.source.ExecutionID != executionID {
		return agentruntime.ErrProviderReplacementUnsupported
	}
	return fn(c)
}

func TestBuiltinApplicationMixedProviders(t *testing.T) {
	ctx := t.Context()
	svc, repo, policy, idle := newApplicationCoordinatorFixture(t)
	manager := &mixedApplicationManager{svc.agentManager.(*applicationManager), map[string]*applicationControl{"session": idle}}
	svc.agentManager = manager
	for _, id := range []string{"busy", "unsupported"} {
		session, err := repo.GetTaskSession(ctx, "session")
		require.NoError(t, err)
		session.ID = id
		session.Metadata = nil
		require.NoError(t, repo.CreateTaskSession(ctx, session))
		running, err := repo.GetExecutorRunningBySessionID(ctx, "session")
		require.NoError(t, err)
		running.ID = ""
		running.SessionID = id
		running.AgentExecutionID = "execution-" + id
		running.ResumeToken = "native-" + id
		require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
		source := idle.source
		source.ExecutionID, source.SessionID, source.NativeSessionID = running.AgentExecutionID, id, running.ResumeToken
		source.HelperID, source.StreamID, source.IncarnationID = "helper-"+id, "stream-"+id, "owner-"+id
		manager.controls[id] = &applicationControl{source: source, unsupported: id == "unsupported", statuses: map[string]types.ProviderReplacementStatus{}}
	}
	busy := manager.controls["busy"]
	busy.afterCommand = func(req types.ProviderReplacementRequest) {
		if req.Action == types.ProviderReplacementActionActivate {
			status := busy.statuses[req.OperationID]
			status.Catalog, status.CatalogUnverified = nil, true
			busy.statuses[req.OperationID] = status
		}
	}
	saveApplicationSelection(t, policy, 1, "off")
	saveApplicationSelection(t, policy, 2, "on")
	require.NoError(t, svc.ReconcileBuiltinMCPApplications(ctx))
	require.Empty(t, manager.controls["busy"].commands)
	require.Empty(t, manager.controls["unsupported"].commands)
	manager.controls["busy"].ready = true
	for range 3 {
		require.NoError(t, svc.ReconcileBuiltinMCPApplications(ctx))
	}
	for id, control := range manager.controls {
		app, err := repo.GetBuiltinMCPApplication(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, app)
		require.EqualValues(t, 3, app.TargetRevision)
		if id == "unsupported" {
			require.Equal(t, "unsupported_resume", app.Reason)
			require.Empty(t, control.commands)
			continue
		}
		require.Equal(t, "applied", app.Stage, id)
		snapshot, err := repo.GetAcceptedProviderMCPBinding(ctx, id, control.source.ExecutionID)
		require.NoError(t, err)
		require.NotNil(t, snapshot)
		binding, err := builtinProviderView(snapshot)
		require.NoError(t, err)
		require.Equal(t, id == "busy", binding.CatalogUnverified)
		require.Equal(t, id == "busy", len(binding.Catalog) == 0)
		require.Equal(t, []string{"prepare", "retire", "activate", "accept"}, control.commands, id)
		require.Equal(t, control.source.ExecutionID, control.binding.Scope.ExecutionID)
	}
}
