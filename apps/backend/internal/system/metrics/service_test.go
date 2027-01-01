package metrics

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/db"
	systemsettings "github.com/kandev/kandev/internal/system/settings"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestServiceSubscribeLifecycle(t *testing.T) {
	svc := newTestService(t)
	published := make(chan struct{}, 4)
	svc.SetBroadcaster(func(_ *ws.Message) {
		published <- struct{}{}
	})

	svc.MetricsSubscribe("client-1")
	svc.MetricsSubscribe("client-1")
	svc.mu.Lock()
	if len(svc.interested) != 1 {
		t.Fatalf("interested after duplicate subscribe=%d, want 1", len(svc.interested))
	}
	svc.mu.Unlock()
	svc.MetricsUnsubscribe("client-1")
	svc.mu.Lock()
	if len(svc.interested) != 0 {
		t.Fatalf("interested after unsubscribe=%d, want 0", len(svc.interested))
	}
	svc.mu.Unlock()

	svc.StartBackground(context.Background())
	t.Cleanup(svc.StopBackground)
	svc.mu.Lock()
	if svc.cancel == nil {
		t.Fatal("expected background sampler to run without subscribers")
	}
	svc.mu.Unlock()
	select {
	case <-published:
		t.Fatal("background sampler broadcast to zero subscribers")
	case <-time.After(100 * time.Millisecond):
	}

	svc.MetricsSubscribe("client-2")
	svc.StopBackground()
	svc.MetricsUnsubscribe("client-2")
	svc.mu.Lock()
	if svc.cancel != nil {
		t.Fatal("background sampler did not stop")
	}
	svc.mu.Unlock()
}

func TestServiceHostIntervalRaisesRateForViewedMachine(t *testing.T) {
	svc := newTestService(t)
	if got := svc.hostInterval(30 * time.Second); got != 30*time.Second {
		t.Fatalf("idle host interval = %s, want configured 30s", got)
	}
	svc.MetricsSetActive("viewer", true)
	if got := svc.hostInterval(30 * time.Second); got != resourceActiveInterval {
		t.Fatalf("viewed host interval = %s, want %s", got, resourceActiveInterval)
	}
	if got := svc.hostInterval(time.Second); got != time.Second {
		t.Fatalf("faster configured host interval = %s, want 1s", got)
	}
	svc.MetricsUnsubscribe("viewer")
	if got := svc.hostInterval(30 * time.Second); got != 30*time.Second {
		t.Fatalf("released host interval = %s, want configured 30s", got)
	}
}

