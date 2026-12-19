package system

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/system/backups"
	"github.com/kandev/kandev/internal/system/database"
	"github.com/kandev/kandev/internal/system/updates"
)

func TestRegisterRoutesRejectsMappedOrgAdminOnInstallWideMutations(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create nop logger: %v", err)
	}
	cases := []struct {
		name     string
		identity authn.Identity
		wantDeny bool
	}{
		{
			name: "mapped org admin member is denied",
			identity: authn.Identity{
				UserID:               "sso-mapped-admin",
				OrgID:                "org-a",
				Role:                 authn.RoleMember,
				MappedOrgAdmin:       true,
				SessionID:            "sess-1",
				CredentialProvenance: "sso",
			},
			wantDeny: true,
		},
		{
			name: "real installation admin passes admin middleware",
			identity: authn.Identity{
				UserID: "admin-1",
				Role:   authn.RoleAdmin,
			},
			wantDeny: false,
		},
		{
			name: "synthetic single-user admin passes admin middleware",
			identity: authn.Identity{
				UserID:    "local",
				Role:      authn.RoleAdmin,
				Synthetic: true,
			},
			wantDeny: false,
		},
	}

	routes := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/system/database/reset", `{}`},
		{http.MethodPatch, "/api/v1/system/updates/channel", `{`},
		{http.MethodPost, "/api/v1/system/backups/snap-1/restore", `{`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) {
				authn.SetOnGin(c, tc.identity)
				c.Next()
			})
			svc := &Service{
				Backups:  &backups.Service{},
				Database: &database.Service{},
				Updates:  &updates.Service{},
			}
			svc.RegisterRoutes(router, log)

			for _, route := range routes {
				req := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if tc.wantDeny {
					if rec.Code != http.StatusForbidden {
						t.Fatalf("%s %s status = %d, want 403; body=%s", route.method, route.path, rec.Code, rec.Body.String())
					}
				} else if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
					t.Fatalf("%s %s unexpectedly rejected admin with %d; body=%s", route.method, route.path, rec.Code, rec.Body.String())
				}
			}
		})
	}
}
