package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestTimelineLiveBudget(t *testing.T) {
	svc, repo := timelineDB(t, 2000)
	ctx := context.Background()
	svc.SetTimelineSubscribed("session", true)
	window, err := svc.ReadTimeline(ctx, TimelineRequest{SessionID: "session"})
	require.NoError(t, err)
	first := window.Rows[0]
	for n := 0; n < 300; n++ {
		at := time.Unix(100, 0).Add(time.Duration(n) * 100 * time.Millisecond)
		m := &models.Message{ID: fmt.Sprintf("append-%d", n), TaskSessionID: "session", TaskID: "task", TurnID: "turn", Type: "tool_read", AuthorType: "agent", CreatedAt: at, UpdatedAt: at, Metadata: map[string]any{"status": "running"}}
		receipt, err := repo.CreateMessageWithConversationReceipt(ctx, m)
		require.NoError(t, err)
		svc.advanceTimeline(receipt)
		m.UpdatedAt = at.Add(50 * time.Millisecond)
		m.Metadata["status"] = "complete"
		receipt, err = repo.UpdateMessageWithConversationReceipt(ctx, m)
		require.NoError(t, err)
		svc.advanceTimeline(receipt)
		if n%5 == 4 {
			summary, ok, err := svc.timelineHeader(ctx, "session", first.ID)
			require.NoError(t, err)
			require.True(t, ok, "unexpected rescan at %d", n)
			require.Equal(t, 2000+n+1, summary.Count)
			require.True(t, summary.Running, "original active tool must still be visible")
		}
	}
	final, err := svc.ReadTimeline(ctx, TimelineRequest{SessionID: "session"})
	require.NoError(t, err)
	require.Equal(t, 2300, final.Rows[0].Count)
	svc.SetTimelineSubscribed("session", false)
	_, ok, err := svc.timelineHeader(ctx, "session", first.ID)
	require.NoError(t, err)
	require.False(t, ok)
}

func TestTimelineReadsOutsideTheWindow(t *testing.T) {
	svc, repo := timelineDB(t, 300)
	ctx := context.Background()
	at := time.Unix(0, 0).UTC()
	add := func(m *models.Message) {
		m.TaskSessionID, m.TaskID, m.TurnID, m.AuthorType = "session", "task", "turn", "agent"
		require.NoError(t, repo.CreateMessage(ctx, m))
	}
	add(&models.Message{ID: "early-setup", Type: "script_execution", CreatedAt: at, UpdatedAt: at, Metadata: map[string]any{"script_type": "setup"}})
	add(&models.Message{ID: "early-todo", Type: "todo", CreatedAt: at, UpdatedAt: at})
	later := time.Unix(1000, 0).UTC()
	monitor := map[string]any{"normalized": map[string]any{"generic": map[string]any{"output": map[string]any{"monitor": map[string]any{"status": "running"}}}}}
	add(&models.Message{ID: "monitor", Type: "tool_execute", CreatedAt: later, UpdatedAt: later, Metadata: monitor})
	for i := 0; i < 300; i++ {
		when := later.Add(time.Duration(i+1) * time.Second)
		add(&models.Message{ID: fmt.Sprintf("note-%03d", i), Type: "message", Content: "note", CreatedAt: when, UpdatedAt: when})
	}
	window, err := svc.ReadTimeline(ctx, TimelineRequest{SessionID: "session"})
	require.NoError(t, err)
	require.Equal(t, "early-todo", window.Context["todo"].ID)
	require.Contains(t, window.Context, "setup:early-setup")

	all, err := svc.ReadTimeline(ctx, TimelineRequest{SessionID: "session", Around: "monitor"})
	require.NoError(t, err)
	monitorRow := slices.IndexFunc(all.Rows, func(r TimelineRow) bool { return r.ID == "monitor" })
	require.GreaterOrEqual(t, monitorRow, 0, "a monitor stays a standalone row")

	_, err = svc.ReadTimeline(ctx, TimelineRequest{SessionID: "session", Before: "missing"})
	require.ErrorIs(t, err, repoerrors.ErrTaskNotFound)
}

