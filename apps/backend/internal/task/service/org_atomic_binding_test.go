package service

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/stretchr/testify/require"
)

type orgAtomicBindingAuthority struct{ OrgSecretAuthority }

func (orgAtomicBindingAuthority) ValidateOrgProfileReference(context.Context, string) error {
	return nil
}
func (orgAtomicBindingAuthority) GetOrgReference(context.Context, string, string) (*secrets.Secret, error) {
	return nil, secrets.ErrOrgSecretNotPermitted
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3
func TestOrgAtomicRepositoryPreservedReferenceFence(t *testing.T) {
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "still present", true: "removed concurrently"}[remove], func(t *testing.T) {
			f := checkoutServices(t, true)
			crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
			require.NoError(t, err)
			store, closeStore, err := secrets.Provide(f[0].db, f[0].db, crypto)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, closeStore()) })
			for _, fixture := range f {
				fixture.api.SetSecretStore(secrets.NewUserVisibleStore(store))
				fixture.api.SetOrgSecretAuthority(orgAtomicBindingAuthority{})
			}
			row, err := f[0].gate.Repository.GetRepository(t.Context(), "checkout-repo")
			require.NoError(t, err)
			existing := []models.RepositorySecretBinding{{Key: "TOKEN", SecretID: "org-secret:preserved"}}
			require.NoError(t, f[0].gate.UpdateRepositoryWithSecretBindingsAndCheckoutIntent(t.Context(), row, existing, taskrepo.RepositoryCheckoutIntent{}))
			bindings := []RepositorySecretBindingInput{{Key: "TOKEN", SecretID: "org-secret:preserved"}}
			req := &UpdateRepositoryRequest{Name: checkoutPtr("Saved"), SecretBindings: &bindings}
			if remove {
				empty := []RepositorySecretBindingInput{}
				result := checkoutOverlap(t, f, 0, [2]*UpdateRepositoryRequest{req, {SecretBindings: &empty}})
				require.ErrorIs(t, result[0].err, taskrepo.ErrTaskVersionConflict)
			} else {
				_, err = f[0].api.UpdateRepository(t.Context(), row.ID, req)
				require.NoError(t, err)
			}
			current, err := f[0].gate.Repository.GetRepository(t.Context(), row.ID)
			require.NoError(t, err)
			require.Equal(t, "main", current.DefaultBranch)
			require.True(t, current.PullBeforeWorktree)
			if remove {
				require.Empty(t, current.SecretBindings)
			} else {
				require.Len(t, current.SecretBindings, 1)
			}
		})
	}
}

func TestOrgAtomicProvisioningKeyNormalization(t *testing.T) {
	svc, _, _ := createTestService(t)
	svc.SetOrgSecretAuthority(orgAtomicBindingAuthority{})
	for _, key := range []string{"SPRITES_API_TOKEN", " SPRITES_API_TOKEN", "SPRITES_API_TOKEN ", " SPRITES_API_TOKEN "} {
		require.Error(t, svc.validateGlobalProfileEnvRefs(t.Context(), []models.ProfileEnvVar{{Key: key, SecretID: "org-secret:compute"}}))
	}
	require.NoError(t, svc.validateGlobalProfileEnvRefs(t.Context(), []models.ProfileEnvVar{{Key: "UNRELATED_TOKEN", SecretID: "org-secret:ordinary"}}))
}
