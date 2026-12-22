package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

func TestSendNowOrdinaryClaimRestoresAfterProcessRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.ClaimSendNow(ctx, "session-1", []messagequeue.QueuedMessage{*source}); err != nil {
		t.Fatal(err)
	}
	if queue.GetStatus(ctx, "session-1").Count != 0 {
		t.Fatal("claimed ordinary prompt remained visible before restart")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	if err := restarted.reconcilePendingSendNowClaimsOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	status := restartedQueue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("queue after restart recovery = %#v, want source %s", status.Entries, source.ID)
	}
}

func TestSendNowWorkerCancellationAfterClaimRestoresOrdinarySource(t *testing.T) {
	ctx := context.Background()
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-1", "task-1", "ordinary prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := queue.ClaimSendNow(ctx, "session-1", []messagequeue.QueuedMessage{*source})
	if err != nil {
		t.Fatal(err)
	}
	workerCtx, cancel := context.WithCancel(ctx)
	cancel()
	svc := &Service{logger: testLogger(), messageQueue: queue}

	svc.executeSendNowClaimWithContext(workerCtx, claim, nil)

	status := queue.GetStatus(ctx, "session-1")
	if len(status.Entries) != 1 || status.Entries[0].ID != source.ID {
		t.Fatalf("queue after cancelled claimed worker = %#v, want source %s", status.Entries, source.ID)
	}
}

func TestSendNowAcceptedClaimIsAcknowledgedAfterProcessRestart(t *testing.T) {
	ctx := context.Background()
	dbPath := t.TempDir() + "/queue.db"
	queue, db := newWorkflowTransferQueue(t, dbPath)
	source, err := queue.QueueMessageWithMetadata(
		ctx, "session-1", "task-1", "accepted prompt", "", messagequeue.QueuedByUser, false, nil, map[string]interface{}{"project_event_id": "report"},
	)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := queue.ClaimSendNow(ctx, "session-1", []messagequeue.QueuedMessage{*source})
	if err != nil {
		t.Fatal(err)
	}
	marker, ok := any(queue).(interface {
		MarkPendingSendNowClaimAccepted(context.Context, *messagequeue.SendNowClaim) error
	})
	if !ok {
		t.Fatal("message queue cannot durably mark accepted Send Now claims")
	}
	if err := marker.MarkPendingSendNowClaimAccepted(ctx, claim); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	restartedQueue, restartedDB := newWorkflowTransferQueue(t, dbPath)
	t.Cleanup(func() { _ = restartedDB.Close() })
	restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
	var consumed string
	restarted.projectQueueConsumedRecorder = func(_ context.Context, eventID, queueID string) {
		if eventID == "report" {
			consumed = queueID
		}
	}
	if err := restarted.reconcilePendingSendNowClaimsOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if consumed != source.ID {
		t.Fatalf("consumed = %q, want %q", consumed, source.ID)
	}
	if status := restartedQueue.GetStatus(ctx, "session-1"); status.Count != 0 {
		t.Fatalf("accepted Send Now source was restored after restart: %#v", status.Entries)
	}
}

func TestTransferredIdentityAwareSendNowClaimReconcilesAfterProcessRestart(t *testing.T) {
	for _, accepted := range []bool{false, true} {
		t.Run(fmt.Sprintf("accepted=%t", accepted), func(t *testing.T) {
			ctx := context.Background()
			dbPath := filepath.Join(t.TempDir(), "queue.db")
			queue, db, sourceIdentity, destinationIdentity := newIdentityWorkflowTransferQueue(t, dbPath, true)
			source, err := queue.QueueMessageWithMetadataForSession(
				ctx, sourceIdentity, "transferred prompt", "", "user", false, nil, nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			claim, err := queue.ClaimSendNowForSession(ctx, sourceIdentity, []messagequeue.QueuedMessage{*source})
			if err != nil {
				t.Fatal(err)
			}
			if accepted {
				if err := queue.MarkPendingSendNowClaimAccepted(ctx, claim); err != nil {
					t.Fatal(err)
				}
			}
			if err := queue.TransferSessionWithDurableAttachmentPreparation(
				ctx, sourceIdentity.TaskID, sourceIdentity.SessionID, destinationIdentity.SessionID, nil, nil,
			); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`DELETE FROM task_sessions WHERE id = ?`, sourceIdentity.SessionID); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			restartedQueue, restartedDB, _, _ := newIdentityWorkflowTransferQueue(t, dbPath, false)
			t.Cleanup(func() { _ = restartedDB.Close() })
			restarted := &Service{logger: testLogger(), messageQueue: restartedQueue}
			if err := restarted.reconcilePendingSendNowClaimsOnStartup(ctx); err != nil {
				t.Fatal(err)
			}
			status := restartedQueue.GetStatus(ctx, destinationIdentity.SessionID)
			if accepted && status.Count != 0 {
				t.Fatalf("accepted transferred claim restored after restart: %#v", status.Entries)
			}
			if !accepted && (len(status.Entries) != 1 || status.Entries[0].ID != source.ID) {
				t.Fatalf("unaccepted transferred claim after restart = %#v, want source %s", status.Entries, source.ID)
			}
		})
	}
}

