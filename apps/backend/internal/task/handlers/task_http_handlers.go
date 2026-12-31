package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/archivecascade"
	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/task/statussummary"
	usermodels "github.com/kandev/kandev/internal/user/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

type httpWorkspaceSourcesRequest struct {
	Sources             []json.RawMessage                    `json:"sources"`
	RepositoryPlacement service.WorkspaceRepositoryPlacement `json:"repository_placement,omitempty"`
	PreviewRevision     string                               `json:"preview_revision,omitempty"`
}

const taskDeleteConfirmationHeader = "X-Kandev-Task-Delete-Confirmation"

const archiveResponseWriteGrace = 5 * time.Second

type workspaceSourceJSON struct {
	Kind                string                            `json:"kind"`
	CheckoutOptions     *models.RepositoryCheckoutOptions `json:"checkout_options,omitempty"`
	RepositoryID        string                            `json:"repository_id"`
	LocalPath           string                            `json:"local_path"`
	GitHubURL           string                            `json:"github_url"`
	RemoteURL           string                            `json:"remote_url"`
	Provider            string                            `json:"provider"`
	ProviderHost        string                            `json:"provider_host"`
	ProviderScope       string                            `json:"provider_scope"`
	ProviderRepoID      string                            `json:"provider_repo_id"`
	ProviderOwner       string                            `json:"provider_owner"`
	ProviderName        string                            `json:"provider_name"`
	CheckoutSource      string                            `json:"checkout_source,omitempty"`
	ExpectedOrigin      string                            `json:"expected_origin,omitempty"`
	BaseBranch          string                            `json:"base_branch"`
	CheckoutBranch      string                            `json:"checkout_branch"`
	BranchPolicyID      string                            `json:"branch_policy_id"`
	PRNumber            int                               `json:"pr_number,omitempty"`
	DisplayName         string                            `json:"display_name"`
	FreshBranch         bool                              `json:"fresh_branch,omitempty"`
	NewBranchName       string                            `json:"new_branch_name,omitempty"`
	ConfirmDiscard      bool                              `json:"confirm_discard,omitempty"`
	ConsentedDirtyFiles []string                          `json:"consented_dirty_files,omitempty"`
}

func (h *TaskHandlers) httpAttachWorkspaceSources(c *gin.Context) {
	var body httpWorkspaceSourcesRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.Sources) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sources is required"})
		return
	}
	sources, err := parseHTTPWorkspaceSources(body.Sources)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, err := h.service.AttachWorkspaceSources(c.Request.Context(), service.AttachWorkspaceSourcesRequest{
		TaskID:              c.Param("id"),
		Sources:             sources,
		RepositoryPlacement: body.RepositoryPlacement,
		PreviewRevision:     body.PreviewRevision,
	})
	if err != nil {
		h.writeWorkspaceSourceError(c, err)
		return
	}
	if result.Changed {
		h.recordTaskRepositoryRecentUseAsync(c.Request.Context(), result.Task.WorkspaceID, result.AddedRepositoryIDs)
	}
	response := gin.H{"task_id": result.Task.ID, "repositories": result.Task.Repositories, "workspace_folders": result.Task.WorkspaceFolders, "workspace_path": result.WorkspacePath, "session_ids": result.SessionIDs}
	c.JSON(http.StatusOK, response)
}

func (h *TaskHandlers) httpPreviewWorkspaceSources(c *gin.Context) {
	var body httpWorkspaceSourcesRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(body.Sources) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sources is required"})
		return
	}
	sources, err := parseHTTPWorkspaceSources(body.Sources)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	preview, err := h.service.PreviewWorkspaceRepositoryPlacement(c.Request.Context(), c.Param("id"), sources, body.RepositoryPlacement)
	if err != nil {
		h.writeWorkspaceSourceError(c, err)
		return
	}
	c.JSON(http.StatusOK, preview)
}

func parseHTTPWorkspaceSources(raw []json.RawMessage) ([]service.WorkspaceSourceInput, error) {
	return parseHTTPWorkspaceSourcesWithFreshBranch(raw, false)
}

func parseHTTPTaskWorkspaceSources(raw []json.RawMessage) ([]service.WorkspaceSourceInput, error) {
	return parseHTTPWorkspaceSourcesWithFreshBranch(raw, true)
}

func parseHTTPWorkspaceSourcesWithFreshBranch(raw []json.RawMessage, allowFreshBranch bool) ([]service.WorkspaceSourceInput, error) {
	sources := make([]service.WorkspaceSourceInput, 0, len(raw))
	for _, item := range raw {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(item, &fields); err != nil {
			return nil, fmt.Errorf("source must be an object")
		}
		var kind string
		if err := json.Unmarshal(fields["kind"], &kind); err != nil {
			return nil, fmt.Errorf("source kind is required")
		}
		allowed := map[string]bool{"kind": true, "local_path": true}
		switch kind {
		case string(service.WorkspaceSourceRepository):
			for _, key := range []string{"repository_id", "remote_url", "github_url", "provider", "provider_host", "provider_scope", "provider_repo_id", "provider_owner", "provider_name", "checkout_options", "checkout_source", "expected_origin", "base_branch", "checkout_branch", "branch_policy_id", "pr_number"} {
				allowed[key] = true
			}
			if allowFreshBranch {
				for _, key := range []string{"fresh_branch", "new_branch_name", "confirm_discard", "consented_dirty_files"} {
					allowed[key] = true
				}
			}
		case string(service.WorkspaceSourceFolder):
			allowed["display_name"] = true
		default:
			return nil, fmt.Errorf("unsupported workspace source kind %q", kind)
		}
		for key := range fields {
			if !allowed[key] {
				return nil, fmt.Errorf("field %q is not allowed for %s source", key, kind)
			}
		}
		var source workspaceSourceJSON
		if err := json.Unmarshal(item, &source); err != nil {
			return nil, err
		}
		sources = append(sources, service.WorkspaceSourceInput{
			Kind:                service.WorkspaceSourceKind(source.Kind),
			CheckoutOptions:     source.CheckoutOptions,
			RepositoryID:        source.RepositoryID,
			LocalPath:           source.LocalPath,
			GitHubURL:           source.GitHubURL,
			RemoteURL:           source.RemoteURL,
			Provider:            source.Provider,
			ProviderHost:        source.ProviderHost,
			ProviderScope:       source.ProviderScope,
			ProviderRepoID:      source.ProviderRepoID,
			ProviderOwner:       source.ProviderOwner,
			ProviderName:        source.ProviderName,
			CheckoutSource:      source.CheckoutSource,
			ExpectedOrigin:      source.ExpectedOrigin,
			BaseBranch:          source.BaseBranch,
			CheckoutBranch:      source.CheckoutBranch,
			BranchPolicyID:      source.BranchPolicyID,
			PRNumber:            source.PRNumber,
			DisplayName:         source.DisplayName,
			FreshBranch:         source.FreshBranch,
			NewBranchName:       source.NewBranchName,
			ConfirmDiscard:      source.ConfirmDiscard,
			ConsentedDirtyFiles: source.ConsentedDirtyFiles,
		})
	}
	return sources, nil
}

func workspaceSourceHTTPStatus(err error) int {
	switch {
	case errors.Is(err, service.ErrInvalidWorkspaceSource):
		return http.StatusBadRequest
	case errors.Is(err, service.ErrInvalidWorkspaceRepositoryPlacement):
		return http.StatusBadRequest
	case errors.Is(err, service.ErrWorkspaceSourcePreviewStale):
		return http.StatusConflict
	case errors.Is(err, service.ErrWorkspaceExpansionUnavailable):
		return http.StatusUnprocessableEntity
	case errors.Is(err, taskrepo.ErrTaskNotFound), errors.Is(err, taskrepository.ErrRepositoryNotFound), errors.Is(err, service.ErrTaskRepositoryNotFound):
		return http.StatusNotFound
	case errors.Is(err, service.ErrWorkspaceSourceConflict), errors.Is(err, service.ErrWorkspaceSourceActive):
		return http.StatusConflict
	case errors.Is(err, service.ErrUnsupportedWorkspaceSource), errors.Is(err, service.ErrWorkspaceSourceMaterialize):
		return http.StatusUnprocessableEntity
	default:
		return http.StatusInternalServerError
	}
}

func (h *TaskHandlers) writeWorkspaceSourceError(c *gin.Context, err error) {
	status := workspaceSourceHTTPStatus(err)
	if status == http.StatusInternalServerError {
		h.logger.Error("attach workspace sources failed", zap.Error(err))
		c.JSON(status, gin.H{"error": requestFailedMessage})
		return
	}
	c.JSON(status, taskErrorBody(err))
}

func (h *TaskHandlers) httpListTasks(c *gin.Context) {
	summary, ok := parseTaskListView(c)
	if !ok {
		return
	}
	tasks, err := h.service.ListTasks(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "tasks not found")
		return
	}
	taskDTOs, err := h.toTaskDTOsWithSessionInfo(c.Request.Context(), tasks)
	if err != nil {
		if !isRequestCancellation(c.Request.Context(), err) {
			h.logger.Error("failed to enrich tasks with status summaries", zap.Error(err))
		}
		handleNotFound(c, h.logger, err, "tasks not found")
		return
	}
	if summary {
		taskDTOs = dto.ProjectTaskListSummaries(taskDTOs)
	}
	c.JSON(http.StatusOK, dto.ListTasksResponse{
		Tasks: taskDTOs,
		Total: len(tasks),
	})
}

const maxListScopeIDs = 500

// scopeQueryIDs reads a repeatable query parameter: values are trimmed, empties
// dropped and duplicates removed; more than maxListScopeIDs distinct values is a
// 400 response (ok=false).
func scopeQueryIDs(c *gin.Context, key string) ([]string, bool) {
	seen := map[string]struct{}{}
	var ids []string
	for _, raw := range c.QueryArray(key) {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) > maxListScopeIDs {
		c.JSON(http.StatusBadRequest, gin.H{"error": key + ": at most 500 values allowed"})
		return nil, false
	}
	return ids, true
}

func (h *TaskHandlers) httpListTasksByWorkspace(c *gin.Context) {
	summary, ok := parseTaskListView(c)
	if !ok {
		return
	}
	page := 1
	pageSize := 50

	if p := c.Query("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if ps := c.Query("page_size"); ps != "" {
		if parsed, err := strconv.Atoi(ps); err == nil && parsed > 0 && parsed <= 100 {
			pageSize = parsed
		}
	}

	query := c.Query("query")
	sort := usermodels.TasksListApiSort(c.Query("sort"))
	workflowIDs, ok := scopeQueryIDs(c, "workflow_id")
	if !ok {
		return
	}
	repositoryIDs, ok := scopeQueryIDs(c, "repository_id")
	if !ok {
		return
	}
	includeArchived := c.Query("include_archived") == queryValueTrue
	onlyArchived := c.Query("only_archived") == queryValueTrue
	includeEphemeral := c.Query("include_ephemeral") == queryValueTrue
	onlyEphemeral := c.Query("only_ephemeral") == queryValueTrue
	excludeConfig := c.Query("exclude_config") == queryValueTrue
	commandPanelVisible := c.Query("command_panel_visible") == queryValueTrue
	if commandPanelVisible && (len(workflowIDs) != 1 || query != "") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "command panel listing requires a workflow and empty query"})
		return
	}

	tasks, total, err := h.service.ListTasksByWorkspaceScoped(c.Request.Context(), models.TaskListParams{
		WorkspaceID: c.Param("id"), WorkflowIDs: workflowIDs, RepositoryIDs: repositoryIDs, Query: query,
		Page: page, PageSize: pageSize, Sort: sort, IncludeArchived: includeArchived,
		IncludeEphemeral: includeEphemeral, OnlyEphemeral: onlyEphemeral, ExcludeConfig: excludeConfig,
		OnlyArchived: onlyArchived, CommandPanelVisible: commandPanelVisible,
	})
	if err != nil {
		handleNotFound(c, h.logger, err, "tasks not found")
		return
	}

	taskDTOs, err := h.toTaskDTOsWithSessionInfo(c.Request.Context(), tasks)
	if err != nil {
		if !isRequestCancellation(c.Request.Context(), err) {
			h.logger.Error("failed to enrich tasks with session info", zap.Error(err))
		}
		handleNotFound(c, h.logger, err, "tasks not found")
		return
	}
	if summary {
		taskDTOs = dto.ProjectTaskListSummaries(taskDTOs)
	}

	c.JSON(http.StatusOK, dto.ListTasksResponse{
		Tasks: taskDTOs,
		Total: total,
	})
}

