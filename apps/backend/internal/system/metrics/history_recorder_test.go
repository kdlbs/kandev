package metrics

import (
	"testing"
	"time"
)

func historyTestRecorder(now time.Time) *HistoryRecorder {
	recorder := NewHistoryRecorder()
	recorder.now = func() time.Time { return now }
	return recorder
}

func pointer(value float64) *float64 { return &value }

func TestHistoryRecorderSlotsAndRetention(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recorder := historyTestRecorder(now)

	recorder.RecordHost(now, pointer(10), pointer(20), nil, nil, 5)
	recorder.RecordHost(now.Add(2*time.Second), pointer(5), pointer(25), nil, nil, 5)
	history := recorder.HostHistory()
	if len(history.Samples) != 1 {
		t.Fatalf("same-slot samples=%d, want 1", len(history.Samples))
	}
	if *history.Samples[0].CPU != 10 || *history.Samples[0].Memory != 25 {
		t.Fatalf("slot peak = %#v, want CPU 10 and memory 25", history.Samples[0])
	}

	slot := historySlotFor(now)
	recorder = historyTestRecorder(now)
	for old := uint32(200); old >= 1; old-- {
		at := time.Unix(int64(slot-old)*HistorySlotSeconds, 0)
		recorder.RecordHost(at, pointer(float64(old)), nil, nil, nil, 5)
	}
	recorder.RecordHost(now, pointer(1), nil, nil, nil, 5)
	history = recorder.HostHistory()
	if len(history.Samples) != HistorySlotCount {
		t.Fatalf("retained samples=%d, want %d", len(history.Samples), HistorySlotCount)
	}
	if got, want := history.Samples[0].Time, int64(slot-HistorySlotCount+1)*1000*HistorySlotSeconds; got != want {
		t.Fatalf("oldest retained=%d, want %d", got, want)
	}

	recorder.now = func() time.Time { return now.Add(HistoryRetention + time.Second) }
	recorder.Prune()
	if history := recorder.HostHistory(); len(history.Samples) != 0 {
		t.Fatalf("expired host history = %#v, want empty", history)
	}
}

func TestHistoryRecorderSessionHistoryEvictionAndBounds(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recorder := historyTestRecorder(now)
	cpu := 0.5
	memory := uint64(1024)
	read := float64(10)
	write := float64(20)
	recorder.RecordSession("session-1", "exec-1", now, ResourceTotals{
		CPUCores: &cpu, MemoryBytes: &memory, ReadBytesPerSecond: &read, WriteBytesPerSecond: &write,
	}, 5)
	history, ok := recorder.SessionHistory("session-1")
	if !ok || history.SessionID != "session-1" || history.ExecutionID != "exec-1" ||
		len(history.Samples) != 1 || *history.Samples[0].CPU != 0.5 ||
		*history.Samples[0].Memory != 1024 || *history.Samples[0].Read != 10 ||
		*history.Samples[0].Write != 20 {
		t.Fatalf("session history = %#v, %v", history, ok)
	}
	if histories := recorder.SessionHistories([]string{"session-1", "missing"}); len(histories) != 1 {
		t.Fatalf("authorized histories=%d, want 1", len(histories))
	}

	for index := 0; index < HistorySourceLimit+5; index++ {
		recorder.RecordSession(
			string(rune('a'+index%26))+string(rune('a'+index/26)),
			"exec", now, ResourceTotals{CPUCores: &cpu}, 5,
		)
	}
	if bytes := recorder.SampleBytes(); bytes > 400*1024 || bytes > MaxHistorySampleBytes() {
		t.Fatalf("sample bytes=%d, want under 400 KiB", bytes)
	}
	if _, ok := recorder.SessionHistory("session-1"); ok {
		t.Fatal("least recently used session history was not evicted")
	}
	recorder.RecordSession("deleted", "exec", now, ResourceTotals{CPUCores: &cpu}, 5)
	recorder.EvictSession("deleted")
	if _, ok := recorder.SessionHistory("deleted"); ok {
		t.Fatal("evicted session history remained")
	}
}

func TestHistoryRecorderSendsActualSamplingInterval(t *testing.T) {
	start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recorder := historyTestRecorder(start)
	for index := 0; index < 10; index++ {
		at := start.Add(time.Duration(index) * 30 * time.Second)
		recorder.now = func() time.Time { return at }
		recorder.RecordHost(at, pointer(float64(index)), nil, nil, nil, 30)
		recorder.RecordSession("session-1", "exec-1", at, ResourceTotals{CPUCores: pointer(float64(index))}, 30)
	}
	host := recorder.HostHistory()
	if host.IntervalSeconds != 30 || len(host.Samples) != 10 {
		t.Fatalf("host history interval=%v samples=%d, want 30s and 10 samples", host.IntervalSeconds, len(host.Samples))
	}
	session, ok := recorder.SessionHistory("session-1")
	if !ok || session.IntervalSeconds != 30 || len(session.Samples) != 10 {
		t.Fatalf("session history = %#v, %v; want interval 30s and 10 samples", session, ok)
	}
}

func TestHistoryRecorderReportsSpacingOfRetainedSamples(t *testing.T) {
	start := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cpu := 0.5
	recorder := historyTestRecorder(start)
	record := func(at time.Time, interval float64) {
		recorder.now = func() time.Time { return at }
		recorder.RecordSession("session-1", "exec-1", at, ResourceTotals{CPUCores: &cpu}, interval)
	}
	expect := func(want float64) {
		t.Helper()
		history, ok := recorder.SessionHistory("session-1")
		if !ok || history.IntervalSeconds != want {
			t.Fatalf("interval = %v, %v; want %v", history.IntervalSeconds, ok, want)
		}
	}

	record(start, 2)
	expect(HistorySlotSeconds)

	slow := start.Add(30 * time.Second)
	record(slow, 30)
	record(slow.Add(2*time.Second), 2)
	expect(30)

	record(slow.Add(HistoryRetention), 2)
	expect(HistorySlotSeconds)
}

func BenchmarkRecorder(b *testing.B) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recorder := historyTestRecorder(now)
	cpu := 0.4
	memory := uint64(1 << 20)
	sessions := make([]string, 100)
	for index := range sessions {
		sessions[index] = string(rune('a'+index%26)) + string(rune('a'+index/26))
	}
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		at := now.Add(time.Duration(index%HistorySlotCount) * HistorySlotSeconds * time.Second)
		for _, sessionID := range sessions {
			recorder.RecordSession(sessionID, "exec", at, ResourceTotals{
				CPUCores: &cpu, MemoryBytes: &memory,
			}, 5)
		}
	}
}
