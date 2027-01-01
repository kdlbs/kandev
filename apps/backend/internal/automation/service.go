package automation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	executoridentity "github.com/kandev/kandev/internal/executors/identity"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// ErrTaskNotFound is the sentinel that run-cleanup paths check to distinguish
// "the task is already gone — fine, drop the run row anyway" from a real
// upstream failure. TaskDeleter implementations should wrap this when the
// task domain reports a missing row, so this package can recognize the case
// via errors.Is without importing the task repository package (see
// backendapp's taskDeleterAdapter for the production wiring).
var ErrTaskNotFound = errors.New("automation: task not found for cleanup")

// ErrRepositoryNotInWorkspace is returned when a submitted repository_ids
// entry doesn't resolve to a repository belonging to the automation's
// workspace (including a nonexistent repository ID).
var ErrRepositoryNotInWorkspace = errors.New("automation: repository does not belong to this workspace")

// ErrDuplicateRepositoryID is returned when repository_ids contains the
// same ID more than once.
var ErrDuplicateRepositoryID = errors.New("automation: duplicate repository_ids entry")

// ErrRepositoryLookupUnavailable is returned when repository_ids is
// non-empty but no RepositoryLookup has been wired via
// SetRepositoryLookup. Fails closed rather than skipping validation,
// because this check guards cross-workspace repository access.
var ErrRepositoryLookupUnavailable = errors.New("automation: repository validation is not available")

// ErrAutomationNotFound covers both a missing automation and one in a workspace
// the caller cannot reach, so authorization never leaks which of the two it is.
var ErrAutomationNotFound = errors.New("automation: not found")

// ErrAgentProfileNotFound is returned when a create or update names an agent
// profile ID that does not resolve to a live profile row.
//
// Deleting a profile disables the automations bound to it before the row goes
// away, which only ever covered bindings that were valid to begin with. A
// request naming a profile that never existed — or one deleted long enough ago
// that nothing remembers it — sailed straight past that, and the result is the
// exact shape the delete ordering was built to prevent: an enabled automation
// pointed at a profile that isn't there, failing quietly on a schedule.
var ErrAgentProfileNotFound = errors.New("automation: agent profile not found")

var ErrInvalidContinuationPolicy = errors.New("automation: invalid continuation policy")

var (
	ErrManagedScheduleNotFound            = errors.New("automation: managed schedule not found")
	ErrManagedScheduleRevisionConflict    = errors.New("automation: managed schedule revision conflict")
	ErrManagedScheduleIdempotencyConflict = errors.New("automation: managed schedule idempotency conflict")
	ErrManagedScheduleInvalid             = errors.New("automation: managed schedule is invalid")
	ErrManagedDestinationUnavailable      = errors.New("automation: managed conversation destination is unavailable")
)

// ErrAutomationRunNotDispatchable means the run was stopped or otherwise
// settled before its agent turn could be started. The event handler must not
// launch work for this run.
var ErrAutomationRunNotDispatchable = errors.New("automation: run is not dispatchable")

// ErrRunDeferred is returned by a DispatchRun callback whose launch was queued
// for a later replay instead of started. The run stays triggered and bound to
// its task; the replay dispatches it through DispatchRun again.
var ErrRunDeferred = errors.New("automation: run launch deferred")

// RunStopper cancels one exact task/session/turn binding. The bool is false
// when the binding is already terminal or stale; that is not an internal
// failure and must not cancel a successor turn.
type RunStopper interface {
	StopAutomationRun(ctx context.Context, taskID, sessionID, turnID string) (bool, error)
}

// RunLivenessChecker answers whether an exact bound turn is still live or
// blocked. Errors fail closed and leave the run open for a later retry.
type RunLivenessChecker interface {
	AutomationRunLive(ctx context.Context, taskID, sessionID, turnID string) (bool, error)
}

// RunDispatch is the exact identity returned after an agent turn is accepted.
// The service binds it while holding the automation run lock, so stopping or
// deleting an automation cannot race the task/session/turn admission.
type RunDispatch struct {
	TaskID    string
	SessionID string
	TurnID    string
}

// RunDispatcher serializes accepted-turn dispatch with exact-run stop and
// run-history deletion.
type RunDispatcher interface {
	DispatchRun(
		ctx context.Context,
		runID string,
		action ThreadAction,
		reason string,
		dispatch func() (RunDispatch, error),
	) error
}

// DispatchDeferredFixedProfileSuspended identifies a pre-provider circuit wait.
const DispatchDeferredFixedProfileSuspended = "fixed_profile_suspended"

// RunDispatchDeferred marks an error that must leave the admitted run open
// for an explicit recovery action. The automation package deliberately keeps
// this contract generic so the orchestrator can classify native-session
// recovery without creating an import cycle.
type RunDispatchDeferred interface {
	DispatchDeferred() string
}

func isRunDispatchDeferred(err error) bool {
	var deferred RunDispatchDeferred
	return errors.As(err, &deferred)
}

func validateContinuationSettings(policy ContinuationPolicy, maxRuns int) error {
	if policy == "" {
		policy = ContinuationPolicyNewTask
	}
	if policy != ContinuationPolicyNewTask && policy != ContinuationPolicyReuseThread && policy != ContinuationPolicyReusePerPR {
		return fmt.Errorf("%w: %q", ErrInvalidContinuationPolicy, policy)
	}
	if policy == ContinuationPolicyReuseThread && maxRuns != 1 {
		return fmt.Errorf("reuse_thread requires max_concurrent_runs = 1")
	}
	return nil
}

// TaskDeleter deletes a task and cleans up its resources.
// Satisfied by *taskservice.Service; injected to avoid a cyclic import.
// Implementations should return errors wrapping ErrTaskNotFound when the
// task is already gone.
type TaskDeleter interface {
	DeleteTask(ctx context.Context, id string) error
}

// WorkflowLocator resolves the workspace a workflow belongs to. Satisfied by
// the task service; injected to avoid a cyclic import, like TaskDeleter.
//
// Without it the server accepts any non-empty workflow id, so a request naming
// another workspace's workflow is stored verbatim. The editor no longer offers
// those, but a UI filter is not an authorization boundary.
type WorkflowLocator interface {
	WorkflowWorkspaceID(ctx context.Context, workflowID string) (string, error)
}

// WorkflowStepLocator verifies that a workflow step belongs to a workflow in
// the same workspace. It is separate from WorkflowLocator because the task and
// workflow services own these two records in different repositories.
type WorkflowStepLocator interface {
	WorkflowStepBelongs(ctx context.Context, workspaceID, workflowID, stepID string) (bool, error)
}

// AgentProfileLookup answers whether an agent profile ID resolves to a live
// (not soft-deleted) profile row. Satisfied by an adapter over the agent
// settings store and injected rather than imported, for the same reason
// TaskDeleter and WorkflowLocator are: the agent settings controller already
// reaches into this package to disable automations before a profile delete, so
// importing it back here would close the cycle.
//
// Existence only, deliberately. Agent profiles are either workspace-scoped or
// global (an empty workspace_id), and an automation's binding has never been
// checked against either, so answering the narrower "does this row exist" is
// what closes the defect without retroactively invalidating bindings that are
// merely cross-workspace.
//
// The (bool, error) split is load-bearing: a definitive "no such profile" is
// what this rejects, a driver failure is not, and collapsing the two would let
// one flaky read reject a perfectly good binding.
type AgentProfileLookup interface {
	AgentProfileExists(ctx context.Context, profileID string) (bool, error)
}

// ManagedConversationDestinationResolver binds a portable plugin/instance
// reference to the current workspace-owned conversation identity.
type ManagedConversationDestinationResolver interface {
	ResolveManagedConversationDestination(ctx context.Context, workspaceID, pluginID, instanceKey string, expectedRevision uint64) (installationID, conversationID string, paused bool, err error)
}

type ManagedAutomationInputReceipt struct {
	InputID string
	State   string
	Paused  bool
}

type ManagedConversationAutomationDelivery interface {
	EnqueueManagedAutomationInput(ctx context.Context, schedule *Automation, occurrenceID, payload string) (ManagedAutomationInputReceipt, error)
	ReadManagedAutomationInput(ctx context.Context, schedule *Automation, inputID string) (ManagedAutomationInputReceipt, error)
}

// Service coordinates automation operations.
type Service struct {
	mcpDefinitions           MCPDefinitionReader
	mcpBuiltinPolicy         MCPBuiltinPolicyReader
	executorContext          func(context.Context, string, string) (context.Context, error)
	pluginAutomation         PluginAutomationProvider
	pluginToolOptions        PluginToolOptionsProvider
	pluginToolCatalogChanged func()
	store                    *Store
	eventBus                 bus.EventBus
	logger                   *logger.Logger
	taskDeleter              TaskDeleter // optional; nil-safe
	runStopper               RunStopper  // optional; wired by the orchestrator composition
	runLiveness              RunLivenessChecker
	prTasks                  PRTaskController // optional; wired by the orchestrator composition
	// workflowLocator gates workflow ownership. Optional: when nil (isolated
	// tests) ownership is not enforced.
	workflowLocator WorkflowLocator
	// workflowStepLocator gates the relationship between a workflow and its
	// selected step. Optional for isolated tests, but wired in production.
	workflowStepLocator WorkflowStepLocator

	// repoLookup validates repository_ids on create/update — every ID must
	// resolve to a repository belonging to the automation's workspace. Nil
	// = validation skipped (not yet wired at startup, or an isolated test).
	repoLookup                   RepositoryLookup
	credentialValidator          CredentialValidator
	personalCredentialValidator  PersonalCredentialBindingValidator
	workspaceOwnerLookup         func(context.Context, string) (string, error)
	workspaceOwnerRevisionLookup func(context.Context, string) (int64, error)
	credentialCreatorNameLookup  func(context.Context, string) (string, error)
	credentialRepositoryReader   CredentialRepositoryReader
	credentialSecretStore        CredentialSecretStore
	credentialOwnerContext       CredentialOwnerContext
	credentialCreatorAccess      CredentialCreatorAccess
	sharedSecretEligibility      SharedSecretEligibility
	sharedSecretUseRecorder      SharedSecretUseRecorder

	// taskOriginLookup resolves a task's workspace and whether it is a hidden
	// automation run. It is used by the merged-PR subscriber and by cleanup so
	// visible automation-created tasks are never treated as disposable runs.
	// Nil = not wired; the github_pr_merged trigger type then never fires.
	taskOriginLookup TaskOriginLookup

	// agentProfileLookup validates agent_profile_id on create/update. Nil =
	// validation skipped, like workflowLocator above and unlike repoLookup —
	// see validateAgentProfileID for why this one does not fail closed.
	agentProfileLookup         AgentProfileLookup
	managedDestinationResolver ManagedConversationDestinationResolver
	managedAutomationDelivery  ManagedConversationAutomationDelivery

	// authorizeWorkspace gates automation reads by workspace access. Nil means
	// unscoped internal calls or authentication-disabled installations.
	authorizeWorkspace      func(ctx context.Context, workspaceID string) error
	authorizeWorkspaceScope func(ctx context.Context, workspaceID string, scope authz.Scope) error

	// exportAgentProfileLookup, exportExecutorProfileLookup,
	// exportWorkflowLookup, exportWorkflowStepLookup, and
	// exportRepositoryLookup resolve an automation's descriptor references
	// for the AC-29 YAML export. Unlike the validation-only lookups above,
	// nil is not "skip enforcement" — resolveDescriptors fails closed with
	// ErrExportLookupUnavailable for any reference it cannot resolve because
	// the matching lookup was never wired.
	exportAgentProfileLookup    ExportAgentProfileLookup
	exportExecutorProfileLookup ExportExecutorProfileLookup
	exportWorkflowLookup        ExportWorkflowLookup
	exportWorkflowStepLookup    ExportWorkflowStepLookup
	exportRepositoryLookup      ExportRepositoryLookup

	// exportWorkspaceLookup answers AC-44 step 2's workspace-existence check.
	// Nil is a construction error, not "skip enforcement": the endpoint
	// cannot honour AC-35 without it, so collectExportAutomations fails
	// closed with ErrExportWorkspaceLookupUnavailable rather than falling
	// through to a 200 for a workspace that may never have existed.
	exportWorkspaceLookup ExportWorkspaceLookup

	// runLocks serializes run creation (RecordRun, the concurrency-cap skip
	// insert) against DeleteAllRuns per automation ID. Without this, a run
	// created between DeleteAllRuns' task-id snapshot and its final row
	// purge would have its row deleted without its task ever reaching the
	// TaskDeleter — orphaning the task. Entries are never removed: growth is
	// bounded by the number of distinct automation IDs (~160 B per entry).
	runLocks sync.Map // automationID (string) -> *sync.Mutex
}

// NewService creates a new automation service.
func NewService(store *Store, eventBus bus.EventBus, log *logger.Logger) *Service {
	s := &Service{
		store:    store,
		eventBus: eventBus,
		logger:   log,
	}
	if store != nil && eventBus != nil {
		store.runRecorded = s.publishRunRecorded
	}
	return s
}

// Store returns the underlying store (for scheduler/poller access).
func (s *Service) Store() *Store {
	return s.store
}

// SetTaskDeleter wires the task deletion handler for run cleanup.
// Optional: when nil, run deletion skips task teardown.
func (s *Service) SetTaskDeleter(d TaskDeleter) {
	s.taskDeleter = d
}

// SetRunStopper wires exact automation-turn cancellation. It is kept as a
// narrow interface so the automation package does not depend on the
// orchestrator implementation.
func (s *Service) SetRunStopper(stopper RunStopper) {
	s.runStopper = stopper
}

// SetRunLivenessChecker wires restart reconciliation for exact bound turns.
func (s *Service) SetRunLivenessChecker(checker RunLivenessChecker) {
	s.runLiveness = checker
}

// SetWorkflowLocator wires the workflow ownership check.
func (s *Service) SetWorkflowLocator(l WorkflowLocator) {
	s.workflowLocator = l
}

// SetWorkflowStepLocator wires the workflow-step relationship check.
func (s *Service) SetWorkflowStepLocator(l WorkflowStepLocator) {
	s.workflowStepLocator = l
}

// authorizeWorkflowOwnership rejects a workflow belonging to a workspace other
// than the one the automation is being saved into.
func (s *Service) authorizeWorkflowOwnership(ctx context.Context, workspaceID, workflowID string) error {
	if s.workflowLocator == nil || workflowID == "" {
		return nil
	}
	owner, err := s.workflowLocator.WorkflowWorkspaceID(ctx, workflowID)
	if err != nil {
		return fmt.Errorf("resolve workflow workspace: %w", err)
	}
	if owner != workspaceID {
		return fmt.Errorf("workflow does not belong to this workspace")
	}
	return nil
}

// authorizeWorkflowStepOwnership rejects a step that is not part of the
// selected workflow. A step without a workflow is never a valid binding.
func (s *Service) authorizeWorkflowStepOwnership(ctx context.Context, workspaceID, workflowID, stepID string) error {
	if stepID == "" {
		return nil
	}
	if workflowID == "" {
		return fmt.Errorf("workflow step requires a workflow")
	}
	if s.workflowStepLocator == nil {
		return nil
	}
	belongs, err := s.workflowStepLocator.WorkflowStepBelongs(ctx, workspaceID, workflowID, stepID)
	if err != nil {
		return fmt.Errorf("resolve workflow step: %w", err)
	}
	if !belongs {
		return fmt.Errorf("workflow step does not belong to this workflow")
	}
	return nil
}

