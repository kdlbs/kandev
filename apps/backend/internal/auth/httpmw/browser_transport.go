package httpmw

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/webapp"
)

const (
	browserBindingPath        = "/api/v1/auth/browser/binding"
	browserReadbackPath       = "/api/v1/auth/browser/readback"
	browserCleanupPath        = "/api/v1/auth/browser/cleanup"
	browserCleanupConfirmPath = browserCleanupPath + "/confirm"
)

type protectedBrowserBoot func(*http.Request, string, authn.Identity) (webapp.BootPayload, error)

type browserTransportRequest struct {
	Secret    string `json:"secret"`
	Path      string `json:"path"`
	Challenge string `json:"challenge"`
}

// RegisterBrowserTransport supplies the proof endpoints for a mounted
// protected boot transport. Only the readback handler can call its loader.
func (s SSOBrowserRoutes) RegisterBrowserTransport(router *gin.Engine, delivery *auth.BrowserDelivery, boot protectedBrowserBoot) {
	router.POST(browserBindingPath, s.browserPOST(func(c *gin.Context, in browserTransportRequest) error {
		cookie, err := delivery.BeginBinding(c.Request, in.Secret)
		if err != nil {
			return err
		}
		http.SetCookie(c.Writer, cookie)
		c.Status(http.StatusNoContent)
		return nil
	}))
	router.POST(browserReadbackPath, s.browserPOST(browserReadback(delivery, boot)))
	router.POST(browserCleanupPath, s.browserPOST(func(c *gin.Context, in browserTransportRequest) error {
		proof, err := delivery.ObserveCleanup(c.Request, in.Secret)
		if err != nil {
			return err
		}
		for i := range proof.Retired {
			http.SetCookie(c.Writer, &proof.Retired[i])
		}
		c.JSON(http.StatusOK, gin.H{"challenge": proof.Challenge})
		return nil
	}))
	router.POST(browserCleanupConfirmPath, s.browserPOST(func(c *gin.Context, in browserTransportRequest) error {
		if err := delivery.ConfirmCleanup(c.Request, in.Secret, in.Challenge); err != nil {
			return err
		}
		c.Status(http.StatusNoContent)
		return nil
	}))
}

func browserReadback(delivery *auth.BrowserDelivery, boot protectedBrowserBoot) func(*gin.Context, browserTransportRequest) error {
	return func(c *gin.Context, in browserTransportRequest) error {
		if !validBrowserRoute(in.Path) {
			c.AbortWithStatus(http.StatusBadRequest)
			return nil
		}
		admission, err := delivery.AdmitReadback(c.Request, in.Secret)
		if err != nil {
			return err
		}
		if admission.Identity.SessionID == "" {
			c.Status(http.StatusNoContent)
			return nil
		}
		payload, err := boot(c.Request, in.Path, admission.Identity)
		if err != nil {
			return err
		}
		c.JSON(http.StatusOK, payload)
		return nil
	}
}

func (s SSOBrowserRoutes) browserPOST(handler func(*gin.Context, browserTransportRequest) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		if !s.IsCanonicalBrowserPOST(r) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			c.AbortWithStatus(http.StatusUnsupportedMediaType)
			return
		}
		var in browserTransportRequest
		reader := http.MaxBytesReader(c.Writer, r.Body, 4096)
		decoder := json.NewDecoder(reader)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&in); err != nil || decoder.Decode(new(any)) != io.EOF {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		if err := handler(c, in); err != nil {
			writeBrowserTransportError(c, err)
		}
	}
}

func (s SSOBrowserRoutes) IsCanonicalBrowserPOST(r *http.Request) bool {
	return r.Method == http.MethodPost && s.IsCanonicalBrowserMutation(r)
}

func (s SSOBrowserRoutes) IsCanonicalBrowserMutation(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	origins := r.Header.Values("Origin")
	return s.origin != "" && r.URL.RawPath == "" && r.URL.RawQuery == "" &&
		!r.URL.ForceQuery && len(origins) == 1 && origins[0] == s.origin && s.MatchesCanonicalOrigin(r)
}

func IsBrowserTransportPath(p string) bool {
	switch p {
	case browserBindingPath, browserReadbackPath, browserCleanupPath, browserCleanupConfirmPath:
		return true
	default:
		return false
	}
}

func validBrowserRoute(route string) bool {
	return route != "" && route[0] == '/' && path.Clean(route) == route &&
		!strings.ContainsAny(route, "\\?#%\r\n\x00") && webapp.IsSPARoute(route)
}

func writeBrowserTransportError(c *gin.Context, err error) {
	status, code := http.StatusServiceUnavailable, authn.AuthUnavailableCode
	switch {
	case errors.Is(err, auth.ErrBrowserIdentityMismatch):
		status, code = http.StatusConflict, "browser_identity_mismatch"
	case errors.Is(err, auth.ErrBrowserBindingProof):
		status, code = http.StatusConflict, "browser_binding_conflict"
	case errors.Is(err, auth.ErrBrowserCredentialMissing):
		status, code = http.StatusConflict, "browser_credential_missing"
	case errors.Is(err, store.ErrBrowserLeaseRequired):
		status, code = http.StatusPreconditionRequired, "browser_bootstrap_required"
	case errors.Is(err, store.ErrBrowserCleanupProof):
		status, code = http.StatusConflict, "browser_cleanup_conflict"
	}
	c.AbortWithStatusJSON(status, gin.H{"code": code})
}
