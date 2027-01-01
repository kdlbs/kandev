package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func TestWorkflowStartPromptEntryMetadataPreservesLargeIDs(t *testing.T) {
	want := messagequeue.WorkflowEntryIdentity{
		WorkflowID:          "workflow-large-entry",
		WorkflowStepID:      "step-large-entry",
		TransitionID:        1<<53 + 1,
		LifecycleGeneration: 1<<53 + 3,
	}
	encoded, err := json.Marshal(workflowStartPromptEntryMetadataValue(want))
	if err != nil {
		t.Fatalf("encode workflow entry: %v", err)
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal(encoded, &metadata); err != nil {
		t.Fatalf("decode queued metadata: %v", err)
	}
	queued := &messagequeue.QueuedMessage{Metadata: map[string]interface{}{
		metaKeyWorkflowStartPromptEntry: metadata,
	}}
	got, err := queuedWorkflowStartPromptEntry(queued)
	if err != nil {
		t.Fatalf("read queued workflow entry: %v", err)
	}
	if got == nil {
		t.Fatal("queued workflow entry = nil, want captured identity")
	}
	if *got != want {
		t.Fatalf("queued workflow entry = %+v, want %+v", *got, want)
	}
}

func TestWorkflowAsyncStartFailure_RejectsStaleAndDuplicateCallbacks(t *testing.T) {
	t.Run("move committed between ownership read and queue insertion is fenced", func(t *testing.T) {
		svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		moveBeforeInsert := &workflowStartPromptMoveBeforeInsertRepository{
			Repository: newWorkflowStartPromptSQLiteRepository(t, repo),
			beforeInsert: func() {
				task, err := repo.GetTask(ctx, "workflow-fence-task")
				if err != nil {
					t.Fatalf("get task at admission barrier: %v", err)
				}
				task.WorkflowStepID = "successor-step"
				if err := repo.UpdateTask(ctx, task); err != nil {
					t.Fatalf("commit successor move at admission barrier: %v", err)
				}
			},
		}
		svc.messageQueue = messagequeue.NewService(
			moveBeforeInsert, messagequeue.DefaultMaxPerSession, testLogger(),
		)
		svc.preserveWorkflowStartPromptAfterFailure(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
		)
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
			t.Fatalf("obsolete callback queued %d entries after the committed move", got)
		}
		agentMgr := svc.agentManager.(*mockAgentManager)
		if len(agentMgr.capturedPrompts) != 0 {
			t.Fatalf("obsolete callback dispatched %d prompts after the committed move", len(agentMgr.capturedPrompts))
		}
	})

	t.Run("leave and return to the same step is fenced", func(t *testing.T) {
		svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		svc.messageQueue = messagequeue.NewService(
			newWorkflowStartPromptSQLiteRepository(t, repo), messagequeue.DefaultMaxPerSession, testLogger(),
		)
		task, err := repo.GetTask(ctx, "workflow-fence-task")
		if err != nil {
			t.Fatalf("get task: %v", err)
		}
		task.WorkflowStepID = "successor-step"
		if err := repo.UpdateTask(ctx, task); err != nil {
			t.Fatalf("leave original step: %v", err)
		}
		task.WorkflowStepID = "workflow-fence-step"
		if err := repo.UpdateTask(ctx, task); err != nil {
			t.Fatalf("return to original step: %v", err)
		}

		svc.preserveWorkflowStartPromptAfterFailure(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
		)
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
			t.Fatalf("re-entered step accepted %d obsolete entries", got)
		}
		agentMgr := svc.agentManager.(*mockAgentManager)
		if len(agentMgr.capturedPrompts) != 0 {
			t.Fatalf("re-entered step dispatched %d obsolete prompts", len(agentMgr.capturedPrompts))
		}
	})

	t.Run("duplicate callback claims once", func(t *testing.T) {
		svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		if handled := svc.handleAgentStartFailed(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
			errors.New("startup failed"), false,
		); handled {
			t.Fatal("generic startup failure should remain owned by executor projection")
		}
		if handled := svc.handleAgentStartFailed(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
			errors.New("duplicate startup failed"), false,
		); handled {
			t.Fatal("duplicate generic startup failure should remain owned by executor projection")
		}
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 1 {
			t.Fatalf("queue count = %d, want 1 after duplicate callbacks", got)
		}
		if _, err := repo.GetTaskSession(ctx, "workflow-fence-session"); err != nil {
			t.Fatalf("session was not retained after duplicate callbacks: %v", err)
		}
	})

	t.Run("successor turn is fenced", func(t *testing.T) {
		svc, _, ctx, attemptCtx, turnID := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		svc.completeTurnIfCurrent(ctx, "workflow-fence-session", turnID)
		successorTurnID := svc.startTurnForSession(ctx, "workflow-fence-session")
		if successorTurnID == "" || successorTurnID == turnID {
			t.Fatalf("successor turn = %q, want a new turn after %q", successorTurnID, turnID)
		}
		svc.handleAgentStartFailed(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
			errors.New("stale startup failed"), false,
		)
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
			t.Fatalf("stale turn callback queued %d entries", got)
		}
	})

	t.Run("rotated execution is fenced", func(t *testing.T) {
		svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		seedExecutorRunning(t, repo, "workflow-fence-session", "workflow-fence-task", "workflow-successor-execution")
		svc.handleAgentStartFailed(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
			errors.New("superseded startup failed"), false,
		)
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
			t.Fatalf("rotated execution callback queued %d entries", got)
		}
	})

	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, *Service, *sqliterepo.Repository, context.Context, *workflowStartPromptAttempt, string)
	}{
		{
			name: "terminal session",
			mutate: func(t *testing.T, _ *Service, repo *sqliterepo.Repository, ctx context.Context, _ *workflowStartPromptAttempt, _ string) {
				if err := repo.UpdateTaskSessionState(ctx, "workflow-fence-session", models.TaskSessionStateCancelled, "cancelled"); err != nil {
					t.Fatalf("cancel session: %v", err)
				}
			},
		},
		{
			name: "archived task",
			mutate: func(t *testing.T, _ *Service, repo *sqliterepo.Repository, ctx context.Context, _ *workflowStartPromptAttempt, _ string) {
				if err := repo.ArchiveTask(ctx, "workflow-fence-task"); err != nil {
					t.Fatalf("archive task: %v", err)
				}
			},
		},
		{
			name: "superseded workflow entry",
			mutate: func(t *testing.T, _ *Service, repo *sqliterepo.Repository, ctx context.Context, _ *workflowStartPromptAttempt, _ string) {
				task, err := repo.GetTask(ctx, "workflow-fence-task")
				if err != nil {
					t.Fatalf("get task: %v", err)
				}
				task.WorkflowStepID = "successor-step"
				if err := repo.UpdateTask(ctx, task); err != nil {
					t.Fatalf("move task to successor step: %v", err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
				t, models.TaskSessionStateStarting, "workflow-fence-execution",
			)
			tc.mutate(t, svc, repo, ctx, workflowStartPromptAttemptFromContext(attemptCtx), "workflow-fence-execution")
			svc.handleAgentStartFailed(
				attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
				errors.New("stale startup failed"), false,
			)
			if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
				t.Fatalf("%s callback queued %d entries", tc.name, got)
			}
		})
	}

	t.Run("deleted task or session is fenced", func(t *testing.T) {
		svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
			t, models.TaskSessionStateStarting, "workflow-fence-execution",
		)
		if err := repo.DeleteTask(ctx, "workflow-fence-task"); err != nil {
			t.Fatalf("delete task: %v", err)
		}
		svc.handleAgentStartFailed(
			attemptCtx, "workflow-fence-task", "workflow-fence-session", "workflow-fence-execution",
			errors.New("deleted startup failed"), false,
		)
		if got := svc.messageQueue.GetStatus(ctx, "workflow-fence-session").Count; got != 0 {
			t.Fatalf("deleted task callback queued %d entries", got)
		}
	})
}

