package dashboard_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/office/dashboard"
	"github.com/kandev/kandev/internal/office/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func markTaskRequiresHumanApproval(t *testing.T, deps *testDeps, taskID string) {
	t.Helper()
	metadata, err := json.Marshal(map[string]interface{}{
		taskmodels.MetaKeyOfficeRequireHumanApproval: true,
	})
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	if _, err := deps.db.Exec(`UPDATE tasks SET metadata = ? WHERE id = ?`, string(metadata), taskID); err != nil {
		t.Fatalf("update task metadata: %v", err)
	}
}

func TestUpdateTaskStatus_HumanApprovalSnapshotBlocksCompletion(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "human-gate", "ws-human", "Human gate", "in_review", 0)
	markTaskRequiresHumanApproval(t, deps, "human-gate")

	err := deps.svc.UpdateTaskStatus(context.Background(), dashboard.TaskStatusUpdateRequest{
		TaskID:    "human-gate",
		NewStatus: "done",
	})
	var pending *dashboard.ApprovalsPendingError
	if !errors.As(err, &pending) {
		t.Fatalf("err = %v, want *ApprovalsPendingError", err)
	}
	if pending.ReasonCode() != dashboard.ApprovalGateReasonApprovals {
		t.Errorf("reason = %q, want %q", pending.ReasonCode(), dashboard.ApprovalGateReasonApprovals)
	}
	if len(pending.Pending) != 1 {
		t.Fatalf("pending = %v, want one implicit human approver", pending.Pending)
	}
	if state := readTaskState(t, deps, "human-gate"); state != "REVIEW" {
		t.Errorf("state = %q, want REVIEW", state)
	}
}

func TestUpdateTaskStatus_HumanApprovalClearsGate(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "human-clear", "ws-human", "Human clear", "in_review", 0)
	markTaskRequiresHumanApproval(t, deps, "human-clear")

	if _, err := deps.svc.ApproveTask(context.Background(),
		models.DeciderTypeUser, "user", "human-clear", "looks good"); err != nil {
		t.Fatalf("approve task as human: %v", err)
	}
	if err := deps.svc.UpdateTaskStatus(context.Background(), dashboard.TaskStatusUpdateRequest{
		TaskID:    "human-clear",
		NewStatus: "done",
	}); err != nil {
		t.Fatalf("complete after human approval: %v", err)
	}
	if state := readTaskState(t, deps, "human-clear"); state != "COMPLETED" {
		t.Errorf("state = %q, want COMPLETED", state)
	}
}

func TestUpdateTaskStatus_NoApprovalSnapshotKeepsCurrentBehavior(t *testing.T) {
	deps := newTestDeps(t)
	insertTestTask(t, deps.db, "no-policy", "ws-human", "No policy", "in_review", 0)

	if err := deps.svc.UpdateTaskStatus(context.Background(), dashboard.TaskStatusUpdateRequest{
		TaskID:    "no-policy",
		NewStatus: "done",
	}); err != nil {
		t.Fatalf("complete without policy: %v", err)
	}
}
