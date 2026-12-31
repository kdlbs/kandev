package plugins

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// Browser data endpoints behind host.dataV1. Every request is authorized on its
// own: the signed-in viewer, the plugin's current status and read grants, the
// workspace, and each object's relationship to that workspace. Nothing is
// cached or subscribed server-side, so revoking access applies to the next read.
// An object outside the viewer's scope is reported exactly like a missing one.

const (
	dataResourceTasks    = "tasks"
	dataResourceSessions = "sessions"

	dataCodeDenied        = "denied"
	dataCodeUnavailable   = "unavailable"
	dataCodeInvalidCursor = "invalidCursor"

	dataResultOK = "ok"

	dataSelectedAgentPath = "/selected-agent"
	dataTasksPath         = "/tasks"
	dataOpenTargetPath    = "/open-target"
	dataViewOpen          = "open"
)

// DataViewSource is the part of the task service the browser data endpoints
// read through. Its methods apply their own workspace authorization.
type DataViewSource interface {
	AuthorizeWorkspaceAccess(ctx context.Context, workspaceID string) error
	GetTask(ctx context.Context, id string) (*models.Task, error)
	GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error)
	ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	ListTasksByWorkspace(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig bool) ([]*models.Task, int, error)
	ListWorkflows(ctx context.Context, workspaceID string, includeHidden bool) ([]*models.Workflow, error)
	BatchGetSessionsForTasks(ctx context.Context, taskIDs []string) (map[string][]*models.TaskSession, error)
	GetWorkflowStepSummary(ctx context.Context, stepID string) (string, int, error)
	ListWorkflowStepSummaries(ctx context.Context, workflowID string) ([]taskservice.WorkflowStepSummary, error)
	TaskForegroundActivityForSessions(sessions []*models.TaskSession) v1.ForegroundActivity
}

// SetDataViewSource wires the browser data endpoints. Without it they answer
// unavailable.
func (s *Service) SetDataViewSource(source DataViewSource) { s.dataViews = source }

type dataStatus struct {
	AgentLabel string `json:"agentLabel"`
	State      string `json:"state"`
}

func registerDataViewRoutes(api *gin.RouterGroup, ctrl *Controller) {
	group := api.Group("/:id/data/v1")
	group.GET(dataSelectedAgentPath, ctrl.dataSelectedAgent)
	group.GET(dataTasksPath, ctrl.dataTasks)
	group.GET("/sessions", ctrl.dataSessions)
	group.GET(dataOpenTargetPath, ctrl.dataOpenTarget)
}

// dataRequest is one authorized data read.
type dataRequest struct {
	source      DataViewSource
	userID      string
	synthetic   bool
	pluginID    string
	generation  int64
	workspaceID string
}

// authorizeData writes the refusal itself and returns false when the viewer,
// the plugin's grants or the workspace do not allow the read.
func (c *Controller) authorizeData(ctx *gin.Context, resources ...string) (dataRequest, bool) {
	if !uiPrivate(ctx) {
		return dataRequest{}, false
	}
	identity, _ := authn.FromGin(ctx)
	if _, external := authn.ExternalAgentFromGin(ctx); external {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return dataRequest{}, false
	}
	source := c.svc.dataViews
	if source == nil {
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		return dataRequest{}, false
	}
	workspaceID := ctx.Query("workspace_id")
	if workspaceID == "" {
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return dataRequest{}, false
	}
	if err := source.AuthorizeWorkspaceAccess(ctx.Request.Context(), workspaceID); err != nil {
		if dataAbsent(err) {
			dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		} else {
			dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		}
		return dataRequest{}, false
	}
	request := dataRequest{
		source: source, userID: identity.UserID, synthetic: identity.Synthetic,
		pluginID: ctx.Param("id"), workspaceID: workspaceID,
	}
	record, err := c.svc.Get(request.pluginID)
	switch {
	case err == nil && record.Status == StatusActive && canReadAll(record.Capabilities, resources):
		request.generation = conversationGeneration(record.InstalledAt)
	case c.cardMayRead(ctx, request, resources):
	default:
		dataFail(ctx, http.StatusForbidden, dataCodeDenied)
		return dataRequest{}, false
	}
	return request, true
}

func canReadAll(capabilities manifest.Capabilities, resources []string) bool {
	for _, resource := range resources {
		if !capabilities.CanRead(resource) {
			return false
		}
	}
	return true
}

