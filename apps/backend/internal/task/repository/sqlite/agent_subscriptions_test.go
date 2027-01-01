package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

func newAgentSubscriptionTestRepo(t *testing.T) *Repository {
	t.Helper()
	dbConn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "agent-subscriptions.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("initialize schema: %v", err)
	}
	seedAgentSubscriptionDefaultTargets(t, repo)
	return repo
}

func seedAgentSubscriptionDefaultTargets(t *testing.T, repo *Repository) {
	t.Helper()
	createAgentSubscriptionTaskSession(t, repo, "subscriber-task", "subscriber-session")
	for i := range 21 {
		id := fmt.Sprintf("target-%02d", i)
		if err := repo.CreateTask(t.Context(), &models.Task{ID: id, WorkspaceID: "workspace-agent-subscriptions", Title: id, Priority: "medium"}); err != nil {
			t.Fatalf("create target %s: %v", id, err)
		}
	}
}

func TestAgentSubscriptionSchemaFreshDB(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	var tableName string
	if err := repo.db.Get(&tableName, `
		SELECT name FROM sqlite_master
		WHERE type = 'table' AND name = 'agent_subscriptions'
	`); err != nil {
		t.Fatalf("agent_subscriptions table missing: %v", err)
	}
	if tableName != "agent_subscriptions" {
		t.Fatalf("table name = %q, want agent_subscriptions", tableName)
	}
	if _, err := NewWithDB(repo.db, repo.ro, nil); err != nil {
		t.Fatalf("replay schema on the existing database: %v", err)
	}
}

type agentSubscriptionAdmissionStore interface {
	AdmitAgentSubscription(
		context.Context,
		*models.AgentSubscription,
		int,
	) (*models.AgentSubscription, bool, error)
}

type agentSubscriptionOccurrenceStore interface {
	RecordOccurrence(
		context.Context,
		string,
		string,
		string,
	) (*models.AgentSubscription, bool, error)
	MarkOccurrenceQueued(
		context.Context,
		string,
		string,
		string,
		string,
		string,
		time.Time,
	) (*models.AgentSubscription, bool, error)
}

func TestAgentSubscriptionAdmissionUpsertsAtLimit(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	store, ok := any(repo).(agentSubscriptionAdmissionStore)
	if !ok {
		t.Fatal("repository does not implement atomic subscription admission")
	}

	rows := make([]*models.AgentSubscription, 0, 20)
	for i := range 20 {
		row := testAgentSubscription(i, "failed")
		stored, created, err := store.AdmitAgentSubscription(t.Context(), row, 20)
		if err != nil {
			t.Fatalf("admit row %d: %v", i, err)
		}
		if !created {
			t.Fatalf("row %d reported as an update", i)
		}
		rows = append(rows, stored)
	}

	updated := testAgentSubscription(0, "failed", "settled")
	stored, created, err := store.AdmitAgentSubscription(t.Context(), updated, 20)
	if err != nil {
		t.Fatalf("update at limit: %v", err)
	}
	if created || stored.ID != rows[0].ID {
		t.Fatalf("existing target admission = (%t, %q), want update of %q", created, stored.ID, rows[0].ID)
	}
	if len(stored.Events) != 2 || stored.Events[0] != "failed" || stored.Events[1] != "settled" {
		t.Fatalf("updated events = %v, want [failed settled]", stored.Events)
	}

	_, _, err = store.AdmitAgentSubscription(t.Context(), testAgentSubscription(20, "failed"), 20)
	if !errors.Is(err, repoerrors.ErrAgentSubscriptionLimit) {
		t.Fatalf("admission at capacity error = %v, want ErrAgentSubscriptionLimit", err)
	}
}

func TestAgentSubscriptionAdmissionConcurrentLimit(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	store, ok := any(repo).(agentSubscriptionAdmissionStore)
	if !ok {
		t.Fatal("repository does not implement atomic subscription admission")
	}
	for i := range 19 {
		if _, _, err := store.AdmitAgentSubscription(t.Context(), testAgentSubscription(i, "failed"), 20); err != nil {
			t.Fatalf("seed row %d: %v", i, err)
		}
	}

	results := make(chan error, 2)
	var wait sync.WaitGroup
	for i := 19; i < 21; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			_, _, err := store.AdmitAgentSubscription(t.Context(), testAgentSubscription(index, "failed"), 20)
			results <- err
		}(i)
	}
	wait.Wait()
	close(results)

	accepted, limited := 0, 0
	for err := range results {
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, repoerrors.ErrAgentSubscriptionLimit):
			limited++
		default:
			t.Fatalf("concurrent admission error = %v", err)
		}
	}
	if accepted != 1 || limited != 1 {
		t.Fatalf("concurrent admissions accepted=%d limited=%d, want 1 each", accepted, limited)
	}
}

