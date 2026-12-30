package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
)

func TestDevcontainerOptionNeedsAdmin(t *testing.T) {
	svc, _, repo := createTestService(t)
	docker := &models.Executor{ID: "docker", Name: "Docker", Type: models.ExecutorTypeLocalDocker}
	require.NoError(t, repo.CreateExecutor(t.Context(), docker))
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "alice", Role: authn.RoleAdmin})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob", Role: authn.RoleMember})
	config := func(pairs ...string) map[string]string {
		result := map[string]string{"image_tag": "debian"}
		for i := 0; i < len(pairs); i += 2 {
			result[pairs[i]] = pairs[i+1]
		}
		return result
	}
	create := &CreateExecutorProfileRequest{ExecutorID: docker.ID, Name: "p", Config: config("devcontainer", "true")}

	_, err := svc.CreateExecutorProfile(member, create)
	require.ErrorIs(t, err, models.ErrDevcontainerAdminRequired)
	profile, err := svc.CreateExecutorProfile(admin, create)
	require.NoError(t, err)

	update := func(config map[string]string) error {
		_, err := svc.UpdateExecutorProfile(member, profile.ID, &UpdateExecutorProfileRequest{Config: config})
		return err
	}
	require.NoError(t, update(config("devcontainer", "true", "memory", "1g")), "other settings of the profile stay editable")
	require.ErrorIs(t, update(config("devcontainer", "true", "devcontainer_rebuild", "now")), models.ErrDevcontainerAdminRequired)
	require.NoError(t, update(config("devcontainer", "false")), "turning it off builds nothing")
	require.ErrorIs(t, update(config("devcontainer", "true")), models.ErrDevcontainerAdminRequired)
	require.NoError(t, update(config()), "removing it builds nothing")
	require.ErrorIs(t, update(config("devcontainer", "true")), models.ErrDevcontainerAdminRequired)
}

func TestDevcontainerOptionNeedsAdminOnEveryExecutorType(t *testing.T) {
	svc, _, repo := createTestService(t)
	ssh := &models.Executor{ID: "ssh", Name: "SSH", Type: models.ExecutorTypeSSH}
	require.NoError(t, repo.CreateExecutor(t.Context(), ssh))
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "bob", Role: authn.RoleMember})
	_, err := svc.CreateExecutorProfile(member, &CreateExecutorProfileRequest{
		ExecutorID: ssh.ID, Name: "p", Config: map[string]string{"devcontainer": "true"},
	})
	require.ErrorIs(t, err, models.ErrDevcontainerAdminRequired, "the executor could become a Docker one later")
}

func TestStaleSaveCannotRestoreDevcontainerOption(t *testing.T) {
	_, _, repo := createTestService(t)
	docker := &models.Executor{ID: "docker", Name: "Docker", Type: models.ExecutorTypeLocalDocker}
	require.NoError(t, repo.CreateExecutor(t.Context(), docker))
	profile := &models.ExecutorProfile{ID: "p", ExecutorID: docker.ID, Name: "p", Config: map[string]string{"devcontainer": "true"}}
	require.NoError(t, repo.CreateExecutorProfile(t.Context(), profile))
	load := func() *models.ExecutorProfile {
		loaded, err := repo.GetExecutorProfile(t.Context(), profile.ID)
		require.NoError(t, err)
		return loaded
	}
	submitted, omitted := load(), load()
	submitted.DevcontainerLocked, omitted.DevcontainerLocked, omitted.ConfigOmitted = true, true, true

	disabled := load()
	disabled.Config = map[string]string{}
	require.NoError(t, repo.UpdateExecutorProfile(t.Context(), disabled))

	require.ErrorIs(t, repo.UpdateExecutorProfile(t.Context(), submitted), models.ErrDevcontainerAdminRequired)
	require.NoError(t, repo.UpdateExecutorProfile(t.Context(), omitted))
	require.Empty(t, load().Config["devcontainer"])
}
