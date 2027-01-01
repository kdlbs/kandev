package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCompareAndSwapWorkflowEarlyStopPreservesOtherMetadata(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-early-stop", Title: "Early stop"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-early-stop", TaskID: "task-early-stop", Metadata: map[string]interface{}{"other": "kept"},
	}); err != nil {
		t.Fatal(err)
	}
	first := &models.WorkflowEarlyStopRecord{StepID: "step", EntryID: 1, TurnID: "turn-1", Pending: true}
	stored, err := repo.CompareAndSwapWorkflowEarlyStop(ctx, "session-early-stop", nil, first)
	require.NoError(t, err)
	require.True(t, stored)
	stored, err = repo.CompareAndSwapWorkflowEarlyStop(ctx, "session-early-stop", nil, first)
	require.NoError(t, err)
	require.False(t, stored, "a replay must not claim the same missing-key state")

	claimed := &models.WorkflowEarlyStopRecord{StepID: "step", EntryID: 1, TurnID: "turn-1", Count: 1}
	stored, err = repo.CompareAndSwapWorkflowEarlyStop(ctx, "session-early-stop", first, claimed)
	require.NoError(t, err)
	require.True(t, stored)
	stale := &models.WorkflowEarlyStopRecord{StepID: "step", EntryID: 1, TurnID: "turn-2", Pending: true}
	stored, err = repo.CompareAndSwapWorkflowEarlyStop(ctx, "session-early-stop", first, stale)
	require.NoError(t, err)
	require.False(t, stored)

	session, err := repo.GetTaskSession(ctx, "session-early-stop")
	require.NoError(t, err)
	require.Equal(t, "kept", session.Metadata["other"])
	got, ok := models.LoadWorkflowEarlyStopRecord(session.Metadata)
	require.True(t, ok)
	require.Equal(t, *claimed, got)
}

func TestListWorkflowEarlyStopRecipientsUsesSenderAndTurnStart(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEarlyStopRecipientSession(t, repo, "task-source", "session-source", "turn-source")
	seedEarlyStopRecipientSession(t, repo, "task-source", "session-peer", "turn-peer")
	seedEarlyStopRecipientSession(t, repo, "task-other", "session-other", "turn-other")
	start := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	for _, message := range []*models.Message{
		{ID: "before-message", TaskID: "task-source", TaskSessionID: "session-peer", TurnID: "turn-peer", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"sender_session_id": "session-source"}, CreatedAt: start.Add(-time.Second)},
		{ID: "peer-message", TaskID: "task-source", TaskSessionID: "session-peer", TurnID: "turn-peer", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"sender_session_id": "session-source"}, CreatedAt: start.Add(time.Second)},
		{ID: "other-message", TaskID: "task-other", TaskSessionID: "session-other", TurnID: "turn-other", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"sender_session_id": "session-source"}, CreatedAt: start.Add(2 * time.Second)},
		{ID: "agent-message", TaskID: "task-source", TaskSessionID: "session-peer", TurnID: "turn-peer", AuthorType: models.MessageAuthorAgent, Metadata: map[string]interface{}{"sender_session_id": "session-source"}, CreatedAt: start.Add(3 * time.Second)},
	} {
		require.NoError(t, repo.CreateMessage(ctx, message))
	}

	seedEarlyStopRecipientSession(t, repo, "task-late", "session-late", "turn-late")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "late-message", TaskID: "task-late", TaskSessionID: "session-late", TurnID: "turn-late",
		AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"sender_session_id": "session-source"},
		CreatedAt: start.Add(time.Hour),
	}))
	queueEarlyStopRecipientMessage(t, repo, "task-queued", "session-queued", "session-source")

	recipients, err := repo.ListWorkflowEarlyStopRecipients(ctx, "session-source", start)
	require.NoError(t, err)
	require.ElementsMatch(t, []models.WorkflowEarlyStopRecipient{
		{TaskID: "task-source", SessionID: "session-peer"},
		{TaskID: "task-other", SessionID: "session-other"},
		{TaskID: "task-late", SessionID: "session-late"},
		{TaskID: "task-queued", SessionID: "session-queued"},
	}, recipients)
}

