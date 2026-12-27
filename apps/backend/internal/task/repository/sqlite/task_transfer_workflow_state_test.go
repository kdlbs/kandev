package sqlite

import (
	"context"
	"testing"
	"time"
)

func TestTransferTaskRebindsWorkflowCompletionWaitAndReviewState(t *testing.T) {
	repo, task := seedTaskTransferFixture(t)
	now := time.Now().UTC()
	mustExecTransferTest(t, repo, `
		INSERT INTO task_workflow_completions (task_id, workspace_id, workflow_id, step_id, updated_at)
		VALUES (?, 'ws-source', 'wf-source', 'step-source-work', ?)
	`, task.ID, now)
	mustExecTransferTest(t, repo, `
		INSERT INTO task_workflow_completion_operations (
			workspace_id, task_id, operation_id, payload_digest, result_version, created_at
		) VALUES ('ws-source', ?, 'completion-op-1', 'digest-1', 1, ?)
	`, task.ID, now)
	mustExecTransferTest(t, repo, `
		INSERT INTO workflow_review_candidates (
			candidate_ref, task_id, workspace_id, workflow_id, source_step_id, destination_step_id,
			request_id, lineage_id, review_state, created_at, updated_at
		) VALUES ('candidate-1', ?, 'ws-source', 'wf-source', 'step-source-work', 'step-destination-work',
			'request-1', 'lineage-1', 'requested', ?, ?)
	`, task.ID, now, now)
	mustExecTransferTest(t, repo, `
		INSERT INTO workflow_review_findings (
			finding_id, task_id, lineage_id, candidate_ref, request_id, author_session_id, status, created_at, updated_at
		) VALUES ('finding-1', ?, 'lineage-1', 'candidate-1', 'request-1', 'session-running', 'open', ?, ?)
	`, task.ID, now, now)
	mustExecTransferTest(t, repo, `
		INSERT INTO workflow_review_input_generations (task_id, generation) VALUES (?, 3)
	`, task.ID)
	mustExecTransferTest(t, repo, `
		INSERT INTO workflow_wait_sources (
			source_ref, task_id, workspace_id, session_id, session_incarnation_id,
			kind, candidate_ref, source_generation, label, expires_at, created_at, updated_at
		) VALUES ('wait-source-1', ?, 'ws-source', 'session-running', 'incarnation-1',
			'ci', '1', 'generation-1', 'CI check', ?, ?, ?)
	`, task.ID, now.Add(time.Hour), now, now)
	mustExecTransferTest(t, repo, `
		INSERT INTO workflow_waits (
			wait_id, task_id, workspace_id, session_id, session_incarnation_id,
			workflow_id, step_id, candidate_ref, kind, source_ref, operation_id,
			payload_digest, yield_turn_id, state, deadline, next_attempt_at, created_at, updated_at
		) VALUES ('wait-1', ?, 'ws-source', 'session-running', 'incarnation-1',
			'wf-source', 'step-source-work', '1', 'ci', 'wait-source-1', 'wait-operation-1',
			'digest-1', 'turn-active', 'registered', ?, ?, ?, ?)
	`, task.ID, now.Add(time.Hour), now, now, now)

	receipt, err := repo.TransferTask(context.Background(), taskTransferCommand(task))
	if err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	for _, table := range []string{
		"task_workflow_completions",
		"task_workflow_completion_operations",
		"workflow_review_candidates",
		"workflow_review_findings",
		"workflow_review_input_generations",
		"workflow_waits",
		"workflow_wait_sources",
	} {
		if receipt.PreservationCounts[table] != 1 {
			t.Fatalf("%s preservation count = %d, want 1 (all counts: %+v)", table, receipt.PreservationCounts[table], receipt.PreservationCounts)
		}
	}
	for table, identityColumn := range map[string]string{
		"task_workflow_completions":           "task_id",
		"task_workflow_completion_operations": "operation_id",
		"workflow_review_candidates":          "candidate_ref",
		"workflow_waits":                      "wait_id",
		"workflow_wait_sources":               "source_ref",
	} {
		identity := map[string]string{
			"task_id":       task.ID,
			"operation_id":  "completion-op-1",
			"candidate_ref": "candidate-1",
			"wait_id":       "wait-1",
			"source_ref":    "wait-source-1",
		}[identityColumn]
		var workspaceID string
		if err := repo.db.Get(&workspaceID,
			`SELECT workspace_id FROM `+table+` WHERE `+identityColumn+` = ?`, identity); err != nil {
			t.Fatalf("read %s workspace: %v", table, err)
		}
		if workspaceID != "ws-destination" {
			t.Fatalf("%s workspace = %q, want ws-destination", table, workspaceID)
		}
	}
}
