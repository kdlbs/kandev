package auth

import (
	"context"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

func TestStateForReportsOrgScopes(t *testing.T) {
	f := newServiceFixture(t, false)
	for _, tc := range []struct {
		name     string
		identity *authn.Identity
		want     bool
	}{
		{"visitor", nil, false},
		{"single user", &authn.Identity{Synthetic: true, Role: authn.RoleAdmin}, true},
		{"administrator", &authn.Identity{UserID: "u-1", Role: authn.RoleAdmin}, true},
		{"member", &authn.Identity{UserID: "u-2", OrgID: "org-1", Role: authn.RoleMember}, false},
		{"mapped administrator", &authn.Identity{UserID: "u-3", OrgID: "org-1", Role: authn.RoleMember, MappedOrgAdmin: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scopes := f.svc.StateFor(context.Background(), tc.identity).OrgScopes
			if got := slices.Contains(scopes, string(authz.ScopeOrgConfigManage)); got != tc.want {
				t.Fatalf("org scopes = %v, want org.config.manage %v", scopes, tc.want)
			}
		})
	}
}
