package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		t.Run("canonical equivalent policies allow transfer", func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET completion_conditions = ? WHERE id = ?`,
				`{"version":1,"state":"ready","required_ci":true}`, "step-source-work")
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET completion_conditions = ? WHERE id = ?`,
				`{"human_approval":false,"required_ci":true,"state":"ready","version":1}`, "step-destination-work")
			if _, err := repo.TransferTask(context.Background(), taskTransferCommand(task)); err != nil {
				t.Fatalf("equivalent policy transfer: %v", err)
			}
		})

		t.Run("different policies reject before moving the task", func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET completion_conditions = ? WHERE id = ?`,
				`{"version":1,"state":"ready","required_ci":true}`, "step-source-work")
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET completion_conditions = ? WHERE id = ?`,
				`{"version":1,"state":"ready","required_ci":true,"human_approval":true}`, "step-destination-work")
			if _, err := repo.TransferTask(context.Background(), taskTransferCommand(task)); !errors.Is(err, repoerrors.ErrTaskTransferConflict) {
				t.Fatalf("different policy transfer error = %v, want conflict", err)
			}
			got, err := repo.GetTask(context.Background(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.WorkflowStepID != "step-source-work" {
				t.Fatalf("task moved to %q after incompatible policy transfer", got.WorkflowStepID)
			}
		})

		t.Run("canonical equivalent early stop policies allow transfer", func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET early_stop = ? WHERE id = ?`,
				`{"max_continues":5,"then":"user"}`, "step-source-work")
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET early_stop = ? WHERE id = ?`,
				`{"then":"user","max_continues":5}`, "step-destination-work")
			if _, err := repo.TransferTask(context.Background(), taskTransferCommand(task)); err != nil {
				t.Fatalf("equivalent early stop policy transfer: %v", err)
			}
		})

		t.Run("different early stop policies reject before moving the task", func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET early_stop = ? WHERE id = ?`,
				`{"max_continues":5,"then":"user"}`, "step-source-work")
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET early_stop = ? WHERE id = ?`,
				`{"max_continues":5,"then":"initial_agent"}`, "step-destination-work")
			if _, err := repo.TransferTask(context.Background(), taskTransferCommand(task)); !errors.Is(err, repoerrors.ErrTaskTransferConflict) {
				t.Fatalf("different early stop policy transfer error = %v, want conflict", err)
			}
			got, err := repo.GetTask(context.Background(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.WorkflowStepID != "step-source-work" {
				t.Fatalf("task moved to %q after incompatible early stop policy", got.WorkflowStepID)
			}
		})
	})
}
