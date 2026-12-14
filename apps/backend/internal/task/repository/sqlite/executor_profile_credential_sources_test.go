package sqlite_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestPostgresExecutorProfileCredentialSourcesAfterWriterWait(t *testing.T) {
	a, b, observer := workflowPostgresPair(t)
	profile := seedPostgresProfileScripts(t, a)
	profile.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "original-slot"}}
	require.NoError(t, a.UpdateExecutorProfile(t.Context(), profile))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	holderPID, writerPID := hierarchyBackendPID(t, a.DB()), hierarchyBackendPID(t, b.DB())
	require.NotEqual(t, holderPID, writerPID)
	tx, err := a.DB().BeginTx(ctx, nil)
	require.NoError(t, err)
	var workers sync.WaitGroup
	defer func() { _ = tx.Rollback(); cancel(); workers.Wait() }()
	_, err = tx.ExecContext(ctx, `SELECT id FROM executor_profiles WHERE id = $1 FOR UPDATE`, profile.ID)
	require.NoError(t, err)
	name := "delayed-name"
	done := make(chan error, 1)
	svc := postgresProfileScriptService(t, b)
	workers.Add(1)
	go func() {
		defer workers.Done()
		_, err := svc.UpdateExecutorProfile(ctx, profile.ID, &service.UpdateExecutorProfileRequest{Name: &name})
		done <- err
	}()
	waitSettingsPostgresWriter(t, ctx, observer, holderPID, writerPID)
	_, err = tx.ExecContext(ctx, `UPDATE executor_profiles SET env_vars = '[]' WHERE id = $1`, profile.ID)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	require.ErrorIs(t, <-done, models.ErrProfileCredentialSourcesChanged)
	stored, err := a.GetExecutorProfile(ctx, profile.ID)
	require.NoError(t, err)
	require.Empty(t, stored.EnvVars)
	require.Equal(t, "Before", stored.Name)
}
