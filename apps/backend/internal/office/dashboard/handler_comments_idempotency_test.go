package dashboard_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/office/dashboard"
	"github.com/kandev/kandev/internal/office/models"
)

func postComment(t *testing.T, deps *testDeps, taskID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/office/tasks/"+taskID+"/comments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	deps.router.ServeHTTP(rec, req)
	return rec
}

func TestCreateComment_ReplayBeforeRecipientChange(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-replay", "ws-1", "Replay", "todo", 1)
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-replay", "agent-a"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	body := `{"body":"hello","author_type":"user","client_submission_id":"sub-replay-1","expected_assignee_agent_profile_id":"agent-a"}`
	first := postComment(t, deps, "task-replay", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d: %s", first.Code, first.Body.String())
	}
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-replay", "agent-b"); err != nil {
		t.Fatalf("reassign: %v", err)
	}
	replay := postComment(t, deps, "task-replay", body)
	if replay.Code != http.StatusOK {
		t.Fatalf("replay status = %d: %s", replay.Code, replay.Body.String())
	}
	var firstResp, replayResp dashboard.CommentResponse
	if err := json.Unmarshal(first.Body.Bytes(), &firstResp); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(replay.Body.Bytes(), &replayResp); err != nil {
		t.Fatal(err)
	}
	if firstResp.Comment.ID != replayResp.Comment.ID {
		t.Errorf("replay id = %q, want %q", replayResp.Comment.ID, firstResp.Comment.ID)
	}
}

func TestCreateComment_RejectsSubmissionIDReuseWithDifferentBody(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-reuse", "ws-1", "Reuse", "todo", 1)
	first := postComment(t, deps, "task-reuse", `{"body":"one","author_type":"user","client_submission_id":"sub-reuse-1"}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d: %s", first.Code, first.Body.String())
	}
	second := postComment(t, deps, "task-reuse", `{"body":"two","author_type":"user","client_submission_id":"sub-reuse-1"}`)
	if second.Code != http.StatusConflict {
		t.Fatalf("reuse status = %d, want 409: %s", second.Code, second.Body.String())
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(second.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error_code"] != "submission_conflict" {
		t.Errorf("error_code = %v, want submission_conflict", payload["error_code"])
	}
}

func TestCreateComment_RejectsStaleSession(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-session", "ws-1", "Session", "todo", 1)
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-session", "agent-a"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	createTaskSessionsTable(t, deps)
	if _, err := deps.db.Exec(`INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-other', 'another-task', 'agent-a', 'IDLE', datetime('now'), datetime('now'))`); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	body := `{"body":"hello","author_type":"user","client_submission_id":"sub-session-1","expected_assignee_agent_profile_id":"agent-a","session_id":"session-other"}`
	rec := postComment(t, deps, "task-session", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error_code"] != "session_stale" {
		t.Errorf("error_code = %v, want session_stale", payload["error_code"])
	}
	var count int
	if err := deps.db.Get(&count, `SELECT COUNT(*) FROM task_comments WHERE id = 'sub-session-1'`); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("comments = %d, want none", count)
	}
}

func TestCreateComment_ConcurrentRetriesCreateOneComment(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-concurrent", "ws-1", "Concurrent", "todo", 1)
	body := `{"body":"hello","author_type":"user","client_submission_id":"sub-concurrent-1"}`
	results := make(chan int, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- postComment(t, deps, "task-concurrent", body).Code
		}()
	}
	wg.Wait()
	close(results)
	created, replayed := 0, 0
	for code := range results {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			replayed++
		default:
			t.Fatalf("unexpected status %d", code)
		}
	}
	if created != 1 || replayed != 1 {
		t.Errorf("statuses = %d created, %d replayed; want one each", created, replayed)
	}
	var count int
	if err := deps.db.Get(&count, `SELECT COUNT(*) FROM task_comments WHERE id = 'sub-concurrent-1'`); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("comments = %d, want 1", count)
	}
}

func TestCreateComment_SessionOnlyReplaySurvivesReassignment(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-session-replay", "ws-1", "Session Replay", "todo", 1)
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-session-replay", "agent-a"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	createTaskSessionsTable(t, deps)
	if _, err := deps.db.Exec(`INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES ('session-replay-1', 'task-session-replay', 'agent-a', 'IDLE', datetime('now'), datetime('now'))`); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	body := `{"body":"hello","author_type":"user","client_submission_id":"sub-session-replay","session_id":"session-replay-1"}`
	first := postComment(t, deps, "task-session-replay", body)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d: %s", first.Code, first.Body.String())
	}
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-session-replay", "agent-b"); err != nil {
		t.Fatalf("reassign: %v", err)
	}
	replay := postComment(t, deps, "task-session-replay", body)
	if replay.Code != http.StatusOK {
		t.Fatalf("replay status = %d: %s", replay.Code, replay.Body.String())
	}
	var firstResp, replayResp dashboard.CommentResponse
	if err := json.Unmarshal(first.Body.Bytes(), &firstResp); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(replay.Body.Bytes(), &replayResp); err != nil {
		t.Fatal(err)
	}
	if replayResp.Comment.ID != firstResp.Comment.ID {
		t.Errorf("replay id = %q, want %q", replayResp.Comment.ID, firstResp.Comment.ID)
	}
}

