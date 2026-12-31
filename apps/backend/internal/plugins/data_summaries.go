package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/task/models"
)

// Read-only task and session pages for host.dataV1, and the check that gates
// opening their core detail views.

const (
	dataPageSize    = 50
	dataTaskBatch   = 1000
	dataCursorBytes = 512
)

type dataTask struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	WorkflowID string `json:"workflowId"`
	StepID     string `json:"stepId"`
	Version    string `json:"version"`
}

type dataSession struct {
	ID         string `json:"id"`
	TaskID     string `json:"taskId"`
	AgentLabel string `json:"agentLabel"`
	State      string `json:"state"`
}

type dataPage[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}

// dataCursor is a position in one listing. Scope ties it to the viewer, plugin
// generation, workspace and filter. Revision ties it to the listing's
// membership and order, so a changed list restarts from page one.
type dataCursor struct {
	Scope    string `json:"s"`
	Revision string `json:"r"`
	Offset   int    `json:"o"`
}

func dataDigest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

// dataPaginate cuts one page from the full ordered list. ids identifies the
// membership and order of items.
func dataPaginate[T any](items []T, ids []string, scope, cursor string) (dataPage[T], bool) {
	revision := dataDigest(ids...)
	offset := 0
	if cursor != "" {
		if len(cursor) > dataCursorBytes {
			return dataPage[T]{}, false
		}
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		var decoded dataCursor
		if err != nil || json.Unmarshal(raw, &decoded) != nil || decoded.Scope != scope ||
			decoded.Revision != revision || decoded.Offset <= 0 || decoded.Offset >= len(items) {
			return dataPage[T]{}, false
		}
		offset = decoded.Offset
	}
	end := min(offset+dataPageSize, len(items))
	page := dataPage[T]{Items: append([]T{}, items[offset:end]...)}
	if end < len(items) {
		raw, err := json.Marshal(dataCursor{Scope: scope, Revision: revision, Offset: end})
		if err != nil {
			return dataPage[T]{}, false
		}
		page.Next = base64.RawURLEncoding.EncodeToString(raw)
	}
	return page, true
}

func (r dataRequest) scope(kind, filter string) string {
	return dataDigest(r.userID, r.pluginID, strconv.FormatInt(r.generation, 10), r.workspaceID, kind, filter)
}

func (r dataRequest) workflowTasks(ctx context.Context, workflowID string) ([]*models.Task, error) {
	var all []*models.Task
	for page := 1; ; page++ {
		tasks, total, err := r.source.ListTasksByWorkspace(
			ctx, r.workspaceID, workflowID, "", "", page, dataTaskBatch, "", false, false, false, false,
		)
		if err != nil {
			return nil, err
		}
		all = append(all, tasks...)
		if len(tasks) == 0 || len(all) >= total {
			return all, nil
		}
	}
}

func (c *Controller) dataTasks(ctx *gin.Context) {
	if ctx.Query("view") == dataViewOpen {
		c.dataOpenTasks(ctx)
		return
	}
	request, ok := c.authorizeData(ctx, dataResourceTasks)
	if !ok {
		return
	}
	workflowID := ctx.Query("workflow_id")
	var tasks []*models.Task
	if workflowID != "" {
		var err error
		// The listing is filtered by workspace and workflow together, so a
		// foreign workflow ID matches nothing.
		if tasks, err = request.workflowTasks(ctx.Request.Context(), workflowID); err != nil {
			dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
			return
		}
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Position != tasks[j].Position {
			return tasks[i].Position < tasks[j].Position
		}
		return tasks[i].ID < tasks[j].ID
	})
	items := make([]dataTask, 0, len(tasks))
	ids := make([]string, 0, len(tasks))
	for _, task := range tasks {
		if task == nil || task.WorkspaceID != request.workspaceID || task.WorkflowID != workflowID || task.IsEphemeral {
			continue
		}
		items = append(items, dataTask{
			ID: task.ID, Title: task.Title, WorkflowID: task.WorkflowID, StepID: task.WorkflowStepID,
			Version: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		})
		ids = append(ids, task.ID)
	}
	page, ok := dataPaginate(items, ids, request.scope(dataResourceTasks, workflowID), ctx.Query("cursor"))
	if !ok {
		dataFail(ctx, http.StatusBadRequest, dataCodeInvalidCursor)
		return
	}
	dataValue(ctx, page)
}

// visibleTask is a board task in the requested workspace. Ephemeral tasks
// (chats, runs) are not part of task listings or navigation.
func (r dataRequest) visibleTask(ctx context.Context, taskID string) (*models.Task, error) {
	task, err := r.task(ctx, taskID)
	if err != nil || task == nil || task.IsEphemeral {
		return nil, err
	}
	return task, nil
}

func (c *Controller) dataSessions(ctx *gin.Context) {
	request, ok := c.authorizeData(ctx, dataResourceTasks, dataResourceSessions)
	if !ok {
		return
	}
	taskID := ctx.Query("task_id")
	task, err := request.visibleTask(ctx.Request.Context(), taskID)
	if err != nil {
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		return
	}
	var sessions []*models.TaskSession
	if task != nil {
		if sessions, err = request.source.ListTaskSessions(ctx.Request.Context(), task.ID); err != nil {
			dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
			return
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		if !sessions[i].StartedAt.Equal(sessions[j].StartedAt) {
			return sessions[i].StartedAt.After(sessions[j].StartedAt)
		}
		return sessions[i].ID < sessions[j].ID
	})
	items := make([]dataSession, 0, len(sessions))
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session == nil || session.TaskID != taskID {
			continue
		}
		items = append(items, dataSession{
			ID: session.ID, TaskID: session.TaskID,
			AgentLabel: dataAgentLabel(session), State: dataState(session.State),
		})
		ids = append(ids, session.ID)
	}
	page, ok := dataPaginate(items, ids, request.scope(dataResourceSessions, taskID), ctx.Query("cursor"))
	if !ok {
		dataFail(ctx, http.StatusBadRequest, dataCodeInvalidCursor)
		return
	}
	dataValue(ctx, page)
}

// dataOpenTarget confirms that a task, and optionally one of its sessions, may
// be opened now. The browser navigates only after an "ok".
func (c *Controller) dataOpenTarget(ctx *gin.Context) {
	sessionID := ctx.Query("session_id")
	resources := []string{dataResourceTasks}
	if sessionID != "" {
		resources = append(resources, dataResourceSessions)
	}
	request, ok := c.authorizeData(ctx, resources...)
	if !ok {
		return
	}
	task, err := request.visibleTask(ctx.Request.Context(), ctx.Query("task_id"))
	if err != nil {
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		return
	}
	if task != nil && sessionID != "" {
		session, _, err := request.session(ctx.Request.Context(), sessionID)
		if err != nil {
			dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
			return
		}
		if session == nil || session.TaskID != task.ID {
			task = nil
		}
	}
	if task == nil {
		dataValue(ctx, dataCodeUnavailable)
		return
	}
	dataValue(ctx, dataResultOK)
}
