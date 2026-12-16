package projects

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	_ "github.com/mattn/go-sqlite3"
)

func TestProjectRestoreReopen(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)

	if err := f.service.authorizeProjectTree(ctx, project.ID, project.MainTaskID); err != nil {
		t.Fatalf("project lifecycle rejected its active coordinator: %v", err)
	}
	if err := f.service.AuthorizeTaskLifecycle(ctx, project.ID, project.MainTaskID); !errors.Is(err, taskservice.ErrAgentProjectTaskForbidden) {
		t.Fatalf("direct coordinator removal = %v", err)
	}

	workerA := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Tier: models.AgentProjectTierEconomy, Title: "Worker A", Prompt: "Inspect A",
	})
	workerB := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Tier: models.AgentProjectTierFrontier, Title: "Worker B", Prompt: "Inspect B",
	})
	if workerA.WorkerTaskID == workerB.WorkerTaskID {
		t.Fatal("two delegations reused one worker task")
	}
	f.addWorkerSession(workerA.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.addWorkerSession(workerB.WorkerTaskID, models.TaskSessionStateWaitingForInput)

	content, revision, err := f.service.ReadNotes(ctx, project.MainTaskID)
	if err != nil {
		t.Fatalf("ReadNotes: %v", err)
	}
	updated := content + "\n- Shared note survives reopen\n"
	if _, err := f.service.WriteNotes(ctx, project.MainTaskID, updated, revision); err != nil {
		t.Fatalf("WriteNotes: %v", err)
	}

	// Simulate reopening the service over the same durable database/context.
	reopened := f.newService()
	reopenedWorkerA, err := reopened.GetWorker(ctx, project.MainTaskID, workerA.WorkerTaskID)
	if err != nil || reopenedWorkerA.WorkerTaskID != workerA.WorkerTaskID {
		t.Fatalf("GetWorker A after reopen = %#v, %v", reopenedWorkerA, err)
	}
	reopenedWorkerB, err := reopened.GetWorker(ctx, project.MainTaskID, workerB.WorkerTaskID)
	if err != nil || reopenedWorkerB.WorkerTaskID != workerB.WorkerTaskID {
		t.Fatalf("GetWorker B after reopen = %#v, %v", reopenedWorkerB, err)
	}
	reopenedProject, err := reopened.Get(ctx, "workspace-1", project.ID)
	if err != nil {
		t.Fatalf("Get project after reopen: %v", err)
	}
	if len(reopenedProject.Workers) != 2 {
		t.Fatalf("reopened workers = %d, want 2", len(reopenedProject.Workers))
	}
	gotNotes, _, err := reopened.ReadNotes(ctx, project.MainTaskID)
	if err != nil {
		t.Fatalf("ReadNotes after reopen: %v", err)
	}
	if gotNotes != updated {
		t.Fatalf("shared notes after reopen = %q, want %q", gotNotes, updated)
	}
}

func TestProjectRestoreDisabled(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)

	f.service.enabled = false
	if _, err := f.service.Get(ctx, "workspace-1", project.ID); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Get while disabled = %v, want ErrDisabled", err)
	}
	if _, err := f.service.List(ctx, "workspace-1", false); !errors.Is(err, ErrDisabled) {
		t.Fatalf("List while disabled = %v, want ErrDisabled", err)
	}
	if _, err := f.service.ListWorkers(ctx, project.MainTaskID); !errors.Is(err, ErrDisabled) {
		t.Fatalf("ListWorkers while disabled = %v, want ErrDisabled", err)
	}
	if _, _, err := f.service.ReadNotes(ctx, project.MainTaskID); !errors.Is(err, ErrDisabled) {
		t.Fatalf("ReadNotes while disabled = %v, want ErrDisabled", err)
	}
	coordinator, err := f.tasks.GetTask(ctx, project.MainTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", ""); !errors.Is(err, ErrDisabled) {
		t.Fatalf("coordinator launch while disabled = %v, want ErrDisabled", err)
	}
	if _, err := f.service.Create(ctx, f.createRequest("")); !errors.Is(err, ErrDisabled) {
		t.Fatalf("Create while disabled = %v, want ErrDisabled", err)
	}

	// Re-enabling restores the exact stored membership and notes.
	f.service.enabled = true
	restored, err := f.service.Get(ctx, "workspace-1", project.ID)
	if err != nil {
		t.Fatalf("Get after re-enable: %v", err)
	}
	if len(restored.Workers) != 1 || restored.Workers[0].WorkerTaskID != worker.WorkerTaskID {
		t.Fatalf("re-enabled workers = %#v", restored.Workers)
	}
	if _, _, err := f.service.ReadNotes(ctx, project.MainTaskID); err != nil {
		t.Fatalf("ReadNotes after re-enable: %v", err)
	}
}