func timelineFixture(t testing.TB, n int) []*models.Message {
	t.Helper()
	var recipe struct {
		OperationMix []string
		Runs         []struct {
			OperationCount, StartOffsetMS, IntervalMS int
			FirstMessageID, LastMessageID             string
		}
	}
	data, err := os.ReadFile("testdata/timeline.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &recipe))
	for _, run := range recipe.Runs {
		if run.OperationCount != n {
			continue
		}
		messages := make([]*models.Message, 0, n)
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("timeline-tool-%d-%0*d", n, len(fmt.Sprint(n)), i+1)
			at := time.UnixMilli(int64(run.StartOffsetMS + i*run.IntervalMS)).UTC()
			messages = append(messages, &models.Message{ID: id, TaskSessionID: "session", TaskID: "task", TurnID: "turn", Type: models.MessageType(recipe.OperationMix[i%len(recipe.OperationMix)]), AuthorType: "agent", CreatedAt: at, UpdatedAt: at, Metadata: map[string]any{"status": "complete", "tool_call_id": id}})
		}
		require.Equal(t, run.FirstMessageID, messages[0].ID)
		require.Equal(t, run.LastMessageID, messages[n-1].ID)
		messages[n-1].Metadata["status"] = "running"
		return messages
	}
	t.Fatalf("missing recipe %d", n)
	return nil
}

func TestTimelineNested(t *testing.T) {
	children := timelineFixture(t, 300)
	parent := &models.Message{ID: "parent", Type: "tool_call", TurnID: "turn", Metadata: map[string]any{"normalized": map[string]any{"kind": "subagent_task"}, "tool_call_id": "owner"}}
	for _, m := range children {
		m.Metadata["parent_tool_call_id"] = "owner"
	}
	children[0].Metadata["normalized"] = map[string]any{"kind": "subagent_task"}
	leaf := &models.Message{ID: "leaf", Type: "tool_read", TurnID: "turn", Metadata: map[string]any{"parent_tool_call_id": children[0].ID}}
	idx := buildTimelineIndex(append(append([]*models.Message{parent}, children...), leaf))
	out, _, err := idx.window(TimelineRequest{Around: "leaf", Limit: 20}, false)
	require.NoError(t, err)
	require.Len(t, out.Rows, 1)
	require.Equal(t, 300, out.Rows[0].Children.Count)
	require.Equal(t, []string{"parent", children[0].ID, "leaf"}, out.Path)
	details, _, err := idx.window(TimelineRequest{ParentID: "parent", Epoch: out.Rows[0].Children.Epoch, Around: children[0].ID, Limit: 20}, false)
	require.NoError(t, err)
	require.Equal(t, 1, details.Rows[0].Children.Count)
	require.NotEmpty(t, details.After)
}

func TestTimelineChildSummaryCountsToolsSeparately(t *testing.T) {
	children := timelineFixture(t, 300)[:3]
	children[1].Type = models.MessageTypeMessage
	parent := &models.Message{ID: "parent", Type: "tool_call", TurnID: "turn", Metadata: map[string]any{"normalized": map[string]any{"kind": "subagent_task"}, "tool_call_id": "owner"}}
	for _, m := range children {
		m.Metadata["parent_tool_call_id"] = "owner"
	}
	idx := buildTimelineIndex(append([]*models.Message{parent}, children...))
	out, _, err := idx.window(TimelineRequest{Limit: 20}, false)
	require.NoError(t, err)
	require.Equal(t, 3, out.Rows[0].Children.Count)
	require.Equal(t, 2, out.Rows[0].Children.ToolCount)
}

func TestTimelinePairs(t *testing.T) {
	rows := timelineFixture(t, 300)[:2]
	for i, m := range rows {
		m.Type = "tool_execute"
		m.Metadata["tool_call_id"] = []string{`"session":exec-1`, `"session":terminal:exec-1`}[i]
		m.Metadata["normalized"] = map[string]any{"shell_exec": map[string]any{"command": "test"}}
	}

	idx := buildTimelineIndex(rows)
	window, _, err := idx.window(TimelineRequest{Limit: 1}, false)
	require.NoError(t, err)
	require.Equal(t, 1, window.Rows[0].Count)
	details, _, err := idx.window(TimelineRequest{GroupID: window.Rows[0].ID, Epoch: window.Rows[0].Epoch, Limit: 1}, false)
	require.NoError(t, err)
	require.Len(t, details.Rows, 2)
	rows[1].Metadata["normalized"] = map[string]any{"shell_exec": map[string]any{"command": "different"}}
	require.Len(t, timelineOperations(rows), 2)
}

