package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestInboxItemSidecarIsIsolatedIdempotentAndExpires(t *testing.T) {
	repo := newRepoForEntityTests(t)
	verifyInboxItemSidecarLifecycle(t, repo)
}

func TestInboxItemSidecarPostgresIsIsolatedIdempotentAndExpires(t *testing.T) {
	repo := openPostgresRepo(t)
	verifyInboxItemSidecarLifecycle(t, repo)
}

func verifyInboxItemSidecarLifecycle(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	workspaceID := "inbox-sidecar-workspace"
	seedWorkspace(t, repo, workspaceID)
	now := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	until := now.Add(time.Hour)
	entry := models.InboxItemSidecar{
		UserID: "operator-a", WorkspaceID: workspaceID, Kind: models.InboxItemKindFailed,
		Key: "task-a", Revision: "session-a:failure-a", State: models.InboxItemSidecarSnoozed,
		SnoozeUntil: &until, UpdatedAt: now,
	}
	if err := repo.UpsertInboxItemSidecar(ctx, entry, now); err != nil {
		t.Fatalf("UpsertInboxItemSidecar: %v", err)
	}
	if err := repo.UpsertInboxItemSidecar(ctx, entry, now); err != nil {
		t.Fatalf("repeat UpsertInboxItemSidecar: %v", err)
	}

	got, err := repo.ListInboxItemSidecars(ctx, entry.UserID, workspaceID, now)
	if err != nil {
		t.Fatalf("ListInboxItemSidecars: %v", err)
	}
	if len(got) != 1 || got[0].Key != entry.Key || got[0].Revision != entry.Revision || got[0].State != entry.State {
		t.Fatalf("active sidecars = %+v, want one snoozed item", got)
	}
	otherUser, err := repo.ListInboxItemSidecars(ctx, "operator-b", workspaceID, now)
	if err != nil || len(otherUser) != 0 {
		t.Fatalf("other user's sidecars = %+v, %v; want none", otherUser, err)
	}

	expiredUntil := now
	expired := entry
	expired.Key, expired.SnoozeUntil = "task-expired", &expiredUntil
	if err := repo.UpsertInboxItemSidecar(ctx, expired, now.Add(-time.Hour)); err != nil {
		t.Fatalf("Upsert expired sidecar: %v", err)
	}
	got, err = repo.ListInboxItemSidecars(ctx, entry.UserID, workspaceID, now)
	if err != nil || len(got) != 1 {
		t.Fatalf("expired snooze remained active: sidecars=%+v err=%v", got, err)
	}

	if err := repo.DeleteInboxItemSidecar(ctx, entry.UserID, workspaceID, entry.Kind, entry.Key); err != nil {
		t.Fatalf("DeleteInboxItemSidecar: %v", err)
	}
	got, err = repo.ListInboxItemSidecars(ctx, entry.UserID, workspaceID, now)
	if err != nil || len(got) != 0 {
		t.Fatalf("restored sidecars = %+v, %v; want none", got, err)
	}

	questionUntil := now.Add(time.Hour)
	for _, entry := range []struct {
		pendingID string
		state     models.ClarificationSidecarState
		until     *time.Time
	}{
		{pendingID: "legacy-question-snoozed", state: models.ClarificationSidecarSnoozed, until: &questionUntil},
		{pendingID: "legacy-question-dismissed", state: models.ClarificationSidecarDismissed},
	} {
		if err := repo.UpsertClarificationInboxSidecar(ctx, "operator-a", entry.pendingID, entry.state, entry.until, now); err != nil {
			t.Fatalf("UpsertClarificationInboxSidecar(%s): %v", entry.pendingID, err)
		}
	}
	states, err := repo.GetClarificationInboxSidecarStates(ctx, "operator-a", []string{"legacy-question-snoozed", "legacy-question-dismissed"})
	if err != nil || states["legacy-question-snoozed"].State != models.ClarificationSidecarSnoozed || states["legacy-question-dismissed"].State != models.ClarificationSidecarDismissed {
		t.Fatalf("legacy question states = %+v, %v; want snoozed and dismissed unchanged", states, err)
	}
	newSidecars, err := repo.ListInboxItemSidecars(ctx, "operator-a", workspaceID, now)
	if err != nil || len(newSidecars) != 0 {
		t.Fatalf("new sidecars after existing question state = %+v, %v; want no migrated question rows", newSidecars, err)
	}
}

