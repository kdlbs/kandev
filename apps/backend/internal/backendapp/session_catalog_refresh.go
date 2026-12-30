package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
)

func (a *lifecycleAdapter) CurrentCatalogSavedSource(ctx context.Context, profileID string) (string, error) {
	return a.mgr.CurrentCatalogSavedSource(ctx, profileID)
}

func (a *lifecycleAdapter) CatalogRefreshExecution(ctx context.Context, sessionID, savedSource string) (sessioncatalog.ExecutionEvidence, error) {
	return a.mgr.CatalogRefreshExecution(ctx, sessionID, savedSource)
}

func (a *lifecycleAdapter) DiscoverTaskCatalogCandidates(ctx context.Context, sessionID string, owner sessioncatalog.Owner) (sessioncatalog.TaskProbeReply, error) {
	return a.mgr.DiscoverTaskCatalogCandidates(ctx, sessionID, owner)
}
