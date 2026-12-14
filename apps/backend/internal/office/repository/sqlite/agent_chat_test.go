package sqlite_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/stretchr/testify/require"
)

func TestAgentChatWorkingRequiresOutputOnItsOpenTurn(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := repo.ExecRaw(ctx, query, args...)
		require.NoError(t, err)
	}
	ensureSessionTables(t, repo)
	exec("ALTER TABLE task_session_messages ADD COLUMN turn_id TEXT")
	exec("CREATE TABLE task_session_turns (id TEXT PRIMARY KEY, task_session_id TEXT, started_at TIMESTAMP, completed_at TIMESTAMP)")
	exec("INSERT INTO workspaces (id,office_workflow_id) VALUES ('w','office')")
	msg, err := repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "send", "Hello", "")
	require.NoError(t, err)
	exec(`INSERT INTO runs (id,agent_profile_id,reason,status,session_id,idempotency_key,payload,requested_at,claimed_at)
 VALUES ('r','a','task_comment','claimed','s',?, ?,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`,
		"task_comment:"+msg.ID, `{"task_id":"`+msg.TaskID+`"}`)
	status := func(want string) {
		t.Helper()
		rows, err := repo.AgentChatStatuses(ctx, "w")
		require.NoError(t, err)
		require.Equal(t, want, rows["a"].Status)
	}
	status("claimed")
	exec(`INSERT INTO task_sessions (id,task_id,agent_profile_id,state,started_at,updated_at)
 VALUES ('s',?,'a','RUNNING',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`, msg.TaskID)
	exec("INSERT INTO task_session_turns VALUES ('t','s',CURRENT_TIMESTAMP,NULL)")
	exec(`INSERT INTO task_session_messages (id,task_session_id,type,author_type,turn_id,created_at)
 VALUES ('m','s','status','agent','t',CURRENT_TIMESTAMP)`)
	status("claimed")
	exec("UPDATE task_session_messages SET type='thinking' WHERE id='m'")
	status("running")
	delivery, err := repo.AgentChatDelivery(ctx, []string{msg.ID})
	require.NoError(t, err)
	require.NotNil(t, delivery[msg.ID].Activity)
	require.Equal(t, "thinking", delivery[msg.ID].Activity.Kind)
	require.False(t, delivery[msg.ID].Activity.At.IsZero())
	exec("UPDATE task_sessions SET state='WAITING_FOR_INPUT' WHERE id='s'")
	status("claimed")
	exec("UPDATE task_sessions SET state='RUNNING' WHERE id='s'")
	exec("UPDATE task_session_turns SET completed_at=CURRENT_TIMESTAMP WHERE id='t'")
	status("claimed")
	exec("UPDATE runs SET status='finished' WHERE id='r'")
	status("finished")
}

func TestOfficeAgentChatFirstSendAndReplay(t *testing.T) {
	repo := newSearchTestRepo(t)
	ctx := context.Background()
	if _, err := repo.ExecRaw(ctx, "INSERT INTO workspaces (id,office_workflow_id) VALUES ('w','office')"); err != nil {
		t.Fatal(err)
	}
	page, err := repo.AgentChatHistory(ctx, "w", "a", "")
	if err != nil || len(page.Messages) != 0 {
		t.Fatalf("empty chat: %+v, %v", page, err)
	}
	_, err = repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "bad-project", "hello", "missing")
	require.ErrorIs(t, err, sqlite.ErrInvalidChatProject)
	var workers sync.WaitGroup
	ids := make(chan string, 2)
	for range 2 {
		workers.Go(func() {
			msg, err := repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "occurrence", "hello", "")
			if err != nil {
				t.Error(err)
				return
			}
			ids <- msg.ID
		})
	}
	workers.Wait()
	close(ids)
	first := <-ids
	if other := <-ids; first == "" || other != first {
		t.Fatalf("duplicate sends: %q, %q", first, other)
	}
	if _, err := repo.SaveAgentChatMessage(ctx, "w", "a", "owner", "occurrence", "different", ""); !errors.Is(err, sqlite.ErrChatMessageConflict) {
		t.Fatalf("reuse: %v", err)
	}
	page, err = repo.AgentChatHistory(ctx, "w", "a", "")
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Body != "hello" {
		t.Fatalf("history: %+v, %v", page, err)
	}
	results, err := repo.SearchTasks(ctx, "w", "Agent chat", 50)
	if err != nil || len(results) != 0 {
		t.Fatalf("chat in task search: %v, %v", results, err)
	}
	if err := repo.RecordChatDelivery(ctx, first); err != nil {
		t.Fatal(err)
	}
	states, err := repo.AgentChatDelivery(ctx, []string{first})
	if err != nil || states[first].Status != "received" {
		t.Fatalf("delivery after retention: %v, %v", states, err)
	}
	for _, key := range [][2]string{{"w", "b"}, {"other", "a"}} {
		p, err := repo.AgentChatHistory(ctx, key[0], key[1], "")
		if err != nil || len(p.Messages) != 0 {
			t.Fatalf("foreign transcript: %+v, %v", p, err)
		}
	}
}
