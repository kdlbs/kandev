package metrics

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCollectorHostSourceCarriesObservationTime(t *testing.T) {
	clock := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	collector := NewCollector()
	collector.now = func() time.Time { return clock }

	settings := DefaultSettings()
	settings.Metrics = nil
	snapshot := collector.SampleWithTimestamp(context.Background(), settings)
	if len(snapshot.Sources) != 1 {
		t.Fatalf("sources=%d, want 1", len(snapshot.Sources))
	}
	host := snapshot.Sources[0]
	if host.Kind != "backend" || host.ObservedAt.IsZero() || !host.ObservedAt.Equal(clock) {
		t.Fatalf("host source=%+v, want backend observed at %s", host, clock)
	}
	if observed, _ := collector.sample(context.Background(), nil, ""); !observed.ObservedAt.Equal(clock) {
		t.Fatalf("sampled observation=%s, want %s", observed.ObservedAt, clock)
	}

	encoded, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"observed_at":"2026-12-30T12:00:00Z"`) {
		t.Fatalf("encoded host source=%s, want real observed_at", encoded)
	}
}
