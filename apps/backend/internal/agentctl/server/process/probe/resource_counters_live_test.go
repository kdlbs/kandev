//go:build linux || darwin

package probe

import (
	"os"
	"testing"
)

func TestResourceTreeLiveCounters(t *testing.T) {
	pid := os.Getpid()
	start, err := platformResourceReader().StartTimeDatum(pid)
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
