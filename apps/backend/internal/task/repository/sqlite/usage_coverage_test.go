package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestUsageCoverage(t *testing.T) {
	repo := newUsageEventsTestRepo(t)
	assertUsageCoverageCases(t, repo, "sqlite")
}

func TestPostgresUsageCoverage(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("initialize PostgreSQL schema: %v", err)
	}
	if err := repo.CreateWorkspace(context.Background(), &models.Workspace{ID: "ws-1", Name: "Usage coverage"}); err != nil {
		t.Fatalf("create PostgreSQL workspace: %v", err)
	}
	assertUsageCoverageCases(t, repo, "postgres")
}

func assertUsageCoverageCases(t *testing.T, repo *Repository, suffix string) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 12, 22, 14, 0, 0, 0, time.UTC)

	fullTask, fullSession := "task-coverage-full-"+suffix, "session-coverage-full-"+suffix
	createCoverageScope(t, repo, fullTask, fullSession)
	seedInterruptedUsageTurn(t, repo, fullTask, fullSession, base, "turn-coverage-full-"+suffix, 0, "", "", true)
	full := newTestUsageEvent("event-coverage-full-"+suffix, fullTask, fullSession)
	full.TurnID = "turn-coverage-full-" + suffix
	mustCreateUsageEvent(t, repo, full)
	assertTaskAndSessionCoverage(t, repo, fullTask, fullSession, true)

	missingTask, missingSession := "task-coverage-missing-"+suffix, "session-coverage-missing-"+suffix
	createCoverageScope(t, repo, missingTask, missingSession)
	seedInterruptedUsageTurn(t, repo, missingTask, missingSession, base, "turn-coverage-recorded-"+suffix, 0, "", "", true)
	seedInterruptedUsageTurn(t, repo, missingTask, missingSession, base, "turn-coverage-missing-"+suffix, 2, "", "", true)
	recorded := newTestUsageEvent("event-coverage-recorded-"+suffix, missingTask, missingSession)
	recorded.TurnID = "turn-coverage-recorded-" + suffix
	mustCreateUsageEvent(t, repo, recorded)
	assertTaskAndSessionCoverage(t, repo, missingTask, missingSession, false)

	for index, reason := range []string{interruptedUsageGapReason, models.UsageGapAdmissionFailed} {
		gapTask := "task-coverage-gap-" + suffix + "-" + string(rune('a'+index))
		gapSession := "session-coverage-gap-" + suffix + "-" + string(rune('a'+index))
		createCoverageScope(t, repo, gapTask, gapSession)
		turnID := "turn-coverage-gap-" + suffix + "-" + string(rune('a'+index))
		seedInterruptedUsageTurn(t, repo, gapTask, gapSession, base, turnID, 0, "", "", true)
		gap := &models.TaskUsageEvent{
			UsageEventID: "event-coverage-gap-" + suffix + "-" + string(rune('a'+index)),
			DedupeKey:    "dedupe-coverage-gap-" + suffix + "-" + string(rune('a'+index)),
			TaskID:       gapTask,
			SessionID:    gapSession,
			TurnID:       turnID,
			OccurredAt:   base.Add(time.Minute),
			CreatedAt:    base.Add(time.Minute),
		}
		if _, err := repo.recordGapReceipt(ctx, gap, reason); err != nil {
			t.Fatalf("record %s gap: %v", reason, err)
		}
		assertTaskAndSessionCoverage(t, repo, gapTask, gapSession, false)
	}

	for index, reason := range []string{"missing_baseline", "missing_counter_endpoint", "unknown_counter_interval"} {
		gapTask := "task-coverage-unpriced-" + suffix + "-" + string(rune('a'+index))
		gapSession := "session-coverage-unpriced-" + suffix + "-" + string(rune('a'+index))
		createCoverageScope(t, repo, gapTask, gapSession)
		turnID := "turn-coverage-unpriced-" + suffix + "-" + string(rune('a'+index))
		seedInterruptedUsageTurn(t, repo, gapTask, gapSession, base, turnID, 0, "", "", true)
		gap := newTestUsageEvent("event-coverage-unpriced-"+suffix+"-"+string(rune('a'+index)), gapTask, gapSession)
		gap.TurnID = turnID
		gap.CounterMode = "cumulative"
		gap.CounterKey = "counter-coverage-unpriced-" + suffix + "-" + string(rune('a'+index))
		gap.CounterGapReason = reason
		acceptance, err := repo.AcceptTaskUsageEvent(ctx, gap)
		if err != nil || acceptance.Status != models.UsageAcceptanceGap || acceptance.Reason != reason {
			t.Fatalf("accept %s usage gap = %+v, %v", reason, acceptance, err)
		}
		assertTaskAndSessionCoverage(t, repo, gapTask, gapSession, false)
	}

	emptyTask, emptySession := "task-coverage-empty-"+suffix, "session-coverage-empty-"+suffix
	createCoverageScope(t, repo, emptyTask, emptySession)
	seedInterruptedUsageTurn(t, repo, emptyTask, emptySession, base, "turn-coverage-empty-"+suffix, 0, "", "", true)
	assertTaskAndSessionCoverage(t, repo, emptyTask, emptySession, true)
}

func createCoverageScope(t *testing.T, repo *Repository, taskID, sessionID string) {
	t.Helper()
	createUsageEventsTestTask(t, repo, taskID)
	createUsageEventsTestSession(t, repo, sessionID, taskID)
}

func assertTaskAndSessionCoverage(t *testing.T, repo *Repository, taskID, sessionID string, want bool) {
	t.Helper()
	taskTotals, err := repo.GetTaskUsageTotals(context.Background(), taskID)
	if err != nil {
		t.Fatalf("GetTaskUsageTotals(%s): %v", taskID, err)
	}
	if taskTotals.CoverageComplete != want {
		t.Errorf("task %s coverage_complete = %t, want %t", taskID, taskTotals.CoverageComplete, want)
	}
	sessionTotals, err := repo.GetSessionUsageTotals(context.Background(), sessionID)
	if err != nil {
		t.Fatalf("GetSessionUsageTotals(%s): %v", sessionID, err)
	}
	if sessionTotals.CoverageComplete != want {
		t.Errorf("session %s coverage_complete = %t, want %t", sessionID, sessionTotals.CoverageComplete, want)
	}
}
