package backendapp

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
)

func TestExecutorPolicyAdministration(t *testing.T) {
	admin := authn.Identity{Role: authn.RoleAdmin, SessionID: "browser"}
	operator := authn.Identity{Instance: true, SessionID: "browser"}
	for _, tc := range []struct {
		name        string
		id          authn.Identity
		multiTenant bool
		allowed     bool
	}{
		{"single tenant admin", admin, false, true},
		{"organization admin", admin, true, false},
		{"instance operator", operator, true, true},
		{"synthetic admin", authn.Identity{Role: authn.RoleAdmin, Synthetic: true}, false, true},
		{"missing identity", authn.Identity{}, false, false},
		{"synthetic member", authn.Identity{Role: authn.RoleMember, Synthetic: true}, false, false},
		{"personal token", authn.Identity{Role: authn.RoleAdmin, TokenID: "token"}, false, false},
		{"member", authn.Identity{Role: authn.RoleMember, SessionID: "browser"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if actual := canAdministerExecutorPolicy(tc.id, tc.multiTenant); actual != tc.allowed {
				t.Errorf("allowed=%v, want %v", actual, tc.allowed)
			}
		})
	}
}
