package sqlite

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestTimelineCursorSQLite(t *testing.T) {
	assertTimelineCursor(t, newRepoForSessionTests(t))
}

func TestTimelineCursorPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	assertTimelineCursor(t, repo)
}

func assertTimelineCursor(t *testing.T, r *Repository) {
	ctx := context.Background()
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	require.NoError(t, r.CreateTask(ctx, &models.Task{ID: "task", Title: "Timeline"}))
	require.NoError(t, r.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateRunning}))
	require.NoError(t, r.CreateTurn(ctx, &models.Turn{ID: "turn", TaskSessionID: "session", TaskID: "task", StartedAt: base}))
	for i := 0; i < 300; i++ {
		at := base.Add(time.Duration(i/275) * time.Microsecond)
		m := &models.Message{ID: fmt.Sprintf("tool-%03d", i), TaskSessionID: "session", TaskID: "task", TurnID: "turn", Type: "tool_read", AuthorType: "agent", CreatedAt: at, UpdatedAt: at, Content: "body", Metadata: map[string]any{"status": "complete"}}
		require.NoError(t, r.CreateMessage(ctx, m))
	}
	window, err := r.ReadTimelineSource(ctx, "session", false, func(rows []*models.Message, more bool) ([]*models.Message, error) {
		if more {
			return nil, nil
		}
		require.False(t, more)
		require.Len(t, rows, 300)
		for i, m := range rows {
			require.Equal(t, fmt.Sprintf("tool-%03d", 299-i), m.ID)
			require.Empty(t, m.Content)
		}
		return rows[254:258], nil
	})
	require.NoError(t, err)
	require.Len(t, window.Turns, 1)
	require.Len(t, window.Messages, 4)
	for _, m := range window.Messages {
		require.Equal(t, "body", m.Content)
	}
	for _, opts := range []models.ListMessagesOptions{
		{Before: "tool-044", Limit: 3, Sort: "desc"},
		{Around: "tool-043", Limit: 3, Sort: "desc"},
	} {
		window, err := r.ReadMessageTurnWindow(ctx, "session", opts)
		require.NoError(t, err)
		require.Len(t, window.Messages, 3)
		first := 43
		if opts.Around != "" {
			first = 45 // The raw around window includes the target and its newer neighbors.
		}
		for i, m := range window.Messages {
			require.Equal(t, fmt.Sprintf("tool-%03d", first-i), m.ID)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = r.ReadTimelineSource(cancelled, "session", false, func([]*models.Message, bool) ([]*models.Message, error) {
		t.Fatal("cancelled scan reached projection")
		return nil, nil
	})
	require.ErrorIs(t, err, context.Canceled)
}
