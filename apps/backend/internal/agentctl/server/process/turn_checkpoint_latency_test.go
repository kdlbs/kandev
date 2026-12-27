package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/turnchanges"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestTurnCheckpointLatency(t *testing.T) {
	trackedFiles := 200
	largeUntrackedRuns := 1
	if os.Getenv("KANDEV_TURN_CHECKPOINT_BENCHMARK") == "1" {
		trackedFiles = 20_000
		largeUntrackedRuns = 10
	}
	operator, repoDir, tracePath := newTurnCheckpointLatencyRepo(t, trackedFiles)
	for _, fixture := range []struct {
		name  string
		runs  int
		setup func()
	}{
		{name: "clean", runs: 1, setup: func() {}},
		{name: "dirty", runs: 1, setup: func() { writeFile(t, repoDir, "tracked-000000.txt", "dirty tracked fixture\n") }},
		{name: "large_untracked", runs: largeUntrackedRuns, setup: func() { prepareLargeTurnCheckpointUntrackedFixture(t, repoDir) }},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			fixture.setup()
			beforeHead := runGit(t, repoDir, "rev-parse", "HEAD")
			beforeStatus := runGit(t, repoDir, "status", "--porcelain", "-z")
			beforeIndex := readFile(t, filepath.Join(repoDir, ".git", "index"))
			times, addCounts, revParseCounts, treeOID := runContendedTurnCheckpointSamples(t, operator, tracePath, fixture.runs)
			t.Logf("median=%s samples=%v git_add_commands_per_pair=%v git_rev_parse_commands_per_pair=%v tree=%s", medianTurnCheckpointDuration(times), times, addCounts, revParseCounts, treeOID)
			if fixture.name == "large_untracked" {
				got := runGit(t, repoDir, "show", treeOID+":large-untracked/file-0000.txt")
				want := strings.Repeat("untracked fixture payload\n", 160)
				if got != want {
					t.Errorf("large untracked checkpoint content = %q, want captured fixture", got)
				}
			}
			for index, count := range addCounts {
				if count != 4 {
					t.Errorf("matched run %d performed %d git add scans for two captures, want both worktree and renormalization scans per capture", index+1, count)
				}
			}
			for index, count := range revParseCounts {
				if count != 8 {
					t.Errorf("matched run %d performed %d git rev-parse subprocesses for two captures, want four per capture", index+1, count)
				}
			}
			if got := readFile(t, filepath.Join(repoDir, ".git", "index")); string(got) != string(beforeIndex) {
				t.Error("checkpoint capture changed the user's index")
			}
			if got := runGit(t, repoDir, "rev-parse", "HEAD"); got != beforeHead {
				t.Error("checkpoint capture changed HEAD")
			}
			if got := runGit(t, repoDir, "status", "--porcelain", "-z"); got != beforeStatus {
				t.Error("checkpoint capture changed worktree contents")
			}
		})
	}
}

func TestTurnCheckpointLatencyStageDiagnostics(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	operator := NewGitOperator(repoDir, log, nil)
	_, err = operator.CaptureTurnCheckpoint(context.Background(), turnchanges.CheckpointRequest{
		ChangeSetID: uuid.NewString(), CheckoutID: uuid.NewString(), Boundary: turnchanges.CheckpointStart,
	})
	require.NoError(t, err)
	entries := observed.FilterMessage("turn checkpoint capture timings").All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	for _, key := range []string{"lock_wait", "index_build", "git_subprocess"} {
		elapsed, ok := fields[key].(time.Duration)
		require.True(t, ok, "missing duration field %q: %#v", key, fields[key])
		require.GreaterOrEqual(t, elapsed, time.Duration(0), "negative duration field %q", key)
	}
}

