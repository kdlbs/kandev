package sqlite

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func lateSubagentSessionMessageCount(t *testing.T, repo *Repository, sessionID string) int {
	t.Helper()
	messages, err := repo.ListMessages(context.Background(), sessionID)
	require.NoError(t, err)
	return len(messages)
}

func TestLateSubagentRootProtocolUpdateAfterCompletion(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres"} {
		t.Run(database, func(t *testing.T) {
			handle := newLateSubagentRepo(t, database)
			repo := handle.repo
			ctx := context.Background()
			const sessionID = "late-root-protocol-update"
			seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
			base := time.Now().UTC().Add(-time.Hour)
			seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
			require.NoError(t, repo.CreateMessage(ctx, &models.Message{
				ID: "shared-root", TaskSessionID: sessionID,
				TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
				AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeMessage,
				Content: "initial root",
			}))
			event := lateSubagentProjectionEvent(t, sessionID, "exec-root", "late-root-protocol-stream", 1, streams.AgentEvent{
				Type: streams.EventTypeMessageChunk, Text: " updated after completion",
				ProtocolMessageID: "root-native", CanonicalMessageID: "shared-root",
				CanonicalMessageBaseID: "shared-root",
			})
			result, receipt := projectLateSubagentEvent(t, repo, event)
			require.Equal(t, "shared-root", result.CanonicalMessageID)
			require.False(t, result.Unresolved)
			require.NotNil(t, receipt)
			require.Equal(t, 1, lateSubagentTurnCount(t, repo, sessionID))
			message, err := repo.GetMessage(ctx, "shared-root")
			require.NoError(t, err)
			require.Equal(t, "initial root updated after completion", message.Content)
			require.Equal(t, "turn-a", message.TurnID)
		})
	}
}

func TestLateSubagentChildProtocolIDStableAcrossRootToolCall(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres"} {
		t.Run(database, func(t *testing.T) {
			handle := newLateSubagentRepo(t, database)
			repo := handle.repo
			ctx := context.Background()
			const sessionID = "late-child-protocol-boundary"
			seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
			base := time.Now().UTC().Add(-time.Hour)
			seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
			seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
			streamID := "late-child-boundary-stream"
			first := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 1, streams.AgentEvent{
				Type: streams.EventTypeMessageChunk, Text: "child base",
				ParentToolCallID: "launch-a", ProtocolMessageID: "native",
				CanonicalMessageID: "shared", CanonicalMessageBaseID: "shared",
			})
			firstResult, _ := projectLateSubagentEvent(t, repo, first)
			require.NotEmpty(t, firstResult.CanonicalMessageID)

			rootTool := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 2, streams.AgentEvent{
				Type: streams.EventTypeToolCall, ToolCallID: "root-tool",
				ToolTitle: "Read file", ToolStatus: "pending",
				NormalizedPayload: streams.NewReadFile("/tmp/child.txt", 0, 0),
			})
			toolResult, _ := projectLateSubagentEvent(t, repo, rootTool)
			require.False(t, toolResult.Unresolved)

			updated := lateSubagentProjectionEvent(t, sessionID, "exec-a", streamID, 3, streams.AgentEvent{
				Type: streams.EventTypeMessageChunk, Text: "child replacement",
				ParentToolCallID: "launch-a", ProtocolMessageID: "native",
				CanonicalMessageID: "shared", CanonicalMessageBaseID: "shared",
				ReplaceMessageContent: true,
			})
			updatedResult, _ := projectLateSubagentEvent(t, repo, updated)
			require.Equal(t, firstResult.CanonicalMessageID, updatedResult.CanonicalMessageID)
			require.False(t, updatedResult.Unresolved)
			messages, err := repo.ListMessages(ctx, sessionID)
			require.NoError(t, err)
			require.Len(t, messages, 1)
			message, err := repo.GetMessage(ctx, firstResult.CanonicalMessageID)
			require.NoError(t, err)
			require.Equal(t, "child replacement", message.Content)
			require.Equal(t, "turn-a", message.TurnID)
			require.Equal(t, "launch-a", message.Metadata["parent_tool_call_id"])
		})
	}
}