func TestAgentSubscriptionOccurrenceRecordsAndQueuesOnce(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	admission, ok := any(repo).(agentSubscriptionAdmissionStore)
	if !ok {
		t.Fatal("repository does not implement atomic subscription admission")
	}
	occurrences, ok := any(repo).(agentSubscriptionOccurrenceStore)
	if !ok {
		t.Fatal("repository does not implement subscription occurrence delivery")
	}
	subscription, _, err := admission.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit subscription: %v", err)
	}

	recorded, changed, err := occurrences.RecordOccurrence(
		t.Context(), subscription.ID, "failed", "failure-1",
	)
	if err != nil {
		t.Fatalf("record occurrence: %v", err)
	}
	if !changed {
		t.Fatal("new occurrence was not recorded")
	}
	pending := recorded.Occurrences["failed"].Pending
	if pending == nil || pending.OccurrenceID != subscription.ID+":failed:failure-1" ||
		pending.State != models.AgentSubscriptionPendingStatePending {
		t.Fatalf("recorded pending occurrence = %+v", pending)
	}

	duplicate, changed, err := occurrences.RecordOccurrence(
		t.Context(), subscription.ID, "failed", "failure-1",
	)
	if err != nil {
		t.Fatalf("record duplicate occurrence: %v", err)
	}
	if changed || duplicate.Occurrences["failed"].Pending.OccurrenceID != pending.OccurrenceID {
		t.Fatalf("duplicate occurrence changed state: changed=%t pending=%+v", changed, duplicate.Occurrences["failed"].Pending)
	}

	queuedAt := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	queued, changed, err := occurrences.MarkOccurrenceQueued(
		t.Context(), subscription.ID, "failed", pending.OccurrenceID,
		"recipient-session", "queue-entry", queuedAt,
	)
	if err != nil {
		t.Fatalf("mark occurrence queued: %v", err)
	}
	if !changed {
		t.Fatal("pending occurrence was not marked queued")
	}
	pending = queued.Occurrences["failed"].Pending
	if pending == nil || pending.State != models.AgentSubscriptionPendingStateQueued ||
		pending.EntryID != "queue-entry" || pending.RecipientSessionID != "recipient-session" ||
		queued.LastEvent != "failed" || queued.LastWakeAt == nil || !queued.LastWakeAt.Equal(queuedAt) ||
		queued.WakeCount != 1 {
		t.Fatalf("queued occurrence state = %+v, subscription = %+v", pending, queued)
	}
}

func TestAgentSubscriptionEvaluationSourceVersionFence(t *testing.T) {
	for _, test := range []struct {
		name          string
		storedVersion time.Time
		candidate     time.Time
	}{
		{
			name:          "equal after microsecond precision reload is allowed",
			storedVersion: time.Date(2026, 12, 30, 12, 0, 0, 123456000, time.UTC),
			candidate:     time.Date(2026, 12, 30, 12, 0, 0, 123456789, time.UTC),
		},
		{
			name:      "legacy occurrence without version accepts evaluation",
			candidate: time.Date(2026, 12, 30, 12, 0, 0, 987654321, time.UTC),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newAgentSubscriptionTestRepo(t)
			row := testAgentSubscription(1, "failed")
			if !test.storedVersion.IsZero() {
				row.Occurrences = map[string]models.AgentSubscriptionOccurrence{
					"failed": {SourceUpdatedAt: test.storedVersion},
				}
			}
			subscription, _, err := repo.AdmitAgentSubscription(t.Context(), row, 20)
			if err != nil {
				t.Fatalf("admit subscription: %v", err)
			}
			_, created, changed, err := repo.ApplyAgentSubscriptionEvaluation(t.Context(), subscription.ID,
				test.candidate, []models.AgentSubscriptionEvaluationEvent{{
					Event: "failed", Key: "failure-new", Fire: true, SourceUpdatedAt: test.candidate,
				}})
			if err != nil {
				t.Fatalf("apply evaluation: %v", err)
			}
			if !changed || len(created) != 1 || created[0] != "failed" {
				t.Fatalf("evaluation result = created %v, changed %t, want failed occurrence", created, changed)
			}
			stored, err := repo.GetAgentSubscription(t.Context(), subscription.ID)
			if err != nil {
				t.Fatalf("read subscription: %v", err)
			}
			if stored.Occurrences["failed"].Pending == nil || stored.Occurrences["failed"].SourceUpdatedAt.IsZero() {
				t.Fatalf("evaluation did not persist pending occurrence and source version: %+v", stored.Occurrences["failed"])
			}
		})
	}
}

