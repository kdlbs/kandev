package lifecycle

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
)

// assertParkedPluginEnvironmentKept checks that settling a parked plugin row stops only
// the runtime row: the retained environment, its task environment row and the waiting
// session are left exactly as seeded so the card can resume onto the same VM.
func assertParkedPluginEnvironmentKept(
	t *testing.T,
	repo *tasksqlite.Repository,
	row *models.ExecutorRunning,
	before pluginExecutorInventory,
	resource *pluginsdk.ExecutorResourceDescriptor,
) {
	t.Helper()
	ctx := context.Background()
	current, err := repo.GetExecutorRunningBySessionID(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.ExecutorRunningStatusStopped, current.Status)
	require.Equal(t, row.ResumeToken, current.ResumeToken)
	after, err := decodePluginExecutorInventory(current.Metadata)
	require.NoError(t, err)
	require.Equal(t, before.Phase, after.Phase, "settling keeps the retained environment ready for resume")
	require.Equal(t, before.EnvironmentID, after.EnvironmentID)
	require.Equal(t, before.EnvironmentGeneration, after.EnvironmentGeneration)
	require.NotNil(t, after.Resource)
	require.Equal(t, resource.GetResourceHandle(), after.Resource.GetResourceHandle())
	require.Equal(t, resource.GetStateJson(), after.Resource.GetStateJson())

	session, err := repo.GetTaskSession(ctx, row.SessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State, "settling must not end the waiting session")
	environment, err := repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	require.NoError(t, err)
	require.Equal(t, models.TaskEnvironmentStatusReady, environment.Status, "settling must not fail or stop the task environment")
}
