package metrics

import (
	"context"
	"sync"
	"testing"
	"time"
)

type fakeResourceReader struct {
	mu    sync.Mutex
	reads map[string]int
}

func (f *fakeResourceReader) ReadSessionResources(_ context.Context, sessionID string) (ResourceReading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads[sessionID]++
	if sessionID == "stopped" {
		return ResourceReading{}, ErrResourceSessionNotRunning
	}
	seconds := float64(f.reads[sessionID])
	return ResourceReading{TaskID: "task", ExecutionID: "exec", Counters: &ResourceTreeCounters{
		Processes: []ResourceProcessCounters{
			{PID: 1, Birth: 1, Overhead: true, CPUSeconds: &seconds, ResidentBytes: new(uint64(400))},
			{PID: 2, Birth: 2, CPUSeconds: &seconds, ResidentBytes: new(uint64(100))},
		},
	}}, nil
}

func (f *fakeResourceReader) count(sessionID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[sessionID]
}

type delivered struct {
	clientID string
	frame    ResourceFrame
}

func newTestResourceStream() (*ResourceStream, *fakeResourceReader, chan delivered) {
	reader := &fakeResourceReader{reads: map[string]int{}}
	frames := make(chan delivered, 1024)
	stream := NewResourceStream(reader, func(clientID, _ string, frame ResourceFrame) {
		select {
		case frames <- delivered{clientID, frame}:
		default:
		}
	})
	stream.activeInterval, stream.quietInterval, stream.minimumInterval =
		5*time.Millisecond, 5*time.Millisecond, time.Millisecond
	return stream, reader, frames
}

func awaitFrame(t *testing.T, frames chan delivered, match func(delivered) bool) ResourceFrame {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case got := <-frames:
			if match(got) {
				return got.frame
			}
		case <-deadline:
			t.Fatal("no matching resource frame")
		}
	}
}

// @covers AC-PLATFORM-RESOURCES-001.3
func TestResourceStreamLeases(t *testing.T) {
	stream, reader, frames := newTestResourceStream()
	defer stream.Close()
	stream.Replace("a", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}, Detail: true})
	stream.Replace("b", ResourceDemand{Generation: 7, SessionIDs: []string{"s"}})

	rated := awaitFrame(t, frames, func(d delivered) bool {
		return d.clientID == "a" && d.frame.Totals.CPUCores != nil
	})
	if len(rated.Processes) != 2 || *rated.Totals.MemoryBytes != 500 || *rated.Workload.MemoryBytes != 100 {
		t.Fatalf("unexpected totals: %#v", rated)
	}
	summary := awaitFrame(t, frames, func(d delivered) bool { return d.clientID == "b" })
	if summary.Processes != nil || summary.Generation != 7 {
		t.Fatalf("summary viewer received detail or wrong generation: %#v", summary)
	}

	stream.Release("a")
	for len(frames) > 0 {
		<-frames
	}
	awaitFrame(t, frames, func(d delivered) bool { return d.clientID == "b" })
	stream.Release("b")
	time.Sleep(20 * time.Millisecond)
	stopped := reader.count("s")
	time.Sleep(40 * time.Millisecond)
	if got := reader.count("s"); got != stopped {
		t.Fatalf("reads continued after the last release: %d then %d", stopped, got)
	}
}

// @covers AC-PLATFORM-RESOURCES-001.2
func TestResourceStreamDemand(t *testing.T) {
	stream, reader, frames := newTestResourceStream()
	defer stream.Close()
	stream.Replace("a", ResourceDemand{Generation: 2, SessionIDs: []string{"stopped"}})
	frame := awaitFrame(t, frames, func(delivered) bool { return true })
	if frame.Available || frame.Reason != ResourceReasonNotRunning || frame.Totals.MemoryBytes != nil {
		t.Fatalf("stopped session reported a reading: %#v", frame)
	}
	stream.Replace("a", ResourceDemand{Generation: 1, SessionIDs: []string{"older"}})
	time.Sleep(20 * time.Millisecond)
	if reader.count("older") != 0 {
		t.Fatal("a stale generation replaced newer demand")
	}
}

func TestResourceTotalsBusy(t *testing.T) {
	held, cores, written := uint64(4<<30), 0.5, float64(2<<20)
	if (ResourceTotals{MemoryBytes: &held}).busy() {
		t.Fatal("held memory alone must not keep the fast rate")
	}
	if !(ResourceTotals{CPUCores: &cores}).busy() || !(ResourceTotals{WriteBytesPerSecond: &written}).busy() {
		t.Fatal("CPU and disk activity must use the fast rate")
	}
}
