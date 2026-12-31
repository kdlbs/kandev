package taskmemory

import (
	"os"
	"path/filepath"
	"testing"
)

// @covers AC-EXECUTORS-TASK-MEMORY-001.2, AC-EXECUTORS-TASK-MEMORY-001.5
func TestAutomaticLimit(t *testing.T) {
	tests := []struct {
		name      string
		usableGiB uint64
		wantMax   uint64
		wantSwap  uint64
	}{
		{name: "four", usableGiB: 4, wantMax: 2 * GiB, wantSwap: 1 * GiB},
		{name: "sixteen", usableGiB: 16, wantMax: 12 * GiB, wantSwap: 6 * GiB},
		{name: "twenty-two", usableGiB: 22, wantMax: 16*GiB + GiB/2, wantSwap: 8*GiB + GiB/4},
		{name: "thirty-two", usableGiB: 32, wantMax: 24 * GiB, wantSwap: 12 * GiB},
		{name: "sixty-four", usableGiB: 64, wantMax: 56 * GiB, wantSwap: 28 * GiB},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := AutomaticLimits(tc.usableGiB * GiB)
			if got.MemoryMax != tc.wantMax || got.MemorySwapMax != tc.wantSwap {
				t.Fatalf("AutomaticLimits(%d GiB) = %+v, want memory=%d swap=%d",
					tc.usableGiB, got, tc.wantMax, tc.wantSwap)
			}
		})
	}

	t.Run("smaller parent cgroup limit wins", func(t *testing.T) {
		procRoot := t.TempDir()
		cgroupRoot := t.TempDir()
		writeTestFile(t, filepath.Join(procRoot, "meminfo"), "MemTotal:       67108864 kB\n")
		writeTestFile(t, filepath.Join(procRoot, "self", "cgroup"),
			"0::/user.slice/user-1000.slice/session-1.scope\n")
		writeTestFile(t, filepath.Join(
			cgroupRoot, "user.slice", "user-1000.slice", "session-1.scope", "memory.max"), "max\n")
		writeTestFile(t, filepath.Join(cgroupRoot, "user.slice", "memory.max"), "17179869184\n")

		usable, err := usableMemory(procRoot, cgroupRoot)
		if err != nil {
			t.Fatalf("usableMemory() error = %v", err)
		}
		got := AutomaticLimits(usable)
		if got.MemoryMax != 12*GiB || got.MemorySwapMax != 6*GiB {
			t.Fatalf("AutomaticLimits(%d) = %+v, want 12 GiB limit and 6 GiB swap", usable, got)
		}
	})
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
