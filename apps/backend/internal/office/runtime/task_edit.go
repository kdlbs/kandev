package runtime

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

type TaskEditor interface {
	EditOfficeTask(context.Context, RunContext, string, TaskEdit) error
}

// TaskEdit distinguishes an omitted parent from an explicit detach.
type TaskEdit struct {
	Title  *string `json:"title,omitempty"`
	Parent *string `json:"parent,omitempty"`
}

var ErrInvalidTaskEdit = errors.New("invalid task update")

func (h *Handler) editTask(c *gin.Context) {
	run, _, ok := h.contextFromRequest(c)
	if !ok {
		return
	}
	var input TaskEdit
	if !bindClosedJSON(c, &input) {
		return
	}
	id := c.Param("id")
	err := h.actions.EditTask(c.Request.Context(), run, id, input)
	if err != nil {
		h.respondRuntimeError(c, run, CapabilityUpdateTask, "task", id, err)
		return
	}
	h.appendActionRunEvent(c.Request.Context(), run, CapabilityUpdateTask, "task", id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *Actions) EditTask(ctx context.Context, run RunContext, id string, input TaskEdit) error {
	if !run.Capabilities.CanUpdateTasks {
		return ErrCapabilityDenied
	}
	if run.AgentID == "" || run.WorkspaceID == "" || !run.CanMutateTask(id) {
		return ErrTaskOutOfScope
	}
	if input.Parent != nil && *input.Parent != "" && !run.CanMutateTask(*input.Parent) {
		return ErrTaskOutOfScope
	}
	if input.Title == nil && input.Parent == nil {
		return fmt.Errorf("%w: supply a title or a parent task ID (empty detaches)", ErrInvalidTaskEdit)
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) == "" {
		return fmt.Errorf("%w: title must not be blank", ErrInvalidTaskEdit)
	}
	if err := a.authorizeTaskWorkspace(ctx, run, id); err != nil {
		return err
	}
	if a.deps.TaskEditor == nil {
		return fmt.Errorf("%w: task editor", ErrRuntimeDependencyMissing)
	}
	return a.deps.TaskEditor.EditOfficeTask(ctx, run, id, input)
}

func taskUpdateLevel(c Capabilities) int {
	if c.CanUpdateTasks {
		return 2
	}
	if c.CanUpdateTaskStatus {
		return 1
	}
	return 0
}

// Permission replacement can also restore inherited status access by omitting the key.
func checkTaskUpdateGrant(caller, before, after Capabilities) error {
	level := taskUpdateLevel(after)
	if level > taskUpdateLevel(before) && level > taskUpdateLevel(caller) {
		return shared.ErrForbidden
	}
	return nil
}