// buildTaskDTOsWithSessionInfo converts tasks to DTOs enriched with primary
// session IDs, session counts, review status, and the bounded task status
// summary. Session and executor lookups remain batched; missing summary rows
// are repaired lazily from the same batch-loaded authoritative inputs.
func buildTaskDTOsWithSessionInfo(
	ctx context.Context,
	svc *service.Service,
	log *logger.Logger,
	activityProvider dto.ForegroundActivityProvider,
	taskParkedProvider dto.TaskParkedProvider,
	tasks []*models.Task,
) ([]dto.TaskDTO, error) {
	if len(tasks) == 0 {
		return []dto.TaskDTO{}, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	taskIDs := make([]string, len(tasks))
	for i, t := range tasks {
		taskIDs[i] = t.ID
	}
	// The summary revision fences repairs, so the bounded summaries are read
	// first and the session-summary projection is captured once, after that
	// revision. The single batch then backs both DTO construction and lazy
	// repair, matching the boot payload builder's ordering.
	statusSummaries, summaryErr := svc.GetTaskStatusSummaries(ctx, taskIDs)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if summaryErr != nil {
		log.Warn("failed to load task status summaries, using coarse task fields", zap.Error(summaryErr))
		statusSummaries = map[string]*statussummary.TaskStatusSummary{}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sessionObservationsByTask, err := svc.BatchGetTaskSessionSummaryObservations(ctx, taskIDs)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		return nil, err
	}
	sessionsByTask := taskSessionModelsFromSummaryObservations(sessionObservationsByTask)
	primarySessionInfoMap := primaryTaskSessionModelsFromSummaryObservations(sessionObservationsByTask)
	pendingActionsBySession, pendingErr := pendingActionsForInputCapableSessions(ctx, svc, sessionsByTask)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if pendingErr != nil {
		log.Warn("failed to load pending actions for task list, using empty map", zap.Error(pendingErr))
		pendingActionsBySession = map[string]models.TaskPendingAction{}
	}
	// The empty pending-action fallback is display-only: repairing from it would
	// persist a cleared pending action (or rebuild a missing summary without
	// one), so a pending-action read failure skips repair like the boot builder.
	if summaryErr == nil && pendingErr == nil {
		var reconcileErr error
		statusSummaries, reconcileErr = reconcileTaskStatusSummariesAfterRevision(
			ctx, svc, log, tasks, statusSummaries, sessionsByTask, pendingActionsBySession,
		)
		if reconcileErr != nil {
			return nil, reconcileErr
		}
	}
	// Stamp the authoritative per-task queued prompt count onto every summary.
	// The projector keeps the summary field fresh between list loads; this
	// fresh batch read is the initial-load backstop (e.g. after a restart the
	// projector may not have observed every queue mutation yet). Never
	// fabricate a summary here — a synthetic summary would make the frontend
	// treat summary fields as authoritative and hide the coarse fallbacks.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	queuedByTask, queuedErr := svc.CountPendingQueuedByTaskIDs(ctx, taskIDs)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if queuedErr != nil {
		log.Warn("failed to load queued prompt counts for task list, omitting badges", zap.Error(queuedErr))
	}
	// Dependency state is derived, never stored, so it is computed per read. One
	// batched call for the whole list: a per-task query would add a round trip
	// per card to every board load.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dependencyViews := svc.BuildDependencyViews(ctx, tasks)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	// Runner-mutability verdict is likewise derived, never stored, and must
	// not fan out per task.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runnerViews := svc.BuildRunnerMutabilityViews(ctx, tasks)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	result := make([]dto.TaskDTO, 0, len(tasks))
	for _, task := range tasks {
		sessions := sessionsByTask[task.ID]
		var primarySessionID *string
		for _, s := range sessions {
			if s.IsPrimary {
				id := s.ID
				primarySessionID = &id
				break
			}
		}
		var sessionCount *int
		if n := len(sessions); n > 0 {
			sessionCount = &n
		}
		si := extractSessionInfo(primarySessionInfoMap[task.ID])
		taskDTO := dto.FromTaskWithSessionInfo(
			task,
			primarySessionID,
			sessionCount,
			si.reviewStatus,
			si.executorID,
			si.executorProfileID,
			si.executorType,
			si.executorName,
			si.agentName,
			si.agentProfileID,
			si.workingDirectory,
			si.sessionState,
			dto.PendingActionPtr(si.sessionID, pendingActionsBySession),
		)
		taskDTO.TaskPendingAction = dto.TaskPendingActionPtr(sessions, pendingActionsBySession)
		dto.EnrichTaskForegroundActivity(&taskDTO, sessions, activityProvider)
		dto.EnrichTaskDependencies(&taskDTO, dependencyProjection(dependencyViews[task.ID]), task)
		dto.EnrichTaskRunnerMutability(&taskDTO, runnerMutabilityProjection(runnerViews[task.ID]))
		dto.EnrichTaskStatusSummary(&taskDTO, task.ID, statusSummaries)
		dto.EnrichTaskParkedProjection(&taskDTO, taskParkedProvider)
		if taskDTO.StatusSummary != nil {
			switch {
			case queuedErr != nil:
				// Counter failed: honor the documented no-badge fallback in the
				// response without persisting the cleared value.
				taskDTO.StatusSummary.QueuedPromptCount = 0
			case queuedByTask != nil:
				// Fresh per-task count from the queue store; the projector keeps
				// this field live between list loads, this batch read is the
				// authoritative initial-load backstop. See the comment above the
				// batch load.
				taskDTO.StatusSummary.QueuedPromptCount = queuedByTask[task.ID]
			}
		}
		result = append(result, taskDTO)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func reconcileTaskStatusSummariesAfterRevision(
	ctx context.Context,
	svc *service.Service,
	log *logger.Logger,
	tasks []*models.Task,
	statusSummaries map[string]*statussummary.TaskStatusSummary,
	sessionsByTask map[string][]*models.TaskSession,
	pendingBySession map[string]models.TaskPendingAction,
) (map[string]*statussummary.TaskStatusSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// The observation batch was captured after the summary revision read (see
	// the ordering in buildTaskDTOsWithSessionInfo), so the fence that requires
	// repair observations to postdate the revision holds without a second
	// projection read. A revision that advances after the fence is still
	// protected by the revision-gated summary write.
	reconciled, err := svc.ReconcileTaskStatusSummaries(ctx, tasks, sessionsByTask, pendingBySession, statusSummaries)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if err != nil {
		log.Warn("failed to reconcile task status summaries", zap.Error(err))
	}
	return reconciled, nil
}

func taskSessionModelsFromSummaryObservations(
	observations map[string][]*models.TaskSessionSummaryObservation,
) map[string][]*models.TaskSession {
	sessionsByTask := make(map[string][]*models.TaskSession, len(observations))
	for taskID, taskObservations := range observations {
		sessions := make([]*models.TaskSession, 0, len(taskObservations))
		for _, observation := range taskObservations {
			sessions = append(sessions, observation.ToTaskSession())
		}
		sessionsByTask[taskID] = sessions
	}
	return sessionsByTask
}

func primaryTaskSessionModelsFromSummaryObservations(
	observations map[string][]*models.TaskSessionSummaryObservation,
) map[string]*models.TaskSession {
	primaryByTask := make(map[string]*models.TaskSession, len(observations))
	for taskID, taskObservations := range observations {
		for _, observation := range taskObservations {
			if observation != nil && observation.IsPrimary {
				primaryByTask[taskID] = observation.ToTaskSession()
				break
			}
		}
	}
	return primaryByTask
}

type sessionInfoFields struct {
	sessionID         *string
	reviewStatus      models.ReviewStatus
	sessionState      *string
	executorID        *string
	executorProfileID *string
	executorType      *string
	executorName      *string
	agentName         *string
	agentProfileID    *string
	workingDirectory  *string
}

func extractSessionInfo(info *models.TaskSession) sessionInfoFields {
	var si sessionInfoFields
	if info == nil {
		return si
	}
	if info.ID != "" {
		val := info.ID
		si.sessionID = &val
	}
	si.reviewStatus = info.ReviewStatus
	if info.State != "" {
		val := string(info.State)
		si.sessionState = &val
	}
	if info.ExecutorID != "" {
		val := info.ExecutorID
		si.executorID = &val
	}
	if info.ExecutorProfileID != "" {
		val := info.ExecutorProfileID
		si.executorProfileID = &val
	}
	if info.ExecutorSnapshot != nil {
		if t, ok := info.ExecutorSnapshot["executor_type"].(string); ok && t != "" {
			si.executorType = &t
		}
		if n, ok := info.ExecutorSnapshot["executor_name"].(string); ok && n != "" {
			si.executorName = &n
		}
	}
	if info.AgentProfileSnapshot != nil {
		if name, ok := info.AgentProfileSnapshot["name"].(string); ok && name != "" {
			si.agentName = &name
		}
	}
	if info.AgentProfileID != "" {
		id := info.AgentProfileID
		si.agentProfileID = &id
	}
	if info.RepositorySnapshot != nil {
		if path, ok := info.RepositorySnapshot["path"].(string); ok && path != "" {
			si.workingDirectory = &path
		}
	}
	return si
}

func pendingActionsForInputCapableSessions(
	ctx context.Context,
	svc *service.Service,
	sessionsByTask map[string][]*models.TaskSession,
) (map[string]models.TaskPendingAction, error) {
	sessionIDs := make([]string, 0)
	for _, sessions := range sessionsByTask {
		for _, session := range sessions {
			if dto.IsInputCapableSession(session) {
				sessionIDs = append(sessionIDs, session.ID)
			}
		}
	}
	if len(sessionIDs) == 0 {
		return map[string]models.TaskPendingAction{}, nil
	}
	return svc.GetPendingActionsForSessions(ctx, sessionIDs)
}

func isInputCapableSession(session *models.TaskSession) bool {
	return session != nil && isInputCapableSessionState(session.State)
}

func isInputCapableSessionState(state models.TaskSessionState) bool {
	return state == models.TaskSessionStateRunning || state == models.TaskSessionStateWaitingForInput
}

func pendingActionPtr(
	sessionID *string,
	pendingActionsBySession map[string]models.TaskPendingAction,
) *string {
	if sessionID == nil {
		return nil
	}
	action, ok := pendingActionsBySession[*sessionID]
	if !ok {
		return nil
	}
	value := string(action)
	return &value
}

func pendingActionRevisionPtr(
	sessionID string,
	revisionsBySession map[string]models.PendingActionRevision,
) *models.PendingActionRevision {
	revision, ok := revisionsBySession[sessionID]
	if !ok {
		return nil
	}
	return &revision
}

type pendingActionProjectionReader func(
	context.Context,
	[]string,
) (map[string]models.TaskPendingAction, map[string]models.PendingActionRevision, error)

func (h *TaskHandlers) taskSessionDTO(ctx context.Context, session *models.TaskSession) dto.TaskSessionDTO {
	return h.taskSessionDTOWithPendingActions(ctx, session, h.service.GetPendingActionProjectionsForSessions)
}

func (h *TaskHandlers) taskSessionDTOForFullRead(
	ctx context.Context,
	session *models.TaskSession,
) dto.TaskSessionDTO {
	return h.taskSessionDTOWithPendingActions(
		ctx,
		session,
		h.service.GetPendingActionSnapshotProjectionsForSessions,
	)
}

func (h *TaskHandlers) taskSessionDTOWithPendingActions(
	ctx context.Context,
	session *models.TaskSession,
	read pendingActionProjectionReader,
) dto.TaskSessionDTO {
	result := dto.FromTaskSession(session)
	if reader, ok := any(h.repo).(dto.SessionRecoveryBlockProjectionReader); ok {
		if err := dto.EnrichSessionRecoveryBlocks(ctx, &result, session, reader); err != nil {
			h.logger.Warn("get task session recovery blocks failed",
				zap.String("session_id", session.ID), zap.Error(err))
		}
	}
	dto.EnrichCancellationPending(&result, h.cancellationPending)
	dto.EnrichRuntimeStorageHealth(&result, h.runtimeStorageHealth)
	dto.EnrichRecoverySummary(ctx, &result, h.recoverySummary)
	dto.EnrichParkedProjection(&result, h.parkedProjection)
	if session != nil && session.TaskEnvironmentID != "" {
		operation, runnerLive, recoveryErr := h.service.WorkspaceRecoveryProjection(ctx, session.TaskEnvironmentID)
		if recoveryErr != nil {
			h.logger.Warn("get task session workspace recovery projection failed",
				zap.String("session_id", session.ID), zap.Error(recoveryErr))
		} else {
			dto.EnrichWorkspaceRecovery(&result, operation, runnerLive)
		}
	}
	actions, revisions, err := read(
		ctx,
		[]string{session.ID},
	)
	if err != nil {
		h.logger.Warn("get task session pending action failed",
			zap.String("session_id", session.ID), zap.Error(err))
		return result
	}
	if isInputCapableSession(session) {
		result.PendingAction = pendingActionPtr(&session.ID, actions)
	}
	result.PendingActionRevision = pendingActionRevisionPtr(session.ID, revisions)
	return result
}

func (h *TaskHandlers) toTaskDTOsWithSessionInfo(ctx context.Context, tasks []*models.Task) ([]dto.TaskDTO, error) {
	return buildTaskDTOsWithSessionInfo(ctx, h.service, h.logger, h.foregroundActivity, h.taskParkedProjection, tasks)
}

func (h *TaskHandlers) httpGetTask(c *gin.Context) {
	task, err := h.service.GetTask(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task not found")
		return
	}
	dtos, err := buildTaskDTOsWithSessionInfo(c.Request.Context(), h.service, h.logger, h.foregroundActivity, h.taskParkedProjection, []*models.Task{task})
	if err != nil {
		h.logger.Error("failed to build task DTO with session info", zap.Error(err))
		c.JSON(http.StatusOK, dto.FromTask(task))
		return
	}
	c.JSON(http.StatusOK, dtos[0])
}

// httpGetArchiveSourceManifest exposes only durable archive-time evidence.
// Service authorization binds each decoded cleanup snapshot to its workspace.
func (h *TaskHandlers) httpGetArchiveSourceManifest(c *gin.Context) {
	manifest, err := h.service.GetArchiveSourceManifest(c.Request.Context(), c.Param("id"))
	if err != nil {
		if errors.Is(err, service.ErrTaskSourceManifestNotFound) {
			handleNotFound(c, h.logger, taskrepo.ErrTaskNotFound, "archive source manifest not found")
			return
		}
		handleNotFound(c, h.logger, err, "archive source manifest not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"worktrees": manifest})
}

func (h *TaskHandlers) httpListTaskSessions(c *gin.Context) {
	ctx := c.Request.Context()
	sessions, err := h.service.ListTaskSessionSummaryObservations(ctx, c.Param("id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task sessions not found")
		return
	}
	sessionDTOs, projectionErr := h.taskSessionSummariesWithPendingActions(ctx, sessions)
	if projectionErr != nil {
		h.logger.Error("get task session pending actions failed", zap.Error(projectionErr))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load task session pending actions"})
		return
	}
	ids := make([]string, 0, len(sessionDTOs))
	for _, summary := range sessionDTOs {
		ids = append(ids, summary.ID)
	}
	// Resolve the per-session tool_call counts so the frontend can render
	// the "ran N commands" segment without fetching every session's full
	// message list. Best-effort: a count failure leaves CommandCount at 0.
	if counts, cErr := h.repo.CountToolCallMessagesBySession(ctx, ids); cErr == nil {
		for i := range sessionDTOs {
			sessionDTOs[i].CommandCount = counts[sessionDTOs[i].ID]
		}
	} else {
		h.logger.Warn("count tool calls failed", zap.Error(cErr))
	}
	c.JSON(http.StatusOK, dto.ListTaskSessionSummariesResponse{
		Sessions: sessionDTOs,
		Total:    len(sessionDTOs),
	})
}

// httpEnsureTaskSession returns the task's existing primary/newest session if any,
// otherwise resolves the agent profile server-side and creates one (prepare or
// start, depending on the workflow step). Idempotent under concurrent calls.
func (h *TaskHandlers) httpEnsureTaskSession(c *gin.Context) {
	taskID := c.Param("id")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "task id is required"})
		return
	}
	resp, err := h.orchestrator.EnsureSession(c.Request.Context(), taskID)
	if err != nil {
		if errors.Is(err, models.ErrWorkspaceReuseUnsupported) {
			c.JSON(http.StatusConflict, gin.H{
				"error":       models.WorkspaceReuseUnsupportedMessage,
				"reason":      "workspace_reuse_unsupported",
				"recoverable": true,
				"retry":       models.WorkspaceReuseUnsupportedRetry,
			})
			return
		}
		handleNotFound(c, h.logger, err, "task not found")
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (h *TaskHandlers) httpGetTaskSession(c *gin.Context) {
	session, err := h.service.GetTaskSession(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}
	sessionDTO := h.taskSessionDTOForFullRead(c.Request.Context(), session)
	if reader, ok := h.repo.(interface {
		ListTaskSessionNotices(context.Context, string) ([]models.SessionNotice, error)
	}); ok {
		notices, err := reader.ListTaskSessionNotices(c.Request.Context(), session.ID)
		if err != nil {
			h.logger.Error("get task session notices failed", zap.String("session_id", session.ID), zap.Error(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get session notices"})
			return
		}
		sessionDTO.SessionNotices = notices
	}
	dto.EnrichForegroundActivity(&sessionDTO, h.foregroundActivity)
	writeConditionalTaskSessionResponse(c, dto.GetTaskSessionResponse{
		Session: sessionDTO,
	})
}

func writeConditionalTaskSessionResponse(c *gin.Context, response dto.GetTaskSessionResponse) {
	body, err := json.Marshal(response)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encode task session"})
		return
	}

	etag, err := taskSessionValidator(response)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encode task session"})
		return
	}
	c.Header("ETag", etag)
	c.Header("Cache-Control", "private, no-cache")
	if ifNoneMatch(c.Request.Header.Values("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		c.Writer.WriteHeaderNow()
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", body)
}

// taskSessionValidator hashes everything a client can show. Without a storage
// advisory nothing shows when storage was last observed, so that receipt does
// not invalidate the session. The tag is weak because such bodies can differ.
func taskSessionValidator(response dto.GetTaskSessionResponse) (string, error) {
	if health := response.Session.RuntimeStorageHealth; health != nil && !health.HasAdvisory() {
		quiet := *health
		quiet.ObservedAt, quiet.AgeSeconds = nil, 0
		quiet.PressureObservedAt, quiet.PressureAgeSeconds = nil, nil
		response.Session.RuntimeStorageHealth = &quiet
	}
	body, err := json.Marshal(response)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return `W/"` + hex.EncodeToString(digest[:]) + `"`, nil
}

func ifNoneMatch(values []string, etag string) bool {
	etag = strings.TrimPrefix(etag, "W/")
	for _, value := range values {
		for _, candidate := range strings.Split(value, ",") {
			candidate = strings.TrimSpace(candidate)
			if candidate == "*" {
				return true
			}
			candidate = strings.TrimPrefix(candidate, "W/")
			if candidate == etag {
				return true
			}
		}
	}
	return false
}

type dismissLastAgentErrorRequest struct {
	Stamp string `json:"stamp"`
}

func (h *TaskHandlers) httpDismissLastAgentError(c *gin.Context) {
	var req dismissLastAgentErrorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	session, err := h.service.DismissLastAgentError(c.Request.Context(), c.Param("id"), req.Stamp)
	if err != nil {
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}
	sessionDTO := h.taskSessionDTO(c.Request.Context(), session)
	dto.EnrichForegroundActivity(&sessionDTO, h.foregroundActivity)
	c.JSON(http.StatusOK, dto.GetTaskSessionResponse{
		Session: sessionDTO,
	})
}

type dismissTaskAttentionRequest struct {
	Stamp string `json:"stamp"`
}

// httpDismissTaskTurnError acknowledges exactly the observed task turn-error
// attention. Inline Chat and task-menu dismissal share this operation.
func (h *TaskHandlers) httpDismissTaskTurnError(c *gin.Context) {
	h.httpDismissTaskAttention(
		c,
		h.service.DismissTaskTurnError,
		service.ErrTurnErrorStale,
		service.ErrTurnErrorNotFound,
		service.ErrTurnErrorStampRequired,
		"turn error",
	)
}

func (h *TaskHandlers) httpDismissTaskInterruption(c *gin.Context) {
	h.httpDismissTaskAttention(
		c,
		h.service.DismissTaskInterruption,
		service.ErrTaskInterruptionStale,
		service.ErrTaskInterruptionNotFound,
		service.ErrTaskInterruptionStampRequired,
		"task interruption",
	)
}

func (h *TaskHandlers) httpDismissTaskAttention(
	c *gin.Context,
	dismiss func(context.Context, string, string) error,
	staleErr, notFoundErr, stampRequiredErr error,
	attentionName string,
) {
	var req dismissTaskAttentionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.Stamp) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "stamp is required"})
		return
	}
	err := dismiss(c.Request.Context(), c.Param("id"), req.Stamp)
	switch {
	case err == nil:
		c.JSON(http.StatusOK, gin.H{"dismissed": true})
	case errors.Is(err, staleErr):
		c.JSON(http.StatusConflict, gin.H{"error": attentionName + " stamp is stale"})
	case errors.Is(err, notFoundErr):
		c.JSON(http.StatusNotFound, gin.H{"error": attentionName + " not found"})
	case errors.Is(err, stampRequiredErr):
		c.JSON(http.StatusBadRequest, gin.H{"error": "stamp is required"})
	default:
		handleNotFound(c, h.logger, err, "task not found")
	}
}

type markSessionReadRequest struct {
	MessageID string `json:"message_id"`
}

// httpMarkSessionRead advances the session's Slack-style unread-divider read
// cursor to req.MessageID. A missing session is a 404; bad caller input
// (empty ids, an unknown message, or a message belonging to a different
// session — see service.ErrInvalidMarkSessionRead) is a 400; any other,
// unexpected failure (a repository/DB error) is logged and returned as a
// sanitized 500 rather than leaking the raw internal error to the caller.
func (h *TaskHandlers) httpMarkSessionRead(c *gin.Context) {
	var req markSessionReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	sessionID := c.Param("id")
	session, err := h.service.MarkSessionRead(c.Request.Context(), sessionID, req.MessageID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "task session not found"})
			return
		}
		if errors.Is(err, service.ErrInvalidMarkSessionRead) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.logger.Error("failed to mark session read",
			zap.String("session_id", sessionID),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark session read"})
		return
	}
	c.JSON(http.StatusOK, dto.MarkSessionReadResponse{
		SessionID:         session.ID,
		LastReadMessageID: session.LastReadMessageID,
	})
}

