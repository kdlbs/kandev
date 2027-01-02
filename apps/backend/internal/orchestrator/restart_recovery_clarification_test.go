package orchestrator

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/clarification"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type restartSynthesizedClarificationFixture struct {
	service *Service
	repo    *sqliterepo.Repository
	session *models.TaskSession
	block   *models.SessionRecoveryBlock
	turn    *models.Turn
	answer  clarification.DetachedClarificationResume
}

func newRestartSynthesizedClarificationFixture(t *testing.T, prefix string) *restartSynthesizedClarificationFixture {
	t.Helper()
	ctx := context.Background()
	service, repo, manager, session, _ := newSilentRestoreEligibilityFixture(t, "provider-session", prefix)
	block, err := repo.GetOpenSessionRecoveryBlock(ctx, session.ID, session.QueueIncarnationID, 1)
	require.NoError(t, err)
	require.NotNil(t, block)

	now := time.Now().UTC()
	_, err = repo.DB().ExecContext(ctx, `UPDATE task_sessions SET state = ?, metadata = '{}' WHERE id = ?`,
		models.TaskSessionStateWaitingForInput, session.ID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE session_recovery_blocks
		SET reason = ?, delivery_submission_id = '', delivery_stream_id = '' WHERE id = ?`,
		durableDeliveryUnresolvedReason, block.ID)
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE agent_delivery_submissions SET state = ? WHERE id = ?`,
		models.DeliverySubmissionDispatching, prefix+"-submission")
	require.NoError(t, err)
	_, err = repo.DB().ExecContext(ctx, `UPDATE executors_running SET runtime = ? WHERE session_id = ?`,
		runtimekind.RuntimeStandalone, session.ID)
	require.NoError(t, err)

	turn := &models.Turn{
		ID: "turn-" + prefix, TaskSessionID: session.ID, TaskID: session.TaskID,
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}
	require.NoError(t, repo.CreateTurn(ctx, turn))
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "message-" + prefix, TaskSessionID: session.ID, TaskID: session.TaskID,
		TurnID: turn.ID, AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeClarificationRequest, RequestsInput: true,
		Metadata: map[string]interface{}{
			"pending_id": "pending-" + prefix, "question_id": "q1", "status": "pending",
		},
		CreatedAt: now, UpdatedAt: now,
	}))

	if stepGetter, ok := service.workflowStepGetter.(*mockStepGetter); ok {
		stepGetter.steps["step1"] = &wfmodels.WorkflowStep{
			ID: "step1", WorkflowID: "wf1", Name: "Step 1", Position: 0,
		}
	}
	if taskRepo, ok := service.taskRepo.(*mockTaskRepo); ok {
		seedMockTaskState(taskRepo, session.TaskID, v1.TaskStateInProgress)
	}
	manager.isAgentRunning = true
	manager.repoForExecutionLookup = repo
	service.turnService = &repoBackedTurnService{repo: repo}
	service.eventBus = &recordingEventBus{}
	service.sessionCeiling = newSessionCeilingController(unlimitedSessionCeiling, nil, nil)

	return &restartSynthesizedClarificationFixture{
		service: service,
		repo:    repo,
		session: session,
		block:   block,
		turn:    turn,
		answer: clarification.DetachedClarificationResume{
			TaskID: session.TaskID, SessionID: session.ID,
			PendingID: "pending-" + prefix, Question: "Which database?",
			AnswerText: "PostgreSQL", ClarificationTurnID: turn.ID,
		},
	}
}

