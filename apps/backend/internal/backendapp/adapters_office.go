package backendapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/kandev/kandev/internal/github"
	officeconfig "github.com/kandev/kandev/internal/office/config"
	"github.com/kandev/kandev/internal/office/configloader"
	officedashboard "github.com/kandev/kandev/internal/office/dashboard"
	officeengineadapters "github.com/kandev/kandev/internal/office/engine_adapters"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officeonboarding "github.com/kandev/kandev/internal/office/onboarding"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	officeroutines "github.com/kandev/kandev/internal/office/routines"
	officeruntime "github.com/kandev/kandev/internal/office/runtime"
	officeservice "github.com/kandev/kandev/internal/office/service"
	officeshared "github.com/kandev/kandev/internal/office/shared"
	officewakeup "github.com/kandev/kandev/internal/office/wakeup"
	runsservice "github.com/kandev/kandev/internal/runs/service"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type officeCommentWindowReader interface {
	ListTaskCommentsWindow(ctx context.Context, taskID string, limit int) ([]*officemodels.TaskComment, int, error)
}

type officeProjectRepositoryReader interface {
	GetProject(ctx context.Context, id string) (*officemodels.Project, error)
	GetProjectWorkspaceID(ctx context.Context, projectID string) (string, error)
}

// officeProjectRepositorySourceAdapter keeps Office project models outside the
// task service while exposing the exact workspace and ordered source list it
// needs during root task creation.
type officeProjectRepositorySourceAdapter struct {
	reader officeProjectRepositoryReader
}

func (a *officeProjectRepositorySourceAdapter) ReadProjectRepositorySources(
	ctx context.Context,
	projectID string,
) (taskservice.ProjectRepositorySources, error) {
	if a == nil || a.reader == nil {
		return taskservice.ProjectRepositorySources{}, errors.New("office project repository reader is unavailable")
	}
	project, err := a.reader.GetProject(ctx, projectID)
	if err != nil {
		if errors.Is(err, officesqlite.ErrProjectNotFound) {
			return taskservice.ProjectRepositorySources{}, fmt.Errorf("%w: %s", taskservice.ErrProjectNotFound, projectID)
		}
		return taskservice.ProjectRepositorySources{}, err
	}
	if project == nil {
		return taskservice.ProjectRepositorySources{}, fmt.Errorf("%w: %s", taskservice.ErrProjectNotFound, projectID)
	}
	sources, err := officemodels.DecodeRepositories(project.Repositories)
	if err != nil {
		return taskservice.ProjectRepositorySources{}, fmt.Errorf("decode Office project repositories: %w", err)
	}
	return taskservice.ProjectRepositorySources{WorkspaceID: project.WorkspaceID, Sources: sources}, nil
}

// GetProjectWorkspaceID exposes the Office membership lookup without decoding
// repository sources.
func (a *officeProjectRepositorySourceAdapter) GetProjectWorkspaceID(
	ctx context.Context,
	projectID string,
) (string, error) {
	if a == nil || a.reader == nil {
		return "", errors.New("office project workspace reader is unavailable")
	}
	return a.reader.GetProjectWorkspaceID(ctx, projectID)
}

func wireOfficeProjectRepositorySources(taskSvc *taskservice.Service, reader officeProjectRepositoryReader) {
	if taskSvc == nil || reader == nil {
		return
	}
	adapter := &officeProjectRepositorySourceAdapter{reader: reader}
	taskSvc.SetProjectRepositorySourceReader(adapter)
	taskSvc.SetProjectWorkspaceReader(adapter)
}

var _ taskservice.ProjectRepositorySourceReader = (*officeProjectRepositorySourceAdapter)(nil)
var _ taskservice.ProjectWorkspaceReader = (*officeProjectRepositorySourceAdapter)(nil)

// officeCommentReaderAdapter keeps Office persistence models at the backend
// composition boundary. The task service receives its own neutral records.
type officeCommentReaderAdapter struct {
	reader officeCommentWindowReader
}

