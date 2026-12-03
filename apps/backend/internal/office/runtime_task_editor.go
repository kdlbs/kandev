package office

import (
	"context"
	"errors"
	"fmt"
	"strings"

	rt "github.com/kandev/kandev/internal/office/runtime"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type runtimeTaskEditor struct{ *Services }

func (e runtimeTaskEditor) EditOfficeTask(ctx context.Context, run rt.RunContext, id string, edit rt.TaskEdit) error {
	project, err := e.Repo.EditableTaskProject(ctx, run.WorkspaceID, id)
	if err != nil {
		return err
	}
	if e.TaskWriter == nil {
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
	if edit.Parent != nil {
		if *edit.Parent != "" {
			dest, err := e.Repo.EditableTaskProject(ctx, run.WorkspaceID, *edit.Parent)
			if err != nil {
				return err
			}
			if dest != project {
				return rt.ErrTaskOutOfScope
			}
		}
		fields = append(fields, "parent_id", "metadata")
	}
	_, err = e.TaskWriter.UpdateTask(ctx, id, &req)
	if errors.Is(err, repoerrors.ErrOfficeTaskEditScope) {
		return rt.ErrTaskOutOfScope
	}
	if errors.Is(err, taskservice.ErrInvalidParent) || errors.Is(err, taskservice.ErrTaskTitleTooLong) {
		return fmt.Errorf("%w: %w", rt.ErrInvalidTaskEdit, err)
	}
	if err == nil {
		e.Dashboard.PublishTaskEdit(ctx, id, fields...)
	}
	return err
}
