package handlers

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type retainedHistoryReader struct{ *workspaceReuseReader }

func (r retainedHistoryReader) GetTask(_ context.Context, id string) (*models.Task, error) {
	return &models.Task{ID: id, WorkspaceID: "workspace"}, nil
}

func TestSharedGitHistoryReadsRetainedExecutions(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		envID     string
		session   models.TaskSessionState
		execution v1.AgentStatus
	}{
		{name: "completed execution", envID: "env-a", session: models.TaskSessionStateCompleted, execution: v1.AgentStatusCompleted},
		{name: "session without environment", session: models.TaskSessionStateRunning, execution: v1.AgentStatusRunning},
	} {
		for _, action := range []string{ws.ActionSessionGitCommits, ws.ActionSessionCumulativeDiff} {
			for _, caller := range []string{"viewer", "executor"} {
				t.Run(scenario.name+"/"+action+"/"+caller, func(t *testing.T) {
					fixture := newWorkspaceReuseFixture(t, false)
					fixture.reader.sessions["session-retained"] = &models.TaskSession{
						ID: "session-retained", TaskID: "task-a", TaskEnvironmentID: scenario.envID, State: scenario.session,
					}
					reader := retainedHistoryReader{fixture.reader}
					fixture.mgr.SetExecutorProfileReader(reader)
					serverURL, _ := url.Parse(fixture.liveServer.URL)
					port, _ := strconv.Atoi(serverURL.Port())
					execution := &lifecycle.AgentExecution{
						ID: "exec-retained", TaskID: "task-a", SessionID: "session-retained",
						TaskEnvironmentID: scenario.envID, WorkspacePath: "/workspace/task-a", Status: scenario.execution,
					}
					execution.SetAgentCtlClientForTesting(agentctl.NewClient(serverURL.Hostname(), port, newTestLogger()))
					if err := fixture.mgr.ExecutionStoreForTesting().Add(execution); err != nil {
						t.Fatal(err)
					}
					var deniedCallerChecks atomic.Int32
					fixture.mgr.SetSessionExecAccessChecker(func(ctx context.Context, _ string) error {
						if ctx.Value(gitHistoryCallerContextKey{}) == "viewer" {
							deniedCallerChecks.Add(1)
							return taskservice.ErrForbidden
						}
						return nil
					})
					handlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
						baseCommits: map[string]string{"session-retained": "base-sha"},
					}, newTestLogger())
					msg, _ := historyReadRequest(t, action, "session-retained")
					response, err := invokeHistoryRead(handlers, gitHistoryCallerContext(context.Background(), caller), action, msg)
					if err != nil || response == nil || response.Type == ws.MessageTypeError {
						t.Fatalf("history response = (%#v, %v)", response, err)
					}
					var payload map[string]any
					if err := json.Unmarshal(response.Payload, &payload); err != nil {
						t.Fatal(err)
					}
					if payload["ready"] == false || (payload["commits"] == nil && payload["cumulative_diff"] == nil) {
						t.Fatalf("retained history payload = %#v", payload)
					}
					if caller == "viewer" && deniedCallerChecks.Load() != 0 {
						t.Fatalf("viewer was checked for session.exec %d times", deniedCallerChecks.Load())
					}
				})
			}
		}
	}
}

func TestSharedGitHistoryDoesNotRecoverForViewerWithoutRetainedExecution(t *testing.T) {
	for _, action := range []string{ws.ActionSessionGitCommits, ws.ActionSessionCumulativeDiff} {
		t.Run(action, func(t *testing.T) {
			fixture := newWorkspaceReuseFixture(t, false)
			fixture.mgr.SetSessionExecAccessChecker(func(ctx context.Context, _ string) error {
				if ctx.Value(gitHistoryCallerContextKey{}) == "viewer" {
					return taskservice.ErrForbidden
				}
				return nil
			})
			handlers := NewGitHandlers(fixture.mgr, &mockSessionReader{
				baseCommits: map[string]string{"session-live": "base-sha"},
			}, newTestLogger())
			msg, _ := historyReadRequest(t, action, "session-live")
			response, err := invokeHistoryRead(handlers, gitHistoryCallerContext(context.Background(), "viewer"), action, msg)
			requireReadyFalse(t, response, err)
			if _, exists := fixture.mgr.ExecutionStoreForTesting().GetBySessionID("session-live"); exists {
				t.Fatal("viewer recovery registered an execution")
			}
		})
	}
}

func historyReadRequest(t *testing.T, action, sessionID string) (*ws.Message, error) {
	t.Helper()
	if action == ws.ActionSessionGitCommits {
		return ws.NewRequest("history", action, GitCommitsRequest{SessionID: sessionID, Limit: 5})
	}
	return ws.NewRequest("history", action, CumulativeDiffRequest{SessionID: sessionID})
}

func invokeHistoryRead(handlers *GitHandlers, ctx context.Context, action string, msg *ws.Message) (*ws.Message, error) {
	if action == ws.ActionSessionGitCommits {
		return handlers.wsGitCommits(ctx, msg)
	}
	return handlers.wsCumulativeDiff(ctx, msg)
}
