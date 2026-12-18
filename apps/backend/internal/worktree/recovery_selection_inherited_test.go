package worktree

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2
func TestSQLiteStore_ReadRecoverySelectionSnapshotKeepsProspectiveTaskIdentity(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	store.seedSessionWithEnvironment(t, "session-parent", "task-parent")

	expected := models.WorkspaceRecoverySelectionSnapshot{
		TaskID:                   "task-child",
		SessionID:                "session-child-replacement",
		SessionPersisted:         false,
		SessionTaskEnvironmentID: "env-session-parent",
		TaskEnvironmentID:        "env-session-parent",
		EnvironmentOwnerTaskID:   "task-parent",
		OwnershipGeneration:      1,
	}
	snapshot, err := store.ReadRecoverySelectionSnapshot(ctx, expected)
	if err != nil {
		t.Fatalf("read prospective inherited snapshot: %v", err)
	}
	if snapshot.TaskID != expected.TaskID {
		t.Fatalf("snapshot task = %q, want prospective task %q", snapshot.TaskID, expected.TaskID)
	}
	if snapshot.EnvironmentOwnerTaskID != expected.EnvironmentOwnerTaskID {
		t.Fatalf("snapshot environment owner = %q, want %q", snapshot.EnvironmentOwnerTaskID, expected.EnvironmentOwnerTaskID)
	}
	if snapshot.SessionPersisted || snapshot.SessionID != expected.SessionID {
		t.Fatalf("snapshot session = %+v, want absent prospective session %q", snapshot, expected.SessionID)
	}
	if !snapshot.SessionEnvironmentMatchesSelected() {
		t.Fatal("prospective inherited session does not match its selected environment")
	}
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.2
// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11
// @covers AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2
func TestManagerAdmitRecoveryAcceptsProspectiveChildInParentEnvironment(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const (
		parentTaskID   = "task-parent"
		childTaskID    = "task-child"
		parentEnvID    = "env-session-parent"
		childSessionID = "session-child-replacement"
		repositoryID   = "repo-inherited"
		worktreeID     = "worktree-inherited"
	)
	store.seedSessionWithEnvironment(t, "session-parent", parentTaskID)
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO workspaces (id, name, created_at, updated_at)
		VALUES ('workspace', 'Workspace', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`); err != nil {
		t.Fatalf("seed workspace: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO tasks (id, workspace_id, title, parent_id, created_at, updated_at)
		VALUES (?, 'workspace', 'Child', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, childTaskID, parentTaskID); err != nil {
		t.Fatalf("seed child task: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO repositories (
			id, workspace_id, name, source_type, local_path, created_at, updated_at
		) VALUES (?, 'workspace', 'inherited', 'local', '/repos/inherited', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, repositoryID); err != nil {
		t.Fatalf("seed repository: %v", err)
	}
	if _, err := store.db.ExecContext(ctx, `
		INSERT INTO task_environment_repos (
			id, task_environment_id, repository_id, branch_slug, worktree_id, worktree_path,
			worktree_branch, position, status, created_at, updated_at
		) VALUES ('slot-inherited', ?, ?, 'main', ?, '', 'feature/inherited', 0, 'active', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, parentEnvID, repositoryID, worktreeID); err != nil {
		t.Fatalf("seed inherited environment inventory: %v", err)
	}
	repository := &models.Repository{
		ID: repositoryID, WorkspaceID: "workspace", Name: "inherited", SourceType: "local",
		LocalPath: "/repos/inherited",
	}
	environment := &models.TaskEnvironment{
		ID: parentEnvID, TaskID: parentTaskID, OwnershipGeneration: 1,
		ExecutorType: string(models.ExecutorTypeWorktree), Status: models.TaskEnvironmentStatusReady,
		WorkspacePath: "/tmp/" + parentTaskID,
		Repos: []*models.TaskEnvironmentRepo{{
			ID: "slot-inherited", TaskEnvironmentID: parentEnvID, RepositoryID: repositoryID,
			BranchSlug: "main", WorktreeID: worktreeID, WorktreePath: "",
			WorktreeBranch: "feature/inherited", WorktreeBranchOwner: "unknown", Position: 0, Status: "active",
		}},
	}
	session := &models.TaskSession{
		ID: childSessionID, TaskID: childTaskID, TaskEnvironmentID: parentEnvID,
	}
	snapshot, err := models.CaptureWorkspaceRecoverySelectionSnapshot(
		session, environment, func(string) (*models.Repository, error) { return repository, nil },
	)
	if err != nil {
		t.Fatalf("capture prospective snapshot: %v", err)
	}
	snapshot.SessionPersisted = false
	if !snapshot.Valid() || !snapshot.Complete() {
		t.Fatalf("prospective snapshot is incomplete: %+v", snapshot)
	}

	manager, err := NewManager(newTestConfig(t), store, newTestLogger())
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}
	admission, err := manager.AdmitRecovery(ctx, RecoveryAdmissionRequest{
		TaskID: childTaskID, SessionID: childSessionID, TaskEnvironmentID: parentEnvID,
		OwnerTaskID: parentTaskID, OwnershipGeneration: 1,
		ExecutorType: string(models.ExecutorTypeWorktree), SelectionSnapshot: snapshot,
		Slots: []RecoverySlot{{
			WorktreeID: worktreeID, RepositoryID: repositoryID, BranchSlug: "main",
		}},
	})
	if err != nil {
		var recoveryErr *WorktreeRecoveryError
		if errors.As(err, &recoveryErr) && recoveryErr.Reason == "selected worktree inventory changed while waiting for inspection" {
			t.Fatalf("prospective inherited session rejected its unchanged inventory: %v", err)
		}
		t.Fatalf("admit inherited environment recovery: %v", err)
	}
	if admission != nil {
		t.Fatal("unmaterialized inherited slot unexpectedly returned a recovery admission")
	}
}

// @covers AC-TASKS-WORKTREE-METADATA-RECOVERY-001.2
func TestManagerAdmitRecoveryInspectsProspectiveChildInMaterializedParentEnvironment(t *testing.T) {
	fixture := newMissingCheckoutFixture(t)
	ctx := context.Background()
	const (
		childTaskID    = "task-child-inherited"
		childSessionID = "session-child-inherited-replacement"
	)
	if _, err := fixture.store.db.ExecContext(ctx, `
		INSERT INTO tasks (id, workspace_id, title, parent_id, created_at, updated_at)
		VALUES (?, 'workspace', 'Child', ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
	`, childTaskID, fixture.taskID); err != nil {
		t.Fatalf("seed child task: %v", err)
	}

	snapshot := fixture.request.SelectionSnapshot
	snapshot.TaskID = childTaskID
	snapshot.SessionID = childSessionID
	snapshot.SessionPersisted = false
	snapshot.SessionTaskEnvironmentID = fixture.environmentID
	request := fixture.request
	request.TaskID = childTaskID
	request.SessionID = childSessionID
	request.SelectionSnapshot = snapshot

	admission, err := fixture.manager.AdmitRecovery(ctx, request)
	if err != nil {
		t.Fatalf("admit inherited healthy worktree: %v", err)
	}
	if admission != nil {
		if err := admission.Release(ctx); err != nil {
			t.Errorf("release unexpected recovery admission: %v", err)
		}
		t.Fatal("healthy inherited worktree unexpectedly required recovery")
	}

	claim, err := fixture.store.GetTaskEnvironmentRecoveryClaim(ctx, fixture.environmentID)
	if err != nil {
		t.Fatalf("read inherited environment recovery claim: %v", err)
	}
	if claim != nil {
		t.Fatalf("healthy inherited worktree retained recovery claim: %+v", claim)
	}
}