func newIdentityWorkflowTransferQueue(
	t *testing.T,
	dbPath string,
	seed bool,
) (*messagequeue.Service, *sqlx.DB, messagequeue.QueueSessionIdentity, messagequeue.QueueSessionIdentity) {
	t.Helper()
	raw, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	raw.SetMaxOpenConns(1)
	db := sqlx.NewDb(raw, "sqlite3")
	statements := []string{
		`CREATE TABLE IF NOT EXISTS tasks (id TEXT PRIMARY KEY, archived_at TIMESTAMP, updated_at TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS task_sessions (id TEXT PRIMARY KEY, task_id TEXT NOT NULL, queue_incarnation_id TEXT NOT NULL)`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
	}
	source := messagequeue.QueueSessionIdentity{TaskID: "task-1", SessionID: "session-old", SessionIncarnationID: "incarnation-old"}
	destination := messagequeue.QueueSessionIdentity{TaskID: source.TaskID, SessionID: "session-new", SessionIncarnationID: "incarnation-new"}
	if seed {
		if _, err := db.Exec(`INSERT OR IGNORE INTO tasks (id, updated_at) VALUES (?, CURRENT_TIMESTAMP)`, source.TaskID); err != nil {
			_ = db.Close()
			t.Fatal(err)
		}
		for _, identity := range []messagequeue.QueueSessionIdentity{source, destination} {
			if _, err := db.Exec(`
				INSERT INTO task_sessions (id, task_id, queue_incarnation_id) VALUES (?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET task_id = excluded.task_id, queue_incarnation_id = excluded.queue_incarnation_id
			`, identity.SessionID, identity.TaskID, identity.SessionIncarnationID); err != nil {
				_ = db.Close()
				t.Fatal(err)
			}
		}
	}
	repo, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	return messagequeue.NewService(repo, messagequeue.DefaultMaxPerSession, testLogger()), db, source, destination
}

