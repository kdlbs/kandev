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
	t.Cleanup(func() { unsubscribeAll(t, svc) })
	waitForPublish(t, published)

	svc.mu.Lock()
	if len(svc.interested) != 1 {
		t.Fatalf("interested=%d, want 1", len(svc.interested))
	}
	if svc.cancel == nil {
		t.Fatal("expected sampler to start on first subscriber")
	}
	svc.mu.Unlock()

	svc.MetricsSubscribe("client-1")
	svc.mu.Lock()
	if len(svc.interested) != 1 {
		t.Fatalf("interested after duplicate subscribe=%d, want 1", len(svc.interested))
	}
	svc.mu.Unlock()

	svc.MetricsSubscribe("client-2")
	svc.MetricsUnsubscribe("client-1")
	svc.mu.Lock()
	if svc.cancel == nil {
		t.Fatal("expected sampler to keep running while another subscriber remains")
	}
	svc.mu.Unlock()

	svc.MetricsUnsubscribe("client-2")
	waitForStoppedSampler(t, svc)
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

	sources := svc.collectExecutions(context.Background(), settings)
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

	sources := svc.collectExecutions(context.Background(), DefaultSettings())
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
	svc.publish(context.Background(), settings)
	if provider.calls != 0 {
		t.Fatalf("execution provider calls with collection disabled = %d, want 0", provider.calls)
	}
	if len(snapshots) != 1 || hasSessionMetricSource(snapshots[0], "session-1") {
		t.Fatalf("disabled collection snapshot = %+v, want host metrics without execution sources", snapshots)
	}

	settings.CollectExecution = true
	svc.publish(context.Background(), settings)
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

func waitForStoppedSampler(t *testing.T, svc *Service) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-deadline:
			t.Fatal("timed out waiting for sampler to stop")
		case <-ticker.C:
			svc.mu.Lock()
			interested := len(svc.interested)
			cancel := svc.cancel
			svc.mu.Unlock()
			if interested == 0 && cancel == nil {
				return
			}
		}
	}
}

func unsubscribeAll(t *testing.T, svc *Service) {
	t.Helper()
	svc.mu.Lock()
	clients := make([]string, 0, len(svc.interested))
	for client := range svc.interested {
		clients = append(clients, client)
	}
	svc.mu.Unlock()
	for _, client := range clients {
		svc.MetricsUnsubscribe(client)
	}
	waitForStoppedSampler(t, svc)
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

func (c *recordingMetricsClient) SystemMetrics(_ context.Context, _ []string, diskPath string) (*SourceSnapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.diskPath = diskPath
	if c.source != nil {
		return c.source, nil
	}
	return &SourceSnapshot{Metrics: []MetricSample{}}, nil
}
