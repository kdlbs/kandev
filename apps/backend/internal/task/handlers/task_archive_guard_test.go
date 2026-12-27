package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/testutil"
)

type archiveGuardRepo struct {
	*sqlite.Repository
	beforeWrite func()
}

func (r *archiveGuardRepo) ArchiveTaskIfActiveWithVacatedStepInWorkspaceAndVersion(
	ctx context.Context, id, cascade, workspace, workflow string, stamp time.Time,
) (string, bool, error) {
	if r.beforeWrite != nil {
		r.beforeWrite()
	}
	return r.Repository.ArchiveTaskIfActiveWithVacatedStepInWorkspaceAndVersion(ctx, id, cascade, workspace, workflow, stamp)
}

func TestHTTPArchiveGuardSQLite(t *testing.T) {
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "archive.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	runArchiveGuard(t, sqlx.NewDb(conn, "sqlite3"))
}

func TestHTTPArchiveGuardPostgres(t *testing.T) {
	runArchiveGuard(t, testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t)))
}

func runArchiveGuard(t *testing.T, database *sqlx.DB) {
	ctx := context.Background()
	store, err := sqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	require.NoError(t, store.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "Workspace"}))
	for _, wf := range []string{"old", "new"} {
		require.NoError(t, store.CreateWorkflow(ctx, &models.Workflow{ID: wf, WorkspaceID: "ws", Name: wf}))
	}
	t.Run("edit before conditional write", func(t *testing.T) { checkArchiveEditConflict(t, store) })
	t.Run("retry after child failure", func(t *testing.T) { checkArchiveRetry(t, store) })
	for _, tc := range []struct {
		name, workflow, stamp string
		want                  int
	}{
		{"workflow only", "old", "", 400}, {"timestamp only", "", "match", 400}, {"bad timestamp", "old", "bad", 400},
		{"empty pair", "", "empty", 400}, {"stale workflow", "new", "match", 409}, {"stale timestamp", "old", "stale", 409},
		{"fallback", "old", "match", 503}, {"move during archive", "old", "match", 409},
		{"match", "old", "match", 200}, {"root only", "old", "match", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &archiveGuardRepo{Repository: store}
			log := newTestLogger(t)
			svc := service.NewService(service.Repos{
				Tasks: repo, Workspaces: repo, TaskRepos: repo, Workflows: repo, Sessions: repo,
			}, nil, log, service.RepositoryDiscoveryConfig{})
			h := &TaskHandlers{logger: log, service: svc}
			if tc.name != "fallback" {
				h.handoffSvc = service.NewHandoffService(repo, nil, nil, nil, nil, log)
			}
			root := &models.Task{WorkspaceID: "ws", WorkflowID: "old", Title: "root"}
			require.NoError(t, store.CreateTask(ctx, root))
			root.Title = "Updated task"
			require.NoError(t, store.UpdateTask(ctx, root))
			child := &models.Task{WorkspaceID: "ws", WorkflowID: "old", Title: "child", ParentID: root.ID}
			require.NoError(t, store.CreateTask(ctx, child))
			observed, err := store.GetTask(ctx, root.ID)
			require.NoError(t, err)
			if tc.name == "move during archive" {
				repo.beforeWrite = func() {
					observed.WorkflowID = "new"
					require.NoError(t, store.UpdateTask(ctx, observed))
				}
			}
			q := url.Values{}
			if tc.name != "root only" {
				q.Set("cascade", "true")
			}
			if tc.workflow != "" {
				q.Set("expected_workflow_id", tc.workflow)
			}
			switch tc.stamp {
			case "match":
				q.Set("expected_updated_at", observed.UpdatedAt.Format(time.RFC3339Nano))
			case "stale":
				q.Set("expected_updated_at", observed.UpdatedAt.Add(-time.Second).Format(time.RFC3339Nano))
			case "bad":
				q.Set("expected_updated_at", "not-a-date")
			case "empty":
				q.Set("expected_updated_at", "")
				q.Set("expected_workflow_id", "")
			}
			c, rec := taskRequestAs(t, "", http.MethodPost, "/api/v1/tasks/"+root.ID+"/archive?"+q.Encode(), root.ID)
			h.httpArchiveTask(c)
			require.Equal(t, tc.want, rec.Code, rec.Body.String())
			if tc.want == 409 {
				require.JSONEq(t, `{"error":"task changed","code":"task_version_conflict"}`, rec.Body.String())
			}
			for _, id := range []string{root.ID, child.ID} {
				task, err := store.GetTask(ctx, id)
				require.NoError(t, err)
				wantArchived := tc.want == http.StatusOK && (id == root.ID || tc.name != "root only")
				require.Equal(t, wantArchived, task.ArchivedAt != nil, id)
				if id == root.ID && tc.name == "move during archive" {
					require.Equal(t, "new", task.WorkflowID)
				}
			}
		})
	}
}

