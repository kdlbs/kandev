package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresRuntimeConfigWriteLocksCurrentSessionMetadata(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	db.SetMaxOpenConns(2)
	repo, err := NewWithDB(db, db, nil)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now().UTC()
	_, err = db.ExecContext(ctx, db.Rebind(`
		INSERT INTO tasks (id, workspace_id, title, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
	`), "task-config", "workspace-config", "Configuration", now, now)
	require.NoError(t, err)
	session := &models.TaskSession{
		ID: "session-config", TaskID: "task-config", State: models.TaskSessionStateWaitingForInput,
		RouteGeneration: 1, Metadata: map[string]interface{}{"other_session_metadata": "before"},
	}
	require.NoError(t, repo.CreateTaskSession(ctx, session))
	owner := models.SessionRuntimeConfigOwner{RouteGeneration: session.RouteGeneration}
	entered := make(chan struct{})
	release := make(chan struct{})
	configResult := make(chan error, 1)
	go func() {
		updated, err := repo.UpdateTaskSessionRuntimeConfigIfCurrentRoute(ctx, session.ID, owner, func(metadata map[string]interface{}) {
			close(entered)
			select {
			case <-release:
			case <-ctx.Done():
			}
			metadata[models.SessionMetaKeyRuntimeConfigOverrides] = models.SessionRuntimeConfig{Model: "model-b"}
		})
		if !updated && err == nil {
			err = errors.New("current route configuration update did not persist")
		}
		configResult <- err
	}()
	select {
	case <-entered:
	case err := <-configResult:
		t.Fatalf("configuration write returned before locking the row: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}

	var id string
	lockErr := db.QueryRowContext(ctx, db.Rebind(`
		SELECT id FROM task_sessions WHERE id = ? FOR UPDATE NOWAIT
	`), session.ID).Scan(&id)
	metadataResult := make(chan error, 1)
	go func() {
		metadataResult <- repo.SetSessionMetadataKey(ctx, session.ID, "other_session_metadata", "after")
	}()
	close(release)
	require.NoError(t, <-configResult)
	require.NoError(t, <-metadataResult)
	var sqlState interface{ SQLState() string }
	require.ErrorAs(t, lockErr, &sqlState)
	require.Equal(t, "55P03", sqlState.SQLState())

	stored, err := repo.GetTaskSession(ctx, session.ID)
	require.NoError(t, err)
	config, _ := models.LoadSessionRuntimeConfigOverrides(stored.Metadata)
	require.Equal(t, "model-b", config.Model)
	require.Equal(t, "after", stored.Metadata["other_session_metadata"])
}
