package messagequeue_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	dbutil "github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/plancomments"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/plancommenttx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

type planCommentQueueWriter interface {
	InsertWithPlanComments(
		context.Context,
		messagequeue.QueueSessionIdentity,
		*messagequeue.QueuedMessage,
		[]models.TaskPlanCommentRef,
		bool,
		*messagequeue.QueueAttachmentClaim,
		int,
	) (*models.TaskPlanCommentSnapshot, bool, error)
}

func TestSQLiteRepositoryInsertWithPlanCommentsConsumesAtomically(t *testing.T) {
	taskRepo, queueRepo := newPlanCommentQueueRepos(t)
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "atomic")
	writer := requirePlanCommentQueueWriter(t, queueRepo)
	refs := []models.TaskPlanCommentRef{{ID: "comment-atomic", Version: 1}}
	queued := planCommentQueuedMessage("atomic", "queue-comment-atomic", "fingerprint-atomic", refs)
	identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, queued)

	snapshot, replay, err := writer.InsertWithPlanComments(ctx, identity, queued, refs, true, nil, 10)
	if err != nil {
		t.Fatalf("InsertWithPlanComments: %v", err)
	}
	if replay {
		t.Fatal("first insert reported replay")
	}
	if snapshot.Revision != 2 || len(snapshot.Comments) != 0 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
	want := "### Plan Comments\n\n```\nselected\n```\n> stored atomic\n\n---\n\ntyped content"
	if queued.Content != want {
		t.Fatalf("queued content = %q, want %q", queued.Content, want)
	}
	entries, err := queueRepo.ListBySession(ctx, queued.SessionID)
	if err != nil || len(entries) != 1 || entries[0].Content != want {
		t.Fatalf("stored queue = %#v, err=%v", entries, err)
	}
}

func TestSQLiteRepositoryInsertWithPlanCommentsReplayIsIdempotent(t *testing.T) {
	taskRepo, queueRepo := newPlanCommentQueueRepos(t)
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "replay")
	writer := requirePlanCommentQueueWriter(t, queueRepo)
	refs := []models.TaskPlanCommentRef{{ID: "comment-replay", Version: 1}}
	first := planCommentQueuedMessage("replay", "queue-comment-replay", "fingerprint-replay", refs)
	identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, first)
	if _, replay, err := writer.InsertWithPlanComments(ctx, identity, first, refs, true, nil, 10); err != nil || replay {
		t.Fatalf("first insert replay=%v err=%v", replay, err)
	}

	retry := planCommentQueuedMessage("replay", first.ID, "fingerprint-replay", refs)
	snapshot, replay, err := writer.InsertWithPlanComments(ctx, identity, retry, refs, true, nil, 10)
	if err != nil || !replay || snapshot != nil {
		t.Fatalf("retry snapshot=%#v replay=%v err=%v", snapshot, replay, err)
	}
	if retry.Content != first.Content || retry.Position != first.Position {
		t.Fatalf("replayed row = %#v, want %#v", retry, first)
	}
	entries, err := queueRepo.ListBySession(ctx, first.SessionID)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %#v, err=%v", entries, err)
	}

	conflict := planCommentQueuedMessage("replay", first.ID, "different-fingerprint", refs)
	if _, _, err := writer.InsertWithPlanComments(ctx, identity, conflict, refs, true, nil, 10); !errors.Is(err, messagequeue.ErrQueueIDConflict) {
		t.Fatalf("conflicting replay error = %v, want ErrQueueIDConflict", err)
	}
	pending, err := taskRepo.ListTaskPlanComments(ctx, first.TaskID)
	if err != nil || pending.Revision != 2 || len(pending.Comments) != 0 {
		t.Fatalf("pending snapshot = %#v, err=%v", pending, err)
	}
}

