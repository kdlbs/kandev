package secrets

import (
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSharedValidationRejectsUnusableValuesWithoutExposure(t *testing.T) {
	for _, value := range []string{" ", "nul\x00value", "usable"} {
		t.Run(value, func(t *testing.T) {
			service, store := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
			ctx := sharedTestContext("owner")
			item := createSharedSecret(t, service, ctx, "workspace", "token", value, UsePolicyOwner)
			got, err := service.ResolveWorkspaceValue(ctx, WorkspaceSecretUse{TaskID: "task", EnvKey: "TOKEN", ValidateOnly: true}, item.ID, "workspace")
			require.Empty(t, got)
			if value == "usable" {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			uses, err := store.SharedSecretUsesForTask(ctx, "task")
			require.NoError(t, err)
			require.Empty(t, uses)
		})
	}
}
