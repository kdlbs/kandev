package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

func TestTaskDeleteConfirmationBindsExternalCredential(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedTaskDeletePreflightTask(t, repo, "credential-bound-root", "", false)
	svc.SetWorktreeCleanup(&taskDeletePreflightCleanup{
		worktreesByTaskID: map[string][]*worktree.Worktree{},
	})

	ctx := taskDeletePreflightHumanContext()
	options := DeleteTaskOptions{}
	allowAllTargets := TaskDeleteTargetAuthorizer(func(context.Context, string) error { return nil })
	if _, err := svc.TaskDeletePreflightForExternalCredential(
		ctx, []string{"credential-bound-root"}, false, options, " ", allowAllTargets,
	); !errors.Is(err, ErrTaskDeleteConfirmationCredential) {
		t.Fatalf("preflight without a credential = %v, want credential error", err)
	}
	preview, err := svc.TaskDeletePreflightForExternalCredential(
		ctx, []string{"credential-bound-root"}, false, options, "token-a", allowAllTargets,
	)
	if err != nil {
		t.Fatalf("external delete preflight: %v", err)
	}

	deleteCalls := 0
	deleteFn := func() error {
		deleteCalls++
		return nil
	}
	if err := svc.WithTaskDeleteConfirmationOptions(
		ctx, preview.ConfirmationID, "credential-bound-root", false, options, deleteFn,
	); !errors.Is(err, ErrTaskDeleteConfirmationMismatch) {
		t.Fatalf("native confirmation surface = %v, want mismatch", err)
	}
	if err := svc.WithTaskDeleteConfirmationForExternalCredential(
		ctx, preview.ConfirmationID, "credential-bound-root", false, options, "token-b", allowAllTargets, deleteFn,
	); !errors.Is(err, ErrTaskDeleteConfirmationMismatch) {
		t.Fatalf("confirmation from another credential = %v, want mismatch", err)
	}
	if deleteCalls != 0 {
		t.Fatalf("delete callback calls after foreign credential = %d, want 0", deleteCalls)
	}
	if err := svc.WithTaskDeleteConfirmationForExternalCredential(
		ctx, preview.ConfirmationID, "credential-bound-root", false, options, "token-a", allowAllTargets, deleteFn,
	); err != nil {
		t.Fatalf("confirmation from issuing credential: %v", err)
	}
	if deleteCalls != 1 {
		t.Fatalf("delete callback calls = %d, want 1", deleteCalls)
	}
	if err := svc.WithTaskDeleteConfirmationForExternalCredential(
		ctx, preview.ConfirmationID, "credential-bound-root", false, options, "token-a", allowAllTargets, deleteFn,
	); !errors.Is(err, ErrTaskDeleteConfirmationReplay) {
		t.Fatalf("replayed confirmation = %v, want replay rejection", err)
	}
	if deleteCalls != 1 {
		t.Fatalf("delete callback calls after replay = %d, want 1", deleteCalls)
	}
}

func TestExternalTaskDeleteAdmitsEveryInspectedTargetBeforeTicketUse(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedTaskDeletePreflightTask(t, repo, "admission-root", "", false)
	seedTaskDeletePreflightTask(t, repo, "admission-child", "admission-root", false)
	svc.SetWorktreeCleanup(&taskDeletePreflightCleanup{worktreesByTaskID: map[string][]*worktree.Worktree{}})
	ctx := taskDeletePreflightHumanContext()
	options := DeleteTaskOptions{}
	denied := errors.New("child admission denied")
	denyChild := TaskDeleteTargetAuthorizer(func(_ context.Context, taskID string) error {
		if taskID == "admission-child" {
			return denied
		}
		return nil
	})

	if _, err := svc.TaskDeletePreflightForExternalCredential(
		ctx, []string{"admission-root"}, false, options, "token-admission", denyChild,
	); !errors.Is(err, denied) {
		t.Fatalf("preflight with denied direct child = %v, want child admission failure", err)
	}

	allowedTargets := make(map[string]int)
	allowAll := TaskDeleteTargetAuthorizer(func(_ context.Context, taskID string) error {
		allowedTargets[taskID]++
		return nil
	})
	preview, err := svc.TaskDeletePreflightForExternalCredential(
		ctx, []string{"admission-root"}, false, options, "token-admission", allowAll,
	)
	if err != nil {
		t.Fatalf("authorized preflight: %v", err)
	}
	if allowedTargets["admission-root"] != 2 || allowedTargets["admission-child"] != 2 {
		t.Fatalf("preview admission targets = %#v, want root and direct child before inspection and ticket issuance", allowedTargets)
	}

	deleteCalls := 0
	deleteFn := func() error { deleteCalls++; return nil }
	if err := svc.WithTaskDeleteConfirmationForExternalCredential(
		ctx, preview.ConfirmationID, "admission-root", false, options, "token-admission", denyChild, deleteFn,
	); !errors.Is(err, denied) {
		t.Fatalf("commit with denied direct child = %v, want child admission failure", err)
	}
	if deleteCalls != 0 {
		t.Fatalf("delete callback calls after denied child = %d, want 0", deleteCalls)
	}
	if err := svc.WithTaskDeleteConfirmationForExternalCredential(
		ctx, preview.ConfirmationID, "admission-root", false, options, "token-admission", allowAll, deleteFn,
	); err != nil {
		t.Fatalf("commit after child admission restored = %v, want ticket not consumed", err)
	}
	if deleteCalls != 1 {
		t.Fatalf("delete callback calls after authorized commit = %d, want 1", deleteCalls)
	}
}
