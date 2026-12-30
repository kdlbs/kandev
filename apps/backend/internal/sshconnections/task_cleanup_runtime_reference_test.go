package sshconnections

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type retainedSSHRouteFixture struct {
	repo         *taskrepo.Repository
	sqlxDB       *sqlx.DB
	service      *Service
	ctx          context.Context
	taskID       string
	sessionID    string
	connectionID string
	stamp        string
}

func newRetainedSSHRouteFixture(t *testing.T) *retainedSSHRouteFixture {
	t.Helper()
	const (
		taskID       = "task-ssh-cleanup"
		sessionID    = "session-ssh-cleanup"
		connectionID = "target-ssh-cleanup"
	)
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "task-ssh-cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlxDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	repo, err := taskrepo.NewWithDB(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("task repository: %v", err)
	}
	store, err := NewStore(sqlxDB)
	if err != nil {
		t.Fatalf("ssh store: %v", err)
	}
	key, err := secrets.NewMasterKeyProvider(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = secrets.Provide(sqlxDB, sqlxDB, key); err != nil {
		t.Fatal(err)
	}
	service := NewService(true, store, secrets.NewSSHIdentityVault(key))
	repo.SetExecutorBindingGuard(service)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "admin", Role: authn.RoleAdmin})

	if err = repo.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-ssh-cleanup", Name: "ssh cleanup"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err = repo.CreateTask(ctx, &taskmodels.Task{ID: taskID, WorkspaceID: "ws-ssh-cleanup", Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err = repo.CreateTaskSession(ctx, &taskmodels.TaskSession{ID: sessionID, TaskID: taskID, State: taskmodels.TaskSessionStateCompleted}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	if err = repo.UpsertExecutorRunning(ctx, &taskmodels.ExecutorRunning{
		SessionID: sessionID, TaskID: taskID, ExecutorID: "executor-ssh-cleanup",
		Runtime: "ssh", AgentExecutionID: "execution-ssh-cleanup",
	}); err != nil {
		t.Fatalf("UpsertExecutorRunning: %v", err)
	}
	identity, err := service.CreateIdentity(ctx, CreateIdentityRequest{RequestID: uuid.NewString(), Label: "key", Kind: "generate"})
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	connection, err := store.SaveConnection(ctx, Connection{ID: connectionID, Host: "host", Port: 22, User: "user", IdentityID: identity.ID}, 0)
	if err != nil {
		t.Fatalf("SaveConnection: %v", err)
	}
	var stamp string
	err = store.write(ctx, func(tx *sqlx.Tx) error {
		route, routeErr := routeIn(ctx, tx, connection.ID)
		if routeErr != nil {
			return routeErr
		}
		connection = route.Destination
		connection.VerifiedRoute = route.Stamp
		stamp = route.Stamp
		return putConnection(ctx, tx, connection)
	})
	if err != nil {
		t.Fatalf("trust connection route: %v", err)
	}
	if _, err = sqlxDB.ExecContext(ctx, `INSERT INTO ssh_connection_refs(owner_type,owner_id,connection_id,route_stamp) VALUES ('runtime',?,?,?)`, sessionID, connectionID, stamp); err != nil {
		t.Fatalf("insert runtime reference: %v", err)
	}
	return &retainedSSHRouteFixture{
		repo: repo, sqlxDB: sqlxDB, service: service, ctx: ctx,
		taskID: taskID, sessionID: sessionID, connectionID: connectionID, stamp: stamp,
	}
}

func (f *retainedSSHRouteFixture) assertRouteAdmissible(t *testing.T, when string) {
	t.Helper()
	if _, err := f.service.AdmitRuntime(f.ctx, f.sessionID, f.connectionID, f.stamp); err != nil {
		t.Fatalf("cleanup job cannot admit retained SSH route after %s: %v", when, err)
	}
}

func (f *retainedSSHRouteFixture) runtimeRefCount(t *testing.T) int {
	t.Helper()
	var refs int
	if err := f.sqlxDB.GetContext(f.ctx, &refs, `SELECT COUNT(*) FROM ssh_connection_refs WHERE owner_type IN ('runtime','runtime_pending') AND owner_id=?`, f.sessionID); err != nil {
		t.Fatal(err)
	}
	return refs
}