func TestCreateComment_ClientSubmissionIDReplayReturnsCommittedComment(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-comment-idem", "ws-1", "Comment Idempotency", "todo", 1)
	body := `{"body":"Please revise","author_type":"user","client_submission_id":"submission-fixed-1"}`

	first := httptest.NewRequest(http.MethodPost, "/api/v1/office/tasks/task-comment-idem/comments", strings.NewReader(body))
	first.Header.Set("Content-Type", "application/json")
	firstRec := httptest.NewRecorder()
	deps.router.ServeHTTP(firstRec, first)
	if firstRec.Code != http.StatusCreated {
		t.Fatalf("first status = %d, body = %s", firstRec.Code, firstRec.Body.String())
	}
	var firstResp dashboard.CommentResponse
	if err := json.Unmarshal(firstRec.Body.Bytes(), &firstResp); err != nil {
		t.Fatalf("decode first: %v", err)
	}
	if firstResp.Comment == nil || firstResp.Comment.ID != "submission-fixed-1" {
		t.Fatalf("first comment = %+v, want client submission id", firstResp.Comment)
	}

	second := httptest.NewRequest(http.MethodPost, "/api/v1/office/tasks/task-comment-idem/comments", strings.NewReader(body))
	second.Header.Set("Content-Type", "application/json")
	secondRec := httptest.NewRecorder()
	deps.router.ServeHTTP(secondRec, second)
	if secondRec.Code != http.StatusOK {
		t.Fatalf("replay status = %d, body = %s", secondRec.Code, secondRec.Body.String())
	}
	var replay dashboard.CommentResponse
	if err := json.Unmarshal(secondRec.Body.Bytes(), &replay); err != nil {
		t.Fatalf("decode replay: %v", err)
	}
	if replay.Comment == nil || replay.Comment.ID != firstResp.Comment.ID {
		t.Fatalf("replay comment = %+v, want %s", replay.Comment, firstResp.Comment.ID)
	}

	var count int
	if err := deps.db.Get(&count, `SELECT COUNT(*) FROM task_comments WHERE task_id = 'task-comment-idem'`); err != nil {
		t.Fatalf("count comments: %v", err)
	}
	if count != 1 {
		t.Fatalf("comment rows = %d, want 1", count)
	}
}

func TestCreateComment_RejectsStaleExpectedAssignee(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "task-comment-assignee", "ws-1", "Comment Assignee", "todo", 1)
	if _, err := deps.repo.UpdateTaskAssignee(context.Background(), "task-comment-assignee", "agent-current"); err != nil {
		t.Fatalf("assign task: %v", err)
	}
	body := `{"body":"Hello","author_type":"user","expected_assignee_agent_profile_id":"agent-old"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/office/tasks/task-comment-assignee/comments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	deps.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s, want 409", rec.Code, rec.Body.String())
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload["error_code"] != "assignee_changed" {
		t.Errorf("error_code = %v, want assignee_changed", payload["error_code"])
	}
}

func TestCreateComment_ReplayCompletesPendingDispatch(t *testing.T) {
	deps := newTestDeps(t)
	recorder := &recordingReactivity{result: &dashboard.TaskReactivityResult{}}
	deps.svc.SetReactivityApplier(recorder)
	insertTestTask(t, deps.db, "task-dispatch-replay", "ws-1", "Dispatch", "todo", 1)
	comment := &models.TaskComment{
		ID:         "sub-dispatch-replay",
		TaskID:     "task-dispatch-replay",
		AuthorType: "user",
		AuthorID:   "user",
		Body:       "hello",
		Source:     "user",
	}
	created, _, err := deps.repo.CreateTaskCommentIfAdmitted(context.Background(), comment)
	if err != nil || !created {
		t.Fatalf("seed pending comment: created=%v err=%v", created, err)
	}
	body := `{"body":"hello","author_type":"user","client_submission_id":"sub-dispatch-replay"}`
	replay := postComment(t, deps, "task-dispatch-replay", body)
	if replay.Code != http.StatusOK {
		t.Fatalf("replay status = %d: %s", replay.Code, replay.Body.String())
	}
	if len(recorder.calls) != 1 {
		t.Fatalf("reactivity calls = %d, want dispatch recovery", len(recorder.calls))
	}
	var state string
	if err := deps.db.Get(&state, `SELECT dispatch_state FROM task_comments WHERE id = 'sub-dispatch-replay'`); err != nil {
		t.Fatalf("read dispatch state: %v", err)
	}
	if state != "dispatched" {
		t.Fatalf("dispatch_state = %q, want dispatched", state)
	}
}
