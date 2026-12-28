package lifecycle

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestSetWorkflowInvocationIDRequiresHandshake(t *testing.T) {
	mgr, execution, mock, client := newLoadOnlyWorkflowBindingFixture(t, false, false)
	defer client.Close()
	execution.SetModeState(&CachedModeState{CurrentModeID: "plan"})

	err := mgr.SetWorkflowInvocationID(t.Context(), execution.ID, "turn-without-handshake")
	var unattached *WorkflowEndpointUnattachedError
	require.ErrorAs(t, err, &unattached)
	require.Equal(t, models.WorkflowEndpointReasonUnverified, unattached.Reason)
	require.Equal(t, v1.AgentStatusReady, execution.Status, "a missing workflow endpoint does not make the resumed conversation unusable")
	require.Empty(t, execution.workflowInvocationAttachedID())
	require.Empty(t, execution.workflowInvocationIDValue())
	require.Equal(t, "acp-session-1", execution.ACPSessionID())
	loads := mock.getSessionLoadRequests()
	require.Len(t, loads, 1)
	require.True(t, loads[0].RequireWorkflowEndpointConnected)
	require.Equal(t, "turn-without-handshake", loads[0].WorkflowInvocationID)
	require.Zero(t, countWSSessionNew(mock.getWSActions()))
	require.Contains(t, mock.getWSActions(), "agent.session.set_mode", "the reloaded conversation keeps its runtime settings")
}