func TestRestartSynthesizedBlockRestoresPendingClarificationWithoutPromptReplay(t *testing.T) {
	ctx := context.Background()
	f := newRestartSynthesizedClarificationFixture(t, "generic-clarification")
	inputs, err := f.service.loadSilentRestoreInputs(ctx, models.SilentRestoreCandidate{
		TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
	})
	require.NoError(t, err)
	require.NotNil(t, inputs, "a restart-synthesized generic block must enter guarded native restoration")
	require.Empty(t, inputs.block.DeliverySubmissionID)
	require.Empty(t, inputs.block.DeliveryStreamID)
	require.Equal(t, f.block.ID, inputs.block.ID)
	require.Equal(t, "generic-clarification-submission", inputs.recovery.SubmissionID)
	require.Empty(t, inputs.recovery.StreamID)

	attemptID := silentRestoreAttemptID(inputs.session.ID, inputs.recovery.IncarnationID, inputs.generation.Generation)
	attempt, err := f.service.ensureSilentRestoreAttempt(ctx, f.repo, attemptID, inputs)
	require.NoError(t, err)
	require.NotNil(t, attempt)
	require.NotNil(t, attempt.Checkpoint)

	// Until the restore commits, the open restart fence must keep clarification
	// admission closed and must not dispatch either the old prompt or the answer.
	err = f.service.ResumeDetachedClarification(ctx, f.answer)
	require.ErrorIs(t, err, ErrSessionRecoveryRequired)
	require.Empty(t, f.service.agentManager.(*mockAgentManager).capturedPromptCalls)

	commit := prepareGenericRestartSilentRestoreCommit(t, f, attempt)
	committed, err := f.repo.CommitSilentRestore(ctx, commit)
	require.NoError(t, err)
	require.True(t, committed)

	resolved, err := f.repo.GetSessionRecoveryBlock(ctx, f.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockResolved, resolved.State)
	require.Equal(t, models.SilentRestoreAction, resolved.AuthorizedAction)
	require.Empty(t, resolved.DeliverySubmissionID)
	require.Empty(t, resolved.DeliveryStreamID)

	original, err := f.repo.GetAgentDeliverySubmission(ctx, "generic-clarification-submission")
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionInterruptedUnknown, original.State)
	require.Equal(t, []byte("original prompt"), original.Payload)
	require.Zero(t, original.TerminalSequence)

	require.NoError(t, f.service.ResumeDetachedClarification(ctx, f.answer))
	manager := f.service.agentManager.(*mockAgentManager)
	manager.mu.Lock()
	prompts := append([]string(nil), manager.capturedPrompts...)
	manager.mu.Unlock()
	require.Len(t, prompts, 1, "only the clarification answer may be dispatched")
	require.Contains(t, prompts[0], "PostgreSQL")
	require.NotContains(t, prompts[0], "original prompt")
}

func TestRestartSynthesizedBlockRunsSilentRestoreLaunchWithoutPrompt(t *testing.T) {
	ctx := context.Background()
	f := newRestartSynthesizedClarificationFixture(t, "generic-launch")
	manager := f.service.agentManager.(*mockAgentManager)
	var launched []*executor.LaunchAgentRequest
	manager.launchAgentFunc = func(launchCtx context.Context, request *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		launched = append(launched, request)
		require.True(t, request.RestartSynthesizedRestore)
		require.Empty(t, request.InterruptedSubmissionID)
		require.Empty(t, request.InterruptedStreamID)
		require.EqualValues(t, 2, request.DeliveryHarnessGeneration)
		require.EqualValues(t, 1, request.InterruptedHarnessGeneration)
		require.Empty(t, request.TaskDescription)
		require.NotNil(t, request.OnExecutionAllocated)
		require.NoError(t, request.OnExecutionAllocated(launchCtx, request.CandidateExecutionID))
		require.NoError(t, f.repo.UpsertExecutorRunning(launchCtx, &models.ExecutorRunning{
			ID: request.CandidateExecutionID, TaskID: f.session.TaskID, SessionID: f.session.ID,
			AgentExecutionID: request.CandidateExecutionID, ResumeToken: "provider-session", Resumable: true, Status: "ready",
		}))
		return &executor.LaunchAgentResponse{AgentExecutionID: request.CandidateExecutionID}, nil
	}
	manager.startAgentProcessFunc = func(startCtx context.Context, executionID string) error {
		attemptID := executor.ResumeAttemptIDFromContext(startCtx)
		require.NotEmpty(t, attemptID)
		manager.mu.Lock()
		manager.isAgentRunning = true
		manager.mu.Unlock()
		f.service.handleAgentBootReady(startCtx, watcher.AgentEventData{
			TaskID: f.session.TaskID, SessionID: f.session.ID,
			AgentExecutionID: executionID, AttemptID: attemptID,
		})
		return nil
	}
	manager.rowLivenessFn = func(row *models.ExecutorRunning) models.ProcessLiveness {
		if row.AgentExecutionID == "generic-launch-execution" {
			return models.ProcessLivenessDead
		}
		return models.ProcessLivenessAlive
	}
	manager.getACPSessionIDForSessionFunc = func(string) (string, bool) { return "provider-session", true }

	err := f.service.restoreSilentRestartCandidate(ctx, f.repo, models.SilentRestoreCandidate{
		TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
	})
	require.NoError(t, err)
	require.Len(t, launched, 1)
	require.Empty(t, manager.capturedPromptCalls)

	resolved, err := f.repo.GetSessionRecoveryBlock(ctx, f.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockResolved, resolved.State)
	require.Equal(t, models.SilentRestoreAction, resolved.AuthorizedAction)
	require.Empty(t, resolved.DeliverySubmissionID)
	require.Empty(t, resolved.DeliveryStreamID)
	current, err := f.repo.GetCurrentHarnessSessionGeneration(ctx, f.session.ID, f.session.QueueIncarnationID)
	require.NoError(t, err)
	require.EqualValues(t, 2, current.Generation)
	require.Equal(t, "provider-session", current.NativeSessionID)
	require.NoError(t, f.service.ResumeDetachedClarification(ctx, f.answer))
	manager.mu.Lock()
	prompts := append([]string(nil), manager.capturedPrompts...)
	manager.mu.Unlock()
	require.Len(t, prompts, 1)
	require.Contains(t, prompts[0], "PostgreSQL")
}

