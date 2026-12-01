package httpmw

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
)

const (
	authLoginPath    = "/api/v1/auth/login"
	authSetupPath    = "/api/v1/auth/setup"
	authLogoutPath   = "/api/v1/auth/logout"
	inviteAcceptPath = "/api/v1/auth/invites/accept"
)

func (s SSOBrowserRoutes) authenticateBoundRequests(svc *auth.Service, delivery *auth.BrowserDelivery) gin.HandlerFunc {
	ordinary := authMiddleware(svc, func(c *gin.Context, svc *auth.Service) (authn.Identity, bool, error) {
		var browserErr error
		if s.MatchesCanonicalOrigin(c.Request) {
			admission, err := delivery.AdmitNavigation(c.Request)
			if err == nil && admission.Identity.SessionID != "" {
				return admission.Identity, true, nil
			}
			if !knownBrowserAuthRejection(err) {
				browserErr = err
			}
		}
		if token := BearerToken(c.Request); token != "" {
			identity, ok, err := svc.ResolveBearer(c.Request.Context(), token)
			if ok || browserErr == nil {
				return identity, ok, err
			}
		}
		return authn.Identity{}, false, browserErr
	})
	return func(c *gin.Context) {
		request := c.Request
		if s.Match(request) || IsBrowserTransportPath(request.URL.Path) || isBrowserIssuer(request) {
			// These handlers own classification and the credential snapshot.
			// Do not run fallback auth or touch a cookie before classification.
			c.Next()
			return
		}
		ordinary(c)
	}
}

func knownBrowserAuthRejection(err error) bool {
	return err == nil || errors.Is(err, auth.ErrBrowserBindingProof) ||
		errors.Is(err, auth.ErrBrowserCredentialMissing) || errors.Is(err, store.ErrBrowserLeaseRequired)
}

func isBrowserIssuer(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	switch r.URL.Path {
	case authSetupPath, authLoginPath, authLogoutPath, inviteAcceptPath,
		"/api/v1/auth/identities/links", "/api/v1/auth/password/initial":
		return true
	default:
		return false
	}
}