func TestAgentSubscriptionOccurrenceRetainsNewestSeenKeys(t *testing.T) {
	for _, event := range []string{"needs_input", "failed"} {
		t.Run(event, func(t *testing.T) {
			repo := newAgentSubscriptionTestRepo(t)
			subscription, _, err := repo.AdmitAgentSubscription(
				t.Context(), testAgentSubscription(1, event), 20,
			)
			if err != nil {
				t.Fatalf("admit subscription: %v", err)
			}

			for i := range 130 {
				key := fmt.Sprintf("key-%03d", i)
				if _, changed, recordErr := repo.RecordOccurrence(
					t.Context(), subscription.ID, event, key,
				); recordErr != nil || !changed {
					t.Fatalf("record %s occurrence changed=%t err=%v", key, changed, recordErr)
				}
			}

			stored, err := repo.GetAgentSubscription(t.Context(), subscription.ID)
			if err != nil {
				t.Fatalf("read subscription: %v", err)
			}
			occurrence := stored.Occurrences[event]
			if len(occurrence.SeenKeys) != 128 {
				t.Fatalf("seen key count = %d, want 128", len(occurrence.SeenKeys))
			}
			if occurrence.SeenKeys[0] != "key-002" || occurrence.SeenKeys[127] != "key-129" {
				t.Fatalf("seen key bounds = %q..%q, want key-002..key-129",
					occurrence.SeenKeys[0], occurrence.SeenKeys[127])
			}

			for _, key := range []string{"key-002", "key-064", "key-129"} {
				if _, changed, recordErr := repo.RecordOccurrence(
					t.Context(), subscription.ID, event, key,
				); recordErr != nil || changed {
					t.Fatalf("record duplicate %s changed=%t err=%v, want unchanged", key, changed, recordErr)
				}
			}
		})
	}
}

func TestAgentSubscriptionAdmissionRejectsReciprocalSettled(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	store, ok := any(repo).(agentSubscriptionAdmissionStore)
	if !ok {
		t.Fatal("repository does not implement atomic subscription admission")
	}
	createAgentSubscriptionTaskSession(t, repo, "task-a", "session-a")
	createAgentSubscriptionTaskSession(t, repo, "task-b", "session-b")

	first := subscriptionBetween("task-a", "session-a", "task-b", "session-b", "failed")
	if _, created, err := store.AdmitAgentSubscription(t.Context(), first, 20); err != nil || !created {
		t.Fatalf("admit first subscription created=%t err=%v", created, err)
	}
	reciprocal := subscriptionBetween("task-b", "session-b", "task-a", "session-a", "settled")
	reciprocal.Mode = models.AgentSubscriptionModeWait
	if _, created, err := store.AdmitAgentSubscription(t.Context(), reciprocal, 20); err != nil || !created {
		t.Fatalf("admit one-way settled subscription created=%t err=%v", created, err)
	}

	upgrade := subscriptionBetween("task-a", "session-a", "task-b", "session-b", "failed", "settled")
	upgrade.Mode = models.AgentSubscriptionModeWait
	if _, _, err := store.AdmitAgentSubscription(t.Context(), upgrade, 20); !errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle) {
		t.Fatalf("reciprocal settled update error = %v, want ErrAgentSubscriptionWouldNeverSettle", err)
	}
	var events string
	if err := repo.db.Get(&events, `
		SELECT events FROM agent_subscriptions
		WHERE subscriber_session_id = 'session-a' AND target_key = 'session:session-b'
			AND status = 'active'
	`); err != nil {
		t.Fatalf("read unchanged subscription: %v", err)
	}
	if events != `["failed"]` {
		t.Fatalf("events after rejected update = %s, want [failed]", events)
	}

	selfTask := &models.AgentSubscription{
		WorkspaceID:         "workspace-agent-subscriptions",
		SubscriberTaskID:    "task-a",
		SubscriberSessionID: "session-a",
		TargetKind:          models.AgentSubscriptionTargetTask,
		TargetKey:           "task:task-a",
		TargetTaskID:        "task-a",
		Events:              []string{"settled"},
		Mode:                models.AgentSubscriptionModeWait,
	}
	if _, _, err := store.AdmitAgentSubscription(t.Context(), selfTask, 20); !errors.Is(err, repoerrors.ErrAgentSubscriptionWouldNeverSettle) {
		t.Fatalf("own-task settled admission error = %v, want ErrAgentSubscriptionWouldNeverSettle", err)
	}
}