func TestInboxItemSidecarWorkspaceDeleteCascades(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	workspaceID := "inbox-sidecar-delete-workspace"
	seedWorkspace(t, repo, workspaceID)
	entry := models.InboxItemSidecar{
		UserID: "operator-a", WorkspaceID: workspaceID, Kind: models.InboxItemKindRecovery,
		Key: "block-a", State: models.InboxItemSidecarDismissed, UpdatedAt: time.Now().UTC(),
	}
	if err := repo.UpsertInboxItemSidecar(ctx, entry, entry.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.DeleteWorkspaceCascade(ctx, workspaceID); err != nil {
		t.Fatalf("DeleteWorkspaceCascade: %v", err)
	}
	var count int
	if err := repo.db.GetContext(ctx, &count, `SELECT COUNT(*) FROM inbox_item_sidecar WHERE workspace_id = ?`, workspaceID); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("sidecars after workspace deletion = %d, want 0", count)
	}
}

func TestInboxItemSidecarSourceIdentityFilters(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	seedPendingActionSession(t, repo, "task-permission-a", "session-permission-a")
	seedPendingActionSession(t, repo, "task-permission-b", "session-permission-b")
	createPendingActionTurn(t, repo, "task-permission-a", "session-permission-a", "turn-permission-a", base, base)
	createPendingActionTurn(t, repo, "task-permission-b", "session-permission-b", "turn-permission-b", base, base)
	createInteractionMessage(t, repo, "permission-a", "task-permission-a", "session-permission-a", "turn-permission-a",
		models.MessageTypePermissionRequest, map[string]interface{}{"request_id": "request-a"}, base)
	createInteractionMessage(t, repo, "permission-b", "task-permission-b", "session-permission-b", "turn-permission-b",
		models.MessageTypePermissionRequest, map[string]interface{}{"request_id": "request-b"}, base)
	permissions, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		Kinds:    []string{string(models.InteractionKindPermission)},
		ItemKeys: []string{"session-permission-b:request-b"},
	})
	if err != nil || len(permissions) != 1 || permissions[0].ID != "permission-b" {
		t.Fatalf("permission identity filter = (%v, %v), want only permission-b", interactionMessageIDs(permissions), err)
	}

	incarnationA := seedRecoverySession(t, repo, "task-recovery-a", "session-recovery-a", "ws-recovery", models.TaskSessionStateFailed)
	incarnationB := seedRecoverySession(t, repo, "task-recovery-b", "session-recovery-b", "ws-recovery", models.TaskSessionStateFailed)
	seedRecoveryBlock(t, repo, "block-a", "session-recovery-a", incarnationA, 2, models.RecoveryBlockOpen, base)
	seedRecoveryBlock(t, repo, "block-b", "session-recovery-b", incarnationB, 2, models.RecoveryBlockOpen, base)
	blocks, _, err := repo.ListOpenWorkspaceRecoveryBlocks(ctx, models.ListWorkspaceRecoveryBlocksOptions{
		WorkspaceID: "ws-recovery", Limit: 10, BlockIDs: []string{"block-b"},
	})
	if err != nil || len(blocks) != 1 || blocks[0].BlockID != "block-b" {
		t.Fatalf("recovery identity filter = (%v, %v), want only block-b", blocks, err)
	}

	seedFailedInboxTask(t, repo, "task-failed-a", "ws-failed", v1.TaskStateFailed, "")
	seedFailedInboxTask(t, repo, "task-failed-b", "ws-failed", v1.TaskStateFailed, "")
	failed, err := repo.ListFailedInboxTasks(ctx, models.ListFailedInboxOptions{
		WorkspaceID: "ws-failed", TaskIDs: []string{"task-failed-b"}, Limit: 10,
	})
	if err != nil || len(failed.Rows) != 1 || failed.Rows[0].TaskID != "task-failed-b" {
		t.Fatalf("failed identity filter = (%+v, %v), want only task-failed-b", failed, err)
	}
}