// SetAgentProfileLookup wires the agent-profile existence check applied to
// agent_profile_id on create/update.
func (s *Service) SetAgentProfileLookup(l AgentProfileLookup) {
	s.agentProfileLookup = l
}

// SetManagedConversationDestinationResolver wires host-owned destination
// admission and delivery resolution. Managed targets fail closed when it is
// absent.
func (s *Service) SetManagedConversationDestinationResolver(resolver ManagedConversationDestinationResolver) {
	s.managedDestinationResolver = resolver
}

func (s *Service) SetManagedConversationAutomationDelivery(delivery ManagedConversationAutomationDelivery) {
	s.managedAutomationDelivery = delivery
}

// validateAgentProfileID rejects a binding to an agent profile that is not
// there. Without it the only enforcement is executor.PrepareSession at launch
// time — long after the automation has been persisted, scheduled and fired —
// so the automation looks configured on screen and dies on every firing.
//
// Two skips, for different reasons:
//
//   - No lookup wired: skip, matching workflowLocator rather than repoLookup's
//     fail-closed. repoLookup guards cross-workspace repository access, so
//     "unconfigured" must not mean "unchecked" there. This check is referential
//     integrity over an ID that grants nothing, and it applies to nearly every
//     automation rather than only those carrying a repository list — so failing
//     closed would turn one missing wire into "no automation can be saved at
//     all", in a subsystem whose startup is explicitly non-fatal.
//
//   - Empty profileID: accepted, because it is a *different* defect and this is
//     not the change that should fix it. An empty ID is not an inherit-the-
//     default path — nothing on the firing path substitutes a workspace default,
//     and the launch fails with ErrNoAgentProfileID — but the editor's save
//     button still allows it and most of this package's tests construct
//     automations without one. Rejecting it here would refuse data the UI is
//     currently able to produce, which is a product decision, not a defect fix.
func (s *Service) validateAgentProfileID(ctx context.Context, profileID string) error {
	if s.agentProfileLookup == nil || profileID == "" {
		return nil
	}
	exists, err := s.agentProfileLookup.AgentProfileExists(ctx, profileID)
	if err != nil {
		// Surfaced, not swallowed into "missing": a driver failure must not be
		// reported to the user as a profile that does not exist.
		return fmt.Errorf("resolve agent profile %q: %w", profileID, err)
	}
	if !exists {
		return fmt.Errorf("%w: %s", ErrAgentProfileNotFound, profileID)
	}
	return nil
}

// SetWorkspaceAuthorizer wires the per-user workspace-read check. The
// authorizer must return nil for contexts without a request identity.
func (s *Service) SetWorkspaceAuthorizer(fn func(ctx context.Context, workspaceID string) error) {
	s.authorizeWorkspace = fn
}

// SetWorkspaceScopeAuthorizer wires per-user permission checks for mutations.
func (s *Service) SetWorkspaceScopeAuthorizer(fn func(ctx context.Context, workspaceID string, scope authz.Scope) error) {
	s.authorizeWorkspaceScope = fn
}

// SetTaskOriginLookup wires the task workspace/origin resolver used by the
// github_pr_merged trigger subscriber and run cleanup. Must be called before
// Start, following the SetWorkflowLocator precedent.
func (s *Service) SetTaskOriginLookup(l TaskOriginLookup) {
	s.taskOriginLookup = l
}

// TaskOriginLookup returns the wired lookup (may be nil).
func (s *Service) TaskOriginLookup() TaskOriginLookup {
	return s.taskOriginLookup
}

// SetRepositoryLookup wires the repository ownership validator for
// repository bindings on create/update. This is a security control (prevents a
// crafted request attaching another workspace's repository), so an unset
// lookup fails closed for any non-empty repository list rather than silently
// skipping validation.
func (s *Service) SetRepositoryLookup(lookup RepositoryLookup) {
	s.repoLookup = lookup
}

// SetExportAgentProfileLookup wires the agent profile resolver the YAML
// export uses to build exportAgentProfile descriptors.
func (s *Service) SetExportAgentProfileLookup(l ExportAgentProfileLookup) {
	s.exportAgentProfileLookup = l
}

// SetExportExecutorProfileLookup wires the executor profile resolver the
// YAML export uses to build exportExecutorProfile descriptors.
func (s *Service) SetExportExecutorProfileLookup(l ExportExecutorProfileLookup) {
	s.exportExecutorProfileLookup = l
}

// SetExportWorkflowLookup wires the workflow resolver the YAML export uses
// to build exportWorkflow descriptors.
func (s *Service) SetExportWorkflowLookup(l ExportWorkflowLookup) {
	s.exportWorkflowLookup = l
}

// SetExportWorkflowStepLookup wires the workflow step resolver the YAML
// export uses to populate exportWorkflow.Step.
func (s *Service) SetExportWorkflowStepLookup(l ExportWorkflowStepLookup) {
	s.exportWorkflowStepLookup = l
}

// SetExportRepositoryLookup wires the repository resolver the YAML export
// uses to resolve repository_ids to names.
func (s *Service) SetExportRepositoryLookup(l ExportRepositoryLookup) {
	s.exportRepositoryLookup = l
}

// SetExportWorkspaceLookup wires the workspace-existence check the YAML
// export uses for AC-44 step 2.
func (s *Service) SetExportWorkspaceLookup(l ExportWorkspaceLookup) {
	s.exportWorkspaceLookup = l
}

func (s *Service) authorizeWs(ctx context.Context, workspaceID string) error {
	if s.authorizeWorkspace == nil {
		return nil
	}
	return s.authorizeWorkspace(ctx, workspaceID)
}

func (s *Service) authorizeWsScope(ctx context.Context, workspaceID string, scope authz.Scope) error {
	if s.authorizeWorkspaceScope != nil {
		return s.authorizeWorkspaceScope(ctx, workspaceID, scope)
	}
	return s.authorizeWs(ctx, workspaceID)
}

// authorizeAutomation loads an automation and authorizes its workspace,
// returning ErrAutomationNotFound (via the store's not-found) for both a
// missing automation and a foreign one — no existence leak.
func (s *Service) authorizeAutomation(ctx context.Context, id string) error {
	if s.authorizeWorkspace == nil {
		return nil
	}
	a, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return err
	}
	// GetAutomation reports a missing row as (nil, nil), so a stale id — a
	// bookmarked page for a deleted automation, a client retrying after a
	// delete — reaches here with nothing to authorize. Dereferencing it panics
	// the backend on an ordinary not-found.
	if a == nil {
		return ErrAutomationNotFound
	}
	return s.authorizeWorkspace(ctx, a.WorkspaceID)
}

func (s *Service) authorizeAutomationScope(ctx context.Context, id string, scope authz.Scope) error {
	if s.authorizeWorkspaceScope == nil {
		return s.authorizeAutomation(ctx, id)
	}
	a, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return err
	}
	if a == nil {
		return ErrAutomationNotFound
	}
	return s.authorizeWorkspaceScope(ctx, a.WorkspaceID, scope)
}

// --- Automation CRUD ---

// CreateAutomation creates an automation with its initial triggers.
func (s *Service) CreateAutomation(ctx context.Context, req *CreateAutomationRequest) (*Automation, error) {
	if req == nil {
		return nil, errors.New("automation request is required")
	}
	if err := s.authorizeWsScope(ctx, req.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	return s.createAutomation(ctx, req, "", "", "")
}

//nolint:cyclop,funlen,gocognit // The creation boundary preserves provider, trigger, destination, and idempotency checks in order.
func (s *Service) createAutomation(ctx context.Context, req *CreateAutomationRequest, ownerInstallationID, operationID, payloadDigest string) (*Automation, error) {
	if req.Name == "" {
		return nil, fmt.Errorf("name is required")
	}
	if req.WorkspaceID == "" {
		return nil, fmt.Errorf("workspace_id is required")
	}

	maxRuns := req.MaxConcurrentRuns
	if maxRuns <= 0 {
		maxRuns = 1
	}
	continuationPolicy := req.ContinuationPolicy
	if continuationPolicy == "" {
		continuationPolicy = ContinuationPolicyNewTask
	}
	if err := validateContinuationSettings(continuationPolicy, maxRuns); err != nil {
		return nil, err
	}

	taskMode := req.TaskMode
	if taskMode == "" {
		taskMode = TaskModeAutomationRun
	}
	if err := validateManagedDestination(taskMode, req.ManagedDestination); err != nil {
		return nil, err
	}
	if err := s.validateMCPSelection(ctx, req.WorkspaceID, taskMode, req.MCPSelection); err != nil {
		return nil, err
	}
	pluginTools, unlockPluginTools, err := s.pluginToolsForSave(ctx, req.WorkspaceID, req.PluginTools, hasNativePluginToolIntent(ctx), taskMode)
	if err != nil {
		return nil, err
	}
	defer unlockPluginTools()
	var destinationInstallationID, destinationConversationID string
	if taskMode == TaskModeManagedConversation {
		if s.managedDestinationResolver == nil {
			return nil, ErrManagedDestinationUnavailable
		}
		var resolveErr error
		destinationInstallationID, destinationConversationID, _, resolveErr = s.managedDestinationResolver.ResolveManagedConversationDestination(
			ctx, req.WorkspaceID, req.ManagedDestination.PluginID, req.ManagedDestination.InstanceKey, req.ManagedDestination.Revision,
		)
		if resolveErr != nil || destinationInstallationID == "" || destinationConversationID == "" {
			return nil, errors.Join(ErrManagedDestinationUnavailable, resolveErr)
		}
	}
	repositories, err := s.resolveAutomationRepositories(ctx, req.WorkspaceID, req.Repositories, req.RepositoryIDs)
	if err != nil {
		return nil, err
	}
	repositoryMode := RepositoryModeNone
	if len(repositories) > 0 {
		repositoryMode = RepositoryModeSelected
	}
	if req.RepositoryMode != "" && req.RepositoryMode != repositoryMode {
		return nil, fmt.Errorf("%w: %q", ErrInvalidRepositoryMode, req.RepositoryMode)
	}
	repositoryIDs := repositoryIDs(repositories)
	if err := validateAutomationTarget(taskMode, repositoryMode, req.WorkflowID, repositoryIDs); err != nil {
		return nil, err
	}
	// Hidden automation runs may omit a workflow. Visible normal tasks require
	// one, and when a workflow is supplied its ownership and optional starting
	// step are still checked.
	if taskMode != TaskModeManagedConversation {
		if err := s.authorizeWorkflowOwnership(ctx, req.WorkspaceID, req.WorkflowID); err != nil {
			return nil, err
		}
		if err := s.authorizeWorkflowStepOwnership(ctx, req.WorkspaceID, req.WorkflowID, req.WorkflowStepID); err != nil {
			return nil, err
		}
	}
	if err := s.validatePRContinuation(ctx, req.WorkspaceID, req.WorkflowID, continuationPolicy, taskMode, req.PRContinuationSettings); err != nil {
		return nil, err
	}
	for _, ts := range req.Triggers {
		if err := validateTriggerConfig(ts.Type, ts.Config); err != nil {
			return nil, err
		}
	}
	a := &Automation{
		ID:                               req.ID,
		WorkspaceID:                      req.WorkspaceID,
		Name:                             req.Name,
		Description:                      req.Description,
		WorkflowID:                       req.WorkflowID,
		WorkflowStepID:                   req.WorkflowStepID,
		AgentProfileID:                   req.AgentProfileID,
		ExecutorProfileID:                req.ExecutorProfileID,
		TaskMode:                         taskMode,
		ManagedDestination:               req.ManagedDestination,
		ManagedOwnerInstallationID:       ownerInstallationID,
		ManagedDestinationInstallationID: destinationInstallationID,
		ManagedDestinationConversationID: destinationConversationID,
		RepositoryMode:                   repositoryMode,
		Repositories:                     repositories,
		RepositoryIDs:                    repositoryIDs,
		Prompt:                           req.Prompt,
		TaskTitleTemplate:                req.TaskTitleTemplate,
		RetryPolicy:                      req.RetryPolicy,
		PluginTools:                      pluginTools,
		MCPSelection:                     req.MCPSelection.Clone(),
		Enabled:                          true,
		MaxConcurrentRuns:                maxRuns,
		ContinuationPolicy:               continuationPolicy,
		PRContinuationSettings:           req.PRContinuationSettings,
	}
	if req.Enabled != nil {
		a.Enabled = *req.Enabled
	}
	if taskMode != TaskModeManagedConversation {
		if err := s.validateAgentProfileID(ctx, req.AgentProfileID); err != nil {
			return nil, err
		}
	}
	kinds := make([]TriggerType, 0, len(req.Triggers))
	for _, trigger := range req.Triggers {
		kinds = append(kinds, trigger.Type)
	}
	if err := validateTriggerCombination(kinds); err != nil {
		return nil, err
	}
	for _, trigger := range req.Triggers {
		if err := s.validatePluginTrigger(ctx, req.WorkspaceID, trigger.Type, trigger.Config, trigger.Enabled); err != nil {
			return nil, err
		}
	}
	// Validate every trigger config before persisting anything. The cron
	// check is the same one AddTrigger and UpdateTrigger apply: without it an
	// expression the scheduler cannot parse is accepted at creation and
	// rejected on the first edit, and in between the automation simply never
	// fires with nothing on screen to say why. Validating before
	// s.store.CreateAutomation (rather than inside the trigger-creation loop
	// below) means a bad trigger config never leaves behind an orphaned
	// automation row or a partially-created trigger set.
	for _, ts := range req.Triggers {
		if err := validateTriggerConfig(ts.Type, ts.Config); err != nil {
			return nil, err
		}
	}
	a.CreatedByUserID = executoridentity.CreatorUserID(ctx)
	credentialCtx, err := s.executorActorContext(ctx, a.CreatedByUserID, a.ExecutorProfileID, a.WorkspaceID)
	if err != nil {
		return nil, err
	}
	a.Triggers = make([]AutomationTrigger, 0, len(req.Triggers))
	for _, trigger := range req.Triggers {
		a.Triggers = append(a.Triggers, AutomationTrigger{Type: trigger.Type, Enabled: trigger.Enabled})
	}
	var credentialChoices []AutomationCredentialChoice
	if len(req.PersonalCredentialBindings) > 0 {
		if ownerInstallationID != "" {
			return nil, ErrCredentialSettingsUnsupported
		}
		if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
			return nil, err
		}
		credentialChoices, err = s.validatePersonalBindings(credentialCtx, a, req.PersonalCredentialBindings)
		if err != nil {
			return nil, err
		}
		a.CredentialChoices = make([]CredentialChoiceProjection, 0, len(credentialChoices))
		for _, choice := range credentialChoices {
			a.CredentialChoices = append(a.CredentialChoices, CredentialChoiceProjection{
				Kind: choice.Kind, ProfileID: choice.ProfileID, Key: choice.Key, State: choice.State,
				SecretID: choice.SecretID, SecretName: choice.SecretName, SourceSecretID: choice.SourceSecretID,
			})
		}
	}
	if err := s.validateEnabledCredentials(credentialCtx, a, repositoryIDs); err != nil {
		return nil, err
	}
	changed := true
	if ownerInstallationID != "" {
		replayed, err := s.store.CreateManagedSchedule(ctx, a, req.Triggers, operationID, payloadDigest)
		if err != nil {
			return nil, fmt.Errorf("create managed schedule: %w", err)
		}
		changed = !replayed
	} else {
		if err := s.store.CreateAutomationWithCredentialChoices(ctx, a, credentialChoices); err != nil {
			return nil, fmt.Errorf("create automation: %w", err)
		}
		for _, ts := range req.Triggers {
			t := &AutomationTrigger{AutomationID: a.ID, Type: ts.Type, Config: ts.Config, Enabled: ts.Enabled}
			if err := s.store.CreateTrigger(ctx, t); err != nil {
				s.logger.Error("failed to create trigger during automation creation",
					zap.String("automation_id", a.ID), zap.String("type", string(ts.Type)), zap.Error(err))
			}
		}
	}
	if len(pluginTools) > 0 {
		s.notifyPluginToolCatalogChanged()
	}
	if changed {
		s.publishAutomationChanged(ctx, a.WorkspaceID, a.ID)
	}

	return s.GetAutomation(ctx, a.ID)
}

