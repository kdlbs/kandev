package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-006.3
func TestOrgSecretLegacyUpgrade(t *testing.T) {
	runOrgEngines(t, func(t *testing.T) {
		store := newOrgTestStore(t)
		ctx := context.Background()
		personal := &SecretWithValue{Secret: Secret{Name: "personal"}, Value: "personal-synthetic"}
		require.NoError(t, store.Create(ctx, personal))
		shared := &SecretWithValue{Secret: Secret{Name: "shared", Scope: ScopeWorkspace, WorkspaceID: "workspace", UsePolicy: UsePolicyCollaborators}, Value: "shared-synthetic"}
		require.NoError(t, store.CreateShared(ctx, shared))
		require.NoError(t, store.InsertSharedSecretUse(ctx, &SharedSecretUse{SecretID: shared.ID, WorkspaceID: "workspace", TaskID: "task"}))
		personalBefore, err := store.Get(ctx, personal.ID)
		require.NoError(t, err)
		sharedBefore, err := store.GetShared(ctx, shared.ID, "workspace")
		require.NoError(t, err)
		for _, column := range []string{"org_id", "access_policy"} {
			_, err := store.db.Exec(`ALTER TABLE secrets DROP COLUMN ` + column)
			require.NoError(t, err)
		}
		for _, column := range []string{"owner_kind", "org_id"} {
			_, err := store.db.Exec(`ALTER TABLE shared_secret_uses DROP COLUMN ` + column)
			require.NoError(t, err)
		}
		require.NoError(t, store.initSchema())
		require.NoError(t, store.initSchema())
		p, err := store.Get(ctx, personal.ID)
		require.NoError(t, err)
		require.Equal(t, OwnerKindUser, p.OwnerKind)
		require.True(t, p.CreatedAt.Equal(personalBefore.CreatedAt))
		require.True(t, p.UpdatedAt.Equal(personalBefore.UpdatedAt))
		s, err := store.GetShared(ctx, shared.ID, "workspace")
		require.NoError(t, err)
		require.Equal(t, UsePolicyCollaborators, s.UsePolicy)
		require.True(t, s.CreatedAt.Equal(sharedBefore.CreatedAt))
		require.True(t, s.UpdatedAt.Equal(sharedBefore.UpdatedAt))
		value, err := store.Reveal(ctx, personal.ID)
		require.NoError(t, err)
		require.Equal(t, "personal-synthetic", value)
		value, err = store.RevealShared(ctx, shared.ID, "workspace")
		require.NoError(t, err)
		require.Equal(t, "shared-synthetic", value)
		uses, err := store.SharedSecretUsesForTask(ctx, "task")
		require.NoError(t, err)
		require.Len(t, uses, 1)
		require.Equal(t, OwnerKindWorkspace, uses[0].OwnerKind)
		require.Empty(t, uses[0].OrgID)
	})
}
