package backendapp

import (
	"context"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
)

func (a *githubTaskActivityAdapter) LoadPRInboxTaskState(ctx context.Context, ids []string) (map[string]taskmodels.PRInboxTaskState, error) {
	return a.repo.LoadPRInboxTaskState(ctx, ids)
}

func (a *githubTaskActivityAdapter) ListInboxItemSidecars(
	ctx context.Context,
	userID, workspaceID string,
	now time.Time,
) ([]taskmodels.InboxItemSidecar, error) {
	return a.repo.ListInboxItemSidecars(ctx, userID, workspaceID, now)
}