// GetAutomation retrieves an automation by ID.
func (s *Service) GetAutomation(ctx context.Context, id string) (*Automation, error) {
	if err := s.authorizeAutomation(ctx, id); err != nil {
		return nil, err
	}
	a, err := s.store.GetAutomation(ctx, id)
	if err != nil || a == nil {
		return a, err
	}
	return s.projectCredentialChoices(ctx, a)
}

// GetAutomationForDispatch reads the schedule for host-owned event delivery.
// It is not exposed through browser or plugin routes; those use authorized
// GetAutomation.
func (s *Service) GetAutomationForDispatch(ctx context.Context, id string) (*Automation, error) {
	return s.store.GetAutomation(ctx, id)
}

// ListAutomations returns all automations for a workspace.
func (s *Service) ListAutomations(ctx context.Context, workspaceID string) ([]*Automation, error) {
	if err := s.authorizeWs(ctx, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListAutomations(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if _, err := s.projectCredentialChoices(ctx, item); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// UpdateAutomation applies partial updates.
func (s *Service) UpdateAutomation(ctx context.Context, id string, req *UpdateAutomationRequest) (*Automation, error) {
	if err := s.authorizeAutomationScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	// Checked here rather than inside authorizeUpdatedReferences because,
	// unlike the workflow and repository checks there, profile existence is not
	// asked relative to the automation's workspace and so needs no stored row
	// to answer. Rebinding is the path that matters most: an automation is
	// edited far more often than it is created, and a profile that has since
	// been deleted is still offered by any stale editor tab.
	if req.AgentProfileID != nil {
		if err := s.validateAgentProfileID(ctx, *req.AgentProfileID); err != nil {
			return nil, err
		}
	}
	if err := s.authorizeUpdatedReferences(ctx, id, req); err != nil {
		return nil, err
	}
	unlock := s.automationRunLock(id)
	defer unlock()
	existing, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, ErrAutomationNotFound
	}
	profileID := existing.ExecutorProfileID
	if req.ExecutorProfileID != nil {
		profileID = *req.ExecutorProfileID
	}
	credentialCtx, err := s.executorActorContext(ctx, existing.CreatedByUserID, profileID, existing.WorkspaceID)
	if err != nil {
		return nil, err
	}
	taskMode := existing.TaskMode
	if taskMode == "" {
		taskMode = TaskModeAutomationRun
	}
	if req.TaskMode != nil {
		taskMode = *req.TaskMode
	}
	managedDestination := existing.ManagedDestination
	if req.TaskMode != nil && taskMode != TaskModeManagedConversation {
		managedDestination = nil
	}
	if req.ManagedDestination != nil {
		managedDestination = req.ManagedDestination
	}
	if err := validateManagedDestination(taskMode, managedDestination); err != nil {
		return nil, err
	}
	if err := s.validateMCPSelection(ctx, existing.WorkspaceID, taskMode, req.MCPSelection); err != nil {
		return nil, err
	}
	if req.PluginTools != nil {
		if !hasNativePluginToolIntent(ctx) {
			return nil, errors.New("plugin tools may only be changed by the native automation editor")
		}
		_, unlockPluginTools, err := s.pluginToolsForSave(ctx, existing.WorkspaceID, *req.PluginTools, true, taskMode)
		if err != nil {
			return nil, err
		}
		defer unlockPluginTools()
	}
	destinationInstallationID, destinationConversationID := "", ""
	if taskMode == TaskModeManagedConversation {
		if s.managedDestinationResolver == nil {
			return nil, ErrManagedDestinationUnavailable
		}
		var resolveErr error
		destinationInstallationID, destinationConversationID, _, resolveErr = s.managedDestinationResolver.ResolveManagedConversationDestination(
			ctx, existing.WorkspaceID, managedDestination.PluginID, managedDestination.InstanceKey, managedDestination.Revision,
		)
		if resolveErr != nil || destinationInstallationID == "" || destinationConversationID == "" {
			return nil, errors.Join(ErrManagedDestinationUnavailable, resolveErr)
		}
	}
	repositories := existing.Repositories
	if req.Repositories != nil || req.RepositoryIDs != nil {
		repositories, err = s.resolveAutomationRepositories(
			ctx, existing.WorkspaceID, req.Repositories, req.RepositoryIDs,
		)
		if err != nil {
			return nil, err
		}
	}
	if req.RepositoryMode != nil {
		switch *req.RepositoryMode {
		case RepositoryModeNone:
			repositories = nil
		case RepositoryModeWorkspaceDefault:
			return nil, fmt.Errorf("%w: %q", ErrInvalidRepositoryMode, *req.RepositoryMode)
		}
	}
	repositoryMode := RepositoryModeNone
	if len(repositories) > 0 {
		repositoryMode = RepositoryModeSelected
	}
	if req.RepositoryMode != nil && *req.RepositoryMode != repositoryMode {
		return nil, fmt.Errorf("%w: %q", ErrInvalidRepositoryMode, *req.RepositoryMode)
	}
	workflowID := existing.WorkflowID
	if req.WorkflowID != nil {
		workflowID = *req.WorkflowID
	}
	repositoryIDs := repositoryIDs(repositories)
	if err := validateAutomationTarget(taskMode, repositoryMode, workflowID, repositoryIDs); err != nil {
		return nil, err
	}
	policy := existing.ContinuationPolicy
	if policy == "" {
		policy = ContinuationPolicyNewTask
	}
	maxRuns := existing.MaxConcurrentRuns
	if req.ContinuationPolicy != nil {
		policy = *req.ContinuationPolicy
	}
	if req.MaxConcurrentRuns != nil {
		maxRuns = *req.MaxConcurrentRuns
	}
	storeReq := req
	if taskMode != existing.TaskMode || managedDestination != existing.ManagedDestination {
		clone := *storeReq
		clone.ManagedDestination = managedDestination
		clone.ManagedDestinationInstallationID = destinationInstallationID
		clone.ManagedDestinationConversationID = destinationConversationID
		storeReq = &clone
	} else if taskMode == TaskModeManagedConversation {
		clone := *storeReq
		clone.ManagedDestination = managedDestination
		clone.ManagedDestinationInstallationID = destinationInstallationID
		clone.ManagedDestinationConversationID = destinationConversationID
		storeReq = &clone
	}
	if policy == ContinuationPolicyReuseThread && maxRuns <= 0 {
		maxRuns = 1
		normalized := 1
		clone := *req
		clone.MaxConcurrentRuns = &normalized
		storeReq = &clone
	}
	if err := validateContinuationSettings(policy, maxRuns); err != nil {
		return nil, err
	}
	if err := s.validatePRContinuation(ctx, existing.WorkspaceID, workflowID, policy, taskMode,
		mergedPRContinuationSettings(existing, req)); err != nil {
		return nil, err
	}
	if req.Repositories != nil || req.RepositoryIDs != nil || req.RepositoryMode != nil {
		clone := *storeReq
		clone.Repositories = repositories
		clone.RepositoryIDs = nil
		clone.RepositoryMode = &repositoryMode
		storeReq = &clone
	}
	validated := *storeReq
	validated.validatedTaskMode = &existing.TaskMode
	validated.invalidateWorkspaceCredentialChoices = hasWorkspaceCredentialChoices(existing.CredentialChoices) &&
		workspaceRepositorySelectionChanged(existing.Repositories, repositories)
	storeReq = &validated
	candidate := automationCandidate(existing, storeReq)
	candidate.TaskMode = taskMode
	candidate.ManagedDestination = managedDestination
	candidate.ExecutorProfileID = profileID
	candidate.Repositories = repositories
	candidate.RepositoryIDs = repositoryIDs
	candidate.RepositoryMode = repositoryMode
	if req.WorkflowStepID == nil {
		candidate.WorkflowStepID = existing.WorkflowStepID
	}
	hasCredentialChoices, err := s.hasCredentialChoices(ctx, existing.ID)
	if err != nil {
		return nil, err
	}
	if hasCredentialChoices && (automationExecutableUpdate(req) || (req.Enabled != nil && *req.Enabled)) {
		if err := requireCredentialCreator(ctx, existing); err != nil {
			return nil, err
		}
	}
	if req.PersonalCredentialBindings != nil {
		if err := requireCredentialCreator(ctx, existing); err != nil {
			return nil, err
		}
		choices, err := s.validatePersonalBindings(credentialCtx, candidate, *req.PersonalCredentialBindings)
		if err != nil {
			return nil, err
		}
		clone := *storeReq
		clone.validatedPersonalBindings = choices
		storeReq = &clone
		hasCredentialChoices = len(choices) > 0 || hasWorkspaceCredentialChoices(existing.CredentialChoices)
		candidate.CredentialChoices = make([]CredentialChoiceProjection, 0, len(choices)+len(existing.CredentialChoices))
		for _, choice := range existing.CredentialChoices {
			if choice.Kind == CredentialChoiceWorkspace {
				candidate.CredentialChoices = append(candidate.CredentialChoices, choice)
			}
		}
		for _, choice := range choices {
			candidate.CredentialChoices = append(candidate.CredentialChoices, CredentialChoiceProjection{
				Kind: choice.Kind, ProfileID: choice.ProfileID, Key: choice.Key, State: choice.State,
				SecretID: choice.SecretID, SecretName: choice.SecretName, SourceSecretID: choice.SourceSecretID,
			})
		}
	}
	if hasCredentialChoices {
		if err := validateCredentialChoiceSettings(candidate, candidate.Triggers); err != nil {
			return nil, err
		}
	}
	if candidate.Enabled && (automationExecutableUpdate(req) || req.PersonalCredentialBindings != nil || (req.Enabled != nil && *req.Enabled)) {
		if err := s.validateEnabledCredentials(credentialCtx, candidate, repositoryIDs); err != nil {
			return nil, err
		}
	}
	selectionChanged := req.PluginTools != nil || (req.TaskMode != nil && taskMode != existing.TaskMode)
	notifySelectionChanged := func() {
		if selectionChanged {
			s.notifyPluginToolCatalogChanged()
		}
	}
	if req.Enabled != nil && !*req.Enabled {
		saved, err := s.store.updateAutomationReturning(ctx, id, storeReq)
		if err != nil {
			return nil, err
		}
		s.publishAutomationChanged(ctx, existing.WorkspaceID, id)
		notifySelectionChanged()
		if err := s.cancelAutomationWebhookReceipts(ctx, id); err != nil {
			return nil, err
		}
		if err := s.stopOpenAutomationRuns(ctx, id); err != nil {
			return nil, err
		}
		if err := s.CancelAutomationRetries(ctx, id); err != nil {
			return nil, err
		}
		return s.projectCredentialChoices(ctx, saved)
	}
	saved, err := s.store.updateAutomationReturning(ctx, id, storeReq)
	if err != nil {
		return nil, err
	}
	s.publishAutomationChanged(ctx, existing.WorkspaceID, id)
	notifySelectionChanged()
	return s.projectCredentialChoices(ctx, saved)
}

// authorizeUpdatedReferences checks the fields of req that name something the
// automation's workspace must own — its repositories, workflow, and workflow
// step. All three need the stored automation to learn that workspace, so it is
// loaded once here rather than by each check.
func (s *Service) authorizeUpdatedReferences(ctx context.Context, id string, req *UpdateAutomationRequest) error {
	if req.Repositories == nil && req.RepositoryIDs == nil && req.WorkflowID == nil && req.WorkflowStepID == nil {
		return nil
	}
	existing, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("automation not found: %s", id)
	}
	if req.Repositories != nil || req.RepositoryIDs != nil {
		if _, err := s.resolveAutomationRepositories(
			ctx, existing.WorkspaceID, req.Repositories, req.RepositoryIDs,
		); err != nil {
			return err
		}
	}
	if req.WorkflowID == nil && req.WorkflowStepID == nil {
		return nil
	}
	workflowID := existing.WorkflowID
	if req.WorkflowID != nil {
		workflowID = *req.WorkflowID
	}
	if err := s.authorizeWorkflowOwnership(ctx, existing.WorkspaceID, workflowID); err != nil {
		return err
	}
	stepID := existing.WorkflowStepID
	if req.WorkflowStepID != nil {
		stepID = *req.WorkflowStepID
	}
	return s.authorizeWorkflowStepOwnership(ctx, existing.WorkspaceID, workflowID, stepID)
}

func (s *Service) resolveAutomationRepositories(
	ctx context.Context,
	workspaceID string,
	repositories []AutomationRepository,
	legacyIDs []string,
) ([]AutomationRepository, error) {
	if repositories == nil {
		repositories = repositoriesFromIDs(legacyIDs)
	}
	if len(repositories) == 0 {
		return []AutomationRepository{}, nil
	}
	if s.repoLookup == nil {
		return nil, ErrRepositoryLookupUnavailable
	}
	result := make([]AutomationRepository, 0, len(repositories))
	seen := make(map[string]bool, len(repositories))
	for _, repository := range repositories {
		if seen[repository.RepositoryID] {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateRepositoryID, repository.RepositoryID)
		}
		seen[repository.RepositoryID] = true
		repoWorkspaceID, defaultBranch, ok := s.repoLookup.GetRepository(ctx, repository.RepositoryID)
		if !ok || repoWorkspaceID != workspaceID {
			return nil, fmt.Errorf("%w: %s", ErrRepositoryNotInWorkspace, repository.RepositoryID)
		}
		if strings.TrimSpace(repository.BaseBranch) == "" {
			repository.BaseBranch = defaultBranch
		}
		if strings.TrimSpace(repository.BaseBranch) == "" {
			return nil, fmt.Errorf("%w: repository %s requires a base branch", ErrInvalidRepositoryMode, repository.RepositoryID)
		}
		result = append(result, repository)
	}
	return result, nil
}