func TestAgentSubscriptionAdmissionReciprocalSettledRaces(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	assertAgentSubscriptionReciprocalAdmissionRaces(t, repo)
}

func TestAgentSubscriptionAdmissionPostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("initialize PostgreSQL schema: %v", err)
	}
	if err := repo.CreateWorkspace(t.Context(), &models.Workspace{
		ID: "workspace-agent-subscriptions", Name: "Agent subscriptions",
	}); err != nil {
		t.Fatalf("create PostgreSQL workspace: %v", err)
	}

	seedAgentSubscriptionDefaultTargets(t, repo)
	for i := range 19 {
		if _, _, err := repo.AdmitAgentSubscription(
			t.Context(), testAgentSubscription(i, "failed"), 20,
		); err != nil {
			t.Fatalf("seed PostgreSQL subscription %d: %v", i, err)
		}
	}
	results := raceAgentSubscriptionAdmissions(
		repo,
		testAgentSubscription(19, "failed"),
		testAgentSubscription(20, "failed"),
	)
	assertAgentSubscriptionAdmissionResults(t, results, 1, repoerrors.ErrAgentSubscriptionLimit)
	assertAgentSubscriptionReciprocalAdmissionRaces(t, repo)
	assertAgentSubscriptionThreeWayAdmissionRace(t, repo)
}

func TestAgentSubscriptionStorePostgres(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("initialize PostgreSQL schema: %v", err)
	}
	if err := repo.CreateWorkspace(t.Context(), &models.Workspace{
		ID: "workspace-agent-subscriptions", Name: "Agent subscriptions",
	}); err != nil {
		t.Fatalf("create PostgreSQL workspace: %v", err)
	}
	seedAgentSubscriptionDefaultTargets(t, repo)
	assertAgentSubscriptionStoreRoundTrip(t, repo)
	assertAgentSubscriptionModeMigration(t, repo)
}

func assertAgentSubscriptionReciprocalAdmissionRaces(t *testing.T, repo *Repository) {
	t.Helper()
	createAgentSubscriptionTaskSession(t, repo, "task-a", "session-a")
	createAgentSubscriptionTaskSession(t, repo, "task-b", "session-b")

	left := subscriptionBetween("task-a", "session-a", "task-b", "session-b", "settled")
	right := subscriptionBetween("task-b", "session-b", "task-a", "session-a", "settled")
	left.Mode, right.Mode = models.AgentSubscriptionModeWait, models.AgentSubscriptionModeWait
	sessionPair := raceAgentSubscriptionAdmissions(
		repo,
		left, right,
	)
	assertAgentSubscriptionAdmissionResults(
		t, sessionPair, 1, repoerrors.ErrAgentSubscriptionWouldNeverSettle,
	)

	right = subscriptionBetween("task-b", "session-b", "task-a", "session-a", "settled")
	right.Mode = models.AgentSubscriptionModeWait
	sessionTaskPair := raceAgentSubscriptionAdmissions(
		repo,
		&models.AgentSubscription{
			WorkspaceID: "workspace-agent-subscriptions", SubscriberTaskID: "task-a",
			SubscriberSessionID: "session-a", TargetKind: models.AgentSubscriptionTargetTask,
			TargetKey: "task:task-b", TargetTaskID: "task-b", Events: []string{"settled"}, Mode: models.AgentSubscriptionModeWait,
		},
		right,
	)
	assertAgentSubscriptionAdmissionResults(
		t, sessionTaskPair, 1, repoerrors.ErrAgentSubscriptionWouldNeverSettle,
	)
}

type agentSubscriptionAdmissionResult struct {
	err error
}

