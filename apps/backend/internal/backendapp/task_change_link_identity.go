package backendapp

import (
	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/httpmw"
)

// taskChangeLinkIdentityResolver supplies the host's single-user identity only
// while authentication is explicitly disabled. An unavailable service denies it.
func taskChangeLinkIdentityResolver(svc *auth.Service) func() (authn.Identity, bool) {
	return func() (authn.Identity, bool) {
		if svc == nil || svc.Mode() != auth.ModeDisabled {
			return authn.Identity{}, false
		}
		return httpmw.SyntheticIdentity(), true
	}
}