// DeleteAutomation removes an automation.
func (s *Service) DeleteAutomation(ctx context.Context, id string) error {
	if err := s.authorizeAutomationScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return err
	}
	workspaceID := s.automationWorkspaceForChange(ctx, id)
	disabled := false
	unlock := s.automationRunLock(id)
	defer unlock()
	if err := s.store.UpdateAutomation(ctx, id, &UpdateAutomationRequest{Enabled: &disabled}); err != nil {
		return err
	}
	failAfterDisable := func(err error) error {
		s.publishAutomationChanged(ctx, workspaceID, id)
		return err
	}

	cleanupTaskIDs, err := s.hiddenAutomationTaskIDs(ctx, id)
	if err != nil {
		return failAfterDisable(err)
	}
	if err := s.stopOpenAutomationRuns(ctx, id); err != nil {
		return failAfterDisable(err)
	}
	if err := s.CancelAutomationRetries(ctx, id); err != nil {
		return failAfterDisable(err)
	}
	if err := s.store.enqueueWebhookSecrets(ctx, "automation_id", id); err != nil {
		return failAfterDisable(err)
	}
	if _, err := s.store.DeleteAutomationWithCleanup(ctx, id, cleanupTaskIDs); err != nil {
		return failAfterDisable(err)
	}
	s.publishAutomationChanged(ctx, workspaceID, id)
	_ = s.ReconcileCleanupJobs(ctx)
	return nil
}

func (s *Service) hiddenAutomationTaskIDs(ctx context.Context, automationID string) ([]string, error) {
	taskIDs, err := s.store.ListAutomationTaskIDs(ctx, automationID)
	if err != nil {
		return nil, err
	}
	if s.taskOriginLookup == nil {
		return taskIDs, nil
	}
	hidden := make([]string, 0, len(taskIDs))
	seen := make(map[string]struct{}, len(taskIDs))
	for _, taskID := range taskIDs {
		if taskID == "" {
			continue
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}
		_, isAutomationRun, ok := s.taskOriginLookup.TaskWorkspaceAndAutomationOrigin(ctx, taskID)
		if ok && isAutomationRun {
			hidden = append(hidden, taskID)
		}
	}
	return hidden, nil
}

// DeleteAutomationsByWorkspace applies the same ownership and cleanup path as
// an individual automation deletion. Workspace reset must not bypass hidden
// task capture and leave reusable worktrees orphaned.
func (s *Service) DeleteAutomationsByWorkspace(ctx context.Context, workspaceID string) (int, error) {
	if err := s.authorizeWsScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return 0, err
	}
	automations, err := s.store.ListAutomations(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, a := range automations {
		if a == nil {
			continue
		}
		if err := s.DeleteAutomation(ctx, a.ID); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
func (s *Service) stopAutomationRun(ctx context.Context, run *AutomationRun) error {
	if run != nil && run.RetryGroupID != "" && !retryRunIsTerminal(run) {
		return s.cancelRetryRunForStop(ctx, run)
	}
	originallyUnbound := run != nil && retryRunBindingIncomplete(run)
	boundRun, err := s.retryRunWithOperationBinding(ctx, run)
	if err != nil {
		return err
	}
	if retryRunBindingIncomplete(boundRun) || s.runStopper == nil {
		return nil
	}
	stopped, stopErr := s.runStopper.StopAutomationRun(ctx, boundRun.TaskID, boundRun.SessionID, boundRun.TurnID)
	if stopErr != nil {
		return fmt.Errorf("stop automation run %s: %w", run.ID, stopErr)
	}
	if stopped {
		return s.markStoppedAutomationRun(ctx, run, boundRun, originallyUnbound)
	}
	return nil
}

// stopOpenAutomationRuns quiesces live bound turns before their automation
// references are removed. Future admissions are revoked first; unresolved
// launches retain their records until exact termination evidence arrives.
func (s *Service) stopOpenAutomationRuns(ctx context.Context, automationID string) error {
	if err := s.store.RevokeRetryAdmissions(ctx, automationID, ""); err != nil {
		return err
	}
	runs, err := s.store.ListOpenRuns(ctx, automationID)
	if err != nil {
		return fmt.Errorf("list open automation runs: %w", err)
	}
	for _, run := range runs {
		if err := s.stopAutomationRun(ctx, run); err != nil {
			return err
		}
	}
	return nil
}

// ReconcileOpenRuns settles rows left open by a process stop. Admission rows
// without a binding are never guessed into a task. Retry acceptance that cannot
// be resolved remains visible and owned. Bound retry rows require definitive
// terminal evidence; absence from the local executor is insufficient.
func (s *Service) ReconcileOpenRuns(ctx context.Context) error {
	runs, err := s.store.ListAllOpenRuns(ctx)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if run == nil {
			continue
		}
		managedDestination, lookupErr := s.store.IsManagedConversationAutomation(ctx, run.AutomationID)
		if lookupErr != nil {
			return fmt.Errorf("inspect automation destination for run %s: %w", run.ID, lookupErr)
		}
		if managedDestination {
			continue
		}
		if run.TriggerType == TriggerTypePluginEvent {
			pending, err := s.hasPendingWebhookDispatch(ctx, run.ID)
			if err != nil {
				return err
			}
			if pending {
				continue
			}
		}
		if run.TaskID == "" || run.SessionID == "" || run.TurnID == "" {
			if err := s.reconcileUnboundRun(ctx, run); err != nil {
				return err
			}
			continue
		}
		if s.runLiveness == nil {
			continue
		}
		live, checkErr := s.runLiveness.AutomationRunLive(ctx, run.TaskID, run.SessionID, run.TurnID)
		if checkErr != nil {
			s.logger.Warn("failed to inspect automation run liveness", zap.String("run_id", run.ID), zap.Error(checkErr))
			continue
		}
		if !live {
			if run.RetryGroupID != "" {
				if _, finalizeErr := s.FinalizeAutomationRetryFailure(
					ctx, run.ID, run.RetryGroupGeneration,
					errors.New("automation turn was stale after backend recovery"), "completion",
				); finalizeErr != nil {
					if errors.Is(finalizeErr, ErrRetryLaunchUncertain) {
						if recordErr := s.store.RecordRetryLaunchUncertainty(ctx, run.ID); recordErr != nil {
							s.logger.Warn("failed to record unresolved retry acceptance", zap.String("run_id", run.ID), zap.Error(recordErr))
						}
					}
					s.logger.Warn("failed to finalize stale automation retry",
						zap.String("run_id", run.ID), zap.Error(finalizeErr))
				}
				continue
			}
			if err := s.store.MarkRunTerminal(ctx, run.ID, run.SessionID, run.TurnID, RunStatusFailed, "automation turn was stale after backend recovery"); err != nil {
				s.logger.Warn("failed to reconcile stale automation run", zap.String("run_id", run.ID), zap.Error(err))
			}
		}
	}
	return nil
}

func (s *Service) reconcileUnboundRun(ctx context.Context, run *AutomationRun) error {
	if run.RetryGroupID != "" {
		unresolved, recordErr := s.store.RecordLegacyRetryLaunchUncertainty(ctx, run.ID)
		if recordErr != nil {
			return recordErr
		}
		if unresolved {
			return nil
		}
		replayable, replayErr := s.store.RetryRunHasReplayableOutbox(
			ctx, run.ID, run.RetryGroupGeneration)
		if replayErr != nil {
			s.logger.Warn("failed to inspect unbound retry recovery",
				zap.String("run_id", run.ID), zap.Error(replayErr))
			return nil
		}
		if replayable {
			return nil
		}
	}
	if err := s.store.MarkRunTerminal(ctx, run.ID, "", "", RunStatusFailed, "backend stopped before the automation turn was bound"); err != nil {
		if errors.Is(err, ErrRetryLaunchUncertain) {
			if recordErr := s.store.RecordRetryLaunchUncertainty(ctx, run.ID); recordErr != nil {
				s.logger.Warn("failed to record unresolved retry acceptance", zap.String("run_id", run.ID), zap.Error(recordErr))
			}
		}
		s.logger.Warn("failed to reconcile unbound automation run", zap.String("run_id", run.ID), zap.Error(err))
	}
	return nil
}

// ReconcileCleanupJobs retries hidden-task cleanup left after automation
// deletion. A missing task is already clean; every other failure remains
// durable with a safe error for the next startup/reconciliation pass.
func (s *Service) ReconcileCleanupJobs(ctx context.Context) error {
	jobs, err := s.store.ListCleanupJobs(ctx)
	if err != nil {
		return err
	}
	if s.taskDeleter == nil {
		return nil
	}
	for _, job := range jobs {
		if job == nil {
			continue
		}
		delErr := s.taskDeleter.DeleteTask(ctx, job.TaskID)
		if delErr == nil || errors.Is(delErr, ErrTaskNotFound) {
			if err := s.store.DeleteCleanupJob(ctx, job.TaskID); err != nil {
				s.logger.Warn("failed to remove completed automation cleanup job", zap.String("task_id", job.TaskID), zap.Error(err))
			}
			continue
		}
		if err := s.store.UpdateCleanupJobError(ctx, job.TaskID, delErr.Error()); err != nil {
			s.logger.Warn("failed to persist automation cleanup error", zap.String("task_id", job.TaskID), zap.Error(err))
		}
	}
	return nil
}

func (s *Service) retryRunWithOperationBinding(ctx context.Context, run *AutomationRun) (*AutomationRun, error) {
	if run == nil || run.RetryGroupID == "" ||
		(run.TaskID != "" && run.SessionID != "" && run.TurnID != "") {
		return run, nil
	}
	operation, err := s.store.GetRetryTaskOperation(ctx, run.ID, run.RetryGroupGeneration)
	if errors.Is(err, sql.ErrNoRows) {
		return run, nil
	}
	if err != nil {
		return nil, err
	}
	if operation.ExternalTaskID == "" || operation.ExternalSessionID == "" || operation.ExternalTurnID == "" {
		return run, nil
	}
	if retryOperationBindingConflicts(run, operation) {
		return nil, ErrRetryGenerationMismatch
	}
	bound := *run
	bound.TaskID = operation.ExternalTaskID
	bound.SessionID = operation.ExternalSessionID
	bound.TurnID = operation.ExternalTurnID
	return &bound, nil
}

func (s *Service) stopBoundRetryRun(ctx context.Context, run *AutomationRun) error {
	launch, launchErr := s.store.RequestRetryLaunchStop(ctx, run.ID)
	if launchErr != nil && !errors.Is(launchErr, sql.ErrNoRows) {
		return launchErr
	}
	if launch != nil && launch.State == RetryLaunchStopped {
		return nil
	}
	if retryRunBindingIncomplete(run) {
		return s.requireUnboundRetryStopProvenance(ctx, run)
	}
	if s.runStopper == nil {
		return ErrRetryLaunchUncertain
	}
	stopped, err := s.stopRetryExecution(ctx, run)
	if err != nil {
		return err
	}
	return s.finishRetryStop(ctx, run, launch, stopped)
}

func (s *Service) cancelRetryRunForStop(ctx context.Context, run *AutomationRun) error {
	if err := s.store.RevokeRetryAdmissions(ctx, run.AutomationID, run.RetryGroupID); err != nil {
		return err
	}
	boundRun, err := s.retryRunWithOperationBinding(ctx, run)
	if err != nil {
		return err
	}
	current, err := s.store.GetRun(ctx, run.ID)
	if err != nil {
		return err
	}
	if current != nil && retryRunIsTerminal(current) {
		return nil
	}
	if err := s.stopBoundRetryRun(ctx, boundRun); err != nil {
		return err
	}
	return s.store.CancelRetryRun(ctx, run.ID, run.RetryGroupGeneration)
}

// StopRun cancels one open automation run. The stored binding is authoritative;
// callers never provide task, session, or turn identities themselves.

func (s *Service) StopRun(ctx context.Context, automationID, runID string) (*AutomationRun, error) {
	if err := s.authorizeAutomationScope(ctx, automationID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	observed, readErr := s.store.GetRun(ctx, runID)
	if readErr != nil {
		return nil, readErr
	}
	if observed == nil || observed.AutomationID != automationID {
		return nil, ErrAutomationNotFound
	}
	if err := s.authorizeCredentialRunStop(ctx, observed); err != nil {
		return nil, err
	}
	if observed.RetryGroupID != "" {
		if _, err := s.store.RequestRetryLaunchStop(ctx, runID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}

	unlock := s.automationRunLock(automationID)
	defer unlock()

	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("get run: %w", err)
	}
	if run == nil || run.AutomationID != automationID {
		return nil, ErrAutomationNotFound
	}
	if err := s.authorizeCredentialRunStop(ctx, run); err != nil {
		return nil, err
	}
	boundRun, bindErr := s.retryRunWithOperationBinding(ctx, run)
	if bindErr != nil {
		return nil, bindErr
	}
	run = boundRun
	if run.RetryGroupID != "" && !retryRunIsTerminal(run) {
		if err := s.cancelRetryRunForStop(ctx, run); err != nil {
			return nil, err
		}
		run.Status = RunStatusCancelled
		run.RetryState = RetryStateCancelled
		return s.projectCredentialRun(ctx, run), nil
	}
	if run.Status != RunStatusTriggered && run.Status != RunStatusTaskCreated {
		return nil, ErrAutomationNotFound
	}
	if run.TaskID != "" && run.SessionID != "" && run.TurnID != "" {
		if s.runStopper == nil {
			return nil, errors.New("automation run stopper is not configured")
		}
		_, stopErr := s.runStopper.StopAutomationRun(ctx, run.TaskID, run.SessionID, run.TurnID)
		if stopErr != nil {
			return nil, stopErr
		}
	}
	if err := s.store.MarkRunTerminal(ctx, run.ID, run.SessionID, run.TurnID, RunStatusFailed, "stopped by user"); err != nil {
		// The completion path can settle the run after the initial open check but
		// before this terminal write. Treat that race as an idempotent success.
		stored, getErr := s.store.GetRun(ctx, run.ID)
		if getErr == nil && stored != nil && stored.Status != RunStatusTriggered && stored.Status != RunStatusTaskCreated {
			run.Status = stored.Status
			run.ErrorMessage = stored.ErrorMessage
			return s.projectCredentialRun(ctx, run), nil
		}
		return nil, err
	}
	run.Status = RunStatusFailed
	run.ErrorMessage = "stopped by user"
	return s.projectCredentialRun(ctx, run), nil
}

func (s *Service) authorizeCredentialRunStop(ctx context.Context, run *AutomationRun) error {
	if run == nil || run.ProtectedCreatorUserID == "" {
		return nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic || identity.UserID == run.ProtectedCreatorUserID {
		return nil
	}
	a, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil {
		return err
	}
	if a == nil || s.workspaceOwnerLookup == nil {
		return ErrAutomationNotFound
	}
	ownerID, err := s.workspaceOwnerLookup(ctx, a.WorkspaceID)
	if err != nil {
		return err
	}
	if ownerID == "" || identity.UserID != ownerID {
		return ErrAutomationNotFound
	}
	return nil
}

// EnableAutomation sets enabled = true.
func (s *Service) EnableAutomation(ctx context.Context, id string) error {
	if err := s.authorizeAutomationScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return err
	}
	unlock := s.automationRunLock(id)
	defer unlock()
	a, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return err
	}
	if a == nil {
		return ErrAutomationNotFound
	}
	if hasChoices, err := s.requireCreatorForCredentialMutation(ctx, a); err != nil {
		return err
	} else if hasChoices {
		if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
			return err
		}
	}
	credentialCtx, err := s.executorActorContext(ctx, a.CreatedByUserID, a.ExecutorProfileID, a.WorkspaceID)
	if err != nil {
		return err
	}
	enabled := true
	candidate := *a
	candidate.Enabled = true
	if err := s.validateEnabledCredentials(credentialCtx, &candidate, repositoryIDs(a.Repositories)); err != nil {
		return err
	}
	if err := s.store.UpdateAutomation(ctx, id, &UpdateAutomationRequest{Enabled: &enabled}); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, a.WorkspaceID, id)
	return nil
}

