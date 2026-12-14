package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"github.com/google/uuid"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
)

// CommentWriter is the comment mutation dependency used by runtime actions.
type CommentWriter interface {
	CreateComment(ctx context.Context, comment *models.TaskComment) error
}

// TaskCreator is the task mutation dependency used by runtime actions.
type TaskCreator interface {
	// CreateOfficeTaskAsAgent's causingRunID is the run this task creation
	// happened inside (AC-OFFICE-RUN-CAUSATION-001.5), empty when there is
	// none.
	CreateOfficeTaskAsAgent(
		ctx context.Context,
		callerAgentID string,
		workspaceID string,
		projectID string,
		assigneeAgentID string,
		title string,
		description string,
		causingRunID string,
		relations shared.AgentTaskRelations,
	) (string, error)
	// CreateOfficeSubtaskAsAgent's causingRunID is the run this subtask
	// creation happened inside (AC-OFFICE-RUN-CAUSATION-001.5), empty when
	// there is none.
	CreateOfficeSubtaskAsAgent(
		ctx context.Context,
		callerAgentID string,
		parentTaskID string,
		assigneeAgentID string,
		title string,
		description string,
		causingRunID string,
		relations shared.AgentTaskRelations,
	) (string, error)
	GetTaskWorkspaceID(ctx context.Context, taskID string) (string, error)
	GetTaskProjectID(ctx context.Context, taskID string) (string, error)
}

// CreateTaskInput contains the supported root and child task fields.
type CreateTaskInput struct {
	Title                 string   `json:"title"`
	Description           string   `json:"description"`
	ParentTaskID          string   `json:"parent_id"`
	AssigneeAgentID       string   `json:"assignee"`
	ProjectID             string   `json:"project_id"`
	Priority              string   `json:"priority"`
	BlockedBy             []string `json:"blocked_by"`
	WorkspaceMode         string   `json:"workspace_mode"`
	WorkspaceGroupID      string   `json:"workspace_group_id"`
	DefaultChildWorkspace string   `json:"default_child_workspace"`
	DefaultChildOrdering  string   `json:"default_child_ordering"`
}

var errTaskTitleRequired = fmt.Errorf("task title is required")

func (i CreateTaskInput) unsupportedField() string {
	fields := []struct {
		name    string
		present bool
	}{
		{"priority", strings.TrimSpace(i.Priority) != ""},
		{"workspace_group_id", strings.TrimSpace(i.WorkspaceGroupID) != ""},
		{"default_child_workspace", strings.TrimSpace(i.DefaultChildWorkspace) != ""},
		{"default_child_ordering", strings.TrimSpace(i.DefaultChildOrdering) != ""},
	}
	for _, field := range fields {
		if field.present {
			return field.name
		}
	}
	return ""
}

// CreateTask creates a root Office task or a child of the requested parent.
// Both are an Office trigger (AC-OFFICE-RUN-CAUSATION-001.5): runCtx.RunID
// is threaded through as the causing run, so the task-boundary causation
// carrier gets persisted on the new task either way.
func (a *Actions) CreateTask(ctx context.Context, runCtx RunContext, input CreateTaskInput) (string, error) {
	if runCtx.Capabilities.ChatProjectID != "" {
		if input.ProjectID != "" && input.ProjectID != runCtx.Capabilities.ChatProjectID {
			return "", ErrTaskOutOfScope
		}
		input.ProjectID = runCtx.Capabilities.ChatProjectID
		if input.ParentTaskID == runCtx.TaskID {
			return "", ErrTaskOutOfScope
		}
	}
	if input.ParentTaskID != "" {
		if !runCtx.Capabilities.Allows(CapabilityCreateSubtask) {
			return "", ErrCapabilityDenied
		}
		if !runCtx.CanMutateTask(input.ParentTaskID) {
			return "", ErrTaskOutOfScope
		}
	} else if !runCtx.Capabilities.Allows(CapabilityCreateTask) {
		return "", ErrCapabilityDenied
	}
	if strings.TrimSpace(runCtx.WorkspaceID) == "" {
		return "", ErrWorkspaceOutOfScope
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return "", errTaskTitleRequired
	}
	input.AssigneeAgentID = strings.TrimSpace(input.AssigneeAgentID)
	relations, err := normalizeTaskRelations(input)
	if err != nil {
		return "", err
	}
	if a.deps.Tasks == nil {
		return "", fmt.Errorf("%w: tasks", ErrRuntimeDependencyMissing)
	}
	if input.ParentTaskID == "" {
		if err := a.resolveRootTaskProject(ctx, runCtx, &input); err != nil {
			return "", err
		}
	}
	if err := a.validateTaskRelations(ctx, runCtx.WorkspaceID, input); err != nil {
		return "", err
	}
	if err := a.validateBlockerScope(ctx, runCtx, relations.BlockedBy); err != nil {
		return "", err
	}
	if input.ParentTaskID != "" {
		return a.deps.Tasks.CreateOfficeSubtaskAsAgent(
			ctx, runCtx.AgentID, input.ParentTaskID, input.AssigneeAgentID, input.Title, input.Description,
			runCtx.RunID, relations,
		)
	}
	return a.deps.Tasks.CreateOfficeTaskAsAgent(
		ctx, runCtx.AgentID, runCtx.WorkspaceID, input.ProjectID, input.AssigneeAgentID, input.Title, input.Description,
		runCtx.RunID, relations,
	)
}

