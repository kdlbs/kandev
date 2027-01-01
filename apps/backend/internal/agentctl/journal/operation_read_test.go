package journal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type operationScanContext struct {
	context.Context
	checks   int
	cancelAt int
}

func (c *operationScanContext) Err() error {
	c.checks++
	if c.checks >= c.cancelAt {
		return context.Canceled
	}
	return nil
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.5
func TestRetainedScanCancellation(t *testing.T) {
	j, err := Open(Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	event := operationScheduledEvent(t, "stream", "opencode-scheduled:aut:1", "turn_started", nil)
	if _, err := j.AppendBatch(context.Background(), []Event{event, event, event}); err != nil {
		t.Fatal(err)
	}
	ctx := &operationScanContext{Context: context.Background(), cancelAt: 3}
	events, err := j.OperationEvents(ctx, "stream", event.OperationID)
	if !errors.Is(err, context.Canceled) || len(events) != 0 {
		t.Fatalf("cancelled scan returned %d events, error %v", len(events), err)
	}
}

// @covers AC-PLATFORM-BACKLOG-RESUME-001.6
func TestBacklogColdOpen(t *testing.T) {
	if os.Getenv("KANDEV_TEST_LARGE_BACKLOG") != "1" {
		t.Skip("large journal fixture is opt-in")
	}
	cfg := Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")}
	j, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	appendOperationBacklog(t, j, 138)
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		before := time.Now()
		reopened, err := Open(cfg)
		elapsed := time.Since(before)
		if err != nil {
			t.Fatal(err)
		}
		if err := reopened.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("cold journal open %d: %s", i+1, elapsed)
	}
}

func appendOperationBacklog(t *testing.T, j *Journal, batchCount int) {
	t.Helper()
	event := operationScheduledEvent(t, "stream", "opencode-scheduled:aut:1", "message_chunk", map[string]any{
		"text": strings.Repeat("x", 52_000),
	})
	batch := make([]Event, 60)
	for i := 0; i < batchCount; i++ {
		for k := range batch {
			batch[k] = event
		}
		if _, err := j.AppendBatch(context.Background(), batch); err != nil {
			t.Fatal(err)
		}
	}
}

type gatedOperationRead struct {
	context.Context
	entered chan struct{}
	checks  int
}

func (c *gatedOperationRead) Err() error {
	c.checks++
	if c.checks == 3 {
		close(c.entered)
		<-c.Done()
	}
	return c.Context.Err()
}

func TestCloseAfterCancelledScans(t *testing.T) {
	j, err := Open(Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	appendOperationBacklog(t, j, 1)
	reader, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &gatedOperationRead{Context: reader, entered: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := j.OperationEvents(ctx, "stream", "opencode-scheduled:aut:1")
		result <- err
	}()
	select {
	case <-ctx.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("event scan did not enter the read transaction")
	}
	closed := make(chan error, 1)
	go func() { closed <- j.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("close completed during a live reader: %v", err)
	default:
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("read returned %v", err)
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled scan retained its journal lock")
	}
}
