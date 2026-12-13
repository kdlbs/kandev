package github

import (
	"context"
	"testing"
)

func TestForkCIApprovalErrorDoesNotOverwriteMergeError(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	if err := store.RecordTaskCIAutoMergeError(ctx, "task-1", "repo-1", 7, "merge failed"); err != nil {
		t.Fatalf("record merge error: %v", err)
	}
	if err := store.RecordTaskCIForkCIApprovalError(ctx, TaskCIForkCIApprovalError{
		TaskID: "task-1", RepositoryID: "repo-1", PRNumber: 7,
		RunID: 100, RunAttempt: 1, HeadSHA: "head-1", Code: ForkCIApprovalErrorPermission,
	}); err != nil {
		t.Fatalf("record approval error: %v", err)
	}
	state, err := store.GetTaskCIPRState(ctx, "task-1", "repo-1", 7)
	if err != nil || state == nil {
		t.Fatalf("get state: %v", err)
	}
	if state.LastError == nil || *state.LastError != "merge failed" || state.LastErrorKind != TaskCIErrorKindAutoMerge {
		t.Fatalf("merge error slot = %#v, want preserved", state)
	}
	if state.ForkCIApprovalRunID != 100 || state.ForkCIApprovalErrorCode != ForkCIApprovalErrorPermission {
		t.Fatalf("approval error slot = %#v", state)
	}

	changed, err := store.ClearTaskCIForkCIApprovalError(ctx, "task-1", "repo-1", 7)
	if err != nil || !changed {
		t.Fatalf("clear approval error: changed=%v err=%v", changed, err)
	}
	state, err = store.GetTaskCIPRState(ctx, "task-1", "repo-1", 7)
	if err != nil || state == nil {
		t.Fatalf("get state after clear: %v", err)
	}
	if state.LastError == nil || *state.LastError != "merge failed" {
		t.Fatalf("merge error after clear = %#v", state)
	}
	if state.ForkCIApprovalErrorCode != "" || state.ForkCIApprovalRunID != 0 {
		t.Fatalf("approval error after clear = %#v", state)
	}
}

func TestForkCIApprovalErrorCleanupMatchesUnknownAttempt(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	record := TaskCIForkCIApprovalError{
		TaskID: "task-1", RepositoryID: "repo-1", PRNumber: 7,
		RunID: 100, RunAttempt: 0, HeadSHA: "head-1", Code: ForkCIApprovalErrorRejected,
	}
	if err := store.RecordTaskCIForkCIApprovalError(ctx, record); err != nil {
		t.Fatalf("record unknown-attempt error: %v", err)
	}
	changed, err := store.ClearTaskCIForkCIApprovalErrorForRun(
		ctx, "task-1", "repo-1", 7, 100, 1, "head-1",
	)
	if err != nil || !changed {
		t.Fatalf("clear unknown-attempt error: changed=%v err=%v", changed, err)
	}

	record.RunAttempt = 2
	if err := store.RecordTaskCIForkCIApprovalError(ctx, record); err != nil {
		t.Fatalf("record attempt-2 error: %v", err)
	}
	if changed, err := store.ClearTaskCIForkCIApprovalErrorForRun(
		ctx, "task-1", "repo-1", 7, 100, 1, "head-1",
	); err != nil || changed {
		t.Fatalf("clear older attempt: changed=%v err=%v, want preserved", changed, err)
	}
	if changed, err := store.ClearTaskCIForkCIApprovalErrorForRun(
		ctx, "task-1", "repo-1", 7, 100, 2, "head-1",
	); err != nil || !changed {
		t.Fatalf("clear matching attempt: changed=%v err=%v", changed, err)
	}

	record.RunID, record.HeadSHA = 200, "head-2"
	if err := store.RecordTaskCIForkCIApprovalError(ctx, record); err != nil {
		t.Fatalf("record other-run error: %v", err)
	}
	if changed, err := store.ClearTaskCIForkCIApprovalErrorForRun(
		ctx, "task-1", "repo-1", 7, 100, 2, "head-1",
	); err != nil || changed {
		t.Fatalf("clear other run: changed=%v err=%v, want preserved", changed, err)
	}
}

func TestForkCIApprovalClaimSupportsRunIDsAboveInt32(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	runID := int64(34494307522)
	claimed, err := store.ClaimForkCIApproval(ctx, ForkCIApprovalClaim{
		WorkspaceID: "workspace-1", Owner: "acme", Repo: "widget",
		RunID: runID, RunAttempt: 1, HeadSHA: "head-1", TaskID: "task-1", PRNumber: 7,
	})
	if err != nil || !claimed {
		t.Fatalf("claim large run ID: claimed=%v err=%v", claimed, err)
	}
	found, err := store.HasForkCIApprovalClaim(ctx, "workspace-1", "acme", "widget", runID, 1)
	if err != nil || !found {
		t.Fatalf("read large run ID claim: found=%v err=%v", found, err)
	}
}