func raceAgentSubscriptionAdmissions(
	repo *Repository,
	left, right *models.AgentSubscription,
) [2]agentSubscriptionAdmissionResult {
	start := make(chan struct{})
	results := make(chan agentSubscriptionAdmissionResult, 2)
	for _, candidate := range []*models.AgentSubscription{left, right} {
		go func(candidate *models.AgentSubscription) {
			<-start
			_, _, err := repo.AdmitAgentSubscription(context.Background(), candidate, 20)
			results <- agentSubscriptionAdmissionResult{err: err}
		}(candidate)
	}
	close(start)
	return [2]agentSubscriptionAdmissionResult{<-results, <-results}
}

func assertAgentSubscriptionAdmissionResults(
	t *testing.T,
	results [2]agentSubscriptionAdmissionResult,
	accepted int,
	rejected error,
) {
	t.Helper()
	acceptedCount, rejectedCount := 0, 0
	for _, result := range results {
		switch {
		case result.err == nil:
			acceptedCount++
		case errors.Is(result.err, rejected):
			rejectedCount++
		default:
			t.Fatalf("concurrent admission error = %v, want %v", result.err, rejected)
		}
	}
	if acceptedCount != accepted || rejectedCount != len(results)-accepted {
		t.Fatalf("concurrent admissions accepted=%d rejected=%d, want accepted=%d rejected=%d",
			acceptedCount, rejectedCount, accepted, len(results)-accepted)
	}
}

func assertAgentSubscriptionStoreRoundTrip(t *testing.T, repo *Repository) {
	t.Helper()
	subscription, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit PostgreSQL subscription: %v", err)
	}
	recorded, changed, err := repo.RecordOccurrence(
		t.Context(), subscription.ID, "failed", "failure-1",
	)
	if err != nil || !changed {
		t.Fatalf("record PostgreSQL occurrence changed=%t err=%v", changed, err)
	}
	pending := recorded.Occurrences["failed"].Pending
	if pending == nil {
		t.Fatal("PostgreSQL occurrence was not persisted")
	}
	queued, changed, err := repo.MarkOccurrenceQueued(
		t.Context(), subscription.ID, "failed", pending.OccurrenceID,
		"recipient-session", "queue-entry", time.Now().UTC(),
	)
	if err != nil || !changed {
		t.Fatalf("queue PostgreSQL occurrence changed=%t err=%v", changed, err)
	}
	if queued.WakeCount != 1 || queued.Occurrences["failed"].Pending.EntryID != "queue-entry" {
		t.Fatalf("PostgreSQL queued occurrence = %+v", queued)
	}
}

func createAgentSubscriptionTaskSession(t *testing.T, repo *Repository, taskID, sessionID string) {
	t.Helper()
	task := &models.Task{
		ID:          taskID,
		WorkspaceID: "workspace-agent-subscriptions",
		Title:       taskID,
		Priority:    "medium",
	}
	if err := repo.CreateTask(t.Context(), task); err != nil {
		t.Fatalf("create task %s: %v", taskID, err)
	}
	session := &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
	}
	if err := repo.CreateTaskSession(t.Context(), session); err != nil {
		t.Fatalf("create session %s: %v", sessionID, err)
	}
}

func subscriptionBetween(
	subscriberTaskID, subscriberSessionID, targetTaskID, targetSessionID string,
	events ...string,
) *models.AgentSubscription {
	return &models.AgentSubscription{
		WorkspaceID:         "workspace-agent-subscriptions",
		SubscriberTaskID:    subscriberTaskID,
		SubscriberSessionID: subscriberSessionID,
		TargetKind:          models.AgentSubscriptionTargetSession,
		TargetKey:           "session:" + targetSessionID,
		TargetTaskID:        targetTaskID,
		TargetSessionID:     targetSessionID,
		Events:              events,
		Status:              models.AgentSubscriptionStatusActive,
	}
}

func testAgentSubscription(target int, events ...string) *models.AgentSubscription {
	return &models.AgentSubscription{
		WorkspaceID:         "workspace-agent-subscriptions",
		SubscriberTaskID:    "subscriber-task",
		SubscriberSessionID: "subscriber-session",
		TargetKind:          models.AgentSubscriptionTargetTask,
		TargetKey:           fmt.Sprintf("task:target-%02d", target),
		TargetTaskID:        fmt.Sprintf("target-%02d", target),
		Events:              events,
		Status:              models.AgentSubscriptionStatusActive,
	}
}