func TestTurnCheckpointLatencyCancellationPreservesUserGitState(t *testing.T) {
	repoDir, cleanup := setupTestRepo(t)
	t.Cleanup(cleanup)
	operator := NewGitOperator(repoDir, newTestLogger(t), nil)
	gitDir, _, err := operator.turnCheckpointRepository(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	unlock, acquired, err := tryCreateTurnCheckpointLock(filepath.Join(gitDir, "kandev-turn-changes.capture.lock"))
	if err != nil || !acquired {
		t.Fatalf("hold checkpoint lock: acquired=%t err=%v", acquired, err)
	}
	defer unlock()
	beforeHead := runGit(t, repoDir, "rev-parse", "HEAD")
	beforeStatus := runGit(t, repoDir, "status", "--porcelain", "-z")
	beforeIndex := readFile(t, filepath.Join(gitDir, "index"))
	beforePrivateIndexes, err := filepath.Glob(filepath.Join(gitDir, "kandev-turn-changes-index-*"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, captureErr := operator.CaptureTurnCheckpoint(ctx, turnchanges.CheckpointRequest{
		ChangeSetID: uuid.NewString(), CheckoutID: uuid.NewString(), Boundary: turnchanges.CheckpointStart,
	})
	if !errors.Is(captureErr, context.DeadlineExceeded) {
		t.Fatalf("forced capture deadline returned %v", captureErr)
	}
	if got := readFile(t, filepath.Join(gitDir, "index")); string(got) != string(beforeIndex) {
		t.Fatal("cancelled capture changed the user's index")
	}
	afterPrivateIndexes, err := filepath.Glob(filepath.Join(gitDir, "kandev-turn-changes-index-*"))
	if err != nil || strings.Join(afterPrivateIndexes, "\n") != strings.Join(beforePrivateIndexes, "\n") {
		t.Fatalf("cancelled capture leaked a temporary index: before=%v after=%v err=%v", beforePrivateIndexes, afterPrivateIndexes, err)
	}
	if got := runGit(t, repoDir, "rev-parse", "HEAD"); got != beforeHead {
		t.Fatal("cancelled capture changed HEAD")
	}
	if got := runGit(t, repoDir, "status", "--porcelain", "-z"); got != beforeStatus {
		t.Fatal("cancelled capture changed worktree contents")
	}
}

func newTurnCheckpointLatencyRepo(t *testing.T, trackedFiles int) (*GitOperator, string, string) {
	t.Helper()
	repoDir := t.TempDir()
	runGit(t, repoDir, "init", "--initial-branch=main")
	runGit(t, repoDir, "config", "user.name", "Kandev Checkpoint Test")
	runGit(t, repoDir, "config", "user.email", "checkpoint-test@example.invalid")
	for index := 0; index < trackedFiles; index++ {
		writeFile(t, repoDir, fmt.Sprintf("tracked-%06d.txt", index), "tracked fixture\n")
	}
	runGit(t, repoDir, "add", "--all")
	runGit(t, repoDir, "commit", "--quiet", "-m", "checkpoint latency fixture")
	tracePath := filepath.Join(t.TempDir(), "git-trace.log")
	operator := NewGitOperator(repoDir, newTestLogger(t), nil)
	operator.environment = func() []string {
		return turnCheckpointTraceEnvironment(os.Environ(), tracePath)
	}
	return operator, repoDir, tracePath
}

func turnCheckpointTraceEnvironment(environment []string, tracePath string) []string {
	filtered := make([]string, 0, len(environment)+1)
	for _, value := range environment {
		if !strings.HasPrefix(value, "GIT_TRACE=") {
			filtered = append(filtered, value)
		}
	}
	return append(filtered, "GIT_TRACE="+tracePath)
}

func prepareLargeTurnCheckpointUntrackedFixture(t *testing.T, repoDir string) {
	t.Helper()
	writeFile(t, repoDir, "tracked-000000.txt", "tracked fixture\n")
	if err := os.MkdirAll(filepath.Join(repoDir, "large-untracked"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("untracked fixture payload\n", 160)
	for index := 0; index < 256; index++ {
		writeFile(t, repoDir, filepath.Join("large-untracked", fmt.Sprintf("file-%04d.txt", index)), content)
	}
}

func runContendedTurnCheckpointSamples(t *testing.T, operator *GitOperator, tracePath string, runs int) ([]time.Duration, []int, []int, string) {
	t.Helper()
	other := NewGitOperator(operator.workDir, newTestLogger(t), nil)
	other.environment = operator.environment
	times := make([]time.Duration, 0, runs)
	addCounts := make([]int, 0, runs)
	revParseCounts := make([]int, 0, runs)
	var treeOID string
	for index := 0; index < runs; index++ {
		if err := os.WriteFile(tracePath, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		results := make(chan turnCheckpointLatencyResult, 2)
		changeSetID := uuid.NewString()
		for worker, current := range []*GitOperator{operator, other} {
			go func(worker int, current *GitOperator) {
				<-start
				request := turnchanges.CheckpointRequest{ChangeSetID: changeSetID, CheckoutID: uuid.NewString(), Boundary: turnchanges.CheckpointStart}
				checkpoint, err := current.CaptureTurnCheckpoint(context.Background(), request)
				results <- turnCheckpointLatencyResult{checkpoint: checkpoint, err: err}
			}(worker, current)
		}
		started := time.Now()
		close(start)
		first, second := <-results, <-results
		elapsed := time.Since(started)
		if first.err != nil || second.err != nil {
			t.Fatalf("contended capture errors: first=%v second=%v", first.err, second.err)
		}
		if first.checkpoint.TreeOID != second.checkpoint.TreeOID {
			t.Fatalf("contended capture trees differ: %s != %s", first.checkpoint.TreeOID, second.checkpoint.TreeOID)
		}
		if treeOID == "" {
			treeOID = first.checkpoint.TreeOID
		} else if treeOID != first.checkpoint.TreeOID {
			t.Fatalf("matched run changed captured tree: %s != %s", first.checkpoint.TreeOID, treeOID)
		}
		trace, err := os.ReadFile(tracePath)
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, elapsed)
		addCounts = append(addCounts, turnCheckpointTraceCommandCount(trace, "add"))
		revParseCounts = append(revParseCounts, turnCheckpointTraceCommandCount(trace, "rev-parse"))
	}
	return times, addCounts, revParseCounts, treeOID
}

type turnCheckpointLatencyResult struct {
	checkpoint turnchanges.CheckpointResult
	err        error
}

func turnCheckpointTraceCommandCount(trace []byte, command string) int {
	count := 0
	for _, line := range strings.Split(string(trace), "\n") {
		if strings.Contains(line, "built-in: git ") && strings.Contains(line, " "+command+" ") {
			count++
		}
	}
	return count
}

func medianTurnCheckpointDuration(samples []time.Duration) time.Duration {
	ordered := append([]time.Duration(nil), samples...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	if len(ordered)%2 == 1 {
		return ordered[len(ordered)/2]
	}
	return (ordered[len(ordered)/2-1] + ordered[len(ordered)/2]) / 2
}
