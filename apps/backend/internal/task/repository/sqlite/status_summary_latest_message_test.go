package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/statussummary"
	"github.com/kandev/kandev/internal/testutil"
)

func runLatestMessageContract(t *testing.T, repo *Repository, db *sqlx.DB) {
	ctx := context.Background()
	seed := newUnreadSeed(t, repo, db, "task-latest", "s-plain", "s-question", "s-question-tail", "s-walk", "s-silent", "s-long")
	other := newUnreadSeed(t, repo, db, "task-latest-other", "s-other")

	seed.add(t, "s-plain", "p-1", "message", "Older", nil)
	plainAt := seed.add(t, "s-plain", "p-2", "message", "**Newest** text", nil)
	seed.add(t, "s-plain", "p-3", "tool_execute", "ls", nil)
	seed.addAuthored(t, "s-plain", "p-4", "user", "message", "my prompt", nil)
	seed.add(t, "s-plain", "p-5", "message", "from a subagent", map[string]interface{}{"parent_tool_call_id": "tool-1"})

	seed.add(t, "s-question", "q-1", "clarification_request", "Which region?", map[string]interface{}{
		"pending_id": "p-question", "question_index": 0, "status": "pending",
	})
	seed.add(t, "s-question", "q-2", "clarification_request", "Which size?", map[string]interface{}{
		"pending_id": "p-question", "question_index": 1, "status": "pending",
	})
	seed.add(t, "s-question", "q-3", "clarification_request", "Which name?", map[string]interface{}{
		"pending_id": "p-question", "question_index": 2, "status": "pending",
	})
	seed.add(t, "s-question", "q-4", "clarification_request", "Which day?", map[string]interface{}{
		"pending_id": "p-question", "question_index": 3, "status": "pending",
	})
	seed.add(t, "s-question", "q-5", "message", "I have a few questions.", nil)
	seed.add(t, "s-question-tail", "q-tail", "clarification_request", "Which environment?", map[string]interface{}{
		"pending_id": "p-tail", "question_index": 0, "status": "pending",
	})
	for index := range latestMessageTailLimit + 2 {
		seed.add(t, "s-question-tail", fmt.Sprintf("qt-%02d", index), "message", "Newer text", nil)
	}

	// The only readable message lies behind more rejected rows than one walk
	// page holds.
	seed.add(t, "s-walk", "w-0", "message", "Found in the end", nil)
	for index := range latestMessageTailLimit + latestMessageWalkLimit + 2 {
		seed.add(t, "s-walk", fmt.Sprintf("w-%03d", index+1), "message", "---", nil)
	}
	seed.add(t, "s-silent", "n-1", "status", "New session started", nil)
	seed.add(t, "s-long", "l-1", "message", strings.Repeat("ü", 3*statussummary.LatestMessageSourceBytes), nil)
	other.add(t, "s-other", "o-1", "message", "Other task", nil)

	if got, err := repo.LoadTaskStatusSummaryLatestMessages(ctx, []string{"task-latest"}); err != nil || got != nil {
		t.Fatalf("turned off: got %v, %v, want nil", got, err)
	}
	repo.SetLatestMessageEnabled(true)
	got, err := repo.LoadTaskStatusSummaryLatestMessages(ctx, []string{"task-latest", "task-latest-other", "task-missing"})
	if err != nil {
		t.Fatal(err)
	}
	for sessionID, want := range map[string]string{
		"s-plain": "Newest text", "s-question": "I have a few questions.", "s-walk": "Found in the end",
	} {
		if message := got["task-latest"][sessionID].Newest; message.Preview != want || message.SessionID != sessionID {
			t.Errorf("%s = %+v, want preview %q", sessionID, message, want)
		}
	}
	if question := got["task-latest"]["s-question"].Question; question.Preview != "Which region?" {
		t.Errorf("question = %+v, want the first of the bundle", question)
	}
	if question := got["task-latest"]["s-question-tail"].Question; question.Preview != "Which environment?" {
		t.Errorf("question outside the message tail = %+v, want the pending question", question)
	}
	if newest := got["task-latest"]["s-question-tail"].Newest.Preview; newest != "Newer text" {
		t.Errorf("newest text beside the pending question = %q, want newer text", newest)
	}
	if question := got["task-latest"]["s-plain"].Question; question.MessageID != "" {
		t.Errorf("a session without a question has %+v", question)
	}
	if at := got["task-latest"]["s-plain"].Newest.CreatedAt; !at.Equal(plainAt.Truncate(time.Microsecond)) {
		t.Errorf("created_at = %v, want %v", at, plainAt)
	}
	if _, exists := got["task-latest"]["s-silent"]; exists {
		t.Error("a session without an agent message has one")
	}
	if long := got["task-latest"]["s-long"].Newest.Preview; !strings.HasSuffix(long, "ü…") {
		t.Errorf("long message preview = %q", long)
	}
	if len(got) != 2 || got["task-latest-other"]["s-other"].Newest.Preview != "Other task" {
		t.Errorf("tasks are mixed up: %+v", got)
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.3
func TestLoadTaskStatusSummaryLatestMessagesSQLite(t *testing.T) {
	repo := newRepoForEntityTests(t)
	runLatestMessageContract(t, repo, repo.db)
}

func TestPostgresLoadTaskStatusSummaryLatestMessages(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	runLatestMessageContract(t, repo, db)
}

// The database and the live event must give the same preview, or the two
// writers of a summary would keep replacing each other's value.
func TestLatestMessageReadMatchesTheLiveEvent(t *testing.T) {
	repo := newRepoForEntityTests(t)
	repo.SetLatestMessageEnabled(true)
	seed := newUnreadSeed(t, repo, repo.db, "task-same", "s-same")
	for index, content := range []string{
		"Short", strings.Repeat("a long answer ", 2000), strings.Repeat("日本語", 4000), "<!--" + strings.Repeat("ß", 5000) + "-->late",
		"Before\x00after",
	} {
		id := fmt.Sprintf("m-%d", index)
		createdAt := seed.add(t, "s-same", id, "message", content, nil)
		stored, err := repo.LoadTaskStatusSummaryLatestMessages(context.Background(), []string{"task-same"})
		if err != nil {
			t.Fatal(err)
		}
		live := statussummary.LatestMessageFromSource("s-same", id, "agent", "message", content, nil, createdAt)
		if live == nil {
			continue
		}
		if read := stored["task-same"]["s-same"].Newest; !statussummary.EqualLatestMessage(&read, live) {
			t.Errorf("message %d: read %+v, live %+v", index, read, *live)
		}
	}
}

func TestLatestMessageUsesTheAuthorOrderIndex(t *testing.T) {
	repo := newRepoForEntityTests(t)
	query, args := repo.latestMessageQuery([]string{"s-1", "s-2"}, map[string]unreadPosition{}, latestMessageTailLimit)
	rows, err := repo.ro.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	seeks := 0
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(detail, "idx_messages_prompt_user_order (task_session_id=? AND author_type=?)") {
			seeks++
		}
	}
	if err := rows.Err(); err != nil || seeks != 2 {
		t.Fatalf("got %d index seeks for two sessions (%v)", seeks, err)
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
func TestStoredLatestMessageIsHiddenWhileTurnedOff(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedTaskForStatusSummary(t, repo.db, "task-off", "workspace-off")
	repo.SetLatestMessageEnabled(true)
	accepted, err := repo.CompareAndUpdateTaskStatusSummary(ctx, &statussummary.StoredTaskStatusSummary{
		TaskID: "task-off", WorkspaceID: "workspace-off",
		Summary: statussummary.TaskStatusSummary{
			Revision: 1, UpdatedAt: time.Now().UTC(), QueuedPromptCount: 3,
			LatestMessage: &statussummary.LatestMessageSummary{SessionID: "s", MessageID: "m", CreatedAt: time.Now().UTC(), Preview: "text"},
		},
	})
	if err != nil || !accepted {
		t.Fatalf("store: %v %v", accepted, err)
	}
	for _, enabled := range []bool{true, false, true} {
		repo.SetLatestMessageEnabled(enabled)
		rows, err := repo.LoadTaskStatusSummaries(ctx, []string{"task-off"})
		if err != nil {
			t.Fatal(err)
		}
		summary := rows["task-off"]
		if summary == nil || summary.QueuedPromptCount != 3 || (summary.LatestMessage != nil) != enabled {
			t.Fatalf("enabled=%v: %+v", enabled, summary)
		}
	}
}