func TestWaitForDetachedResumeJoinsRestartRestore(t *testing.T) {
	ctx := context.Background()
	f := newRestartSynthesizedClarificationFixture(t, "wait-joins-restore")
	f.service.recoveryLifecycleCtx = ctx
	queue := f.service.restartRestoreScheduler(ctx)
	defer queue.stop()

	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseRestore := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseRestore()
	var restoreCalls int
	candidate := models.SilentRestoreCandidate{
		TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
	}
	job := queue.submit(candidate, func(jobCtx context.Context, _ models.SilentRestoreCandidate) error {
		restoreCalls++
		close(started)
		select {
		case <-release:
		case <-jobCtx.Done():
			return jobCtx.Err()
		}
		resolved, err := f.repo.ResolveSessionRecoveryBlock(jobCtx, f.block.ID, "silent_restore", time.Now().UTC())
		if err != nil {
			return err
		}
		if !resolved {
			return errors.New("test restore did not resolve the recovery block")
		}
		return nil
	})
	<-started

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID)
	}()
	select {
	case err := <-waitDone:
		t.Fatalf("restore wait returned before the shared job completed: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	releaseRestore()
	require.NoError(t, <-waitDone)
	require.Equal(t, 1, restoreCalls, "answer wait must join the already queued restore")
	select {
	case <-job.done:
	default:
		t.Fatal("shared restore job did not finish")
	}

	require.NoError(t, f.service.ResumeDetachedClarification(ctx, f.answer))
	manager := f.service.agentManager.(*mockAgentManager)
	manager.mu.Lock()
	prompts := append([]string(nil), manager.capturedPrompts...)
	manager.mu.Unlock()
	require.Len(t, prompts, 1)
	require.Contains(t, prompts[0], "PostgreSQL")
}

func TestWaitForDetachedResumeWithoutBlock(t *testing.T) {
	ctx := context.Background()
	f := newRestartSynthesizedClarificationFixture(t, "wait-without-block")
	resolved, err := f.repo.ResolveSessionRecoveryBlock(ctx, f.block.ID, "test", time.Now().UTC())
	require.NoError(t, err)
	require.True(t, resolved)
	f.service.recoveryLifecycleCtx = ctx

	require.NoError(t, f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID))
	require.Nil(t, f.service.silentRestoreQueue, "a session without a block must not schedule restoration")
}