func TestProjectRestoreUpgrade(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "upgrade.db")
	raw, err := sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := tasksqlite.NewWithDB(raw, raw, nil)
	if err != nil {
		_ = raw.Close()
		t.Fatalf("initialize repository: %v", err)
	}
	now := time.Now().UTC()
	if _, err := repo.DBX().ExecContext(ctx, `
		INSERT INTO agent_projects (
			id, workspace_id, name, repository_ids, primary_repository_id,
			coordinator_profile_id, economy_profile_id, frontier_profile_id,
			executor_profile_id, request_key, delegation_mode, revision, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
	`, "project-upgrade", "workspace-1", "Upgrade project", `["repo-1"]`, "repo-1",
		"coordinator-profile", "economy-profile", "frontier-profile", "executor-profile",
		"upgrade-key", "advisory", now, now); err != nil {
		t.Fatalf("seed project row: %v", err)
	}
	if _, err := repo.DBX().ExecContext(ctx, `
		INSERT INTO tasks (
			id, workspace_id, workflow_id, workflow_step_id, title, parent_id,
			origin, agent_project_id, agent_project_tier, agent_project_profile_id,
			state, created_at, updated_at
		) VALUES (?, ?, '', '', ?, ?, ?, ?, ?, ?, 'CREATED', ?, ?)
	`, "coordinator-upgrade", "workspace-1", "Coordinator", "",
		models.TaskOriginAgentProject, "project-upgrade", models.AgentProjectTierCoordinator,
		"coordinator-profile", now, now); err != nil {
		t.Fatalf("seed coordinator task: %v", err)
	}
	if _, err := repo.DBX().ExecContext(ctx, `
		INSERT INTO tasks (
			id, workspace_id, workflow_id, workflow_step_id, title, parent_id,
			origin, agent_project_id, agent_project_tier, agent_project_profile_id,
			state, created_at, updated_at
		) VALUES (?, ?, '', '', ?, ?, ?, ?, ?, ?, 'CREATED', ?, ?)
	`, "worker-upgrade", "workspace-1", "Worker", "coordinator-upgrade",
		models.TaskOriginAgentProject, "project-upgrade", models.AgentProjectTierEconomy,
		"economy-profile", now, now); err != nil {
		t.Fatalf("seed worker task: %v", err)
	}
	if _, err := repo.DBX().ExecContext(ctx, `UPDATE agent_projects SET main_task_id = ? WHERE id = ?`,
		"coordinator-upgrade", "project-upgrade"); err != nil {
		t.Fatalf("link coordinator: %v", err)
	}
	// Strip the additive worker lifecycle schema and project columns so the
	// database matches the pre-upgrade shape.
	for _, stmt := range []string{
		`PRAGMA foreign_keys = OFF`,
		`DROP TABLE project_worker_handoffs`,
		`DROP TABLE project_worker_actions`,
		`DROP TABLE project_queue_receipts`,
		`DROP TABLE project_worker_events`,
		`DROP TABLE project_worker_reports`,
		`DROP TABLE project_worker_reviews`,
		`ALTER TABLE agent_projects RENAME TO agent_projects_current`,
		`CREATE TABLE agent_projects (
			id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, name TEXT NOT NULL,
			repository_ids TEXT NOT NULL, primary_repository_id TEXT NOT NULL,
			coordinator_profile_id TEXT NOT NULL, economy_profile_id TEXT NOT NULL,
			frontier_profile_id TEXT NOT NULL, executor_profile_id TEXT NOT NULL,
			main_task_id TEXT NOT NULL DEFAULT '', request_key TEXT NOT NULL DEFAULT '',
			revision BIGINT NOT NULL DEFAULT 1, archived_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
		)`,
		`INSERT INTO agent_projects (
			id, workspace_id, name, repository_ids, primary_repository_id,
			coordinator_profile_id, economy_profile_id, frontier_profile_id,
			executor_profile_id, main_task_id, request_key, revision, archived_at, created_at, updated_at
		) SELECT id, workspace_id, name, repository_ids, primary_repository_id,
			coordinator_profile_id, economy_profile_id, frontier_profile_id,
			executor_profile_id, main_task_id, request_key, revision, archived_at, created_at, updated_at
		FROM agent_projects_current`,
		`DROP TABLE agent_projects_current`,
		`CREATE UNIQUE INDEX idx_agent_projects_request_key ON agent_projects(workspace_id, request_key) WHERE request_key != ''`,
		`PRAGMA foreign_keys = ON`,
	} {
		if _, err := repo.DBX().ExecContext(ctx, stmt); err != nil {
			t.Fatalf("prepare legacy schema (%s): %v", stmt, err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err = sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	repo, err = tasksqlite.NewWithDB(raw, raw, nil)
	if err != nil {
		_ = raw.Close()
		t.Fatalf("reopen upgraded repository: %v", err)
	}
	if _, err := repo.DBX().ExecContext(ctx, `SELECT delegation_mode, next_event_seq FROM agent_projects WHERE id = ?`, "project-upgrade"); err != nil {
		t.Fatalf("upgraded project columns unavailable: %v", err)
	}
	var mode string
	var seq int64
	if err := repo.DBX().QueryRowContext(ctx, `SELECT delegation_mode, next_event_seq FROM agent_projects WHERE id = ?`, "project-upgrade").Scan(&mode, &seq); err != nil {
		t.Fatal(err)
	}
	if mode != DelegationModeAdvisory || seq != 0 {
		t.Fatalf("upgraded project defaults = %q/%d", mode, seq)
	}
	var generation int64
	var autoArchive bool
	var state string
	if err := repo.DBX().QueryRowContext(ctx, `
		SELECT generation, auto_archive, state FROM project_worker_reviews WHERE worker_task_id = ?
	`, "worker-upgrade").Scan(&generation, &autoArchive, &state); err != nil {
		t.Fatalf("backfilled worker review missing: %v", err)
	}
	if generation != 1 || autoArchive || state != WorkerStateWorking {
		t.Fatalf("backfilled review = gen %d auto %v state %q", generation, autoArchive, state)
	}

	// Re-running initialization is idempotent and preserves membership.
	store := NewStore(repo.DBX())
	project, err := store.GetWorkspaceScoped(ctx, "project-upgrade")
	if err != nil {
		t.Fatalf("read upgraded project: %v", err)
	}
	if len(project.RepositoryIDs) != 1 || project.RepositoryIDs[0] != "repo-1" || project.MainTaskID != "coordinator-upgrade" {
		t.Fatalf("upgraded project lost membership: %#v", project)
	}
	// Reopen a second time to prove the additive migration is idempotent.
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err = sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	repo, err = tasksqlite.NewWithDB(raw, raw, nil)
	if err != nil {
		_ = raw.Close()
		t.Fatalf("reopen repository second time: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	var workerReviewCount int
	if err := repo.DBX().QueryRowContext(ctx, `SELECT COUNT(*) FROM project_worker_reviews`).Scan(&workerReviewCount); err != nil {
		t.Fatal(err)
	}
	if workerReviewCount != 1 {
		t.Fatalf("worker review rows after idempotent upgrade = %d, want 1", workerReviewCount)
	}
	tasks := &lifecycleTasksStub{
		db: repo.DBX(),
		tasks: map[string]*models.Task{
			"coordinator-upgrade": {
				ID: "coordinator-upgrade", WorkspaceID: "workspace-1", Title: "Coordinator",
				AgentProjectID: "project-upgrade", AgentProjectTier: models.AgentProjectTierCoordinator,
				AgentProjectProfileID: "coordinator-profile", State: v1.TaskStateCreated,
			},
			"worker-upgrade": {
				ID: "worker-upgrade", WorkspaceID: "workspace-1", Title: "Worker",
				ParentID: "coordinator-upgrade", AgentProjectID: "project-upgrade",
				AgentProjectTier: models.AgentProjectTierEconomy, AgentProjectProfileID: "economy-profile",
				State: v1.TaskStateCreated,
			},
		},
		sessions: map[string]*models.TaskSession{}, turns: map[string]*models.Turn{},
		messages: map[string]*models.Message{}, workspaces: map[string][]taskservice.ProjectWorkerArchiveWorkspace{},
		pending: map[string]bool{},
	}
	svc := NewService(NewStore(repo.DBX()), tasks, &lifecycleProfileReader{}, true)
	svc.SetProjectWorkspaceProfileSupportChecker(func(context.Context, string) bool { return true })
	svc.SetContextStore(NewContextStore(t.TempDir()))
	view, err := svc.Get(ctx, "workspace-1", "project-upgrade")
	if err != nil {
		t.Fatalf("service Get after upgrade: %v", err)
	}
	if len(view.Workers) != 1 || view.Workers[0].WorkerTaskID != "worker-upgrade" || view.Workers[0].Generation != 1 {
		t.Fatalf("service view after upgrade = %#v", view.Workers)
	}
}
