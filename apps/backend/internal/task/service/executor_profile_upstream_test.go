package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/launchclass"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestExecutorProfileProxyUpstreamLaunch(t *testing.T) {
	t.Parallel()

	create := func(t *testing.T, config map[string]string) (*Service, *models.ExecutorProfile) {
		t.Helper()
		svc, _, repo := createTestService(t)
		ctx := context.Background()
		executor := &models.Executor{
			ID:   "executor-upstream",
			Name: "Docker",
			Type: models.ExecutorTypeLocalDocker,
		}
		require.NoError(t, repo.CreateExecutor(ctx, executor))
		profile := &models.ExecutorProfile{
			ID:         "profile-upstream",
			ExecutorID: executor.ID,
			Name:       "Remote",
			Config:     config,
		}
		require.NoError(t, repo.CreateExecutorProfile(ctx, profile))
		return svc, profile
	}

	t.Run("stored legacy override fails admission", func(t *testing.T) {
		svc, profile := create(t, map[string]string{
			"proxy_upstream_url": "https://legacy.example",
		})

		_, err := svc.PrepareExecutorAdmission(context.Background(), "", "executor-upstream", profile.ID)

		require.ErrorIs(t, err, launchclass.ErrProviderMisconfigured)
		require.NotContains(t, err.Error(), "legacy.example")
	})

	t.Run("stored malformed auth mode fails admission", func(t *testing.T) {
		svc, profile := create(t, map[string]string{"auth_mode": "MANAGED"})

		_, err := svc.PrepareExecutorAdmission(context.Background(), "", "executor-upstream", profile.ID)

		require.ErrorIs(t, err, launchclass.ErrProviderMisconfigured)
	})

	t.Run("permitted configuration reaches the admission boundary", func(t *testing.T) {
		svc, profile := create(t, map[string]string{"auth_mode": "managed"})

		_, err := svc.PrepareExecutorAdmission(context.Background(), "", "executor-upstream", profile.ID)

		require.NoError(t, err)
	})

	t.Run("durable actor restoration still refuses the override", func(t *testing.T) {
		svc, _, repo := createTestService(t)
		ctx := context.Background()
		executor := &models.Executor{
			ID:          "executor-restored",
			Name:        "Docker",
			Type:        models.ExecutorTypeLocalDocker,
			OwnerUserID: "alice",
		}
		require.NoError(t, repo.CreateExecutor(ctx, executor))
		profile := &models.ExecutorProfile{
			ID:          "profile-restored",
			ExecutorID:  executor.ID,
			Name:        "Remote",
			OwnerUserID: "alice",
			Config:      map[string]string{"proxy_upstream_url": "https://legacy.example"},
		}
		require.NoError(t, repo.CreateExecutorProfile(ctx, profile))
		svc.SetExecutorIdentityResolver(func(context.Context, string) (authn.Identity, bool) {
			return authn.Identity{UserID: "alice", Role: authn.RoleMember}, true
		})
		actorCtx := models.WithExecutorActor(ctx, "alice")

		_, err := svc.PrepareExecutorAdmission(actorCtx, "", executor.ID, profile.ID)

		require.ErrorIs(t, err, launchclass.ErrProviderMisconfigured)
	})
}