func TestSQLiteRepositoryPlanCommentReplaySurvivesDrainBeforeTranscript(t *testing.T) {
	taskRepo, queueRepo := newPlanCommentQueueRepos(t)
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "drain-replay")
	writer := requirePlanCommentQueueWriter(t, queueRepo)
	refs := []models.TaskPlanCommentRef{{ID: "comment-drain-replay", Version: 1}}
	first := planCommentQueuedMessage(
		"drain-replay", "queue-comment-drain-replay", "fingerprint-drain-replay", refs,
	)
	identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, first)
	if _, replay, err := writer.InsertWithPlanComments(
		ctx, identity, first, refs, true, nil, 10,
	); err != nil || replay {
		t.Fatalf("first insert replay=%v err=%v", replay, err)
	}
	reserved, autoRun, err := queueRepo.ReserveHeadIfAutoRunForSession(ctx, identity)
	if err != nil || !autoRun || reserved == nil {
		t.Fatalf("reserve before transcript = %#v autoRun=%v err=%v", reserved, autoRun, err)
	}

	retry := planCommentQueuedMessage(
		"drain-replay", first.ID, "fingerprint-drain-replay", refs,
	)
	snapshot, replay, err := writer.InsertWithPlanComments(
		ctx, identity, retry, refs, true, nil, 10,
	)
	if err != nil || !replay || snapshot != nil {
		t.Fatalf("drained replay snapshot=%#v replay=%v err=%v", snapshot, replay, err)
	}
	if err := queueRepo.AcknowledgeByIDForSession(ctx, identity, reserved); err != nil {
		t.Fatalf("acknowledge durable plan-comment row: %v", err)
	}
	entries, err := queueRepo.ListBySession(ctx, first.SessionID)
	if err != nil || len(entries) != 0 {
		t.Fatalf("queue after acknowledgement = %#v, err=%v", entries, err)
	}
}

func TestSQLiteRepositoryInsertWithPlanCommentsRejectsTerminalSession(t *testing.T) {
	taskRepo, queueRepo := newPlanCommentQueueRepos(t)
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "terminal")
	queued := planCommentQueuedMessage(
		"terminal", "queue-comment-terminal", "fingerprint-terminal",
		[]models.TaskPlanCommentRef{{ID: "comment-terminal", Version: 1}},
	)
	if err := taskRepo.UpdateTaskSessionState(
		ctx, queued.SessionID, models.TaskSessionStateFailed, "failed",
	); err != nil {
		t.Fatal(err)
	}
	identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, queued)

	snapshot, replay, err := requirePlanCommentQueueWriter(t, queueRepo).InsertWithPlanComments(
		ctx, identity, queued, []models.TaskPlanCommentRef{{ID: "comment-terminal", Version: 1}},
		true, nil, 10,
	)
	if !errors.Is(err, repoerrors.ErrTaskSessionUnavailable) || replay || snapshot != nil {
		t.Fatalf("terminal queue snapshot=%#v replay=%v err=%v, want rejection", snapshot, replay, err)
	}
	entries, listErr := queueRepo.ListBySession(ctx, queued.SessionID)
	if listErr != nil || len(entries) != 0 {
		t.Fatalf("terminal queue entries=%#v err=%v", entries, listErr)
	}
	pending, listErr := taskRepo.ListTaskPlanComments(ctx, queued.TaskID)
	if listErr != nil || len(pending.Comments) != 1 {
		t.Fatalf("terminal queue comments=%#v err=%v", pending, listErr)
	}
}

func TestSQLiteRepositoryInsertWithPlanCommentsRejectsStaleSessionIncarnation(t *testing.T) {
	taskRepo, queueRepo := newPlanCommentQueueRepos(t)
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "stale-incarnation")
	refs := []models.TaskPlanCommentRef{{ID: "comment-stale-incarnation", Version: 1}}
	queued := planCommentQueuedMessage(
		"stale-incarnation", "queue-comment-stale-incarnation", "fingerprint-stale-incarnation", refs,
	)
	identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, queued)
	identity.SessionIncarnationID = "stale-incarnation"

	snapshot, replay, err := requirePlanCommentQueueWriter(t, queueRepo).InsertWithPlanComments(
		ctx, identity, queued, refs, true, nil, 10,
	)
	if !errors.Is(err, messagequeue.ErrSessionIdentityMismatch) || snapshot != nil || replay {
		t.Fatalf("stale identity admission snapshot=%#v replay=%v err=%v", snapshot, replay, err)
	}
	entries, listErr := queueRepo.ListBySession(ctx, queued.SessionID)
	if listErr != nil || len(entries) != 0 {
		t.Fatalf("queue after stale identity = %#v, err=%v", entries, listErr)
	}
	pending, listErr := taskRepo.ListTaskPlanComments(ctx, queued.TaskID)
	if listErr != nil || pending.Revision != 1 || len(pending.Comments) != 1 {
		t.Fatalf("comments after stale identity = %#v, err=%v", pending, listErr)
	}
}