func (a *officeCommentReaderAdapter) ListTaskCommentsWindow(
	ctx context.Context, taskID string, limit int,
) ([]taskservice.CommentRecord, int, error) {
	rows, total, err := a.reader.ListTaskCommentsWindow(ctx, taskID, limit)
	if err != nil {
		return nil, 0, err
	}
	records := make([]taskservice.CommentRecord, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		records = append(records, taskservice.CommentRecord{
			ID:         row.ID,
			TaskID:     row.TaskID,
			AuthorType: row.AuthorType,
			AuthorID:   row.AuthorID,
			Source:     row.Source,
			Body:       row.Body,
			CreatedAt:  row.CreatedAt,
		})
	}
	return records, total, nil
}

var _ taskservice.CommentReader = (*officeCommentReaderAdapter)(nil)

// taskWorkspaceCreatorAdapter adapts the task service to the office
// WorkspaceCreator interface for dual workspace creation.
type taskWorkspaceCreatorAdapter struct {
	taskSvc *taskservice.Service
}

func (a *taskWorkspaceCreatorAdapter) CreateWorkspace(ctx context.Context, name, description string) error {
	_, err := a.taskSvc.CreateWorkspace(ctx, &taskservice.CreateWorkspaceRequest{
		Name:        name,
		Description: description,
	})
	return err
}

func (a *taskWorkspaceCreatorAdapter) FindWorkspaceIDByName(ctx context.Context, name string) (string, error) {
	workspaces, err := a.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		return "", err
	}
	for _, ws := range workspaces {
		if ws.Name == name {
			return ws.ID, nil
		}
	}
	return "", nil
}

func (a *taskWorkspaceCreatorAdapter) ListWorkspaceNames(ctx context.Context) ([]string, error) {
	workspaces, err := a.taskSvc.ListWorkspaces(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(workspaces))
	for i, ws := range workspaces {
		names[i] = ws.Name
	}
	return names, nil
}

// taskPRListerAdapter adapts *github.Service to the office TaskPRLister
// interface so the children-completed payload can carry per-child PR URLs.
// Returns an empty map (no PRs) when the github service is nil.
type taskPRListerAdapter struct {
	gh *github.Service
}

func (a *taskPRListerAdapter) ListTaskPRsByTaskIDs(
	ctx context.Context, taskIDs []string,
) (map[string][]officeservice.TaskPRLink, error) {
	out := make(map[string][]officeservice.TaskPRLink)
	if a.gh == nil || len(taskIDs) == 0 {
		return out, nil
	}
	prs, err := a.gh.ListTaskPRsByTaskIDs(ctx, taskIDs)
	if err != nil {
		return nil, err
	}
	for taskID, list := range prs {
		links := make([]officeservice.TaskPRLink, 0, len(list))
		for _, pr := range list {
			if pr == nil {
				continue
			}
			links = append(links, officeservice.TaskPRLink{
				URL:    pr.PRURL,
				Title:  pr.PRTitle,
				Number: pr.PRNumber,
				State:  pr.State,
			})
		}
		if len(links) > 0 {
			out[taskID] = links
		}
	}
	return out, nil
}

// childTaskCreatorAdapter bridges *taskservice.Service to the
// engine_adapters.ChildTaskCreator interface. The two structs use
// identical fields but live in different packages — this adapter copies
// the fields field-by-field to keep the dependency graph acyclic.
type childTaskCreatorAdapter struct {
	taskSvc *taskservice.Service
	policy  interface {
		GetRequireApprovalForTaskCompletion(ctx context.Context, workspaceID string) (bool, error)
	}
}

func (a *childTaskCreatorAdapter) CreateChildTask(
	ctx context.Context, parent *models.Task, spec officeengineadapters.ChildTaskCreateSpec,
) (string, error) {
	metadata, err := a.withOfficeApproval(ctx, parent.WorkspaceID)
	if err != nil {
		return "", err
	}
	return a.taskSvc.CreateChildTask(ctx, parent, taskservice.ChildTaskSpec{
		Title:                 spec.Title,
		Description:           spec.Description,
		Metadata:              metadata,
		WorkflowID:            spec.WorkflowID,
		StepID:                spec.StepID,
		AgentProfileID:        spec.AgentProfileID,
		OfficeCarrierMetadata: spec.OfficeCarrierMetadata,
	})
}

