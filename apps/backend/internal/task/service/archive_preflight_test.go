package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

type archivePreflightWorktreeCleanup struct {
	worktrees       []*worktree.Worktree
	dirtyFiles      map[string][]string
	inspectErrs     map[string]error
	referenceCounts map[string]int
	referenceErrs   map[string]error
	inspected       []string
}

func (*archivePreflightWorktreeCleanup) OnTaskDeleted(context.Context, string) error { return nil }

func (c *archivePreflightWorktreeCleanup) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return append([]*worktree.Worktree(nil), c.worktrees...), nil
}

func (c *archivePreflightWorktreeCleanup) InspectDirtyWorktrees(
	ctx context.Context,
	worktrees []*worktree.Worktree,
) ([]worktree.DirtyWorktree, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(worktrees) != 1 || worktrees[0] == nil {
		return nil, errors.New("expected one worktree per inspection")
	}
	wt := worktrees[0]
	c.inspected = append(c.inspected, wt.ID)
	if err := c.inspectErrs[wt.ID]; err != nil {
		return nil, err
	}
	files := c.dirtyFiles[wt.ID]
	if len(files) == 0 {
		return nil, nil
	}
	return []worktree.DirtyWorktree{{
		WorktreeID: wt.ID, RepositoryID: wt.RepositoryID, Path: wt.Path, DirtyFiles: files,
	}}, nil
}

func (*archivePreflightWorktreeCleanup) ReleaseWorktreeReference(context.Context, *worktree.Worktree) error {
	return nil
}

func newArchivePreflightFixture(t *testing.T, cleanup *archivePreflightWorktreeCleanup) (*Service, *models.Task) {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const parentID = "task-archive-preflight-parent"
	workspaceID, workflowID := seedArchiveOrphanParentAndChild(t, repo, parentID)
	for _, entity := range []*models.Repository{
		{ID: "repo-web", WorkspaceID: workspaceID, Name: "web"},
		{ID: "repo-api", WorkspaceID: workspaceID, Name: "api"},
		{ID: "repo-docs", WorkspaceID: workspaceID, Name: "docs"},
		{ID: "repo-shared", WorkspaceID: workspaceID, Name: "shared"},
	} {
		if err := repo.CreateRepository(ctx, entity); err != nil {
			t.Fatalf("CreateRepository(%s): %v", entity.ID, err)
		}
	}

	for _, child := range []*models.Task{
		inheritParentChildTask("task-archive-preflight-waiting", parentID, workspaceID, workflowID),
		{
			ID: "task-archive-preflight-started", ParentID: parentID, WorkspaceID: workspaceID,
			WorkflowID: workflowID, WorkflowStepID: "step", Title: "Started child", Priority: "medium",
			Metadata: map[string]interface{}{"workspace": map[string]interface{}{"mode": workspaceModeInheritParent}},
		},
		{
			ID: "task-archive-preflight-independent", ParentID: parentID, WorkspaceID: workspaceID,
			WorkflowID: workflowID, WorkflowStepID: "step", Title: "Independent child", Priority: "medium",
			Metadata: map[string]interface{}{"workspace": map[string]interface{}{"mode": "new_workspace"}},
		},
		{
			ID: "task-archive-preflight-ephemeral", ParentID: parentID, WorkspaceID: workspaceID,
			WorkflowID: workflowID, WorkflowStepID: "step", Title: "Ephemeral child", Priority: "medium",
			IsEphemeral: true,
			Metadata:    map[string]interface{}{"workspace": map[string]interface{}{"mode": workspaceModeInheritParent}},
		},
	} {
		if err := repo.CreateTask(ctx, child); err != nil {
			t.Fatalf("CreateTask(%s): %v", child.ID, err)
		}
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: "env-archive-preflight-started", TaskID: "task-archive-preflight-started",
		ExecutorType: "worktree", WorkspacePath: "/tmp/archive-preflight-started", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment(started child): %v", err)
	}

	svc.SetWorktreeCleanup(cleanup)
	parent, err := repo.GetTask(ctx, parentID)
	if err != nil {
		t.Fatalf("GetTask(parent): %v", err)
	}
	return svc, parent
}

