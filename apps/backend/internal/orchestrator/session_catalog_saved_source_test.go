package orchestrator

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/stretchr/testify/require"
)

// A saved-source lookup failure is not an empty token: the publication fails
// before any session is listed, probed or written, and every prior record
// stays exactly as it was.
// @covers AC-AGENTS-SESSION-CATALOG-001.4
// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogRefreshSavedSourceLookupFailureKeepsPriorRecords(t *testing.T) {
	service, repo, manager := catalogFanoutFixture(t, 2)
	ctx := context.WithValue(context.Background(), catalogWorkspaceContextKey{}, "ws1")
	require.NoError(t, service.PublishProfileCatalog(ctx, "catalog-profile", "codex-app-server", catalogFanoutGuard))
	prior := map[string]any{}
	for _, sessionID := range []string{"own-000", "own-001"} {
		session, err := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, err)
		require.NotNil(t, session.Metadata[sessioncatalog.MetadataKey], sessionID)
		prior[sessionID] = session.Metadata[sessioncatalog.MetadataKey]
	}
	manager.sourceErr = errors.New("TOKEN=private-runtime-detail")
	var evidenceReads atomic.Int32
	manager.observed = func(string) { evidenceReads.Add(1) }
	logs := observeCatalogFailures(t, service)

	err := service.PublishProfileCatalog(ctx, "catalog-profile", "codex-app-server", catalogFanoutGuard)

	require.ErrorIs(t, err, errCatalogPublication)
	require.Equal(t, sessioncatalog.FailureCauseError, sessioncatalog.FailureCause(err))
	require.Zero(t, evidenceReads.Load(), "no session is examined without a saved source")
	for sessionID, record := range prior {
		require.Equal(t, 1, manager.probeCount(sessionID), sessionID)
		current, readErr := repo.GetTaskSession(ctx, sessionID)
		require.NoError(t, readErr)
		require.Equal(t, record, current.Metadata[sessioncatalog.MetadataKey], sessionID)
	}
	require.Empty(t, logs.FilterMessage("session catalog publication failed").All())
	requireNoCatalogErrorText(t, logs, "TOKEN")
}