func TestSQLiteRepositoryInsertWithPlanCommentsFailuresPreserveComments(t *testing.T) {
	tests := []struct {
		name       string
		prepare    func(t *testing.T, ctx context.Context, taskRepo *tasksqlite.Repository, queueRepo messagequeue.Repository, queued *messagequeue.QueuedMessage)
		refs       []models.TaskPlanCommentRef
		requirePri bool
		max        int
		assertErr  func(error) bool
	}{
		{
			name: "stale reference",
			refs: []models.TaskPlanCommentRef{{ID: "comment-failure", Version: 9}},
			max:  10,
			assertErr: func(err error) bool {
				var changed *plancommenttx.CommentsChangedError
				return errors.As(err, &changed) && changed.Snapshot != nil
			},
		},
		{
			name: "queue full",
			prepare: func(t *testing.T, ctx context.Context, _ *tasksqlite.Repository, queueRepo messagequeue.Repository, queued *messagequeue.QueuedMessage) {
				t.Helper()
				if err := queueRepo.Insert(ctx, &messagequeue.QueuedMessage{
					ID: "existing", SessionID: queued.SessionID, TaskID: queued.TaskID, QueuedBy: messagequeue.QueuedByUser,
				}, 10); err != nil {
					t.Fatal(err)
				}
			},
			refs:      []models.TaskPlanCommentRef{{ID: "comment-failure", Version: 1}},
			max:       1,
			assertErr: func(err error) bool { return errors.Is(err, messagequeue.ErrQueueFull) },
		},
		{
			name: "stale primary",
			prepare: func(t *testing.T, ctx context.Context, taskRepo *tasksqlite.Repository, _ messagequeue.Repository, queued *messagequeue.QueuedMessage) {
				t.Helper()
				secondaryID := "session-failure-secondary"
				if err := taskRepo.CreateTaskSession(ctx, &models.TaskSession{
					ID: secondaryID, TaskID: queued.TaskID, State: models.TaskSessionStateWaitingForInput,
				}); err != nil {
					t.Fatal(err)
				}
				queued.SessionID = secondaryID
			},
			refs:       []models.TaskPlanCommentRef{{ID: "comment-failure", Version: 1}},
			requirePri: true,
			max:        10,
			assertErr: func(err error) bool {
				var changed *plancommenttx.PrimarySessionChangedError
				return errors.As(err, &changed) && changed.SessionID == "session-failure"
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			taskRepo, queueRepo := newPlanCommentQueueRepos(t)
			ctx := context.Background()
			seedQueuePlanComment(t, ctx, taskRepo, "failure")
			queued := planCommentQueuedMessage("failure", "queue-comment-failure", "fingerprint-failure", test.refs)
			if test.prepare != nil {
				test.prepare(t, ctx, taskRepo, queueRepo, queued)
			}
			identity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, queued)

			snapshot, replay, err := requirePlanCommentQueueWriter(t, queueRepo).
				InsertWithPlanComments(ctx, identity, queued, test.refs, test.requirePri, nil, test.max)
			if !test.assertErr(err) || snapshot != nil || replay {
				t.Fatalf("result snapshot=%#v replay=%v err=%#v", snapshot, replay, err)
			}
			entries, listErr := queueRepo.ListBySession(ctx, queued.SessionID)
			if listErr != nil || (test.name != "queue full" && len(entries) != 0) {
				t.Fatalf("queue after failure = %#v, err=%v", entries, listErr)
			}
			pending, listErr := taskRepo.ListTaskPlanComments(ctx, queued.TaskID)
			if listErr != nil || pending.Revision != 1 || len(pending.Comments) != 1 {
				t.Fatalf("pending snapshot = %#v, err=%v", pending, listErr)
			}
		})
	}
}

