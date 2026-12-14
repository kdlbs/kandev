package backendapp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	client "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
)

func TestLifecycleAdapterPinArchiveGitObservation(t *testing.T) {
	log := newTestLogger()
	requested := make(map[string]int)
	agentClient, closeServer := newGitStatusClientWithHandler(t, log, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested[r.URL.Path]++
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/git/cumulative-diff":
			_ = json.NewEncoder(w).Encode(client.CumulativeDiffResult{
				Success: true, BaseCommit: r.URL.Query().Get("base"), HeadCommit: "head",
				Files: map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}},
			})
		case "/api/v1/git/status":
			_ = json.NewEncoder(w).Encode(client.GitStatusResult{
				Success: true, StatusState: "ready", FilesComplete: true, DetailState: "ready",
				BaseCommit: "live-merge-base", HeadCommit: "head", Branch: "feature",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer closeServer()

	mgr := lifecycle.NewManager(nil, nil, nil, nil, nil, nil, lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
	execution := &lifecycle.AgentExecution{
		ID: "archive-pin-execution", TaskID: "task", SessionID: "session", TaskEnvironmentID: "env",
	}
	require.NoError(t, mgr.ExecutionStoreForTesting().Add(execution))
	execution.SetAgentCtlClientForTesting(agentClient)
	adapter := newLifecycleAdapter(mgr, nil, log)

	observation, release, ok := adapter.PinArchiveGitObservation("session", "env")
	require.True(t, ok)
	require.NotNil(t, observation)
	diff, err := observation.GetCumulativeDiff(context.Background(), "stored-base")
	require.NoError(t, err)
	require.Equal(t, "stored-base", diff.BaseCommit)
	require.Equal(t, "head", diff.HeadCommit)
	status, err := observation.GetGitStatusWithDetails(context.Background())
	require.NoError(t, err)
	require.Equal(t, "live-merge-base", status.BaseCommit)
	require.Equal(t, "feature", status.Branch)
	require.Equal(t, 1, requested["/api/v1/git/cumulative-diff"])
	require.Equal(t, 1, requested["/api/v1/git/status"])
	release()

	// The lease is released: a second pin can acquire the same client.
	again, releaseAgain, ok := adapter.PinArchiveGitObservation("session", "env")
	require.True(t, ok)
	require.NotNil(t, again)
	releaseAgain()

	_, _, ok = adapter.PinArchiveGitObservation("session", "other-env")
	require.False(t, ok, "environment mismatch must not pin another checkout")
	_, _, ok = adapter.PinArchiveGitObservation("missing-session", "env")
	require.False(t, ok)
}

func TestLifecycleAdapterPinArchiveGitObservationWithoutClient(t *testing.T) {
	log := newTestLogger()
	mgr := lifecycle.NewManager(nil, nil, nil, nil, nil, nil, lifecycle.ExecutorFallbackDeny, t.TempDir(), log)
	execution := &lifecycle.AgentExecution{
		ID: "archive-pin-no-client", TaskID: "task", SessionID: "session", TaskEnvironmentID: "env",
	}
	require.NoError(t, mgr.ExecutionStoreForTesting().Add(execution))
	adapter := newLifecycleAdapter(mgr, nil, log)

	_, release, ok := adapter.PinArchiveGitObservation("session", "env")
	require.False(t, ok)
	require.Nil(t, release)
}