func (a *childTaskCreatorAdapter) withOfficeApproval(
	ctx context.Context, workspaceID string,
) (map[string]interface{}, error) {
	if a.policy == nil {
		return nil, nil
	}
	required, err := a.policy.GetRequireApprovalForTaskCompletion(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read task completion approval policy: %w", err)
	}
	if !required {
		return nil, nil
	}
	return map[string]interface{}{"office.require_human_approval": true}, nil
}

// taskCreatorAdapter adapts the task service to the office TaskCreator interface.
type taskCreatorAdapter struct {
	taskSvc *taskservice.Service
	policy  interface {
		GetRequireApprovalForTaskCompletion(ctx context.Context, workspaceID string) (bool, error)
	}
}

// withOfficeApproval snapshots the workspace task-completion approval policy on
// signed, routine and onboarding create paths that bypass the HTTP handler.
func (a *taskCreatorAdapter) withOfficeApproval(
	ctx context.Context, workspaceID string, metadata map[string]interface{},
) (map[string]interface{}, error) {
	if a.policy == nil {
		return metadata, nil
	}
	required, err := a.policy.GetRequireApprovalForTaskCompletion(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("read task completion approval policy: %w", err)
	}
	if !required {
		return metadata, nil
	}
	if metadata == nil {
		metadata = map[string]interface{}{}
	}
	metadata["office.require_human_approval"] = true
	return metadata, nil
}

func (a *taskCreatorAdapter) CreateOfficeTask(ctx context.Context, workspaceID, projectID, assigneeAgentID, title, description string) (string, error) {
	return a.createOfficeTask(ctx, workspaceID, projectID, assigneeAgentID, title, description,
		models.TaskOriginOnboarding, nil, officeshared.AgentTaskRelations{})
}

func (a *taskCreatorAdapter) CreateOfficeTaskAsAgent(
	ctx context.Context, workspaceID, projectID, assigneeAgentID, title, description string,
	carrierMetadata map[string]interface{}, relations officeshared.AgentTaskRelations,
) (string, error) {
	taskID, err := a.createOfficeTask(ctx, workspaceID, projectID, assigneeAgentID, title, description,
		models.TaskOriginAgentCreated, carrierMetadata, relations)
	return taskID, mapAgentRelationError(err, relations)
}

// mapAgentRelationError turns a blocker that vanished between the runtime
// scope check and the task service's pre-insert re-check into the runtime's
// single blocker denial, so the race is reported as 403 rather than 500.
func mapAgentRelationError(err error, relations officeshared.AgentTaskRelations) error {
	if err != nil && len(relations.BlockedBy) > 0 && errors.Is(err, taskservice.ErrTaskReferenceNotFound) {
		return fmt.Errorf("%w: a blocked_by task is no longer available", officeruntime.ErrBlockerOutOfScope)
	}
	return err
}

// agentWorkspacePolicy returns the explicit policy for an agent-declared
// workspace mode, or nil so an omitted mode keeps the create path's default.
func agentWorkspacePolicy(relations officeshared.AgentTaskRelations) *taskservice.WorkspacePolicy {
	if relations.WorkspaceMode == "" {
		return nil
	}
	return &taskservice.WorkspacePolicy{Mode: relations.WorkspaceMode}
}

// createOfficeTask persists carrierMetadata (already resolved server-side
// from the causing run's record, or nil) through the trusted
// OfficeCarrierMetadata field rather than the ordinary Metadata field, so
// it survives create-time stripping the same way a request-body-forged
// carrier does not (AC-OFFICE-RUN-CAUSATION-001.17).
func (a *taskCreatorAdapter) createOfficeTask(
	ctx context.Context, workspaceID, projectID, assigneeAgentID, title, description, origin string,
	carrierMetadata map[string]interface{}, relations officeshared.AgentTaskRelations,
) (string, error) {
	metadata, err := a.withOfficeApproval(ctx, workspaceID, nil)
	if err != nil {
		return "", err
	}
	result, err := a.taskSvc.CreateTask(ctx, &taskservice.CreateTaskRequest{ //nolint:exhaustruct
		WorkspaceID:            workspaceID,
		Title:                  title,
		Description:            description,
		Metadata:               metadata,
		ProjectID:              projectID,
		AssigneeAgentProfileID: assigneeAgentID,
		Origin:                 origin,
		OfficeCarrierMetadata:  carrierMetadata,
		BlockedBy:              relations.BlockedBy,
		WorkspacePolicy:        agentWorkspacePolicy(relations),
	})
	if err != nil {
		return "", err
	}
	return result.Task.ID, nil
}

