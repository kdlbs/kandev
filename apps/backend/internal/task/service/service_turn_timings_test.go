package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

func TestListSessionTurnTimingsService(t *testing.T) {
	svc, _, _ := newMessageTestService(t)
	ctx := context.Background()

	result, err := svc.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "ws-msg", SessionID: "sess-msg", Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListSessionTurnTimings: %v", err)
	}
	if !result.TargetVisible || len(result.Items) != 1 || result.Items[0].TurnID != "turn-msg" {
		t.Fatalf("turn timings = %+v, want the seeded open turn", result)
	}
	if result.Items[0].CompletedAt != nil {
		t.Fatalf("open turn completion = %v, want nil", result.Items[0].CompletedAt)
	}

	taskResult, err := svc.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "ws-msg", TaskID: "task-msg", Limit: 10,
	})
	if err != nil || !taskResult.TargetVisible || len(taskResult.Items) != 1 {
		t.Fatalf("task turn timings = %+v, err=%v", taskResult, err)
	}

	for _, workspaceID := range []string{""} {
		if _, err := svc.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
			WorkspaceID: workspaceID, SessionID: "sess-msg", Limit: 10,
		}); !errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
			t.Fatalf("workspace %q error = %v, want ErrWorkspaceNotFound", workspaceID, err)
		}
	}
	missing, err := svc.ListSessionTurnTimings(ctx, models.SessionTurnTimingFilter{
		WorkspaceID: "ws-missing", SessionID: "sess-msg", Limit: 10,
	})
	if err != nil || missing.TargetVisible || len(missing.Items) != 0 {
		t.Fatalf("missing workspace read = %+v, err=%v; want an invisible target", missing, err)
	}
}
