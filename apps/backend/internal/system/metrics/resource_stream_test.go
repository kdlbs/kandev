package metrics

import (
	"context"
	"sync"
	"testing"
	"time"
)

var resourceTestStart = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

type fakeResourceReader struct {
	mu           sync.Mutex
	reads        map[string]int
	commandReads map[string]int
	// tree replaces the default counters for a read number.
	tree func(read int) *ResourceTreeCounters
}

func (f *fakeResourceReader) ReadSessionResources(_ context.Context, sessionID string, commands bool) (ResourceReading, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads[sessionID]++
	if commands {
		if f.commandReads == nil {
			f.commandReads = make(map[string]int)
		}
		f.commandReads[sessionID]++
	}
	if sessionID == "stopped" {
		return ResourceReading{}, ErrResourceSessionNotRunning
	}
	if f.tree != nil {
		return ResourceReading{ExecutionID: "exec", Counters: f.tree(f.reads[sessionID])}, nil
	}
	seconds := float64(f.reads[sessionID])
	command := ""
	if commands {
		command = "make build"
	}
	return ResourceReading{TaskID: "task", ExecutionID: "exec", Counters: &ResourceTreeCounters{
		ObservedAt: resourceTestStart.Add(time.Duration(seconds) * time.Second),
		Processes: []ResourceProcessCounters{
			{PID: 1, Birth: 1, Overhead: true, CPUSeconds: &seconds, ResidentBytes: new(uint64(400))},
			{PID: 2, Birth: 2, Command: command, CPUSeconds: &seconds, ResidentBytes: new(uint64(100))},
		},
	}}, nil
}

func (f *fakeResourceReader) count(sessionID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[sessionID]
}

func (f *fakeResourceReader) commandCount(sessionID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.commandReads[sessionID]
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
	stream.backgroundInterval = 5 * time.Millisecond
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
	stream.Replace("a", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}, DetailSessionIDs: []string{"s"}})
	stream.Replace("b", ResourceDemand{Generation: 7, SessionIDs: []string{"s"}})

	rated := awaitFrame(t, frames, func(d delivered) bool {
		return d.clientID == "a" && d.frame.Totals.CPUCores != nil
	})
	if len(rated.Processes) != 2 || *rated.Totals.MemoryBytes != 500 || *rated.Workload.MemoryBytes != 100 {
		t.Fatalf("unexpected totals: %#v", rated)
	}
	// One CPU second per process per second of the machine's own clock.
	if *rated.Totals.CPUCores != 2 || *rated.Workload.CPUCores != 1 {
		t.Fatalf("rates do not use the counters' clock: %v", *rated.Totals.CPUCores)
	}
	if rated.Processes[1].Command != "make build" {
		t.Fatalf("detail viewer has no command: %#v", rated.Processes[1])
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

// @covers AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-004.2
func TestResourceStreamSendsProcessesOnlyToDetailSubset(t *testing.T) {
	stream, reader, frames := newTestResourceStream()
	defer stream.Close()
	stream.Replace("viewer", ResourceDemand{
		Generation:       1,
		SessionIDs:       []string{"s1", "s2", "s3"},
		DetailSessionIDs: []string{"s1", "s2"},
	})
	got := map[string]ResourceFrame{}
	for len(got) < 3 {
		delivered := <-frames
		if delivered.frame.Totals.CPUCores != nil {
			got[delivered.frame.SessionID] = delivered.frame
		}
	}
	for _, sessionID := range []string{"s1", "s2"} {
		if len(got[sessionID].Processes) == 0 || got[sessionID].Processes[1].Command == "" {
			t.Fatalf("%s detail frame lacks processes: %#v", sessionID, got[sessionID])
		}
		if reader.commandCount(sessionID) == 0 {
			t.Fatalf("%s did not request commands for detail", sessionID)
		}
	}
	if len(got["s3"].Processes) != 0 || reader.commandCount("s3") != 0 {
		t.Fatalf("s3 received detail without requesting it: %#v", got["s3"])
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

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceStreamKeepsUnknownWorkloadUnknown(t *testing.T) {
	stream, reader, _ := newTestResourceStream()
	defer stream.Close()
	reader.tree = func(read int) *ResourceTreeCounters {
		counters := &ResourceTreeCounters{
			ObservedAt: resourceTestStart.Add(time.Duration(read) * time.Second),
			Processes: []ResourceProcessCounters{
				{PID: 1, Birth: 1, Overhead: true, CPUSeconds: new(float64(read)), ResidentBytes: new(uint64(4))},
			},
		}
		if read == 2 {
			counters.Processes = append(counters.Processes,
				ResourceProcessCounters{PID: 2, Birth: 2, CPUSeconds: new(float64(9)), ResidentBytes: new(uint64(6))})
		}
		return counters
	}
	_, first := stream.sample(t.Context(), "s", nil)
	started, second := stream.sample(t.Context(), "s", first)
	if started.Workload.CPUCores != nil || *started.Workload.MemoryBytes != 6 {
		t.Fatalf("a new tool's CPU use is unknown, not zero: %#v", started.Workload)
	}
	idle, _ := stream.sample(t.Context(), "s", second)
	if idle.Workload.CPUCores == nil || *idle.Workload.CPUCores != 0 {
		t.Fatalf("an agent without tools has zero workload: %#v", idle.Workload)
	}
}

func TestResourceStreamCloseWaitsForReads(t *testing.T) {
	stream, reader, _ := newTestResourceStream()
	entered, release := make(chan struct{}, 1), make(chan struct{})
	reader.tree = func(int) *ResourceTreeCounters {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return &ResourceTreeCounters{}
	}
	stream.Replace("a", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}})
	<-entered
	closed := make(chan struct{})
	go func() { stream.Close(); close(closed) }()
	select {
	case <-closed:
		t.Fatal("closed while a read was in flight")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	<-closed
	reads := reader.count("s")
	stream.Replace("a", ResourceDemand{Generation: 2, SessionIDs: []string{"s"}})
	time.Sleep(20 * time.Millisecond)
	if reader.count("s") != reads {
		t.Fatal("a closed stream started a new loop")
	}
}

// @covers AC-PLATFORM-RESOURCES-001.5, AC-PLATFORM-RESOURCES-003.3
func TestResourceStreamTakesQuickBaselineSample(t *testing.T) {
	stream, _, frames := newTestResourceStream()
	defer stream.Close()
	stream.activeInterval = 5 * time.Second
	stream.quietInterval = 5 * time.Second
	stream.backgroundInterval = 5 * time.Second
	stream.minimumInterval = time.Millisecond
	stream.firstSampleInterval = 20 * time.Millisecond

	stream.Replace("viewer", ResourceDemand{Generation: 1, SessionIDs: []string{"s"}})
	first := awaitFrame(t, frames, func(d delivered) bool { return d.frame.Available })
	if first.Totals.CPUCores != nil {
		t.Fatalf("first frame CPU = %v, want nil until a baseline exists", *first.Totals.CPUCores)
	}
	started := time.Now()
	second := awaitFrame(t, frames, func(d delivered) bool {
		return d.frame.Available && d.frame.Totals.CPUCores != nil
	})
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("baseline follow-up took %s, want about 1s or less", elapsed)
	}
	if second.Totals.CPUCores == nil || *second.Totals.CPUCores != 2 {
		t.Fatalf("second frame CPU = %v, want measured cores", second.Totals.CPUCores)
	}
}