// CreateOfficeTaskInWorkflow creates an office task pinned to a specific
// workflow id, bypassing the workspace's default office_workflow_id. Its
// only production caller (as of WO-36) is the routines dispatcher, which
// pins a materialized heavy-routine run to the dedicated Routine workflow.
//
// routineID is the firing routine's id, persisted as the task-boundary
// causation carrier's routine attribution (AC-OFFICE-RUN-CAUSATION-001.14/.24):
// a routine fire has no creating run, so the carrier's creating run
// identifier, causation identifier, and depth are the AC.24 root values
// (empty/empty/0), while the routine attribution, actor kind `system`,
// and human-rooted `false` still apply, keeping the routine chargeable
// for every run a later task-assigned wake queues off this task.
func (a *taskCreatorAdapter) CreateOfficeTaskInWorkflow(
	ctx context.Context, workspaceID, projectID, assigneeAgentID, workflowID, title, description, routineID string,
) (string, error) {
	return a.CreateOfficeTaskInWorkflowWithRequirements(ctx, workspaceID, projectID, assigneeAgentID, workflowID, title, description, routineID, 0)
}

func (a *taskCreatorAdapter) CreateOfficeTaskInWorkflowWithRequirements(
	ctx context.Context, workspaceID, projectID, assigneeAgentID, workflowID, title, description, routineID string, requiredSubtasks int,
) (string, error) {
	return a.CreateOfficeTaskInWorkflowWithContext(
		ctx, workspaceID, assigneeAgentID, workflowID, title, description, routineID,
		officeroutines.RoutineTaskOptions{ProjectID: projectID, RequiredSubtaskCount: requiredSubtasks},
	)
}

func (a *taskCreatorAdapter) CreateOfficeTaskInWorkflowWithContext(
	ctx context.Context, workspaceID, assigneeAgentID, workflowID, title, description, routineID string,
	options officeroutines.RoutineTaskOptions,
) (string, error) {
	metadata := map[string]interface{}{
		// The Routine workflow's start step carries on_enter:
		// auto_start_agent, but a materialized run lands directly on that
		// step rather than transitioning into it, so nothing would
		// otherwise evaluate on_enter for it. This opts the task into
		// handleTaskCreated's create-time on_enter evaluation.
		models.MetaKeyAutoStartOnCreate: true,
	}
	if assigneeAgentID != "" {
		// The Routine workflow's start step pins no agent (routine.yml), so
		// the kanban auto-start path's fallback read of
		// task.Metadata[MetaKeyAgentProfileID] is what lets a materialized
		// heavy-routine task actually launch with the routine's assignee.
		metadata[models.MetaKeyAgentProfileID] = assigneeAgentID
	}
	// The full carrier set is written explicitly, including the
	// empty/zero root values, so the read side's carrierPresent can tell
	// this task apart from one that never carried a carrier at all — an
	// omitted key reads as a defect (AC-OFFICE-RUN-CAUSATION-001.10
	// "absent"), not as this deliberate root. Carried through the trusted
	// OfficeCarrierMetadata field (AC-OFFICE-RUN-CAUSATION-001.17), not
	// Metadata, so it survives create-time stripping.
	carrierMetadata := map[string]interface{}{
		models.MetaKeyOfficeCarrierCausationID:    "",
		models.MetaKeyOfficeCarrierCausationDepth: 0,
		models.MetaKeyOfficeCarrierCreatingRunID:  "",
		models.MetaKeyOfficeCarrierHumanRooted:    false,
		models.MetaKeyOfficeCarrierRoutineID:      routineID,
		models.MetaKeyOfficeCarrierActorKind:      string(runsmodels.ActorKindSystem),
		models.MetaKeyOfficeCarrierActorID:        "",
	}
	metadata, approvalErr := a.withOfficeApproval(ctx, workspaceID, metadata)
	if approvalErr != nil {
		return "", approvalErr
	}
	result, err := a.taskSvc.CreateTask(ctx, &taskservice.CreateTaskRequest{ //nolint:exhaustruct
		WorkspaceID:            workspaceID,
		WorkflowID:             workflowID,
		Title:                  title,
		Description:            description,
		ProjectID:              options.ProjectID,
		AssigneeAgentProfileID: assigneeAgentID,
		Metadata:               metadata,
		OfficeCarrierMetadata:  carrierMetadata,
		RequiredSubtaskCount:   options.RequiredSubtaskCount,
		BlockedBy:              append([]string(nil), options.BlockedBy...),
		Origin:                 models.TaskOriginOnboarding,
	})
	if err != nil {
		return "", err
	}
	return result.Task.ID, nil
}

