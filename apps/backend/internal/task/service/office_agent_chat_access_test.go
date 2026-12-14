package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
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

func TestOrdinaryTaskDeletionCannotDeleteOfficeAgentChat(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedTeamWorkspace(t, repo, true)
	task := &models.Task{ID: "chat-delete", WorkspaceID: "ws-team", Title: "Agent chat", Origin: models.TaskOriginOfficeAgentChat, State: v1.TaskStateCreated, Priority: "medium"}
	if err := repo.CreateTask(context.Background(), task); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeleteTask(ctxAsRole("user-ana", authn.RoleMember), task.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("DeleteTask Office agent chat = %v, want forbidden", err)
	}
	if _, err := repo.GetTask(context.Background(), task.ID); err != nil {
		t.Fatalf("backing chat task was deleted: %v", err)
	}
	handoff := NewHandoffService(repo, repo, nil, nil, nil, nil)
	if _, err := handoff.DeleteTaskTree(context.Background(), task.ID, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("DeleteTaskTree Office agent chat = %v, want forbidden", err)
	}
	if _, err := repo.GetTask(context.Background(), task.ID); err != nil {
		t.Fatalf("cascade delete removed backing chat task: %v", err)
	}
}