func checkArchiveEditConflict(t *testing.T, store *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	task := &models.Task{WorkspaceID: "ws", WorkflowID: "old", Title: "Original"}
	require.NoError(t, store.CreateTask(ctx, task))
	current, err := store.GetTask(ctx, task.ID)
	require.NoError(t, err)
	guard := service.ArchiveTaskCurrentGuard{
		TaskID: current.ID, WorkspaceID: current.WorkspaceID, WorkflowID: current.WorkflowID, UpdatedAt: current.UpdatedAt,
	}
	repo := &archiveGuardRepo{Repository: store, beforeWrite: func() {
		current.Title = "Concurrent edit"
		require.NoError(t, store.UpdateTask(ctx, current))
	}}
	handoff := service.NewHandoffService(repo, nil, nil, nil, nil, newTestLogger(t))
	_, err = handoff.ArchiveTaskTreeIfCurrent(ctx, current.ID, false, guard)
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)
	saved, err := store.GetTask(ctx, current.ID)
	require.NoError(t, err)
	require.Equal(t, "Concurrent edit", saved.Title)
	require.Nil(t, saved.ArchivedAt)
}

type failingArchiveChildRepo struct {
	*sqlite.Repository
	childID string
}

func (r *failingArchiveChildRepo) ArchiveTaskIfActiveWithVacatedStep(
	ctx context.Context, id, cascadeID string,
) (string, bool, error) {
	if id == r.childID {
		return "", false, errors.New("child archive failed")
	}
	return r.Repository.ArchiveTaskIfActiveWithVacatedStep(ctx, id, cascadeID)
}

func checkArchiveRetry(t *testing.T, store *sqlite.Repository) {
	t.Helper()
	ctx := context.Background()
	root := &models.Task{WorkspaceID: "ws", WorkflowID: "old", Title: "root"}
	require.NoError(t, store.CreateTask(ctx, root))
	child := &models.Task{WorkspaceID: "ws", WorkflowID: "old", Title: "child", ParentID: root.ID}
	require.NoError(t, store.CreateTask(ctx, child))
	root, err := store.GetTask(ctx, root.ID)
	require.NoError(t, err)
	guard := service.ArchiveTaskCurrentGuard{
		TaskID: root.ID, WorkspaceID: root.WorkspaceID, WorkflowID: root.WorkflowID, UpdatedAt: root.UpdatedAt,
	}
	repo := &failingArchiveChildRepo{Repository: store, childID: child.ID}
	first := service.NewHandoffService(repo, nil, nil, nil, nil, newTestLogger(t))
	out, err := first.ArchiveTaskTreeIfCurrent(ctx, root.ID, true, guard)
	require.ErrorContains(t, err, "child archive failed")
	require.True(t, isCascadePostCommitError(err))
	require.NotEmpty(t, out.CascadeID)
	archived, err := store.GetTask(ctx, root.ID)
	require.NoError(t, err)
	require.Equal(t, out.CascadeID, archived.ArchivedByCascadeID)
	pending, err := store.GetTask(ctx, child.ID)
	require.NoError(t, err)
	require.Nil(t, pending.ArchivedAt)

	// A fresh service must recover the cascade from the stored root alone.
	retry := service.NewHandoffService(store, nil, nil, nil, nil, newTestLogger(t))
	_, err = retry.ArchiveTaskTreeIfCurrent(ctx, root.ID, true, guard)
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)
	resumed, err := retry.ArchiveTaskTree(ctx, root.ID, true)
	require.NoError(t, err)
	require.Equal(t, out.CascadeID, resumed.CascadeID)
	saved, err := store.GetTask(ctx, child.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.ArchivedAt)
	require.Equal(t, out.CascadeID, saved.ArchivedByCascadeID)
}
