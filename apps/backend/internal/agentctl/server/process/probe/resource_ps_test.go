package probe

import (
	"testing"
	"time"
)

func TestParsePSUsage(t *testing.T) {
	usage := parsePSUsage("  1  2048   0:01.50\n 42 10 1-02:03:04.00\n 7 bad 0:00.00\n 8 1 x\n")
	if len(usage) != 2 {
		t.Fatalf("parsed %d rows: %+v", len(usage), usage)
	}
	if got := usage[1]; got.residentBytes != 2048*1024 || got.cpuSeconds != 1.5 {
		t.Fatalf("pid 1: %+v", got)
	}
	if got := usage[42].cpuSeconds; got != 93784 {
		t.Fatalf("pid 42 seconds: %v", got)
	}
}

func TestPSResourceCountersSkipsReusedAndMissingProcesses(t *testing.T) {
	now := time.Now()
	entries := map[int]processInfo{
		1: {PID: 1, Name: "agent", StartTimeDatum: 10, StartTime: now.Add(-time.Minute)},
		2: {PID: 2, Name: "reused", StartTimeDatum: 20},
		3: {PID: 3, Name: "gone", StartTimeDatum: 30},
	}
	usage := map[int]psUsage{1: {residentBytes: 4096, cpuSeconds: 2}, 2: {}}
	result := psResourceCounters(entries, usage, now, func(entry processInfo) bool {
		return entry.PID != 2
	})
	if len(result) != 1 {
		t.Fatalf("result: %+v", result)
	}
	got := result[0]
	if got.Birth != 10 || got.AgeSeconds != 60 || *got.ResidentBytes != 4096 || *got.CPUSeconds != 2 {
		t.Fatalf("counters: %+v", got)
	}
	if got.ReadBytes != nil || got.WriteBytes != nil {
		t.Fatal("disk counters must stay unknown")
	}
}

func TestMissesUsage(t *testing.T) {
	entries := map[int]processInfo{1: {PID: 1}, 2: {PID: 2}}
	if missesUsage(entries, map[int]psUsage{1: {}, 2: {}, 3: {}}) {
		t.Fatal("every process is measured")
	}
	if !missesUsage(entries, map[int]psUsage{1: {}}) {
		t.Fatal("a process newer than the ps run must be noticed")
	}
}
