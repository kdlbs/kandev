package requiredstores

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/system/maintenance"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type healthLogCapture struct {
	observed *observer.ObservedLogs
	warnings chan string
	deferred chan struct{}
	recorded chan struct{}
	release  chan struct{}
	once     sync.Once
}

func (capture *healthLogCapture) releaseWarnings() {
	capture.once.Do(func() { close(capture.release) })
}

func captureHealthLogs(t *testing.T, health *Health) *healthLogCapture {
	t.Helper()
	core, observed := observer.New(zapcore.DebugLevel)
	capture := &healthLogCapture{
		observed: observed,
		warnings: make(chan string, 4),
		deferred: make(chan struct{}, 1),
		recorded: make(chan struct{}, 1),
		release:  make(chan struct{}),
	}
	core = zapcore.RegisterHooks(core, func(entry zapcore.Entry) error {
		switch entry.Message {
		case "required persistence probe failed", "required persistence probe deadline unconfirmed":
			select {
			case capture.warnings <- entry.Message:
			default:
			}
			<-capture.release
		case "required persistence probe deferred during database maintenance":
			select {
			case capture.deferred <- struct{}{}:
			default:
			}
		case "required persistence state updated":
			select {
			case capture.recorded <- struct{}{}:
			default:
			}
		}
		return nil
	})
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	health.log = log
	return capture
}

func newHealthySQLiteHealth(t *testing.T) (*sqlx.DB, *db.Pool, *Tracker, *Health) {
	t.Helper()
	conn, pool, tracker, health := newSQLiteHealthFixture(t, []Descriptor{{
		ID: "first", OwnerPackage: "owner/first", RequiredTables: []string{"first"}, Sweep: startup.StepStoresRepositories,
	}})
	if _, err := conn.Exec("CREATE TABLE first (id TEXT PRIMARY KEY)"); err != nil {
		t.Fatalf("create required table: %v", err)
	}
	if err := tracker.RecordSuccess("first"); err != nil {
		t.Fatalf("RecordSuccess: %v", err)
	}
	if err := health.Check(context.Background()); err != nil {
		t.Fatalf("initial Check: %v", err)
	}
	return conn, pool, tracker, health
}

func startHealthLoop(health *Health, interval time.Duration) (context.CancelFunc, <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go health.run(ctx, interval, done)
	return cancel, done
}

func waitForWarning(t *testing.T, capture *healthLogCapture) string {
	t.Helper()
	select {
	case warning := <-capture.warnings:
		return warning
	case <-time.After(5 * time.Second):
		t.Fatal("periodic loop did not report a probe failure")
		return ""
	}
}

func waitForRecordedProbe(t *testing.T, capture *healthLogCapture) {
	t.Helper()
	select {
	case <-capture.recorded:
	case <-time.After(5 * time.Second):
		t.Fatal("health tracker did not record the probe result")
	}
}

func stopHealthLoop(t *testing.T, cancel context.CancelFunc, done <-chan struct{}) {
	t.Helper()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("health loop did not stop after cancellation")
	}
}