func TestUnknownSendNowOutcomeParksWithRecoveryBlock(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-unknown-send-now", "session-unknown-send-now", "step-1")
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	source, err := queue.QueueMessage(
		ctx, "session-unknown-send-now", "task-unknown-send-now", "unknown Send Now prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.ClaimSendNow(ctx, source.SessionID, []messagequeue.QueuedMessage{*source}); err != nil {
		t.Fatal(err)
	}

	svc := &Service{logger: testLogger(), repo: repo, messageQueue: queue}
	if err := svc.reconcilePendingSendNowClaimsOnStartup(ctx); err != nil {
		t.Fatal(err)
	}
	if status := queue.GetStatus(ctx, source.SessionID); status.Count != 0 {
		t.Fatalf("unknown Send Now claim was restored at startup: %#v", status.Entries)
	}
	claims, err := queue.ListPendingSendNowClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 1 || claims[0].Claim.Dispatch.ID == "" {
		t.Fatalf("pending Send Now claims = %#v, want one parked claim", claims)
	}
	block, err := svc.GetOpenSessionRecoveryBlock(ctx, source.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if block == nil || block.Reason != "unknown_send_now_outcome" {
		t.Fatalf("recovery block = %#v, want unknown_send_now_outcome", block)
	}
}

func TestSessionRecoveryKeepsUnsupportedSendNowClaimParked(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-send-now-recovery", "session-send-now-recovery", "step-1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	queue, db := newWorkflowTransferQueue(t, t.TempDir()+"/queue.db")
	t.Cleanup(func() { _ = db.Close() })
	svc.messageQueue = queue

	session, err := repo.GetTaskSession(ctx, "session-send-now-recovery")
	if err != nil {
		t.Fatal(err)
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	if err := repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
		ID:                 "block-send-now-recovery-supported",
		SessionID:          session.ID,
		IncarnationID:      incarnationID,
		ExpectedGeneration: 0,
		Reason:             unknownPromptOutcome,
		State:              models.RecoveryBlockOpen,
		CreatedAt:          time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
		ID:                 "block-send-now-recovery-unsupported",
		SessionID:          session.ID,
		IncarnationID:      incarnationID,
		ExpectedGeneration: 0,
		Reason:             "unknown_send_now_outcome",
		State:              models.RecoveryBlockOpen,
		CreatedAt:          time.Unix(2, 0).UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	source, err := svc.messageQueue.QueueMessage(
		ctx, session.ID, session.TaskID, "pending Send Now prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.messageQueue.ClaimSendNow(ctx, session.ID, []messagequeue.QueuedMessage{*source}); err != nil {
		t.Fatal(err)
	}

	if err := svc.resolveSessionRecoveryBlock(ctx, session.ID, "continue_from_history"); err != nil {
		t.Fatal(err)
	}
	status := svc.messageQueue.GetStatus(ctx, session.ID)
	if len(status.Entries) != 0 {
		t.Fatalf("queue after unsupported history continuation = %#v, want claim to remain parked", status.Entries)
	}
	claims, err := svc.messageQueue.ListPendingSendNowClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 1 {
		t.Fatalf("pending Send Now claims after unsupported history continuation = %#v, want one parked claim for %s", claims, source.ID)
	}
	block, err := repo.GetSessionRecoveryBlock(ctx, "block-send-now-recovery-unsupported")
	if err != nil {
		t.Fatal(err)
	}
	if block.State != models.RecoveryBlockOpen {
		t.Fatalf("unsupported recovery block state = %q, want open", block.State)
	}
	supportedBlock, err := repo.GetSessionRecoveryBlock(ctx, "block-send-now-recovery-supported")
	if err != nil {
		t.Fatal(err)
	}
	if supportedBlock.State != models.RecoveryBlockResolved {
		t.Fatalf("supported recovery block state = %q, want resolved", supportedBlock.State)
	}
}

type transientAcceptedMarkerRepository struct {
	messagequeue.Repository
	pending interface {
		ListPendingSendNowClaims(context.Context) ([]messagequeue.PendingSendNowClaim, error)
		MarkPendingSendNowClaimAccepted(context.Context, *messagequeue.SendNowClaim) error
		DeletePendingSendNowClaim(context.Context, *messagequeue.SendNowClaim) error
	}
	failures atomic.Int32
}

func (r *transientAcceptedMarkerRepository) ListPendingSendNowClaims(
	ctx context.Context,
) ([]messagequeue.PendingSendNowClaim, error) {
	return r.pending.ListPendingSendNowClaims(ctx)
}

func (r *transientAcceptedMarkerRepository) MarkPendingSendNowClaimAccepted(
	ctx context.Context,
	claim *messagequeue.SendNowClaim,
) error {
	if r.failures.Add(-1) >= 0 {
		return errors.New("accepted marker temporarily unavailable")
	}
	return r.pending.MarkPendingSendNowClaimAccepted(ctx, claim)
}

func (r *transientAcceptedMarkerRepository) DeletePendingSendNowClaim(
	ctx context.Context,
	claim *messagequeue.SendNowClaim,
) error {
	return r.pending.DeletePendingSendNowClaim(ctx, claim)
}

func TestAcceptedSendNowMarkerFailureDoesNotRestoreDeliveredPrompt(t *testing.T) {
	ctx := context.Background()
	raw, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "queue.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	baseRepo, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatal(err)
	}
	pending := baseRepo.(interface {
		ListPendingSendNowClaims(context.Context) ([]messagequeue.PendingSendNowClaim, error)
		MarkPendingSendNowClaimAccepted(context.Context, *messagequeue.SendNowClaim) error
		DeletePendingSendNowClaim(context.Context, *messagequeue.SendNowClaim) error
	})
	failingRepo := &transientAcceptedMarkerRepository{Repository: baseRepo, pending: pending}
	failingRepo.failures.Store(6)
	queue := messagequeue.NewService(failingRepo, messagequeue.DefaultMaxPerSession, testLogger())

	taskRepo := setupTestRepo(t)
	seedSession(t, taskRepo, "task-accepted-marker", "session-accepted-marker", "step-1")
	seedExecutorRunning(t, taskRepo, "session-accepted-marker", "task-accepted-marker", "exec-1")
	session, err := taskRepo.GetTaskSession(ctx, "session-accepted-marker")
	if err != nil {
		t.Fatal(err)
	}
	session.State = models.TaskSessionStateWaitingForInput
	if err := taskRepo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	agentMgr := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: taskRepo}
	svc := createTestServiceWithAgent(taskRepo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, taskRepo, testLogger(), executor.ExecutorConfig{}))
	svc.messageQueue = queue

	source, err := queue.QueueMessage(
		ctx, session.ID, session.TaskID, "accepted prompt", "", messagequeue.QueuedByUser, false, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	claim, err := queue.ClaimSendNow(ctx, session.ID, []messagequeue.QueuedMessage{*source})
	if err != nil {
		t.Fatal(err)
	}
	svc.markQueuedDispatchInFlight(session.ID, claim.Dispatch.ID)
	svc.executeSendNowClaimWithContext(ctx, claim, nil)

	if status := queue.GetStatus(ctx, session.ID); status.Count != 0 {
		t.Fatalf("accepted prompt sources were restored: %#v", status.Entries)
	}
	claims, err := queue.ListPendingSendNowClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(claims) != 0 {
		t.Fatalf("accepted claim was not acknowledged after marker failures: %#v", claims)
	}
}
