package auth

import (
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

func TestOrgScopesForIdentityReflectEffectiveConfigManage(t *testing.T) {
	tests := []struct {
		name     string
		identity authn.Identity
		want     bool
	}{
		{
			name:     "member has no config manage",
			identity: authn.Identity{UserID: "member", Role: authn.RoleMember, OrgID: "org-a"},
			want:     false,
		},
		{
			name:     "local org admin has config manage",
			identity: authn.Identity{UserID: "admin", Role: authn.RoleAdmin, OrgID: "org-a"},
			want:     true,
		},
		{
			name:     "mapped org admin has config manage in its org",
			identity: authn.Identity{UserID: "mapped", Role: authn.RoleMember, OrgID: "org-a", MappedOrgAdmin: true},
			want:     true,
		},
		{
			name:     "mapped elevation without an org does not grant scopes",
			identity: authn.Identity{UserID: "mapped", Role: authn.RoleMember, MappedOrgAdmin: true},
			want:     false,
		},
		{
			name:     "revoked mapped admin loses config manage",
			identity: authn.Identity{UserID: "mapped", Role: authn.RoleMember, OrgID: "org-a", MappedOrgAdmin: false},
			want:     false,
		},
		{
			name:     "synthetic disabled-auth identity keeps all scopes",
			identity: authn.Identity{UserID: "single-user", Synthetic: true},
			want:     true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := orgScopesForIdentity(test.identity)
			if slices.Contains(got, string(authz.ScopeOrgConfigManage)) != test.want {
				t.Fatalf("org scopes = %v, config manage want %t", got, test.want)
			}
		})
	}
}