func TestRuntimeHealthKeepsShortDeadlineContentionHealthy(t *testing.T) {
	conn, _, tracker, health := newHealthySQLiteHealth(t)
	capture := captureHealthLogs(t, health)
	capture.releaseWarnings()
	now := time.Unix(100, 0)
	health.clock = func() time.Time { return now }
	initialStatus, _ := tracker.Status("first")
	blocked := holdWriter(t, conn)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("short contention stopped the periodic loop")
	}
	status, _ := tracker.Status("first")
	if status.State != StateHealthy || !status.LastCheckedAt.Equal(initialStatus.LastCheckedAt) {
		t.Fatalf("short deadline was recorded: initial=%#v current=%#v", initialStatus, status)
	}
	if warning := waitForWarning(t, capture); warning != "required persistence probe deadline unconfirmed" {
		t.Fatalf("warning = %q, want unconfirmed deadline warning", warning)
	}
	fields := capture.observed.FilterMessage("required persistence probe deadline unconfirmed").All()[0].ContextMap()
	if fields["window_age"] != time.Duration(0) {
		t.Fatalf("first window age = %#v, want zero", fields["window_age"])
	}

	now = now.Add(10 * time.Second)
	if err := blocked.Rollback(); err != nil {
		t.Fatalf("release blocked connection: %v", err)
	}
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("successful probe stopped the periodic loop")
	}
	status, _ = tracker.Status("first")
	if !status.LastCheckedAt.After(initialStatus.LastCheckedAt) {
		t.Fatalf("successful probe timestamp = %s, want after %s", status.LastCheckedAt, initialStatus.LastCheckedAt)
	}
	if !health.Healthy() {
		t.Fatalf("health state after successful probe = %q, want healthy", health.State())
	}

	blocked = holdWriter(t, conn)
	now = now.Add(100 * time.Second)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("new contention window stopped the periodic loop")
	}
	if err := blocked.Rollback(); err != nil {
		t.Fatalf("release second blocked connection: %v", err)
	}
	status, _ = tracker.Status("first")
	if status.State != StateHealthy {
		t.Fatalf("new short contention inherited the old window: %#v", status)
	}
}

func TestRuntimeHealthRecordsDeadlineContentionAtWindowEndAndRecovers(t *testing.T) {
	conn, _, tracker, health := newHealthySQLiteHealth(t)
	capture := captureHealthLogs(t, health)
	capture.releaseWarnings()
	now := time.Unix(200, 0)
	health.clock = func() time.Time { return now }
	blocked := holdWriter(t, conn)

	if !health.runProbeCycle(t.Context()) {
		t.Fatal("first deadline stopped the periodic loop")
	}
	now = now.Add(contentionGraceWindow - time.Second)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("deadline within the grace window stopped the periodic loop")
	}
	status, _ := tracker.Status("first")
	if status.State != StateHealthy {
		t.Fatalf("deadline before window end changed health: %#v", status)
	}
	now = now.Add(time.Second)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("deadline at the grace window end stopped the periodic loop")
	}
	status, _ = tracker.Status("first")
	if status.State != StateUnhealthy || !strings.Contains(status.Error, "context deadline exceeded") {
		t.Fatalf("window-end deadline status = %#v, want its deadline diagnostic", status)
	}
	warnings := capture.observed.FilterLevelExact(zapcore.WarnLevel).All()
	if len(warnings) != 3 || warnings[0].Message != "required persistence probe deadline unconfirmed" ||
		warnings[1].Message != "required persistence probe deadline unconfirmed" ||
		warnings[2].Message != "required persistence probe failed" {
		t.Fatalf("warnings = %+v, want two grace warnings followed by one probe failure", warnings)
	}
	fields := warnings[2].ContextMap()
	if fields["stage"] != "writer_acquire" || fields["error_class"] != "deadline_exceeded" {
		t.Fatalf("window-end diagnostics = %#v, want writer deadline", fields)
	}
	if err := blocked.Rollback(); err != nil {
		t.Fatalf("release blocked connection: %v", err)
	}
	if !health.runProbeCycle(t.Context()) || !health.Healthy() {
		t.Fatalf("successful probe did not recover health: state=%q", health.State())
	}
}

func TestRuntimeHealthDeferralClosesContentionWindow(t *testing.T) {
	conn, pool, tracker, health := newHealthySQLiteHealth(t)
	capture := captureHealthLogs(t, health)
	capture.releaseWarnings()
	now := time.Unix(300, 0)
	health.clock = func() time.Time { return now }
	initialStatus, _ := tracker.Status("first")
	blocked := holdWriter(t, conn)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("first deadline stopped the periodic loop")
	}
	waitForWarning(t, capture)
	releaseMaintenance, ok := maintenance.ForPool(pool).TryAcquire()
	if !ok {
		t.Fatal("maintenance lease unavailable after the first deadline")
	}
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("deferred probe stopped the periodic loop")
	}
	releaseMaintenance()
	now = now.Add(contentionGraceWindow)
	if !health.runProbeCycle(t.Context()) {
		t.Fatal("deadline after deferral stopped the periodic loop")
	}
	if err := blocked.Rollback(); err != nil {
		t.Fatalf("release blocked connection: %v", err)
	}
	status, _ := tracker.Status("first")
	if status.State != StateHealthy || !status.LastCheckedAt.Equal(initialStatus.LastCheckedAt) {
		t.Fatalf("deferral did not reset the contention window: initial=%#v current=%#v", initialStatus, status)
	}
}

