package lifecycle

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.10
func TestSpritesCleanupTreatsMissingSandboxAsDeleted(t *testing.T) {
	api := newSpritesAPIServer(t)
	api.deleteStatus = http.StatusNotFound
	executor := newTestSpritesExecutor(nil)
	executor.spriteAPIBaseURL = api.server.URL

	require.NoError(t, executor.cleanupOnFailure(context.Background(), api.client().Sprite("kandev-gone"), "i", true))

	attempts := 0
	require.NoError(t, deleteSpriteWithRetry(context.Background(), func(context.Context) error {
		attempts++
		return &sprites.APIError{StatusCode: http.StatusNotFound}
	}))
	require.Equal(t, 3, attempts, "an ambiguous create is checked again before it counts as deleted")
}

// @covers AC-EXECUTORS-SPRITE-RUNTIME-001.10
func TestSpritesTimeoutAndRateLimitAreNotDefiniteRefusals(t *testing.T) {
	for status, definite := range map[int]bool{
		http.StatusUnauthorized: true, http.StatusForbidden: true, http.StatusUnprocessableEntity: true,
		http.StatusRequestTimeout: false, http.StatusTooManyRequests: false, http.StatusBadGateway: false,
	} {
		require.Equal(t, definite, isDefiniteSpriteCreateRefusal(&sprites.APIError{StatusCode: status}), "HTTP %d", status)
	}
}