// CreateOfficeSubtask receives carrierMetadata already resolved server-side
// from the causing run's record (or nil), and forwards it through the
// trusted ChildTaskSpec.OfficeCarrierMetadata field so it survives
// create-time stripping the same way a request-body-forged carrier does
// not (AC-OFFICE-RUN-CAUSATION-001.17).
func (a *taskCreatorAdapter) CreateOfficeSubtask(
	ctx context.Context,
	parentTaskID, assigneeAgentID, title, description string,
	carrierMetadata map[string]interface{}, relations officeshared.AgentTaskRelations,
) (string, error) {
	parent, err := a.taskSvc.GetTask(ctx, parentTaskID)
	if err != nil {
		return "", err
	}
	metadata, err := a.withOfficeApproval(ctx, parent.WorkspaceID, nil)
	if err != nil {
		return "", err
	}
	taskID, err := a.taskSvc.CreateChildTask(ctx, parent, taskservice.ChildTaskSpec{
		Title:                 title,
		Description:           description,
		AgentProfileID:        assigneeAgentID,
		Metadata:              metadata,
		OfficeCarrierMetadata: carrierMetadata,
		BlockedBy:             relations.BlockedBy,
		WorkspaceMode:         relations.WorkspaceMode,
	})
	return taskID, mapAgentRelationError(err, relations)
}

// routineWakeupAdapter bridges the routines package's WakeupEnqueuer
// interface to the concrete office sqlite repo + wakeup dispatcher.
// Defined here (not in the routines package) so the routines package
// stays free of office/repository/sqlite imports — keeping the
// dependency direction routines → wakeup (via interface) and never the
// reverse.
type routineWakeupAdapter struct {
	repo       *officesqlite.Repository
	dispatcher *officewakeup.Dispatcher
}

func (a *routineWakeupAdapter) CreateWakeupRequest(
	ctx context.Context, req *officeroutines.WakeupRequest,
) error {
	row := &officesqlite.WakeupRequest{
		ID:             req.ID,
		AgentProfileID: req.AgentProfileID,
		Source:         req.Source,
		Reason:         req.Reason,
		Payload:        req.Payload,
		RequestedAt:    req.RequestedAt,
		CausationID:    req.CausationID,
	}
	if req.IdempotencyKey != "" {
		row.IdempotencyKey = sql.NullString{String: req.IdempotencyKey, Valid: true}
	}
	if err := a.repo.CreateWakeupRequest(ctx, row); err != nil {
		if errors.Is(err, officesqlite.ErrWakeupIdempotencyConflict) {
			runsservice.ReportDurableDedup(runsservice.QueueSourceWakeup, req.Reason, req.IdempotencyKey, req.AgentProfileID)
			// Wraps both sentinels so a caller can check either: routines
			// callers key off ErrWakeupAlreadyRequested to treat this as
			// success by another route, while errors.Is against the
			// sqlite-layer ErrWakeupIdempotencyConflict still matches.
			return fmt.Errorf("%w: %w", officeroutines.ErrWakeupAlreadyRequested, err)
		}
		return err
	}
	return nil
}

func (a *routineWakeupAdapter) Dispatch(ctx context.Context, requestID string) error {
	return a.dispatcher.Dispatch(ctx, requestID)
}

