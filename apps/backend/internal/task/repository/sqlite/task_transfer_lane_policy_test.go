package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func TestTransferTaskRejectsDifferentCurrentLanePolicies(t *testing.T) {
	for _, assignment := range []string{
		"profile_session_start_policy = 'fresh'",
		"profile_session_end_policy = 'stop'",
		"disable_unclassified_fallback = 1",
		"complete_task_on_enter = 1",
		`session_target = '{"kind":"primary"}'`,
	} {
		t.Run(assignment, func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET `+assignment+` WHERE id = 'step-destination-work'`)
			if _, err := repo.TransferTask(context.Background(), taskTransferCommand(task)); !errors.Is(err, repoerrors.ErrTaskTransferConflict) {
				t.Fatalf("different lane policy: %v, want conflict", err)
			}
		})
	}
}

func TestTransferTaskAcceptsEquivalentLaneWithDifferentName(t *testing.T) {
	repo, task := seedTaskTransferFixture(t)
	command := taskTransferCommand(task)
	command.DestinationStepID = "step-destination-blocked"
	receipt, err := repo.TransferTask(context.Background(), command)
	if err != nil {
		t.Fatalf("TransferTask to a differently named equivalent lane: %v", err)
	}
	if receipt.DestinationStepName != "Blocked" {
		t.Fatalf("destination lane = %q, want Blocked", receipt.DestinationStepName)
	}
}

func TestTransferTaskComparesStepReferencesByStepName(t *testing.T) {
	moveTo := func(stepID string) string {
		return `{"on_turn_complete":[{"type":"move_to_step","config":{"step_id":"` + stepID + `"}}]}`
	}
	sessionTarget := func(stepID string) string { return `{"kind":"step","step_id":"` + stepID + `"}` }
	tests := []struct {
		name                         string
		destinationEvents, targetRef string
		wantConflict                 bool
	}{
		{name: "same referenced step name", destinationEvents: "step-destination-done", targetRef: "step-destination-blocked"},
		{name: "different referenced step name", destinationEvents: "step-destination-blocked", targetRef: "step-destination-blocked", wantConflict: true},
		{name: "different session target step name", destinationEvents: "step-destination-done", targetRef: "step-destination-done", wantConflict: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, task := seedTaskTransferFixture(t)
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET events = ?, session_target = ? WHERE id = ?`,
				moveTo("step-source-done"), sessionTarget("step-source-blocked"), "step-source-work")
			mustExecTransferTest(t, repo, `UPDATE workflow_steps SET events = ?, session_target = ? WHERE id = ?`,
				moveTo(tt.destinationEvents), sessionTarget(tt.targetRef), "step-destination-work")
			_, err := repo.TransferTask(context.Background(), taskTransferCommand(task))
			if !tt.wantConflict {
				if err != nil {
					t.Fatalf("TransferTask: %v", err)
				}
				return
			}
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferStepIncompatible {
				t.Fatalf("TransferTask error = %v, want %s", err, repoerrors.TaskTransferStepIncompatible)
			}
		})
	}
}

func TestTransferTaskBetweenKanbanTemplateCopies(t *testing.T) {
	repo := newRepoForWorkflowSourceTests(t)
	ctx := context.Background()
	workflows := make(map[string]*models.Workflow, 2)
	backlog := make(map[string]string, 2)
	for _, workspaceID := range []string{"ws-source", "ws-destination"} {
		workflow, err := repo.CreateWorkspaceWithKanban(ctx, &models.Workspace{ID: workspaceID, Name: workspaceID, OwnerID: "owner-1"})
		if err != nil {
			t.Fatalf("CreateWorkspaceWithKanban: %v", err)
		}
		workflows[workspaceID] = workflow
		var stepID string
		if err := repo.db.Get(&stepID, repo.db.Rebind(`SELECT id FROM workflow_steps WHERE workflow_id = ? AND name = 'Backlog'`), workflow.ID); err != nil {
			t.Fatalf("Backlog step: %v", err)
		}
		backlog[workspaceID] = stepID
	}
	// Rows written before unset targets were stored as SQL NULL hold JSON null.
	mustExecTransferTest(t, repo, `UPDATE workflow_steps SET session_target = 'null' WHERE workflow_id = ?`, workflows["ws-source"].ID)
	task := &models.Task{ID: "task-kanban", WorkspaceID: "ws-source", WorkflowID: workflows["ws-source"].ID,
		WorkflowStepID: backlog["ws-source"], Title: "Kanban copy"}
	if err := repo.CreateTask(ctx, task); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	task, _ = repo.GetTask(ctx, task.ID)
	command := taskTransferCommand(task)
	command.ExpectedSourceWorkflowID = workflows["ws-source"].ID
	command.ExpectedSourceStepID = backlog["ws-source"]
	command.DestinationWorkflowID = workflows["ws-destination"].ID
	command.DestinationStepID = backlog["ws-destination"]
	if _, err := repo.TransferTask(ctx, command); err != nil {
		t.Fatalf("TransferTask between Kanban copies: %v", err)
	}
}

func TestAgentRuleTaskTransferFirstStep(t *testing.T) {
	for _, first := range []string{"step-source-work", "step-source-blocked"} {
		t.Run(first, func(t *testing.T) { checkTransferFirstStep(t, first) })
	}
}
func checkTransferFirstStep(t *testing.T, first string) {
	repo, task := seedTaskTransferFixture(t)
	ctx := t.Context()
	initial := models.WorkflowInitialAgent{AgentName: "codex", WorkflowStepID: first}
	if err := repo.SetTaskMetadataKey(ctx, task.ID, models.MetaKeyWorkflowInitialAgent, initial); err != nil {
		t.Fatal(err)
	}
	task, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := repo.TransferTask(ctx, taskTransferCommand(task))
	if err != nil {
		t.Fatal(err)
	}
	updated, err := repo.GetTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := models.LoadWorkflowInitialAgent(updated.Metadata)
	initial.WorkflowStepID = receipt.DestinationStepID
	if first == "step-source-blocked" {
		initial.WorkflowStepID = "step-destination-blocked"
	}
	if got != initial {
		t.Fatalf("got %+v want %+v", got, initial)
	}
}

func TestAgentRuleTaskTransferProfileAdmission(t *testing.T) {
	for _, workspace := range []string{"", "ws-source"} {
		repo, task := seedTaskTransferFixture(t)
		mustExecTransferTest(t, repo, `CREATE TABLE agent_profiles (id TEXT PRIMARY KEY,workspace_id TEXT,role TEXT,deleted_at TIMESTAMP,enabled INTEGER,status TEXT)`)
		mustExecTransferTest(t, repo, `INSERT INTO agent_profiles(id,workspace_id) VALUES('reviewer',?)`, workspace)
		mustExecTransferTest(t, repo, `UPDATE workflow_steps SET events=? WHERE name='Work'`, `{"on_enter":[{"type":"select_agent_profile","config":{"rules":[{"initial_agent_name":"codex","agent_profile_id":"reviewer"}]}}]}`)
		_, err := repo.TransferTask(t.Context(), taskTransferCommand(task))
		if (err == nil) != (workspace == "") {
			t.Fatalf("workspace %q: %v", workspace, err)
		}
	}
}
