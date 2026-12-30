//go:build runtimeperf && (darwin || linux)

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
)

type sweepPerfCounts struct {
	sessionReads int
	turnReads    int
	decoded      int
	err          error
}

type sweepPerfFullSessions struct {
	repository.SessionRepository
	counts *sweepPerfCounts
}

func (r *sweepPerfFullSessions) ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	r.counts.sessionReads++
	sessions, err := r.SessionRepository.ListActiveTaskSessionsByTaskID(ctx, taskID)
	r.counts.decoded += len(sessions)
	r.counts.err = err
	return sessions, err
}

type sweepPerfProjection struct {
	repository.SessionRepository
	repo   *sqlite.Repository
	counts *sweepPerfCounts
}

func (r *sweepPerfProjection) ListActiveSessionMonitoring(ctx context.Context, taskID string) ([]*models.ActiveSessionMonitoring, error) {
	r.counts.sessionReads++
	sessions, err := r.repo.ListActiveSessionMonitoring(ctx, taskID)
	r.counts.err = err
	return sessions, err
}

type sweepPerfSingleTurns struct {
	repository.TurnRepository
	counts *sweepPerfCounts
}

func (r *sweepPerfSingleTurns) GetActiveTurnBySessionID(ctx context.Context, id string) (*models.Turn, error) {
	r.counts.turnReads++
	turn, err := r.TurnRepository.GetActiveTurnBySessionID(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		r.counts.err = err
	}
	return turn, err
}

type sweepPerfBatchTurns struct {
	*sweepPerfSingleTurns
	repo *sqlite.Repository
}

func (r *sweepPerfBatchTurns) ActiveTurnSessionIDs(ctx context.Context, ids []string) (map[string]bool, error) {
	r.counts.turnReads++
	result, err := r.repo.ActiveTurnSessionIDs(ctx, ids)
	if err != nil {
		r.counts.err = err
	}
	return result, err
}

type sweepPerfVariant struct {
	sessions repository.SessionRepository
	turns    repository.TurnRepository
	counts   *sweepPerfCounts
}

type sweepPerfSample struct {
	nsPerOp, cpuPerOp, bytesPerOp, allocsPerOp      float64
	sessionReadsPerOp, turnReadsPerOp, decodedPerOp float64
	calls                                           int
}

func sweepPerfCPU() (float64, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	return float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6, nil
}

func sweepPerfMeasure(t *testing.T, ctx context.Context, fixture *sweepFixture, variant sweepPerfVariant) sweepPerfSample {
	t.Helper()
	fixture.svc.sessions, fixture.svc.turns = variant.sessions, variant.turns
	fixture.svc.runActiveSessionSweep(ctx, fixture.now)
	if variant.counts.err != nil {
		t.Fatalf("warmup read: %v", variant.counts.err)
	}
	*variant.counts = sweepPerfCounts{}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpuStart, err := sweepPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	calls := 0
	for time.Since(started) < time.Second && ctx.Err() == nil {
		fixture.svc.runActiveSessionSweep(ctx, fixture.now)
		if variant.counts.err != nil {
			t.Fatalf("sweep read: %v", variant.counts.err)
		}
		calls++
	}
	elapsed := time.Since(started)
	cpuEnd, err := sweepPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if ctx.Err() != nil || elapsed > 3*time.Second || calls < 10 || variant.counts.sessionReads != calls {
		t.Fatalf("inconclusive sweep: calls=%d reads=%d elapsed=%v deadline=%v", calls, variant.counts.sessionReads, elapsed, ctx.Err())
	}
	if len(findTaskStalledEvents(fixture.eventBus)) != 0 {
		t.Fatal("idle waiting sessions produced a stalled event")
	}
	count := float64(calls)
	return sweepPerfSample{float64(elapsed.Nanoseconds()) / count, (cpuEnd - cpuStart) / count,
		float64(after.TotalAlloc-before.TotalAlloc) / count, float64(after.Mallocs-before.Mallocs) / count,
		float64(variant.counts.sessionReads) / count, float64(variant.counts.turnReads) / count,
		float64(variant.counts.decoded) / count, calls}
}

func sweepPerfFixture(t *testing.T, ctx context.Context, size int) (*sweepFixture, sweepPerfVariant, sweepPerfVariant) {
	t.Helper()
	fixture := newSweepFixture(t, 0)
	if err := fixture.rawRepo.UpdateTaskSessionState(ctx, "session-1", models.TaskSessionStateWaitingForInput, ""); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < size; i++ {
		session := &models.TaskSession{ID: fmt.Sprintf("session-%d", i+1), TaskID: "task-1",
			State:                models.TaskSessionStateWaitingForInput,
			AgentProfileSnapshot: map[string]interface{}{"payload": strings.Repeat("snapshot", 1024)}}
		if err := fixture.rawRepo.CreateTaskSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	baseCounts, candidateCounts := &sweepPerfCounts{}, &sweepPerfCounts{}
	base := sweepPerfVariant{sessions: &sweepPerfFullSessions{SessionRepository: fixture.rawRepo, counts: baseCounts},
		turns: &sweepPerfSingleTurns{TurnRepository: fixture.rawRepo, counts: baseCounts}, counts: baseCounts}
	candidateSingles := &sweepPerfSingleTurns{TurnRepository: fixture.rawRepo, counts: candidateCounts}
	candidate := sweepPerfVariant{sessions: &sweepPerfProjection{SessionRepository: fixture.rawRepo, repo: fixture.rawRepo, counts: candidateCounts},
		turns: &sweepPerfBatchTurns{sweepPerfSingleTurns: candidateSingles, repo: fixture.rawRepo}, counts: candidateCounts}
	return fixture, base, candidate
}

// TestRuntimeSpeedComparison03Sweep runs the actual sweep with real SQLite readers.
func TestRuntimeSpeedComparison03Sweep(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	for _, size := range []int{1, 100, 1000} {
		t.Run(fmt.Sprintf("sessions-%d", size), func(t *testing.T) {
			fixture, baseline, candidate := sweepPerfFixture(t, ctx, size)
			var deltas []float64
			for pair := 0; pair < 5; pair++ {
				var samples [2]sweepPerfSample
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					if variant == 0 {
						samples[0] = sweepPerfMeasure(t, ctx, fixture, baseline)
					} else {
						samples[1] = sweepPerfMeasure(t, ctx, fixture, candidate)
					}
				}
				if samples[0].decodedPerOp != float64(size) || samples[1].decodedPerOp != 0 ||
					samples[0].turnReadsPerOp != float64(size) || samples[1].turnReadsPerOp != 1 {
					t.Fatalf("unexpected read inventory: baseline=%+v candidate=%+v", samples[0], samples[1])
				}
				deltas = append(deltas, samples[1].nsPerOp/samples[0].nsPerOp-1)
				t.Logf("pair=%d baseline=%+v candidate=%+v", pair, samples[0], samples[1])
			}
			sort.Float64s(deltas)
			t.Logf("candidate elapsed median delta=%+.2f%% range=%+.2f%%..%+.2f%%; no non-inferiority verdict", 100*deltas[2], 100*deltas[0], 100*deltas[4])
		})
	}
}