func TestPostgresInsertWithPlanCommentsConcurrentQueueIDConflictIsTyped(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	taskRepo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	queueRepoA, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatal(err)
	}
	queueRepoB, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	seedQueuePlanComment(t, ctx, taskRepo, "race-a")
	seedQueuePlanComment(t, ctx, taskRepo, "race-b")
	refsA := []models.TaskPlanCommentRef{{ID: "comment-race-a", Version: 1}}
	refsB := []models.TaskPlanCommentRef{{ID: "comment-race-b", Version: 1}}
	messages := []*messagequeue.QueuedMessage{
		planCommentQueuedMessage("race-a", "shared-client-queue-id", "fingerprint-a", refsA),
		planCommentQueuedMessage("race-b", "shared-client-queue-id", "fingerprint-b", refsB),
	}
	writers := []planCommentQueueWriter{
		requirePlanCommentQueueWriter(t, queueRepoA), requirePlanCommentQueueWriter(t, queueRepoB),
	}
	identities := []messagequeue.QueueSessionIdentity{
		resolvePlanCommentQueueIdentity(t, ctx, queueRepoA, messages[0]),
		resolvePlanCommentQueueIdentity(t, ctx, queueRepoB, messages[1]),
	}
	refs := [][]models.TaskPlanCommentRef{refsA, refsB}
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			_, _, errs[index] = writers[index].InsertWithPlanComments(
				ctx, identities[index], messages[index], refs[index], true, nil, 10,
			)
		}(i)
	}
	close(start)
	wg.Wait()

	succeeded, conflicted := 0, 0
	for _, insertErr := range errs {
		switch {
		case insertErr == nil:
			succeeded++
		case errors.Is(insertErr, messagequeue.ErrQueueIDConflict):
			conflicted++
		default:
			t.Fatalf("concurrent insert returned untyped error: %v", insertErr)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("concurrent results = %#v, want one success and one conflict", errs)
	}
	pendingA, err := taskRepo.ListTaskPlanComments(ctx, "task-race-a")
	if err != nil {
		t.Fatal(err)
	}
	pendingB, err := taskRepo.ListTaskPlanComments(ctx, "task-race-b")
	if err != nil {
		t.Fatal(err)
	}
	if len(pendingA.Comments)+len(pendingB.Comments) != 1 {
		t.Fatalf("losing comment was not preserved: A=%#v B=%#v", pendingA, pendingB)
	}
}

