package repository

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/hierarchy"
)

type TaskHierarchyReader = hierarchy.TaskHierarchyReader
type TaskParentValidator = hierarchy.TaskParentValidator
type TaskHierarchyAdmission = hierarchy.TaskHierarchyAdmission

func WithTaskCreationParentValidator(ctx context.Context, validate TaskParentValidator) context.Context {
	return hierarchy.WithTaskCreationParentValidator(ctx, validate)
}