func TestServiceBackgroundHostHistorySurvivesWithoutSubscribers(t *testing.T) {
	svc := newTestService(t)
	svc.StartBackground(context.Background())
	t.Cleanup(svc.StopBackground)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if history := svc.HostHistory(); len(history.Samples) > 0 {
			if history.IntervalSeconds != HistorySlotSeconds || history.Samples[0].CPU == nil {
				t.Fatalf("host history = %#v, want numeric CPU", history)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("host history was not recorded without subscribers")
}

func TestServiceCollectExecutionsUsesContainerRootDiskPath(t *testing.T) {
	svc := newTestService(t)
	client := &recordingMetricsClient{}
	svc.SetExecutionProvider(staticExecutionProvider{sources: []ExecutionSource{{
		ID:     "exec-1",
		Label:  "Executor",
		Client: client,
	}}})

	settings := DefaultSettings()
	settings.BackendDiskPath = "/mnt/backend-data"
	settings.CollectExecution = true

	sources, _ := svc.collectExecutions(context.Background(), settings)
	if len(sources) != 1 {
		t.Fatalf("sources=%d, want 1", len(sources))
	}
	if client.diskPath != "/" {
		t.Fatalf("disk path=%q, want /", client.diskPath)
	}
}

func TestServiceCollectExecutionsPreservesTimestampedPressureForSession(t *testing.T) {
	svc := newTestService(t)
	observedAt := time.Date(2026, 12, 17, 12, 30, 0, 0, time.UTC)
	pressure := &MemoryPressureEvidence{
		ObservedAt:          observedAt,
		AssessmentAvailable: true,
		Sustained:           true,
	}
	svc.SetExecutionProvider(staticExecutionProvider{sources: []ExecutionSource{{
		ID:        "exec-pressure",
		Label:     "Executor",
		SessionID: "session-pressure",
		Client: &recordingMetricsClient{
			source: &SourceSnapshot{Metrics: []MetricSample{}, MemoryPressure: pressure},
		},
	}}})

	sources, _ := svc.collectExecutions(context.Background(), DefaultSettings())
	if len(sources) != 1 {
		t.Fatalf("sources=%d, want 1", len(sources))
	}
	if sources[0].SessionID != "session-pressure" {
		t.Fatalf("session_id=%q, want session-pressure", sources[0].SessionID)
	}
	if sources[0].MemoryPressure == nil || !sources[0].MemoryPressure.Sustained ||
		!sources[0].MemoryPressure.AssessmentAvailable ||
		!sources[0].MemoryPressure.ObservedAt.Equal(observedAt) {
		t.Fatalf("pressure evidence=%+v, want the timestamped session sample", sources[0].MemoryPressure)
	}
}

func TestServicePublishCollectsExecutionMetricsOnlyWhenEnabled(t *testing.T) {
	svc := newTestService(t)
	client := &recordingMetricsClient{}
	provider := &countingExecutionProvider{sources: []ExecutionSource{{
		ID:        "exec-1",
		Label:     "Executor",
		SessionID: "session-1",
		Client:    client,
	}}}
	svc.SetExecutionProvider(provider)
	svc.mu.Lock()
	svc.interested["client-1"] = struct{}{}
	svc.mu.Unlock()

	var snapshots []Snapshot
	svc.SetBroadcaster(func(message *ws.Message) {
		var snapshot Snapshot
		if err := json.Unmarshal(message.Payload, &snapshot); err != nil {
			t.Errorf("decode metrics notification: %v", err)
			return
		}
		snapshots = append(snapshots, snapshot)
	})

	settings := DefaultSettings()
	svc.publish(context.Background(), settings, svc.currentVersion())
	if provider.calls != 0 {
		t.Fatalf("execution provider calls with collection disabled = %d, want 0", provider.calls)
	}
	if len(snapshots) != 1 || hasSessionMetricSource(snapshots[0], "session-1") {
		t.Fatalf("disabled collection snapshot = %+v, want host metrics without execution sources", snapshots)
	}

	settings.CollectExecution = true
	svc.publish(context.Background(), settings, svc.currentVersion())
	if provider.calls != 1 {
		t.Fatalf("execution provider calls with collection enabled = %d, want 1", provider.calls)
	}
	if len(snapshots) != 2 || !hasSessionMetricSource(snapshots[1], "session-1") {
		t.Fatalf("enabled collection snapshot = %+v, want session execution metrics", snapshots)
	}
}

func hasSessionMetricSource(snapshot Snapshot, sessionID string) bool {
	for _, source := range snapshot.Sources {
		if source.SessionID == sessionID {
			return true
		}
	}
	return false
}

func TestExecutionCollectionFlag(t *testing.T) {
	collector := NewCollector()
	settings := DefaultSettings()
	if got := collector.SampleWithTimestamp(context.Background(), settings).CollectExecution; got {
		t.Fatal("CollectExecution = true with default settings, want false")
	}
	settings.CollectExecution = true
	if got := collector.SampleWithTimestamp(context.Background(), settings).CollectExecution; !got {
		t.Fatal("CollectExecution = false after enabling collection, want true")
	}
}

func TestExecutionMetricsCacheIsScopedFreshAndPrivate(t *testing.T) {
	svc := newTestService(t)
	settings, err := svc.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.CollectExecution = true
	if _, err := svc.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	client := &snapshotMetricsClient{source: SourceSnapshot{
		Metrics: []MetricSample{{ID: MetricCPUPercent, Label: "CPU", Value: floatPointer(0), Available: true}},
		Machine: &MachineFacts{Architecture: "controlled-arch"},
	}}
	svc.SetExecutionProvider(staticExecutionProvider{sources: []ExecutionSource{{
		ID: "execution-1", Label: "task execution", ExecutorType: "sprites",
		TaskID: "task-1", SessionID: "session-1", Client: client,
	}}})

	svc.interested["client"] = struct{}{}
	var broadcast Snapshot
	svc.SetBroadcaster(func(message *ws.Message) {
		if err := json.Unmarshal(message.Payload, &broadcast); err != nil {
			t.Fatal(err)
		}
	})
	svc.publish(context.Background(), settings, svc.currentVersion())
	if len(broadcast.Sources) != 2 || broadcast.Sources[1].Machine != nil {
		t.Fatalf("broadcast sources = %+v, want host and execution with no machine facts", broadcast.Sources)
	}
	remote, ok := svc.GetExecutionMetrics(context.Background(), "task-1", "session-1", "execution-1")
	if !ok || remote.Source.Machine == nil || remote.Source.Machine.Architecture != "controlled-arch" {
		t.Fatalf("scoped metrics = (%+v, %v), want cached machine facts", remote, ok)
	}
	if _, ok := svc.GetExecutionMetrics(context.Background(), "task-other", "session-1", "execution-1"); ok {
		t.Fatal("returned metrics for a different task")
	}
	if _, ok := svc.GetExecutionMetrics(context.Background(), "task-1", "session-other", "execution-1"); ok {
		t.Fatal("returned metrics for a different session")
	}
	if _, ok := svc.GetExecutionMetrics(context.Background(), "task-1", "session-1", "execution-other"); ok {
		t.Fatal("returned metrics for a different execution")
	}

	key := executionMetricsKey{executionID: "execution-1", taskID: "task-1", sessionID: "session-1"}
	svc.mu.Lock()
	entry := svc.executionMetrics[key]
	entry.observed = time.Now().Add(-3 * time.Second)
	svc.executionMetrics[key] = entry
	svc.mu.Unlock()
	if _, ok := svc.GetExecutionMetrics(context.Background(), "task-1", "session-1", "execution-1"); ok {
		t.Fatal("returned an expired sample")
	}
}

func TestSaveSettingsAppliesNewIntervalWithoutWaitingForOldTimer(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	settings, err := svc.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.IntervalSeconds = 60
	settings.CollectExecution = true
	if _, err := svc.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if got := svc.BackgroundInterval(); got != time.Minute {
		t.Fatalf("cached interval = %s, want 1m", got)
	}
	published := make(chan Snapshot, 4)
	svc.SetBroadcaster(func(message *ws.Message) {
		var snapshot Snapshot
		if err := json.Unmarshal(message.Payload, &snapshot); err == nil {
			published <- snapshot
		}
	})
	svc.MetricsSubscribe("client-1")
	svc.StartBackground(ctx)
	t.Cleanup(svc.StopBackground)
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("initial background publish did not arrive")
	}

	settings.IntervalSeconds = 1
	started := time.Now()
	if _, err := svc.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	// A publish from before the change may still be queued.
	deadline := time.After(time.Second)
	for {
		select {
		case snapshot := <-published:
			if snapshot.IntervalSeconds != 1 {
				continue
			}
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("new interval took %s to apply", elapsed)
			}
			return
		case <-deadline:
			t.Fatal("no publish with the new interval after settings wake")
		}
	}
}

