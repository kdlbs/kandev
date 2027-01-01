package sqlite

import (
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestAgentSubscriptionThreeWayAdmissionRace(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	assertAgentSubscriptionThreeWayAdmissionRace(t, repo)
}

func assertAgentSubscriptionThreeWayAdmissionRace(t *testing.T, repo *Repository) {
	t.Helper()
	for _, name := range []string{"race-a", "race-b", "race-c"} {
		createAgentSubscriptionTaskSession(t, repo, "task-"+name, "session-"+name)
	}
	names := []string{"race-a", "race-b", "race-c"}
	start := make(chan struct{})
	results := make(chan error, len(names))
	for i, name := range names {
		next := names[(i+1)%len(names)]
		candidate := subscriptionBetween("task-"+name, "session-"+name, "task-"+next, "session-"+next, "failed")
		candidate.Mode = models.AgentSubscriptionModeWait
		go func() { <-start; _, _, err := repo.AdmitAgentSubscription(t.Context(), candidate, 20); results <- err }()
	}
	close(start)
	accepted, rejected := 0, 0
	for range names {
		err := <-results
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle):
			rejected++
		default:
			t.Fatalf("admission: %v", err)
		}
	}
	if accepted != 2 || rejected != 1 {
		t.Fatalf("accepted=%d rejected=%d", accepted, rejected)
	}
	var count int
	if err := repo.db.GetContext(t.Context(), &count, repo.db.Rebind(`SELECT COUNT(*) FROM agent_subscriptions WHERE subscriber_session_id IN (?, ?, ?) AND status = 'active' AND mode = 'wait'`), "session-race-a", "session-race-b", "session-race-c"); err != nil || count != 2 {
		t.Fatalf("committed waits=%d err=%v", count, err)
	}
	for _, name := range []string{"update-a", "update-b"} {
		createAgentSubscriptionTaskSession(t, repo, "task-"+name, "session-"+name)
	}
	left := subscriptionBetween("task-update-a", "session-update-a", "task-update-b", "session-update-b", "failed")
	right := subscriptionBetween("task-update-b", "session-update-b", "task-update-a", "session-update-a", "failed")
	for _, candidate := range []*models.AgentSubscription{left, right} {
		if _, _, err := repo.AdmitAgentSubscription(t.Context(), candidate, 20); err != nil {
			t.Fatal(err)
		}
		candidate.Mode = models.AgentSubscriptionModeWait
	}
	results2 := raceAgentSubscriptionAdmissions(repo, left, right)
	assertAgentSubscriptionAdmissionResults(t, results2, 1, repoerrors.ErrAgentSubscriptionWouldNeverSettle)
	if err := repo.db.GetContext(t.Context(), &count, repo.db.Rebind(`SELECT COUNT(*) FROM agent_subscriptions WHERE subscriber_session_id IN (?, ?) AND status = 'active' AND mode = 'wait'`), "session-update-a", "session-update-b"); err != nil || count != 1 {
		t.Fatalf("committed upgraded waits=%d err=%v", count, err)
	}
}

func TestAgentSubscriptionModesAndMixedCycle(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	for _, name := range []string{"a", "b", "c"} {
		createAgentSubscriptionTaskSession(t, repo, "task-"+name, "session-"+name)
	}
	ctx := t.Context()
	a := subscriptionBetween("task-a", "session-a", "task-b", "session-b", "failed")
	a.Mode = models.AgentSubscriptionModeWait
	stored, _, err := repo.AdmitAgentSubscription(ctx, a, 20)
	if err != nil {
		t.Fatal(err)
	}
	update := subscriptionBetween("task-a", "session-a", "task-b", "session-b", "failed")
	updated, _, err := repo.AdmitAgentSubscription(ctx, update, 20)
	if err != nil || updated.ID != stored.ID || updated.Mode != models.AgentSubscriptionModeWait {
		t.Fatalf("omitted mode update = %+v, %v", updated, err)
	}
	b := &models.AgentSubscription{WorkspaceID: a.WorkspaceID, SubscriberTaskID: "task-b", SubscriberSessionID: "session-b", TargetKind: models.AgentSubscriptionTargetTask, TargetTaskID: "task-c", TargetKey: "task:task-c", Events: []string{"failed"}, Mode: models.AgentSubscriptionModeWait}
	if _, _, err = repo.AdmitAgentSubscription(ctx, b, 20); err != nil {
		t.Fatal(err)
	}
	c := subscriptionBetween("task-c", "session-c", "task-a", "session-a", "failed")
	observed, _, err := repo.AdmitAgentSubscription(ctx, c, 20)
	if err != nil || observed.Mode != models.AgentSubscriptionModeObserve {
		t.Fatalf("observation = %+v, %v", observed, err)
	}
	c.Mode = models.AgentSubscriptionModeWait
	if _, _, err = repo.AdmitAgentSubscription(ctx, c, 20); !errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle) {
		t.Fatalf("failure-only cycle error = %v", err)
	}
	c.Events = []string{"settled"}
	if _, _, err = repo.AdmitAgentSubscription(ctx, c, 20); !errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle) {
		t.Fatalf("cycle error = %v", err)
	}
	unchanged, err := repo.GetAgentSubscription(ctx, observed.ID)
	if err != nil || unchanged.Mode != models.AgentSubscriptionModeObserve || len(unchanged.Events) != 1 || unchanged.Events[0] != "failed" {
		t.Fatalf("rejected update changed row: %+v, %v", unchanged, err)
	}
}

func TestAgentSubscriptionModeMigration(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	assertAgentSubscriptionModeMigration(t, repo)
}

func assertAgentSubscriptionModeMigration(t *testing.T, repo *Repository) {
	t.Helper()
	row, _, err := repo.AdmitAgentSubscription(t.Context(), testAgentSubscription(2, "failed"), 20)
	if err != nil {
		t.Fatal(err)
	}
	terminal, _, err := repo.AdmitAgentSubscription(t.Context(), testAgentSubscription(3, "failed"), 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err := repo.EndAgentSubscription(t.Context(), terminal.ID, models.AgentSubscriptionEndTargetEnded, "ended", "legacy-ended"); err != nil || !changed {
		t.Fatalf("end legacy row: changed=%t err=%v", changed, err)
	}
	if _, err := repo.db.ExecContext(t.Context(), `ALTER TABLE agent_subscriptions DROP COLUMN mode`); err != nil {
		t.Fatal(err)
	}
	if _, err := NewWithDB(repo.db, repo.ro, nil); err != nil {
		t.Fatal(err)
	}
	if repo.db.DriverName() == "pgx" {
		// Reopening discards cached row descriptors after the test changes the legacy schema.
		repo.db.SetMaxIdleConns(0)
		repo.db.SetMaxIdleConns(1)
	}
	got, err := repo.GetAgentSubscription(t.Context(), row.ID)
	if err != nil || got.Mode != models.AgentSubscriptionModeWait || len(got.Events) != 1 || got.Events[0] != "failed" {
		t.Fatalf("migrated row = %+v, %v", got, err)
	}
	ended, err := repo.GetAgentSubscription(t.Context(), terminal.ID)
	if err != nil || ended.Mode != models.AgentSubscriptionModeWait || ended.Occurrences["ended"].Pending == nil {
		t.Fatalf("migrated terminal row = %+v, %v", ended, err)
	}
	update := testAgentSubscription(2, "settled")
	got, created, err := repo.AdmitAgentSubscription(t.Context(), update, 20)
	if err != nil || created || got.ID != row.ID || got.Mode != models.AgentSubscriptionModeWait {
		t.Fatalf("legacy upsert = %+v created=%t err=%v", got, created, err)
	}
}
