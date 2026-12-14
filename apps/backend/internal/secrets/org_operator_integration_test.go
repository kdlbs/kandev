package secrets

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-ORG-SECRETS-001.2 AC-WORKSPACES-ORG-SECRETS-006.1
func TestOrgSecretOperatorUsesCurrentTenantMembership(t *testing.T) {
	for _, refresh := range []bool{false, true} {
		svc, _ := orgTestService(t)
		for _, policy := range []OrgSecretAccessPolicy{AccessPolicyAdminsOnly, AccessPolicyOrg, AccessPolicySelectedWorkspaces} {
			req := &CreateSecretRequest{Name: "operator-policy", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: policy}
			if policy == AccessPolicySelectedWorkspaces {
				req.AllowedWorkspaceIDs = []string{"allowed"}
			}
			item, err := svc.Create(orgContext(authn.RoleAdmin, "tenant"), req)
			require.NoError(t, err)
			for _, role := range []authn.Role{authn.RoleAdmin, authn.RoleMember, authn.RoleGuest} {
				current := authn.Identity{UserID: "actor", Role: role, OrgID: "tenant", Instance: true}
				request := current
				if refresh {
					request.OrgID = ""
					svc.SetOrgIdentityResolver(func(context.Context, string) (authn.Identity, bool) { return current, true })
				}
				ctx := authn.WithIdentity(t.Context(), request)
				_, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{ValidateOnly: true}, item.ID, "allowed")
				allowed := policy == AccessPolicySelectedWorkspaces || policy == AccessPolicyOrg && role != authn.RoleGuest || role == authn.RoleAdmin
				if allowed {
					require.NoError(t, err)
				} else {
					require.Error(t, err)
				}
				current.OrgID = ""
				ctx = authn.WithIdentity(t.Context(), current)
				_, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{ValidateOnly: true}, item.ID, "allowed")
				require.Error(t, err, "operator authority alone must not grant tenant access")
			}
			svc.SetOrgIdentityResolver(nil)
		}
	}
}
