package executor

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (*mockRepository) UpdateTaskGitHubIssue(context.Context, string, *models.TaskGitHubIssueLink) (*models.Task, error) {
	return nil, errors.New("issue mutations are not supported by this test repository")
}