func TestPostgresPlanCommentQueueAdmissionRejectsTerminalAndKeepsReplayUntilAck(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	db := testutil.OpenIsolatedPostgres(t, dsn)
	taskRepo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	seedQueuePlanComment(t, ctx, taskRepo, "pg-terminal")
	terminalRefs := []models.TaskPlanCommentRef{{ID: "comment-pg-terminal", Version: 1}}
	terminal := planCommentQueuedMessage(
		"pg-terminal", "queue-comment-pg-terminal", "fingerprint-pg-terminal", terminalRefs,
	)
	if err := taskRepo.UpdateTaskSessionState(
		ctx, terminal.SessionID, models.TaskSessionStateFailed, "failed",
	); err != nil {
		t.Fatal(err)
	}
	terminalIdentity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, terminal)
	snapshot, replay, err := requirePlanCommentQueueWriter(t, queueRepo).InsertWithPlanComments(
		ctx, terminalIdentity, terminal, terminalRefs, true, nil, 10,
	)
	if !errors.Is(err, repoerrors.ErrTaskSessionUnavailable) || replay || snapshot != nil {
		t.Fatalf("terminal admission snapshot=%#v replay=%v err=%v", snapshot, replay, err)
	}
	pending, err := taskRepo.ListTaskPlanComments(ctx, terminal.TaskID)
	if err != nil || len(pending.Comments) != 1 {
		t.Fatalf("terminal comments = %#v, err=%v", pending, err)
	}

	seedQueuePlanComment(t, ctx, taskRepo, "pg-drain-replay")
	replayRefs := []models.TaskPlanCommentRef{{ID: "comment-pg-drain-replay", Version: 1}}
	first := planCommentQueuedMessage(
		"pg-drain-replay", "queue-comment-pg-drain-replay", "fingerprint-pg-drain-replay", replayRefs,
	)
	replayIdentity := resolvePlanCommentQueueIdentity(t, ctx, queueRepo, first)
	if _, replay, err := requirePlanCommentQueueWriter(t, queueRepo).InsertWithPlanComments(
		ctx, replayIdentity, first, replayRefs, true, nil, 10,
	); err != nil || replay {
		t.Fatalf("first admission replay=%v err=%v", replay, err)
	}
	reserved, autoRun, err := queueRepo.ReserveHeadIfAutoRunForSession(ctx, replayIdentity)
	if err != nil || !autoRun || reserved == nil {
		t.Fatalf("reserve before transcript = %#v autoRun=%v err=%v", reserved, autoRun, err)
	}
	retry := planCommentQueuedMessage(
		"pg-drain-replay", first.ID, "fingerprint-pg-drain-replay", replayRefs,
	)
	snapshot, replay, err = requirePlanCommentQueueWriter(t, queueRepo).InsertWithPlanComments(
		ctx, replayIdentity, retry, replayRefs, true, nil, 10,
	)
	if err != nil || !replay || snapshot != nil {
		t.Fatalf("reserved replay snapshot=%#v replay=%v err=%v", snapshot, replay, err)
	}
}

func newPlanCommentQueueRepos(t *testing.T) (*tasksqlite.Repository, messagequeue.Repository) {
	t.Helper()
	dbConn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "plan-comment-queue.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	taskRepo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatal(err)
	}
	return taskRepo, queueRepo
}

func requirePlanCommentQueueWriter(t *testing.T, repo messagequeue.Repository) planCommentQueueWriter {
	t.Helper()
	writer, ok := repo.(planCommentQueueWriter)
	if !ok {
		t.Fatal("queue repository does not implement atomic plan-comment admission")
	}
	return writer
}

func resolvePlanCommentQueueIdentity(
	t *testing.T,
	ctx context.Context,
	repo messagequeue.Repository,
	queued *messagequeue.QueuedMessage,
) messagequeue.QueueSessionIdentity {
	t.Helper()
	identity, err := repo.ResolveSessionIdentity(ctx, queued.TaskID, queued.SessionID)
	if err != nil {
		t.Fatalf("resolve queue session identity: %v", err)
	}
	return identity
}

func seedQueuePlanComment(t *testing.T, ctx context.Context, repo *tasksqlite.Repository, suffix string) {
	t.Helper()
	taskID := "task-" + suffix
	sessionID := "session-" + suffix
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: taskID}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetSessionPrimary(ctx, sessionID); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskPlan(ctx, &models.TaskPlan{ID: "plan-" + suffix, TaskID: taskID, Content: "Plan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTaskPlanComment(ctx, &models.TaskPlanComment{
		ID: "comment-" + suffix, TaskID: taskID, PlanID: "plan-" + suffix,
		Body: "stored " + suffix, SelectedText: "selected", AnchorFrom: 1, AnchorTo: 4,
	}); err != nil {
		t.Fatal(err)
	}
}

func planCommentQueuedMessage(
	suffix, id, fingerprint string,
	refs []models.TaskPlanCommentRef,
) *messagequeue.QueuedMessage {
	return &messagequeue.QueuedMessage{
		ID: id, SessionID: "session-" + suffix, TaskID: "task-" + suffix,
		Content: plancomments.WithPlaceholder("typed content"), QueuedBy: messagequeue.QueuedByUser,
		Metadata: map[string]interface{}{
			plancomments.MetadataRefs: refs, plancomments.MetadataRequestFingerprint: fingerprint,
			plancomments.MetadataClientQueueID: id,
		},
	}
}
