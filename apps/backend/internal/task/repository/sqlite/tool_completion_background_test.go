package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestCompletePendingToolCallsPreservesActiveDetachedBackgroundWork(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		assertActiveDetachedBackgroundWorkPreserved(t, newRepoForSessionTests(t))
	})
	t.Run("postgres", func(t *testing.T) {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		repo, err := NewWithDB(db, db, nil)
		require.NoError(t, err)
		assertActiveDetachedBackgroundWorkPreserved(t, repo)
	})
}

func assertActiveDetachedBackgroundWorkPreserved(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	seedBackgroundCardTurn(t, repo)
	for _, message := range backgroundCardMessages() {
		message.CreatedAt = time.Now().UTC()
		require.NoError(t, repo.CreateMessage(ctx, message))
	}

	affected, err := repo.CompletePendingToolCallsForTurn(ctx, "background-card-turn")
	require.NoError(t, err)
	require.EqualValues(t, 5, affected)

	active, err := repo.GetMessage(ctx, "active-child-card")
	require.NoError(t, err)
	require.Equal(t, "running", active.Metadata["status"])
	for id, status := range map[string]string{
		"active-child-tool":  "running",
		"ended-child-card":   "complete",
		"ended-child-tool":   "complete",
		"non-detached-card":  "complete",
		"pending-call":       "complete",
		"retired-child-card": "unknown",
		"retired-child-tool": "complete",
	} {
		message, err := repo.GetMessage(ctx, id)
		require.NoError(t, err)
		require.Equal(t, status, message.Metadata["status"], id)
	}
}

func seedBackgroundCardTurn(t *testing.T, repo *Repository) {
	t.Helper()
	now := time.Now().UTC()
	statements := []string{
		`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, '', 'background card task', ?, ?)`,
		`INSERT INTO task_sessions (id, task_id, started_at, updated_at) VALUES (?, ?, ?, ?)`,
		`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
	}
	args := [][]any{
		{"background-card-task", now, now},
		{"background-card-session", "background-card-task", now, now},
		{"background-card-turn", "background-card-session", "background-card-task", now, now, now},
	}
	for index, statement := range statements {
		_, err := repo.db.Exec(repo.db.Rebind(statement), args[index]...)
		require.NoError(t, err)
	}
}

func backgroundCardMessages() []*models.Message {
	card := func(id, callID, status string, background map[string]any) *models.Message {
		normalized := map[string]any{"kind": "subagent_task"}
		if background != nil {
			normalized["background_work"] = background
		}
		return &models.Message{
			ID: id, TaskID: "background-card-task", TaskSessionID: "background-card-session",
			TurnID: "background-card-turn", Type: models.MessageTypeToolCall,
			Metadata: map[string]any{
				"tool_call_id": callID, "status": status, "normalized": normalized,
			},
		}
	}
	tool := func(id, callID, parentCallID, status string) *models.Message {
		return &models.Message{
			ID: id, TaskID: "background-card-task", TaskSessionID: "background-card-session",
			TurnID: "background-card-turn", Type: models.MessageTypeToolCall,
			Metadata: map[string]any{
				"tool_call_id": callID, "parent_tool_call_id": parentCallID, "status": status,
				"normalized": map[string]any{"kind": "shell_exec"},
			},
		}
	}
	return []*models.Message{
		card("active-child-card", "child-card", "running",
			map[string]any{"kind": "subagent", "work_id": "work-child", "detached": true}),
		tool("active-child-tool", "child-card:read", "child-card", "running"),
		card("ended-child-card", "ended-card", "running",
			map[string]any{"kind": "subagent", "work_id": "work-ended", "detached": true, "ended": true}),
		tool("ended-child-tool", "ended-card:read", "ended-card", "running"),
		card("non-detached-card", "non-detached-card", "running",
			map[string]any{"kind": "subagent", "work_id": "work-foreground"}),
		card("retired-child-card", "retired-card", "unknown",
			map[string]any{"kind": "subagent", "work_id": "work-retired", "detached": true}),
		tool("retired-child-tool", "retired-card:read", "retired-card", "running"),
		{
			ID: "pending-call", TaskID: "background-card-task", TaskSessionID: "background-card-session",
			TurnID: "background-card-turn", Type: models.MessageTypeToolCall,
			Metadata: map[string]any{"tool_call_id": "pending-call", "status": "pending"},
		},
	}
}