func (a *routineWakeupAdapter) FailWakeupRequest(ctx context.Context, requestID, reason string) error {
	return a.repo.MarkWakeupRequestFailed(ctx, requestID, reason)
}

// configSyncerAdapter bridges config.ConfigService to the onboarding.ConfigSyncer
// interface by converting config.ImportResult to onboarding.ApplyResult.
type configSyncerAdapter struct {
	svc *officeconfig.ConfigService
}

func (a *configSyncerAdapter) ApplyIncoming(ctx context.Context, workspaceID string) (*officeonboarding.ApplyResult, error) {
	result, err := a.svc.ApplyIncoming(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	return &officeonboarding.ApplyResult{
		CreatedCount: result.CreatedCount,
		UpdatedCount: result.UpdatedCount,
		Warnings:     result.Warnings,
	}, nil
}

// workflowEnsurerAdapter wraps the task repo to satisfy onboarding.WorkflowEnsurer.
type workflowEnsurerAdapter struct {
	repo *tasksqlite.Repository
}

func (a *workflowEnsurerAdapter) EnsureOfficeWorkflow(ctx context.Context, workspaceID string) (string, error) {
	return a.repo.EnsureOfficeWorkflow(ctx, workspaceID)
}

func (a *workflowEnsurerAdapter) EnsureOfficeDefaultWorkflow(ctx context.Context, workspaceID string) (string, error) {
	return a.repo.EnsureOfficeDefaultWorkflow(ctx, workspaceID)
}

func (a *workflowEnsurerAdapter) EnsureRoutineWorkflow(ctx context.Context, workspaceID string) (string, error) {
	return a.repo.EnsureRoutineWorkflow(ctx, workspaceID)
}

// workspaceSettingsProviderAdapter implements dashboard.SettingsProvider using
// the filesystem-based config loader and writer.
type workspaceSettingsProviderAdapter struct {
	loader *configloader.ConfigLoader
	writer *configloader.FileWriter
}

func (a *workspaceSettingsProviderAdapter) GetSettings(workspaceName string) (*officedashboard.WorkspaceSettings, error) {
	ws, err := a.loader.GetWorkspace(workspaceName)
	if err != nil {
		// Workspace not found in config loader — return defaults.
		return &officedashboard.WorkspaceSettings{
			Name:                   workspaceName,
			PermissionHandlingMode: "human",
			RecoveryLookbackHours:  24,
		}, nil
	}
	mode := string(ws.Settings.PermissionHandlingMode)
	if mode == "" {
		mode = "human"
	}
	lookback := ws.Settings.RecoveryLookbackHours
	if lookback == 0 {
		lookback = 24
	}
	return &officedashboard.WorkspaceSettings{
		Name:                   ws.Settings.Name,
		Description:            ws.Settings.Description,
		PermissionHandlingMode: mode,
		RecoveryLookbackHours:  lookback,
	}, nil
}

func (a *workspaceSettingsProviderAdapter) UpdatePermissionHandlingMode(workspaceName, mode string) error {
	ws, err := a.loader.GetWorkspace(workspaceName)
	if err != nil {
		// Workspace not in loader — write a minimal kandev.yml.
		ws = &configloader.WorkspaceConfig{
			Name: workspaceName,
			Settings: configloader.WorkspaceSettings{
				Name: workspaceName,
			},
		}
	}
	settings := ws.Settings
	settings.PermissionHandlingMode = configloader.PermissionHandlingMode(mode)
	data, err := configloader.MarshalSettings(settings)
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	return a.writer.WriteRawSettings(workspaceName, data)
}

func (a *workspaceSettingsProviderAdapter) UpdateRecoveryLookbackHours(workspaceName string, hours int) error {
	ws, err := a.loader.GetWorkspace(workspaceName)
	if err != nil {
		ws = &configloader.WorkspaceConfig{
			Name: workspaceName,
			Settings: configloader.WorkspaceSettings{
				Name: workspaceName,
			},
		}
	}
	settings := ws.Settings
	settings.RecoveryLookbackHours = hours
	data, err := configloader.MarshalSettings(settings)
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	return a.writer.WriteRawSettings(workspaceName, data)
}
