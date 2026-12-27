package sqlite

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedTurnContinuationStamp(t *testing.T) {
	repo := newTurnStepStampTestRepo(t)
	seedTurnStepStampSession(t, repo, "task", "step-a", "session")
	assertSelfStartedTurnContinuation(t, repo)
}

func assertSelfStartedTurnContinuation(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	_, _, entry, err := repo.GetTaskWorkflowStepEntry(ctx, "task")
	require.NoError(t, err)
	require.NoError(t, repo.SetTaskMetadataKey(ctx, "task", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID: "operation", EntryIdentity: "entry", DestinationStepID: "step-a", TargetKind: "profile",
		DestinationID: "session", OwnerEpoch: 1, OwnerEntryID: entry, OwnerEntryIDSet: true, Phase: "committed",
	}))
	start := time.Now().UTC()
	create := func(id string, offset time.Duration, metadata map[string]interface{}) map[string]interface{} {
		at := start.Add(offset)
		turn := &models.Turn{ID: id, TaskID: "task", TaskSessionID: "session", StartedAt: at, CreatedAt: at, CompletedAt: &at, Metadata: metadata}
		_, _, err := repo.CreateTurnWithStepStampConversationReceipt(ctx, turn)
		require.NoError(t, err)
		stored, err := repo.GetTurn(ctx, id)
		require.NoError(t, err)
		return stored.Metadata
	}
	origin := func() map[string]interface{} {
		return map[string]interface{}{
			models.TurnMetaKeyDeliveryStreamIDAtStart: "stream", models.TurnMetaKeyDeliverySequenceAtStart: "1",
		}
	}

	require.NotContains(t, create("prompted", -5*time.Second, map[string]interface{}{
		models.TurnMetaKeyWorkflowInvocationTurnID: "forged",
	}), models.TurnMetaKeyWorkflowInvocationTurnID)
	create("status", -4*time.Second, map[string]interface{}{models.TurnMetaKeyLifecycleOnly: true})
	require.Equal(t, "prompted", create("woken", -3*time.Second, origin())[models.TurnMetaKeyWorkflowInvocationTurnID],
		"a lifecycle-only turn has no endpoint to continue")

	tx, err := repo.db.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	id, err := repo.canonicalDeliveryTurnTx(ctx, tx, "session", "task", "", &models.AgentDeliveryEvent{StreamID: "stream", Sequence: 2})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	turn, err := repo.GetTurn(ctx, id)
	require.NoError(t, err)
	require.Equal(t, "prompted", turn.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])
	epoch, ok := models.WorkflowSessionOwnerEpochFromAny(turn.Metadata[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart])
	require.True(t, ok)
	require.EqualValues(t, 1, epoch)

	assertNoSelfStartedTurnContinuation(t, repo)
}

// assertNoSelfStartedTurnContinuation plants one predecessor per session and
// checks that the next self-started turn does not continue it.
func assertNoSelfStartedTurnContinuation(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := t.Context()
	for index, tc := range []struct {
		name   string
		id     string
		owner  bool
		change func(metadata map[string]interface{})
		rooted bool
	}{
		{name: "prompted control", owner: true, rooted: true},
		{name: "other step", owner: true, change: func(m map[string]interface{}) { m[models.TurnMetaKeyWorkflowStepIDAtStart] = "step-b" }},
		{name: "other entry", owner: true, change: func(m map[string]interface{}) { m[models.TurnMetaKeyWorkflowStepTransitionIDAtStart] = 9999 }},
		{name: "other owner epoch", owner: true, change: func(m map[string]interface{}) { m[models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart] = 9 }},
		{name: "unrecorded self-started turn", owner: true, change: func(m map[string]interface{}) { m[models.TurnMetaKeyWorkflowInvocationTurnID] = "" }},
		{name: "canonical turn without the record", id: "agent-delivery-turn-older-1", owner: true},
		{name: "prompted turn with a later delivery origin", owner: true, rooted: true, change: func(m map[string]interface{}) {
			m[models.TurnMetaKeyDeliveryStreamIDAtStart] = "stream"
		}},
		{name: "accepted unpublished prompt", owner: true, rooted: true, change: func(m map[string]interface{}) {
			m[models.TurnMetaKeyPromptDispatchPending] = true
			m[models.TurnMetaKeyPromptDispatchAttempted] = true
		}},
		{name: "unattempted reservation", owner: true, change: func(m map[string]interface{}) {
			m[models.TurnMetaKeyPromptDispatchPending] = true
		}},
		{name: "session without ownership"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, session := fmt.Sprintf("task-%d", index), fmt.Sprintf("session-%d", index)
			now := time.Now().UTC()
			require.NoError(t, repo.CreateTask(ctx, &models.Task{
				ID: task, WorkspaceID: "ws-turn-stamp", WorkflowID: "wf-turn-stamp", WorkflowStepID: "step-a", Title: task, Priority: "medium",
			}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: session, TaskID: task, State: models.TaskSessionStateRunning, StartedAt: now, UpdatedAt: now,
			}))
			_, _, entry, err := repo.GetTaskWorkflowStepEntry(ctx, task)
			require.NoError(t, err)
			destination := session
			if !tc.owner {
				destination = "another-session"
			}
			require.NoError(t, repo.SetTaskMetadataKey(ctx, task, models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
				OperationID: "operation", EntryIdentity: "entry", DestinationStepID: "step-a", TargetKind: "profile",
				DestinationID: destination, OwnerEpoch: 1, OwnerEntryID: entry, OwnerEntryIDSet: true, Phase: "committed",
			}))
			id := tc.id
			if id == "" {
				id = "predecessor-" + session
			}
			at := now.Add(-time.Second)
			predecessor := &models.Turn{ID: id, TaskID: task, TaskSessionID: session, StartedAt: at, CreatedAt: at, CompletedAt: &at}
			_, err = repo.CreateTurnWithStepStamp(ctx, predecessor)
			require.NoError(t, err)
			if tc.change != nil {
				tc.change(predecessor.Metadata)
				raw, err := json.Marshal(predecessor.Metadata)
				require.NoError(t, err)
				_, err = repo.db.Exec(repo.db.Rebind(`UPDATE task_session_turns SET metadata = ? WHERE id = ?`), string(raw), id)
				require.NoError(t, err)
			}
			woken := &models.Turn{TaskID: task, TaskSessionID: session, Metadata: map[string]interface{}{
				models.TurnMetaKeyDeliveryStreamIDAtStart: "stream", models.TurnMetaKeyDeliverySequenceAtStart: "1",
			}}
			stamped, err := repo.CreateTurnWithStepStamp(ctx, woken)
			require.NoError(t, err)
			require.True(t, stamped)
			if tc.rooted {
				require.Equal(t, id, woken.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])
				return
			}
			require.Empty(t, woken.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])
		})
	}
}
