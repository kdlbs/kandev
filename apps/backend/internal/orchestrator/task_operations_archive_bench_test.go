package orchestrator

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	client "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
)

// BenchmarkTaskArchiveCapture compares one session with two sessions sharing
// an environment and distinct bases. Diff and status reads use equal fixed
// delays so the benchmark measures overlap rather than Git variance.
func BenchmarkTaskArchiveCapture(b *testing.B) {
	for _, scenario := range []struct {
		name     string
		sessions []string
		serial   bool
	}{
		{
			name:     "one_session",
			sessions: []string{"session-archive-bench-a"},
		},
		{
			name:     "two_sessions_shared_environment",
			sessions: []string{"session-archive-bench-a", "session-archive-bench-b"},
		},
		{
			name:     "serial_two_sessions_shared_environment",
			sessions: []string{"session-archive-bench-a", "session-archive-bench-b"},
			serial:   true,
		},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			runTaskArchiveCaptureBenchmark(b, scenario.sessions, scenario.serial)
		})
	}
}

type benchmarkArchiveGitObservation struct {
	manager   *mockAgentManager
	sessionID string
	serial    bool
	mu        sync.Mutex
}

func (o *benchmarkArchiveGitObservation) GetCumulativeDiff(
	ctx context.Context, baseCommit string,
) (*client.CumulativeDiffResult, error) {
	if o.serial {
		o.mu.Lock()
		defer o.mu.Unlock()
	}
	return o.manager.getCumulativeDiffFunc(ctx, o.sessionID, baseCommit)
}

func (o *benchmarkArchiveGitObservation) GetGitStatusWithDetails(
	ctx context.Context,
) (*client.GitStatusResult, error) {
	if o.serial {
		o.mu.Lock()
		defer o.mu.Unlock()
	}
	return o.manager.getGitStatusFreshFunc(ctx, o.sessionID)
}

func runTaskArchiveCaptureBenchmark(b *testing.B, sessions []string, serial bool) {
	b.Helper()
	repo := setupTestRepo(b)
	taskID := "task-archive-bench"
	environmentID := "env-archive-bench"
	seedSharedGitSnapshotEnvironment(b, repo, taskID, environmentID, sessions...)
	delay := 2 * time.Millisecond
	var diffReads, statusReads atomic.Int64
	bases := make(map[string]string, len(sessions))
	heads := make(map[string]string, len(sessions))
	for index, sessionID := range sessions {
		bases[sessionID] = fmt.Sprintf("base-%d", index)
		heads[sessionID] = fmt.Sprintf("head-%d", index)
	}
	agent := &mockAgentManager{
		getCumulativeDiffFunc: func(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
			diffReads.Add(1)
			time.Sleep(delay)
			return &client.CumulativeDiffResult{
				Success: true, BaseCommit: baseCommit, HeadCommit: heads[sessionID], TotalCommits: 1,
				Files: map[string]interface{}{"main.go": map[string]interface{}{"status": "modified"}},
			}, nil
		},
		getGitStatusFreshFunc: func(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
			statusReads.Add(1)
			time.Sleep(delay)
			return readyArchiveStatus(bases[sessionID], heads[sessionID], "feature/archive"), nil
		},
	}
	agent.pinArchiveGitObservationFunc = func(sessionID, _ string) (ArchiveGitObservation, func(), bool) {
		return &benchmarkArchiveGitObservation{manager: agent, sessionID: sessionID, serial: serial}, func() {}, true
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	ctx := context.Background()
	b.ResetTimer()
	for iteration := 0; iteration < b.N; iteration++ {
		for _, sessionID := range sessions {
			svc.captureArchiveDiff(ctx, sessionID, bases[sessionID])
		}
	}
	b.StopTimer()
	perOp := float64(b.N)
	b.ReportMetric(float64(diffReads.Load())/perOp, "diff-reads/op")
	b.ReportMetric(float64(statusReads.Load())/perOp, "status-reads/op")
	b.ReportMetric(float64(len(sessions))*2, "git-reads/op")
	b.ReportMetric(delay.Seconds()*1000*float64(len(sessions))*2, "serial-equivalent-ms/op")
	b.ReportMetric(delay.Seconds()*1000*float64(len(sessions)), "overlap-equivalent-ms/op")
}