// DisableAutomation sets enabled = false, stops bound turns, and fences
// pending retries while holding the automation run lock.
func (s *Service) DisableAutomation(ctx context.Context, id string) error {
	if err := s.authorizeAutomationScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return err
	}
	workspaceID := s.automationWorkspaceForChange(ctx, id)
	unlock := s.automationRunLock(id)
	defer unlock()
	enabled := false
	if err := s.cancelAutomationWebhookReceipts(ctx, id); err != nil {
		return err
	}
	if err := s.store.UpdateAutomation(ctx, id, &UpdateAutomationRequest{Enabled: &enabled}); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, workspaceID, id)
	if err := s.stopOpenAutomationRuns(ctx, id); err != nil {
		return err
	}
	return s.CancelAutomationRetries(ctx, id)
}

// run. Without it the editor's regex is the only gate, and it is both too
// permissive (accepting "60 * * * *", "*/0 * * * *", reversed ranges like
// "10-5 * * * *") and too strict (rejecting named fields such as MON or JAN
// that robfig/cron accepts). Either way the user saves a schedule that then
// silently never fires. Parsing with the scheduler's own parser is the only
// definition of valid that matters here.
func validateScheduledConfig(triggerType TriggerType, raw json.RawMessage) error {
	if triggerType != TriggerTypeScheduled || len(raw) == 0 {
		return nil
	}
	var cfg ScheduledTriggerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("invalid scheduled trigger config: %w", err)
	}
	// An empty expression means "not scheduled yet", not invalid — the editor
	// writes it while the user is still choosing.
	if strings.TrimSpace(cfg.CronExpression) == "" {
		return nil
	}
	if _, err := nextCronFire(cfg.CronExpression, cfg.Timezone, time.Now().UTC()); err != nil {
		return fmt.Errorf("invalid schedule %q: %w", cfg.CronExpression, err)
	}
	return nil
}

// validateTriggerConfig validates trigger-specific constraints before config
// is persisted.
func validateTriggerConfig(triggerType TriggerType, raw json.RawMessage) error {
	if err := validateScheduledConfig(triggerType, raw); err != nil {
		return err
	}
	if triggerType == TriggerTypeGitHubPR {
		return validateGitHubPRConfig(raw)
	}
	if triggerType != TriggerTypeWebhook || len(raw) == 0 {
		return nil
	}
	var cfg WebhookTriggerConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("invalid webhook trigger config: %w", err)
	}
	for i, f := range cfg.Filters {
		if strings.TrimSpace(f.Path) == "" {
			return fmt.Errorf("webhook filter %d: path is required", i)
		}
		switch f.Op {
		case WebhookFilterOpEq, WebhookFilterOpNe, WebhookFilterOpContains:
			if len(f.Values) != 1 {
				return fmt.Errorf("webhook filter %d: op %q requires exactly one value", i, f.Op)
			}
		case WebhookFilterOpIn, WebhookFilterOpNotIn:
			// Any number of values, including zero, is a legal predicate.
		case WebhookFilterOpExists, WebhookFilterOpNotExists:
			if len(f.Values) != 0 {
				return fmt.Errorf("webhook filter %d: op %q takes no values", i, f.Op)
			}
		default:
			return fmt.Errorf("webhook filter %d: unknown op %q", i, f.Op)
		}
	}
	if _, err := safeWebhookTriggerData(nil, cfg.SafeJSONPointers, "", ""); err != nil {
		return fmt.Errorf("invalid webhook trigger config: %w", err)
	}
	return nil
}

// AddTrigger adds a trigger to an automation.
func (s *Service) AddTrigger(ctx context.Context, req *AddTriggerRequest) (*AutomationTrigger, error) {
	if req.AutomationID == "" {
		return nil, fmt.Errorf("automation_id is required")
	}
	if err := s.authorizeAutomationScope(ctx, req.AutomationID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	if err := validateTriggerConfig(req.Type, req.Config); err != nil {
		return nil, err
	}
	a, err := s.store.GetAutomation(ctx, req.AutomationID)
	if err != nil || a == nil {
		return nil, ErrAutomationNotFound
	}
	if err = s.validatePluginTrigger(ctx, a.WorkspaceID, req.Type, req.Config, req.Enabled); err != nil {
		return nil, err
	}
	unlock := s.automationRunLock(req.AutomationID)
	defer unlock()
	a, err = s.store.GetAutomation(ctx, req.AutomationID)
	if err != nil || a == nil {
		return nil, ErrAutomationNotFound
	}
	if hasChoices, err := s.requireCreatorForCredentialMutation(ctx, a); err != nil {
		return nil, err
	} else if hasChoices {
		if req.Type != TriggerTypeScheduled && req.Type != TriggerTypeManual {
			return nil, ErrCredentialSettingsUnsupported
		}
	}
	kinds := []TriggerType{req.Type}
	for _, trigger := range a.Triggers {
		kinds = append(kinds, trigger.Type)
	}
	if err := validateTriggerCombination(kinds); err != nil {
		return nil, err
	}
	if a.Enabled && req.Enabled {
		credentialCtx, err := s.executorActorContext(ctx, a.CreatedByUserID, a.ExecutorProfileID, a.WorkspaceID)
		if err != nil {
			return nil, err
		}
		if err := s.validateEnabledCredentials(credentialCtx, a, repositoryIDs(a.Repositories)); err != nil {
			return nil, err
		}
	}
	t := &AutomationTrigger{
		AutomationID: req.AutomationID,
		Type:         req.Type,
		Config:       req.Config,
		Enabled:      req.Enabled,
	}
	if err := s.store.CreateTrigger(ctx, t); err != nil {
		return nil, err
	}
	s.publishAutomationChanged(ctx, a.WorkspaceID, req.AutomationID)
	return t, nil
}

// UpdateTrigger updates a trigger.
func (s *Service) GetTrigger(ctx context.Context, id string) (*AutomationTrigger, error) {
	if err := s.authorizeTrigger(ctx, id); err != nil {
		return nil, err
	}
	return s.store.GetTrigger(ctx, id)
}

func (s *Service) UpdateTrigger(ctx context.Context, id string, req *UpdateTriggerRequest) error {
	if err := s.authorizeTriggerScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return err
	}
	existing, err := s.store.GetTrigger(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("trigger not found: %s", id)
	}
	unlock := s.automationRunLock(existing.AutomationID)
	defer unlock()
	existing, err = s.store.GetTrigger(ctx, id)
	if err != nil || existing == nil {
		return fmt.Errorf("trigger not found: %s", id)
	}
	if req.Config != nil {
		if err := validateTriggerConfig(existing.Type, *req.Config); err != nil {
			return err
		}
	}
	a, err := s.store.GetAutomation(ctx, existing.AutomationID)
	if err != nil || a == nil {
		return ErrAutomationNotFound
	}
	if err := s.validateCredentialTriggerUpdate(ctx, a, existing, req); err != nil {
		return err
	}
	config := existing.Config
	enabled := existing.Enabled
	if req.Config != nil {
		config = *req.Config
	}
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if err = s.validatePluginTrigger(ctx, a.WorkspaceID, existing.Type, config, enabled); err != nil {
		return err
	}
	if s.credentialValidator != nil && a.Enabled && enabled {
		credentialCtx, err := s.executorActorContext(ctx, a.CreatedByUserID, a.ExecutorProfileID, a.WorkspaceID)
		if err != nil {
			return err
		}
		if err := s.validateEnabledCredentials(credentialCtx, a, repositoryIDs(a.Repositories)); err != nil {
			return err
		}
	}
	if err := s.store.UpdateTrigger(ctx, id, req); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, a.WorkspaceID, existing.AutomationID)
	return nil
}

func (s *Service) validateCredentialTriggerUpdate(
	ctx context.Context,
	a *Automation,
	existing *AutomationTrigger,
	req *UpdateTriggerRequest,
) error {
	hasChoices, err := s.requireCreatorForCredentialMutation(ctx, a)
	if err != nil || !hasChoices {
		return err
	}
	triggers := updatedAutomationTriggers(a.Triggers, existing, req)
	return validateCredentialChoiceSettings(a, triggers)
}

func updatedAutomationTriggers(
	triggers []AutomationTrigger,
	existing *AutomationTrigger,
	req *UpdateTriggerRequest,
) []AutomationTrigger {
	updated := append([]AutomationTrigger(nil), triggers...)
	for index := range updated {
		if updated[index].ID != existing.ID {
			continue
		}
		updated[index].Type = existing.Type
		updated[index].Config = existing.Config
		if req.Config != nil {
			updated[index].Config = *req.Config
		}
		if req.Enabled != nil {
			updated[index].Enabled = *req.Enabled
		}
	}
	return updated
}

// DeleteTrigger removes a trigger.
func (s *Service) DeleteTrigger(ctx context.Context, id string) error {
	if err := s.authorizeTriggerScope(ctx, id, authz.ScopeTaskWrite); err != nil {
		return err
	}
	t, err := s.store.GetTrigger(ctx, id)
	if err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	unlock := s.automationRunLock(t.AutomationID)
	defer unlock()
	t, err = s.store.GetTrigger(ctx, id)
	if err != nil {
		return err
	}
	if t == nil {
		return nil
	}
	a, err := s.store.GetAutomation(ctx, t.AutomationID)
	if err != nil || a == nil {
		return ErrAutomationNotFound
	}
	if hasChoices, err := s.requireCreatorForCredentialMutation(ctx, a); err != nil {
		return err
	} else if hasChoices {
		remaining := make([]AutomationTrigger, 0, len(a.Triggers))
		for _, trigger := range a.Triggers {
			if trigger.ID != id {
				remaining = append(remaining, trigger)
			}
		}
		if err := validateCredentialChoiceSettings(a, remaining); err != nil {
			return err
		}
	}
	if err := s.store.enqueueWebhookSecrets(ctx, "trigger_id", id); err != nil {
		return err
	}
	if err := s.cancelTriggerWebhookReceipts(ctx, id, "condition deleted"); err != nil {
		return err
	}
	if err := s.store.DeleteTrigger(ctx, id); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, a.WorkspaceID, t.AutomationID)
	return nil
}

// authorizeTrigger resolves a trigger's automation and authorizes its
// workspace.
func (s *Service) authorizeTrigger(ctx context.Context, triggerID string) error {
	if s.authorizeWorkspace == nil {
		return nil
	}
	automationID, err := s.store.GetTriggerAutomationID(ctx, triggerID)
	if err != nil {
		return err
	}
	return s.authorizeAutomation(ctx, automationID)
}

func (s *Service) authorizeTriggerScope(ctx context.Context, triggerID string, scope authz.Scope) error {
	if s.authorizeWorkspaceScope == nil {
		return s.authorizeTrigger(ctx, triggerID)
	}
	automationID, err := s.store.GetTriggerAutomationID(ctx, triggerID)
	if err != nil {
		return err
	}
	return s.authorizeAutomationScope(ctx, automationID, scope)
}

// --- Run queries ---

// ListRuns returns recent runs for an automation.
func (s *Service) ListRuns(ctx context.Context, automationID string, limit int) ([]*AutomationRun, error) {
	if err := s.authorizeAutomation(ctx, automationID); err != nil {
		return nil, err
	}
	runs, err := s.store.ListRuns(ctx, automationID, limit)
	return s.projectCredentialRuns(ctx, runs), err
}

func (s *Service) ListRunPage(ctx context.Context, automationID, cursor string, limit int) (*AutomationRunsPage, error) {
	if err := s.authorizeAutomation(ctx, automationID); err != nil {
		return nil, err
	}
	page, err := s.store.ListRunPage(ctx, automationID, cursor, limit)
	if err == nil && page != nil {
		page.Items = s.projectCredentialRuns(ctx, page.Items)
	}
	return page, err
}

// ListWorkspaceRuns returns recent runs across every automation in the
// workspace. Authorization is on the workspace itself rather than
// per-automation (as ListRuns does), because the workspace is the whole
// scope of the query — every row it can return already belongs to it.
func (s *Service) ListWorkspaceRuns(ctx context.Context, workspaceID string, limit int) ([]*WorkspaceAutomationRun, error) {
	if err := s.authorizeWs(ctx, workspaceID); err != nil {
		return nil, err
	}
	runs, err := s.store.ListWorkspaceRuns(ctx, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		if run != nil {
			run.AutomationRun = *s.projectCredentialRun(ctx, &run.AutomationRun)
		}
	}
	return runs, nil
}

// ListAutomationSummaries returns one health summary per automation in the
// workspace. Authorized on the workspace for the same reason ListWorkspaceRuns
// is: every row it can return already belongs to that workspace.
func (s *Service) ListAutomationSummaries(ctx context.Context, workspaceID string) ([]*AutomationSummary, error) {
	if err := s.authorizeWs(ctx, workspaceID); err != nil {
		return nil, err
	}
	summaries, err := s.store.ListAutomationSummaries(ctx, workspaceID)
	if err == nil {
		for _, summary := range summaries {
			s.projectCredentialSummary(ctx, summary)
		}
	}
	return summaries, err
}

// GetAutomationSummary returns one automation's summary, authorized on the
// automation itself. The detail page reads it for the same reason the list
// reads the workspace-wide set: its own run window is capped, so an open run
// older than that window would leave the page claiming nothing is in flight.
func (s *Service) GetAutomationSummary(ctx context.Context, automationID string) (*AutomationSummary, error) {
	if err := s.authorizeAutomation(ctx, automationID); err != nil {
		return nil, err
	}
	summary, err := s.store.GetAutomationSummary(ctx, automationID)
	if err == nil {
		s.projectCredentialSummary(ctx, summary)
	}
	return summary, err
}

func (s *Service) projectCredentialRuns(ctx context.Context, runs []*AutomationRun) []*AutomationRun {
	for index, run := range runs {
		runs[index] = s.projectCredentialRun(ctx, run)
	}
	return runs
}

func (s *Service) projectCredentialSummary(ctx context.Context, summary *AutomationSummary) {
	if summary == nil {
		return
	}
	summary.LastRun = s.projectCredentialRun(ctx, summary.LastRun)
	summary.PendingRetries.Items = s.projectCredentialRuns(ctx, summary.PendingRetries.Items)
}

// GetRun returns a single run by ID, or nil if not found.
func (s *Service) GetRun(ctx context.Context, id string) (*AutomationRun, error) {
	run, err := s.store.GetRun(ctx, id)
	if err != nil || run == nil {
		return run, err
	}
	if err := s.authorizeAutomation(ctx, run.AutomationID); err != nil {
		return nil, err
	}
	return s.projectCredentialRun(ctx, run), nil
}