// resolveRootTaskProject fills input.ProjectID for a root task (no parent)
// when the caller omitted it: first from the run's current task project,
// then — only if the workspace has projects to choose from — a
// caller-correctable ErrProjectRequired naming them, instead of silently
// creating a task whose office cost events can never roll up to a project
// budget. A workspace with no projects at all creates as before (nothing to
// attribute to).
func (a *Actions) resolveRootTaskProject(ctx context.Context, runCtx RunContext, input *CreateTaskInput) error {
	if input.ProjectID != "" {
		return nil
	}
	if taskID := strings.TrimSpace(runCtx.TaskID); taskID != "" {
		projectID, err := a.deps.Tasks.GetTaskProjectID(ctx, taskID)
		if err != nil {
			return err
		}
		if projectID != "" {
			input.ProjectID = projectID
			return nil
		}
	}
	if a.deps.Projects == nil {
		return nil
	}
	projects, err := a.deps.Projects.ListProjects(ctx, runCtx.WorkspaceID)
	if err != nil {
		return err
	}
	if len(projects) == 0 {
		return nil
	}
	ids := make([]string, 0, len(projects))
	for _, project := range projects {
		if project != nil {
			ids = append(ids, project.ID)
		}
	}
	return fmt.Errorf("%w: workspace has projects [%s], specify project_id", ErrProjectRequired, strings.Join(ids, ", "))
}

func (a *Actions) validateTaskRelations(ctx context.Context, workspaceID string, input CreateTaskInput) error {
	if input.ProjectID != "" {
		if err := a.validateTaskProject(ctx, workspaceID, input.ProjectID); err != nil {
			return err
		}
	}
	if input.ParentTaskID != "" {
		// The workspace check must run, and deny, before the project check.
		// GetTaskWorkspaceID returns ("", nil) for a missing row, so a nonexistent
		// parent ID mismatches here and never reaches GetTaskProjectID, which errors
		// ("task not found") for the same missing row. Running them in the other
		// order would leak task existence to the caller as a 500-vs-403 oracle.
		parentWorkspaceID, err := a.deps.Tasks.GetTaskWorkspaceID(ctx, input.ParentTaskID)
		if err != nil {
			return fmt.Errorf("get parent task workspace: %w", err)
		}
		if parentWorkspaceID != workspaceID {
			return ErrWorkspaceOutOfScope
		}
		parentProjectID, err := a.deps.Tasks.GetTaskProjectID(ctx, input.ParentTaskID)
		if err != nil {
			return fmt.Errorf("get parent task project: %w", err)
		}
		if input.ProjectID != "" && input.ProjectID != parentProjectID {
			return ErrWorkspaceOutOfScope
		}
	}
	if input.AssigneeAgentID != "" {
		if a.deps.AgentModifier == nil {
			return fmt.Errorf("%w: agents", ErrRuntimeDependencyMissing)
		}
		agent, err := a.deps.AgentModifier.GetAgentInstance(ctx, input.AssigneeAgentID)
		if err != nil || agent == nil || agent.ID != input.AssigneeAgentID || agent.WorkspaceID != workspaceID {
			return ErrWorkspaceOutOfScope
		}
	}
	return nil
}

