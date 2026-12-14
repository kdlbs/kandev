package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	client "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffOverlapsIndependentReads(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-overlap", "env-archive-overlap", "session-archive-overlap")
	diffStarted := make(chan struct{})
	statusStarted := make(chan struct{})
	releaseDiff := make(chan struct{})
	releaseStatus := make(chan struct{})
	var diffOnce, statusOnce sync.Once
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			diffOnce.Do(func() { close(diffStarted) })
			select {
			case <-releaseDiff:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return &client.CumulativeDiffResult{
				Success: true, BaseCommit: baseCommit, HeadCommit: "head-overlap", TotalCommits: 1,
				Files: map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}},
			}, nil
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			statusOnce.Do(func() { close(statusStarted) })
			select {
			case <-releaseStatus:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return readyArchiveStatus("base-overlap", "head-overlap", "feature/overlap"), nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.captureArchiveDiff(ctx, "session-archive-overlap", "base-overlap")
	}()

	waitArchiveSignals(t, diffStarted, "diff read")
	waitArchiveSignals(t, statusStarted, "status read")
	close(releaseDiff)
	close(releaseStatus)
	waitArchiveSignals(t, done, "archive capture")

	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-overlap", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "base-overlap", rows[0].BaseCommit)
	require.Equal(t, "head-overlap", rows[0].HeadCommit)
	require.Equal(t, "feature/overlap", rows[0].Branch)
	require.NotEmpty(t, rows[0].Metadata)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffFailureJoinsStatusWithoutWriting(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-diff-fail", "env-archive-diff-fail", "session-archive-diff-fail")
	statusStarted := make(chan struct{})
	statusCanceled := make(chan struct{})
	statusFinished := make(chan struct{})
	var statusOnce sync.Once
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			waitArchiveSignals(t, statusStarted, "status read")
			return nil, errors.New("cumulative diff failed")
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			statusOnce.Do(func() { close(statusStarted) })
			defer close(statusFinished)
			<-ctx.Done()
			close(statusCanceled)
			return nil, ctx.Err()
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.captureArchiveDiff(ctx, "session-archive-diff-fail", "base")

	requireArchiveSignal(t, statusCanceled, "canceled status read")
	requireArchiveSignal(t, statusFinished, "joined status read")
	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-diff-fail", 0)
	require.NoError(t, err)
	require.Empty(t, rows)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffStatusFailureKeepsDiffSnapshot(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-status-fail", "env-archive-status-fail", "session-archive-status-fail")
	files := map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}}
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			return &client.CumulativeDiffResult{Success: true, BaseCommit: "base", HeadCommit: "head", Files: files}, nil
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			return &client.GitStatusResult{Success: false}, errors.New("status unavailable")
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.captureArchiveDiff(ctx, "session-archive-status-fail", "base")

	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-status-fail", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "head", rows[0].HeadCommit)
	require.Empty(t, rows[0].Branch)
	require.Empty(t, rows[0].Metadata)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffRejectsIncompatibleStatusEvidence(t *testing.T) {
	for _, test := range []struct {
		name   string
		diff   *client.CumulativeDiffResult
		status *client.GitStatusResult
	}{
		{
			name:   "head commit",
			diff:   &client.CumulativeDiffResult{Success: true, BaseCommit: "base", HeadCommit: "head"},
			status: readyArchiveStatus("base", "other-head", "feature"),
		},
		{
			name: "repository name",
			diff: &client.CumulativeDiffResult{
				Success: true, BaseCommit: "base", HeadCommit: "head",
				Files: map[string]interface{}{
					"repo-a/main.go": map[string]interface{}{"repository_name": "repo-a", "status": "modified"},
				},
			},
			status: &client.GitStatusResult{
				Success: true, StatusState: "ready", FilesComplete: true, DetailState: "ready",
				RepositoryName: "repo-b", BaseCommit: "base", HeadCommit: "head", Branch: "feature",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			taskID := "task-archive-incompatible-" + test.name
			environmentID := "env-archive-incompatible-" + test.name
			sessionID := "session-archive-incompatible-" + test.name
			seedSharedGitSnapshotEnvironment(t, repo, taskID, environmentID, sessionID)
			agent := &mockAgentManager{
				pinArchiveGitObservation: true,
				getCumulativeDiffFunc: func(ctx context.Context, _, _ string) (*client.CumulativeDiffResult, error) {
					return test.diff, nil
				},
				getGitStatusFreshFunc: func(ctx context.Context, _ string) (*client.GitStatusResult, error) {
					return test.status, nil
				},
			}
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
			svc.captureArchiveDiff(ctx, sessionID, "base")

			rows, err := repo.GetGitSnapshotsBySession(ctx, sessionID, 0)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, test.diff.BaseCommit, rows[0].BaseCommit)
			require.Equal(t, test.diff.HeadCommit, rows[0].HeadCommit)
			require.Empty(t, rows[0].Branch)
			require.Empty(t, rows[0].Metadata)
		})
	}
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffSkipsStatusForLegacyManager(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-serial", "env-archive-serial", "session-archive-serial")
	statusStarted := make(chan struct{})
	agent := &mockAgentManager{
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			return &client.CumulativeDiffResult{
				Success: true, BaseCommit: "base", HeadCommit: "head",
				Files: map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}},
			}, nil
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			close(statusStarted)
			return readyArchiveStatus("base", "head", "feature"), nil
		},
	}
	legacy := struct{ executor.AgentManagerClient }{agent}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), legacy)
	svc.captureArchiveDiff(ctx, "session-archive-serial", "base")
	select {
	case <-statusStarted:
		t.Fatal("status read started without a pinned checkout identity")
	default:
	}
	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-serial", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "head", rows[0].HeadCommit)
	require.Empty(t, rows[0].Branch)
	require.Empty(t, rows[0].Metadata)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffRejectsReplacementBeforePin(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const sessionID = "session-archive-replaced"
	const originalEnv = "env-archive-original"
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-replaced", originalEnv, sessionID)
	agent := &mockAgentManager{
		pinArchiveGitObservationFunc: func(session, environment string) (ArchiveGitObservation, func(), bool) {
			require.Equal(t, sessionID, session)
			require.Equal(t, originalEnv, environment)
			return nil, nil, false
		},
		getCumulativeDiffFunc: func(context.Context, string, string) (*client.CumulativeDiffResult, error) {
			t.Error("session lookup reached the replacement checkout after the pin failed")
			return &client.CumulativeDiffResult{Success: true, HeadCommit: "replacement-head"}, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.captureArchiveDiff(ctx, sessionID, "base")

	rows, err := repo.GetGitSnapshotsBySession(ctx, sessionID, 0)
	require.NoError(t, err)
	require.Empty(t, rows)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffAcceptsLiveMergeBaseMismatch(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(
		t, repo, "task-archive-merge-base", "env-archive-merge-base", "session-archive-merge-base",
	)
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(context.Context, string, string) (*client.CumulativeDiffResult, error) {
			return &client.CumulativeDiffResult{
				Success: true, BaseCommit: "stored-base", HeadCommit: "same-head",
				Files: map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}},
			}, nil
		},
		getGitStatusFreshFunc: func(context.Context, string) (*client.GitStatusResult, error) {
			status := readyArchiveStatus("live-merge-base", "same-head", "feature")
			status.RepositoryName = "repo"
			status.Modified = []string{"main.go"}
			return status, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.captureArchiveDiff(ctx, "session-archive-merge-base", "stored-base")

	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-merge-base", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "stored-base", rows[0].BaseCommit)
	require.Equal(t, "feature", rows[0].Branch)
	require.Equal(t, []interface{}{"main.go"}, rows[0].Metadata["modified"])
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffPinsOneCheckoutAcrossReplacement(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(
		t, repo, "task-archive-pinned", "env-archive-pinned", "session-archive-pinned",
	)
	type checkout struct {
		files    map[string]interface{}
		modified []string
	}
	checkoutA := checkout{
		files:    map[string]interface{}{"a.go": map[string]interface{}{"status": "modified"}},
		modified: []string{"a.go"},
	}
	checkoutB := checkout{
		files:    map[string]interface{}{"b.go": map[string]interface{}{"status": "modified"}},
		modified: []string{"b.go"},
	}
	current := checkoutA
	statusStarted := make(chan struct{})
	releaseStatus := make(chan struct{})
	pinCalls := 0
	agent := &mockAgentManager{}
	agent.pinArchiveGitObservationFunc = func(_, _ string) (ArchiveGitObservation, func(), bool) {
		pinCalls++
		pinned := current
		observer := &testArchiveGitObservation{
			diff: func(context.Context, string) (*client.CumulativeDiffResult, error) {
				return &client.CumulativeDiffResult{
					Success: true, BaseCommit: "same-base", HeadCommit: "same-head",
					Files: pinned.files,
				}, nil
			},
			status: func(context.Context) (*client.GitStatusResult, error) {
				close(statusStarted)
				<-releaseStatus
				status := readyArchiveStatus("same-base", "same-head", "feature")
				status.RepositoryName = "repo"
				status.Modified = pinned.modified
				return status, nil
			},
		}
		return observer, func() {}, true
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.captureArchiveDiff(ctx, "session-archive-pinned", "same-base")
	}()
	waitArchiveSignals(t, statusStarted, "pinned status read")
	// A replacement lands after the pin, with identical commits but different
	// dirty files. The pinned pair must keep the first checkout's evidence.
	current = checkoutB
	close(releaseStatus)
	waitArchiveSignals(t, done, "archive capture")

	rows, err := repo.GetGitSnapshotsBySession(ctx, "session-archive-pinned", 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, 1, pinCalls)
	require.Contains(t, rows[0].Files, "a.go")
	require.NotContains(t, rows[0].Files, "b.go")
	require.Equal(t, []interface{}{"a.go"}, rows[0].Metadata["modified"])
}

type testArchiveGitObservation struct {
	diff   func(context.Context, string) (*client.CumulativeDiffResult, error)
	status func(context.Context) (*client.GitStatusResult, error)
}

func (o *testArchiveGitObservation) GetCumulativeDiff(
	ctx context.Context, baseCommit string,
) (*client.CumulativeDiffResult, error) {
	return o.diff(ctx, baseCommit)
}

func (o *testArchiveGitObservation) GetGitStatusWithDetails(
	ctx context.Context,
) (*client.GitStatusResult, error) {
	return o.status(ctx)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffCancellationJoinsReads(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(t, repo, "task-archive-cancel", "env-archive-cancel", "session-archive-cancel")
	diffStarted := make(chan struct{})
	statusStarted := make(chan struct{})
	statusFinished := make(chan struct{})
	var diffOnce, statusOnce sync.Once
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			diffOnce.Do(func() { close(diffStarted) })
			<-ctx.Done()
			return nil, ctx.Err()
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			statusOnce.Do(func() { close(statusStarted) })
			defer close(statusFinished)
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.captureArchiveDiff(ctx, "session-archive-cancel", "base")
	}()
	waitArchiveSignals(t, diffStarted, "diff read")
	waitArchiveSignals(t, statusStarted, "status read")
	cancel()
	waitArchiveSignals(t, done, "archive capture cancellation")
	requireArchiveSignal(t, statusFinished, "joined status read")
	rows, err := repo.GetGitSnapshotsBySession(context.Background(), "session-archive-cancel", 0)
	require.NoError(t, err)
	require.Empty(t, rows)
}

// @covers AC-TASKS-INTERACTION-LATENCY-004.1 AC-TASKS-INTERACTION-LATENCY-004.2
func TestCaptureArchiveDiffKeepsSharedEnvironmentEvidenceDistinct(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSharedGitSnapshotEnvironment(
		t, repo, "task-archive-shared", "env-archive-shared",
		"session-archive-shared-a", "session-archive-shared-b",
	)
	agent := &mockAgentManager{
		pinArchiveGitObservation: true,
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			return &client.CumulativeDiffResult{
				Success: true, BaseCommit: baseCommit, HeadCommit: "head-" + sessionID,
				Files: map[string]interface{}{sessionID + ".go": map[string]interface{}{"status": "modified"}},
			}, nil
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			status := readyArchiveStatus("base-"+sessionID, "head-"+sessionID, "feature/"+sessionID)
			status.RepositoryName = "repo-" + sessionID
			return status, nil
		},
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.captureArchiveDiff(ctx, "session-archive-shared-a", "base-session-archive-shared-a")
	svc.captureArchiveDiff(ctx, "session-archive-shared-b", "base-session-archive-shared-b")

	for _, sessionID := range []string{"session-archive-shared-a", "session-archive-shared-b"} {
		rows, err := repo.GetGitSnapshotsBySession(ctx, sessionID, 0)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, sessionID, rows[0].SessionID)
		require.Equal(t, "env-archive-shared", rows[0].TaskEnvironmentID)
		require.Equal(t, "base-"+sessionID, rows[0].BaseCommit)
		require.Equal(t, "head-"+sessionID, rows[0].HeadCommit)
		require.Equal(t, "feature/"+sessionID, rows[0].Branch)
		require.Contains(t, rows[0].Files, sessionID+".go")
	}
}

func readyArchiveStatus(base, head, branch string) *client.GitStatusResult {
	return &client.GitStatusResult{
		Success: true, StatusState: "ready", FilesComplete: true, DetailState: "ready",
		BaseCommit: base, HeadCommit: head, Branch: branch,
	}
}

func waitArchiveSignals(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not start", what)
	}
}

func requireArchiveSignal(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	default:
		t.Fatalf("%s did not finish", what)
	}
}
