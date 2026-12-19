package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

type lateSubagentRepoHandle struct {
	database string
	path     string
	repo     *Repository
}

func newLateSubagentRepo(t *testing.T, database string) *lateSubagentRepoHandle {
	t.Helper()
	handle := &lateSubagentRepoHandle{database: database}
	if database == "postgres" {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		repo, err := NewWithDB(db, db, nil)
		require.NoError(t, err)
		handle.repo = repo
		return handle
	}
	handle.path = filepath.Join(t.TempDir(), "late-subagent.db")
	raw, err := internaldb.OpenSQLite(handle.path)
	require.NoError(t, err)
	databaseConn := sqlx.NewDb(raw, "sqlite3")
	repo, err := NewWithDB(databaseConn, databaseConn, nil)
	require.NoError(t, err)
	handle.repo = repo
	t.Cleanup(func() { _ = databaseConn.Close() })
	return handle
}

func (h *lateSubagentRepoHandle) reopen(t *testing.T) *Repository {
	t.Helper()
	if h.database != "sqlite" {
		return NewWithInitializedDB(h.repo.db, h.repo.db, nil)
	}
	raw, err := internaldb.OpenSQLite(h.path)
	require.NoError(t, err)
	databaseConn := sqlx.NewDb(raw, "sqlite3")
	repo, err := NewWithDB(databaseConn, databaseConn, nil)
	require.NoError(t, err)
	h.repo = repo
	t.Cleanup(func() { _ = databaseConn.Close() })
	return repo
}

func seedLateSubagentTurn(t *testing.T, repo *Repository, sessionID, turnID string, started time.Time, completed bool) {
	t.Helper()
	require.NoError(t, repo.CreateTurn(context.Background(), &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: "delivery-fixture-task-" + sessionID,
		StartedAt: started, CreatedAt: started, UpdatedAt: started,
	}))
	if completed {
		require.NoError(t, repo.CompleteTurn(context.Background(), turnID))
	}
}

func seedLateSubagentInvocation(
	t *testing.T,
	repo *Repository,
	sessionID, executionID, callID, turnID string,
) {
	t.Helper()
	now := time.Now().UTC()
	var turn *string
	if turnID != "" {
		turn = &turnID
	}
	require.NoError(t, repo.UpsertSubagentContext(context.Background(), &models.SubagentContext{
		TaskSessionID: sessionID, TaskID: "delivery-fixture-task-" + sessionID,
		ToolCallID: callID, AgentExecutionID: executionID, TurnID: turn,
		Source: subagentContextSourceLive, ObservedAt: now, UpdatedAt: now,
	}))
}

func ensureLateSubagentDeliveryOwner(t *testing.T, repo *Repository, event *models.AgentDeliveryEvent) {
	t.Helper()
	ctx := context.Background()
	var generationCount int
	require.NoError(t, repo.db.Get(&generationCount, repo.db.Rebind(`
		SELECT COUNT(*) FROM harness_session_generations WHERE session_id = ? AND incarnation_id = ?`),
		event.SessionID, event.IncarnationID))
	if generationCount == 0 {
		now := time.Now().UTC()
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: event.SessionID, IncarnationID: event.IncarnationID, Generation: 1,
			NativeSessionID: "native-" + event.SessionID, CreationReason: "test",
			CreatedAt: now, CommittedAt: now,
		}))
	}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-late-" + event.SessionID, SessionID: event.SessionID, TaskID: event.TaskID,
		ExecutorID: "executor-late", AgentExecutionID: event.ExecutionID, Status: "running",
	}))
}

func lateSubagentProjectionEvent(
	t *testing.T,
	sessionID, executionID, streamID string,
	sequence int64,
	agent streams.AgentEvent,
) *models.AgentDeliveryEvent {
	t.Helper()
	payload, err := json.Marshal(agent)
	require.NoError(t, err)
	return &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: "late-incarnation", TaskID: "delivery-fixture-task-" + sessionID,
		ExecutionID: executionID, OwnerGeneration: 1, ExpectedStreamID: streamID,
		HarnessGeneration: 1, StreamID: streamID, Sequence: sequence,
		EventType: agent.Type, Payload: payload, ReceivedAt: time.Now().UTC(),
	}
}

