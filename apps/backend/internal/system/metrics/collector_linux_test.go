//go:build linux

package metrics

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCollectorMemoryPressureEvidenceTracksSustainedSignals(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(filepath.Join(procRoot, "sys/kernel/random"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	collector := NewCollector()
	collector.procRoot = procRoot
	collector.cgroupRoot = cgroupRoot
	collector.now = func() time.Time { return clock }
	writePressureFile(t, filepath.Join(procRoot, "sys/kernel/random/boot_id"), "boot-a\n")

	writeSample := func(current, limit, high, psiAvg10, psiTotal, highEvents, maxEvents, oomKills uint64) {
		t.Helper()
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.current"), fmt.Sprintf("%d\n", current))
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.max"), fmt.Sprintf("%d\n", limit))
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.high"), fmt.Sprintf("%d\n", high))
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.pressure"), fmt.Sprintf("some avg10=%.2f avg60=2.00 avg300=1.00 total=%d\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n", float64(psiAvg10)/100, psiTotal))
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.events"), fmt.Sprintf("low 0\nhigh %d\nmax %d\noom 0\noom_kill %d\n", highEvents, maxEvents, oomKills))
	}
	sample := func() MemoryPressureEvidence {
		t.Helper()
		snapshot := collector.Sample(context.Background(), nil, "")
		if snapshot.MemoryPressure == nil {
			t.Fatal("memory pressure evidence is missing")
		}
		return *snapshot.MemoryPressure
	}
	advance := func() { clock = clock.Add(5 * time.Second) }

	writePressureFile(t, filepath.Join(cgroupRoot, "memory.current"), "51052544\n")
	writePressureFile(t, filepath.Join(cgroupRoot, "memory.max"), "max\n")
	writePressureFile(t, filepath.Join(cgroupRoot, "memory.high"), "max\n")
	idle := sample()
	if idle.AssessmentAvailable || idle.Sustained ||
		idle.MemoryCurrentBytes == nil || *idle.MemoryCurrentBytes != 51_052_544 ||
		idle.MemoryLimitBytes != nil || idle.MemoryHighBytes != nil ||
		idle.PSISomeAvg10Percent != nil || idle.OOMKillDelta != nil {
		t.Fatalf("recorded idle Sprite sample = %+v, want unknown pressure with 51,052,544 bytes and no finite limit", idle)
	}
	advance()

	writeSample(950, 1000, 900, 800, 100_000, 0, 0, 0)
	first := sample()
	if first.Sustained || !first.AssessmentAvailable || first.ObservedAt != clock {
		t.Fatalf("first pressure sample = %+v, want available timestamped baseline without sustained state", first)
	}
	if first.OOMKillDelta != nil {
		t.Fatalf("first OOM delta = %v, want unknown baseline", *first.OOMKillDelta)
	}
	advance()
	writeSample(950, 1000, 900, 800, 200_000, 0, 0, 0)
	if got := sample(); got.Sustained {
		t.Fatalf("pressure became sustained after two samples: %+v", got)
	}
	advance()
	writeSample(950, 1000, 900, 800, 300_000, 0, 0, 0)
	if got := sample(); !got.Sustained {
		t.Fatalf("pressure did not become sustained after three corroborated samples: %+v", got)
	}

	for i := 0; i < 2; i++ {
		advance()
		writeSample(700, 1000, 900, 0, 300_000, 0, 0, 0)
		if got := sample(); !got.Sustained {
			t.Fatalf("pressure cleared before three healthy samples: %+v", got)
		}
	}
	advance()
	writeSample(700, 1000, 900, 0, 300_000, 0, 0, 0)
	if got := sample(); got.Sustained {
		t.Fatalf("pressure stayed sustained after three healthy samples: %+v", got)
	}

	advance()
	writeSample(400, 1000, 900, 0, 300_000, 0, 0, 1)
	if got := sample(); got.Sustained || got.OOMKillDelta == nil || *got.OOMKillDelta != 1 {
		t.Fatalf("OOM counter evidence was not separate from sustained pressure: %+v", got)
	}

	for i := 0; i < 4; i++ {
		advance()
		writeSample(950, 1000, 900, 0, 300_000, 0, 0, 1)
		if got := sample(); got.Sustained {
			t.Fatalf("isolated high usage inferred pressure without corroboration: %+v", got)
		}
	}

	if err := os.Remove(filepath.Join(cgroupRoot, "memory.pressure")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		advance()
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.current"), "950\n")
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.max"), "1000\n")
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.high"), "900\n")
		writePressureFile(t, filepath.Join(cgroupRoot, "memory.events"), "low 0\nhigh 0\nmax 0\noom 0\noom_kill 1\n")
		if got := sample(); got.Sustained {
			t.Fatalf("missing PSI and unchanged reclaim counters inferred pressure: %+v", got)
		}
	}

	writePressureFile(t, filepath.Join(procRoot, "sys/kernel/random/boot_id"), "boot-b\n")
	for i := 0; i < 3; i++ {
		advance()
		writeSample(950, 1000, 900, 800, 10_000, 0, 0, 0)
		got := sample()
		if i == 0 && (got.Sustained || got.OOMKillDelta != nil) {
			t.Fatalf("boot change retained stale pressure or OOM state: %+v", got)
		}
		if i == 2 && !got.Sustained {
			t.Fatalf("new boot did not build an independent pressure sequence: %+v", got)
		}
	}

	clock = clock.Add(11 * time.Minute)
	writeSample(950, 1000, 900, 800, 20_000, 0, 0, 0)
	if got := sample(); got.Sustained {
		t.Fatalf("stale sampling interval retained sustained pressure: %+v", got)
	}
}

func writePressureFile(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		t.Fatalf("write %s: %v", filepath.Base(path), err)
	}
}
