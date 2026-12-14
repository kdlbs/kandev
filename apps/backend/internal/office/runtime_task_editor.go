package office

import (
	"context"
	"errors"
	"fmt"
	"strings"

	rt "github.com/kdlbs/kandev/apps/backend/internal/office/runtime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type taskWriter interface {
	UpdateTask(context.Context, string, *taskservice.UpdateTaskRequest) (*models.Task, error)
}

type runtimeTaskEditor struct {
	project func(context.Context, string, string) (string, error)
	writer  taskWriter
	publish func(context.Context, string, ...string)
}

func (e runtimeTaskEditor) EditOfficeTask(ctx context.Context, run rt.RunContext, id string, edit rt.TaskEdit) error {
	project, err := e.project(ctx, run.WorkspaceID, id)
	if err != nil {
		return err
	}
	if e.writer == nil {
		return rt.ErrRuntimeDependencyMissing
	}
	req := taskservice.UpdateTaskRequest{
		OfficeEditScope: &models.OfficeTaskEditScope{WorkspaceID: run.WorkspaceID, ProjectID: project},
		ParentID:        edit.Parent,
	}
	var fields []string
	if edit.Title != nil {
		title := strings.TrimSpace(*edit.Title)
		req.Title = &title
		fields = append(fields, "title")
	}
	if edit.Parent != nil && *edit.Parent != "" {
		dest, err := e.project(ctx, run.WorkspaceID, *edit.Parent)
		if err != nil {
			return err
		}
		if dest != project {
			return rt.ErrTaskOutOfScope
		}
	}
	if edit.Parent != nil {
		fields = append(fields, "parent_id", "metadata")
	}
	_, err = e.writer.UpdateTask(ctx, id, &req)
	if errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
		return rt.ErrTaskOutOfScope
	}
	if errors.Is(err, taskservice.ErrInvalidParent) || errors.Is(err, taskservice.ErrTaskTitleTooLong) {
		return fmt.Errorf("%w: %w", rt.ErrInvalidTaskEdit, err)
	}
	if err == nil {
		e.publish(ctx, id, fields...)
	}
	return err
}