func TestWaitForDetachedResumeReportsRecoveryRequired(t *testing.T) {
	t.Run("failed restore keeps the block closed", func(t *testing.T) {
		ctx := context.Background()
		f := newRestartSynthesizedClarificationFixture(t, "wait-fails")
		f.service.recoveryLifecycleCtx = ctx
		queue := f.service.restartRestoreScheduler(ctx)
		defer queue.stop()

		started := make(chan struct{})
		release := make(chan struct{})
		job := queue.submit(models.SilentRestoreCandidate{
			TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
		}, func(context.Context, models.SilentRestoreCandidate) error {
			close(started)
			<-release
			return errors.New("test restore failure")
		})
		<-started

		waitDone := make(chan error, 1)
		go func() {
			waitDone <- f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID)
		}()
		select {
		case err := <-waitDone:
			t.Fatalf("wait returned before the restore finished: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
		close(release)
		require.ErrorIs(t, <-waitDone, clarification.ErrClarificationSessionRecoveryRequired)
		<-job.done
	})

	t.Run("session cannot be restored", func(t *testing.T) {
		ctx := context.Background()
		f := newRestartSynthesizedClarificationFixture(t, "wait-ineligible")
		f.service.recoveryLifecycleCtx = ctx
		_, err := f.repo.DB().ExecContext(ctx, `UPDATE task_sessions SET route_state = 'unavailable' WHERE id = ?`, f.session.ID)
		require.NoError(t, err)

		require.ErrorIs(t,
			f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID),
			clarification.ErrClarificationSessionRecoveryRequired,
		)
		require.Nil(t, f.service.silentRestoreQueue, "an ineligible session must not queue a restore")
	})

	t.Run("expired wait leaves the restore running", func(t *testing.T) {
		f := newRestartSynthesizedClarificationFixture(t, "wait-expires")
		f.service.recoveryLifecycleCtx = context.Background()
		queue := f.service.restartRestoreScheduler(context.Background())
		defer queue.stop()

		started := make(chan struct{})
		release := make(chan struct{})
		job := queue.submit(models.SilentRestoreCandidate{
			TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
		}, func(jobCtx context.Context, _ models.SilentRestoreCandidate) error {
			close(started)
			<-release
			return jobCtx.Err()
		})
		<-started

		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		require.ErrorIs(t,
			f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID),
			context.DeadlineExceeded,
		)
		require.NoError(t, job.ctx.Err(), "the request deadline must not cancel the shared restore")
		close(release)
		<-job.done
		require.NoError(t, job.err)
	})
}

func TestWaitForDetachedResumeUsesPromptAdmission(t *testing.T) {
	ctx := context.Background()
	service, manager, block, submission, _, _ := nativeResumeFixture(t, "unknown_prompt_outcome", false, false)
	repo := service.repo.(*sqliterepo.Repository)
	require.NoError(t, repo.SetSessionMetadataKey(ctx, submission.SessionID, models.SessionMetaKeyAgentDeliveryRecovery, nil))
	_, err := repo.DB().ExecContext(ctx, `UPDATE session_recovery_blocks SET delivery_stream_id = '' WHERE id = ?`, block.ID)
	require.NoError(t, err)
	running, err := repo.GetExecutorRunningBySessionID(ctx, submission.SessionID)
	require.NoError(t, err)
	service.agentManager = &loadedNativeProofTestManager{&nativeProofTestManager{
		nativeResumeTestManager: manager,
		proof: func(context.Context, string) (*models.NativeResumeDeliveryEvidence, error) {
			return &models.NativeResumeDeliveryEvidence{
				SessionID: submission.SessionID, IncarnationID: submission.IncarnationID,
				HarnessGeneration: submission.HarnessGeneration, NativeSessionID: "native-conversation",
				ExecutionID: running.AgentExecutionID, StreamID: block.DeliveryStreamID,
				Submissions: []models.NativeResumeSubmissionEvidence{{
					ID: submission.ID, HarnessGeneration: submission.HarnessGeneration,
					PayloadHash: submission.PayloadHash, StreamID: block.DeliveryStreamID,
				}},
			}, nil
		},
	}}

	require.NoError(t, service.WaitForDetachedClarification(ctx, "task1", submission.SessionID))
	require.NoError(t, service.checkSessionRecoveryBlock(ctx, submission.SessionID), "prompt admission accepts the same session")
	require.Nil(t, service.silentRestoreQueue, "loaded native evidence must not queue another restore")
}