// TestTaskDeleteKeepsRetainedSSHRouteAdmissible proves the durable task cleanup
// job can still admit a retained SSH runtime after the task and session rows
// are purged. Without keeping the runtime reference until the
// executors_running row is deleted, AdmitRuntime fails with ErrConflict.
//
// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestTaskDeleteKeepsRetainedSSHRouteAdmissible(t *testing.T) {
	f := newRetainedSSHRouteFixture(t)

	if err := f.repo.DeleteTask(f.ctx, f.taskID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if _, err := f.repo.GetTaskSession(f.ctx, f.sessionID); !errors.Is(err, taskmodels.ErrTaskSessionNotFound) {
		t.Fatalf("deleted task session still readable: %v", err)
	}
	f.assertRouteAdmissible(t, "task delete")
	if err := f.repo.DeleteExecutorRunningBySessionID(f.ctx, f.sessionID); err != nil {
		t.Fatalf("DeleteExecutorRunningBySessionID: %v", err)
	}
	if refs := f.runtimeRefCount(t); refs != 0 {
		t.Fatalf("runtime references after executor row deletion = %d, want 0", refs)
	}
}

// TestSessionDeleteThenTaskDeleteKeepsRetainedSSHRouteAdmissible covers the
// follow-up sequence: session deletion leaves the ended retained SSH row and
// its reference for later task cleanup, and that later cleanup can still admit
// the route until it deletes the row.
//
// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestSessionDeleteThenTaskDeleteKeepsRetainedSSHRouteAdmissible(t *testing.T) {
	f := newRetainedSSHRouteFixture(t)
	session, err := f.repo.GetTaskSession(f.ctx, f.sessionID)
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}

	if err = f.repo.DeleteTaskSession(f.ctx, session); err != nil {
		t.Fatalf("DeleteTaskSession: %v", err)
	}
	if _, err = f.repo.GetExecutorRunningBySessionID(f.ctx, f.sessionID); err != nil {
		t.Fatalf("session delete removed retained executor row: %v", err)
	}
	if refs := f.runtimeRefCount(t); refs != 1 {
		t.Fatalf("runtime references after session delete = %d, want 1", refs)
	}
	f.assertRouteAdmissible(t, "session delete")

	if err = f.repo.DeleteTask(f.ctx, f.taskID); err != nil {
		t.Fatalf("DeleteTask after session delete: %v", err)
	}
	f.assertRouteAdmissible(t, "session delete and task delete")
	if err = f.repo.DeleteExecutorRunningBySessionID(f.ctx, f.sessionID); err != nil {
		t.Fatalf("DeleteExecutorRunningBySessionID: %v", err)
	}
	if refs := f.runtimeRefCount(t); refs != 0 {
		t.Fatalf("runtime references after executor row deletion = %d, want 0", refs)
	}
}

// @covers AC-SSH-TASKDIR-RECLAMATION-005.5
func TestConditionalRuntimeDeleteKeepsRetainedSSHRouteAdmissible(t *testing.T) {
	f := newRetainedSSHRouteFixture(t)
	row, err := f.repo.GetExecutorRunningBySessionID(f.ctx, f.sessionID)
	if err != nil {
		t.Fatalf("GetExecutorRunningBySessionID: %v", err)
	}
	if err := f.repo.DeleteTask(f.ctx, f.taskID); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	for _, stale := range []struct {
		name      string
		execution string
		updatedAt time.Time
	}{
		{"execution ID", "previous-execution", row.UpdatedAt},
		{"timestamp", row.AgentExecutionID, row.UpdatedAt.Add(-time.Second)},
	} {
		t.Run(stale.name, func(t *testing.T) {
			err := f.repo.DeleteExecutorRunningIfCurrent(f.ctx, f.sessionID, stale.execution, stale.updatedAt)
			if !errors.Is(err, taskmodels.ErrExecutionRotated) {
				t.Fatalf("stale deletion error = %v, want ErrExecutionRotated", err)
			}
			retained, err := f.repo.GetExecutorRunningBySessionID(f.ctx, f.sessionID)
			if err != nil {
				t.Fatalf("stale deletion lost executor row: %v", err)
			}
			if retained.AgentExecutionID != row.AgentExecutionID || !retained.UpdatedAt.Equal(row.UpdatedAt) {
				t.Fatal("stale deletion changed the retained execution identity")
			}
			if refs := f.runtimeRefCount(t); refs != 1 {
				t.Fatalf("runtime references after stale deletion = %d, want 1", refs)
			}
			f.assertRouteAdmissible(t, "stale "+stale.name+" deletion")
		})
	}
	if err := f.repo.DeleteExecutorRunningIfCurrent(f.ctx, f.sessionID, row.AgentExecutionID, row.UpdatedAt); err != nil {
		t.Fatalf("DeleteExecutorRunningIfCurrent: %v", err)
	}
	if _, err := f.repo.GetExecutorRunningBySessionID(f.ctx, f.sessionID); !errors.Is(err, taskmodels.ErrExecutorRunningNotFound) {
		t.Fatalf("deleted executor row still readable: %v", err)
	}
	if refs := f.runtimeRefCount(t); refs != 0 {
		t.Fatalf("runtime references after matching deletion = %d, want 0", refs)
	}
}