type workflowStartPromptMoveBeforeInsertRepository struct {
	messagequeue.Repository
	beforeInsert func()
	once         sync.Once
}

func newWorkflowStartPromptSQLiteRepository(t *testing.T, repo *sqliterepo.Repository) messagequeue.Repository {
	t.Helper()
	db := sqlx.NewDb(repo.DB(), "sqlite3")
	queueRepo, err := messagequeue.NewSQLiteRepository(db, db)
	if err != nil {
		t.Fatalf("create shared queue repository: %v", err)
	}
	return queueRepo
}

func (r *workflowStartPromptMoveBeforeInsertRepository) InsertForSession(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	msg *messagequeue.QueuedMessage,
	maxPerSession int,
) error {
	r.once.Do(r.beforeInsert)
	return r.Repository.InsertForSession(ctx, identity, msg, maxPerSession)
}

func (r *workflowStartPromptMoveBeforeInsertRepository) InsertForSessionWithWorkflowEntry(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entry messagequeue.WorkflowEntryIdentity,
	msg *messagequeue.QueuedMessage,
	claim *messagequeue.QueueAttachmentClaim,
	maxPerSession int,
	policy *messagequeue.AdmissionPolicy,
) error {
	r.once.Do(r.beforeInsert)
	repo, ok := r.Repository.(interface {
		InsertForSessionWithWorkflowEntry(
			context.Context,
			messagequeue.QueueSessionIdentity,
			messagequeue.WorkflowEntryIdentity,
			*messagequeue.QueuedMessage,
			*messagequeue.QueueAttachmentClaim,
			int,
			*messagequeue.AdmissionPolicy,
		) error
	})
	if !ok {
		return r.Repository.InsertForSession(ctx, identity, msg, maxPerSession)
	}
	return repo.InsertForSessionWithWorkflowEntry(ctx, identity, entry, msg, claim, maxPerSession, policy)
}