func (a *Actions) validateTaskProject(ctx context.Context, workspaceID, projectID string) error {
	if a.deps.Projects == nil {
		return fmt.Errorf("%w: projects", ErrRuntimeDependencyMissing)
	}
	projects, err := a.deps.Projects.ListProjects(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, project := range projects {
		if project != nil && project.ID == projectID && project.WorkspaceID == workspaceID {
			return nil
		}
	}
	return ErrWorkspaceOutOfScope
}

// TaskStatusUpdater is the task status mutation dependency used by runtime actions.
type TaskStatusUpdater interface {
	UpdateTaskStatusAsAgent(ctx context.Context, update TaskStatusUpdate) error
}

// PendingApprovalsError identifies a status update redirected to review because
// one or more required approvers have not approved it yet.
type PendingApprovalsError interface {
	error
	PendingApproverIDs() []string
}

// StatusValidationError identifies caller-correctable task status input.
type StatusValidationError interface {
	error
	IsTaskStatusValidationError()
}

// AgentCreator is the agent mutation dependency used by runtime actions.
type AgentCreator interface {
	CreateAgentInstanceWithCaller(
		ctx context.Context,
		agent *models.AgentInstance,
		callerAgent *models.AgentInstance,
		reason string,
	) error
}

// ProjectManager is the project dependency used by runtime actions.
type ProjectManager interface {
	ListProjects(ctx context.Context, workspaceID string) ([]*models.Project, error)
	CreateProject(ctx context.Context, project *models.Project) error
}

// ApprovalRequester is the approval creation dependency used by runtime actions.
type ApprovalRequester interface {
	CreateApprovalWithActivity(ctx context.Context, approval *models.Approval) error
}

// RunSpawner is the run queue dependency used by runtime actions.
type RunSpawner interface {
	QueueRunWithActor(
		ctx context.Context,
		agentInstanceID, reason, payload, idempotencyKey string,
		actorKind runsmodels.ActorKind, actorID string,
		causingRunID string,
	) (runsservice.QueueOutcome, error)
}

// AgentModifier is the agent update dependency used by runtime actions.
type AgentModifier interface {
	GetAgentInstance(ctx context.Context, idOrName string) (*models.AgentInstance, error)
	UpdateAgentInstancePatch(ctx context.Context, agent *models.AgentInstance, expectedPermissions *string) error
}

// SkillManager is the skill mutation dependency used by runtime actions.
type SkillManager interface {
	GetSkill(ctx context.Context, id string) (*models.Skill, error)
	DeleteSkill(ctx context.Context, id string) error
}

// ActionDependencies groups service dependencies for runtime actions.
type ActionDependencies struct {
	ChatProjects  ChatProjectReader
	Comments      CommentWriter
	Tasks         TaskCreator
	TaskEditor    TaskEditor
	TaskStatus    TaskStatusUpdater
	Agents        AgentCreator
	Projects      ProjectManager
	Approvals     ApprovalRequester
	Runs          RunSpawner
	AgentModifier AgentModifier
	Skills        SkillManager
	Handoff       HandoffDependencies
	TaskReads     TaskReadRelation
}

// CreateProjectInput contains fields an agent may provide when creating a project.
type CreateProjectInput struct {
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	LeadAgentProfileID string   `json:"lead_agent_profile_id"`
	Color              string   `json:"color"`
	BudgetCents        int      `json:"budget_cents"`
	Repositories       []string `json:"repositories"`
	ExecutorConfig     string   `json:"executor_config"`
}

// ListProjects returns projects visible to the current run workspace.
func (a *Actions) ListProjects(ctx context.Context, runCtx RunContext) ([]*models.Project, error) {
	if !runCtx.Capabilities.Allows(CapabilityListProjects) {
		return nil, ErrCapabilityDenied
	}
	if strings.TrimSpace(runCtx.WorkspaceID) == "" {
		return nil, ErrWorkspaceOutOfScope
	}
	if a.deps.Projects == nil {
		return nil, fmt.Errorf("%w: projects", ErrRuntimeDependencyMissing)
	}
	return a.deps.Projects.ListProjects(ctx, runCtx.WorkspaceID)
}

// CreateProject creates a project in the current run workspace.
func (a *Actions) CreateProject(
	ctx context.Context,
	runCtx RunContext,
	input CreateProjectInput,
) (*models.Project, error) {
	if !runCtx.Capabilities.Allows(CapabilityCreateProject) {
		return nil, ErrCapabilityDenied
	}
	if strings.TrimSpace(runCtx.WorkspaceID) == "" {
		return nil, ErrWorkspaceOutOfScope
	}
	if a.deps.Projects == nil {
		return nil, fmt.Errorf("%w: projects", ErrRuntimeDependencyMissing)
	}
	leadAgentProfileID, err := a.validateProjectLead(ctx, runCtx.WorkspaceID, input.LeadAgentProfileID)
	if err != nil {
		return nil, err
	}
	repositories, err := models.EncodeRepositories(input.Repositories)
	if err != nil {
		return nil, err
	}
	project := &models.Project{
		WorkspaceID:        runCtx.WorkspaceID,
		Name:               input.Name,
		Description:        input.Description,
		Status:             models.ProjectStatusActive,
		LeadAgentProfileID: leadAgentProfileID,
		Color:              input.Color,
		BudgetCents:        input.BudgetCents,
		Repositories:       repositories,
		ExecutorConfig:     input.ExecutorConfig,
	}
	if err := a.deps.Projects.CreateProject(ctx, project); err != nil {
		return nil, err
	}
	return project, nil
}

func (a *Actions) validateProjectLead(
	ctx context.Context,
	workspaceID string,
	leadAgentProfileID string,
) (string, error) {
	leadAgentProfileID = strings.TrimSpace(leadAgentProfileID)
	if leadAgentProfileID == "" {
		return "", nil
	}
	if a.deps.AgentModifier == nil {
		return "", fmt.Errorf("%w: agents", ErrRuntimeDependencyMissing)
	}
	agent, err := a.deps.AgentModifier.GetAgentInstance(ctx, leadAgentProfileID)
	if err != nil || agent == nil || agent.ID != leadAgentProfileID || agent.WorkspaceID != workspaceID {
		return "", ErrWorkspaceOutOfScope
	}
	return agent.ID, nil
}

// Actions exposes the syscall-style mutation surface for an Office agent run.
type Actions struct {
	deps ActionDependencies
}

// NewActions creates an agent runtime action surface.
func NewActions(deps ActionDependencies) *Actions {
	return &Actions{deps: deps}
}

func (a *Actions) authorizeTaskWorkspace(ctx context.Context, runCtx RunContext, taskID string) error {
	if strings.TrimSpace(runCtx.WorkspaceID) == "" {
		return nil
	}
	if a.deps.Tasks == nil {
		return fmt.Errorf("%w: tasks", ErrRuntimeDependencyMissing)
	}
	workspaceID, err := a.deps.Tasks.GetTaskWorkspaceID(ctx, taskID)
	if err != nil || workspaceID != runCtx.WorkspaceID {
		return ErrWorkspaceOutOfScope
	}
	return nil
}

// Chat annotations require a current project assignment. Ordinary task runs
// annotate their own task; taskless runs must resolve the target workspace.
type chatTaskDelegation interface {
	AgentChatCanDelegateTask(ctx context.Context, runID, agentID, workspaceID, chatID, targetID, recipientID string) (bool, error)
}

func (a *Actions) canDelegateChatTask(ctx context.Context, runCtx RunContext, taskID, recipientID string) (bool, error) {
	if runCtx.Capabilities.ChatProjectID == "" || !runCtx.Capabilities.Allows(CapabilitySpawnAgentRun) {
		return false, nil
	}
	reader, ok := a.deps.ChatProjects.(chatTaskDelegation)
	if !ok {
		return false, nil
	}
	return reader.AgentChatCanDelegateTask(ctx, runCtx.RunID, runCtx.AgentID, runCtx.WorkspaceID, runCtx.TaskID, taskID, recipientID)
}

func (a *Actions) canAnnotateTask(ctx context.Context, runCtx RunContext, taskID string) error {
	if taskID == WildcardTaskScope {
		return ErrTaskOutOfScope
	}
	if runCtx.Capabilities.ChatProjectID != "" {
		if !runCtx.CanMutateTask(taskID) {
			return ErrTaskOutOfScope
		}
	} else if strings.TrimSpace(runCtx.TaskID) != "" {
		if taskID != runCtx.TaskID {
			return ErrTaskOutOfScope
		}
		return nil
	}
	if strings.TrimSpace(runCtx.WorkspaceID) == "" {
		return ErrWorkspaceOutOfScope
	}
	if a.deps.Tasks == nil {
		return fmt.Errorf("%w: tasks", ErrRuntimeDependencyMissing)
	}
	workspaceID, err := a.deps.Tasks.GetTaskWorkspaceID(ctx, taskID)
	if err != nil {
		return err
	}
	if workspaceID == "" || workspaceID != runCtx.WorkspaceID {
		return ErrTaskOutOfScope
	}
	return nil
}

// PostComment records an agent-authored task comment when the run is scoped for it.
func (a *Actions) PostComment(ctx context.Context, runCtx RunContext, taskID, body string) error {
	if !runCtx.Capabilities.Allows(CapabilityPostComment) {
		return ErrCapabilityDenied
	}
	if strings.TrimSpace(body) == "" {
		return ErrCommentBodyRequired
	}
	taskID = strings.TrimSpace(taskID)
	var chatSourceRunID string
	if err := a.canAnnotateTask(ctx, runCtx, taskID); err != nil {
		if !errors.Is(err, ErrTaskOutOfScope) {
			return err
		}
		allowed, accessErr := a.canDelegateChatTask(ctx, runCtx, taskID, "")
		if accessErr != nil {
			return accessErr
		}
		if !allowed {
			return err
		}
		chatSourceRunID = runCtx.RunID
	}
	if a.deps.Comments == nil {
		return fmt.Errorf("%w: comments", ErrRuntimeDependencyMissing)
	}
	comment := &models.TaskComment{
		ChatSourceRunID: chatSourceRunID,
		ID:              uuid.New().String(),
		TaskID:          taskID,
		AuthorType:      "agent",
		AuthorID:        runCtx.AgentID,
		Body:            body,
		Source:          "agent",
		CreatedAt:       time.Now().UTC(),
	}
	return a.deps.Comments.CreateComment(ctx, comment)
}

// TaskStatusUpdate carries a status mutation plus the originating run identity.
type TaskStatusUpdate struct {
	TaskID       string
	NewStatus    string
	Comment      string
	ActorAgentID string
	RunID        string
	SessionID    string
}

// UpdateTaskStatus updates a task status when the run is scoped for that task.
func (a *Actions) UpdateTaskStatus(
	ctx context.Context,
	runCtx RunContext,
	taskID string,
	status string,
	comment string,
) error {
	if !runCtx.Capabilities.Allows(CapabilityUpdateTaskStatus) {
		return ErrCapabilityDenied
	}
	if !runCtx.CanMutateTask(taskID) {
		return ErrTaskOutOfScope
	}
	if err := a.authorizeTaskWorkspace(ctx, runCtx, taskID); err != nil {
		return err
	}
	if a.deps.TaskStatus == nil {
		return fmt.Errorf("%w: task status", ErrRuntimeDependencyMissing)
	}
	return a.deps.TaskStatus.UpdateTaskStatusAsAgent(ctx, TaskStatusUpdate{
		TaskID:       taskID,
		NewStatus:    status,
		Comment:      comment,
		ActorAgentID: runCtx.AgentID,
		RunID:        runCtx.RunID,
		SessionID:    runCtx.SessionID,
	})
}

// CreateSubtaskInput contains the fields an agent may supply for a new subtask.
type CreateSubtaskInput struct {
	ParentTaskID    string `json:"parent_task_id"`
	AssigneeAgentID string `json:"assignee_agent_id"`
	Title           string `json:"title"`
	Description     string `json:"description"`
}

// CreateSubtask creates a child task using the current agent as the caller.
func (a *Actions) CreateSubtask(
	ctx context.Context,
	runCtx RunContext,
	input CreateSubtaskInput,
) (string, error) {
	if !runCtx.Capabilities.Allows(CapabilityCreateSubtask) {
		return "", ErrCapabilityDenied
	}
	parentTaskID := firstNonEmpty(input.ParentTaskID, runCtx.TaskID)
	if !runCtx.CanMutateTask(parentTaskID) {
		return "", ErrTaskOutOfScope
	}
	if err := a.authorizeTaskWorkspace(ctx, runCtx, parentTaskID); err != nil {
		return "", err
	}
	input.Title = strings.TrimSpace(input.Title)
	if input.Title == "" {
		return "", errTaskTitleRequired
	}
	if a.deps.Tasks == nil {
		return "", fmt.Errorf("%w: tasks", ErrRuntimeDependencyMissing)
	}
	return a.deps.Tasks.CreateOfficeSubtaskAsAgent(
		ctx,
		runCtx.AgentID,
		parentTaskID,
		input.AssigneeAgentID,
		input.Title,
		input.Description,
		runCtx.RunID,
		shared.AgentTaskRelations{},
	)
}

// CreateAgentInput contains fields an agent may provide when creating a new agent.
type CreateAgentInput struct {
	Name                  string `json:"name"`
	Role                  string `json:"role"`
	ReportsTo             string `json:"reports_to"`
	Reason                string `json:"reason"`
	Permissions           string `json:"permissions"`
	DesiredSkills         string `json:"desired_skills"`
	ExecutorPreference    string `json:"executor_preference"`
	BudgetMonthlyCents    int    `json:"budget_monthly_cents"`
	MaxConcurrentSessions int    `json:"max_concurrent_sessions"`
}

// CreateAgent creates an Office agent using the current run agent as caller.
func (a *Actions) CreateAgent(
	ctx context.Context,
	runCtx RunContext,
	caller *models.AgentInstance,
	input CreateAgentInput,
) (*models.AgentInstance, error) {
	if !runCtx.Capabilities.Allows(CapabilityCreateAgent) {
		return nil, ErrCapabilityDenied
	}
	if a.deps.Agents == nil {
		return nil, fmt.Errorf("%w: agents", ErrRuntimeDependencyMissing)
	}
	if _, err := shared.ParsePermissionOverrides(input.Permissions); err != nil {
		return nil, fmt.Errorf("%w: %w", shared.ErrForbidden, err)
	}
	reportsTo := input.ReportsTo
	if reportsTo == "" {
		reportsTo = runCtx.AgentID
	}
	agent := &models.AgentInstance{
		WorkspaceID:           runCtx.WorkspaceID,
		Name:                  input.Name,
		Role:                  models.AgentRole(input.Role),
		ReportsTo:             reportsTo,
		Permissions:           input.Permissions,
		DesiredSkills:         input.DesiredSkills,
		ExecutorPreference:    input.ExecutorPreference,
		BudgetMonthlyCents:    input.BudgetMonthlyCents,
		MaxConcurrentSessions: input.MaxConcurrentSessions,
	}
	newCaps := FromAgent(agent)
	if newCaps.CanUpdateTasks && !runCtx.Capabilities.CanUpdateTasks {
		return nil, ErrCapabilityDenied
	}
	if !runCtx.Capabilities.CanUpdateTaskStatus && newCaps.CanUpdateTaskStatus {
		return nil, ErrCapabilityDenied
	}
	if err := a.deps.Agents.CreateAgentInstanceWithCaller(ctx, agent, caller, input.Reason); err != nil {
		return nil, err
	}
	return agent, nil
}

// RequestApprovalInput contains fields for a runtime-created approval request.
type RequestApprovalInput struct {
	Type       string                 `json:"type"`
	TargetType string                 `json:"target_type"`
	TargetID   string                 `json:"target_id"`
	Reason     string                 `json:"reason"`
	Payload    map[string]interface{} `json:"payload"`
}

// RequestApproval creates a pending approval under the current run identity.
func (a *Actions) RequestApproval(
	ctx context.Context,
	runCtx RunContext,
	input RequestApprovalInput,
) (*models.Approval, error) {
	if !runCtx.Capabilities.Allows(CapabilityRequestApproval) {
		return nil, ErrCapabilityDenied
	}
	if a.deps.Approvals == nil {
		return nil, fmt.Errorf("%w: approvals", ErrRuntimeDependencyMissing)
	}
	payload, err := approvalPayload(runCtx, input)
	if err != nil {
		return nil, err
	}
	approval := &models.Approval{
		WorkspaceID:               runCtx.WorkspaceID,
		Type:                      input.Type,
		RequestedByAgentProfileID: runCtx.AgentID,
		Payload:                   payload,
	}
	if err := a.deps.Approvals.CreateApprovalWithActivity(ctx, approval); err != nil {
		return nil, err
	}
	return approval, nil
}

// SpawnAgentRunInput contains fields for queuing another agent run.
type SpawnAgentRunInput struct {
	AgentID        string                 `json:"agent_id"`
	Reason         string                 `json:"reason"`
	Payload        map[string]interface{} `json:"payload"`
	IdempotencyKey string                 `json:"idempotency_key"`
}

// maxSpawnAgentRunReasonLength bounds SpawnAgentRunInput.Reason. Reason is
// agent-supplied and reaches office_run_dedup_total /
// office_run_dedup_keyless_total as an expvar.Map label; those maps never
// evict, so an unbounded Reason would let a caller grow them without limit.
const maxSpawnAgentRunReasonLength = 100

// SpawnAgentRun queues a run for an agent in the same workspace, attributed
// to the invoking agent (runCtx.AgentID) as the actor
// (AC-OFFICE-RUN-CAUSATION-001.15) and chained to the invoking run
// (runCtx.RunID) as its causing run (AC-OFFICE-RUN-CAUSATION-001.3/.4): a
// run queued by a runtime action is attributed to the run that performed
// it, and inherits its causation depth plus one rather than rooting a new
// chain. This is always a genuine agent actor and a genuine causing run:
// this method only runs inside an already-executing agent's own tool-call
// session, so runCtx.AgentID/RunID are never empty or unverified. When the
// target agent is the invoking agent itself, this is exactly the
// self-trigger case REQ-OFFICE-LAUNCH-SAFETY-004's refusal gate exists to
// bound.
//
// A non-empty agent-supplied key is prefixed with the calling run's id
// (agent:<callerRunID>:<key>) so a retry of the same run reuses the run id
// and still dedupes, while a later run gets a different prefix and is not
// suppressed. With no caller run id the request enqueues keyless
// (cause=unresolved) rather than risk colliding across runs. An empty key is
// NOT prefixed: the agent expressed no dedup intent (cause=by_design), and
// prefixing it would collapse every no-dedup-intent call inside one run onto
// a single key, suppressing every call after the first.
func (a *Actions) SpawnAgentRun(
	ctx context.Context,
	runCtx RunContext,
	input SpawnAgentRunInput,
) error {
	if !runCtx.Capabilities.Allows(CapabilitySpawnAgentRun) {
		return ErrCapabilityDenied
	}
	if a.deps.Runs == nil || a.deps.AgentModifier == nil {
		return fmt.Errorf("%w: runs", ErrRuntimeDependencyMissing)
	}
	if len(input.Reason) > maxSpawnAgentRunReasonLength {
		return ErrReasonTooLong
	}
	// AC-OFFICE-LAUNCH-SAFETY-004.3: an agent-requested enqueue must name a
	// registry member, not free text of its own choosing (the empty string
	// included). This runs before the authoritative enqueue and before any
	// dependency lookup, so it is not one of the ordered refusal gates,
	// records no idempotency key, and consumes neither self-trigger
	// allowance.
	if _, ok := shared.WakeReasonRegistry[input.Reason]; !ok {
		return fmt.Errorf("%w: %q", ErrInvalidWakeReason, input.Reason)
	}
	target, err := a.deps.AgentModifier.GetAgentInstance(ctx, input.AgentID)
	if err != nil {
		return err
	}
	if target.WorkspaceID != runCtx.WorkspaceID {
		return ErrWorkspaceOutOfScope
	}
	payloadMap := input.Payload
	if payloadMap == nil {
		payloadMap = map[string]interface{}{}
	}
	if err := a.validateChatTaskTarget(ctx, runCtx, payloadMap); err != nil {
		// Cross-card dispatch uses the existing task's assigned runner and the
		// normal assignment wake, without arbitrary reason or payload fields.
		taskID, _ := payloadMap["task_id"].(string)
		if !errors.Is(err, ErrTaskOutOfScope) || taskID == "" ||
			input.Reason != shared.RunReasonTaskAssigned || len(payloadMap) != 1 {
			return err
		}
		allowed, accessErr := a.canDelegateChatTask(ctx, runCtx, taskID, target.ID)
		if accessErr != nil {
			return accessErr
		}
		if !allowed {
			return err
		}
	}
	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return err
	}
	key := ""
	switch {
	case input.IdempotencyKey == "":
		runsservice.ReportKeylessEnqueue(input.Reason, runsservice.KeylessCauseByDesign, "")
	case runCtx.RunID != "":
		key = fmt.Sprintf("agent:%s:%s", runCtx.RunID, input.IdempotencyKey)
	default:
		runsservice.ReportKeylessEnqueue(input.Reason, runsservice.KeylessCauseUnresolved, "no_caller_run")
	}
	_, err = a.deps.Runs.QueueRunWithActor(ctx, target.ID, input.Reason, string(payload),
		key, runsmodels.ActorKindAgent, runCtx.AgentID, runCtx.RunID)
	return err
}

