package executor

import (
	"context"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (*mockRepository) UpdateExecutorProfileWithScriptIntent(context.Context, *models.ExecutorProfile, models.ExecutorProfileScriptIntent) error {
	return fmt.Errorf("executor profile script updates are unsupported by the executor fixture")
}
