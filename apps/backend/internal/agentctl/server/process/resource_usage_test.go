package process

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceTreeLabels(t *testing.T) {
	started := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	shell := func(group int, script string) metrics.ResourceProcessCounters {
		return metrics.ResourceProcessCounters{GroupID: group, StartedAt: started, Args: []string{"bash", "-c", script}}
	}
	processes := []metrics.ResourceProcessCounters{
		shell(10, "go test ./..."),
		{GroupID: 10, StartedAt: started.Add(time.Second), Args: []string{"compile"}},
		shell(20, "make build"),
		shell(30, "make build"),
		shell(40, "sleep 1"),
	}
	labelResourceWorkloads(processes, []streams.TurnProcessGroupMatchCandidate{
		{WorkID: "tests", Command: "go test ./...", StartedAt: started.Add(-time.Second)},
		{WorkID: "build", Command: "make build", StartedAt: started.Add(-time.Second)},
	})
	want := []string{"tests", "tests", "", "", ""}
	for i, entry := range processes {
		if entry.WorkID != want[i] {
			t.Errorf("process %d work = %q, want %q", i, entry.WorkID, want[i])
		}
	}
}