func TestBackgroundIntervalUpdatesOnSave(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	if got := svc.BackgroundInterval(); got != time.Second {
		t.Fatalf("initial cached interval = %s, want 1s", got)
	}
	settings, err := svc.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.IntervalSeconds = 42
	if _, err := svc.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if got := svc.BackgroundInterval(); got != 42*time.Second {
		t.Fatalf("cached interval after save = %s, want 42s", got)
	}
}

func TestDisablingExecutionCollectionPublishesImmediately(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	settings, err := svc.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.CollectExecution = true
	if _, err := svc.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	client := &snapshotMetricsClient{source: SourceSnapshot{
		Metrics: []MetricSample{{ID: MetricCPUPercent, Label: "CPU", Value: floatPointer(12), Available: true}},
	}}
	svc.SetExecutionProvider(staticExecutionProvider{sources: []ExecutionSource{{
		ID: "execution-1", TaskID: "task-1", SessionID: "session-1", Client: client,
	}}})
	messages := make(chan *ws.Message, 1)
	svc.SetBroadcaster(func(message *ws.Message) { messages <- message })
	svc.mu.Lock()
	svc.interested["client-1"] = struct{}{}
	svc.mu.Unlock()

	svc.publish(ctx, settings, svc.currentVersion())
	<-messages
	if _, ok := svc.GetExecutionMetrics(ctx, "task-1", "session-1", "execution-1"); !ok {
		t.Fatal("initial remote sample was not cached")
	}

	settings.CollectExecution = false
	if _, err := svc.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	message := <-messages
	var snapshot Snapshot
	if err := json.Unmarshal(message.Payload, &snapshot); err != nil {
		t.Fatalf("decode settings update snapshot: %v", err)
	}
	if snapshot.CollectExecution {
		t.Fatal("immediate settings snapshot still enables execution collection")
	}
	if len(snapshot.Sources) != 1 || snapshot.Sources[0].Kind != "backend" {
		t.Fatalf("immediate settings sources = %+v, want host-only snapshot", snapshot.Sources)
	}
	if _, ok := svc.GetExecutionMetrics(ctx, "task-1", "session-1", "execution-1"); ok {
		t.Fatal("execution cache remained available after collection was disabled")
	}
}