func (h *TaskHandlers) httpListSessionTurns(c *gin.Context) {
	sessionID := c.Param("id")
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session id is required"})
		return
	}
	// Per-user scoping: the caller must own the session's workspace.
	if err := h.service.AuthorizeSessionAccess(c.Request.Context(), sessionID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
		return
	}

	turns, err := h.repo.ListTurnsBySession(c.Request.Context(), sessionID)
	if err != nil {
		h.logger.Error("failed to list turns", zap.String("session_id", sessionID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list turns"})
		return
	}

	// Convert to DTO
	turnDTOs := make([]dto.TurnDTO, 0, len(turns))
	for _, turn := range turns {
		turnDTOs = append(turnDTOs, dto.FromTurn(turn))
	}

	c.JSON(http.StatusOK, dto.ListTurnsResponse{Turns: turnDTOs, Total: len(turnDTOs)})
}

func (h *TaskHandlers) httpApproveSession(c *gin.Context) {
	result, err := h.service.ApproveSession(c.Request.Context(), c.Param("id"))
	if err != nil {
		// Route not-found through the shared mapper so a per-user scoping
		// denial answers 404 like every other session route, rather than
		// surfacing as a 500 that distinguishes "yours" from "someone else's".
		handleNotFound(c, h.logger, err, "task session not found")
		return
	}

	resp := dto.ApproveSessionResponse{
		Success: true,
		Session: h.taskSessionDTO(c.Request.Context(), result.Session),
	}
	if result.WorkflowStep != nil {
		resp.WorkflowStep = dto.FromWorkflowStep(result.WorkflowStep)
	}
	c.JSON(http.StatusOK, resp)
}

func (h *TaskHandlers) httpGetWorkflowTaskCount(c *gin.Context) {
	if err := h.service.AuthorizeWorkflowAccess(c.Request.Context(), c.Param("id")); err != nil {
		handleNotFound(c, h.logger, err, "workflow not found")
		return
	}
	count, err := h.service.CountTasksByWorkflow(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.logger.Error("failed to count tasks by workflow", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count tasks"})
		return
	}
	c.JSON(http.StatusOK, dto.TaskCountResponse{TaskCount: count})
}

func (h *TaskHandlers) httpGetStepTaskCount(c *gin.Context) {
	if err := h.service.AuthorizeWorkflowStepAccess(c.Request.Context(), c.Param("id")); err != nil {
		handleNotFound(c, h.logger, err, "workflow step not found")
		return
	}
	count, err := h.service.CountTasksByWorkflowStep(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.logger.Error("failed to count tasks by step", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count tasks"})
		return
	}
	c.JSON(http.StatusOK, dto.TaskCountResponse{TaskCount: count})
}

type httpBulkMoveTasksRequest struct {
	SourceWorkflowID string   `json:"source_workflow_id"`
	SourceStepID     string   `json:"source_step_id,omitempty"`
	TargetWorkflowID string   `json:"target_workflow_id"`
	TargetStepID     string   `json:"target_step_id"`
	TaskIDs          []string `json:"task_ids,omitempty"`
}

func (h *TaskHandlers) httpBulkMoveTasks(c *gin.Context) {
	var body httpBulkMoveTasksRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if body.TargetWorkflowID == "" || body.TargetStepID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "target_workflow_id and target_step_id are required"})
		return
	}
	if len(body.TaskIDs) > 0 {
		h.httpBulkMoveSelectedTasks(c, body)
		return
	}
	if body.SourceWorkflowID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source_workflow_id, target_workflow_id, and target_step_id are required"})
		return
	}
	result, err := h.service.BulkMoveTasks(
		c.Request.Context(),
		body.SourceWorkflowID, body.SourceStepID,
		body.TargetWorkflowID, body.TargetStepID,
		wfmodels.StepTransitionActorHuman,
	)
	if err != nil {
		if handleBulkMoveError(c, err) {
			return
		}
		var approvals *service.ApprovalsPendingMoveError
		if errors.As(err, &approvals) || errors.Is(err, service.ErrWorkflowChangeConflict) ||
			errors.Is(err, workflowmove.ErrDestinationExecutorUnavailable) {
			handleSelectedMoveError(c, h.logger, err)
			return
		}
		h.logger.Error("failed to bulk move tasks", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to bulk move tasks"})
		return
	}
	c.JSON(http.StatusOK, dto.BulkMoveTasksResponse{MovedCount: result.MovedCount, MovedTaskIDs: result.MovedTaskIDs})
}

func (h *TaskHandlers) httpBulkMoveSelectedTasks(c *gin.Context, body httpBulkMoveTasksRequest) {
	result, err := h.service.BulkMoveSelectedTasks(
		c.Request.Context(),
		body.TaskIDs,
		body.TargetWorkflowID,
		body.TargetStepID,
		wfmodels.StepTransitionActorHuman,
	)
	if err != nil {
		if handleBulkMoveError(c, err) {
			return
		}
		handleSelectedMoveError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, dto.BulkMoveTasksResponse{MovedCount: result.MovedCount, MovedTaskIDs: result.MovedTaskIDs})
}

type httpTaskRepositoryInput struct {
	CheckoutOptions *models.RepositoryCheckoutOptions `json:"checkout_options,omitempty"`
	RepositoryID    string                            `json:"repository_id"`
	BaseBranch      string                            `json:"base_branch"`
	CheckoutBranch  string                            `json:"checkout_branch"`
	BranchPolicyID  string                            `json:"branch_policy_id,omitempty"`
	PRNumber        int                               `json:"pr_number,omitempty"`
	LocalPath       string                            `json:"local_path"`
	Name            string                            `json:"name"`
	DefaultBranch   string                            `json:"default_branch"`
	GitHubURL       string                            `json:"github_url"`
	RemoteURL       string                            `json:"remote_url"`
	Provider        string                            `json:"provider"`
	ProviderHost    string                            `json:"provider_host"`
	ProviderScope   string                            `json:"provider_scope"`
	ProviderRepoID  string                            `json:"provider_repo_id"`
	ProviderOwner   string                            `json:"provider_owner"`
	ProviderName    string                            `json:"provider_name"`
	CheckoutSource  string                            `json:"checkout_source,omitempty"`
	ExpectedOrigin  string                            `json:"expected_origin,omitempty"`

	// Fresh-branch flow (local executor only): when FreshBranch is true the
	// handler discards uncommitted changes in the local clone and creates
	// NewBranchName from BaseBranch after the task repository is persisted.
	// ConfirmDiscard must be true if the working tree is dirty; otherwise
	// the request is rejected with 409 + the dirty file list.
	// ConsentedDirtyFiles is the dirty-file list the UI showed the user;
	// the backend rejects with 409 if the live dirty set has any path
	// that wasn't on this list, protecting against silent loss of files
	// that became dirty between preflight and execution.
	FreshBranch         bool     `json:"fresh_branch,omitempty"`
	NewBranchName       string   `json:"new_branch_name,omitempty"`
	ConfirmDiscard      bool     `json:"confirm_discard,omitempty"`
	ConsentedDirtyFiles []string `json:"consented_dirty_files,omitempty"`
}