func TestTimelineReaderFacts(t *testing.T) {
	rows := timelineFixture(t, 300)
	message := func(id string, kind models.MessageType, metadata map[string]any) *models.Message {
		return &models.Message{ID: id, TaskSessionID: "session", TurnID: "turn", Type: kind, AuthorType: "agent", Metadata: metadata}
	}
	users := []*models.Message{}
	for _, id := range []string{"a", "b", "c"} {
		m := message(id, "message", nil)
		m.AuthorType = "user"
		m.Content = "same"
		users = append(users, m)
	}
	src := []*models.Message{users[0], users[1], message("todo1", "todo", nil), message("setup", "script_execution", map[string]any{"script_type": "setup"}),
		message("boot1", "script_execution", map[string]any{"script_type": "agent_boot", "is_resuming": true}), message("placeholder", "status", map[string]any{"empty_turn": true}),
		message("plan1", "agent_plan", map[string]any{"tool_call_id": "agent-plan:1"})}
	src = append(src, rows...)
	src = append(src, message("perm", "permission_request", map[string]any{"tool_call_id": timelineCall(rows[0]), "status": "pending"}),
		message("boot2", "script_execution", map[string]any{"script_type": "agent_boot", "is_resuming": true}),
		message("plan2", "agent_plan", map[string]any{"tool_call_id": "agent-plan:1"}), message("todo2", "todo", nil), users[2])
	idx := buildTimelineIndex(src)
	window, _, err := idx.window(TimelineRequest{Limit: 20}, false)
	require.NoError(t, err)
	require.Equal(t, "setup", window.Context["setup"].ID)
	require.Equal(t, "todo2", window.Context["todo"].ID)
	require.Equal(t, "boot2", window.Context["boot"].ID)
	require.Len(t, window.Pending, 1)
	require.Len(t, window.Rows, 7)
	require.Equal(t, 300, window.Rows[2].Count)
	require.False(t, window.Rows[2].FoldEligible)
	require.Equal(t, "b", window.Rows[0].NextUserID)
	require.Empty(t, window.Rows[1].NextUserID)
	require.True(t, window.Coverage["turn"].StartComplete)
	last, _, err := idx.window(TimelineRequest{Limit: 2}, false)
	require.NoError(t, err)
	require.False(t, last.Coverage["turn"].StartComplete)
	prev, _, err := idx.window(TimelineRequest{Limit: 3, Before: last.Before}, false)
	require.NoError(t, err)
	require.Equal(t, 300, prev.Rows[0].Count)
	require.False(t, prev.Coverage["turn"].EndComplete)
}

func timelineDB(t testing.TB, n int) (*Service, *sqlite.Repository) {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "timeline.db"))
	require.NoError(t, err)
	x := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = x.Close() })
	r, err := sqlite.NewWithDB(x, x, nil)
	require.NoError(t, err)
	ctx := context.Background()
	require.NoError(t, r.CreateTask(ctx, &models.Task{ID: "task", Title: "timeline"}))
	require.NoError(t, r.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateRunning}))
	require.NoError(t, r.CreateTurn(ctx, &models.Turn{ID: "turn", TaskID: "task", TaskSessionID: "session", StartedAt: time.Unix(0, 0)}))
	for _, m := range timelineFixture(t, n) {
		m.Content = strings.Repeat("output ", 64)
		require.NoError(t, r.CreateMessage(ctx, m))
	}
	return &Service{messages: r}, r
}

func BenchmarkTimelineProjection(b *testing.B) {
	for _, n := range []int{300, 2000} {
		svc, _ := timelineDB(b, n)
		b.Run(fmt.Sprintf("%d/compact", n), func(b *testing.B) {
			for b.Loop() {
				window, err := svc.ReadTimeline(context.Background(), TimelineRequest{SessionID: "session"})
				require.NoError(b, err)
				require.Equal(b, n, window.Rows[0].Count)
				_, err = json.Marshal(window)
				require.NoError(b, err)
			}
		})
		b.Run(fmt.Sprintf("%d/raw", n), func(b *testing.B) {
			for b.Loop() {
				req := ListMessagesRequest{TaskSessionID: "session", Limit: 100, Sort: "desc", IncludeTurns: true}
				for {
					window, err := svc.ListMessagesWithTurnWindow(context.Background(), req)
					require.NoError(b, err)
					_, err = json.Marshal(window.Messages)
					require.NoError(b, err)
					if !window.HasMore {
						break
					}
					req.Before = window.Messages[len(window.Messages)-1].ID
					req.Limit = 20
				}
			}
		})
	}
}
