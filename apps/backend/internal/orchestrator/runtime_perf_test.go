//go:build runtimeperf && (darwin || linux)

package orchestrator

import (
	"context"
	"fmt"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type watchPerfStore struct {
	repoStore
	fullReads, narrowReads, repositoryReads int
	err                                     error
}

func (r *watchPerfStore) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	r.fullReads++
	session, err := r.repoStore.GetTaskSession(ctx, id)
	r.err = err
	return session, err
}

func (r *watchPerfStore) ListSessionWatchWorktrees(ctx context.Context, id string) ([]models.SessionWatchWorktree, error) {
	r.narrowReads++
	worktrees, err := r.repoStore.ListSessionWatchWorktrees(ctx, id)
	r.err = err
	return worktrees, err
}

func (r *watchPerfStore) GetRepository(ctx context.Context, id string) (*models.Repository, error) {
	r.repositoryReads++
	repo, err := r.repoStore.GetRepository(ctx, id)
	if err != nil {
		r.err = err
	}
	return repo, err
}

// The legacy single-branch caller hydrated the same session twice. This adapter
// models those reads for the fixed distinct-repository fixture; it is not a
// source-build comparison of the old implementation.
type watchPerfLegacy struct{ *watchPerfStore }

func (r *watchPerfLegacy) ListSessionWatchWorktrees(ctx context.Context, id string) ([]models.SessionWatchWorktree, error) {
	if _, err := r.GetTaskSession(ctx, id); err != nil {
		return nil, err
	}
	session, err := r.GetTaskSession(ctx, id)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, fmt.Errorf("legacy fixture returned no session")
	}
	worktrees := make([]models.SessionWatchWorktree, 0, len(session.Worktrees))
	seen := make(map[string]bool)
	for _, worktree := range session.Worktrees {
		if seen[worktree.RepositoryID] {
			return nil, fmt.Errorf("legacy fixture unexpectedly has multiple branches per repository")
		}
		seen[worktree.RepositoryID] = true
		worktrees = append(worktrees, models.SessionWatchWorktree{RepositoryID: worktree.RepositoryID, WorktreeBranch: worktree.WorktreeBranch})
	}
	return worktrees, nil
}

type watchPerfSample struct {
	nsPerOp, cpuPerOp, bytesPerOp, allocsPerOp             float64
	fullReadsPerOp, narrowReadsPerOp, repositoryReadsPerOp float64
	calls                                                  int
}

func watchPerfCPU() (float64, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	return float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6, nil
}

func watchPerfMeasure(t *testing.T, ctx context.Context, svc *Service, store *watchPerfStore, target repoStore, ids []string, want []sessionWatchTarget) watchPerfSample {
	t.Helper()
	svc.repo = target
	if got := svc.resolveSessionWatchTargets(ctx, "t1", ids[0], ""); !reflect.DeepEqual(got, want) || store.err != nil {
		t.Fatalf("watch target mismatch: got=%v want=%v err=%v", got, want, store.err)
	}
	if got := svc.resolveSessionWatchTargets(ctx, "t1", ids[len(ids)-1], ""); !reflect.DeepEqual(got, want) || store.err != nil {
		t.Fatalf("last watch target mismatch: got=%v want=%v err=%v", got, want, store.err)
	}
	store.fullReads, store.narrowReads, store.repositoryReads = 0, 0, 0
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpuStart, err := watchPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	calls := 0
	for time.Since(started) < time.Second && ctx.Err() == nil {
		got := svc.resolveSessionWatchTargets(ctx, "t1", ids[calls%len(ids)], "")
		if len(got) != len(want) || store.err != nil {
			t.Fatalf("watch resolution failed: targets=%d err=%v", len(got), store.err)
		}
		calls++
	}
	elapsed := time.Since(started)
	cpuEnd, err := watchPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if ctx.Err() != nil || elapsed > 3*time.Second || calls < 10 {
		t.Fatalf("inconclusive watch measurement: calls=%d elapsed=%v deadline=%v", calls, elapsed, ctx.Err())
	}
	count := float64(calls)
	return watchPerfSample{float64(elapsed.Nanoseconds()) / count, (cpuEnd - cpuStart) / count,
		float64(after.TotalAlloc-before.TotalAlloc) / count, float64(after.Mallocs-before.Mallocs) / count,
		float64(store.fullReads) / count, float64(store.narrowReads) / count, float64(store.repositoryReads) / count, calls}
}

func watchPerfFixture(t *testing.T, ctx context.Context, size int) (*Service, []string, *watchPerfStore, *watchPerfStore, []sessionWatchTarget) {
	t.Helper()
	svc := checkoutPushService(t)
	store := svc.repo.(repoStore)
	ids := []string{"s1"}
	for i := 1; i < size; i++ {
		id := fmt.Sprintf("watch-perf-%d", i)
		session := &models.TaskSession{ID: id, TaskID: "t1", State: models.TaskSessionStateRunning,
			TaskEnvironmentID: "env", AgentProfileSnapshot: map[string]interface{}{"payload": strings.Repeat("snapshot", 1024)}}
		if err := store.CreateTaskSession(ctx, session); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	candidate := &watchPerfStore{repoStore: store}
	legacy := &watchPerfStore{repoStore: store}
	want := svc.resolveSessionWatchTargets(ctx, "t1", ids[0], "")
	if len(want) != 2 {
		t.Fatalf("unexpected fixture targets: %v", want)
	}
	return svc, ids, legacy, candidate, want
}

// TestRuntimeSpeedComparison03Watch compares the real resolver with modeled legacy reads.
func TestRuntimeSpeedComparison03Watch(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	for _, size := range []int{1, 100, 1000} {
		t.Run(fmt.Sprintf("sessions-%d", size), func(t *testing.T) {
			svc, ids, legacy, candidate, want := watchPerfFixture(t, ctx, size)
			var deltas []float64
			for pair := 0; pair < 5; pair++ {
				var samples [2]watchPerfSample
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					if variant == 0 {
						samples[0] = watchPerfMeasure(t, ctx, svc, legacy, &watchPerfLegacy{legacy}, ids, want)
					} else {
						samples[1] = watchPerfMeasure(t, ctx, svc, candidate, candidate, ids, want)
					}
				}
				if samples[0].fullReadsPerOp != 2 || samples[1].fullReadsPerOp != 0 || samples[1].narrowReadsPerOp != 1 {
					t.Fatalf("unexpected session read inventory: baseline=%+v candidate=%+v", samples[0], samples[1])
				}
				deltas = append(deltas, samples[1].nsPerOp/samples[0].nsPerOp-1)
				t.Logf("pair=%d baseline=%+v candidate=%+v", pair, samples[0], samples[1])
			}
			sort.Float64s(deltas)
			t.Logf("modeled legacy elapsed median delta=%+.2f%% range=%+.2f%%..%+.2f%%; no source-build or non-inferiority verdict", 100*deltas[2], 100*deltas[0], 100*deltas[4])
		})
	}
}