func (r *workflowStartPromptMoveBeforeInsertRepository) AutoMergeCandidateIntoAboveForSessionWithWorkflowEntry(
	ctx context.Context,
	identity messagequeue.QueueSessionIdentity,
	entry messagequeue.WorkflowEntryIdentity,
	candidate *messagequeue.QueuedMessage,
	claim *messagequeue.QueueAttachmentClaim,
	policy *messagequeue.AdmissionPolicy,
) (*messagequeue.QueuedMessage, bool, error) {
	repo, ok := r.Repository.(interface {
		AutoMergeCandidateIntoAboveForSessionWithWorkflowEntry(
			context.Context,
			messagequeue.QueueSessionIdentity,
			messagequeue.WorkflowEntryIdentity,
			*messagequeue.QueuedMessage,
			*messagequeue.QueueAttachmentClaim,
			*messagequeue.AdmissionPolicy,
		) (*messagequeue.QueuedMessage, bool, error)
	})
	if !ok {
		return nil, false, messagequeue.ErrNoMergeTarget
	}
	return repo.AutoMergeCandidateIntoAboveForSessionWithWorkflowEntry(
		ctx, identity, entry, candidate, claim, policy,
	)
}

func TestCreatedAutoStartQueueDrainsWhenTurnEndsBeforeInsert(t *testing.T) {
	svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
		t, models.TaskSessionStateRunning, "workflow-fence-execution",
	)
	attempt := workflowStartPromptAttemptFromContext(attemptCtx)
	queuedRepo := &workflowStartPromptMoveBeforeInsertRepository{
		Repository: newWorkflowStartPromptSQLiteRepository(t, repo),
		beforeInsert: func() {
			if err := repo.UpdateTaskSessionState(ctx, attempt.sessionID, models.TaskSessionStateWaitingForInput, ""); err != nil {
				t.Fatalf("complete turn before queue insert: %v", err)
			}
			if svc.drainQueuedMessageForPromptableSession(ctx, attempt.sessionID) {
				t.Fatal("pre-insert drain dispatched a message from an empty queue")
			}
		},
	}
	svc.messageQueue = messagequeue.NewService(queuedRepo, messagequeue.DefaultMaxPerSession, testLogger())
	svc.agentManager.(*mockAgentManager).isAgentRunning = true
	workerDone := make(chan struct{})
	svc.onQueuedMessageExecutionComplete = func() { close(workerDone) }

	session, err := repo.GetTaskSession(ctx, attempt.sessionID)
	if err != nil {
		t.Fatalf("load session before continuation admission: %v", err)
	}
	state := &autoStartStepPromptState{
		ctx:                 ctx,
		queueCtx:            ctx,
		taskID:              attempt.taskID,
		session:             session,
		sessionID:           attempt.sessionID,
		prompt:              "run queued workflow step",
		recordedPrompt:      "run queued workflow step",
		origin:              attempt.workflowStep,
		userMessageRecorded: true,
		handoffForQueue:     "handoff from the previous step",
		createdAdmission:    attempt,
	}
	if err := svc.queueCreatedAutoStartContinuation(state); err != nil {
		t.Fatalf("queue workflow continuation: %v", err)
	}

	select {
	case <-workerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for the post-insert guarded queue drain")
	}

	agentMgr := svc.agentManager.(*mockAgentManager)
	agentMgr.mu.Lock()
	prompts := append([]string(nil), agentMgr.capturedPrompts...)
	agentMgr.mu.Unlock()
	if len(prompts) != 1 || !strings.Contains(prompts[0], "run queued workflow step") ||
		!strings.Contains(prompts[0], "handoff from the previous step") {
		t.Fatalf("delivered prompts = %q, want queued step input and its handoff once", prompts)
	}
	if got := svc.messageQueue.GetStatus(ctx, attempt.sessionID).Count; got != 0 {
		t.Fatalf("queue count after delivery = %d, want the ready-before-insert prompt consumed", got)
	}
}