func TestWaitForDetachedResumeKeepsLookupErrors(t *testing.T) {
	f := newRestartSynthesizedClarificationFixture(t, "wait-lookup")
	f.service.recoveryLifecycleCtx = context.Background()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := f.service.WaitForDetachedClarification(ctx, f.session.TaskID, f.session.ID)
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, clarification.ErrClarificationSessionRecoveryRequired)
}

func TestRestartSynthesizedBlockMatchingRejectsBoundOrIncompleteRecovery(t *testing.T) {
	now := time.Now().UTC()
	recovery := models.AgentDeliveryRecovery{
		Phase: models.AgentDeliveryRecoveryUncertain, Revision: 1,
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1,
		SubmissionID: "canonical-submission", StreamID: "", UpdatedAt: now,
	}
	block := &models.SessionRecoveryBlock{
		ID: "restart-block", SessionID: "session", IncarnationID: "incarnation",
		ExpectedGeneration: 1, Reason: durableDeliveryUnresolvedReason,
		State: models.RecoveryBlockOpen, ConsumerReference: agentDeliveryConsumer,
	}
	require.True(t, silentRestoreBlockMatches(block, recovery))
	require.True(t, silentRestoreRestartSynthesizedBlockMatches(block, recovery))

	for name, mutate := range map[string]func(*models.SessionRecoveryBlock, *models.AgentDeliveryRecovery){
		"block submission identity": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.DeliverySubmissionID = "canonical-submission"
		},
		"block stream identity": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.DeliveryStreamID = "foreign-stream"
		},
		"block reason": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.Reason = "unknown_prompt_outcome"
		},
		"block id": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.ID = ""
		},
		"block session": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.SessionID = "other-session"
		},
		"block incarnation": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.IncarnationID = "other-incarnation"
		},
		"block generation": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.ExpectedGeneration = 2
		},
		"block state": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.State = models.RecoveryBlockResolved
		},
		"block consumer": func(b *models.SessionRecoveryBlock, _ *models.AgentDeliveryRecovery) {
			b.ConsumerReference = "workspace"
		},
		"recovery submission": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.SubmissionID = ""
		},
		"recovery stream": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.StreamID = "invented-stream"
		},
		"recovery session": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.SessionID = "other-session"
		},
		"recovery incarnation": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.IncarnationID = "other-incarnation"
		},
		"recovery generation": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.HarnessGeneration = 2
		},
		"recovery phase": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.Phase = models.AgentDeliveryRecoveryRestored
		},
		"recovery execution": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.AgentExecutionID = "old-execution"
		},
		"recovery prompt generation": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.PromptGeneration = 1
		},
		"recovery history gap": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.HistoryGap = &models.AgentDeliveryHistoryGap{FirstSequence: 1, LastSequence: 2}
		},
		"recovery reconstruction": func(_ *models.SessionRecoveryBlock, r *models.AgentDeliveryRecovery) {
			r.Reconstruction = &models.AgentDeliveryReconstructionProvenance{PayloadHash: "hash"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutatedBlock, mutatedRecovery := *block, recovery
			mutate(&mutatedBlock, &mutatedRecovery)
			require.False(t, silentRestoreBlockMatches(&mutatedBlock, mutatedRecovery))
		})
	}
}

func TestRestartSynthesizedRecoveryFailsClosedWithoutCanonicalSubmission(t *testing.T) {
	for _, scenario := range []string{"missing", "terminal"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			f := newRestartSynthesizedClarificationFixture(t, "generic-missing-"+scenario)
			if scenario == "missing" {
				_, err := f.repo.DB().ExecContext(ctx, `DELETE FROM agent_delivery_submissions WHERE id = ?`,
					"generic-missing-"+scenario+"-submission")
				require.NoError(t, err)
			} else {
				_, err := f.repo.DB().ExecContext(ctx, `UPDATE agent_delivery_submissions SET state = ? WHERE id = ?`,
					models.DeliverySubmissionCompleted, "generic-missing-"+scenario+"-submission")
				require.NoError(t, err)
			}
			inputs, err := f.service.loadSilentRestoreInputs(ctx, models.SilentRestoreCandidate{
				TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
			})
			require.NoError(t, err)
			require.Nil(t, inputs)
			err = f.service.ResumeDetachedClarification(ctx, f.answer)
			require.ErrorIs(t, err, ErrSessionRecoveryRequired)
			require.Empty(t, f.service.agentManager.(*mockAgentManager).capturedPromptCalls)
			open, err := f.repo.GetSessionRecoveryBlock(ctx, f.block.ID)
			require.NoError(t, err)
			require.Equal(t, models.RecoveryBlockOpen, open.State)
		})
	}
}