func (a *Actions) validateChatTaskTarget(ctx context.Context, runCtx RunContext, payload map[string]interface{}) error {
	projectID := runCtx.Capabilities.ChatProjectID
	if projectID == "" {
		return nil
	}
	rawTaskID, present := payload["task_id"]
	if !present {
		return nil
	}
	taskID, ok := rawTaskID.(string)
	if !ok || taskID == "" || !runCtx.CanMutateTask(taskID) {
		return ErrTaskOutOfScope
	}
	if a.deps.ChatProjects == nil {
		return fmt.Errorf("%w: chat projects", ErrRuntimeDependencyMissing)
	}
	allowed, err := a.deps.ChatProjects.AgentChatProjectCanRunTask(
		ctx, runCtx.WorkspaceID, projectID, runCtx.AgentID, taskID,
	)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrTaskOutOfScope
	}
	return nil
}

// ModifyAgentInput contains agent fields an authorized runtime may update.
type ModifyAgentInput struct {
	Name                  *string `json:"name,omitempty"`
	Role                  *string `json:"role,omitempty"`
	ReportsTo             *string `json:"reports_to,omitempty"`
	Permissions           *string `json:"permissions,omitempty"`
	DesiredSkills         *string `json:"desired_skills,omitempty"`
	ExecutorPreference    *string `json:"executor_preference,omitempty"`
	BudgetMonthlyCents    *int    `json:"budget_monthly_cents,omitempty"`
	MaxConcurrentSessions *int    `json:"max_concurrent_sessions,omitempty"`
}