func TestQueuedWorkflowPromptRejectsMoveAfterInsertAndKeepsHandoff(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reenter bool
	}{
		{name: "move to another step"},
		{name: "leave and return to same step", reenter: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, ctx, attemptCtx, _ := newWorkflowStartPromptAttemptFixture(
				t, models.TaskSessionStateRunning, "workflow-fence-execution",
			)
			attempt := workflowStartPromptAttemptFromContext(attemptCtx)
			queued, err := svc.persistAutoStartPromptAtWorkflowEntry(
				ctx, attempt.taskID, attempt.sessionID, "stale workflow prompt", false, nil,
				attempt.workflowStep, true, nil, "handoff from the original entry", true, false,
				attempt.queueIdentity, attempt.workflowEntry,
				"",
			)
			if err != nil {
				t.Fatalf("insert workflow prompt at captured entry: %v", err)
			}
			task, err := repo.GetTask(ctx, attempt.taskID)
			if err != nil {
				t.Fatalf("load task before move: %v", err)
			}
			task.WorkflowStepID = "successor-step"
			if err := repo.UpdateTask(ctx, task); err != nil {
				t.Fatalf("move task to successor step: %v", err)
			}
			if tc.reenter {
				task.WorkflowStepID = attempt.workflowEntry.WorkflowStepID
				if err := repo.UpdateTask(ctx, task); err != nil {
					t.Fatalf("return task to original step: %v", err)
				}
			}

			taken, ok, autoRun, err := svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, attempt.queueIdentity)
			if err != nil || !ok || !autoRun {
				t.Fatalf("reserve queued workflow prompt: ok=%v autoRun=%v err=%v", ok, autoRun, err)
			}
			lock, release := svc.acquireCancelInFlightGuard(attempt.sessionID)
			lock.Lock()
			reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(
				ctx, attempt.queueIdentity, taken.ID, taken,
			)
			lock.Unlock()
			release()
			svc.executeQueuedMessageWithReservation(attempt.sessionID, taken, reservation)

			agentMgr := svc.agentManager.(*mockAgentManager)
			agentMgr.mu.Lock()
			prompts := append([]string(nil), agentMgr.capturedPrompts...)
			agentMgr.mu.Unlock()
			if len(prompts) != 0 {
				t.Fatalf("stale workflow prompts reached provider: %q", prompts)
			}
			entries := svc.messageQueue.GetStatus(ctx, attempt.sessionID).Entries
			if len(entries) != 1 || entries[0].Content != "" {
				t.Fatalf("recovered queue entries = %#v, want one handoff-only entry", entries)
			}
			if got, _ := entries[0].Metadata[messagequeue.MetadataStepHandoff].(string); got != "handoff from the original entry" {
				t.Fatalf("recovered handoff = %q, want original handoff", got)
			}
			if _, present := entries[0].Metadata[metaKeyWorkflowStartPromptEntry]; present {
				t.Fatal("recovered handoff retained the superseded workflow transition identity")
			}
			if entries[0].ID == queued.ID {
				t.Fatal("recovered handoff reused the stale workflow prompt row")
			}
		})
	}
}

func TestAdHocSelection(t *testing.T) {
	managed := &models.TaskSession{ID: "managed", AgentProfileID: "p", State: models.TaskSessionStateRunning}
	aux := &models.TaskSession{ID: "aux", IsPrimary: true, AgentProfileID: "p", State: models.TaskSessionStateRunning, UpdatedAt: time.Now(), Metadata: map[string]any{models.SessionMetaKeyAdHoc: true, models.SessionMetaKeyOrigin: models.SessionOriginTaskInitial}}
	sessions := []*models.TaskSession{aux, managed}
	if previewCurrentSession(sessions) != managed || selectReusableWorkflowSession(sessions, "p", "") != managed {
		t.Fatal("workflow preview or reuse selected the auxiliary primary")
	}
	if previewOriginalTaskSessionFromTask(nil, sessions[:1]) != nil || legacyOriginalTaskSession(sessions[:1]) != nil {
		t.Fatal("auxiliary tab claimed initial workflow target")
	}
}

func TestAdHocDestination(t *testing.T) {
	f := newSpawnBindingFixture(t)
	helper := adHocPeer(t, f)
	if err := f.svc.validateWorkflowStepPromptSession(t.Context(), "t1", helper, f.source); err == nil {
		t.Fatal("workflow prompt admitted on unrelated helper")
	}
	if _, err := f.svc.withWorkflowAutoStartAdmission(t.Context(), "t1", helper.ID); err == nil {
		t.Fatal("workflow handoff admitted on unrelated helper")
	}
}
