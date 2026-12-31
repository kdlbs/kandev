package system

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"go.uber.org/zap"
)

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-004.4
func TestMaintenanceProgressEventPublishedByProvidedRegistry(t *testing.T) {
	root := t.TempDir()
	databasePath := filepath.Join(root, "custom", "named.db")
	pool := openSystemDatabasePathPool(t, databasePath)
	t.Cleanup(func() { _ = pool.Close() })
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	eventsChannel := make(chan *bus.Event, 4)
	sub, err := eventBus.Subscribe(events.SystemDatabaseMaintenanceUpdated, func(_ context.Context, event *bus.Event) error {
		eventsChannel <- event
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	t.Cleanup(func() { _ = sub.Unsubscribe() })

	cfg := &config.Config{
		HomeDir: filepath.Join(root, "home"),
		Database: config.DatabaseConfig{
			Driver: "sqlite",
			Path:   databasePath,
		},
	}
	service := Provide(cfg, log, pool, eventBus, BuildInfo{}, Wiring{})
	operation := service.Maintenance.Register("delivery_cleanup")
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	operation.Start(now)
	select {
	case event := <-eventsChannel:
		payload, ok := event.Data.(map[string]any)
		if !ok || len(payload) != 0 {
			t.Fatalf("start event payload = %#v, want empty map", event.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("missing maintenance start event")
	}
	operation.Wait()
	operation.Report(3, nil)
	operation.Finish()
	select {
	case event := <-eventsChannel:
		payload, ok := event.Data.(map[string]any)
		if !ok || len(payload) != 0 {
			t.Fatalf("finish event payload = %#v, want empty map", event.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("missing maintenance finish event")
	}
	select {
	case event := <-eventsChannel:
		t.Fatalf("unexpected extra event: %#v", event.Data)
	default:
	}
}
