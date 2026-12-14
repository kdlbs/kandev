package backendapp

import (
	"context"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (a *githubTaskActivityAdapter) LoadPRInboxTaskState(ctx context.Context, ids []string) (map[string]taskmodels.PRInboxTaskState, error) {
	return a.repo.LoadPRInboxTaskState(ctx, ids)
}
