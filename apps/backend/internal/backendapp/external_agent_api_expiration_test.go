package backendapp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/store"
)

// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8
func TestExternalAgentAPITokenExpirationBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	ctx := context.Background()

	unlimitedTTL := 0
	unlimitedRecord, unlimitedToken, err := f.auth.MintExternalAgentToken(
		ctx, "default-user", "Unlimited", f.workspace, store.ExternalAgentAccessRead, &unlimitedTTL,
	)
	require.NoError(t, err)
	require.Nil(t, unlimitedRecord.ExpiresAt)
	rec := f.do(http.MethodGet, "/api/v1/external/workspaces", unlimitedToken, "")
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, f.auth.RevokeToken(ctx, unlimitedRecord.ID, "default-user"))
	rec = f.do(http.MethodGet, "/api/v1/external/workspaces", unlimitedToken, "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))

	finiteTTL := 1
	finiteRecord, finiteToken, err := f.auth.MintExternalAgentToken(
		ctx, "default-user", "Finite", f.workspace, store.ExternalAgentAccessRead, &finiteTTL,
	)
	require.NoError(t, err)
	require.NotNil(t, finiteRecord.ExpiresAt)
	past := time.Now().UTC().Add(-time.Minute)
	_, err = f.authDB.ExecContext(
		ctx, `UPDATE auth_api_tokens SET expires_at = ? WHERE id = ?`, past, finiteRecord.ID,
	)
	require.NoError(t, err)
	rec = f.do(http.MethodGet, "/api/v1/external/workspaces", finiteToken, "")
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
}
