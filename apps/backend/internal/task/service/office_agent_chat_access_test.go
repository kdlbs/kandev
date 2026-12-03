package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestOfficeAgentChatTaskAndSessionAccess(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedTeamWorkspace(t, repo, true)
	task := &models.Task{ID: "chat", WorkspaceID: "ws-team", Title: "Agent chat", Origin: models.TaskOriginOfficeAgentChat, State: v1.TaskStateCreated, Priority: "medium"}
	if err := repo.CreateTask(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTaskSession(context.Background(), &models.TaskSession{ID: "session-chat", TaskID: task.ID, State: models.TaskSessionStateCreated}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id      string
		allowed bool
	}{{"user-ana", true}, {"user-bruno", false}} {
		ctx := ctxAsRole(tc.id, authn.RoleMember)
		for _, err := range []error{svc.AuthorizeTaskAccess(ctx, task.ID), svc.AuthorizeSessionAccess(ctx, "session-chat"), svc.AuthorizeTaskSessionPromptAccess(ctx, task.ID, "session-chat")} {
			if (err == nil) != tc.allowed {
				t.Errorf("%s: allowed=%v, error=%v", tc.id, tc.allowed, err)
			}
		}
	}
}
