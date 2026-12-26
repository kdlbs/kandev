package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowWaitBudget(t *testing.T) {
	t.Run("wait-1/75-minute_schedule_stays_within_the_read_budget", func(t *testing.T) {
		start := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
		wait := models.WorkflowWait{CreatedAt: start, Deadline: start.Add(2 * time.Hour)}
		require.Equal(t, 49, wait.EvaluationBudget())
		seventyFiveMinuteEvaluations := 1 + 15 + 15
		require.LessOrEqual(t, seventyFiveMinuteEvaluations, 32)
		require.LessOrEqual(t, seventyFiveMinuteEvaluations*32, 1024)
	})

	// @covers AC-TASKS-STEP-AUTHORITY-006.2
	t.Run("cancelled run with a pending replacement stays asleep", func(t *testing.T) {
		fixture, wait, service, update := workflowWaitEventFixture(t)
		update.ChecksState = "failure"
		update.CheckSummary = &github.CheckSummary{HeadSHA: update.HeadSHA, Display: &github.CheckDisplayObservation{
			State: "pending", Source: "rollup", ObservedAt: time.Now().UTC(),
		}}
		service.handleWorkflowWaitPRUpdate(t.Context(), update)
		entries, err := service.messageQueue.ListEntries(t.Context(), wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
		stored, err := fixture.repo.GetWorkflowWait(t.Context(), wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Empty(t, stored.ResultRef)
	})

	t.Run("confirm an ambiguous failure only with fresh checks for the same head", func(t *testing.T) {
		fixture, wait, service, update := workflowWaitEventFixture(t)
		update.Owner, update.Repo, update.ChecksState = "org", "project", "failure"
		syncAt := time.Now().UTC()
		update.LastSyncedAt = &syncAt
		state := "failure"
		client := service.githubService.(*mockGitHubService)
		pr := &github.PR{Number: update.PRNumber, RepoOwner: update.Owner, RepoName: update.Repo, State: "open", HeadSHA: "other", ObservedAt: syncAt}
		client.prFeedback = &github.PRFeedback{PR: pr, ChecksState: &state}
		require.Empty(t, service.workflowWaitCIObservation(t.Context(), update).State)
		pr.HeadSHA = update.HeadSHA
		pr.ObservedAt = syncAt.Add(-time.Second)
		require.Empty(t, service.workflowWaitCIObservation(t.Context(), update).State)
		pr.ObservedAt = syncAt
		update.GitHubHost = "github.example.org"
		pr.HTMLURL = "https://github.com/org/project/pull/42"
		require.Empty(t, service.workflowWaitCIObservation(t.Context(), update).State)
		pr.HTMLURL = "https://github.example.org/org/project/pull/42"
		pr.GitHubHost = "github.com"
		require.Empty(t, service.workflowWaitCIObservation(t.Context(), update).State)
		pr.GitHubHost = update.GitHubHost
		require.Equal(t, "failure", service.workflowWaitCIObservation(t.Context(), update).State)
		service.handleWorkflowWaitPRUpdate(t.Context(), update)
		service.handleWorkflowWaitPRUpdate(t.Context(), update)
		entries, err := service.messageQueue.ListEntries(t.Context(), wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Contains(t, entries[0].Content, "reported failure")
		stored, err := fixture.repo.GetWorkflowWait(t.Context(), wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, "ci:updated:failure", stored.ResultRef)
	})
	for _, tc := range []struct{ result, notice string }{
		{"ci:source_changed", "changed identity"},
		{"timeout", "expired"},
		{"ci:observation_budget_exhausted", "read budget"},
	} {
		t.Run(tc.result, func(t *testing.T) {
			ctx := t.Context()
			fixture, wait, service, update := workflowWaitEventFixture(t)
			switch tc.result {
			case "ci:source_changed":
				update.HeadSHA = "replacement"
			case "timeout":
				_, err := fixture.repo.DB().ExecContext(ctx, "UPDATE workflow_waits SET deadline = ? WHERE wait_id = ?", time.Now().UTC().Add(-time.Minute), wait.WaitID)
				require.NoError(t, err)
			default:
				_, err := fixture.repo.DB().ExecContext(ctx, "UPDATE workflow_waits SET evaluations = ? WHERE wait_id = ?", wait.EvaluationBudget(), wait.WaitID)
				require.NoError(t, err)
			}
			service.handleWorkflowWaitPRUpdate(ctx, update)
			service.runWorkflowWaitRecovery(ctx, mustWorkflowWaitStore(t, service))
			entries, err := service.messageQueue.ListEntries(ctx, wait.SessionID)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Contains(t, entries[0].Content, tc.notice)
			require.NotContains(t, entries[0].Content, "reported")
			stored, err := fixture.repo.GetWorkflowWait(ctx, wait.TaskID, wait.WaitID)
			require.NoError(t, err)
			require.Equal(t, tc.result, stored.ResultRef)
		})
	}
	t.Run("wait-1/changed_ci_state_delivers_one_receipt_backed_wake", func(t *testing.T) {
		fixture, wait, service, update := workflowWaitEventFixture(t)
		service.handleWorkflowWaitPRUpdate(context.Background(), update)
		service.handleWorkflowWaitPRUpdate(context.Background(), update)

		stored, err := fixture.repo.GetWorkflowWait(context.Background(), wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		receipt, receiptErr := fixture.svc.messageQueue.LookupQueueAdmissionReceipt(context.Background(), messagequeue.QueueSessionIdentity{
			TaskID: stored.TaskID, SessionID: stored.SessionID, SessionIncarnationID: stored.SessionIncarnationID,
		}, stored.QueueMessageID)
		require.NoError(t, receiptErr)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.Equal(t, "wfwait_wake_"+wait.WaitID, stored.QueueMessageID)
		require.NotNil(t, receipt)
		require.Equal(t, stored.QueueMessageID, receipt.AcceptedQueueID)
		entries, err := fixture.svc.messageQueue.ListEntries(context.Background(), wait.SessionID)
		require.NoError(t, err)
		require.Len(t, entries, 1)
		require.Equal(t, stored.QueueMessageID, entries[0].ID)
		require.Contains(t, entries[0].Content, "CI for pull request #42")
		require.Equal(t, "ci", entries[0].Metadata["workflow_wait_kind"])
		require.Contains(t, entries[0].Content, "does not complete the workflow step")

		task, err := fixture.repo.GetTask(context.Background(), wait.TaskID)
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
	})

	t.Run("wait-1/pending_question_parks_delivery_until_answered", func(t *testing.T) {
		fixture, wait, service, update := workflowWaitEventFixture(t)
		seedPendingClarificationMessage(t, fixture.repo, wait.TaskID, wait.SessionID)
		service.handleWorkflowWaitPRUpdate(context.Background(), update)

		entries, err := fixture.svc.messageQueue.ListEntries(context.Background(), wait.SessionID)
		require.NoError(t, err)
		require.Empty(t, entries)
		stored, err := fixture.repo.GetWorkflowWait(context.Background(), wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		require.Equal(t, models.WorkflowWaitStateReady, stored.State)
		receipt, receiptErr := fixture.svc.messageQueue.LookupQueueAdmissionReceipt(context.Background(), messagequeue.QueueSessionIdentity{
			TaskID: stored.TaskID, SessionID: stored.SessionID, SessionIncarnationID: stored.SessionIncarnationID,
		}, "wfwait_wake_"+wait.WaitID)
		require.NoError(t, receiptErr)
		require.Nil(t, receipt)

		pending, err := fixture.repo.FindActiveClarificationMessagesBySessionID(context.Background(), wait.SessionID)
		require.NoError(t, err)
		require.Len(t, pending, 1)
		pending[0].Metadata["status"] = "answered"
		require.NoError(t, fixture.repo.UpdateMessage(context.Background(), pending[0]))
		fixture.svc.RequestWorkflowWaitDispatch(context.Background(), wait.SessionID)

		entries, err = fixture.svc.messageQueue.ListEntries(context.Background(), wait.SessionID)
		require.NoError(t, err)
		stored, err = fixture.repo.GetWorkflowWait(context.Background(), wait.TaskID, wait.WaitID)
		require.NoError(t, err)
		receipt, receiptErr = fixture.svc.messageQueue.LookupQueueAdmissionReceipt(context.Background(), messagequeue.QueueSessionIdentity{
			TaskID: stored.TaskID, SessionID: stored.SessionID, SessionIncarnationID: stored.SessionIncarnationID,
		}, stored.QueueMessageID)
		require.NoError(t, receiptErr)
		require.Equal(t, models.WorkflowWaitStateDispatched, stored.State)
		require.NotNil(t, receipt)
		require.Equal(t, stored.QueueMessageID, receipt.AcceptedQueueID)
		require.Len(t, entries, 1)
	})
}

func workflowWaitEventFixture(
	t *testing.T,
) (*profileSwitchFixture, *models.WorkflowWait, *Service, *github.TaskPR) {
	t.Helper()
	fixture := newProfileSwitchFixture(t, models.WorkflowProfileSessionStartPolicyReuse, models.WorkflowProfileSessionEndPolicyPark)
	task, err := fixture.repo.GetTask(context.Background(), "t1")
	require.NoError(t, err)
	session, err := fixture.repo.GetTaskSession(context.Background(), fixture.current.ID)
	require.NoError(t, err)
	entry := workflowOwnerEntry(t, fixture.repo, task.ID)
	require.NoError(t, fixture.repo.SetTaskMetadataKey(context.Background(), task.ID, models.MetaKeyWorkflowSessionRoute,
		workflowOwnerRoute(task.ID, task.WorkflowStepID, session.ID, entry, 1)))
	now := time.Now().UTC().Truncate(time.Microsecond)
	turn := &models.Turn{ID: "turn-wait-budget", TaskID: task.ID, TaskSessionID: session.ID, StartedAt: now}
	_, err = fixture.repo.CreateTurnWithStepStamp(context.Background(), turn)
	require.NoError(t, err)
	baseline := &github.TaskPR{
		ID: "candidate-ci", TaskID: task.ID, PRNumber: 42, State: "open", HeadSHA: "private-head-sha",
		ChecksState: "pending", ChecksTotal: 2, ChecksPassing: 1, UpdatedAt: now,
	}
	source, err := fixture.repo.UpsertWorkflowWaitSource(context.Background(), &models.WorkflowWaitSource{
		TaskID: task.ID, WorkspaceID: task.WorkspaceID, SessionID: session.ID,
		SessionIncarnationID: session.QueueIncarnationID, Kind: "ci", CandidateRef: baseline.ID,
		SourceGeneration: baseline.HeadSHA, Label: "CI for pull request #42",
		Cursor: github.TaskPRWorkflowWaitCursor(baseline), ExpiresAt: now.Add(time.Hour),
	}, now)
	require.NoError(t, err)
	wait := &models.WorkflowWait{
		WaitID: "wait-ci-budget", TaskID: task.ID, WorkspaceID: task.WorkspaceID,
		SessionID: session.ID, SessionIncarnationID: session.QueueIncarnationID,
		WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID, EntryID: entry, OwnerEpoch: 1,
		CandidateRef: baseline.ID, Kind: "ci", SourceRef: source.SourceRef, SourceLabel: source.Label,
		SourceGeneration: source.SourceGeneration, SourceCursor: source.Cursor,
		OperationID: "register-ci-budget", PayloadDigest: "payload-ci-budget", YieldTurnID: turn.ID,
		State: models.WorkflowWaitStateRegistered, Deadline: now.Add(time.Hour),
		NextAttemptAt: now.Add(models.WorkflowWaitObservationInterval), CreatedAt: now, UpdatedAt: now,
	}
	_, inserted, err := fixture.repo.RegisterWorkflowWait(context.Background(), wait)
	require.NoError(t, err)
	require.True(t, inserted)
	updated := *baseline
	updated.ChecksState = "success"
	updated.ChecksPassing = 2
	updated.UpdatedAt = now.Add(time.Minute)
	githubService := &mockGitHubService{taskPRs: []*github.TaskPR{&updated}}
	fixture.svc.SetGitHubService(githubService)
	queueRepository, err := messagequeue.NewSQLiteRepository(fixture.repo.DBX(), fixture.repo.DBX())
	require.NoError(t, err)
	fixture.svc.messageQueue = messagequeue.NewService(queueRepository, messagequeue.DefaultMaxPerSession, testLogger())
	return fixture, wait, fixture.svc, &updated
}
