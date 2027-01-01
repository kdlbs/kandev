package metrics

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

type fakeCollectionPolicy struct {
	mu       sync.Mutex
	sessions []string
}

func (p *fakeCollectionPolicy) BackgroundSessions(context.Context) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sessions...)
}

func (p *fakeCollectionPolicy) set(sessions ...string) {
	p.mu.Lock()
	p.sessions = append([]string(nil), sessions...)
	p.mu.Unlock()
}

func waitForResourceReads(t *testing.T, reader *fakeResourceReader, sessionID string, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if reader.count(sessionID) >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("reads for %s=%d, want at least %d", sessionID, reader.count(sessionID), want)
}

// @covers AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-001.3
func TestResourceStreamBackgroundAndDemandRates(t *testing.T) {
	stream, reader, frames := newTestResourceStream()
	defer stream.Close()
	stream.activeInterval = 15 * time.Millisecond
	stream.quietInterval = 120 * time.Millisecond
	stream.backgroundInterval = 120 * time.Millisecond
	stream.minimumInterval = time.Millisecond
	stream.refreshInterval = 10 * time.Millisecond
	policy := &fakeCollectionPolicy{}
	policy.set("s")
	stream.SetCollectionPolicy(policy)

	waitForResourceReads(t, reader, "s", 1)
	time.Sleep(60 * time.Millisecond)
	if got := reader.count("s"); got != 1 {
		t.Fatalf("background reads=%d after 60ms at 120ms interval, want 1", got)
	}
	if len(frames) != 0 {
		t.Fatal("background collection delivered frames without a viewer")
	}
	if _, ok := stream.SessionHistory("s"); !ok {
		t.Fatal("background collection did not record history")
	}

	stream.Replace("viewer", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}, Active: true})
	waitForResourceReads(t, reader, "s", 4)
	stream.Release("viewer")
	for len(frames) > 0 {
		<-frames
	}
	stopped := reader.count("s")
	time.Sleep(160 * time.Millisecond)
	if got := reader.count("s"); got > stopped+2 {
		t.Fatalf("reads after demand release=%d, want background rate (was %d)", got, stopped)
	}

	policy.set()
	stream.RefreshBackground(context.Background())
	time.Sleep(30 * time.Millisecond)
	before := reader.count("s")
	time.Sleep(80 * time.Millisecond)
	if got := reader.count("s"); got != before {
		t.Fatalf("reads continued after policy removed the session: %d then %d", before, got)
	}
}

// @covers AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-001.5
func TestResourceStreamCommandsOnlyForOpenDetails(t *testing.T) {
	stream, reader, frames := newTestResourceStream()
	defer stream.Close()
	stream.activeInterval = 10 * time.Millisecond
	stream.quietInterval = 20 * time.Millisecond
	stream.backgroundInterval = 20 * time.Millisecond
	stream.minimumInterval = time.Millisecond
	stream.refreshInterval = 10 * time.Millisecond
	policy := &fakeCollectionPolicy{}
	policy.set("s")
	stream.SetCollectionPolicy(policy)

	waitForResourceReads(t, reader, "s", 1)
	stream.Replace("viewer", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}, Active: true})
	frame := awaitFrame(t, frames, func(d delivered) bool {
		return d.clientID == "viewer" && d.frame.Totals.CPUCores != nil
	})
	if frame.Processes != nil {
		t.Fatalf("active summary viewer received processes: %#v", frame.Processes)
	}
	stream.Replace("viewer", ResourceDemand{Generation: 2, SessionIDs: []string{"s"}, DetailSessionIDs: []string{"s"}, Active: true})
	frame = awaitFrame(t, frames, func(d delivered) bool {
		return d.clientID == "viewer" && len(d.frame.Processes) > 0
	})
	if frame.Processes[1].Command == "" {
		t.Fatalf("detail viewer did not receive commands: %#v", frame.Processes)
	}
}

type benchmarkReader struct{}

func (benchmarkReader) ReadSessionResources(_ context.Context, _ string, _ bool) (ResourceReading, error) {
	seconds := 1.0
	return ResourceReading{TaskID: "task", ExecutionID: "exec", Counters: &ResourceTreeCounters{
		ObservedAt: resourceTestStart,
		Processes: []ResourceProcessCounters{
			{PID: 1, Birth: 1, CPUSeconds: &seconds, ResidentBytes: new(uint64(1024))},
		},
	}}, nil
}

func BenchmarkCollectionPass(b *testing.B) {
	for _, count := range []int{1, 10, 50} {
		b.Run(fmt.Sprintf("%d-sessions", count), func(b *testing.B) {
			reader := benchmarkReader{}
			deliver := func(string, string, ResourceFrame) {}
			for index := 0; index < b.N; index++ {
				recorder := NewHistoryRecorder()
				for session := 0; session < count; session++ {
					sessionID := fmt.Sprintf("session-%d", session)
					stream := &ResourceStream{
						reader:          reader,
						deliver:         deliver,
						reads:           make(chan struct{}, resourceReadConcurrency),
						demands:         make(map[string]ResourceDemand),
						loops:           make(map[string]*resourceLoop),
						history:         recorder,
						activeInterval:  resourceActiveInterval,
						quietInterval:   resourceQuietInterval,
						minimumInterval: resourceMinimumInterval,
					}
					frame, _ := stream.sample(context.Background(), sessionID, nil)
					frame.IntervalSeconds = 5
					stream.recordHistory(frame)
				}
			}
		})
	}
}