func queueEarlyStopRecipientMessage(t *testing.T, repo *Repository, taskID, sessionID, senderSessionID string) {
	t.Helper()
	ctx := context.Background()
	seedEarlyStopRecipientSession(t, repo, taskID, sessionID, "turn-"+sessionID)
	queueRepo, err := messagequeue.NewSQLiteRepository(repo.db, repo.ro)
	require.NoError(t, err)
	queue := messagequeue.NewService(queueRepo, messagequeue.DefaultMaxPerSession, logger.Default())
	_, err = queue.QueueMessageWithMetadata(
		ctx, sessionID, taskID, "Please check this", "", messagequeue.QueuedByAgent, false, nil,
		map[string]interface{}{messagequeue.MetadataSenderSessionID: senderSessionID},
	)
	require.NoError(t, err)
}

func seedEarlyStopRecipientSession(t *testing.T, repo *Repository, taskID, sessionID, turnID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.GetTask(ctx, taskID); err != nil {
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, Title: taskID}))
	}
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: time.Now().UTC(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
}

func TestPostgresWorkflowEarlyStopRecipients(t *testing.T) {
	repo := openPostgresRepo(t)
	ctx := context.Background()
	seedEarlyStopRecipientSession(t, repo, "task-pg-early-stop-source", "session-pg-early-stop-source", "turn-pg-early-stop-source")
	seedEarlyStopRecipientSession(t, repo, "task-pg-early-stop-target", "session-pg-early-stop-target", "turn-pg-early-stop-target")
	started := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	queueEarlyStopRecipientMessage(t, repo, "task-pg-early-stop-queued", "session-pg-early-stop-queued", "session-pg-early-stop-source")
	require.NoError(t, repo.CreateMessage(ctx, &models.Message{
		ID: "pg-early-stop-message", TaskID: "task-pg-early-stop-target", TaskSessionID: "session-pg-early-stop-target",
		TurnID: "turn-pg-early-stop-target", AuthorType: models.MessageAuthorUser,
		Metadata:  map[string]interface{}{"sender_session_id": "session-pg-early-stop-source"},
		CreatedAt: started.Add(time.Second),
	}))
	recipients, err := repo.ListWorkflowEarlyStopRecipients(ctx, "session-pg-early-stop-source", started)
	require.NoError(t, err)
	require.ElementsMatch(t, []models.WorkflowEarlyStopRecipient{
		{TaskID: "task-pg-early-stop-target", SessionID: "session-pg-early-stop-target"},
		{TaskID: "task-pg-early-stop-queued", SessionID: "session-pg-early-stop-queued"},
	}, recipients)
}

