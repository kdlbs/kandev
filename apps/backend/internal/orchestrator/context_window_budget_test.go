package orchestrator

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type contextBudgetCountingRepo struct {
	Repository    *sqliterepo.Repository
	contextWrites int
	sessionReads  int
}

func (r *contextBudgetCountingRepo) UpdateSessionContextWindow(
	ctx context.Context, sessionID string, contextWindow map[string]interface{},
) (int64, error) {
	r.contextWrites++
	return r.Repository.UpdateSessionContextWindow(ctx, sessionID, contextWindow)
}

func (r *contextBudgetCountingRepo) GetTaskSession(
	ctx context.Context, sessionID string,
) (*models.TaskSession, error) {
	r.sessionReads++
	return r.Repository.GetTaskSession(ctx, sessionID)
}

func contextBudgetData(taskID, sessionID string, used int64, plugin bool) watcher.ContextWindowData {
	return watcher.ContextWindowData{
		TaskID:                 taskID,
		TaskSessionID:          sessionID,
		ContextWindowSize:      1_000_000,
		ContextWindowUsed:      used,
		ContextWindowRemaining: 1_000_000 - used,
		ContextEfficiency:      float64(used) / 10_000,
		PluginObservation:      plugin,
	}
}

// TestOpenCodeContextBudget feeds the two samples emitted by the plugin budget
// (first at zero and latest at ten seconds) through the real handler with
// counting persistence and publication doubles.
func TestOpenCodeContextBudget(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-budget", "session-budget", "step-budget")
	counting := &contextBudgetCountingRepo{Repository: repo}
	bus := &recordingEventBus{}
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.repo = newRepoDouble(counting)
	svc.eventBus = bus

	svc.handleContextWindowUpdated(ctx, contextBudgetData("task-budget", "session-budget", 120_000, false))
	counting.contextWrites, counting.sessionReads = 0, 0
	bus.events = nil

	svc.handleContextWindowUpdated(ctx, contextBudgetData("task-budget", "session-budget", 130_000, true))
	svc.handleContextWindowUpdated(ctx, contextBudgetData("task-budget", "session-budget", 150_000, true))

	require.Equal(t, 2, counting.contextWrites, "two budget samples persist twice")
	require.Equal(t, 2, counting.sessionReads, "each persisted sample reads the authoritative session")
	require.Len(t, bus.events, 2, "each persisted sample publishes one state update")
	session, err := repo.GetTaskSession(ctx, "session-budget")
	require.NoError(t, err)
	require.EqualValues(t, 0, session.Metadata[models.SessionMetaKeyContextCompactionCount])
	window, ok := session.Metadata[models.SessionMetaKeyContextWindow].(map[string]interface{})
	require.True(t, ok)
	require.EqualValues(t, 150_000, window["used"])
	require.Equal(t, true, window["plugin_observation"])

	// Plugin readings never infer or suppress native compaction counts.
	svc.handleContextWindowUpdated(ctx, contextBudgetData("task-budget", "session-budget", 100_000, false))
	session, err = repo.GetTaskSession(ctx, "session-budget")
	require.NoError(t, err)
	require.EqualValues(t, 1, session.Metadata[models.SessionMetaKeyContextCompactionCount])
}

func contextBudgetInt64(t *testing.T, value interface{}) int64 {
	t.Helper()
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case json.Number:
		parsed, err := typed.Int64()
		require.NoError(t, err)
		return parsed
	default:
		t.Fatalf("unexpected numeric metadata %T", value)
		return 0
	}
}

func TestOpenCodeContextBudgetNativeSequenceMatchesWithAndWithoutPluginReadings(t *testing.T) {
	ctx := context.Background()
	run := func(withPlugin bool) (int64, int64) {
		t.Helper()
		repo := setupTestRepo(t)
		seedSession(t, repo, "task-native", "session-native", "step-native")
		svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
		for _, used := range []int64{120_000, 70_000, 40_000} {
			svc.handleContextWindowUpdated(ctx, contextBudgetData("task-native", "session-native", used, false))
			if withPlugin && used != 40_000 {
				svc.handleContextWindowUpdated(ctx, contextBudgetData("task-native", "session-native", used+10_000, true))
			}
		}
		session, err := repo.GetTaskSession(ctx, "session-native")
		require.NoError(t, err)
		count := contextBudgetInt64(t, session.Metadata[models.SessionMetaKeyContextCompactionCount])
		window, ok := session.Metadata[models.SessionMetaKeyContextWindow].(map[string]interface{})
		require.True(t, ok)
		return count, contextBudgetInt64(t, window["used"])
	}
	plainCount, plainUsed := run(false)
	pluginCount, pluginUsed := run(true)
	require.EqualValues(t, 2, plainCount)
	require.EqualValues(t, plainCount, pluginCount,
		"plugin readings must leave compaction counts unchanged")
	require.EqualValues(t, 40_000, plainUsed)
	require.EqualValues(t, plainUsed, pluginUsed,
		"the latest accepted reading remains the visible value")
}