func TestHealthConfirmsOnlyHealthyDeadlineOnlyResults(t *testing.T) {
	conn, _, tracker, health := newSQLiteHealthFixture(t, []Descriptor{
		{ID: "first", OwnerPackage: "owner/first", RequiredTables: []string{"first"}, Sweep: startup.StepStoresRepositories},
		{ID: "second", OwnerPackage: "owner/second", RequiredTables: []string{"second"}, Sweep: startup.StepStoresRepositories},
	})
	for _, table := range []string{"first", "second"} {
		if _, err := conn.Exec("CREATE TABLE " + table + " (id TEXT PRIMARY KEY)"); err != nil {
			t.Fatalf("create %s table: %v", table, err)
		}
		if err := tracker.RecordSuccess(table); err != nil {
			t.Fatalf("RecordSuccess(%s): %v", table, err)
		}
	}
	if err := health.Check(context.Background()); err != nil {
		t.Fatalf("second store Check: %v", err)
	}
	for _, test := range []struct {
		name    string
		results []error
		want    bool
	}{
		{name: "deadline-only", results: []error{nil, context.DeadlineExceeded}, want: true},
		{name: "mixed failures", results: []error{context.DeadlineExceeded, errors.New("driver error")}},
		{name: "missing table", results: []error{nil, errors.New(`required table "missing" is missing`)}},
		{name: "canceled", results: []error{context.Canceled, nil}},
		{name: "driver error", results: []error{errors.New("driver error"), nil}},
		{name: "missing pool", results: []error{errors.New("database pool is unavailable"), nil}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := health.shouldUseContentionGrace(probeResult{storeErrors: test.results}); got != test.want {
				t.Fatalf("shouldUseContentionGrace() = %v, want %v", got, test.want)
			}
		})
	}
	if err := tracker.RecordProbe("first", errors.New("previous failure")); err != nil {
		t.Fatalf("RecordProbe(first unhealthy): %v", err)
	}
	if health.shouldUseContentionGrace(probeResult{storeErrors: []error{context.DeadlineExceeded, nil}}) {
		t.Fatal("already unhealthy stores should not use the contention grace")
	}
}

func TestRuntimeHealthRecordsBeforeMaintenanceCanStart(t *testing.T) {
	_, pool, _, health := newHealthySQLiteHealth(t)
	deferred, result, releaseProbe, err := health.probeRuntime(context.Background())
	if deferred || err != nil {
		t.Fatalf("runtime probe = deferred %v, err %v; want false, nil", deferred, err)
	}
	if releaseProbe == nil {
		t.Fatal("SQLite probe did not retain maintenance admission")
	}
	t.Cleanup(releaseProbe)

	if releaseMaintenance, ok := maintenance.ForPool(pool).TryAcquire(); ok {
		releaseMaintenance()
		t.Fatal("maintenance started before the runtime result was recorded")
	}
	if err := health.record(result); err != nil {
		t.Fatalf("record the runtime probe result: %v", err)
	}
	releaseProbe()

	releaseMaintenance, ok := maintenance.ForPool(pool).TryAcquire()
	if !ok {
		t.Fatal("maintenance could not start after the runtime result was recorded")
	}
	health.MarkUnavailable()
	releaseMaintenance()
	if health.Healthy() {
		t.Fatal("maintenance did not leave health unavailable after recording its transition")
	}
}
