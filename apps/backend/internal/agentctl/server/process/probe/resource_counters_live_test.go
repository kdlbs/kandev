//go:build linux || darwin || windows

package probe

import (
	"os"
	"testing"
)

func TestResourceTreeLiveCounters(t *testing.T) {
	pid := os.Getpid()
	reader := platformResourceReader()
	if reader == nil {
		t.Fatal("missing resource reader")
	}
	start, err := reader.StartTimeDatum(pid)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadResourceTree(ResourceTreeRequest{RootPID: pid})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range snapshot.Processes {
		if entry.PID == pid && entry.Birth == start && entry.ResidentBytes != nil && *entry.ResidentBytes > 0 && entry.CPUSeconds != nil {
			return
		}
	}
	t.Fatalf("no matching process counters: %+v", snapshot)
}