func TestRestartSynthesizedRecoveryFailsClosedWhenBlockBecomesUnknownOutcome(t *testing.T) {
	ctx := context.Background()
	f := newRestartSynthesizedClarificationFixture(t, "generic-changed")
	inputs, err := f.service.loadSilentRestoreInputs(ctx, models.SilentRestoreCandidate{
		TaskID: f.session.TaskID, SessionID: f.session.ID, WorkspaceID: "ws1",
	})
	require.NoError(t, err)
	require.NotNil(t, inputs)
	attemptID := silentRestoreAttemptID(inputs.session.ID, inputs.recovery.IncarnationID, inputs.generation.Generation)
	attempt, err := f.service.ensureSilentRestoreAttempt(ctx, f.repo, attemptID, inputs)
	require.NoError(t, err)
	require.NotNil(t, attempt)
	commit := prepareGenericRestartSilentRestoreCommit(t, f, attempt)

	_, err = f.repo.DB().ExecContext(ctx, `UPDATE session_recovery_blocks
		SET reason = ?, delivery_submission_id = ?, delivery_stream_id = ? WHERE id = ?`,
		"unknown_prompt_outcome", "foreign-submission", "foreign-stream", f.block.ID)
	require.NoError(t, err)
	committed, err := f.repo.CommitSilentRestore(ctx, commit)
	require.NoError(t, err)
	require.False(t, committed, "a fence that gained unknown delivery identities cannot resolve as restart-synthesized")

	err = f.service.ResumeDetachedClarification(ctx, f.answer)
	require.ErrorIs(t, err, ErrSessionRecoveryRequired)
	require.Empty(t, f.service.agentManager.(*mockAgentManager).capturedPromptCalls)
	current, err := f.repo.GetSessionRecoveryBlock(ctx, f.block.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockOpen, current.State)
	require.Equal(t, "foreign-submission", current.DeliverySubmissionID)
	require.Equal(t, "foreign-stream", current.DeliveryStreamID)
	original, err := f.repo.GetAgentDeliverySubmission(ctx, "generic-changed-submission")
	require.NoError(t, err)
	require.Equal(t, models.DeliverySubmissionDispatching, original.State)
}

func prepareGenericRestartSilentRestoreCommit(
	t *testing.T,
	f *restartSynthesizedClarificationFixture,
	attempt *models.RestoreAttempt,
) *models.SilentRestoreCommit {
	t.Helper()
	ctx := context.Background()
	allocated := *attempt.Checkpoint
	allocated.CandidateExecutionID = "generic-clarification-candidate"
	allocated.Stage = models.SilentRestoreStageCandidateAllocated
	changed, err := f.repo.CompareAndSwapSilentRestoreCheckpoint(ctx, attempt.ID, *attempt.Checkpoint, allocated)
	require.NoError(t, err)
	require.True(t, changed)
	launching := allocated
	launching.Stage = models.SilentRestoreStageCandidateLaunching
	changed, err = f.repo.CompareAndSwapSilentRestoreCheckpoint(ctx, attempt.ID, allocated, launching)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoError(t, f.repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: f.session.ID, SessionID: f.session.ID, TaskID: f.session.TaskID,
		ExecutorID: "executor-silent-restore", AgentExecutionID: launching.CandidateExecutionID, Status: "running",
	}))
	now := time.Now().UTC()
	next := launching.SourceGeneration
	next.Generation++
	next.PredecessorGeneration = launching.SourceGeneration.Generation
	next.CreationReason = silentRestartRestoredCreationReason
	next.CreatedAt, next.CommittedAt = now, now
	return &models.SilentRestoreCommit{
		AttemptID: attempt.ID, Checkpoint: launching, Generation: next, CompletedAt: now,
	}
}
