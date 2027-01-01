package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth"
)

func TestInviteAdministrationErrorsUseMissingAndScopeResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &Handlers{}

	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{name: "missing invite", err: auth.ErrInviteNotFound, want: http.StatusNotFound},
		{name: "missing scope", err: auth.ErrOrganizationScopeRequired, want: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			h.writeAuthError(ctx, tc.err)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