func TestLateSubagentShellOwnershipValidation(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres"} {
		t.Run(database, func(t *testing.T) {
			t.Run("existing child shell row rejects conflicting start", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-shell-start-conflict"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Minute), false)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "shell-existing", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
					Content: "original shell",
					Metadata: map[string]any{
						"tool_call_id": "nested-shell", "parent_tool_call_id": "launch-a",
						"title": "original shell", "status": "running",
					},
				}))
				event := lateSubagentProjectionEvent(t, sessionID, "exec-a", "late-shell-start-stream", 1, streams.AgentEvent{
					Type: streams.EventTypeToolCall, ToolCallID: "nested-shell",
					ParentToolCallID: "launch-a", TurnID: "turn-b",
					ToolStatus: "pending", ToolTitle: "conflicting shell",
					CanonicalMessageID: "shell-conflict",
					NormalizedPayload:  streams.NewShellExec("echo conflict", "/tmp", "", 0, false),
				})
				result, receipt := projectLateSubagentEvent(t, repo, event)
				require.Empty(t, result.CanonicalMessageID)
				require.True(t, result.Unresolved)
				require.Nil(t, receipt)
				require.Equal(t, 2, lateSubagentTurnCount(t, repo, sessionID))
				message, err := repo.GetMessage(ctx, "shell-existing")
				require.NoError(t, err)
				require.Equal(t, "original shell", message.Content)
				require.Equal(t, "turn-a", message.TurnID)
				require.Equal(t, "original shell", message.Metadata["title"])
				require.Equal(t, "running", message.Metadata["status"])
				_, storedID, projected := lateSubagentInboxState(t, repo, "late-shell-start-stream", 1)
				require.True(t, projected)
				require.Empty(t, storedID)
			})

			t.Run("unresolved child shell output does not mutate card", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-shell-output-unresolved"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "shell-card", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
					Content: "original shell",
					Metadata: map[string]any{
						"tool_call_id": "nested-shell", "parent_tool_call_id": "launch-a",
						"title": "original shell", "status": "running",
						"normalized": streams.NewShellExec("echo original", "/tmp", "", 0, false),
					},
				}))
				patch, err := streams.EncodeShellOutputPatch(
					nil, streams.ShellExecOutput{Stdout: "should not attach"}, "epoch", true,
				)
				require.NoError(t, err)
				event := lateSubagentProjectionEvent(t, sessionID, "exec-a", "late-shell-output-stream", 1, streams.AgentEvent{
					Type: streams.EventTypeShellOutputUpdate, ToolCallID: "nested-shell",
					ParentToolCallID: "launch-unknown", ToolStatus: "complete",
					ShellOutput: patch, NormalizedPayload: streams.NewShellExec("echo original", "/tmp", "", 0, false),
				})
				result, receipt := projectLateSubagentEvent(t, repo, event)
				require.Empty(t, result.CanonicalMessageID)
				require.True(t, result.Unresolved)
				require.Nil(t, receipt)
				message, err := repo.GetMessage(ctx, "shell-card")
				require.NoError(t, err)
				require.Equal(t, "original shell", message.Content)
				require.Equal(t, "turn-a", message.TurnID)
				require.Equal(t, "running", message.Metadata["status"])
				raw, err := json.Marshal(message.Metadata)
				require.NoError(t, err)
				require.NotContains(t, string(raw), "should not attach")
				_, storedID, projected := lateSubagentInboxState(t, repo, "late-shell-output-stream", 1)
				require.True(t, projected)
				require.Empty(t, storedID)
			})

			t.Run("unparented shell output rejects conflicting explicit turn", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-root-shell-output-conflict"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, true)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Minute), false)
				seedLateSubagentInvocation(t, repo, sessionID, "exec-a", "launch-a", "turn-a")
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "shell-card", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
					Content: "original shell",
					Metadata: map[string]any{
						"tool_call_id": "nested-shell", "parent_tool_call_id": "launch-a",
						"title": "original shell", "status": "running",
						"normalized": streams.NewShellExec("echo original", "/tmp", "", 0, false),
					},
				}))
				patch, err := streams.EncodeShellOutputPatch(
					nil, streams.ShellExecOutput{Stdout: "should not attach"}, "epoch", true,
				)
				require.NoError(t, err)
				event := lateSubagentProjectionEvent(t, sessionID, "exec-a", "late-root-shell-output-stream", 1, streams.AgentEvent{
					Type: streams.EventTypeShellOutputUpdate, ToolCallID: "nested-shell",
					TurnID: "turn-b", ToolStatus: "complete",
					ShellOutput: patch, NormalizedPayload: streams.NewShellExec("echo original", "/tmp", "", 0, false),
				})
				result, receipt := projectLateSubagentEvent(t, repo, event)
				require.Empty(t, result.CanonicalMessageID)
				require.True(t, result.Unresolved)
				require.Nil(t, receipt)
				message, err := repo.GetMessage(ctx, "shell-card")
				require.NoError(t, err)
				require.Equal(t, "turn-a", message.TurnID)
				require.Equal(t, "launch-a", message.Metadata["parent_tool_call_id"])
				require.Equal(t, "running", message.Metadata["status"])
				raw, err := json.Marshal(message.Metadata)
				require.NoError(t, err)
				require.NotContains(t, string(raw), "should not attach")
				_, storedID, projected := lateSubagentInboxState(t, repo, "late-root-shell-output-stream", 1)
				require.True(t, projected)
				require.Empty(t, storedID)
			})

			t.Run("unparented shell updates require matching owner", func(t *testing.T) {
				handle := newLateSubagentRepo(t, database)
				repo := handle.repo
				ctx := context.Background()
				const sessionID = "late-root-shell-output-owner"
				seedAgentDeliveryTestSession(t, repo, sessionID, "late-incarnation")
				base := time.Now().UTC().Add(-time.Hour)
				seedLateSubagentTurn(t, repo, sessionID, "turn-a", base, false)
				seedLateSubagentTurn(t, repo, sessionID, "turn-b", base.Add(time.Minute), false)
				require.NoError(t, repo.CreateMessage(ctx, &models.Message{
					ID: "root-shell-card", TaskSessionID: sessionID,
					TaskID: "delivery-fixture-task-" + sessionID, TurnID: "turn-a",
					AuthorType: models.MessageAuthorAgent, Type: models.MessageTypeToolExecute,
					Content: "root shell",
					Metadata: map[string]any{
						"tool_call_id": "root-shell", "title": "root shell", "status": "running",
						"normalized": streams.NewShellExec("echo root", "/tmp", "", 0, false),
					},
				}))
				conflictingStart := lateSubagentProjectionEvent(t, sessionID, "exec-root", "late-root-shell-owner-stream", 1, streams.AgentEvent{
					Type: streams.EventTypeToolCall, ToolCallID: "root-shell",
					TurnID: "turn-b", ToolStatus: "pending", ToolTitle: "wrong turn",
					CanonicalMessageID: "root-shell-conflict",
					NormalizedPayload:  streams.NewShellExec("echo root", "/tmp", "", 0, false),
				})
				startResult, startReceipt := projectLateSubagentEvent(t, repo, conflictingStart)
				require.Empty(t, startResult.CanonicalMessageID)
				require.True(t, startResult.Unresolved)
				require.Nil(t, startReceipt)
				message, err := repo.GetMessage(ctx, "root-shell-card")
				require.NoError(t, err)
				require.Equal(t, "turn-a", message.TurnID)
				require.Equal(t, "running", message.Metadata["status"])
				require.Equal(t, "root shell", message.Metadata["title"])

				patch, err := streams.EncodeShellOutputPatch(
					nil, streams.ShellExecOutput{Stdout: "same owner output"}, "epoch", true,
				)
				require.NoError(t, err)
				sameOwner := lateSubagentProjectionEvent(t, sessionID, "exec-root", "late-root-shell-owner-stream", 2, streams.AgentEvent{
					Type: streams.EventTypeShellOutputUpdate, ToolCallID: "root-shell",
					TurnID: "turn-a", ToolStatus: "complete",
					ShellOutput: patch, NormalizedPayload: streams.NewShellExec("echo root", "/tmp", "", 0, false),
				})
				result, _ := projectLateSubagentEvent(t, repo, sameOwner)
				require.False(t, result.Unresolved)
				message, err = repo.GetMessage(ctx, "root-shell-card")
				require.NoError(t, err)
				require.Equal(t, "turn-a", message.TurnID)
				require.Equal(t, "complete", message.Metadata["status"])
				require.NoError(t, repo.RehydrateMessagePayload(ctx, message))
				output, ok := models.ExtractShellExecOutput(message.Metadata)
				require.True(t, ok)
				require.Equal(t, "same owner output", output.Stdout)
			})
		})
	}
}
