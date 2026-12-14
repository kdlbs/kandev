package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	internaldb "github.com/kdlbs/kandev/apps/backend/internal/db"
	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/hierarchy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

func TestChatTaskWritesRespectCurrentScope(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		conn, err := internaldb.OpenSQLite(filepath.Join(t.TempDir(), "chat-scope.db"))
		if err != nil {
			t.Fatal(err)
		}
		db := sqlx.NewDb(conn, "sqlite3")
		t.Cleanup(func() { _ = db.Close() })
		checkChatTaskWritesRespectCurrentScope(t, db)
	})
	t.Run("postgres", func(t *testing.T) {
		db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
		checkChatTaskWritesRespectCurrentScope(t, db)
	})
}

func checkChatTaskWritesRespectCurrentScope(t *testing.T, db *sqlx.DB) {
	t.Helper()
	ctx := context.Background()
	repo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	office, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	scope := models.ChatTaskWriteScope{WorkspaceID: "workspace", ProjectID: "selected", AgentID: "runner"}
	seedChatTaskWriteScope(t, ctx, repo, office, scope)

	chat := models.WithChatTaskWriteScope(ctx, scope)
	title := "Updated"
	parent := "assigned-parent"
	patch := func(ctx context.Context, parent *string) error {
		_, err := repo.UpdateTaskFieldsWithParentAdmission(ctx, "card", models.TaskFieldUpdate{Title: &title, ParentID: parent}, hierarchy.ValidateParent)
		return err
	}
	if err := patch(chat, &parent); err != nil {
		t.Fatalf("edit in current scope: %v", err)
	}
	progress := models.TaskStateWrite{State: v1.TaskStateInProgress}
	if change, err := repo.CommitTaskState(chat, "card", progress); err != nil || !change.Changed {
		t.Fatalf("update status in current scope: %+v, %v", change, err)
	}

	title = "Denied"
	otherParent := "other-runner-parent"
	if err := patch(chat, &otherParent); !errors.Is(err, repoerrors.ErrChatTaskWriteScope) {
		t.Fatalf("edit with parent outside runner scope: %v", err)
	}
	t.Run("project", func(t *testing.T) {
		stale := scope
		stale.ProjectID = "other-project"
		assertChatWriteDenied(t, repo, models.WithChatTaskWriteScope(ctx, stale), patch)
	})
	t.Run("runner", func(t *testing.T) {
		stale := scope
		stale.AgentID = "other-runner"
		assertChatWriteDenied(t, repo, models.WithChatTaskWriteScope(ctx, stale), patch)
	})
	card, err := repo.GetTask(ctx, "card")
	if err != nil || card.Title != "Updated" || card.ParentID != parent || card.State != v1.TaskStateInProgress {
		t.Fatalf("denied write changed task: %+v, %v", card, err)
	}
}

func assertChatWriteDenied(t *testing.T, repo *tasksqlite.Repository, ctx context.Context, patch func(context.Context, *string) error) {
	t.Helper()
	if err := patch(ctx, nil); !errors.Is(err, repoerrors.ErrChatTaskWriteScope) {
		t.Fatalf("edit without current scope: %v", err)
	}
	if _, err := repo.CommitTaskState(ctx, "card", models.TaskStateWrite{State: v1.TaskStateReview}); !errors.Is(err, repoerrors.ErrChatTaskWriteScope) {
		t.Fatalf("status update without current scope: %v", err)
	}
}

func seedChatTaskWriteScope(t *testing.T, ctx context.Context, repo *tasksqlite.Repository, office *officesqlite.Repository, scope models.ChatTaskWriteScope) {
	t.Helper()
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: scope.WorkspaceID, Name: "Workspace"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{scope.ProjectID, "other-project"} {
		if err := office.CreateProject(ctx, &officemodels.Project{ID: id, WorkspaceID: scope.WorkspaceID, Name: id, Status: "active"}); err != nil {
			t.Fatal(err)
		}
	}
	for id, runner := range map[string]string{"card": scope.AgentID, "assigned-parent": scope.AgentID, "other-runner-parent": "other-runner"} {
		task := &models.Task{
			ID: id, Title: id, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID,
			State: v1.TaskStateTODO,
		}
		if err := repo.CreateTask(ctx, task); err != nil {
			t.Fatal(err)
		}
		if _, err := office.UpdateTaskAssignee(ctx, id, runner); err != nil {
			t.Fatal(err)
		}
	}
}