func TestDisableDuringExecutionSample(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(t)
	settings := DefaultSettings()
	settings.CollectExecution = true
	settings, err := svc.SaveSettings(ctx, settings)
	if err != nil {
		t.Fatal(err)
	}
	client := &snapshotMetricsClient{beforeReturn: func() {
		disabled := settings
		disabled.CollectExecution = false
		if _, err := svc.SaveSettings(ctx, disabled); err != nil {
			t.Fatal(err)
		}
	}}
	svc.SetExecutionProvider(staticExecutionProvider{sources: []ExecutionSource{{
		ID: "exec", TaskID: "task", SessionID: "session", Client: client,
	}}})
	svc.interested["client"] = struct{}{}
	var messages []*ws.Message
	svc.SetBroadcaster(func(m *ws.Message) { messages = append(messages, m) })
	svc.publish(ctx, settings, svc.currentVersion())
	if len(messages) != 1 || len(svc.executionMetrics) != 0 {
		t.Fatalf("got %d broadcasts and %d cached samples, want only the disabled broadcast", len(messages), len(svc.executionMetrics))
	}
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	settingsStore, err := systemsettings.NewStore(db.NewPool(conn, conn))
	if err != nil {
		t.Fatalf("new settings store: %v", err)
	}
	store := NewStore(settingsStore)
	if _, err := store.SaveSettings(context.Background(), GlobalSettings{
		Metrics:         []string{MetricCPUPercent},
		IntervalSeconds: 1,
		BackendDiskPath: "/",
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	return NewService(store, NewCollector())
}

func waitForPublish(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for metrics publish")
	}
}

type staticExecutionProvider struct {
	sources []ExecutionSource
}

type countingExecutionProvider struct {
	sources []ExecutionSource
	calls   int
}

func (p *countingExecutionProvider) MetricExecutions() []ExecutionSource {
	p.calls++
	return p.sources
}

func (p staticExecutionProvider) MetricExecutions() []ExecutionSource {
	return p.sources
}

type recordingMetricsClient struct {
	mu       sync.Mutex
	diskPath string
	source   *SourceSnapshot
}

type snapshotMetricsClient struct {
	beforeReturn func()
	source       SourceSnapshot
}

func (c *snapshotMetricsClient) SystemMetrics(context.Context, []string, string) (*SourceSnapshot, error) {
	if c.beforeReturn != nil {
		c.beforeReturn()
	}
	return &c.source, nil
}

func floatPointer(value float64) *float64 { return &value }

func (c *recordingMetricsClient) SystemMetrics(_ context.Context, _ []string, diskPath string) (*SourceSnapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.diskPath = diskPath
	if c.source != nil {
		return c.source, nil
	}
	return &SourceSnapshot{Metrics: []MetricSample{}}, nil
}
