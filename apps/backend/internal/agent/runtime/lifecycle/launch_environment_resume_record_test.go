package lifecycle

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
)

func TestResumeOnFreshProcessRuntimeCapturesTheDeliveredValues(t *testing.T) {
	for _, executorType := range []string{"local", "worktree"} {
		for _, req := range []*LaunchRequest{
			{PreviousExecutionID: "execution-old", ExecutorType: executorType},
			{ACPSessionID: "native-session", ExecutorType: executorType},
		} {
			m := newTestManager(t)
			m.launchEnvironmentStore = &memoryLaunchEnvironmentStore{records: map[string][]byte{}}
			req.SessionID = "session-1"
			req.TaskEnvironmentID = "environment-1"
			req.EnvironmentDefinitions = []runtimeenv.Definition{{
				Key: "API_URL", Literal: "https://example.test", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1",
			}}
			_, err := m.resolveStrictEnvironment(context.Background(), "execution-new", req, &testAgent{id: "test-agent", enabled: true}, nil)
			require.NoError(t, err)
			require.NotNil(t, req.launchEnvironmentRecord, "%s resume must record what the new process received", executorType)
			require.Equal(t, "execution-new", req.launchEnvironmentRecord.ExecutionID)
		}
	}
}

func TestStartedLaunchRecordFollowsTheAgentProcess(t *testing.T) {
	previous, err := runtimeenv.NewLaunchRecord([]runtimeenv.Definition{
		{Key: "TOKEN", Literal: "old", Origin: runtimeenv.OriginExecutorProfile},
	}, nil, nil)
	require.NoError(t, err)
	previous.ExecutionID = "execution-old"
	previous.EnvironmentID = "environment-1"
	encoded, err := json.Marshal(previous)
	require.NoError(t, err)
	fresh, err := runtimeenv.NewLaunchRecord([]runtimeenv.Definition{
		{Key: "TOKEN", Literal: "new", Origin: runtimeenv.OriginExecutorProfile},
	}, nil, nil)
	require.NoError(t, err)
	fresh.ExecutionID = "execution-new"
	fresh.EnvironmentID = "environment-1"

	newStore := func() *memoryLaunchEnvironmentStore {
		return &memoryLaunchEnvironmentStore{
			records:             map[string][]byte{"session-1": encoded},
			currentExecutionIDs: map[string]string{"session-1": "execution-new"},
		}
	}

	store := newStore()
	m := &Manager{launchEnvironmentStore: store}
	retained := resumedExecutionForTest("ws-1", "execution-new", "environment-1", true)
	m.persistStartedLaunchEnvironmentRecord(context.Background(), retained, &fresh, "execution-old")
	var carried runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(store.records["session-1"], &carried))
	require.Equal(t, previous.Salt, carried.Salt, "a reattached process keeps the environment it started with")
	require.Equal(t, "execution-new", carried.ExecutionID)

	store = newStore()
	m = &Manager{launchEnvironmentStore: store}
	replacement := resumedExecutionForTest("ws-1", "execution-new", "environment-1", false)
	m.persistStartedLaunchEnvironmentRecord(context.Background(), replacement, &fresh, "execution-old")
	var stored runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(store.records["session-1"], &stored))
	require.Equal(t, fresh.Salt, stored.Salt, "a new process records the values this launch delivered")
}
