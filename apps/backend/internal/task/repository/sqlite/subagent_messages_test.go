package sqlite

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func createSubagentMessage(
	t *testing.T,
	repo *Repository,
	message *models.Message,
) {
	t.Helper()
	require.NoError(t, repo.CreateMessage(context.Background(), message))
}

func newSubagentTestMessage(
	id, sessionID, taskID, turnID string,
	createdAt time.Time,
	metadata map[string]any,
) *models.Message {
	return &models.Message{
		ID:            id,
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		AuthorType:    models.MessageAuthorAgent,
		Type:          models.MessageTypeToolCall,
		Content:       id,
		Metadata:      metadata,
		CreatedAt:     createdAt,
		UpdatedAt:     createdAt,
	}
}

func TestSubagentMessages(t *testing.T) {
	testSubagentMessages(t, newRepoForSessionTests(t))
}

func TestPostgresSubagentMessages(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	testSubagentMessages(t, repo)
}

func seedSubagentMessageSession(t *testing.T, repo *Repository, taskID, sessionID, turnID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, Title: "test task", Priority: "medium"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateRunning,
	}))
	require.NoError(t, repo.CreateTurn(ctx, &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: taskID, StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
}

func testSubagentMessages(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	const (
		taskID     = "task-subagent-msg"
		sessionID  = "session-subagent-msg"
		turnID     = "turn-subagent-msg"
		otherTask  = "task-subagent-msg-other"
		otherSess  = "session-subagent-msg-other"
		otherTurn  = "turn-subagent-msg-other"
		parentCall = "call-1"
	)
	seedSubagentMessageSession(t, repo, taskID, sessionID, turnID)
	seedSubagentMessageSession(t, repo, otherTask, otherSess, otherTurn)

	card := newSubagentTestMessage("card-1", sessionID, taskID, turnID, base, map[string]any{
		"tool_call_id": parentCall,
		"title":        "Review auth changes",
		"normalized": map[string]any{
			"kind": "subagent_task",
			"subagent_task": map[string]any{
				"description": "Review auth changes",
				"prompt":      "Check the token expiry path",
				"result_text": "APPROVED\nDetails follow",
			},
		},
	})
	createSubagentMessage(t, repo, card)

	// Unrelated messages in the same session and another launch's children.
	unrelated := newSubagentTestMessage("unrelated", sessionID, taskID, turnID, base.Add(30*time.Second), map[string]any{
		"tool_call_id": "unrelated-tool",
	})
	createSubagentMessage(t, repo, unrelated)
	otherLaunchChild := newSubagentTestMessage("call-2-child", sessionID, taskID, turnID, base.Add(31*time.Second), map[string]any{
		"tool_call_id":        "call-2-child",
		"parent_tool_call_id": "call-2",
	})
	createSubagentMessage(t, repo, otherLaunchChild)

	// Same call ID in another session must never leak into this session's page.
	foreignChild := newSubagentTestMessage("foreign-child", otherSess, otherTask, otherTurn, base.Add(32*time.Second), map[string]any{
		"tool_call_id":        "foreign-child",
		"parent_tool_call_id": parentCall,
	})
	createSubagentMessage(t, repo, foreignChild)

	largeStdout := strings.Repeat("x", largeMessagePayloadThresholdBytes+1)
	for index := 1; index <= 25; index++ {
		id := "child-" + twoDigit(index)
		metadata := map[string]any{
			"tool_call_id":        id,
			"parent_tool_call_id": parentCall,
		}
		if index == 20 {
			metadata = map[string]any{
				"tool_call_id":        id,
				"parent_tool_call_id": parentCall,
				"normalized": map[string]any{
					"shell_exec": map[string]any{
						"command": "printf large",
						"output": map[string]any{
							"stdout":    largeStdout,
							"stderr":    "",
							"truncated": false,
						},
					},
				},
			}
		}
		message := newSubagentTestMessage(id, sessionID, taskID, turnID, base.Add(time.Duration(index)*time.Second), metadata)
		if index == 20 {
			message.Type = models.MessageTypeToolExecute
		}
		createSubagentMessage(t, repo, message)
	}

	firstPage, hasMore, err := repo.ListSubagentChildMessages(ctx, sessionID, parentCall, "", 10)
	require.NoError(t, err)
	require.True(t, hasMore)
	require.Len(t, firstPage, 10)
	require.Equal(t, "child-25", firstPage[0].ID)
	require.Equal(t, "child-16", firstPage[9].ID)
	for _, message := range firstPage {
		require.Equal(t, parentCall, message.Metadata["parent_tool_call_id"])
		require.Equal(t, sessionID, message.TaskSessionID)
	}

	var external *models.Message
	for _, message := range firstPage {
		if message.ID == "child-20" {
			external = message
		}
	}
	require.NotNil(t, external)
	require.NotEmpty(t, external.PayloadDigest)
	require.Positive(t, external.PayloadSize)
	require.NoError(t, repo.RehydrateMessagePayload(ctx, external))
	output, ok := models.ExtractShellExecOutput(external.Metadata)
	require.True(t, ok)
	require.Equal(t, largeStdout, output.Stdout)

	secondPage, hasMore, err := repo.ListSubagentChildMessages(ctx, sessionID, parentCall, "child-16", 10)
	require.NoError(t, err)
	require.True(t, hasMore)
	require.Len(t, secondPage, 10)
	require.Equal(t, "child-15", secondPage[0].ID)
	require.Equal(t, "child-06", secondPage[9].ID)

	thirdPage, hasMore, err := repo.ListSubagentChildMessages(ctx, sessionID, parentCall, "child-06", 10)
	require.NoError(t, err)
	require.False(t, hasMore)
	require.Len(t, thirdPage, 5)
	require.Equal(t, "child-05", thirdPage[0].ID)
	require.Equal(t, "child-01", thirdPage[4].ID)

	seen := make(map[string]bool)
	for _, page := range [][]*models.Message{firstPage, secondPage, thirdPage} {
		for _, message := range page {
			require.False(t, seen[message.ID], "duplicate child %s across pages", message.ID)
			seen[message.ID] = true
			require.Equal(t, parentCall, message.Metadata["parent_tool_call_id"])
		}
	}
	require.Len(t, seen, 25)
	require.NotContains(t, seen, "unrelated")
	require.NotContains(t, seen, "call-2-child")
	require.NotContains(t, seen, "foreign-child")
	require.NotContains(t, seen, "card-1")

	foreignPage, foreignHasMore, err := repo.ListSubagentChildMessages(ctx, otherSess, parentCall, "", 10)
	require.NoError(t, err)
	require.False(t, foreignHasMore)
	require.Len(t, foreignPage, 1)
	require.Equal(t, "foreign-child", foreignPage[0].ID)

	parents, err := repo.ListSubagentParentCallIDs(ctx, sessionID)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{parentCall, "call-2"}, parents)

	for id, metadata := range map[string]map[string]any{
		"ask-new":         {"parent_tool_call_id": "waits-new"},
		"ask-pending":     {"parent_tool_call_id": "waits-pending", "status": "pending"},
		"ask-again":       {"parent_tool_call_id": "waits-pending", "status": "approved"},
		"ask-approved":    {"parent_tool_call_id": "answered", "status": "approved"},
		"ask-automatic":   {"parent_tool_call_id": "automatic", "permission_presentation": "automatic"},
		"ask-unavailable": {"parent_tool_call_id": "unavailable", "permission_presentation": "unavailable"},
		"ask-main":        {"tool_call_id": "main-agent-tool"},
	} {
		request := newSubagentTestMessage(id, sessionID, taskID, turnID, base.Add(time.Minute), metadata)
		request.Type = models.MessageTypePermissionRequest
		createSubagentMessage(t, repo, request)
	}
	waiting, err := repo.ListSubagentWaitingCallIDs(ctx, sessionID)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"waits-new", "waits-pending", "main-agent-tool"}, waiting)

	missing, missingHasMore, err := repo.ListSubagentChildMessages(ctx, sessionID, "call-missing", "", 10)
	require.NoError(t, err)
	require.False(t, missingHasMore)
	require.Empty(t, missing)

	_, _, err = repo.ListSubagentChildMessages(ctx, sessionID, parentCall, "call-2-child", 10)
	require.ErrorIs(t, err, ErrMessageNotFound)

	_, _, err = repo.ListSubagentChildMessages(ctx, sessionID, parentCall, "foreign-child", 10)
	require.ErrorIs(t, err, ErrMessageNotFound)
}

func twoDigit(value int) string {
	if value < 10 {
		return "0" + string(rune('0'+value))
	}
	return string(rune('0'+value/10)) + string(rune('0'+value%10))
}