func projectLateSubagentEvent(t *testing.T, repo *Repository, event *models.AgentDeliveryEvent) (models.CanonicalAgentDeliveryProjectionResult, *models.ConversationMutationReceipt) {
	t.Helper()
	ctx := context.Background()
	ensureLateSubagentDeliveryOwner(t, repo, event)
	_, err := repo.ReceiveAgentDeliveryEvent(ctx, event, event.Sequence)
	require.NoError(t, err)
	result, receipt, err := repo.ProjectCanonicalAgentDeliveryEventsWithReceipt(
		ctx, []*models.AgentDeliveryEvent{event}, []*models.AgentDeliveryEffect{nil},
	)
	require.NoError(t, err)
	require.Len(t, result, 1)
	return result[0], receipt
}

func lateSubagentTurnCount(t *testing.T, repo *Repository, sessionID string) int {
	t.Helper()
	var count int
	require.NoError(t, repo.db.Get(&count, repo.db.Rebind(
		`SELECT COUNT(*) FROM task_session_turns WHERE task_session_id = ?`), sessionID))
	return count
}

func lateSubagentInboxState(t *testing.T, repo *Repository, streamID string, sequence int64) (payload []byte, canonicalID string, projected bool) {
	t.Helper()
	var projectedAt *time.Time
	require.NoError(t, repo.db.QueryRowx(repo.db.Rebind(`
		SELECT payload, canonical_message_id, projected_at FROM agent_delivery_inbox
		WHERE stream_id = ? AND sequence = ?`), streamID, sequence).Scan(&payload, &canonicalID, &projectedAt))
	return payload, canonicalID, projectedAt != nil
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.1, AC-AGENTS-BACKGROUND-WORK-002.2, AC-AGENTS-BACKGROUND-WORK-002.4
func TestLateSubagentProjection(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres"} {
		t.Run(database, func(t *testing.T) {
			t.Run("proven origin persists once without a new turn", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-subagent-origin"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-2 * time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Hour), false)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "successor-before", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-b",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
					Content: "successor transcript",
				}))
				turnsBefore := lateSubagentTurnCount(t, repo, sessionID)
				bBefore, err := repo.ListMessages(ctx, sessionID)
				require.NoError(t, err)

				streamID := "late-origin-stream"
				reasoning := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 1, streams.AgentEvent{
					Type: streams.EventTypeReasoning, ReasoningText: "child reasoning",
					ParentToolCallID:       "launch-a",
					CanonicalMessageBaseID: "child-reason", CanonicalMessageID: "child-reason",
				})
				reasoningResult, reasoningReceipt := projectLateSubagentEvent(t, repo, reasoning)
				require.NotEmpty(t, reasoningResult.CanonicalMessageID)
				require.False(t, reasoningResult.Appended)
				require.NotNil(t, reasoningReceipt)
				require.True(t, reasoningReceipt.Complete)
				require.Len(t, reasoningReceipt.Operations, 1)
				require.Equal(t, models.ConversationEntityMessage, reasoningReceipt.Operations[0].Entity)
				require.Equal(t, reasoningResult.CanonicalMessageID, reasoningReceipt.Operations[0].ID)
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))
				turnB, err := repo.GetTurn(ctx, "turn-b")
				require.NoError(t, err)
				require.Nil(t, turnB.CompletedAt)
				afterReasoning, err := repo.ListMessages(ctx, sessionID)
				require.NoError(t, err)
				require.Len(t, afterReasoning, len(bBefore)+1, "only the child row is added")
				require.Equal(t, "successor transcript", messageContent(afterReasoning, "successor-before"))

				reasoningMessage, err := repo.GetMessage(ctx, reasoningResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-a", reasoningMessage.TurnID)
				require.Equal(t, models.MessageTypeThinking, reasoningMessage.Type)
				require.Equal(t, "child reasoning", reasoningMessage.Metadata["thinking"])
				require.Equal(t, "launch-a", reasoningMessage.Metadata["parent_tool_call_id"])

				text := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 2, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "child says",
					ParentToolCallID:       "launch-a",
					CanonicalMessageBaseID: "child-text", CanonicalMessageID: "child-text",
				})
				textResult, textReceipt := projectLateSubagentEvent(t, repo, text)
				require.NotEmpty(t, textResult.CanonicalMessageID)
				require.NotNil(t, textReceipt)
				require.Len(t, textReceipt.Operations, 1)
				textMessage, err := repo.GetMessage(ctx, textResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-a", textMessage.TurnID)
				require.Equal(t, "child says", textMessage.Content)
				require.Equal(t, "launch-a", textMessage.Metadata["parent_tool_call_id"])
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))

				// Appending child chunks stays on the same owner row and never touches B.
				more := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 3, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: " again",
					ParentToolCallID:       "launch-a",
					CanonicalMessageBaseID: "child-text", CanonicalMessageID: "child-text",
				})
				moreResult, moreReceipt := projectLateSubagentEvent(t, repo, more)
				require.Equal(t, textResult.CanonicalMessageID, moreResult.CanonicalMessageID)
				require.True(t, moreResult.Appended)
				require.NotNil(t, moreReceipt)
				textMessage, err = repo.GetMessage(ctx, textResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "child says again", textMessage.Content)
				require.Equal(t, "turn-a", textMessage.TurnID)

				// A batched child delivery merges only within its own owner.
				batch := []*models.AgentDeliveryEvent{
					lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 4, streams.AgentEvent{
						Type: streams.EventTypeReasoning, ReasoningText: "batched ",
						ParentToolCallID:       "launch-a",
						CanonicalMessageBaseID: "child-reason-batch", CanonicalMessageID: "child-reason-batch",
					}),
					lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 5, streams.AgentEvent{
						Type: streams.EventTypeReasoning, ReasoningText: "reasoning",
						ParentToolCallID:       "launch-a",
						CanonicalMessageBaseID: "child-reason-batch", CanonicalMessageID: "child-reason-batch",
					}),
				}
				for _, event := range batch {
					ensureLateSubagentDeliveryOwner(t, repo, event)
					inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, event.Sequence)
					require.NoError(t, err)
					require.True(t, inserted)
				}
				batchResults, batchReceipt, err := repo.ProjectCanonicalAgentDeliveryEventsWithReceipt(
					ctx, batch, make([]*models.AgentDeliveryEffect, len(batch)),
				)
				require.NoError(t, err)
				require.Len(t, batchResults, 2)
				require.Equal(t, batchResults[0].CanonicalMessageID, batchResults[1].CanonicalMessageID)
				require.False(t, batchResults[0].Appended)
				require.True(t, batchResults[1].Appended)
				require.NotNil(t, batchReceipt)
				require.Len(t, batchReceipt.Operations, 1)
				batchMessage, err := repo.GetMessage(ctx, batchResults[0].CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "batched reasoning", batchMessage.Metadata["thinking"])
				require.Equal(t, "turn-a", batchMessage.TurnID)
				require.Equal(t, "launch-a", batchMessage.Metadata["parent_tool_call_id"])
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))
				cursor, err := repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, err)
				require.EqualValues(t, 5, cursor.ReceivedSequence)
				require.EqualValues(t, 5, cursor.ProjectedSequence)

				// Replay after reopening storage does not repeat the write or open a turn.
				reopened := handle.reopen(t)
				duplicateResult, duplicateReceipt := projectLateSubagentEvent(t, reopened, reasoning)
				require.True(t, duplicateResult.AlreadyProjected)
				require.Equal(t, reasoningResult.CanonicalMessageID, duplicateResult.CanonicalMessageID)
				require.Nil(t, duplicateReceipt)
				duplicateMessage, err := reopened.GetMessage(ctx, reasoningResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "child reasoning", duplicateMessage.Metadata["thinking"])
				require.Equal(t, "turn-a", duplicateMessage.TurnID)
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, reopened, sessionID))
				successorAfter, err := reopened.GetMessage(ctx, "successor-before")
				require.NoError(t, err)
				require.Equal(t, "successor transcript", successorAfter.Content)
				require.Equal(t, "turn-b", successorAfter.TurnID)
			})

			t.Run("execution scoping and successor preservation", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-subagent-execution"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-3 * time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Hour), false)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				seedLateSubagentInvocation(t, repo, sessionID, "exec-b", "launch-a", "turn-b")
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "successor-message", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-b",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
					Content: "successor owned content",
				}))
				turnsBefore := lateSubagentTurnCount(t, repo, sessionID)
				streamID := "late-execution-stream"

				fromOld := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 1, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "old execution child",
					ParentToolCallID: "launch-a", CanonicalMessageID: "shared-child-id",
					CanonicalMessageBaseID: "shared-child-id",
				})
				oldResult, _ := projectLateSubagentEvent(t, repo, fromOld)
				oldMessage, err := repo.GetMessage(ctx, oldResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-a", oldMessage.TurnID)

				fromNew := lateSubagentProjectionEvent(t, sessionID, "exec-b", streamID, 2, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "new execution child",
					ParentToolCallID: "launch-a", CanonicalMessageID: "shared-child-id",
					CanonicalMessageBaseID: "shared-child-id",
				})
				newResult, _ := projectLateSubagentEvent(t, repo, fromNew)
				require.NotEqual(t, oldResult.CanonicalMessageID, newResult.CanonicalMessageID,
					"same call ID in another execution must not share an append identity")
				newMessage, err := repo.GetMessage(ctx, newResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-b", newMessage.TurnID)
				require.Equal(t, "new execution child", newMessage.Content)
				oldMessage, err = repo.GetMessage(ctx, oldResult.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "old execution child", oldMessage.Content)
				require.Equal(t, "turn-a", oldMessage.TurnID)
				require.Equal(t, "successor owned content", messageContentByID(t, repo, sessionID, "successor-message"))
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))

				// Same call ID with no matching execution stays unresolved and preserves the event.
				unmatched := lateSubagentProjectionEvent(t, sessionID, "exec-unknown", streamID, 3, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "unmatched child output",
					ParentToolCallID: "launch-a", CanonicalMessageID: "unmatched-child-id",
					CanonicalMessageBaseID: "unmatched-child-id",
				})
				unmatchedResult, unmatchedReceipt := projectLateSubagentEvent(t, repo, unmatched)
				require.Empty(t, unmatchedResult.CanonicalMessageID)
				require.Nil(t, unmatchedReceipt)
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))
				require.Equal(t, "successor owned content", messageContentByID(t, repo, sessionID, "successor-message"))
				payload, storedID, projected := lateSubagentInboxState(t, repo, streamID, 3)
				require.True(t, projected, "unresolved child output advances the cursor without stalling")
				require.Empty(t, storedID)
				var retained streams.AgentEvent
				require.NoError(t, json.Unmarshal(payload, &retained))
				require.Equal(t, "launch-a", retained.ParentToolCallID)
				require.Equal(t, "unmatched child output", retained.Text)
				var count int
				require.NoError(t, repo.db.Get(&count, repo.db.Rebind(`
					SELECT COUNT(*) FROM task_session_messages
					WHERE task_session_id = ? AND content = ?`), sessionID, "unmatched child output"))
				require.Zero(t, count)
				cursor, err := repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, err)
				require.EqualValues(t, 3, cursor.ProjectedSequence)
				// Replayed unresolved output remains unresolved and does not notify.
				duplicateResult, duplicateReceipt := projectLateSubagentEvent(t, repo, unmatched)
				require.True(t, duplicateResult.AlreadyProjected)
				require.Empty(t, duplicateResult.CanonicalMessageID)
				require.Nil(t, duplicateReceipt)
			})

			t.Run("missing conflicting and cross-owner ownership stays unresolved", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-subagent-unresolved"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-2 * time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-missing-turn", "")
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-bad-turn", "turn-other-session")
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				// Reuse a child segment ID that is already owned by an unrelated turn.
				seedLateSubagentTurn(t, repo, sessionID, "turn-b-other", base, true)
				crossOwnerAgent := streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "must not merge",
					ParentToolCallID: "launch-a", ProtocolMessageID: "root-owned",
					CanonicalMessageID: "root-owned", CanonicalMessageBaseID: "root-owned",
				}
				crossOwnerID := canonicalDeliverySegmentMessageID(crossOwnerAgent, "exec-a", 0)
				require.NotEqual(t, "root-owned", crossOwnerID)
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: crossOwnerID, TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-b-other",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
					Content: "root owned",
				}))
				turnsBefore := lateSubagentTurnCount(t, repo, sessionID)
				streamID := "late-unresolved-stream"

				cases := []struct {
					name     string
					sequence int64
					agent    streams.AgentEvent
				}{
					{
						name: "missing invocation", sequence: 1,
						agent: streams.AgentEvent{
							Type: streams.EventTypeReasoning, ReasoningText: "no invocation",
							ParentToolCallID: "launch-unknown", CanonicalMessageID: "unresolved-1",
							CanonicalMessageBaseID: "unresolved-1",
						},
					},
					{
						name: "invocation without turn", sequence: 2,
						agent: streams.AgentEvent{
							Type: streams.EventTypeMessageChunk, Text: "no origin turn",
							ParentToolCallID: "launch-missing-turn", CanonicalMessageID: "unresolved-2",
							CanonicalMessageBaseID: "unresolved-2",
						},
					},
					{
						name: "turn outside session", sequence: 3,
						agent: streams.AgentEvent{
							Type: streams.EventTypeMessageChunk, Text: "foreign turn",
							ParentToolCallID: "launch-bad-turn", CanonicalMessageID: "unresolved-3",
							CanonicalMessageBaseID: "unresolved-3",
						},
					},
					{
						name: "conflicting explicit turn", sequence: 4,
						agent: streams.AgentEvent{
							Type: streams.EventTypeMessageChunk, Text: "conflicting turn",
							ParentToolCallID: "launch-a", TurnID: "turn-b-other",
							CanonicalMessageID: "unresolved-4", CanonicalMessageBaseID: "unresolved-4",
						},
					},
					{
						name: "cross-owner append", sequence: 5,
						agent: crossOwnerAgent,
					},
				}
				for _, tc := range cases {
					event := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, tc.sequence, tc.agent)
					result, receipt := projectLateSubagentEvent(t, repo, event)
					require.Empty(t, result.CanonicalMessageID, tc.name)
					require.Nil(t, receipt, tc.name)
					payload, storedID, projected := lateSubagentInboxState(t, repo, streamID, tc.sequence)
					require.True(t, projected, tc.name)
					require.Empty(t, storedID, tc.name)
					require.NotEmpty(t, payload, tc.name)
				}
				require.Equal(t, turnsBefore, lateSubagentTurnCount(t, repo, sessionID))
				rootMessage, err := repo.GetMessage(ctx, crossOwnerID)
				require.NoError(t, err)
				require.Equal(t, "root owned", rootMessage.Content)
				require.Equal(t, "turn-b-other", rootMessage.TurnID)
				var unresolvedCount int
				require.NoError(t, repo.db.Get(&unresolvedCount, repo.db.Rebind(`
					SELECT COUNT(*) FROM task_session_messages
					WHERE task_session_id = ? AND content IN (?, ?, ?, ?)`),
					sessionID, "no invocation", "no origin turn", "foreign turn", "conflicting turn"))
				require.Zero(t, unresolvedCount)
				cursor, err := repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, err)
				require.EqualValues(t, len(cases), cursor.ProjectedSequence)
			})

			t.Run("protocol collision preserves both owners in both orders and replay", func(t *testing.T) {
				for _, childFirst := range []bool{true, false} {
					name := "root-first"
					if childFirst {
						name = "child-first"
					}
					t.Run(name, func(t *testing.T) {
						handle := newLateSubagentRepo(t, database)
						repo := handle.repo
						ctx := context.Background()
						sessionID := "late-protocol-" + name
						seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
						base := time.Now().UTC().Add(-time.Hour)
						seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
						seedLateSubagentInvocation(t, repo, sessionID, "exec-protocol", "launch-protocol", "turn-a")
						childAgent := streams.AgentEvent{
							Type: streams.EventTypeMessageChunk, Text: "child text",
							ParentToolCallID: "launch-protocol", ProtocolMessageID: "native",
							CanonicalMessageID: "shared", CanonicalMessageBaseID: "shared",
						}
						rootAgent := streams.AgentEvent{
							Type: streams.EventTypeMessageChunk, Text: "root follow-up",
							ProtocolMessageID: "native", CanonicalMessageID: "shared", CanonicalMessageBaseID: "shared",
						}
						firstAgent, secondAgent := rootAgent, childAgent
						if childFirst {
							firstAgent, secondAgent = childAgent, rootAgent
						}
						first := lateSubagentProjectionEvent(t, sessionID, "exec-protocol", "late-protocol-stream", 1, firstAgent)
						second := lateSubagentProjectionEvent(t, sessionID, "exec-protocol", "late-protocol-stream", 2, secondAgent)
						firstResult, firstReceipt := projectLateSubagentEvent(t, repo, first)
						secondResult, secondReceipt := projectLateSubagentEvent(t, repo, second)
						require.NotEmpty(t, firstResult.CanonicalMessageID)
						require.NotEmpty(t, secondResult.CanonicalMessageID)
						require.NotNil(t, firstReceipt)
						require.NotNil(t, secondReceipt)
						childResult, rootResult := firstResult, secondResult
						if !childFirst {
							childResult, rootResult = secondResult, firstResult
						}
						require.Equal(t, "shared", rootResult.CanonicalMessageID)
						require.NotEqual(t, rootResult.CanonicalMessageID, childResult.CanonicalMessageID)
						require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID),
							"only the genuine root turn may be created")
						messages, err := repo.ListMessages(ctx, sessionID)
						require.NoError(t, err)
						require.Len(t, messages, 2)
						childMessage, err := repo.GetMessage(ctx, childResult.CanonicalMessageID)
						require.NoError(t, err)
						require.Equal(t, "turn-a", childMessage.TurnID)
						require.Equal(t, "child text", childMessage.Content)
						require.Equal(t, "launch-protocol", childMessage.Metadata["parent_tool_call_id"])
						rootMessage, err := repo.GetMessage(ctx, rootResult.CanonicalMessageID)
						require.NoError(t, err)
						require.NotEqual(t, "turn-a", rootMessage.TurnID)
						require.Equal(t, "root follow-up", rootMessage.Content)
						rootTurn, err := repo.GetTurn(ctx, rootMessage.TurnID)
						require.NoError(t, err)
						require.Nil(t, rootTurn.CompletedAt)

						reopened := handle.reopen(t)
						replayedFirst, firstReplayReceipt := projectLateSubagentEvent(t, reopened, first)
						replayedSecond, secondReplayReceipt := projectLateSubagentEvent(t, reopened, second)
						require.True(t, replayedFirst.AlreadyProjected)
						require.True(t, replayedSecond.AlreadyProjected)
						require.Nil(t, firstReplayReceipt)
						require.Nil(t, secondReplayReceipt)
						require.Equal(t, firstResult.CanonicalMessageID, replayedFirst.CanonicalMessageID)
						require.Equal(t, secondResult.CanonicalMessageID, replayedSecond.CanonicalMessageID)
						require.Equal(t, 2, lateSubagentTurnCount(t, reopened, sessionID))
						require.Equal(t, "child text", messageContentByID(t, reopened, sessionID, childResult.CanonicalMessageID))
						require.Equal(t, "root follow-up", messageContentByID(t, reopened, sessionID, rootResult.CanonicalMessageID))
					})
				}
			})

			t.Run("existing incompatible canonical ID creates no phantom turn", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-protocol-phantom"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "shared", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
					Content: "child owned", Metadata: map[string]any{"parent_tool_call_id": "launch-child"},
				}))
				event := lateSubagentProjectionEvent(t, sessionID, "exec-protocol", "late-phantom-stream", 1, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "root reuse", ProtocolMessageID: "native",
					CanonicalMessageID: "shared", CanonicalMessageBaseID: "shared",
				})
				result, receipt := projectLateSubagentEvent(t, repo, event)
				require.Empty(t, result.CanonicalMessageID)
				require.Nil(t, receipt)
				require.Equal(t, 1, lateSubagentTurnCount(t, repo, sessionID),
					"an incompatible existing owner must not create a turn")
				existing, err := repo.GetMessage(ctx, "shared")
				require.NoError(t, err)
				require.Equal(t, "child owned", existing.Content)
				require.Equal(t, "turn-a", existing.TurnID)
				require.Equal(t, "launch-child", existing.Metadata["parent_tool_call_id"])
				payload, storedID, projected := lateSubagentInboxState(t, repo, "late-phantom-stream", 1)
				require.True(t, projected)
				require.Empty(t, storedID)
				require.NotEmpty(t, payload)
				cursor, err := repo.GetAgentDeliveryCursor(ctx, "late-phantom-stream")
				require.NoError(t, err)
				require.EqualValues(t, 1, cursor.ProjectedSequence)
			})

			t.Run("mixed root child batch nested shell and lookup rollback retry", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-subagent-mixed"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-2 * time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Hour), false)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				streamID := "late-mixed-stream"

				root := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 1, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "root says",
					CanonicalMessageID: "shared-base", CanonicalMessageBaseID: "shared-base",
				})
				child := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 2, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "child says",
					ParentToolCallID:   "launch-a",
					CanonicalMessageID: "shared-base", CanonicalMessageBaseID: "shared-base",
				})
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "turn-b-existing", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-b",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
					Content: "turn-b existing",
				}))
				for _, event := range []*models.AgentDeliveryEvent{root, child} {
					ensureLateSubagentDeliveryOwner(t, repo, event)
					inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, event.Sequence)
					require.NoError(t, err)
					require.True(t, inserted)
				}
				results, receipt, err := repo.ProjectCanonicalAgentDeliveryEventsWithReceipt(
					ctx, []*models.AgentDeliveryEvent{root, child}, make([]*models.AgentDeliveryEffect, 2),
				)
				require.NoError(t, err)
				require.NotNil(t, receipt)
				require.Len(t, results, 2)
				require.NotEmpty(t, results[0].CanonicalMessageID)
				require.NotEmpty(t, results[1].CanonicalMessageID)
				require.NotEqual(t, results[0].CanonicalMessageID, results[1].CanonicalMessageID,
					"mixed root and child chunks must not merge across owners")
				rootMessage, err := repo.GetMessage(ctx, results[0].CanonicalMessageID)
				require.NoError(t, err)
				childMessage, err := repo.GetMessage(ctx, results[1].CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-b", rootMessage.TurnID)
				require.Equal(t, "root says", rootMessage.Content)
				require.Equal(t, "turn-a", childMessage.TurnID)
				require.Equal(t, "child says", childMessage.Content)
				require.Equal(t, "launch-a", childMessage.Metadata["parent_tool_call_id"])
				require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID))
				require.Equal(t, "turn-b existing", messageContentByID(t, repo, sessionID, "turn-b-existing"))

				shell := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 3, streams.AgentEvent{
					Type: streams.EventTypeToolCall, ToolCallID: "nested-shell",
					ParentToolCallID: "launch-a", ToolStatus: "pending", ToolTitle: "sleep 30",
					CanonicalMessageID: "nested-shell-message",
					NormalizedPayload:  streams.NewShellExec("sleep 30", "/tmp", "", 0, false),
				})
				_, _ = projectLateSubagentEvent(t, repo, shell)
				shellRow, err := repo.GetMessageByToolCallID(ctx, sessionID, "nested-shell")
				require.NoError(t, err)
				require.Equal(t, "turn-a", shellRow.TurnID)
				require.Equal(t, "launch-a", shellRow.Metadata["parent_tool_call_id"])
				require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID))

				// Lookup failure rolls back both the message write and cursor; retry succeeds.
				messageCountBeforeFailure := lateSubagentSessionMessageCount(t, repo, sessionID)
				failing := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 4, streams.AgentEvent{
					Type: streams.EventTypeMessageChunk, Text: "retry after lookup error",
					ParentToolCallID: "launch-a", CanonicalMessageID: "retry-message",
					CanonicalMessageBaseID: "retry-message",
				})
				ensureLateSubagentDeliveryOwner(t, repo, failing)
				inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, failing, failing.Sequence)
				require.NoError(t, err)
				require.True(t, inserted)
				_, err = repo.db.Exec(`ALTER TABLE task_session_subagents RENAME TO task_session_subagents_lookup_failure`)
				require.NoError(t, err)
				_, err = repo.ProjectCanonicalAgentDeliveryEvent(ctx, failing, nil)
				require.Error(t, err)
				cursor, cursorErr := repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, cursorErr)
				require.EqualValues(t, 3, cursor.ProjectedSequence)
				require.Equal(t, messageCountBeforeFailure, lateSubagentSessionMessageCount(t, repo, sessionID))
				var retryRows int
				require.NoError(t, repo.db.Get(&retryRows, repo.db.Rebind(`
					SELECT COUNT(*) FROM task_session_messages
					WHERE task_session_id = ? AND content = ?`), sessionID, "retry after lookup error"))
				require.Zero(t, retryRows)
				_, err = repo.db.Exec(`ALTER TABLE task_session_subagents_lookup_failure RENAME TO task_session_subagents`)
				require.NoError(t, err)
				result, err := repo.ProjectCanonicalAgentDeliveryEvent(ctx, failing, nil)
				require.NoError(t, err)
				require.NotEmpty(t, result.CanonicalMessageID)
				retryRow, err := repo.GetMessage(ctx, result.CanonicalMessageID)
				require.NoError(t, err)
				require.Equal(t, "turn-a", retryRow.TurnID)
				require.Equal(t, "retry after lookup error", retryRow.Content)
				cursor, err = repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, err)
				require.EqualValues(t, 4, cursor.ProjectedSequence)
				require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID))

				// An unmatched nested shell starts no turn and writes no card.
				unresolvedShell := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 5, streams.AgentEvent{
					Type: streams.EventTypeToolCall, ToolCallID: "unknown-shell",
					ParentToolCallID: "launch-unknown", ToolStatus: "pending", ToolTitle: "missing",
					CanonicalMessageID: "unresolved-shell",
					NormalizedPayload:  streams.NewShellExec("missing", "/tmp", "", 0, false),
				})
				unresolvedResult, unresolvedReceipt := projectLateSubagentEvent(t, repo, unresolvedShell)
				require.Empty(t, unresolvedResult.CanonicalMessageID)
				require.Nil(t, unresolvedReceipt)
				require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID))
				_, storedID, projected := lateSubagentInboxState(t, repo, streamID, 5)
				require.True(t, projected)
				require.Empty(t, storedID)
				cursor, err = repo.GetAgentDeliveryCursor(ctx, streamID)
				require.NoError(t, err)
				require.EqualValues(t, 5, cursor.ProjectedSequence)
			})
		})
	}
}

func messageContent(messages []*models.Message, id string) string {
	for _, message := range messages {
		if message.ID == id {
			return message.Content
		}
	}
	return fmt.Sprintf("missing message %s", id)
}

func messageContentByID(t *testing.T, repo *Repository, _, id string) string {
	t.Helper()
	message, err := repo.GetMessage(context.Background(), id)
	require.NoError(t, err)
	return message.Content
}