// cardMayRead is everything a chat card can read: the viewer's selected chat
// status, and, for a card the viewer allowed to read tasks, the open task list
// and the check that gates opening one of those tasks. Nothing else.
func (c *Controller) cardMayRead(ctx *gin.Context, request dataRequest, resources []string) bool {
	if c.svc.cards == nil || request.synthetic && !c.svc.cardsLocalAllowed {
		return false
	}
	viewer := Author{UserID: request.userID, Synthetic: request.synthetic, WorkspaceID: request.workspaceID}
	path := ctx.FullPath()
	switch {
	case strings.HasSuffix(path, dataSelectedAgentPath):
		return len(resources) == 1 && resources[0] == dataResourceSessions &&
			c.svc.cards.Serves(viewer, request.pluginID)
	case strings.HasSuffix(path, dataTasksPath) && ctx.Query("view") == dataViewOpen,
		strings.HasSuffix(path, dataOpenTargetPath) && ctx.Query("session_id") == "":
		return c.svc.cards.Reads(viewer, request.pluginID, cardDataTasks)
	}
	return false
}

func dataFail(ctx *gin.Context, status int, code string) {
	ctx.AbortWithStatusJSON(status, gin.H{"code": code})
}

func dataValue(ctx *gin.Context, value any) {
	ctx.JSON(http.StatusOK, gin.H{"value": value})
}

// dataAbsent reports errors that mean "not there for this viewer".
func dataAbsent(err error) bool {
	return errors.Is(err, taskservice.ErrForbidden) ||
		errors.Is(err, taskrepo.ErrWorkspaceNotFound) ||
		errors.Is(err, taskrepo.ErrTaskNotFound) ||
		errors.Is(err, models.ErrTaskSessionNotFound)
}

// task returns the task only when it belongs to the requested workspace.
func (r dataRequest) task(ctx context.Context, taskID string) (*models.Task, error) {
	if taskID == "" {
		return nil, nil
	}
	task, err := r.source.GetTask(ctx, taskID)
	if err != nil {
		if dataAbsent(err) {
			return nil, nil
		}
		return nil, err
	}
	if task == nil || task.WorkspaceID != r.workspaceID {
		return nil, nil
	}
	return task, nil
}

// session returns a session and its task only when both belong to the workspace.
func (r dataRequest) session(ctx context.Context, sessionID string) (*models.TaskSession, *models.Task, error) {
	if sessionID == "" {
		return nil, nil, nil
	}
	session, err := r.source.GetTaskSession(ctx, sessionID)
	if err != nil {
		if dataAbsent(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	if session == nil {
		return nil, nil, nil
	}
	task, err := r.task(ctx, session.TaskID)
	if err != nil || task == nil {
		return nil, nil, err
	}
	return session, task, nil
}

// ownsChat reports whether an ordinary quick chat is the viewer's own. Chats
// record their creator as a hash in the external ID. A chat without that record
// cannot be attributed, so it counts only when authentication is off and there
// is a single user.
func (r dataRequest) ownsChat(task *models.Task) bool {
	if !taskservice.IsRestorableQuickChatTask(task) || task.ArchivedAt != nil {
		return false
	}
	if configMode, _ := task.Metadata["config_mode"].(bool); configMode {
		return false
	}
	if _, mine := taskservice.QuickChatCreationIDForPrincipal(r.userID, task.ExternalID); mine {
		return true
	}
	return r.synthetic && taskservice.QuickChatCreationIDFromExternalID(task.ExternalID) == ""
}

// dataSelectedAgent reports the status of the chat the viewer has selected. The
// browser names the session; there is no fallback to any other session.
func (c *Controller) dataSelectedAgent(ctx *gin.Context) {
	request, ok := c.authorizeData(ctx, dataResourceSessions)
	if !ok {
		return
	}
	session, task, err := request.session(ctx.Request.Context(), ctx.Query("session_id"))
	if err != nil {
		dataFail(ctx, http.StatusServiceUnavailable, dataCodeUnavailable)
		return
	}
	if session == nil || !request.ownsChat(task) {
		dataValue(ctx, nil)
		return
	}
	dataValue(ctx, dataStatus{AgentLabel: dataAgentLabel(session), State: dataState(session.State)})
}

func dataAgentLabel(session *models.TaskSession) string {
	for _, key := range []string{"name", "agent_display_name", "agent_name"} {
		if label, _ := session.AgentProfileSnapshot[key].(string); label != "" {
			return label
		}
	}
	return ""
}

func dataState(state models.TaskSessionState) string {
	switch state {
	case models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateIdle,
		models.TaskSessionStateWaitingForInput, models.TaskSessionStateCompleted,
		models.TaskSessionStateFailed, models.TaskSessionStateCancelled:
		return string(state)
	default:
		return "UNKNOWN"
	}
}