// ModifyAgent updates another agent in the same workspace.
func (a *Actions) ModifyAgent(
	ctx context.Context,
	runCtx RunContext,
	agentID string,
	input ModifyAgentInput,
) (*models.AgentInstance, error) {
	if !runCtx.Capabilities.Allows(CapabilityModifyAgents) {
		return nil, ErrCapabilityDenied
	}
	if a.deps.AgentModifier == nil {
		return nil, fmt.Errorf("%w: agents", ErrRuntimeDependencyMissing)
	}
	agent, err := a.deps.AgentModifier.GetAgentInstance(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if agent.WorkspaceID != runCtx.WorkspaceID {
		return nil, ErrWorkspaceOutOfScope
	}
	if input.Permissions != nil {
		if _, err := shared.ParsePermissionOverrides(*input.Permissions); err != nil {
			return nil, fmt.Errorf("%w: %w", shared.ErrForbidden, err)
		}
	}
	var expectedPermissions *string
	if input.Permissions != nil {
		current := agent.Permissions
		expectedPermissions = &current
	}
	updated := *agent
	applyAgentPatch(&updated, input)
	if err := checkTaskUpdateGrant(runCtx.Capabilities, FromAgent(agent), FromAgent(&updated)); err != nil {
		return nil, err
	}
	if err := a.deps.AgentModifier.UpdateAgentInstancePatch(ctx, &updated, expectedPermissions); err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteSkill removes a skill from the current workspace.
func (a *Actions) DeleteSkill(ctx context.Context, runCtx RunContext, skillID string) error {
	if !runCtx.Capabilities.Allows(CapabilityDeleteSkills) {
		return ErrCapabilityDenied
	}
	if a.deps.Skills == nil {
		return fmt.Errorf("%w: skills", ErrRuntimeDependencyMissing)
	}
	skill, err := a.deps.Skills.GetSkill(ctx, skillID)
	if err != nil {
		return err
	}
	if skill.WorkspaceID != runCtx.WorkspaceID {
		return ErrWorkspaceOutOfScope
	}
	return a.deps.Skills.DeleteSkill(ctx, skillID)
}

func approvalPayload(runCtx RunContext, input RequestApprovalInput) (string, error) {
	payload := map[string]interface{}{}
	for k, v := range input.Payload {
		payload[k] = v
	}
	payload["target_type"] = input.TargetType
	payload["target_id"] = input.TargetID
	payload["reason"] = input.Reason
	payload["task_id"] = runCtx.TaskID
	payload["run_id"] = runCtx.RunID
	payload["session_id"] = runCtx.SessionID
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func applyAgentPatch(agent *models.AgentInstance, input ModifyAgentInput) {
	if input.Name != nil {
		agent.Name = *input.Name
	}
	if input.Role != nil {
		agent.Role = models.AgentRole(*input.Role)
	}
	if input.ReportsTo != nil {
		agent.ReportsTo = *input.ReportsTo
	}
	if input.Permissions != nil {
		agent.Permissions = *input.Permissions
	}
	if input.DesiredSkills != nil {
		agent.DesiredSkills = *input.DesiredSkills
	}
	if input.ExecutorPreference != nil {
		agent.ExecutorPreference = *input.ExecutorPreference
	}
	if input.BudgetMonthlyCents != nil {
		agent.BudgetMonthlyCents = *input.BudgetMonthlyCents
	}
	if input.MaxConcurrentSessions != nil {
		agent.MaxConcurrentSessions = *input.MaxConcurrentSessions
	}
}