func TestArchivePreflight(t *testing.T) {
	cleanup := &archivePreflightWorktreeCleanup{
		worktrees: []*worktree.Worktree{
			{ID: "wt-web-login", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-web", Branch: "feature/login", Path: "/host/private/web-login"},
			{ID: "wt-web-signup", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-web", Branch: "feature/signup", Path: "/host/private/web-signup"},
			{ID: "wt-api", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-api", Branch: "main", Path: "/host/private/api"},
			{ID: "wt-docs", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-docs", Branch: "main", Path: "/host/private/docs"},
			{ID: "wt-shared", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-shared", Branch: "main", Path: "/host/private/shared"},
		},
		dirtyFiles: map[string][]string{
			"wt-web-login": {"src/main.go", "README.md", "config/local.yaml"},
			"wt-shared":    {"shared.txt"},
		},
		inspectErrs:     map[string]error{"wt-docs": errors.New("git status failed for /host/private/docs")},
		referenceCounts: map[string]int{"wt-shared": 1},
		referenceErrs:   map[string]error{},
	}
	svc, parent := newArchivePreflightFixture(t, cleanup)

	got, err := svc.GetTaskArchivePreflight(context.Background(), parent.ID)
	if err != nil {
		t.Fatalf("GetTaskArchivePreflight: %v", err)
	}
	if got.BlockedSubtasks != 1 {
		t.Fatalf("BlockedSubtasks = %d, want the one unstarted inherit_parent child", got.BlockedSubtasks)
	}
	if len(got.Repositories) != 2 {
		t.Fatalf("Repositories = %+v, want the dirty and unknown worktrees only", got.Repositories)
	}
	if got.Repositories[0].Name != "docs" || got.Repositories[0].State != "unknown" || got.Repositories[0].ChangedFiles != 0 {
		t.Fatalf("unknown worktree entry = %+v", got.Repositories[0])
	}
	if got.Repositories[1].Name != "web" || got.Repositories[1].Branch != "feature/login" ||
		got.Repositories[1].State != "dirty" || got.Repositories[1].ChangedFiles != 3 {
		t.Fatalf("dirty worktree entry = %+v", got.Repositories[1])
	}
	if strings.Contains(strings.Join(cleanup.inspected, ","), "wt-shared") {
		t.Fatalf("shared worktree was inspected: %v", cleanup.inspected)
	}
	if strings.Contains(strings.Join(cleanup.inspected, ","), "wt-web-signup") == false {
		t.Fatalf("clean sibling worktree was not inspected for branch disambiguation: %v", cleanup.inspected)
	}

	body, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	for _, secret := range []string{"/host/private", "src/main.go", "README.md", "local.yaml", "git status failed"} {
		if strings.Contains(string(body), secret) {
			t.Fatalf("response exposes %q: %s", secret, body)
		}
	}

	stored, err := svc.tasks.GetTask(context.Background(), parent.ID)
	if err != nil {
		t.Fatalf("read task after preflight: %v", err)
	}
	if stored.ArchivedAt != nil {
		t.Fatal("preflight changed task archive state")
	}
}

func TestArchivePreflightReferenceCountFailureIsUnknown(t *testing.T) {
	cleanup := &archivePreflightWorktreeCleanup{
		worktrees: []*worktree.Worktree{{
			ID: "wt-docs", TaskID: "task-archive-preflight-parent", RepositoryID: "repo-docs", Branch: "main", Path: "/host/private/docs",
		}},
		dirtyFiles:      map[string][]string{},
		inspectErrs:     map[string]error{},
		referenceCounts: map[string]int{},
		referenceErrs:   map[string]error{"wt-docs": errors.New("reference store unavailable")},
	}
	svc, parent := newArchivePreflightFixture(t, cleanup)

	got, err := svc.GetTaskArchivePreflight(context.Background(), parent.ID)
	if err != nil {
		t.Fatalf("GetTaskArchivePreflight: %v", err)
	}
	if len(got.Repositories) != 1 || got.Repositories[0].Name != "docs" || got.Repositories[0].State != "unknown" {
		t.Fatalf("Repositories = %+v, want one unknown docs entry", got.Repositories)
	}
	if len(cleanup.inspected) != 0 {
		t.Fatalf("inspected worktree with unknown reference count: %v", cleanup.inspected)
	}
}

func (c *archivePreflightWorktreeCleanup) CountActiveWorktreeReferences(
	_ context.Context,
	worktreeID string,
	_ []string,
) (int, error) {
	if err := c.referenceErrs[worktreeID]; err != nil {
		return 0, err
	}
	return c.referenceCounts[worktreeID], nil
}
