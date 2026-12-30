//go:build runtimeperf && (darwin || linux)

package sleepinhibition

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
)

type sleepPerfReader struct {
	repo    *sqlite.Repository
	full    bool
	calls   int
	decoded int
	err     error
}

func (r *sleepPerfReader) HasWorkingTaskSession(ctx context.Context) (bool, error) {
	r.calls++
	if !r.full {
		working, err := r.repo.HasWorkingTaskSession(ctx)
		r.err = err
		return working, err
	}
	sessions, err := r.repo.ListActiveTaskSessions(ctx)
	r.err = err
	r.decoded += len(sessions)
	if err != nil {
		return false, err
	}
	for _, session := range sessions {
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			return true, nil
		}
	}
	return false, nil
}

type sleepPerfSample struct {
	nsPerOp      float64
	cpuPerOp     float64
	bytesPerOp   float64
	allocsPerOp  float64
	decodedPerOp float64
	calls        int
}

func sleepPerfCPU() (float64, error) {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		return 0, err
	}
	return float64(usage.Utime.Sec+usage.Stime.Sec) + float64(usage.Utime.Usec+usage.Stime.Usec)/1e6, nil
}

func sleepPerfMeasure(t *testing.T, ctx context.Context, service *Service, reader *sleepPerfReader) sleepPerfSample {
	t.Helper()
	service.reconcile(ctx)
	if reader.err != nil {
		t.Fatalf("warmup read: %v", reader.err)
	}
	reader.calls, reader.decoded = 0, 0
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	cpuStart, err := sleepPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	for time.Since(started) < time.Second && ctx.Err() == nil {
		service.reconcile(ctx)
		if reader.err != nil {
			t.Fatalf("reconcile read: %v", reader.err)
		}
	}
	elapsed := time.Since(started)
	cpuEnd, err := sleepPerfCPU()
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	if ctx.Err() != nil || elapsed > 3*time.Second || reader.calls < 10 {
		t.Fatalf("inconclusive measurement: calls=%d elapsed=%v deadline=%v", reader.calls, elapsed, ctx.Err())
	}
	response, err := service.Get(ctx)
	if err != nil || !response.Status.Active {
		t.Fatalf("lease changed during measurement: response=%+v err=%v", response, err)
	}
	count := float64(reader.calls)
	return sleepPerfSample{float64(elapsed.Nanoseconds()) / count, (cpuEnd - cpuStart) / count,
		float64(after.TotalAlloc-before.TotalAlloc) / count, float64(after.Mallocs-before.Mallocs) / count,
		float64(reader.decoded) / count, reader.calls}
}

func sleepPerfFixture(t *testing.T, ctx context.Context, count int) (*Service, *sleepPerfReader, *Service, *sleepPerfReader) {
	t.Helper()
	connection, err := db.OpenSQLite(filepath.Join(t.TempDir(), "sleep-perf.db"))
	if err != nil {
		t.Fatal(err)
	}
	database := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	repo, err := sqlite.NewWithDB(database, database, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTask(ctx, &models.Task{ID: "task", Title: "task"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		state := models.TaskSessionStateWaitingForInput
		if i == 0 {
			state = models.TaskSessionStateRunning
		}
		session := &models.TaskSession{ID: fmt.Sprintf("session-%d", i), TaskID: "task", State: state,
			AgentProfileSnapshot: map[string]interface{}{"payload": strings.Repeat("snapshot", 1024)}}
		if err := repo.CreateTaskSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	makeService := func(full bool) (*Service, *sleepPerfReader) {
		reader := &sleepPerfReader{repo: repo, full: full}
		store := NewStore(&memoryRawStore{})
		if err := store.Save(ctx, Settings{Enabled: true}); err != nil {
			t.Fatal(err)
		}
		inhibitor := &fakeInhibitor{platform: PlatformLinux, supported: true}
		service := NewService(store, reader, inhibitor, nil, nil)
		t.Cleanup(service.Stop)
		return service, reader
	}
	baseline, baselineReader := makeService(true)
	candidate, candidateReader := makeService(false)
	return baseline, baselineReader, candidate, candidateReader
}

// TestRuntimeSpeedComparison02 measures the real sleep consumer, not just its SQL query.
func TestRuntimeSpeedComparison02(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	for _, size := range []int{1, 100, 1000} {
		t.Run(fmt.Sprintf("sessions-%d", size), func(t *testing.T) {
			baseline, baselineReader, candidate, candidateReader := sleepPerfFixture(t, ctx, size)
			var deltas []float64
			for pair := 0; pair < 5; pair++ {
				var samples [2]sleepPerfSample
				for step := 0; step < 2; step++ {
					variant := step
					if pair%2 == 1 {
						variant = 1 - step
					}
					if variant == 0 {
						samples[0] = sleepPerfMeasure(t, ctx, baseline, baselineReader)
					} else {
						samples[1] = sleepPerfMeasure(t, ctx, candidate, candidateReader)
					}
				}
				if samples[0].decodedPerOp != float64(size) || samples[1].decodedPerOp != 0 {
					t.Fatalf("unexpected decoded session counts: baseline=%g candidate=%g", samples[0].decodedPerOp, samples[1].decodedPerOp)
				}
				deltas = append(deltas, samples[1].nsPerOp/samples[0].nsPerOp-1)
				t.Logf("pair=%d baseline=%+v candidate=%+v", pair, samples[0], samples[1])
			}
			sort.Float64s(deltas)
			t.Logf("candidate elapsed median delta=%+.2f%% range=%+.2f%%..%+.2f%%; no non-inferiority verdict", 100*deltas[2], 100*deltas[0], 100*deltas[4])
		})
	}
}