func TestHasDirectUserMessageAfterExcludesPeerMessages(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedEarlyStopRecipientSession(t, repo, "task-early-stop-direct", "session-early-stop-direct", "turn-early-stop-direct")
	seedEarlyStopRecipientSession(t, repo, "task-early-stop-peer", "session-early-stop-peer", "turn-early-stop-peer")
	seedEarlyStopRecipientSession(t, repo, "task-early-stop-automated", "session-early-stop-automated", "turn-early-stop-automated")
	completed := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	for _, message := range []*models.Message{
		{ID: "early-stop-user-before", TaskID: "task-early-stop-direct", TaskSessionID: "session-early-stop-direct", TurnID: "turn-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{models.MessageMetaKeyDirectUserInput: true}, CreatedAt: completed.Add(-time.Second)},
		{ID: "early-stop-peer-after", TaskID: "task-early-stop-direct", TaskSessionID: "session-early-stop-direct", TurnID: "turn-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"sender_session_id": "peer"}, CreatedAt: completed.Add(time.Second)},
		{ID: "early-stop-automated-after", TaskID: "task-early-stop-direct", TaskSessionID: "session-early-stop-direct", TurnID: "turn-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"workflow_early_stop_prompt": map[string]interface{}{"kind": "continue"}}, CreatedAt: completed.Add(2 * time.Second)},
		{ID: "early-stop-subscription-after", TaskID: "task-early-stop-direct", TaskSessionID: "session-early-stop-direct", TurnID: "turn-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"agent_subscription_wake": true}, CreatedAt: completed.Add(3 * time.Second)},
		{ID: "early-stop-queued-direct-after", TaskID: "task-early-stop-direct", TaskSessionID: "session-early-stop-direct", TurnID: "turn-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{models.MessageMetaKeyDirectUserInput: true, "user_message_recorded": true}, CreatedAt: completed.Add(4 * time.Second)},
		{ID: "early-stop-other-session", TaskID: "task-early-stop-peer", TaskSessionID: "session-early-stop-peer", TurnID: "turn-early-stop-peer", AuthorType: models.MessageAuthorUser, CreatedAt: completed.Add(3 * time.Second)},
		{ID: "early-stop-automated-only", TaskID: "task-early-stop-automated", TaskSessionID: "session-early-stop-automated", TurnID: "turn-early-stop-automated", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"auto_start": true}, CreatedAt: completed.Add(4 * time.Second)},
	} {
		require.NoError(t, repo.CreateMessage(ctx, message))
	}
	found, err := repo.HasDirectUserMessageAfter(ctx, "session-early-stop-direct", completed)
	require.NoError(t, err)
	require.True(t, found)
	found, err = repo.HasDirectUserMessageAfter(ctx, "session-early-stop-peer", completed)
	require.NoError(t, err)
	require.False(t, found)
	found, err = repo.HasDirectUserMessageAfter(ctx, "session-early-stop-automated", completed)
	require.NoError(t, err)
	require.False(t, found)
}

func TestPostgresHasDirectUserMessageAfterRequiresDirectInputMarker(t *testing.T) {
	repo := openPostgresRepo(t)
	ctx := context.Background()
	seedEarlyStopRecipientSession(t, repo, "task-pg-early-stop-direct", "session-pg-early-stop-direct", "turn-pg-early-stop-direct")
	seedEarlyStopRecipientSession(t, repo, "task-pg-early-stop-automated", "session-pg-early-stop-automated", "turn-pg-early-stop-automated")
	completed := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	for _, message := range []*models.Message{
		{ID: "pg-early-stop-automated", TaskID: "task-pg-early-stop-direct", TaskSessionID: "session-pg-early-stop-direct", TurnID: "turn-pg-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"workflow_early_stop_prompt": map[string]interface{}{"kind": "continue"}}, CreatedAt: completed.Add(time.Second)},
		{ID: "pg-early-stop-subscription", TaskID: "task-pg-early-stop-direct", TaskSessionID: "session-pg-early-stop-direct", TurnID: "turn-pg-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"agent_subscription_wake": true}, CreatedAt: completed.Add(2 * time.Second)},
		{ID: "pg-early-stop-queued-user", TaskID: "task-pg-early-stop-direct", TaskSessionID: "session-pg-early-stop-direct", TurnID: "turn-pg-early-stop-direct", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{models.MessageMetaKeyDirectUserInput: true, "user_message_recorded": true}, CreatedAt: completed.Add(3 * time.Second)},
		{ID: "pg-early-stop-automated-only", TaskID: "task-pg-early-stop-automated", TaskSessionID: "session-pg-early-stop-automated", TurnID: "turn-pg-early-stop-automated", AuthorType: models.MessageAuthorUser, Metadata: map[string]interface{}{"auto_start": true}, CreatedAt: completed.Add(4 * time.Second)},
	} {
		require.NoError(t, repo.CreateMessage(ctx, message))
	}
	found, err := repo.HasDirectUserMessageAfter(ctx, "session-pg-early-stop-direct", completed)
	require.NoError(t, err)
	require.True(t, found)
	found, err = repo.HasDirectUserMessageAfter(ctx, "session-pg-early-stop-automated", completed)
	require.NoError(t, err)
	require.False(t, found)
}
