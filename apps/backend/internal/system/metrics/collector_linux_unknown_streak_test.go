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

type linuxPressureFixture struct {
	collector  *Collector
	procRoot   string
	cgroupRoot string
	clock      time.Time
}

func newLinuxPressureFixture(t *testing.T) *linuxPressureFixture {
	t.Helper()
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	cgroupRoot := filepath.Join(root, "cgroup")
	if err := os.MkdirAll(filepath.Join(procRoot, "sys/kernel/random"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cgroupRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := &linuxPressureFixture{procRoot: procRoot, cgroupRoot: cgroupRoot}
	fixture.clock = time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	collector := NewCollector()
	collector.procRoot = procRoot
	collector.cgroupRoot = cgroupRoot
	collector.now = func() time.Time { return fixture.clock }
	writePressureFile(t, filepath.Join(procRoot, "sys/kernel/random/boot_id"), "boot-review\n")
	fixture.collector = collector
	return fixture
}

func (f *linuxPressureFixture) sample(t *testing.T) MemoryPressureEvidence {
	t.Helper()
	snapshot := f.collector.Sample(context.Background(), nil, "")
	if snapshot.MemoryPressure == nil {
		t.Fatal("memory pressure evidence is missing")
	}
	f.clock = f.clock.Add(5 * time.Second)
	return *snapshot.MemoryPressure
}

func (f *linuxPressureFixture) high(t *testing.T, psiTotal uint64) {
	t.Helper()
	f.writeFinite(t, 950, 1000, 900, 800, psiTotal)
}

func (f *linuxPressureFixture) healthy(t *testing.T, psiTotal uint64) {
	t.Helper()
	f.writeFinite(t, 700, 1000, 900, 0, psiTotal)
}

func (f *linuxPressureFixture) writeFinite(t *testing.T, current, limit, high, psiAvg10, psiTotal uint64) {
	t.Helper()
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.current"), fmt.Sprintf("%d\n", current))
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.max"), fmt.Sprintf("%d\n", limit))
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.high"), fmt.Sprintf("%d\n", high))
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.pressure"), fmt.Sprintf("some avg10=%.2f avg60=2.00 avg300=1.00 total=%d\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n", float64(psiAvg10)/100, psiTotal))
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.events"), "low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\n")
}

func (f *linuxPressureFixture) unavailable(t *testing.T) {
	t.Helper()
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.current"), "950\n")
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.max"), "max\n")
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.high"), "max\n")
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.pressure"), "some avg10=8.00 avg60=2.00 avg300=1.00 total=900000\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	writePressureFile(t, filepath.Join(f.cgroupRoot, "memory.events"), "low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\n")
}

func TestMemoryPressureUnavailableSamplesBreakHighStreak(t *testing.T) {
	f := newLinuxPressureFixture(t)
	for i := 1; i <= 2; i++ {
		f.high(t, uint64(i*100000))
		if got := f.sample(t); got.Sustained {
			t.Fatalf("pressure became sustained after %d highs", i)
		}
	}
	for i := 0; i < 30; i++ {
		f.unavailable(t)
		if got := f.sample(t); got.AssessmentAvailable || got.Sustained {
			t.Fatalf("unknown sample %d = %+v, want unavailable and not sustained", i, got)
		}
	}
	f.high(t, 400000)
	if got := f.sample(t); got.Sustained {
		t.Fatalf("one high after 30 unknown samples completed an earlier streak: %+v", got)
	}
}

func TestMemoryPressureUnavailableSamplesBreakHealthyStreak(t *testing.T) {
	f := newLinuxPressureFixture(t)
	var sustained MemoryPressureEvidence
	for i := 1; i <= 3; i++ {
		f.high(t, uint64(i*100000))
		got := f.sample(t)
		if i < 3 && got.Sustained {
			t.Fatalf("pressure became sustained after %d highs", i)
		}
		sustained = got
	}
	if !sustained.Sustained {
		t.Fatalf("three corroborated highs did not become sustained: %+v", sustained)
	}
	for i := 1; i <= 2; i++ {
		f.healthy(t, 300000)
		if got := f.sample(t); !got.Sustained {
			t.Fatalf("pressure cleared after only %d healthy samples", i)
		}
	}
	for i := 0; i < 30; i++ {
		f.unavailable(t)
		if got := f.sample(t); got.AssessmentAvailable || !got.Sustained {
			t.Fatalf("unknown sample %d = %+v, want unknown while retaining measured pressure", i, got)
		}
	}
	for i := 1; i <= 2; i++ {
		f.healthy(t, 300000)
		if got := f.sample(t); !got.Sustained {
			t.Fatalf("unknown samples counted toward recovery after %d healthy samples: %+v", i, got)
		}
	}
	f.healthy(t, 300000)
	if got := f.sample(t); got.Sustained {
		t.Fatalf("three new consecutive healthy samples did not clear pressure: %+v", got)
	}
}