// ProtectedAutomationRunAccessForTask is wired into task access checks. The
// protected creator is stored on each run, so retries and retained history
// keep the same runtime boundary after the automation changes.
func (s *Service) ProtectedAutomationRunAccessForTask(ctx context.Context, taskID, userID string) (bool, bool, error) {
	creatorID, err := s.store.ProtectedCreatorForTask(ctx, taskID)
	if err != nil || creatorID == "" {
		return false, false, err
	}
	return true, creatorID == userID, nil
}

// ProtectedCreatorForRun returns the fixed creator before a newly created task
// has been bound back to its run row.
func (s *Service) ProtectedCreatorForRun(ctx context.Context, runID string) (string, error) {
	if runID == "" {
		return "", nil
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil || run == nil {
		return "", err
	}
	return run.ProtectedCreatorUserID, nil
}

func projectCredentialRunOutput(ctx context.Context, run *AutomationRun) *AutomationRun {
	identity, ok := authn.IdentityFromContext(ctx)
	if run == nil || run.ProtectedCreatorUserID == "" || !ok || identity.Synthetic || identity.UserID == run.ProtectedCreatorUserID {
		return run
	}
	copy := *run
	copy.TaskID = ""
	copy.ManagedConversationID = ""
	copy.ManagedInputID = ""
	copy.TriggerData = nil
	copy.TriggerDataJSON = "{}"
	copy.ErrorMessage = safeCredentialRunError(copy.ErrorMessage)
	copy.SessionID = ""
	copy.TurnID = ""
	copy.ThreadAction = ""
	copy.ThreadReason = ""
	copy.DisplayTitle = ""
	copy.Summary = ""
	copy.RepositoryReason = ""
	copy.DedupKey = ""
	copy.RetryResolvedPrompt = ""
	copy.RetryResolvedTitle = ""
	return &copy
}

func (s *Service) projectCredentialRun(ctx context.Context, run *AutomationRun) *AutomationRun {
	projected := projectCredentialRunOutput(ctx, run)
	if projected == nil {
		return nil
	}
	copy := *projected
	copy.CanStop = s.canStopCredentialRun(ctx, run)
	return &copy
}

func (s *Service) canStopCredentialRun(ctx context.Context, run *AutomationRun) bool {
	if run == nil || run.ProtectedCreatorUserID == "" {
		return true
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok {
		return false
	}
	if identity.Synthetic || identity.UserID == run.ProtectedCreatorUserID {
		return true
	}
	if s.workspaceOwnerLookup == nil {
		return false
	}
	a, err := s.store.GetAutomation(ctx, run.AutomationID)
	if err != nil || a == nil {
		return false
	}
	ownerID, err := s.workspaceOwnerLookup(ctx, a.WorkspaceID)
	return err == nil && ownerID != "" && identity.UserID == ownerID
}

func safeCredentialRunError(message string) string {
	if strings.HasPrefix(message, ErrCredentialsUnavailable.Error()+": ") {
		return message
	}
	if message == "" {
		return ""
	}
	return "Automation run failed."
}

type retryRunLockContextKey struct{}

func retryRunLockHeld(ctx context.Context, automationID string) bool {
	held, _ := ctx.Value(retryRunLockContextKey{}).(string)
	return held == automationID
}

// WithRetryRunLock holds the automation-wide run lock across retry admission,
// the external side effect, and durable binding.
func (s *Service) WithRetryRunLock(ctx context.Context, runID string, fn func(context.Context) error) error {
	if fn == nil {
		return errors.New("retry run lock callback is required")
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run == nil {
		return ErrAutomationRunNotDispatchable
	}
	unlock := s.automationRunLock(run.AutomationID)
	defer unlock()
	lockedCtx := context.WithValue(ctx, retryRunLockContextKey{}, run.AutomationID)
	return fn(lockedCtx)
}

// automationRunLock returns an unlock func for the per-automation mutex that
// serializes run creation (createRunLocked) against DeleteAllRuns.
func (s *Service) automationRunLock(automationID string) func() {
	v, _ := s.runLocks.LoadOrStore(automationID, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// DispatchRun claims durable retry ownership before invoking its callback.
// Ordinary runs serialize dispatch with stop and deletion and bind the exact
// returned task/session/turn tuple before releasing their lock. Deferred work
// remains open. A failed retry callback retains uncertainty until exact
// termination evidence permits separate failure finalization.
func (s *Service) DispatchRun(
	ctx context.Context,
	runID string,
	action ThreadAction,
	reason string,
	dispatch func() (RunDispatch, error),
) error {
	if runID == "" || dispatch == nil {
		return ErrAutomationRunNotDispatchable
	}
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run == nil {
		return ErrAutomationRunNotDispatchable
	}
	if run.RetryGroupID != "" {
		return s.dispatchRetryLaunch(ctx, run, dispatch)
	}
	var unlock func()
	lockedCtx := ctx
	if !retryRunLockHeld(ctx, run.AutomationID) {
		unlock = s.automationRunLock(run.AutomationID)
		defer unlock()
		lockedCtx = context.WithValue(ctx, retryRunLockContextKey{}, run.AutomationID)
	}
	run, err = s.store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run == nil || run.Status != RunStatusTriggered {
		return ErrAutomationRunNotDispatchable
	}
	dispatchResult, err := dispatch()
	if errors.Is(err, ErrRunDeferred) {
		return err
	}
	if err != nil {
		if isRunDispatchDeferred(err) {
			return err
		}
		return s.markDispatchFailed(lockedCtx, runID, err)
	}
	if dispatchResult.TaskID == "" || dispatchResult.SessionID == "" || dispatchResult.TurnID == "" {
		return s.markDispatchFailed(lockedCtx, runID, errors.New("automation dispatch returned no exact identity"))
	}
	if err := s.store.BindRun(lockedCtx, runID, dispatchResult.TaskID, dispatchResult.SessionID, dispatchResult.TurnID, action, reason); err != nil {
		return s.markDispatchFailed(lockedCtx, runID, err)
	}
	return nil
}

func (s *Service) markDispatchFailed(ctx context.Context, runID string, dispatchErr error) error {
	run, lookupErr := s.store.GetRun(ctx, runID)
	if lookupErr == nil && run != nil && run.RetryGroupID != "" {
		operation, operationErr := s.store.GetRetryTaskOperation(ctx, runID, run.RetryGroupGeneration)
		if errors.Is(dispatchErr, ErrRetryContinuationCommitAmbiguous) ||
			(operationErr == nil && operation.State == retryOperationAmbiguous) {
			return dispatchErr
		}
		if operationErr == nil && operation.State == retryOperationCommitted {
			// The provider accepted the identity; keep the run open for exact
			// binding recovery instead of creating a duplicate retry child.
			return dispatchErr
		}
		if _, finalizeErr := s.FinalizeAutomationRetryFailure(
			ctx, runID, run.RetryGroupGeneration, dispatchErr, "launch",
		); finalizeErr != nil {
			return fmt.Errorf("%w (finalize retry: %v)", dispatchErr, finalizeErr)
		}
		return dispatchErr
	}
	if err := s.store.MarkRunTerminal(ctx, runID, "", "", RunStatusFailed, dispatchErr.Error()); err != nil {
		return fmt.Errorf("%w (mark run failed: %v)", dispatchErr, err)
	}
	return dispatchErr
}

// lockRun returns the per-automation lock for a persisted run. Binding uses
// the same lock as DispatchRun and StopRun, while the store's status guard
// remains the final protection against a row deleted between the lookup and
// the update.
func (s *Service) lockRun(ctx context.Context, runID string) (func(), error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, ErrAutomationRunNotDispatchable
	}
	if retryRunLockHeld(ctx, run.AutomationID) {
		return func() {}, nil
	}
	return s.automationRunLock(run.AutomationID), nil
}

// createRunLocked persists a run row while holding the per-automation lock
// that DeleteAllRuns also acquires. Without this, a run created between
// DeleteAllRuns' task-id snapshot and its final row purge would be deleted
// without its task ever reaching the TaskDeleter, orphaning the task.
func (s *Service) createRunLocked(ctx context.Context, run *AutomationRun) error {
	defer s.automationRunLock(run.AutomationID)()
	return s.store.CreateRun(ctx, run)
}

func (s *Service) cancelRetryGroupForDelete(ctx context.Context, run *AutomationRun) error {
	if err := s.store.RevokeRetryAdmissions(ctx, run.AutomationID, run.RetryGroupID); err != nil {
		return err
	}
	current, err := s.store.GetRun(ctx, run.ID)
	if err != nil {
		return err
	}
	if current != nil && retryRunIsTerminal(current) {
		return nil
	}
	return s.store.CancelRetryRun(ctx, run.ID, run.RetryGroupGeneration)
}

// DeleteRun removes a single run and its associated task (if any).
// Task deletion is best-effort: a not-found error is silently ignored so
// stale/orphaned run rows are always removable by the user.
func (s *Service) DeleteRun(ctx context.Context, runID string) error {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return fmt.Errorf("get run: %w", err)
	}
	if run == nil {
		return s.store.DeleteRun(ctx, runID)
	}
	// Authorized here rather than in the WS handler, like every other exported
	// operation on this service. A destructive call that depends on its caller
	// remembering to check is one new caller away from not being checked.
	if err := s.authorizeAutomationScope(ctx, run.AutomationID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	if !credentialRunOwnedByCaller(ctx, run) {
		return taskservice.ErrForbidden
	}
	unlock := s.automationRunLock(run.AutomationID)
	defer unlock()
	boundRun, bindErr := s.retryRunWithOperationBinding(ctx, run)
	if bindErr != nil {
		return bindErr
	}
	if err := s.stopAutomationRun(ctx, run); err != nil {
		return err
	}
	run = boundRun
	if run.RetryGroupID != "" && !retryRunIsTerminal(run) {
		if err := s.cancelRetryGroupForDelete(ctx, run); err != nil {
			return err
		}
	}
	if err := s.deleteRunTaskIfUnreferenced(ctx, run); err != nil {
		return err
	}
	workspaceID := s.automationWorkspaceForChange(ctx, run.AutomationID)
	if err := s.store.DeleteRun(ctx, runID); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, workspaceID, run.AutomationID)
	return nil
}

func (s *Service) deleteRunTaskIfUnreferenced(ctx context.Context, run *AutomationRun) error {
	taskID := run.TaskID
	if taskID == "" && run.RetryGroupID != "" {
		var err error
		taskID, err = s.store.GetCommittedRetryTaskID(ctx, run.ID)
		if err != nil {
			return fmt.Errorf("get committed retry task: %w", err)
		}
	}
	if taskID == "" || s.taskDeleter == nil {
		return nil
	}
	if s.taskOriginLookup != nil {
		_, isAutomationRun, ok := s.taskOriginLookup.TaskWorkspaceAndAutomationOrigin(ctx, taskID)
		if !ok || !isAutomationRun {
			return nil
		}
	}
	referenced, err := s.runTaskHasReferences(ctx, run, taskID)
	if err != nil {
		return err
	}
	if referenced {
		return nil
	}
	if err := s.taskDeleter.DeleteTask(ctx, taskID); err != nil {
		if !errors.Is(err, ErrTaskNotFound) {
			return fmt.Errorf("delete task: %w", err)
		}
		s.logger.Debug("run task already gone, continuing delete",
			zap.String("run_id", run.ID), zap.String("task_id", taskID))
	}
	return nil
}
func (s *Service) runTaskHasReferences(ctx context.Context, run *AutomationRun, taskID string) (bool, error) {
	otherRun, err := s.store.IsTaskReferencedByRun(ctx, run.AutomationID, run.ID, taskID)
	if err != nil {
		return false, fmt.Errorf("check run task references: %w", err)
	}
	if otherRun {
		return true, nil
	}
	continuation, err := s.store.IsContinuationTask(ctx, run.AutomationID, taskID)
	if err != nil {
		return false, fmt.Errorf("check continuation task reference: %w", err)
	}
	if continuation {
		return true, nil
	}
	foreign, err := s.store.IsTaskReferencedByOtherAutomation(ctx, run.AutomationID, taskID)
	if err != nil {
		return false, fmt.Errorf("check foreign task references: %w", err)
	}
	return foreign, nil
}

// DeleteAllRuns removes every run for an automation, deleting each associated
// hidden task first. Visible automation-created tasks belong to the normal
// task lifecycle and remain available after their run history is cleared.
// Task deletion is best-effort: not-found errors are ignored.
func (s *Service) DeleteAllRuns(ctx context.Context, automationID string) error {
	if err := s.authorizeAutomationScope(ctx, automationID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	workspaceID := s.automationWorkspaceForChange(ctx, automationID)
	unlock := s.automationRunLock(automationID)
	defer unlock()
	if err := s.store.CheckProtectedRunCreators(ctx, automationID); err != nil {
		return err
	}
	taskIDs, err := s.store.ListRunTaskIDs(ctx, automationID)
	if err != nil {
		return fmt.Errorf("list run task ids: %w", err)
	}
	a, err := s.store.GetAutomation(ctx, automationID)
	if err != nil {
		return err
	}
	if a != nil && a.ContinuationTaskID != "" {
		taskIDs = append(taskIDs, a.ContinuationTaskID)
	}
	if err := s.stopOpenAutomationRuns(ctx, automationID); err != nil {
		return err
	}
	if err := s.CancelAutomationRetries(ctx, automationID); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(taskIDs))
	for _, taskID := range taskIDs {
		if taskID == "" {
			continue
		}
		if _, ok := seen[taskID]; ok {
			continue
		}
		seen[taskID] = struct{}{}
		if s.taskOriginLookup != nil {
			_, isAutomationRun, ok := s.taskOriginLookup.TaskWorkspaceAndAutomationOrigin(ctx, taskID)
			if !ok || !isAutomationRun {
				continue
			}
		}
		foreign, refErr := s.store.IsTaskReferencedByOtherAutomation(ctx, automationID, taskID)
		if refErr != nil {
			return fmt.Errorf("check task %s references: %w", taskID, refErr)
		}
		if foreign || s.taskDeleter == nil {
			continue
		}
		if delErr := s.taskDeleter.DeleteTask(ctx, taskID); delErr != nil {
			if !errors.Is(delErr, ErrTaskNotFound) {
				return fmt.Errorf("delete task %s: %w", taskID, delErr)
			}
			s.logger.Debug("run task already gone, skipping",
				zap.String("automation_id", automationID),
				zap.String("task_id", taskID))
		}
	}
	if err := s.store.ClearContinuationAndDeleteAllRuns(ctx, automationID); err != nil {
		return err
	}
	s.publishAutomationChanged(ctx, workspaceID, automationID)
	return nil
}

// --- Trigger firing ---

// FireResult reports what FireTrigger actually did. A skip is not an error:
// the trigger was evaluated and deliberately not run. Callers that report back
// to a human must distinguish the two, otherwise a deliberate skip is
// indistinguishable from a fire that happened.
type FireResult struct {
	Skipped bool
	// Duplicate identifies an idempotent delivery that already has a run.
	Duplicate bool

	// RunID identifies the admitted run when the trigger was accepted.
	RunID string
	// Reason is human-readable and set only when Skipped.
	Reason string
	// Deferred reports that admission postponed the firing without creating a
	// run or consuming its dedup key; the caller retries on a later poll.
	Deferred bool
}

// RenderRunDisplayTitle resolves the title snapshot stored with a firing. It
// is evaluated before admission so later edits to the automation cannot change
// the title shown for an already-admitted run.
func RenderRunDisplayTitle(a *Automation, triggerType TriggerType, triggerData json.RawMessage) string {
	return RenderRunDisplayTitleAt(a, triggerType, triggerData, time.Now().UTC())
}

func RenderRunDisplayTitleAt(a *Automation, triggerType TriggerType, triggerData json.RawMessage, resolvedAt time.Time) string {
	if a == nil {
		return ""
	}
	if a.TaskTitleTemplate != "" {
		if title := InterpolatePromptAt(a.TaskTitleTemplate, triggerType, triggerData, resolvedAt); title != "" {
			return taskservice.TruncateTaskTitle(title)
		}
	}
	if info := GetTriggerTypeInfo(triggerType); info != nil && info.DefaultTaskTitle != "" {
		if title := InterpolatePromptAt(info.DefaultTaskTitle, triggerType, triggerData, resolvedAt); title != "" {
			return taskservice.TruncateTaskTitle(title)
		}
	}
	return taskservice.TruncateTaskTitle(fmt.Sprintf("[Auto] %s", a.Name))
}

// RecordFilteredTrigger persists a skip record for a webhook firing rejected
// by a filter predicate, before dedup or the concurrency cap are evaluated.
// Deliberately outside automationRunLock: filter evaluation is pure and
// needs no lock, and no active-run count is touched (no cap check ran).
func (s *Service) RecordFilteredTrigger(
	ctx context.Context, a *Automation, triggerID string, triggerType TriggerType,
	triggerData json.RawMessage, rejectedIndex int,
) error {
	run := &AutomationRun{
		AutomationID: a.ID,
		TriggerID:    triggerID,
		TriggerType:  triggerType,
		Status:       RunStatusSkipped,
		TriggerData:  triggerData,
		ErrorMessage: fmt.Sprintf("filter_rejected: %d", rejectedIndex),
		DisplayTitle: RenderRunDisplayTitle(a, triggerType, triggerData),
	}
	if a.TaskMode == TaskModeManagedConversation {
		snapshotManagedAutomationDestination(a, run)
	}
	return s.store.CreateRun(ctx, run)
}

// FireTrigger publishes an AutomationTriggered event for the given trigger.
// The orchestrator handles task creation in response.
func (s *Service) FireTrigger(ctx context.Context, automationID, triggerID string, triggerType TriggerType, triggerData json.RawMessage, dedup DedupBinding) (FireResult, error) {
	return s.fireTriggerWithMatchedTriggers(ctx, automationID, triggerID, triggerType, triggerData, nil, dedup, []string{triggerID})
}

// FireManualTrigger is the user-facing entry point for a manual run. Other
// FireTrigger callers include trusted schedulers and webhooks, which do not
// carry a user identity and must retain their existing admission path.
func (s *Service) FireManualTrigger(
	ctx context.Context, automationID, triggerID string, triggerData json.RawMessage, dedup DedupBinding,
) (FireResult, error) {
	if err := s.authorizeAutomationScope(ctx, automationID, authz.ScopeTaskWrite); err != nil {
		return FireResult{}, err
	}
	return s.FireTrigger(ctx, automationID, triggerID, TriggerTypeManual, triggerData, dedup)
}

func automationTriggeredEventForAdmission(
	run *AutomationRun,
	automationID, triggerID string,
	triggerType TriggerType,
	triggerData, initialTriggerData json.RawMessage,
	dedupKey string,
) *AutomationTriggeredEvent {
	if run.RetryGroupID != "" {
		return &AutomationTriggeredEvent{
			RunID: run.ID, TriggerData: initialTriggerData, SafeTriggerData: triggerData,
			RetryExternalID: RetryTaskExternalID(run.ID, run.RetryGroupGeneration),
			SnapshotVersion: run.RetryLaunchConfigVersion,
		}
	}
	eventTriggerData := triggerData
	if initialTriggerData != nil {
		eventTriggerData = initialTriggerData
	}
	return &AutomationTriggeredEvent{
		AutomationID:    automationID,
		RunID:           run.ID,
		TriggerID:       triggerID,
		TriggerType:     triggerType,
		TriggerData:     eventTriggerData,
		SafeTriggerData: triggerData,
		DedupKey:        dedupKey,
	}
}

func (s *Service) publishAutomationTriggered(
	ctx context.Context,
	run *AutomationRun,
	evt *AutomationTriggeredEvent,
) error {
	event := bus.NewEvent(events.AutomationTriggered, "automation_service", evt)
	if err := s.eventBus.Publish(ctx, events.AutomationTriggered, event); err != nil {
		return s.handleAutomationTriggeredPublishError(ctx, run, evt, err)
	}
	return nil
}

func (s *Service) handleAutomationTriggeredPublishError(
	ctx context.Context,
	run *AutomationRun,
	evt *AutomationTriggeredEvent,
	publishErr error,
) error {
	if run.RetryGroupID != "" {
		if err := s.finalizeAutomationTriggeredRetryFailure(ctx, run, evt, publishErr); err != nil {
			return err
		}
	} else if markErr := s.store.MarkRunTerminal(ctx, run.ID, "", "", RunStatusFailed, publishErr.Error()); markErr != nil {
		return fmt.Errorf("publish automation triggered: %w; mark admitted run failed: %v", publishErr, markErr)
	}
	return fmt.Errorf("publish automation triggered: %w", publishErr)
}

func (s *Service) finalizeAutomationTriggeredRetryFailure(
	ctx context.Context,
	run *AutomationRun,
	evt *AutomationTriggeredEvent,
	publishErr error,
) error {
	eventID := fmt.Sprintf("%s:%d", run.ID, run.RetryLaunchConfigVersion)
	var revokeErr error
	if evt.RetryOutboxEventID != "" {
		revokeErr = s.store.FailRetryOutbox(ctx, evt.RetryOutboxEventID, evt.RetryOutboxLeaseToken, publishErr)
	} else {
		revokeErr = s.store.RevokePendingRetryOutbox(ctx, eventID, publishErr)
	}
	if revokeErr != nil {
		s.logger.Warn("failed to revoke retry outbox event", zap.Error(revokeErr))
	}
	_, finalizeErr := s.FinalizeAutomationRetryFailure(ctx, run.ID, run.RetryGroupGeneration, publishErr, "launch")
	if finalizeErr != nil {
		return fmt.Errorf("publish automation triggered: %w; finalize retry: %v", publishErr, finalizeErr)
	}
	return nil
}

// FireTriggerWithInitialData admits the persisted projection while carrying a
// separate ephemeral payload for the first provider execution.
func (s *Service) FireTriggerWithInitialData(
	ctx context.Context,
	automationID, triggerID string,
	triggerType TriggerType,
	triggerData, initialTriggerData json.RawMessage,
	dedup DedupBinding,
) (FireResult, error) {
	return s.fireTriggerWithMatchedTriggers(
		ctx, automationID, triggerID, triggerType, triggerData, initialTriggerData, dedup, []string{triggerID},
	)
}

func (s *Service) fireTriggerWithMatchedTriggers(
	ctx context.Context,
	automationID, triggerID string,
	triggerType TriggerType,
	triggerData, initialTriggerData json.RawMessage,
	dedup DedupBinding,
	matchedTriggerIDs []string,
) (FireResult, error) {
	ctx = withAutomationRunInitiator(ctx)
	// Admission decisions live in one place so every caller — scheduler,
	// webhook, and the manual Run button — gets the same answer about whether a
	// fire actually happened.
	a, loadErr := s.store.GetAutomation(ctx, automationID)
	if loadErr != nil {
		return FireResult{}, fmt.Errorf("load automation: %w", loadErr)
	}
	if a == nil {
		return FireResult{Skipped: true, Reason: "automation no longer exists"}, nil
	}
	// The UI offers Run on a disabled automation. The orchestrator discards the
	// event downstream, so without this the caller is told a run started that
	// never could — and last_triggered_at moves for a run that never ran.
	if !a.Enabled {
		return FireResult{Skipped: true, Reason: "automation is disabled"}, nil
	}
	if hasChoices, err := s.store.HasCredentialChoices(ctx, a.ID); err != nil {
		return FireResult{}, err
	} else if hasChoices {
		if err := requireCredentialCreator(ctx, a); err != nil && triggerType == TriggerTypeManual {
			return FireResult{}, err
		}
		if err := validateCredentialChoiceSettings(a, a.Triggers); err != nil {
			return FireResult{}, err
		}
		if triggerType != TriggerTypeManual && triggerType != TriggerTypeScheduled {
			return FireResult{}, ErrCredentialSettingsUnsupported
		}
	}
	if _, interactive := authn.IdentityFromContext(ctx); interactive {
		var executorErr error
		ctx, executorErr = s.executorActorContext(ctx, a.CreatedByUserID, a.ExecutorProfileID, a.WorkspaceID)
		if executorErr != nil {
			return FireResult{}, executorErr
		}
	}
	now := time.Now().UTC()
	// Serialize deduplication, the concurrency admission check, and the run
	// insert. Otherwise two scheduler/webhook callers can both observe a free
	// slot and publish two fires, or DeleteAllRuns can remove a row after its
	// task snapshot but before the row is inserted.
	admittedRun, capReason, duplicate, admissionErr := s.admitTrigger(
		ctx, a, triggerID, triggerType, triggerData, dedup, now, matchedTriggerIDs,
	)
	if errors.Is(admissionErr, errAdmissionDeferred) {
		return FireResult{Skipped: true, Deferred: true, Reason: "the pull request's task is busy"}, nil
	}
	if admissionErr != nil {
		return FireResult{}, admissionErr
	}
	if duplicate {
		return FireResult{Skipped: true, Duplicate: true, Reason: "this trigger has already fired"}, nil
	}
	if capReason != "" {
		return FireResult{Skipped: true, Reason: capReason}, nil
	}
	return s.completeAdmittedFire(
		ctx, admittedRun, automationID, triggerID, triggerType,
		triggerData, initialTriggerData, dedup.Key(), now,
	)
}

// completeAdmittedFire publishes an admitted run outside the admission lock
// and records its automation-level trigger time. The evaluation cursor is
// already advanced by admitTriggerLocked while that lock was held.
func (s *Service) completeAdmittedFire(
	ctx context.Context,
	admittedRun *AutomationRun,
	automationID, triggerID string,
	triggerType TriggerType,
	triggerData, initialTriggerData json.RawMessage,
	dedupKey string,
	resolvedAt time.Time,
) (FireResult, error) {
	evt := automationTriggeredEventForAdmission(
		admittedRun, automationID, triggerID, triggerType, triggerData, initialTriggerData, dedupKey,
	)

	if admittedRun.RetryGroupID != "" {
		eventID := fmt.Sprintf("%s:%d", admittedRun.ID, admittedRun.RetryLaunchConfigVersion)
		outbox, claimErr := s.store.ClaimRetryOutbox(ctx, eventID, time.Now().UTC(), 30*time.Second)
		if errors.Is(claimErr, ErrRetryOutboxLeaseHeld) {
			return FireResult{RunID: admittedRun.ID}, nil
		}
		if claimErr != nil {
			return FireResult{}, fmt.Errorf("claim retry outbox event: %w", claimErr)
		}
		evt.RetryOutboxEventID = outbox.EventID
		evt.RetryOutboxLeaseToken = outbox.LeaseToken
	}
	if err := s.publishAutomationTriggered(ctx, admittedRun, evt); err != nil {
		return FireResult{}, err
	}
	if updateErr := s.store.UpdateLastTriggered(ctx, automationID, resolvedAt); updateErr != nil {
		s.logger.Warn("failed to update last_triggered_at",
			zap.String("automation_id", automationID), zap.Error(updateErr))
	}

	s.logger.Info("automation trigger fired",
		zap.String("automation_id", automationID),
		zap.String("trigger_id", triggerID),
		zap.String("type", string(triggerType)))
	return FireResult{RunID: admittedRun.ID}, nil
}

func (s *Service) admitTrigger(
	ctx context.Context,
	a *Automation,
	triggerID string,
	triggerType TriggerType,
	triggerData json.RawMessage,
	dedup DedupBinding,
	resolvedAt time.Time,
	matchedTriggerIDs []string,
) (*AutomationRun, string, bool, error) {
	unlock := s.automationRunLock(a.ID)
	defer unlock()
	return s.admitTriggerLocked(ctx, a, triggerID, triggerType, triggerData, dedup, resolvedAt, matchedTriggerIDs)
}

func (s *Service) admitTriggerLocked(
	ctx context.Context,
	a *Automation,
	triggerID string,
	triggerType TriggerType,
	triggerData json.RawMessage,
	dedup DedupBinding,
	resolvedAt time.Time,
	matchedTriggerIDs []string,
) (*AutomationRun, string, bool, error) {
	dedupKey := dedup.Key()
	dedupReason := dedup.Reason()
	if dedupKey != "" {
		exists, err := s.store.HasRunWithDedupKey(ctx, a.ID, dedupKey)
		if err != nil {
			return nil, "", false, fmt.Errorf("check dedup: %w", err)
		}
		if exists {
			s.logger.Debug("skipping duplicate trigger",
				zap.String("automation_id", a.ID), zap.String("dedup_key", dedupKey))
			s.recordDuplicateSkippedTrigger(ctx, a, triggerID, triggerType, triggerData, dedupKey)
			return nil, "", true, nil
		}
	}

	if err := s.deferBusyPRContinuation(ctx, a, triggerType, triggerData); err != nil {
		return nil, "", false, err
	}
	capReason, active, full, err := s.automationCapacity(ctx, a)
	if err != nil {
		return nil, "", false, err
	}
	if full {
		s.recordSkippedTrigger(ctx, a, triggerID, triggerType, triggerData, dedupKey, dedupReason, capReason, active)
		s.recordTriggerEvaluation(ctx, triggerID, resolvedAt)
		return nil, capReason, false, nil
	}

	run := &AutomationRun{
		AutomationID:  a.ID,
		TriggerID:     triggerID,
		TriggerType:   triggerType,
		Status:        RunStatusTriggered,
		DedupKey:      dedupKey,
		DedupReason:   dedupReason,
		TriggerData:   triggerData,
		DisplayTitle:  RenderRunDisplayTitleAt(a, triggerType, triggerData, resolvedAt),
		AttemptNumber: 1,
		RetryState:    RetryStateNone,
	}
	policy, policyErr := NormalizeRetryPolicy(a.RetryPolicy)
	if policyErr != nil {
		return nil, "", false, policyErr
	}
	if policy.Mode != RetryModeDisabled {
		snapshot, snapshotErr := buildRetryLaunchConfigSnapshot(
			a, triggerID, triggerType, triggerData, dedupKey, resolvedAt,
		)
		if snapshotErr != nil {
			return nil, "", false, snapshotErr
		}
		snapshotJSON, snapshotErr := encodeRetryLaunchConfigSnapshot(snapshot)
		if snapshotErr != nil {
			return nil, "", false, snapshotErr
		}
		safeTriggerData := snapshot.TriggerData
		run.TriggerData = safeTriggerData
		run.DisplayTitle = snapshot.ResolvedTitle
		groupID := uuid.NewString()
		policyJSON, _ := json.Marshal(policy)
		run.RetryGroupID = groupID
		run.RetryGroupGeneration = 1
		run.RetryState = RetryStateTriggered
		run.RetryBaseTitle = run.DisplayTitle
		run.RetryResolvedTitle = snapshot.ResolvedTitle
		run.RetryPolicySnapshot = string(policyJSON)
		run.RetryTriggerSnapshot = string(safeTriggerData)
		run.RetryLaunchConfigSnapshot = snapshotJSON
		run.RetryLaunchConfigVersion = snapshot.Version
		run.RetryResolvedPrompt = snapshot.ResolvedPrompt
		run.RetryResolvedTriggerAt = &resolvedAt
		run.RetryContinuationSnapshot = snapshotJSON
	}
	if a.TaskMode == TaskModeManagedConversation {
		snapshotManagedAutomationDestination(a, run)
	}

	duplicate, persistErr := s.persistAdmittedRun(
		ctx, a, run, matchedTriggerIDs, triggerID, triggerType, triggerData, dedupKey,
	)
	if duplicate {
		return nil, "", true, nil
	}
	if persistErr != nil {
		return nil, "", false, persistErr
	}
	s.recordTriggerEvaluation(ctx, triggerID, resolvedAt)
	return run, "", false, nil
}

// recordTriggerEvaluation advances the trigger's evaluation cursor while the
// caller still holds the per-automation admission lock. A failed write keeps
// the existing warning policy and must not fail the admitted firing.
func (s *Service) recordTriggerEvaluation(ctx context.Context, triggerID string, evaluatedAt time.Time) {
	if err := s.store.UpdateTriggerEvaluatedAt(ctx, triggerID, evaluatedAt); err != nil {
		s.logger.Warn("failed to update last_evaluated_at",
			zap.String("trigger_id", triggerID), zap.Error(err))
	}
}

func (s *Service) persistAdmittedRun(
	ctx context.Context, a *Automation, run *AutomationRun, matchedTriggerIDs []string,
	triggerID string, triggerType TriggerType, triggerData json.RawMessage, dedupKey string,
) (bool, error) {
	if run.RetryGroupID == "" {
		return s.finishAdmissionWrite(
			ctx, a, triggerID, triggerType, triggerData, dedupKey,
			s.store.CreateRun(ctx, run), "record admitted run",
		)
	}
	encodedTriggerIDs, _ := json.Marshal(matchedTriggerIDs)
	canonicalTriggerIDs := canonicalRetryTriggerIDs(string(encodedTriggerIDs), triggerID)
	encodedTriggerIDs, _ = json.Marshal(canonicalTriggerIDs)
	group := &RetryGroup{
		ID: run.RetryGroupID, AutomationID: a.ID, TriggerID: triggerID,
		TriggerIDsJSON: string(encodedTriggerIDs),
		Generation:     1, State: RetryGroupLive,
	}
	return s.finishAdmissionWrite(
		ctx, a, triggerID, triggerType, triggerData, dedupKey,
		s.store.CreateRetryAdmission(ctx, run, group), "record retry admission",
	)
}

func (s *Service) finishAdmissionWrite(
	ctx context.Context, a *Automation, triggerID string, triggerType TriggerType,
	triggerData json.RawMessage, dedupKey string, admissionErr error, operation string,
) (bool, error) {
	if admissionErr == nil {
		return false, nil
	}
	if errors.Is(admissionErr, ErrRetryCapacityReached) {
		s.recordSkippedTrigger(ctx, a, triggerID, triggerType, triggerData, dedupKey, "", admissionErr.Error(), a.MaxConcurrentRuns)
		return true, nil
	}
	if s.recordDuplicateAdmissionConflict(ctx, a, triggerID, triggerType, triggerData, dedupKey, admissionErr) {
		return true, nil
	}
	return false, fmt.Errorf("%s: %w", operation, admissionErr)
}

func (s *Service) recordDuplicateAdmissionConflict(
	ctx context.Context, a *Automation, triggerID string, triggerType TriggerType,
	triggerData json.RawMessage, dedupKey string, admissionErr error,
) bool {
	if dedupKey == "" || !isUniqueConstraint(admissionErr) {
		return false
	}
	exists, err := s.store.HasRunWithDedupKey(ctx, a.ID, dedupKey)
	if err != nil || !exists {
		return false
	}
	s.recordDuplicateSkippedTrigger(ctx, a, triggerID, triggerType, triggerData, dedupKey)
	return true
}

// PreTaskCreationDedupKey returns the dedup key to persist on an audit row
// recorded before any task exists for the firing — a duplicate-skip row, a
// capacity-skip row, or a failed-run row recorded outside the primary
// MarkRunTerminal path. HasRunWithDedupKey counts any row with a matching
// dedup key regardless of status, so such a row that kept the key would
// permanently block re-admission of that key — including after the run that
// actually produced it is deleted. For webhook and github_pr_merged, deleting
// a run is the documented way to reprocess a dedup'd delivery, so these rows
// must not carry the key that would defeat that.
func PreTaskCreationDedupKey(triggerType TriggerType, dedupKey string) string {
	if triggerType == TriggerTypeGitHubPRMerged || triggerType == TriggerTypeWebhook {
		return ""
	}
	return dedupKey
}

// recordDuplicateSkippedTrigger persists the AC-001.2-required skip record
// for a firing suppressed by dedup — previously this branch only logged at
// Debug and left no audit trail.
func (s *Service) recordDuplicateSkippedTrigger(
	ctx context.Context, a *Automation, triggerID string, triggerType TriggerType,
	triggerData json.RawMessage, dedupKey string,
) {
	run := &AutomationRun{
		AutomationID: a.ID,
		TriggerID:    triggerID,
		TriggerType:  triggerType,
		Status:       RunStatusSkipped,
		DedupKey:     PreTaskCreationDedupKey(triggerType, dedupKey),
		TriggerData:  triggerData,
		ErrorMessage: "duplicate trigger: dedup key already fired",
		DisplayTitle: RenderRunDisplayTitle(a, triggerType, triggerData),
	}
	if err := s.store.CreateRun(ctx, run); err != nil {
		s.logger.Warn("failed to record duplicate-skipped run", zap.Error(err))
	}
}

func (s *Service) automationCapacity(ctx context.Context, a *Automation) (string, int, bool, error) {
	if a.MaxConcurrentRuns <= 0 {
		return "", 0, false, nil
	}
	active, err := s.store.CountActiveRuns(ctx, a.ID)
	if err != nil {
		return "", 0, false, fmt.Errorf("count active runs: %w", err)
	}
	if active < a.MaxConcurrentRuns {
		return "", active, false, nil
	}
	return fmt.Sprintf("max_concurrent_runs=%d reached", a.MaxConcurrentRuns), active, true, nil
}

func (s *Service) recordSkippedTrigger(
	ctx context.Context,
	a *Automation,
	triggerID string,
	triggerType TriggerType,
	triggerData json.RawMessage,
	dedupKey, dedupReason, reason string,
	active int,
) {
	skipRun := &AutomationRun{
		AutomationID: a.ID,
		TriggerID:    triggerID,
		TriggerType:  triggerType,
		Status:       RunStatusSkipped,
		DedupKey:     PreTaskCreationDedupKey(triggerType, dedupKey),
		DedupReason:  dedupReason,
		TriggerData:  triggerData,
		ErrorMessage: reason,
		DisplayTitle: RenderRunDisplayTitle(a, triggerType, triggerData),
	}
	if err := s.store.CreateRun(ctx, skipRun); err != nil {
		s.logger.Warn("failed to record skipped run", zap.Error(err))
	}
	s.logger.Info("automation trigger skipped: concurrency cap reached",
		zap.String("automation_id", a.ID), zap.Int("active", active), zap.Int("max", a.MaxConcurrentRuns))
}

// RecordRun records a trigger run outcome.
func (s *Service) RecordRun(ctx context.Context, run *AutomationRun) error {
	if run == nil {
		return fmt.Errorf("automation run is required")
	}
	unlock := s.automationRunLock(run.AutomationID)
	defer unlock()
	if run.TriggerDataJSON == "" {
		run.TriggerDataJSON = string(run.TriggerData)
	}
	adopted, err := s.store.AdoptTriggeredRun(ctx, run)
	if err != nil {
		return err
	}
	if adopted {
		return nil
	}
	return s.store.CreateRun(ctx, run)
}

func (s *Service) BindRunTask(ctx context.Context, runID, taskID, repositoryReason string) error {
	unlock, err := s.lockRun(ctx, runID)
	if err != nil {
		return err
	}
	defer unlock()
	return s.store.BindRunTask(ctx, runID, taskID, repositoryReason)
}

func (s *Service) SetContinuationTaskID(ctx context.Context, automationID, taskID string) error {
	return s.store.SetContinuationTaskID(ctx, automationID, taskID)
}

func (s *Service) BindRun(ctx context.Context, runID, taskID, sessionID, turnID string, action ThreadAction, reason string) error {
	unlock, err := s.lockRun(ctx, runID)
	if err != nil {
		return err
	}
	defer unlock()
	return s.store.BindRun(ctx, runID, taskID, sessionID, turnID, action, reason)
}

func (s *Service) MarkRunTerminal(ctx context.Context, runID, sessionID, turnID string, status RunStatus, errMsg string) error {
	return s.store.MarkRunTerminal(ctx, runID, sessionID, turnID, status, errMsg)
}

func (s *Service) MarkRunTerminalByBinding(ctx context.Context, taskID, sessionID, turnID string, status RunStatus, errMsg string) error {
	return s.store.MarkRunTerminalByBinding(ctx, taskID, sessionID, turnID, status, errMsg)
}
func (s *Service) ListOpenRunsByTaskID(ctx context.Context, taskID string) ([]*AutomationRun, error) {
	runs, err := s.store.ListOpenRunsByTaskID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for i, run := range runs {
		runs[i], err = s.retryRunWithOperationBinding(ctx, run)
		if err != nil {
			return nil, err
		}
	}
	return runs, nil
}
func (s *Service) ReleaseRetryClaim(ctx context.Context, runID, token string, generation int64) error {
	return s.store.ReleaseRetryClaim(ctx, runID, token, generation)
}

func (s *Service) DeferRetryClaimForCapacity(ctx context.Context, runID, token string, generation int64) error {
	return s.store.DeferRetryClaimForCapacity(ctx, runID, token, generation)
}

func (s *Service) RetryClaimCapacityAvailable(ctx context.Context, runID string) (bool, error) {
	run, err := s.store.GetRun(ctx, runID)
	if err != nil {
		return false, err
	}
	if run == nil {
		return false, fmt.Errorf("retry run %q not found", runID)
	}
	snapshot, err := DecodeRetryLaunchConfigSnapshot(run.RetryLaunchConfigSnapshot, run.RetryLaunchConfigVersion)
	if err != nil {
		return false, err
	}
	if snapshot.MaxConcurrentRuns <= 0 {
		return true, nil
	}
	active, err := s.store.CountActiveRuns(ctx, snapshot.AutomationID)
	if err != nil {
		return false, err
	}
	return active < snapshot.MaxConcurrentRuns, nil
}

func (s *Service) ListRetryHistory(ctx context.Context, automationID, cursor string, limit int) (*RetryHistoryPage, error) {
	if err := s.authorizeAutomation(ctx, automationID); err != nil {
		return nil, err
	}
	page, err := s.store.ListRetryHistory(ctx, automationID, cursor, limit)
	s.projectCredentialRetryHistory(ctx, page)
	return page, err
}

func (s *Service) ListWorkspaceRetryHistory(ctx context.Context, workspaceID, cursor string, limit int) (*RetryHistoryPage, error) {
	if err := s.authorizeWs(ctx, workspaceID); err != nil {
		return nil, err
	}
	page, err := s.store.ListWorkspaceRetryHistory(ctx, workspaceID, cursor, limit)
	s.projectCredentialRetryHistory(ctx, page)
	return page, err
}

func (s *Service) projectCredentialRetryHistory(ctx context.Context, page *RetryHistoryPage) {
	if page == nil {
		return
	}
	for _, attempt := range page.Items {
		if attempt != nil {
			attempt.Attempts = s.projectCredentialRuns(ctx, attempt.Attempts)
		}
	}
}

func credentialRunOwnedByCaller(ctx context.Context, run *AutomationRun) bool {
	identity, ok := authn.IdentityFromContext(ctx)
	return run == nil || run.ProtectedCreatorUserID == "" || !ok || identity.Synthetic || identity.UserID == run.ProtectedCreatorUserID
}

// MarkRunFailedByTaskID transitions a still-pending run (task_created) into
// the failed state. Used when something downstream of task creation aborts
// the run, e.g. a permission prompt an automation run can't answer.
func (s *Service) MarkRunFailedByTaskID(ctx context.Context, taskID, errMsg string) error {
	return s.store.MarkRunFailedByTaskID(ctx, taskID, errMsg)
}

// MarkDeferredRunFailedByTaskID closes an unbound run after its queued task is deleted.
func (s *Service) MarkDeferredRunFailedByTaskID(ctx context.Context, taskID, errMsg string) error {
	return s.store.MarkDeferredRunFailedByTaskID(ctx, taskID, errMsg)
}

// MarkRunSucceededByTaskID transitions a still-pending run (task_created)
// into the succeeded state when the launched agent finishes cleanly.
func (s *Service) MarkRunSucceededByTaskID(ctx context.Context, taskID string) error {
	return s.store.MarkRunSucceededByTaskID(ctx, taskID)
}

// PrunableRunTaskIDs names the tasks whose workspaces the caller may reclaim
// now that finalizedTaskID's run has reached a terminal status. See the store
// method for what counts as prunable.
//
// Unauthorized on purpose, like RecordRun and MarkRun{Failed,Succeeded}ByTaskID
// beside it: the only caller is the orchestrator's own run finalization, which
// runs on a background goroutine with no user in its context. An authorized
// call there would fail for every automation rather than for none.
func (s *Service) PrunableRunTaskIDs(ctx context.Context, finalizedTaskID string, keep int) ([]string, error) {
	return s.store.PrunableRunTaskIDs(ctx, finalizedTaskID, keep)
}

// RunWorkspaceInUse reports whether an agent is holding the given task's
// workspace right now. Unauthorized for the same reason as PrunableRunTaskIDs:
// its only caller is the orchestrator's own sweep, re-checking the answer that
// PrunableRunTaskIDs gave it before it deletes anything.
func (s *Service) RunWorkspaceInUse(ctx context.Context, taskID string) (bool, error) {
	return s.store.RunWorkspaceInUse(ctx, taskID)
}

// GetWebhookSecret returns the webhook secret for an automation.
func (s *Service) GetWebhookSecret(ctx context.Context, id string) (string, error) {
	a, err := s.store.GetAutomation(ctx, id)
	if err != nil {
		return "", err
	}
	if a == nil {
		return "", fmt.Errorf("automation not found: %s", id)
	}
	if err := s.authorizeWsScope(ctx, a.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		return "", err
	}
	return a.WebhookSecret, nil
}