type httpCreateTaskRequest struct {
	WorkspaceID            string                                `json:"workspace_id"`
	WorkflowID             string                                `json:"workflow_id"`
	WorkflowStepID         string                                `json:"workflow_step_id"`
	WorkflowAgentOverrides map[string]string                     `json:"workflow_agent_overrides,omitempty"`
	Title                  string                                `json:"title"`
	Description            string                                `json:"description,omitempty"`
	AutoTitle              bool                                  `json:"auto_title,omitempty"`
	Autopilot              bool                                  `json:"autopilot,omitempty"`
	Priority               string                                `json:"priority,omitempty"`
	ExecutionGrade         string                                `json:"execution_grade,omitempty"`
	State                  *v1.TaskState                         `json:"state,omitempty"`
	Repositories           []httpTaskRepositoryInput             `json:"repositories,omitempty"`
	WorkspaceSources       *[]json.RawMessage                    `json:"workspace_sources,omitempty"`
	RepositoryIDs          []string                              `json:"repository_ids,omitempty"`
	Position               int                                   `json:"position,omitempty"`
	Metadata               map[string]interface{}                `json:"metadata,omitempty"`
	MCPServerIDs           []string                              `json:"mcp_server_ids,omitempty"`
	StartAgent             bool                                  `json:"start_agent,omitempty"`
	PrepareSession         bool                                  `json:"prepare_session,omitempty"`
	AgentProfileID         string                                `json:"agent_profile_id,omitempty"`
	BuiltinMCPPreferences  *mcpconfig.BuiltinCreationPreferences `json:"builtin_mcp_preferences,omitempty"`
	// AssigneeAgentProfileID names an Office agent instance to seat as the
	// task's runner at create time. Optional, and always workspace-scoped;
	// see service.ValidateAssigneeAgentProfile for eligibility rules.
	AssigneeAgentProfileID string                 `json:"assignee_agent_profile_id,omitempty"`
	ExecutorID             string                 `json:"executor_id,omitempty"`
	ExecutorProfileID      string                 `json:"executor_profile_id,omitempty"`
	PlanMode               bool                   `json:"plan_mode,omitempty"`
	Attachments            []v1.MessageAttachment `json:"attachments,omitempty"`
	ParentID               string                 `json:"parent_id,omitempty"`
	WorkspacePath          string                 `json:"workspace_path,omitempty"`
	BlockedBy              []string               `json:"blocked_by,omitempty"`
	RelatedTaskIDs         []string               `json:"related_task_ids,omitempty"`
	InitialWorkspaceLayout string                 `json:"initial_workspace_layout,omitempty"`
	// StartWhenUnblocked records the agent start as an intent consumed by
	// dependency resolution. nil derives it from StartAgent when BlockedBy is set.
	StartWhenUnblocked *bool  `json:"start_when_unblocked,omitempty"`
	ProjectID          string `json:"project_id,omitempty"`
	// OfficeDestination marks the workspace's canonical Office workflow when
	// no project_id is supplied. Internal-only.
	OfficeDestination bool `json:"-"`
	// RequireProjectWorkspaceValidation opts a trusted surface into the guarded
	// project membership check for create-time and insert-time races. The
	// external agent route sets it; the browser route keeps its existing path.
	RequireProjectWorkspaceValidation bool `json:"-"`
	// ExternalID is a caller-supplied identity used for create-idempotency
	// (docs/specs/tasks/requirements/external-id-idempotency.md).
	ExternalID string   `json:"external_id,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	// Office task-handoffs phase 5 — workspace policy. Optional; same
	// shape as the MCP create_task_kandev fields.
	WorkspaceMode         string `json:"workspace_mode,omitempty"`
	WorkspaceGroupID      string `json:"workspace_group_id,omitempty"`
	DefaultChildWorkspace string `json:"default_child_workspace,omitempty"`
	DefaultChildOrdering  string `json:"default_child_ordering,omitempty"`
}

type createTaskResponse struct {
	dto.TaskDTO
	TaskSessionID    string `json:"session_id,omitempty"`
	AgentExecutionID string `json:"agent_execution_id,omitempty"`
	AgentProfileID   string `json:"agent_profile_id,omitempty"`
	// Deduplicated and CreationComplete are required booleans (not
	// presence-only markers) on every create-idempotency outcome, per
	// docs/specs/tasks/requirements/external-id-idempotency.md. Deduplicated is true
	// for both Found outcomes. CreationComplete is false only for
	// Found-unsettled — every other outcome (including CreatedIdentityLost)
	// carries true, because the field means only "this task's required
	// synchronous setup finished", not "an agent is running".
	Deduplicated     bool `json:"deduplicated"`
	CreationComplete bool `json:"creation_complete"`
}

const (
	maxCreateTaskAttachments = 10
	maxAttachmentDataBytes   = 10 * 1024 * 1024 // 10 MB base64 string length cap
)

var allowedAttachmentTypes = map[string]struct{}{
	"image":    {},
	"audio":    {},
	"resource": {},
}

func encodeTaskLabels(labels []string) (string, error) {
	normalized := make([]string, 0, len(labels))
	seen := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		normalized = append(normalized, label)
	}
	if len(normalized) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func validateAttachments(items []v1.MessageAttachment) error {
	if len(items) > maxCreateTaskAttachments {
		return fmt.Errorf("too many attachments (max %d)", maxCreateTaskAttachments)
	}
	var totalSize int64
	var legacyTotalSize int
	for i, a := range items {
		typ := strings.TrimSpace(a.Type)
		if _, ok := allowedAttachmentTypes[typ]; !ok {
			return fmt.Errorf("attachment[%d] has unsupported type %q", i, typ)
		}
		if strings.TrimSpace(a.MimeType) == "" {
			return fmt.Errorf("attachment[%d] mime_type is required", i)
		}
		if !a.HasValidDeliveryMode() {
			return fmt.Errorf("attachment[%d] delivery_mode must be prompt or path", i)
		}
		if a.AttachmentID != "" {
			if a.Data != "" {
				return fmt.Errorf("attachment[%d] descriptors cannot include inline data", i)
			}
			if strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.MimeType) == "" {
				return fmt.Errorf("attachment[%d] descriptor name and mime_type are required", i)
			}
			if err := service.ValidateAttachmentSize(a.SizeBytes); err != nil {
				return fmt.Errorf("attachment[%d]: %w", i, err)
			}
			totalSize += a.SizeBytes
			continue
		}
		if len(a.Data) == 0 {
			return fmt.Errorf("attachment[%d] data is required", i)
		}
		if len(a.Data) > maxAttachmentDataBytes {
			return fmt.Errorf("attachment[%d] data exceeds size limit", i)
		}
		totalSize += int64(len(a.Data))
		legacyTotalSize += len(a.Data)
	}
	if legacyTotalSize > maxAttachmentDataBytes {
		return fmt.Errorf("total legacy attachment size exceeds limit")
	}
	if totalSize > service.MaxAttachmentBytes {
		return fmt.Errorf("total attachment size exceeds limit")
	}
	return nil
}

func (h *TaskHandlers) httpCreateTask(c *gin.Context) {
	var body httpCreateTaskRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		writeCreateRejection(c, http.StatusBadRequest, "invalid payload")
		return
	}
	// Resolve an existing identity before validating request-specific fields so
	// retries keep returning their original task when the payload has drifted.
	if body.ExternalID != "" {
		existing, found, err := h.service.FindTaskByExternalIDForCreate(c.Request.Context(), body.WorkspaceID, body.ExternalID)
		if err != nil {
			handleTaskCreateFailure(c, h.logger, err)
			return
		}
		if found {
			outcome := service.CreateTaskOutcomeFoundUnsettled
			if existing.ExternalIDSettledAt != nil {
				outcome = service.CreateTaskOutcomeFoundSettled
			}
			c.JSON(http.StatusOK, foundCreateTaskResponse(service.CreateTaskResult{Task: existing, Outcome: outcome}))
			return
		}
	}
	response, ok := h.executeTaskCreate(c, body)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, response)
}

// prepareCreateTaskInput validates and normalizes the caller-supplied create
// fields before the shared create sequence runs. It writes the surface error
// response and reports false on rejection.
func (h *TaskHandlers) prepareCreateTaskInput(
	c *gin.Context, body httpCreateTaskRequest,
) (httpCreateTaskRequest, string, []dto.TaskRepositoryInput, bool) {
	if body.Repositories != nil && body.RepositoryIDs != nil {
		writeCreateRejection(c, http.StatusBadRequest, "repositories and repository_ids cannot both be provided")
		return body, "", nil, false
	}
	if body.RepositoryIDs != nil {
		body.Repositories = make([]httpTaskRepositoryInput, len(body.RepositoryIDs))
		for index, repositoryID := range body.RepositoryIDs {
			body.Repositories[index].RepositoryID = repositoryID
		}
	}
	labels, err := encodeTaskLabels(body.Labels)
	if err != nil {
		h.logger.Error("failed to encode task labels", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to encode task labels"})
		return body, "", nil, false
	}
	if err := validateAttachments(body.Attachments); err != nil {
		writeCreateRejection(c, http.StatusBadRequest, err.Error())
		return body, "", nil, false
	}
	if body.WorkspaceID == "" {
		writeCreateRejection(c, http.StatusBadRequest, "workspace_id is required")
		return body, "", nil, false
	}
	if (body.StartAgent || body.PrepareSession) && body.AgentProfileID == "" {
		writeCreateRejection(c, http.StatusBadRequest, "agent_profile_id is required to start agent")
		return body, "", nil, false
	}
	repos, ok := convertCreateTaskRepositories(c, body.Repositories)
	if !ok {
		return body, "", nil, false
	}
	body, ok = normalizeCreateMetadata(c, body)
	if !ok {
		return body, "", nil, false
	}
	return body, labels, repos, true
}

func normalizeCreateMetadata(c *gin.Context, body httpCreateTaskRequest) (httpCreateTaskRequest, bool) {
	if body.AgentProfileID != "" {
		if body.Metadata == nil {
			body.Metadata = make(map[string]interface{})
		}
		body.Metadata[models.MetaKeyAgentProfileID] = body.AgentProfileID
	}
	if body.ExecutorProfileID != "" {
		if body.Metadata == nil {
			body.Metadata = make(map[string]interface{})
		}
		body.Metadata[models.MetaKeyExecutorProfileID] = body.ExecutorProfileID
	}
	body.Title = strings.TrimSpace(body.Title)
	body.Description = strings.TrimSpace(body.Description)
	if body.StartAgent && len(body.Description) > models.MaxInitialPromptSubmissionBytes {
		writeCreateRejection(c, http.StatusBadRequest, "initial task prompt exceeds the maximum size")
		return body, false
	}
	body.AssigneeAgentProfileID = strings.TrimSpace(body.AssigneeAgentProfileID)
	return body, true
}

// executeTaskCreate runs the shared post-identity-lookup create sequence. It
// writes the surface's error response and reports false on failure; the caller
// writes its own success shape because the public external API projects fewer
// fields than the full REST DTO.
// writeTaskCreateError maps the shared create failure onto the active
// surface. The external API owns its public error shape; the REST routes keep
// their existing rejection markers and status mapping.
func (h *TaskHandlers) writeTaskCreateError(c *gin.Context, err error) {
	if isExternalCreateSurface(c) {
		h.writeExternalCreateFailure(c, err)
		return
	}
	if respondTaskCreateAttachmentError(c, err) {
		return
	}
	handleTaskCreateFailure(c, h.logger, err)
}

func (h *TaskHandlers) executeTaskCreate(c *gin.Context, body httpCreateTaskRequest) (createTaskResponse, bool) {
	body, labels, repos, ok := h.prepareCreateTaskInput(c, body)
	if !ok {
		return createTaskResponse{}, false
	}

	var workspaceSources *[]service.WorkspaceSourceInput
	if body.WorkspaceSources != nil {
		if body.Repositories != nil || strings.TrimSpace(body.WorkspacePath) != "" {
			writeCreateRejection(c, http.StatusBadRequest, "workspace_sources cannot be combined with repositories or workspace_path")
			return createTaskResponse{}, false
		}
		parsed, parseErr := parseHTTPTaskWorkspaceSources(*body.WorkspaceSources)
		if parseErr != nil {
			writeCreateRejection(c, http.StatusBadRequest, parseErr.Error())
			return createTaskResponse{}, false
		}
		workspaceSources = &parsed
	}

	// Office task-handoffs phase 5: resolve workspace policy from the
	// request + parent task, merge into Metadata, and remember it so the
	// post-create attach can record group membership / blocker chain.
	wsPolicy, policyErr := h.resolveWorkspacePolicy(c.Request.Context(), body)
	if policyErr != nil {
		writeCreateRejection(c, http.StatusBadRequest, policyErr.Error())
		return createTaskResponse{}, false
	}
	// Browser metadata is untrusted: the workspace approval snapshot cannot be
	// overridden from the request body. Authorized internal create paths set
	// the key on their own request metadata.
	if body.Metadata != nil {
		delete(body.Metadata, OfficeTaskApprovalMetadataKey)
	}
	metadata := wsPolicy.MergeMetadataBlock(body.Metadata)
	metadata, approvalErr := h.applyOfficeTaskApprovalDefault(c.Request.Context(), body.WorkspaceID, metadata)
	if approvalErr != nil {
		h.logger.Error("failed to read task completion approval policy", zap.Error(approvalErr))
		writeCreateRejection(c, http.StatusInternalServerError, "could not read task completion approval policy")
		return createTaskResponse{}, false
	}
	var deferredLaunch map[string]interface{}
	if body.StartAgent || body.PrepareSession {
		intent := "prepare"
		if body.StartAgent {
			intent = "start"
		}
		deferredLaunch = map[string]interface{}{
			"intent": intent, "agent_profile_id": body.AgentProfileID, "executor_id": body.ExecutorID,
			"executor_profile_id": body.ExecutorProfileID, "prompt": body.Description,
			"plan_mode":   body.PlanMode,
			"attachments": body.Attachments,
		}
	}

	if body.StartAgent && !isExternalCreateSurface(c) {
		if blocked := h.checkCreateStartReadiness(
			c.Request.Context(), body.WorkspaceID, body.WorkflowID, body.AgentProfileID,
			body.ExecutorProfileID, body.ExecutorID, body.WorkflowAgentOverrides,
		); blocked != nil {
			writeAgentReadinessBlockedHTTP(c, blocked)
			return createTaskResponse{}, false
		}
	}
	req := h.buildServiceCreateRequest(body, labels, metadata, wsPolicy, repos, deferredLaunch)
	req.WorkspaceSources = workspaceSources
	result, err := h.service.CreateTask(c.Request.Context(), req)
	if err != nil {
		h.writeTaskCreateError(c, err)
		return createTaskResponse{}, false
	}
	// Both Found outcomes have no side effects: skip every post-create step
	// below (workspace-policy attach, fresh-branch commit, session
	// prepare/start, last-used recording, PR association) and return the
	// existing task as-is. This is the data-loss guard's REST twin — the
	// steps below assume a task this request just created, and running them
	// against someone else's task would misapply policy or repository work
	// meant for the retry payload to a task that never asked for them.
	// Creation attachments follow the same rule: the insert transaction never
	// claims a retry upload for an existing task.
	if result.Outcome != service.CreateTaskOutcomeCreated {
		return foundCreateTaskResponse(result), true
	}
	task := result.Task

	freshInputs, freshRepos := body.Repositories, repos
	if workspaceSources != nil {
		freshInputs, freshRepos = workspaceSourceRepositoryInputs(*workspaceSources)
	}
	if !h.commitFreshBranch(c, task.ID, task.Title, body.WorkspaceID, freshInputs, freshRepos) {
		return createTaskResponse{}, false
	}

	taskDTO := dto.FromTask(task)
	response := createTaskResponse{TaskDTO: taskDTO, Deduplicated: false, CreationComplete: true}
	// Use the backend-resolved workflow step ID (from the created task) instead of the request's
	resolvedStepID := taskDTO.WorkflowStepID

	// Synchronous session preparation (create-sequence step 6, "required
	// synchronous post-create work") runs before settlement, not after — see
	// prepareTaskSession's doc comment for why. dispatch is nil unless a
	// start_agent create genuinely prepared a session; it is only ever acted
	// on below once settlement has succeeded.
	// A create that declared dependencies records its start as a
	// start-when-unblocked intent instead of launching now; dependency
	// resolution consumes it later.
	startWhenUnblocked := service.ResolveStartWhenUnblocked(&service.CreateTaskRequest{
		BlockedBy: body.BlockedBy, StartWhenUnblocked: body.StartWhenUnblocked,
	})
	response.StartWhenUnblocked = startWhenUnblocked

	// Blockers suppress the immediate launch regardless of start_when_unblocked:
	// that flag governs the deferred launch only, so `false` must not mean
	// "start the blocked task now".
	dispatch := h.prepareTaskSession(c, &response, taskDTO.ID, body, resolvedStepID,
		task.QueuedForStepID == "" && len(body.BlockedBy) == 0)

	// Settlement (create-sequence step 7): after all required synchronous
	// work above — including session prepare — and before any asynchronous
	// dispatch below.
	settled, survivor, settleErr := h.service.SettleExternalID(c.Request.Context(), task.ID, task.ExternalID)
	if settleErr != nil {
		if !isNotFound(settleErr) {
			h.logger.Error("failed to settle external_id", zap.String("task_id", task.ID), zap.Error(settleErr))
		}
		if isExternalCreateSurface(c) {
			h.writeExternalServiceError(c, settleErr)
		} else {
			handleNotFound(c, h.logger, settleErr, "task not created")
		}
		return createTaskResponse{}, false
	}
	if !settled {
		// CreatedIdentityLost: another actor released the identity while this
		// create was running. The task survives holding no external_id; per
		// the spec, no asynchronous work (session start, PR association) is
		// dispatched for it. Any session prepared above is not launched.
		return createTaskResponse{
			TaskDTO:          dto.FromTask(survivor),
			Deduplicated:     false,
			CreationComplete: true,
		}, true
	}

	h.recordTaskRepositoryRecentUseAsync(c.Request.Context(), taskDTO.WorkspaceID, taskRepositoryIDs(taskDTO.Repositories))
	h.dispatchTaskSession(c.Request.Context(), taskDTO.ID, taskDTO.Description, body, dispatch)
	h.recordTaskCreateLastUsed(c.Request.Context(), body, repos, workspaceSources)

	// Associate PR with task if any repository input contains a PR URL
	h.associatePRFromRepoInputs(taskDTO.ID, response.TaskSessionID, freshInputs)

	return response, true
}

// OfficeTaskApprovalMetadataKey snapshots the workspace task-completion
// approval policy on the task so later policy changes do not retrofit it.
const OfficeTaskApprovalMetadataKey = "office.require_human_approval"

// applyOfficeTaskApprovalDefault records the workspace default unless the
// caller supplied an explicit override. A policy read failure leaves the
// request without a snapshot, so the task keeps the pre-policy behavior.
func (h *TaskHandlers) applyOfficeTaskApprovalDefault(
	ctx context.Context, workspaceID string, metadata map[string]interface{},
) (map[string]interface{}, error) {
	if h.officeTaskPolicy == nil || workspaceID == "" {
		return metadata, nil
	}
	if _, overridden := metadata[OfficeTaskApprovalMetadataKey]; overridden {
		return metadata, nil
	}
	required, err := h.officeTaskPolicy.GetRequireApprovalForTaskCompletion(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read task completion approval policy: %w", err)
	}
	if !required {
		return metadata, nil
	}
	if metadata == nil {
		metadata = map[string]interface{}{}
	}
	metadata[OfficeTaskApprovalMetadataKey] = true
	return metadata, nil
}

func (h *TaskHandlers) buildServiceCreateRequest(
	body httpCreateTaskRequest, labels string, metadata map[string]interface{},
	wsPolicy service.WorkspacePolicy, repos []dto.TaskRepositoryInput,
	deferredLaunch map[string]interface{},
) *service.CreateTaskRequest {
	return &service.CreateTaskRequest{
		WorkspaceID:            body.WorkspaceID,
		WorkflowID:             body.WorkflowID,
		WorkflowStepID:         body.WorkflowStepID,
		WorkflowAgentOverrides: body.WorkflowAgentOverrides,
		AssigneeAgentProfileID: body.AssigneeAgentProfileID,
		// This is untrusted browser input, unlike the internal callers
		// (agent-created subtasks, onboarding, routines) that also populate
		// AssigneeAgentProfileID — only this HTTP path opts into create-time
		// validation of the named profile. Gating it inside
		// prepareTaskForCreation (rather than checking it here, before
		// CreateTask runs) means a duplicate external_id still short-circuits
		// to the existing task without re-validating this request's assignee.
		RequireAssigneeAgentProfileValidation: true,
		ExecutorID:                            body.ExecutorID,
		ExecutorProfileID:                     body.ExecutorProfileID,
		Title:                                 body.Title,
		Description:                           body.Description,
		AutoTitle:                             body.AutoTitle,
		Autopilot:                             body.Autopilot,
		Priority:                              body.Priority,
		ExecutionGrade:                        body.ExecutionGrade,
		State:                                 body.State,
		Repositories:                          convertTaskRepositories(body.Repositories != nil, repos),
		Position:                              body.Position,
		Metadata:                              metadata,
		MCPServerIDs:                          body.MCPServerIDs,
		Attachments:                           body.Attachments,
		BuiltinMCPPreferences:                 body.BuiltinMCPPreferences,
		DeferredLaunch:                        deferredLaunch,
		RecordAgentProfileRecentUse:           true,
		PlanMode:                              body.PlanMode,
		StartAgent:                            body.StartAgent,
		ParentID:                              body.ParentID,
		WorkspacePath:                         body.WorkspacePath,
		BlockedBy:                             body.BlockedBy,
		RelatedTaskIDs:                        body.RelatedTaskIDs,
		StartWhenUnblocked:                    body.StartWhenUnblocked,
		ProjectID:                             body.ProjectID,
		OfficeDestination:                     body.OfficeDestination,
		RequireProjectWorkspaceValidation:     body.RequireProjectWorkspaceValidation,
		Labels:                                labels,
		ExternalID:                            body.ExternalID,
		WorkspacePolicy:                       &wsPolicy,
		InitialWorkspaceLayout:                body.InitialWorkspaceLayout}
}

// respondTaskCreateAttachmentError maps a creation-attachment rejection to its
// HTTP response. It reports false for errors that are not attachment failures.
func respondTaskCreateAttachmentError(c *gin.Context, err error) bool {
	switch {
	case errors.Is(err, service.ErrAttachmentTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrAttachmentForbidden),
		errors.Is(err, service.ErrAttachmentNotFound),
		errors.Is(err, service.ErrAttachmentClaimConflict):
		c.JSON(http.StatusNotFound, gin.H{"error": "attachment not found"})
	case errors.Is(err, service.ErrAttachmentInvalid),
		errors.Is(err, service.ErrAttachmentTotalTooLarge),
		errors.Is(err, service.ErrTooManyAttachments):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		return false
	}
	return true
}

// foundCreateTaskResponse builds the response for either Found outcome: the
// existing task, deduplicated true, and creation_complete reflecting whether
// that task's own create had finished settling.
func foundCreateTaskResponse(result service.CreateTaskResult) createTaskResponse {
	return createTaskResponse{
		TaskDTO:          dto.FromTask(result.Task),
		Deduplicated:     true,
		CreationComplete: result.Outcome == service.CreateTaskOutcomeFoundSettled,
	}
}

// lookupTaskResponse is the by-external-id GET route's body: the task DTO
// plus creation_complete. Unlike createTaskResponse, it carries no
// deduplicated field — that flag is meaningful only relative to a create
// this request performed, and a lookup never creates anything.
type lookupTaskResponse struct {
	dto.TaskDTO
	CreationComplete bool `json:"creation_complete"`
}

// httpGetTaskByExternalID is the REST lookup route
// (docs/specs/tasks/system-design/external-id-idempotency.md, "REST — lookup"): a
// side-effect-free way to ask what holds an identity without risking a
// create. Returns the task whether settled or not, including archived tasks.
func (h *TaskHandlers) httpGetTaskByExternalID(c *gin.Context) {
	task, err := h.service.GetTaskByExternalID(c.Request.Context(), c.Param("id"), c.Query("external_id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task not found")
		return
	}
	c.JSON(http.StatusOK, lookupTaskResponse{
		TaskDTO:          dto.FromTask(task),
		CreationComplete: task.ExternalIDSettledAt != nil,
	})
}

// httpReleaseTaskExternalID is the REST release route
// (docs/specs/tasks/system-design/external-id-idempotency.md, "REST — release"): an
// operator action for an identity a human has determined is abandoned. Frees
// the identity without deleting or otherwise modifying the task. MUST NOT be
// called automatically in response to creation_complete:false — see "The one
// unsafe thing a caller can do".
func (h *TaskHandlers) httpReleaseTaskExternalID(c *gin.Context) {
	released, err := h.service.ReleaseTaskExternalID(c.Request.Context(), c.Param("id"), c.Query("external_id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task not found")
		return
	}
	if !released {
		c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *TaskHandlers) recordTaskCreateLastUsed(
	ctx context.Context,
	body httpCreateTaskRequest,
	repos []dto.TaskRepositoryInput,
	workspaceSources ...*[]service.WorkspaceSourceInput,
) {
	if h.taskCreateLastUsedRecorder == nil {
		return
	}
	patch := buildTaskCreateLastUsedPatch(body, repos, workspaceSources...)
	if err := h.taskCreateLastUsedRecorder.RecordTaskCreateLastUsed(ctx, patch); err != nil {
		h.logger.Warn("failed to record task-create last-used settings", zap.Error(err))
	}
}

func buildTaskCreateLastUsedPatch(
	body httpCreateTaskRequest,
	repos []dto.TaskRepositoryInput,
	workspaceSources ...*[]service.WorkspaceSourceInput,
) usermodels.TaskCreateLastUsed {
	patch := usermodels.TaskCreateLastUsed{
		AgentProfileID:    body.AgentProfileID,
		ExecutorProfileID: body.ExecutorProfileID,
	}
	if body.WorkspaceID != "" && body.WorkflowID != "" {
		patch.WorkflowIDsByWorkspace = map[string]string{body.WorkspaceID: body.WorkflowID}
	}
	if body.WorkspaceID != "" && len(workspaceSources) > 0 && workspaceSources[0] != nil {
		patch.WorkspaceSourcesByWorkspace = map[string][]usermodels.TaskCreateLastUsedSource{
			body.WorkspaceID: mapTaskCreateLastUsedSources(*workspaceSources[0]),
		}
	}
	for i, repo := range repos {
		if repo.RepositoryID == "" {
			continue
		}
		branch := taskCreateLastUsedBranch(body, i, repo)
		patch.RepositoryID = repo.RepositoryID
		patch.Branch = branch
		break
	}
	return patch
}

func mapTaskCreateLastUsedSources(
	sources []service.WorkspaceSourceInput,
) []usermodels.TaskCreateLastUsedSource {
	mapped := make([]usermodels.TaskCreateLastUsedSource, 0, len(sources))
	for _, source := range sources {
		mapped = append(mapped, usermodels.TaskCreateLastUsedSource{
			Kind:           string(source.Kind),
			RepositoryID:   source.RepositoryID,
			LocalPath:      source.LocalPath,
			GitHubURL:      source.GitHubURL,
			RemoteURL:      source.RemoteURL,
			Provider:       source.Provider,
			ProviderHost:   source.ProviderHost,
			ProviderScope:  source.ProviderScope,
			ProviderRepoID: source.ProviderRepoID,
			ProviderOwner:  source.ProviderOwner,
			ProviderName:   source.ProviderName,
			CheckoutSource: source.CheckoutSource,
			ExpectedOrigin: source.ExpectedOrigin,
			BaseBranch:     source.BaseBranch,
			CheckoutBranch: source.CheckoutBranch,
			BranchPolicyID: source.BranchPolicyID,
			PRNumber:       source.PRNumber,
			DisplayName:    source.DisplayName,
		})
	}
	return mapped
}

func taskCreateLastUsedBranch(
	body httpCreateTaskRequest,
	index int,
	repo dto.TaskRepositoryInput,
) string {
	if index < len(body.Repositories) && body.Repositories[index].FreshBranch {
		raw := body.Repositories[index]
		return firstNonEmpty(raw.BaseBranch, raw.CheckoutBranch)
	}
	return firstNonEmpty(repo.CheckoutBranch, repo.BaseBranch)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// commitFreshBranch wraps the post-CreateTask fresh-branch sequence: run the
// destructive checkout, compensate by deleting the task if it fails, then
// persist the rewritten BaseBranch onto the now-existing task. Returns false
// when an HTTP error response was already written.
func (h *TaskHandlers) commitFreshBranch(
	c *gin.Context,
	taskID, title, workspaceID string,
	inputs []httpTaskRepositoryInput,
	repos []dto.TaskRepositoryInput,
) bool {
	hasFresh := false
	for _, raw := range inputs {
		if raw.FreshBranch {
			hasFresh = true
			break
		}
	}
	if !hasFresh {
		// No fresh-branch opt-in — repos were already persisted by CreateTask,
		// so skip the destructive checkout and the DELETE+INSERT rewrite.
		return true
	}
	held, release, err := h.service.ReserveTaskPlacement(c.Request.Context(), taskID, workspaceID)
	if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		c.JSON(http.StatusConflict, gin.H{"error": "the task moved to another workspace before its branch was created"})
		return false
	}
	if err != nil {
		h.logger.Error("failed to reserve task for fresh branch", zap.String("task_id", taskID), zap.Error(err))
		h.rollbackFreshBranchTask(c.Request.Context(), taskID, workspaceID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare fresh branch"})
		return false
	}
	defer release()
	// The caller continues with its own context after the hold has ended.
	original := c.Request
	defer func() { c.Request = original }()
	c.Request = original.WithContext(held)
	task, err := h.service.GetTask(c.Request.Context(), taskID)
	if err != nil {
		h.logger.Error("failed to reload task repositories for fresh branch", zap.String("task_id", taskID), zap.Error(err))
		h.rollbackFreshBranchTask(c.Request.Context(), taskID, workspaceID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve task repository"})
		return false
	}
	if !h.applyFreshBranch(c, title, task, inputs, repos, task.Repositories) {
		h.rollbackFreshBranchTask(c.Request.Context(), taskID, workspaceID)
		return false
	}
	// Persist the rewritten BaseBranch (set by applyFreshBranch) onto the task.
	// applyFreshBranch already mutated the git repo, so we can't roll back —
	// but we must surface a 5xx so the caller knows the DB still references
	// the user's original fork point. Otherwise every subsequent session
	// resume would silently check out the old branch and abandon the new one.
	if err := h.service.ReplaceTaskRepositories(c.Request.Context(), taskID, workspaceID, convertToServiceRepos(repos)); err != nil {
		h.logger.Error("failed to persist fresh-branch base branch onto task",
			zap.String("task_id", taskID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "fresh branch was created but the task record could not be updated; please check the repository",
		})
		return false
	}
	return true
}

func (h *TaskHandlers) rollbackFreshBranchTask(ctx context.Context, taskID, workspaceID string) {
	if err := h.service.DeleteCreatedTask(ctx, taskID, workspaceID); err != nil {
		h.logger.Warn("failed to compensate by deleting task after fresh-branch failure",
			zap.String("task_id", taskID), zap.Error(err))
	}
}

// applyFreshBranch executes the fresh-branch flow for any local-executor
// repository inputs that opted in, resolving each repository from the ordered
// rows persisted on the new task. Mutates `repos[i].BaseBranch` to the
// newly-created branch on success so the persisted task uses it as the
// effective base branch on every session resume. Writes the appropriate
// HTTP error response and returns false on failure.
//
// When the caller doesn't supply NewBranchName, the backend generates a
// semantic name from the task title (matching the worktree executor's
// branch-naming) so the user only has to flip a switch.
func (h *TaskHandlers) applyFreshBranch(
	c *gin.Context,
	taskTitle string,
	task *models.Task,
	inputs []httpTaskRepositoryInput,
	repos []dto.TaskRepositoryInput,
	persisted []*models.TaskRepository,
) bool {
	ctx := c.Request.Context()
	for i, raw := range inputs {
		if !raw.FreshBranch {
			continue
		}
		if i >= len(persisted) || persisted[i] == nil || persisted[i].RepositoryID == "" {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve task repository"})
			return false
		}
		repositoryID := persisted[i].RepositoryID
		baseBranch := raw.BaseBranch
		if baseBranch == "" {
			// User didn't pick one — fall back to the repo's checked-out branch.
			baseBranch, _ = h.service.RepositoryCurrentBranch(ctx, repositoryID)
		}
		newBranch := resolveFreshBranchNameForTask(raw.NewBranchName, taskTitle, task, persisted[i])
		err := h.service.PerformFreshBranch(ctx, service.FreshBranchRequest{
			RepositoryID:        repositoryID,
			BaseBranch:          baseBranch,
			NewBranch:           newBranch,
			ConfirmDiscard:      raw.ConfirmDiscard,
			ConsentedDirtyFiles: raw.ConsentedDirtyFiles,
		})
		if err != nil {
			h.respondFreshBranchError(c, err)
			return false
		}
		repos[i].BaseBranch = newBranch
		repos[i].CheckoutBranch = ""
		repos[i].PreserveBaseBranch = true
	}
	return true
}

// resolveFreshBranchName returns the user-supplied branch name when present,
// otherwise generates one from the task title using the same semantic name +
// random-suffix scheme as the worktree executor. Returns an empty string only
// when both the raw name and the task title would produce nothing useful;
// PerformFreshBranch's sanitizeGitRef rejects that downstream.
func resolveFreshBranchName(rawNewBranch, taskTitle string) string {
	if name := strings.TrimSpace(rawNewBranch); name != "" {
		return name
	}
	return worktree.SemanticWorktreeName(taskTitle, worktree.SmallSuffix(3))
}

func resolveFreshBranchNameForTask(rawNewBranch, taskTitle string, task *models.Task, taskRepository *models.TaskRepository) string {
	if name := strings.TrimSpace(rawNewBranch); name != "" {
		return name
	}
	if task != nil && taskRepository != nil && taskRepository.BranchPolicyBranchTemplate != "" {
		branch, err := worktree.RenderTaskBranchName(worktree.BranchNameTemplateInput{
			Template: taskRepository.BranchPolicyBranchTemplate,
			TaskID:   task.ID,
			Title:    taskTitle,
			Ticket:   worktree.TicketForBranchName(task.Identifier, task.Metadata),
			Suffix:   worktree.SmallSuffix(3),
		})
		if err == nil {
			return branch
		}
	}
	return resolveFreshBranchName("", taskTitle)
}

func (h *TaskHandlers) respondFreshBranchError(c *gin.Context, err error) {
	var dirty *service.ErrDirtyWorkingTree
	if errors.As(err, &dirty) {
		c.JSON(http.StatusConflict, gin.H{
			"error":       "working tree has uncommitted changes",
			"dirty_files": dirty.DirtyFiles,
		})
		return
	}
	if errors.Is(err, service.ErrInvalidGitRef) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrFreshBranchCheckout) {
		// git checkout failure (e.g. branch already exists, base branch unknown).
		// Surface the underlying message — it tells the user what to fix.
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrPartialDiscard) {
		// Tracked files already gone, untracked survived. The user needs to
		// know they have lost work before retrying — never a generic 500.
		h.logger.Error("partial discard during fresh-branch", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "tracked changes were discarded but git clean failed; untracked files remain — inspect the repo before retrying",
			"partial": true,
		})
		return
	}
	h.logger.Error("fresh branch checkout failed", zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare fresh branch"})
}

// convertCreateTaskRepositories converts httpTaskRepositoryInput slice to dto.TaskRepositoryInput slice.
// Returns (nil, false) and writes a 400 response if any entry is missing both repository_id and local_path.
func convertCreateTaskRepositories(c *gin.Context, inputs []httpTaskRepositoryInput) ([]dto.TaskRepositoryInput, bool) {
	var repos []dto.TaskRepositoryInput
	for _, r := range inputs {
		if r.RepositoryID == "" && r.LocalPath == "" && r.RemoteURL == "" && r.GitHubURL == "" {
			writeCreateRejection(c, http.StatusBadRequest, "repository_id, local_path, or remote_url is required")
			return nil, false
		}
		repos = append(repos, dtoTaskRepositoryInput(r))
	}
	return repos, true
}

func dtoTaskRepositoryInput(r httpTaskRepositoryInput) dto.TaskRepositoryInput {
	return dto.TaskRepositoryInput{
		CheckoutOptions: r.CheckoutOptions,
		RepositoryID:    r.RepositoryID,
		BaseBranch:      r.BaseBranch,
		CheckoutBranch:  r.CheckoutBranch,
		BranchPolicyID:  r.BranchPolicyID,
		PRNumber:        r.PRNumber,
		LocalPath:       r.LocalPath,
		Name:            r.Name,
		DefaultBranch:   r.DefaultBranch,
		GitHubURL:       r.GitHubURL,
		RemoteURL:       r.RemoteURL,
		Provider:        r.Provider,
		ProviderHost:    r.ProviderHost,
		ProviderScope:   r.ProviderScope,
		ProviderRepoID:  r.ProviderRepoID,
		ProviderOwner:   r.ProviderOwner,
		ProviderName:    r.ProviderName,
		CheckoutSource:  r.CheckoutSource,
		ExpectedOrigin:  r.ExpectedOrigin,
	}
}

func workspaceSourceRepositoryInputs(sources []service.WorkspaceSourceInput) ([]httpTaskRepositoryInput, []dto.TaskRepositoryInput) {
	inputs := make([]httpTaskRepositoryInput, 0, len(sources))
	repos := make([]dto.TaskRepositoryInput, 0, len(sources))
	for _, source := range sources {
		if source.Kind != service.WorkspaceSourceRepository {
			continue
		}
		input := httpTaskRepositoryInput{
			CheckoutOptions:     source.CheckoutOptions,
			RepositoryID:        source.RepositoryID,
			LocalPath:           source.LocalPath,
			GitHubURL:           source.GitHubURL,
			RemoteURL:           source.RemoteURL,
			Provider:            source.Provider,
			ProviderHost:        source.ProviderHost,
			ProviderScope:       source.ProviderScope,
			ProviderRepoID:      source.ProviderRepoID,
			ProviderOwner:       source.ProviderOwner,
			ProviderName:        source.ProviderName,
			CheckoutSource:      source.CheckoutSource,
			ExpectedOrigin:      source.ExpectedOrigin,
			BaseBranch:          source.BaseBranch,
			CheckoutBranch:      source.CheckoutBranch,
			BranchPolicyID:      source.BranchPolicyID,
			PRNumber:            source.PRNumber,
			FreshBranch:         source.FreshBranch,
			NewBranchName:       source.NewBranchName,
			ConfirmDiscard:      source.ConfirmDiscard,
			ConsentedDirtyFiles: source.ConsentedDirtyFiles,
		}
		inputs = append(inputs, input)
		repos = append(repos, dtoTaskRepositoryInput(input))
	}
	return inputs, repos
}

// associatePRFromRepoInputs checks if any repository input contains a GitHub PR URL
// (e.g., github.com/owner/repo/pull/123) and fires the onTaskCreatedWithPR callback
// in a background goroutine to associate the PR with the newly created task.
func (h *TaskHandlers) associatePRFromRepoInputs(taskID, sessionID string, repos []httpTaskRepositoryInput) {
	if h.onTaskCreatedWithPR == nil {
		return
	}
	for _, r := range repos {
		if r.GitHubURL != "" && strings.Contains(r.GitHubURL, "/pull/") {
			prURL := r.GitHubURL
			branch := r.CheckoutBranch
			go h.onTaskCreatedWithPR(context.Background(), taskID, sessionID, prURL, branch)
			return // only one PR per task
		}
	}
}

// startAgentDispatch carries what dispatchTaskSession needs to launch the
// deferred agent start (create-sequence step 8) after settlement has
// succeeded. A nil *startAgentDispatch means there is nothing to dispatch —
// prepare-only, start_agent not requested, or prepare itself failed.
type startAgentDispatch struct {
	sessionID             string
	initialCreatePrompt   bool
	noInitialPrompt       bool
	quickChatInitialStart bool
}

func eligibleInitialCreatePrompt(body httpCreateTaskRequest) bool {
	return body.StartAgent && body.WorkflowStepID != "" && strings.TrimSpace(body.Description) != ""
}

// prepareTaskSession runs the create sequence's synchronous session-setup
// step (part of step 6, "required synchronous post-create work") — it MUST
// run, and be allowed to fail, before settlement (step 7). Only the
// resulting agent launch is asynchronous dispatch (step 8), which must run
// after settlement (docs/specs/tasks/system-design/external-id-idempotency.md,
// "Settlement call site (normative, per surface)": "the helper must expose
// preparation and dispatch separately so settlement can sit between them").
// A prior shape settled before calling this at all, which satisfied "no
// dispatch precedes settlement" too narrowly — a crash between settling and
// preparing would report creation_complete:true for a task whose session
// never got created, and a retry would never attempt session-prep again
// since Found outcomes skip all post-create work by design. Reordering fixes
// that: any failure or crash during prepare now leaves the row unsettled, so
// a retry correctly reports FoundUnsettled instead.
//
// A prepare failure (as opposed to a crash) is not itself fatal to task
// creation — matching the existing behavior for a request with no
// start_agent/prepare_session at all — so it is logged and the caller
// proceeds to settle normally; only a genuine crash before this call returns
// leaves the row unsettled.
func (h *TaskHandlers) prepareTaskSession(
	c *gin.Context,
	response *createTaskResponse,
	taskID string,
	body httpCreateTaskRequest,
	resolvedStepID string,
	canLaunch bool,
) *startAgentDispatch {
	if !canLaunch || h.orchestrator == nil || body.AgentProfileID == "" {
		return nil
	}
	if body.PrepareSession && !body.StartAgent {
		// Prepare-only: no follow-up start is coming, so DeferredStart is
		// intentionally omitted — a passthrough profile should be eagerly
		// upgraded to a full launch here so the terminal has a PTY to attach to.
		// (Contrast the start_agent branch below, which sets DeferredStart=true.)
		resp, err := h.orchestrator.LaunchSession(c.Request.Context(), &orchestrator.LaunchSessionRequest{
			InitialPromptPreview: models.NewInitialPromptPreview(strings.TrimSpace(body.Description), body.Attachments),
			TaskID:               taskID,
			Intent:               orchestrator.IntentPrepare,
			AgentProfileID:       body.AgentProfileID,
			ExecutorID:           body.ExecutorID,
			ExecutorProfileID:    body.ExecutorProfileID,
			WorkflowStepID:       resolvedStepID,
			LaunchWorkspace:      true,
		})
		if err != nil {
			h.logger.Error("failed to prepare session for task", zap.Error(err), zap.String("task_id", taskID))
		} else {
			response.TaskSessionID = resp.SessionID
			response.AgentProfileID = firstNonEmpty(resp.AgentProfileID, body.AgentProfileID)
		}
		return nil
	}
	if !body.StartAgent {
		return nil
	}
	return h.prepareStartAgentSession(c.Request.Context(), response, taskID, body, resolvedStepID)
}

// prepareStartAgentSession runs the synchronous half of a start_agent create:
// creates the session entry so the caller can return a session ID
// immediately, without launching the workspace (the deferred async start
// below handles that, avoiding a 30-60s block on remote executors).
func (h *TaskHandlers) prepareStartAgentSession(
	ctx context.Context,
	response *createTaskResponse,
	taskID string,
	body httpCreateTaskRequest,
	resolvedStepID string,
) *startAgentDispatch {
	submission, err := models.NewInitialPromptSubmission(
		strings.TrimSpace(body.Description), body.PlanMode, body.Attachments,
	)
	if err != nil {
		h.logger.Error("failed to capture initial task submission", zap.Error(err), zap.String("task_id", taskID))
		return nil
	}
	prepResp, err := h.orchestrator.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		InitialPromptPreview:    models.NewInitialPromptPreview(strings.TrimSpace(body.Description), body.Attachments),
		InitialPromptSubmission: submission,
		TaskID:                  taskID,
		Intent:                  orchestrator.IntentPrepare,
		AgentProfileID:          body.AgentProfileID,
		ExecutorID:              body.ExecutorID,
		ExecutorProfileID:       body.ExecutorProfileID,
		WorkflowStepID:          resolvedStepID,
		// The async IntentStartCreated dispatch below carries the prompt. Mark
		// this as a deferred start so a passthrough profile is not eagerly
		// launched here with an empty prompt (which would pre-empt that
		// prompt-bearing start).
		DeferredStart: true,
	})
	if err != nil {
		h.logger.Error("failed to prepare session for task", zap.Error(err), zap.String("task_id", taskID))
		return nil
	}
	sessionID := prepResp.SessionID
	response.TaskSessionID = sessionID
	// The follow-up start resolves workflow and dynamic-profile overrides. Do
	// not expose the requested profile as effective in this response; the async
	// launch records the profile returned by the successful start.
	if updatedTask, updateErr := h.service.UpdateTaskState(ctx, taskID, v1.TaskStateScheduling); updateErr != nil {
		h.logger.Warn("failed to mark task scheduling after preparing start session",
			zap.Error(updateErr),
			zap.String("task_id", taskID),
			zap.String("session_id", sessionID))
	} else {
		response.State = updatedTask.State
	}
	return &startAgentDispatch{
		sessionID: sessionID,
		// body.WorkflowStepID is the caller's original explicit selection.
		// resolvedStepID may have been inferred or normalized before this
		// helper runs, so it cannot establish the provenance required for the
		// initial creation-prompt path.
		initialCreatePrompt: eligibleInitialCreatePrompt(body),
	}
}

// dispatchTaskSession launches the agent asynchronously (create-sequence
// step 8). Callers MUST only invoke this after settlement has succeeded —
// dispatch is nil whenever there was nothing prepared to dispatch.
func (h *TaskHandlers) dispatchTaskSession(
	ctx context.Context,
	taskID, description string,
	body httpCreateTaskRequest,
	dispatch *startAgentDispatch,
) {
	if dispatch == nil {
		return
	}
	sessionID := dispatch.sessionID
	// Launch agent asynchronously so the HTTP request can return immediately.
	// The frontend will receive WebSocket updates when the agent actually starts.
	go func() {
		startCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.AgentLaunchTimeout)
		defer cancel()
		launchResp, err := h.orchestrator.LaunchSession(startCtx, &orchestrator.LaunchSessionRequest{
			TaskID:            taskID,
			Intent:            orchestrator.IntentStartCreated,
			SessionID:         sessionID,
			AgentProfileID:    body.AgentProfileID,
			Prompt:            description,
			SkipMessageRecord: false,
			PlanMode:          body.PlanMode,
			Attachments:       body.Attachments,
			// Normal creation transports the task description here and keeps
			// the workflow template's replacement semantics. Quick Chat sends
			// the user's explicit opening prompt through the same dispatcher.
			PromptIsTaskDescription: !dispatch.quickChatInitialStart,
			InitialCreatePrompt:     dispatch.initialCreatePrompt,
			NoInitialPrompt:         dispatch.noInitialPrompt,
			QuickChatInitialStart:   dispatch.quickChatInitialStart,
		})
		if err != nil {
			h.logger.Error("failed to start agent for task (async)", zap.Error(err), zap.String("task_id", taskID), zap.String("session_id", sessionID))
			return
		}
		if launchResp == nil || !launchResp.Success {
			h.logger.Warn("agent start returned no successful launch response",
				zap.String("task_id", taskID), zap.String("session_id", sessionID))
			return
		}
		h.logger.Info("agent started for task (async)",
			zap.String("task_id", taskID),
			zap.String("session_id", launchResp.SessionID),
			zap.String("execution_id", launchResp.AgentExecutionID))
		h.recordSuccessfulTaskCreateProfile(startCtx, launchResp.AgentProfileID)
	}()
}

func (h *TaskHandlers) recordSuccessfulTaskCreateProfile(ctx context.Context, profileID string) {
	if h.agentProfileRecentUseRecorder == nil || profileID == "" {
		return
	}
	if _, err := h.agentProfileRecentUseRecorder.RecordAgentProfileRecentUse(
		ctx,
		usermodels.AgentProfileRecentUseTaskCreate,
		profileID,
	); err != nil {
		h.logger.Warn("failed to record agent profile recent use after successful task launch",
			zap.String("profile_id", profileID), zap.Error(err))
	}
}

type httpUpdateTaskRequest struct {
	Title          *string                   `json:"title,omitempty"`
	Description    *string                   `json:"description,omitempty"`
	FlagNote       *string                   `json:"flag_note,omitempty"`
	Priority       *string                   `json:"priority,omitempty"`
	ExecutionGrade *string                   `json:"execution_grade,omitempty"`
	State          *v1.TaskState             `json:"state,omitempty"`
	Repositories   []httpTaskRepositoryInput `json:"repositories,omitempty"`
	Position       *int                      `json:"position,omitempty"`
	Metadata       map[string]interface{}    `json:"metadata,omitempty"`
	// ParentID nests the task under another task. "" clears the parent.
	ParentID *string `json:"parent_id,omitempty"`
	// AssigneeUserID sets the human assignee. "" unassigns.
	AssigneeUserID *string `json:"assignee_user_id,omitempty"`
}

type httpUpdateTaskPortForwardingRequest struct {
	Enabled *bool `json:"enabled"`
}

func (h *TaskHandlers) httpUpdateTaskPortForwarding(c *gin.Context) {
	var body httpUpdateTaskPortForwardingRequest
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || body.Enabled == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "enabled must be a boolean"})
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "enabled must be a boolean"})
		return
	}

	task, err := h.service.UpdateTaskMetadata(c.Request.Context(), c.Param("id"), map[string]interface{}{
		models.MetaKeyPortForwardingEnabled: *body.Enabled,
	})
	if err != nil {
		handleNotFound(c, h.logger, err, "task not updated")
		return
	}
	c.JSON(http.StatusOK, dto.FromTask(task))
}

func (h *TaskHandlers) httpUpdateTask(c *gin.Context) {
	var body httpUpdateTaskRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}

	// Convert repositories if provided
	var repos []dto.TaskRepositoryInput
	if body.Repositories != nil {
		for _, r := range body.Repositories {
			repos = append(repos, dto.TaskRepositoryInput{
				CheckoutOptions: r.CheckoutOptions,
				RepositoryID:    r.RepositoryID,
				BaseBranch:      r.BaseBranch,
				CheckoutBranch:  r.CheckoutBranch,
				BranchPolicyID:  r.BranchPolicyID,
				PRNumber:        r.PRNumber,
				LocalPath:       r.LocalPath,
				Name:            r.Name,
				DefaultBranch:   r.DefaultBranch,
				GitHubURL:       r.GitHubURL,
				RemoteURL:       r.RemoteURL,
				Provider:        r.Provider,
				ProviderHost:    r.ProviderHost,
				ProviderScope:   r.ProviderScope,
				ProviderRepoID:  r.ProviderRepoID,
				ProviderOwner:   r.ProviderOwner,
				ProviderName:    r.ProviderName,
				CheckoutSource:  r.CheckoutSource,
				ExpectedOrigin:  r.ExpectedOrigin,
			})
		}
	}

	// Trim strings like the controller did
	var title *string
	if body.Title != nil {
		trimmed := strings.TrimSpace(*body.Title)
		title = &trimmed
	}
	var description *string
	if body.Description != nil {
		trimmed := strings.TrimSpace(*body.Description)
		description = &trimmed
	}

	task, err := h.service.UpdateTaskAsHuman(c.Request.Context(), c.Param("id"), &service.UpdateTaskRequest{
		Title:          title,
		Description:    description,
		FlagNote:       body.FlagNote,
		Priority:       body.Priority,
		ExecutionGrade: body.ExecutionGrade,
		State:          body.State,
		Repositories:   convertTaskRepositories(body.Repositories != nil, repos),
		Position:       body.Position,
		Metadata:       body.Metadata,
		ParentID:       body.ParentID,
		AssigneeUserID: body.AssigneeUserID,
	})
	if err != nil {
		handleNotFound(c, h.logger, err, "task not updated")
		return
	}
	c.JSON(http.StatusOK, dto.FromTask(task))
}

func (h *TaskHandlers) httpDetachTask(c *gin.Context) {
	task, err := h.service.DetachTask(c.Request.Context(), c.Param("id"))
	if err != nil {
		handleNotFound(c, h.logger, err, "task not found")
		return
	}
	c.JSON(http.StatusOK, dto.FromTask(task))
}

type httpUpdateTaskRepositoryRequest struct {
	BaseBranch string `json:"base_branch"`
}

// httpUpdateTaskRepository handles PATCH /tasks/:id/repositories/:repo_id.
// Today it only mutates base_branch; future per-row fields can be added on
// httpUpdateTaskRepositoryRequest. Mirrors the WS / MCP paths through the
// same service method so all three surfaces stay in sync.
func (h *TaskHandlers) httpUpdateTaskRepository(c *gin.Context) {
	var body httpUpdateTaskRepositoryRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	taskRepo, err := h.service.UpdateRepositoryBaseBranch(c.Request.Context(), service.UpdateRepositoryBaseBranchRequest{
		TaskID:           c.Param("id"),
		TaskRepositoryID: c.Param("repo_id"),
		BaseBranch:       body.BaseBranch,
	})
	if err != nil {
		if isTaskRepositoryMissing(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		// Distinguish caller-fixable validation failures (required field
		// missing, unsafe ref name, …) from server-side faults (DB write
		// errors propagated up from the service). Anything that matches a
		// known validation message stays at 400; everything else escalates
		// to 500 so client retries don't mask backend regressions.
		if isValidationError(err) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		// Avoid echoing raw service errors on the 500 path — DB / IO
		// failures can carry connection strings, table names, or stack
		// traces. Log the detail server-side; return an opaque message.
		h.logger.Error("update task repository failed",
			zap.String("task_id", c.Param("id")),
			zap.String("repo_id", c.Param("repo_id")),
			zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update task repository"})
		return
	}
	c.JSON(http.StatusOK, taskRepo)
}

// isTaskRepositoryMissing also covers a task that left the caller's workspace.
func isTaskRepositoryMissing(err error) bool {
	return errors.Is(err, service.ErrTaskRepositoryNotFound) || errors.Is(err, repoerrors.ErrTaskNotFound)
}

// httpDetachTaskRepository handles DELETE /tasks/:id/repositories/:repo_id.
// It removes only the task attachment; files, branch, and pull requests stay.
func (h *TaskHandlers) httpDetachTaskRepository(c *gin.Context) {
	err := h.service.DetachTaskRepository(c.Request.Context(), c.Param("id"), c.Param("repo_id"))
	if err == nil {
		c.JSON(http.StatusOK, gin.H{"detached": true})
		return
	}
	if isTaskRepositoryMissing(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, service.ErrPrimaryTaskRepositoryRoot) || isValidationError(err) {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	h.logger.Error("detach task repository failed",
		zap.String("task_id", c.Param("id")),
		zap.String("repo_id", c.Param("repo_id")),
		zap.Error(err))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to detach task repository"})
}

type httpMoveTaskRequest struct {
	WorkflowID         string                                     `json:"workflow_id"`
	WorkflowStepID     string                                     `json:"workflow_step_id"`
	Position           int                                        `json:"position"`
	EntryOptions       *workflowmove.EntryOptions                 `json:"entry_options,omitempty"`
	WorkflowChange     *models.WorkflowChangeRequest              `json:"workflow_change,omitempty"`
	StepAgentProfileID *string                                    `json:"step_agent_profile_id,omitempty"`
	CompletionOverride *service.TaskCompletionMoveOverrideRequest `json:"completion_override,omitempty"`
}

// httpReorderStepTasksRequest is the frozen reorder request contract
// (REQ-TASKS-KANBAN-TASK-REORDERING-001.17): the step is the path parameter,
// so the body never repeats it, and the band is an explicit discriminator
// rather than inferred from the submitted ids.
type httpReorderStepTasksRequest struct {
	Band           string   `json:"band"`
	OrderedTaskIDs []string `json:"ordered_task_ids"`
}

func (h *TaskHandlers) httpReorderStepTasks(c *gin.Context) {
	var body httpReorderStepTasksRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_reorder"})
		return
	}
	result, err := h.service.ReorderStepTasks(c.Request.Context(), c.Param("id"), body.Band, body.OrderedTaskIDs)
	if err != nil {
		h.handleReorderStepTasksError(c, err, result)
		return
	}
	c.JSON(http.StatusOK, reorderStepTasksResponseBody(result))
}

// handleReorderStepTasksError maps a reorder failure to the frozen response
// shapes: step_changed carries the authoritative whole-step order the board
// reconciles to silently (REQ-TASKS-KANBAN-TASK-REORDERING-001.19);
// invalid_reorder carries no task list, since a malformed request implies
// nothing about the persisted order (REQ-TASKS-KANBAN-TASK-REORDERING-001.18).
func (h *TaskHandlers) handleReorderStepTasksError(c *gin.Context, err error, result *service.ReorderStepTasksResult) {
	switch {
	case isClientDisconnect(err):
		abortClientDisconnect(c)
	case errors.Is(err, taskrepository.ErrStepChanged):
		body := reorderStepTasksResponseBody(result)
		body["code"] = "step_changed"
		c.JSON(http.StatusConflict, body)
	case errors.Is(err, taskrepository.ErrInvalidReorder):
		c.JSON(http.StatusBadRequest, gin.H{"code": "invalid_reorder"})
	case isNotFound(err):
		c.JSON(http.StatusNotFound, gin.H{"error": "workflow step not found"})
	case service.IsForbidden(err):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	default:
		h.logger.Error("reorder step tasks failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "reorder failed"})
	}
}

func reorderStepTasksResponseBody(result *service.ReorderStepTasksResult) gin.H {
	entries := make([]gin.H, len(result.Tasks))
	for i, task := range result.Tasks {
		entries[i] = gin.H{"id": task.ID, "position": task.Position}
	}
	return gin.H{
		"workflow_step_id": result.WorkflowStepID,
		"revision":         result.Revision,
		"tasks":            entries,
	}
}

func (h *TaskHandlers) httpMoveTask(c *gin.Context) {
	var body httpMoveTaskRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if body.WorkflowID == "" || body.WorkflowStepID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflow_id and workflow_step_id are required"})
		return
	}
	result, err := h.service.MoveTaskWithOptions(
		c.Request.Context(), c.Param("id"),
		body.WorkflowID, body.WorkflowStepID, body.Position,
		service.MoveTaskOptions{
			AllowActivePrimarySession: true,
			StepHistoryActor:          wfmodels.StepTransitionActorHuman,
			EntryOptions:              body.EntryOptions,
			WorkflowChange:            body.WorkflowChange,
			StepAgentProfileID:        body.StepAgentProfileID,
			CompletionOverride:        body.CompletionOverride,
		},
	)
	if err != nil {
		if errors.Is(err, taskrepository.ErrTaskCompletionGateBlocked) ||
			errors.Is(err, taskrepository.ErrTaskCompletionCriteriaConflict) ||
			errors.Is(err, taskrepository.ErrTaskCompletionHumanConfirmationRequired) {
			h.handleCompletionGateError(c, err)
			return
		}
		handleSelectedMoveError(c, h.logger, err)
		return
	}

	response := dto.MoveTaskResponse{
		Task:                     dto.FromTask(result.Task),
		WorkflowEntryIdentity:    result.WorkflowEntryIdentity,
		WorkflowFocusDisposition: result.WorkflowFocusDisposition,
		MoveID:                   result.MoveID,
		EntryOptions:             result.EntryOptions,
	}
	if result.WorkflowStep != nil {
		response.WorkflowStep = dto.FromWorkflowStep(result.WorkflowStep)
	}
	c.JSON(http.StatusOK, response)
}

func (h *TaskHandlers) httpDeleteTask(c *gin.Context) {
	// WithoutCancel, not Background: a delete tears down worktrees, containers
	// and subtree rows, so it must survive the client navigating away — but
	// context.Background() also dropped the caller identity the auth middleware
	// attached, and an identity-free context reads as an internal caller, which
	// authorizes everything. WithoutCancel keeps the request's values and drops
	// only its cancellation.
	deleteCtx, cancel := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()), constants.TaskDeleteTimeout)
	defer cancel()
	taskID := c.Param("id")
	cascade := cascadeQueryParam(c)
	discardWorktreeChanges := discardWorktreeChangesQueryParam(c)
	mode := models.WorkspaceCleanupMode(c.Query("workspace_cleanup"))
	options := service.DeleteTaskOptions{DiscardWorktreeChanges: discardWorktreeChanges, WorkspaceCleanup: mode, AllowUnverifiedWorkspaceChanges: strings.EqualFold(c.Query("allow_unverified_workspace_changes"), "true")}
	deletedIDs := []string{taskID}
	err := h.service.WithTaskDeleteConfirmationOptions(
		deleteCtx, c.GetHeader(taskDeleteConfirmationHeader), taskID, cascade, options,
		func() error {
			if h.handoffSvc != nil {
				out, err := h.handoffSvc.DeleteTaskTreeWithOptions(deleteCtx, taskID, cascade, options)
				if out != nil {
					deletedIDs = out.ArchivedTaskIDs
				}
				return err
			}
			return h.service.DeleteTaskWithOptions(deleteCtx, taskID, options)
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrTaskDeletePreflightInvalid):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid workspace cleanup options"})
		case errors.Is(err, service.ErrTaskDeleteConfirmationRequired):
			c.JSON(http.StatusPreconditionRequired, gin.H{"error": "current task deletion preview is required"})
		case errors.Is(err, service.ErrTaskDeleteConfirmationIdentity):
			c.JSON(http.StatusUnauthorized, gin.H{"error": "task deletion confirmation requires an authenticated user"})
		case errors.Is(err, service.ErrTaskDeleteConfirmationExpired),
			errors.Is(err, service.ErrTaskDeleteConfirmationStale),
			errors.Is(err, service.ErrTaskDeleteConfirmationReplay),
			errors.Is(err, service.ErrTaskDeleteConfirmationMismatch):
			c.JSON(http.StatusConflict, gin.H{"error": "task deletion preview is no longer current"})
		case isCascadePostCommitError(err):
			if mode == models.WorkspaceCleanupRetain || options.AllowUnverifiedWorkspaceChanges {
				c.JSON(http.StatusOK, h.service.CommittedTaskDeletionResult(deleteCtx, deletedIDs, options))
				return
			}
			h.logger.Warn("task deleted but post-commit housekeeping failed",
				zap.String("task_id", taskID), zap.Error(err))
			c.JSON(http.StatusServiceUnavailable, gin.H{
				responseKeySuccess: false, responseKeyPending: true, "task_id": taskID,
			})
		default:
			handleNotFound(c, h.logger, err, "task not deleted",
				zap.String("task_id", taskID), zap.Bool("cascade", cascade))
		}
		return
	}
	if mode == models.WorkspaceCleanupRetain || options.AllowUnverifiedWorkspaceChanges {
		c.JSON(http.StatusOK, h.service.CommittedTaskDeletionResult(deleteCtx, deletedIDs, options))
		return
	}
	c.JSON(http.StatusOK, dto.SuccessResponse{Success: true})
}

func parseArchiveGuard(c *gin.Context) (*service.ArchiveTaskCurrentGuard, error) {
	workflow, hasWorkflow := c.GetQuery("expected_workflow_id")
	stamp, hasStamp := c.GetQuery("expected_updated_at")
	if !hasWorkflow && !hasStamp {
		return nil, nil
	}
	workflow = strings.TrimSpace(workflow)
	stamp = strings.TrimSpace(stamp)
	if workflow == "" || stamp == "" {
		return nil, errors.New("expected_workflow_id and expected_updated_at are required together")
	}
	updatedAt, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || updatedAt.IsZero() {
		return nil, errors.New("invalid expected_updated_at")
	}
	return &service.ArchiveTaskCurrentGuard{TaskID: c.Param("id"), WorkflowID: workflow, UpdatedAt: updatedAt}, nil
}

func (h *TaskHandlers) archiveRequestedTree(ctx context.Context, taskID string, cascade bool, guard *service.ArchiveTaskCurrentGuard) (*service.CascadeOutcome, error) {
	if guard == nil {
		return h.handoffSvc.ArchiveTaskTree(ctx, taskID, cascade)
	}
	task, err := h.service.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	guard.WorkspaceID = task.WorkspaceID
	return h.handoffSvc.ArchiveTaskTreeIfCurrent(ctx, taskID, cascade, *guard)
}

func (h *TaskHandlers) httpArchiveTask(c *gin.Context) {
	taskID := c.Param("id")
	guard, err := parseArchiveGuard(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if guard != nil && h.handoffSvc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "guarded archive unavailable"})
		return
	}
	// WithoutCancel, not Background: archiving cancels sessions and starts
	// cleanup, so it must survive the client navigating away — but
	// context.Background() also drops the request identity used by auth checks.
	archiveCtx, cancel := archivecascade.ContinuationContext(c.Request.Context())
	defer cancel()
	// Keep the final response writable without extending the archive work budget.
	deadline, _ := archiveCtx.Deadline()
	if err := http.NewResponseController(c.Writer).SetWriteDeadline(deadline.Add(archiveResponseWriteGrace)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.Warn("failed to set archive response write deadline", zap.Error(err))
	}
	if h.handoffSvc != nil {
		out, err := h.archiveRequestedTree(archiveCtx, taskID, cascadeQueryParam(c), guard)
		if err != nil {
			if errors.Is(err, repoerrors.ErrTaskVersionConflict) {
				c.JSON(http.StatusConflict, gin.H{"error": "task changed", "code": "task_version_conflict"})
				return
			}
			if !isCascadePostCommitError(err) {
				handleNotFound(c, h.logger, err, "task not archived")
				return
			}
			h.logger.Warn("task archived but post-commit housekeeping failed",
				zap.String("task_id", taskID), zap.Error(err))
			c.JSON(http.StatusServiceUnavailable, gin.H{
				responseKeySuccess: false,
				responseKeyPending: true,
				"task_id":          taskID,
			})
			return
		}
		response := gin.H{responseKeySuccess: true}
		if out != nil && len(out.ArchivedTaskIDs) == 0 && len(out.SkippedTaskIDs) > 0 {
			response["already_archived"] = true
		}
		c.JSON(http.StatusOK, response)
		return
	}
	if err := h.service.ArchiveTask(archiveCtx, taskID); err != nil {
		if errors.Is(err, service.ErrTaskAlreadyArchived) {
			c.JSON(http.StatusOK, gin.H{responseKeySuccess: true, "already_archived": true})
			return
		}
		if !isCascadePostCommitError(err) {
			handleNotFound(c, h.logger, err, "task not archived")
			return
		}
		h.logger.Warn("task archived but post-commit task projection failed",
			zap.String("task_id", taskID), zap.Error(err))
		c.JSON(http.StatusServiceUnavailable, gin.H{
			responseKeySuccess: false,
			responseKeyPending: true,
			"task_id":          taskID,
		})
		return
	}
	c.JSON(http.StatusOK, dto.SuccessResponse{Success: true})
}

// cascadeQueryParam returns whether the archive/delete request asked to
// cascade into subtasks. Default is false — subtasks are preserved
// unless the client explicitly opts in via ?cascade=true.
func cascadeQueryParam(c *gin.Context) bool {
	return strings.EqualFold(c.Query("cascade"), "true")
}

func isCascadePostCommitError(err error) bool {
	var postCommitErr *service.CascadePostCommitError
	return errors.As(err, &postCommitErr)
}

func discardWorktreeChangesQueryParam(c *gin.Context) bool {
	return strings.EqualFold(c.Query("discard_worktree_changes"), "true")
}

// httpTaskSubtaskCount returns the count of direct, non-archived,
// non-ephemeral subtasks for a task. Used by the frontend's archive /
// delete confirmation dialogs to decide whether to render the
// "Also archive/delete subtasks" checkbox.
func (h *TaskHandlers) httpTaskSubtaskCount(c *gin.Context) {
	taskID := c.Param("id")
	if h.service != nil {
		if err := h.service.AuthorizeTaskAccess(c.Request.Context(), taskID); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "task not found"})
			return
		}
	}
	children, err := h.repo.ListChildren(c.Request.Context(), taskID)
	if err != nil {
		// Don't surface the raw repo error to the client — it can leak
		// driver / SQL details. Log the full reason server-side, return
		// a generic 500 to the caller.
		h.logger.Error("failed to list direct subtasks",
			zap.String("task_id", taskID), zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count subtasks"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": len(children)})
}

// httpUnarchiveTask routes through HandoffService.UnarchiveTaskTree so
// every task this cascade archived (and only those) is restored. The
// handler returns 503 when no HandoffService is wired since unarchive
// is meaningless without the cascade infrastructure.
func (h *TaskHandlers) httpUnarchiveTask(c *gin.Context) {
	if h.handoffSvc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "unarchive requires office task-handoffs to be configured",
		})
		return
	}
	taskID := c.Param("id")
	unarchiveCtx, cancelUnarchive := archivecascade.ContinuationContext(c.Request.Context())
	defer cancelUnarchive()
	outcome, err := h.handoffSvc.UnarchiveTaskTree(unarchiveCtx, taskID)
	postCommitError := false
	if err != nil {
		if !isCascadePostCommitError(err) {
			handleNotFound(c, h.logger, err, "task not unarchived")
			return
		}
		h.logger.Warn("task unarchive committed with post-commit errors",
			zap.String("task_id", taskID), zap.Error(err))
		postCommitError = true
	}
	// Probe branch recoverability for every restored task: archive deleted
	// the local branch + worktree, so report whether the branch still
	// exists (locally or on origin) and restore checkout_branch so the
	// next session picks the old work back up. Best-effort — an empty
	// list just means nothing was recoverable. Detached from the request
	// context: the tasks are already unarchived, so a client disconnect
	// must not skip the checkout_branch restore.
	recoveryCtx, cancelRecovery := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()),
		h.detachedRecoveryTimeout(),
	)
	defer cancelRecovery()
	recovery := make([]service.BranchRecovery, 0)
	for _, id := range outcome.ArchivedTaskIDs {
		recovery = append(recovery, h.service.RecoverTaskBranches(recoveryCtx, id)...)
	}
	workspaceRecovery := make([]storageworkspaces.WorkspaceRecovery, 0, len(outcome.ArchivedTaskIDs))
	if h.workspaceRestorer != nil {
		for _, id := range outcome.ArchivedTaskIDs {
			workspaceRecovery = append(workspaceRecovery, h.workspaceRestorer.RestoreTask(recoveryCtx, id))
		}
	}
	if postCommitError {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			responseKeySuccess:   false,
			"error":              "task unarchive requires retry",
			"task_id":            taskID,
			"cascade_id":         outcome.CascadeID,
			"unarchived_ids":     outcome.ArchivedTaskIDs,
			"skipped_ids":        outcome.SkippedTaskIDs,
			"affected_group_ids": outcome.ReleasedGroupIDs,
			"workspace_recovery": workspaceRecovery,
			"recovery":           recovery,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success":            true,
		"cascade_id":         outcome.CascadeID,
		"unarchived_ids":     outcome.ArchivedTaskIDs,
		"skipped_ids":        outcome.SkippedTaskIDs,
		"affected_group_ids": outcome.ReleasedGroupIDs,
		"workspace_recovery": workspaceRecovery,
		"recovery":           recovery,
	})
}

// httpStartQuickChatRequest is the request body for starting a quick chat session.
type httpStartQuickChatRequest struct {
	ExecutorProfileID string                         `json:"executor_profile_id,omitempty"`
	CreationID        string                         `json:"creation_id,omitempty"`
	Title             string                         `json:"title,omitempty"`
	RepositoryID      string                         `json:"repository_id,omitempty"`
	Repositories      []httpQuickChatRepositoryInput `json:"repositories,omitempty"`
	WorkspaceSources  *[]json.RawMessage             `json:"workspace_sources,omitempty"`
	AgentProfileID    string                         `json:"agent_profile_id,omitempty"`
	ExecutorID        string                         `json:"executor_id,omitempty"`
	Prompt            string                         `json:"prompt,omitempty"`
	Attachments       []v1.MessageAttachment         `json:"attachments,omitempty"`
	AutoTitle         bool                           `json:"auto_title,omitempty"`
	LocalPath         string                         `json:"local_path,omitempty"`
	RepositoryName    string                         `json:"repository_name,omitempty"`
	DefaultBranch     string                         `json:"default_branch,omitempty"`
	BaseBranch        string                         `json:"base_branch,omitempty"`
	LaunchImmediately bool                           `json:"launch_immediately,omitempty"`
}

type httpQuickChatRepositoryInput struct {
	RepositoryID string `json:"repository_id"`
	BaseBranch   string `json:"base_branch"`
}

func (body *httpStartQuickChatRequest) validateRepositories() error {
	hasLegacyRepository := body.RepositoryID != "" || body.LocalPath != "" ||
		body.RepositoryName != "" || body.DefaultBranch != "" || body.BaseBranch != ""
	if body.WorkspaceSources != nil && (len(body.Repositories) > 0 || hasLegacyRepository) {
		return errors.New("workspace_sources cannot be combined with legacy repository fields")
	}
	if len(body.Repositories) > 0 && hasLegacyRepository {
		return errors.New("repositories cannot be combined with legacy repository fields")
	}
	seen := make(map[string]struct{}, len(body.Repositories))
	for _, repo := range body.Repositories {
		if repo.RepositoryID == "" {
			return errors.New("repository_id is required")
		}
		if repo.BaseBranch == "" {
			return fmt.Errorf("base_branch is required for repository %q", repo.RepositoryID)
		}
		if _, exists := seen[repo.RepositoryID]; exists {
			return fmt.Errorf("repository %q can only be selected once", repo.RepositoryID)
		}
		seen[repo.RepositoryID] = struct{}{}
	}
	return nil
}

func validateQuickChatOpeningPayload(prompt string, attachments []v1.MessageAttachment) error {
	if err := validateAttachments(attachments); err != nil {
		return err
	}
	if len(attachments) > 0 && strings.TrimSpace(prompt) == "" {
		return errors.New("prompt is required when attachments are provided")
	}
	return nil
}

// httpStartQuickChatResponse is returned when a quick chat session is created.
type httpStartQuickChatResponse struct {
	TaskID           string `json:"task_id"`
	SessionID        string `json:"session_id,omitempty"`
	AgentProfileID   string `json:"agent_profile_id,omitempty"`
	CreationID       string `json:"creation_id,omitempty"`
	CreationComplete *bool  `json:"creation_complete,omitempty"`
	SessionState     string `json:"session_state,omitempty"`
	Archived         bool   `json:"archived,omitempty"`
}

// quickChatParams holds resolved parameters for creating a quick chat session.
type quickChatParams struct {
	agentProfileID    string
	executorID        string
	executorProfileID string
	title             string
	repos             []service.TaskRepositoryInput
	sources           []service.WorkspaceSourceInput
	metadata          map[string]interface{}
}

// buildQuickChatRepositories builds the repository input list from the request.
func (body *httpStartQuickChatRequest) buildRepositories() []service.TaskRepositoryInput {
	if len(body.Repositories) > 0 {
		repos := make([]service.TaskRepositoryInput, 0, len(body.Repositories))
		for _, repo := range body.Repositories {
			repos = append(repos, service.TaskRepositoryInput{
				RepositoryID: repo.RepositoryID,
				BaseBranch:   repo.BaseBranch,
			})
		}
		return repos
	}
	if body.RepositoryID == "" && body.LocalPath == "" {
		return nil
	}
	return []service.TaskRepositoryInput{{
		RepositoryID:  body.RepositoryID,
		LocalPath:     body.LocalPath,
		Name:          body.RepositoryName,
		DefaultBranch: body.DefaultBranch,
		BaseBranch:    body.BaseBranch,
	}}
}

func (body *httpStartQuickChatRequest) buildWorkspaceSources() ([]service.WorkspaceSourceInput, error) {
	if body.WorkspaceSources != nil {
		return parseHTTPWorkspaceSources(*body.WorkspaceSources)
	}
	repositories := body.buildRepositories()
	sources := make([]service.WorkspaceSourceInput, 0, len(repositories))
	for _, repository := range repositories {
		sources = append(sources, service.WorkspaceSourceInput{
			Kind:           service.WorkspaceSourceRepository,
			RepositoryID:   repository.RepositoryID,
			LocalPath:      repository.LocalPath,
			GitHubURL:      repository.GitHubURL,
			RemoteURL:      repository.RemoteURL,
			Provider:       repository.Provider,
			ProviderHost:   repository.ProviderHost,
			ProviderScope:  repository.ProviderScope,
			ProviderRepoID: repository.ProviderRepoID,
			ProviderOwner:  repository.ProviderOwner,
			ProviderName:   repository.ProviderName,
			BaseBranch:     repository.BaseBranch,
			CheckoutBranch: repository.CheckoutBranch,
			BranchPolicyID: repository.BranchPolicyID,
			PRNumber:       repository.PRNumber,
			DisplayName:    repository.Name,
		})
	}
	return sources, nil
}

func quickChatRepositoryInputs(sources []service.WorkspaceSourceInput) []service.TaskRepositoryInput {
	repositories := make([]service.TaskRepositoryInput, 0, len(sources))
	for _, source := range sources {
		if source.Kind != service.WorkspaceSourceRepository {
			continue
		}
		repositories = append(repositories, service.TaskRepositoryInput{
			CheckoutOptions: source.CheckoutOptions,
			RepositoryID:    source.RepositoryID,
			BaseBranch:      source.BaseBranch,
			CheckoutBranch:  source.CheckoutBranch,
			BranchPolicyID:  source.BranchPolicyID,
			PRNumber:        source.PRNumber,
			LocalPath:       source.LocalPath,
			GitHubURL:       source.GitHubURL,
			RemoteURL:       source.RemoteURL,
			Provider:        source.Provider,
			ProviderHost:    source.ProviderHost,
			ProviderScope:   source.ProviderScope,
			ProviderRepoID:  source.ProviderRepoID,
			ProviderOwner:   source.ProviderOwner,
			ProviderName:    source.ProviderName,
			CheckoutSource:  source.CheckoutSource,
			ExpectedOrigin:  source.ExpectedOrigin,
			Name:            source.DisplayName,
		})
	}
	return repositories
}

// resolveParams resolves agent/executor IDs and builds metadata for quick chat.
func (body *httpStartQuickChatRequest) resolveParams(workspace *models.Workspace) quickChatParams {
	agentProfileID := body.AgentProfileID
	if agentProfileID == "" && workspace.DefaultAgentProfileID != nil {
		agentProfileID = *workspace.DefaultAgentProfileID
	}
	repos := body.buildRepositories()
	executorID := body.ExecutorID
	if executorID == "" && workspace.DefaultExecutorID != nil {
		executorID = *workspace.DefaultExecutorID
	}

	metadata := make(map[string]interface{})
	if agentProfileID != "" {
		metadata[models.MetaKeyAgentProfileID] = agentProfileID
	}
	if executorID != "" {
		metadata[models.MetaKeyExecutorID] = executorID
	}

	title := body.Title
	if title == "" {
		title = "Quick Chat"
	}

	return quickChatParams{
		agentProfileID: agentProfileID,
		executorID:     executorID,
		title:          title,
		repos:          repos,
		metadata:       metadata,
	}
}

// httpStartQuickChat creates an ephemeral task and prepares a session for quick chat.
func (h *TaskHandlers) httpStartQuickChat(c *gin.Context) {
	workspaceID := c.Param("id")
	var body httpStartQuickChatRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		h.writeQuickChatCreationRejected(c, errors.New("invalid payload"))
		return
	}
	externalID, task, releaseCreationLock, handled := h.existingQuickChatCreation(c, workspaceID, body)
	if releaseCreationLock != nil {
		defer releaseCreationLock()
	}
	if handled {
		return
	}
	var requestSources []service.WorkspaceSourceInput
	if task == nil {
		if err := body.validateRepositories(); err != nil {
			h.writeQuickChatCreationRejected(c, err)
			return
		}
		var err error
		requestSources, err = body.buildWorkspaceSources()
		if err != nil {
			h.writeQuickChatCreationRejected(c, err)
			return
		}
	} else {
		body.Prompt = task.Description
		body.Title = task.Title
	}
	if err := validateQuickChatOpeningPayload(body.Prompt, body.Attachments); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var initialSubmission *models.InitialPromptSubmission
	if strings.TrimSpace(body.Prompt) != "" {
		var err error
		initialSubmission, err = models.NewInitialPromptSubmission(
			strings.TrimSpace(body.Prompt), false, body.Attachments,
		)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid opening prompt"})
			return
		}
	}

	ctx := c.Request.Context()

	var params quickChatParams
	if task == nil {
		if err := h.service.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
			handleNotFound(c, h.logger, err, "workspace not found")
			return
		}
		workspace, workspaceErr := h.service.GetWorkspace(ctx, workspaceID)
		if workspaceErr != nil {
			handleNotFound(c, h.logger, workspaceErr, "workspace not found")
			return
		}
		params = body.resolveParams(workspace)
		params.sources = requestSources
		params.repos = quickChatRepositoryInputs(requestSources)
		if params.agentProfileID == "" {
			h.logger.Error("no agent profile configured for quick chat", zap.String("workspace_id", workspaceID))
			c.JSON(http.StatusBadRequest, gin.H{"error": "workspace has no default agent profile configured"})
			return
		}
		if err := h.resolveNewQuickChatExecutor(ctx, &params, &body); err != nil {
			h.respondQuickChatExecutorSelectionError(c, err)
			return
		}
	} else {
		params = quickChatParamsForExisting(task, body.AgentProfileID, body.ExecutorID)
		if params.agentProfileID == "" {
			c.JSON(http.StatusConflict, gin.H{"code": "quick_chat_creation_conflict"})
			return
		}
	}

	existingTask := task != nil
	if task == nil {
		var workspaceSources *[]service.WorkspaceSourceInput
		var repositories []service.TaskRepositoryInput
		if body.WorkspaceSources != nil {
			workspaceSources = &params.sources
		} else {
			repositories = params.repos
		}
		result, createErr := h.service.CreateTask(ctx, &service.CreateTaskRequest{
			WorkspaceID:             workspaceID,
			Title:                   params.title,
			Description:             body.Prompt,
			AutoTitle:               body.AutoTitle,
			Repositories:            repositories,
			WorkspaceSources:        workspaceSources,
			IsEphemeral:             true,
			Metadata:                params.metadata,
			ExternalID:              externalID,
			AllowReservedExternalID: body.CreationID != "",
		})
		if createErr != nil {
			h.respondQuickChatCreateError(c, createErr)
			return
		}
		task = result.Task
		if h.respondWithFoundQuickChatCreation(c, workspaceID, externalID, body.CreationID, result) {
			return
		}
		if result.Outcome != service.CreateTaskOutcomeCreated {
			existingTask = true
		}
	}
	if task == nil {
		c.JSON(http.StatusConflict, gin.H{"code": "quick_chat_creation_conflict"})
		return
	}

	var prepareResp *orchestrator.LaunchSessionResponse
	var err error
	shouldDispatchStart := true
	if existingTask {
		existingSession, sessionErr := h.service.GetPrimarySession(ctx, task.ID)
		if sessionErr != nil && !errors.Is(sessionErr, taskrepo.ErrNoPrimarySession) &&
			!errors.Is(sessionErr, models.ErrTaskSessionNotFound) {
			handleNotFound(c, h.logger, sessionErr, "quick chat creation not found")
			return
		}
		if existingSession != nil {
			prepareResp = &orchestrator.LaunchSessionResponse{
				SessionID:      existingSession.ID,
				AgentProfileID: firstNonEmpty(existingSession.AgentProfileID, params.agentProfileID),
				State:          string(existingSession.State),
			}
			shouldDispatchStart = existingSession.State == models.TaskSessionStateCreated
		}
	}
	if prepareResp == nil {
		if existingTask {
			if profileErr := h.prepareExistingQuickChatProfile(ctx, task, &params); profileErr != nil {
				h.logger.Warn("quick chat creation cannot resolve its executor profile",
					zap.String("task_id", task.ID), zap.Error(profileErr))
				h.writeQuickChatCreation(c, task, body.CreationID)
				return
			}
		}
		// Allocate the session without materializing its workspace. The accepted
		// identity is returned before repository preparation and agent startup.
		prepareResp, err = h.orchestrator.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
			InitialPromptPreview:    models.NewInitialPromptPreview(strings.TrimSpace(body.Prompt), body.Attachments),
			InitialPromptSubmission: initialSubmission,
			TaskID:                  task.ID,
			Intent:                  orchestrator.IntentPrepare,
			AgentProfileID:          params.agentProfileID,
			ExecutorID:              params.executorID,
			ExecutorProfileID:       params.executorProfileID,
			DeferredStart:           true,
			Attachments:             body.Attachments,
		})
	}
	if err != nil {
		if body.CreationID != "" {
			rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.TaskDeleteTimeout)
			restoreErr := h.service.RestoreLaunchMessageAttachments(rollbackCtx, task.ID, "", body.Attachments)
			cancel()
			if restoreErr != nil {
				h.logger.Error("failed to restore quick chat attachments after incomplete creation",
					zap.String("task_id", task.ID), zap.Error(restoreErr))
			}
			h.logger.Warn("quick chat creation remains incomplete",
				zap.String("task_id", task.ID), zap.Error(err))
			h.writeQuickChatCreation(c, task, body.CreationID)
			return
		}
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.TaskDeleteTimeout)
		restoreErr := h.service.RestoreLaunchMessageAttachments(
			rollbackCtx, task.ID, "", body.Attachments,
		)
		cancel()
		if restoreErr != nil {
			h.logger.Error("failed to restore quick chat attachments after launch failure",
				zap.String("task_id", task.ID), zap.Error(restoreErr))
		}
		h.respondQuickChatLaunchFailure(c, task.ID, err, restoreErr == nil)
		return
	}
	if prepareResp == nil || prepareResp.SessionID == "" {
		err = errors.New("quick chat session preparation returned no session")
		if body.CreationID != "" {
			rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.TaskDeleteTimeout)
			restoreErr := h.service.RestoreLaunchMessageAttachments(rollbackCtx, task.ID, "", body.Attachments)
			cancel()
			if restoreErr != nil {
				h.logger.Error("failed to restore quick chat attachments after incomplete preparation",
					zap.String("task_id", task.ID), zap.Error(restoreErr))
			}
			h.logger.Warn("quick chat creation remains incomplete", zap.String("task_id", task.ID), zap.Error(err))
			h.writeQuickChatCreation(c, task, body.CreationID)
			return
		}
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.TaskDeleteTimeout)
		restoreErr := h.service.RestoreLaunchMessageAttachments(rollbackCtx, task.ID, "", body.Attachments)
		cancel()
		if restoreErr != nil {
			h.logger.Error("failed to restore quick chat attachments after incomplete preparation",
				zap.String("task_id", task.ID), zap.Error(restoreErr))
		}
		h.respondQuickChatLaunchFailure(c, task.ID, err, restoreErr == nil)
		return
	}
	if !h.settleQuickChatCreation(c, task.ID, externalID, body.CreationID) {
		return
	}
	if !existingTask && isQuickChatCreationTask(task) {
		h.recordQuickChatLastUsed(ctx, workspaceID, params)
	}
	h.logger.Info("quick chat session created",
		zap.String("task_id", task.ID),
		zap.String("session_id", prepareResp.SessionID),
		zap.String("workspace_id", workspaceID))

	response := httpStartQuickChatResponse{
		TaskID:         task.ID,
		SessionID:      prepareResp.SessionID,
		AgentProfileID: firstNonEmpty(prepareResp.AgentProfileID, params.agentProfileID),
	}
	if body.CreationID != "" {
		response.CreationID = body.CreationID
		response.CreationComplete = quickChatBoolPointer(true)
		response.SessionState = firstNonEmpty(prepareResp.State, string(models.TaskSessionStateCreated))
	}
	c.JSON(http.StatusOK, response)
	if shouldDispatchStart {
		h.dispatchTaskSession(ctx, task.ID, body.Prompt, httpCreateTaskRequest{
			AgentProfileID: params.agentProfileID,
			Attachments:    body.Attachments,
		}, &startAgentDispatch{
			sessionID:             prepareResp.SessionID,
			noInitialPrompt:       strings.TrimSpace(body.Prompt) == "",
			quickChatInitialStart: true,
		})
	}
}

func (h *TaskHandlers) writeQuickChatCreationRejected(c *gin.Context, err error) {
	c.JSON(http.StatusBadRequest, gin.H{
		"error":      err.Error(),
		"error_code": quickChatCreationRejectedCode,
	})
}

func (h *TaskHandlers) respondQuickChatLaunchFailure(
	c *gin.Context,
	taskID string,
	launchErr error,
	attachmentsRestored bool,
) {
	retentionCtx, cancelRetention := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()), constants.TaskDeleteTimeout,
	)
	defer cancelRetention()
	retainedSessionID, lookupErr := h.quickChatRetainedSessionID(retentionCtx, taskID)
	if lookupErr != nil {
		h.logger.Error("failed to determine quick chat session retention",
			zap.Error(lookupErr), zap.String("task_id", taskID))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start session"})
		return
	}

	if retainedSessionID != "" {
		h.logger.Error("failed to start quick chat session (retained created session)",
			zap.Error(launchErr),
			zap.String("task_id", taskID),
			zap.String("session_id", retainedSessionID))
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":      "failed to start session",
			"task_id":    taskID,
			"session_id": retainedSessionID,
		})
		return
	}
	if !attachmentsRestored {
		h.logger.Error("retaining quick chat task after attachment restore failure",
			zap.Error(launchErr), zap.String("task_id", taskID))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start session"})
		return
	}

	rollbackCtx, cancelRollback := context.WithTimeout(context.Background(), constants.TaskDeleteTimeout)
	defer cancelRollback()
	if deleteErr := h.service.DeleteTaskWithLifecycle(rollbackCtx, taskID); deleteErr != nil {
		h.logger.Error("failed to rollback quick chat task",
			zap.String("task_id", taskID), zap.Error(deleteErr))
	}
	h.logger.Error("failed to start quick chat session", zap.Error(launchErr), zap.String("task_id", taskID))
	c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start session"})
}

// Failed lookups cannot establish that a task is safe to remove.
func (h *TaskHandlers) quickChatRetainedSessionID(ctx context.Context, taskID string) (string, error) {
	primary, primaryErr := h.service.GetPrimarySession(ctx, taskID)
	if primaryErr == nil && primary != nil {
		return primary.ID, nil
	}
	sessions, err := h.service.ListTaskSessions(ctx, taskID)
	if err != nil {
		return "", err
	}
	for _, session := range sessions {
		if session != nil {
			return session.ID, nil
		}
	}
	return "", nil
}

// httpQuickChatSession is one restorable quick-chat tab.
type httpQuickChatSession struct {
	SessionID      string `json:"session_id"`
	TaskID         string `json:"task_id"`
	WorkspaceID    string `json:"workspace_id"`
	Kind           string `json:"kind"`
	Name           string `json:"name,omitempty"`
	AgentProfileID string `json:"agent_profile_id,omitempty"`
	CreationID     string `json:"creation_id,omitempty"`
}

// httpListQuickChatSessionsResponse mirrors the quick-chat slice of the boot
// payload so a running client can resync its tab strip without a full reload.
type httpListQuickChatSessionsResponse struct {
	Sessions                    []httpQuickChatSession `json:"sessions"`
	TaskSessions                []dto.TaskSessionDTO   `json:"task_sessions"`
	ConfigChatRestartPending    bool                   `json:"config_chat_restart_pending"`
	ConfigChatRetiringSessionID string                 `json:"config_chat_retiring_session_id,omitempty"`
}

// httpListQuickChatSessions returns the workspace's restorable quick-chat tabs.
// Quick chats are created and closed from any device, so clients poll this on
// (re)connect to converge on the server's list instead of drifting apart.
func (h *TaskHandlers) httpListQuickChatSessions(c *gin.Context) {
	workspaceID := c.Param("id")
	items, retiringSessionID, err := h.listQuickChatsWithRestart(c.Request.Context(), workspaceID)
	if err != nil {
		handleNotFound(c, h.logger, err, "workspace not found")
		return
	}
	response := httpListQuickChatSessionsResponse{
		Sessions:                    make([]httpQuickChatSession, 0, len(items)),
		TaskSessions:                make([]dto.TaskSessionDTO, 0, len(items)),
		ConfigChatRestartPending:    retiringSessionID != "",
		ConfigChatRetiringSessionID: retiringSessionID,
	}
	for _, item := range items {
		response.Sessions = append(response.Sessions, httpQuickChatSession{
			SessionID:      item.SessionID,
			TaskID:         item.TaskID,
			WorkspaceID:    item.WorkspaceID,
			Kind:           item.Kind,
			Name:           item.Name,
			AgentProfileID: item.AgentProfileID,
			CreationID:     item.CreationID,
		})
		sessionDTO := dto.FromTaskSession(item.Session)
		sessionDTO.SessionNotices = item.SessionNotices
		if reader, ok := any(h.repo).(dto.SessionRecoveryBlockProjectionReader); ok {
			if err := dto.EnrichSessionRecoveryBlocks(c.Request.Context(), &sessionDTO, item.Session, reader); err != nil {
				h.logger.Warn("get quick chat session recovery blocks failed",
					zap.String("session_id", item.Session.ID), zap.Error(err))
			}
		}
		dto.EnrichCancellationPending(&sessionDTO, h.cancellationPending)
		dto.EnrichRuntimeStorageHealth(&sessionDTO, h.runtimeStorageHealth)
		dto.EnrichRecoverySummary(c.Request.Context(), &sessionDTO, h.recoverySummary)
		dto.EnrichParkedProjection(&sessionDTO, h.parkedProjection)
		if item.Session != nil && item.Session.TaskEnvironmentID != "" {
			operation, runnerLive, recoveryErr := h.service.WorkspaceRecoveryProjection(c.Request.Context(), item.Session.TaskEnvironmentID)
			if recoveryErr != nil {
				h.logger.Warn("get quick chat workspace recovery projection failed",
					zap.String("session_id", item.Session.ID), zap.Error(recoveryErr))
			} else {
				dto.EnrichWorkspaceRecovery(&sessionDTO, operation, runnerLive)
			}
		}
		response.TaskSessions = append(response.TaskSessions, sessionDTO)
	}
	c.JSON(http.StatusOK, response)
}

// httpStartConfigChatRequest is the request body for starting a config chat session.
type httpStartConfigChatRequest struct {
	AgentProfileID string                 `json:"agent_profile_id,omitempty"`
	ExecutorID     string                 `json:"executor_id,omitempty"`
	Prompt         string                 `json:"prompt,omitempty"`
	Attachments    []v1.MessageAttachment `json:"attachments,omitempty"`
}

// httpStartConfigChat creates an ephemeral task with config_mode and prepares a session.
// The session will have config MCP tools (workflow, agent, MCP management) instead of
// the normal kanban/plan tools used for task-solving agents.
// resolveConfigChatDefaults resolves the agent profile ID, executor ID, and task
// metadata for a config chat session. Profile priority: request → workspace config → workspace default.
func resolveConfigChatDefaults(body httpStartConfigChatRequest, ws *models.Workspace) (agentProfileID, executorID string, metadata map[string]interface{}) {
	agentProfileID = body.AgentProfileID
	if agentProfileID == "" && ws.DefaultConfigAgentProfileID != nil {
		agentProfileID = *ws.DefaultConfigAgentProfileID
	}
	if agentProfileID == "" && ws.DefaultAgentProfileID != nil {
		agentProfileID = *ws.DefaultAgentProfileID
	}
	executorID = body.ExecutorID
	if executorID == "" && ws.DefaultExecutorID != nil {
		executorID = *ws.DefaultExecutorID
	}
	metadata = map[string]interface{}{
		"config_mode":                true,
		models.MetaKeyAgentProfileID: agentProfileID,
	}
	if executorID != "" {
		metadata[models.MetaKeyExecutorID] = executorID
	}
	return agentProfileID, executorID, metadata
}

func (h *TaskHandlers) httpStartConfigChat(c *gin.Context) {
	workspaceID := c.Param("id")
	var body httpStartConfigChatRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid payload"})
		return
	}
	if err := validateQuickChatOpeningPayload(body.Prompt, body.Attachments); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()

	workspace, err := h.service.GetWorkspace(ctx, workspaceID)
	if err != nil {
		handleNotFound(c, h.logger, err, "workspace not found")
		return
	}
	release, admitted := h.configChatAdmission.begin(workspaceID, "")
	if !admitted {
		c.JSON(http.StatusConflict, configChatRestartFailure{Code: "config_chat_restart_busy", Stage: "validate"})
		return
	}
	defer release()

	agentProfileID, executorID, metadata := resolveConfigChatDefaults(body, workspace)
	if agentProfileID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no agent profile configured — set a default agent profile in workspace settings"})
		return
	}

	result, err := h.service.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: workspaceID,
		Title:       "Config Chat",
		Description: body.Prompt,
		IsEphemeral: true,
		Metadata:    metadata,
	})
	if err != nil {
		h.logger.Error("failed to create config chat task", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create config chat"})
		return
	}
	task := result.Task

	resp, err := h.orchestrator.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID:         task.ID,
		Intent:         orchestrator.IntentPrepare,
		AgentProfileID: agentProfileID,
		ExecutorID:     executorID,
		// When a prompt is present, launchConfigChatAgent below follows with a
		// prompt-bearing IntentStartCreated. Defer the start so a passthrough
		// profile isn't eagerly launched here with an empty prompt. With no
		// prompt there is no follow-up, so keep the eager upgrade that gives the
		// terminal a PTY to attach to.
		DeferredStart: strings.TrimSpace(body.Prompt) != "",
	})
	if err != nil {
		h.deleteTaskOnError(task.ID, "config chat", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare session"})
		return
	}

	sessionID := resp.SessionID

	// If a prompt was provided, launch the agent asynchronously so it starts
	// processing immediately. Wait for launch admission before returning so the
	// frontend does not clear an opening payload that failed to dispatch.
	if strings.TrimSpace(body.Prompt) != "" {
		launchCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx), constants.AgentLaunchTimeout,
		)
		defer cancel()
		launchResult := make(chan error, 1)
		go func() {
			launchResult <- h.launchConfigChatAgent(
				launchCtx, task.ID, sessionID, agentProfileID, body.Prompt, body.Attachments,
			)
		}()
		if launchErr := <-launchResult; launchErr != nil {
			rollbackCtx, rollbackCancel := context.WithTimeout(
				context.WithoutCancel(ctx), constants.TaskDeleteTimeout,
			)
			restoreErr := h.service.RestoreLaunchMessageAttachments(
				rollbackCtx, task.ID, sessionID, body.Attachments,
			)
			if restoreErr != nil {
				h.logger.Error("failed to restore config chat attachments after launch failure",
					zap.String("task_id", task.ID), zap.Error(restoreErr))
			} else if deleteErr := h.service.DeleteTaskWithLifecycle(rollbackCtx, task.ID); deleteErr != nil {
				h.logger.Error("failed to rollback config chat task",
					zap.String("task_id", task.ID), zap.Error(deleteErr))
			}
			rollbackCancel()
			h.logger.Error("failed to start config chat agent",
				zap.Error(launchErr), zap.String("task_id", task.ID),
				zap.String("session_id", sessionID))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to start session"})
			return
		}
	}

	h.logger.Info("config chat session created",
		zap.String("task_id", task.ID),
		zap.String("session_id", sessionID),
		zap.String("workspace_id", workspaceID))

	c.JSON(http.StatusOK, httpStartQuickChatResponse{
		TaskID:         task.ID,
		SessionID:      sessionID,
		AgentProfileID: firstNonEmpty(resp.AgentProfileID, agentProfileID),
	})
}

func (h *TaskHandlers) deleteTaskOnError(taskID, label string, err error) {
	if deleteErr := h.service.DeleteTaskWithLifecycle(context.Background(), taskID); deleteErr != nil {
		h.logger.Error("failed to rollback "+label+" task",
			zap.String("task_id", taskID), zap.Error(deleteErr))
	}
	h.logger.Error("failed to prepare "+label+" session",
		zap.Error(err), zap.String("task_id", taskID))
}

func (h *TaskHandlers) launchConfigChatAgent(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	attachments []v1.MessageAttachment,
) error {
	launchResp, err := h.orchestrator.LaunchSession(ctx, &orchestrator.LaunchSessionRequest{
		TaskID:         taskID,
		Intent:         orchestrator.IntentStartCreated,
		SessionID:      sessionID,
		AgentProfileID: agentProfileID,
		Prompt:         prompt,
		Attachments:    attachments,
	})
	if err != nil {
		return err
	}
	h.logger.Info("config chat agent started",
		zap.String("task_id", taskID),
		zap.String("session_id", launchResp.SessionID),
		zap.String("execution_id", launchResp.AgentExecutionID))
	return nil
}
