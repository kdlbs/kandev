package dashboard

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/repository/sqlite"
)

func TestApplyLatestRun_ParkedClaimIsNotLive(t *testing.T) {
	summary := &AgentSummary{Status: agentSummaryStatusFinished}
	applyLatestRun(summary, &sqlite.RunSummaryRow{Status: "claimed", RequestedAt: time.Now().UTC()})
	if summary.Status == agentSummaryStatusLive {
		t.Fatal("a claim without claimed_at or a live session must not render as live")
	}
}

func TestApplyLatestRun_NewerTerminalRunReplacesOlderSessionActivity(t *testing.T) {
	started := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	summary := &AgentSummary{
		Status:      agentSummaryStatusFinished,
		LastSession: &SessionSummary{StartedAt: started},
	}
	runTime := started.Add(time.Hour)
	applyLatestRun(summary, &sqlite.RunSummaryRow{
		Status: "failed", RequestedAt: runTime,
	})
	if summary.LastSession != nil {
		t.Fatal("older session must not supply the timestamp for a newer failed run")
	}
	if summary.LastRunStatus != "failed" {
		t.Fatalf("last run status = %q, want failed", summary.LastRunStatus)
	}
}

func TestRunDurationAndTaskID(t *testing.T) {
	start := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Second)
	run := &sqlite.RunSummaryRow{
		ClaimedAt: &start, FinishedAt: &end,
		Payload: `{"task_id":"task-1"}`,
	}
	if got := runDurationSeconds(run); got != 90 {
		t.Fatalf("duration = %d, want 90", got)
	}
	if got := runTaskID(run.Payload); got != "task-1" {
		t.Fatalf("task id = %q, want task-1", got)
	}
}
