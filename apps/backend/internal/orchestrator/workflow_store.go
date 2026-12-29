package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/taskdependencies"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/steptelemetry"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/workflow/engine"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/workflow/stepentry"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// taskUpdatedPublisher is the minimal hook the workflow store needs to emit
// task.updated events. The orchestrator Service binds this to its shared
// publishTaskUpdated helper so the publisher wiring stays in one place.
type taskUpdatedPublisher func(ctx context.Context, task *models.Task, oldWorkflowIDs ...string)

type taskMovedPublisher func(ctx context.Context, task *models.Task, fromWorkflowID, fromStepID, toStepID, sessionID string)
type taskQueuePromotedPublisher func(ctx context.Context, task *models.Task)
type taskStateChangedPublisher func(ctx context.Context, task *models.Task, oldState v1.TaskState)

type guardedTransitionLifecycle func(ctx context.Context, taskID, sessionID, fromStepID, toStepID string, trigger engine.Trigger) (bool, error)

// workflowTransitionCommitResult carries the admission decision and limit used by the transition commit.
type workflowTransitionCommitResult struct {
	Applied        bool
	AdmissionKnown bool
	WIPAdmitted    bool
	WIPLimit       int
}

type workflowMoveLimitsRepository interface {
	CountTasksByWorkflowStepExcludingTask(ctx context.Context, stepID, excludeTaskID string) (int, error)
}

type workflowAdmittedCountRepository interface {
	CountAdmittedTasksByWorkflowStep(ctx context.Context, stepID string) (int, error)
}

type workflowLimitedMoveRepository interface {
	UpdateTaskIfWorkflowStepHasCapacity(ctx context.Context, task *models.Task, targetStepID, excludeTaskID string, limit int) error
}

type workflowMoveAdmissionRepository interface {
	UpdateTaskWithWorkflowStepAdmission(ctx context.Context, task *models.Task, sourceStepID, targetStepID string, limit int) (bool, error)
}

// workflowMoveAdmissionAppliedRepository is the automatic-transition variant
// of workflowMoveAdmissionRepository. It is separate so test fakes that only
// exercise the unconditional path do not need to grow a method they never
// call. applied=false means the admission refused the write because a later
// business state owns the row; the caller must not run destination effects.
type workflowMoveAdmissionAppliedRepository interface {
	UpdateTaskWithWorkflowStepAdmissionReportingApplied(
		ctx context.Context, task *models.Task, sourceStepID, targetStepID string, limit int,
	) (admitted, applied bool, err error)
}

// workflowMoveAdmissionCASRepository is the AC-46/48 compare-and-swap
// variant of workflowMoveAdmissionRepository. It is a separate interface
// (rather than a new method on workflowMoveAdmissionRepository) so fakes in
// tests that only exercise the unconditional move path do not need to grow a
// method they never call.
type workflowMoveAdmissionCASRepository interface {
	UpdateTaskWithWorkflowStepAdmissionIfAtStep(
		ctx context.Context, task *models.Task, expectedStepID, targetStepID string, limit int,
	) (applied bool, err error)
}

type deferredMoveAdmissionRepository interface {
	UpdateTaskWithWorkflowStepAdmissionForDeferredMove(
		ctx context.Context,
		task *models.Task,
		expectedStepID, targetStepID string,
		limit int,
		record messagequeue.PendingMoveRecord,
	) (admitted, applied bool, err error)
	MarkDeferredMoveAppliedForSession(
		ctx context.Context,
		taskID, moveID string,
		record messagequeue.PendingMoveRecord,
	) (applied bool, err error)
}

type workflowQueuedTaskPromoter interface {
	PromoteQueuedTaskIfWorkflowStepHasCapacity(ctx context.Context, task *models.Task, fromStepID, destinationStepID string, limit int) (bool, error)
}

type workflowDependencyAwareQueuedTaskPromoter interface {
	PromoteQueuedTaskIfWorkflowStepHasCapacityAndDependenciesResolved(ctx context.Context, task *models.Task, fromStepID, destinationStepID string, limit int) (bool, error)
}

type workflowPullRepository interface {
	NextPullCandidateExcluding(ctx context.Context, stepID string, excludeTaskIDs []string) (*models.Task, error)
}

type workflowQueuedPullRepository interface {
	NextQueuedTaskForStepExcluding(ctx context.Context, feederStepID, destinationStepID string, excludeTaskIDs []string) (*models.Task, error)
}

type workflowTaskStepEntryReader interface {
	GetTaskWorkflowStepEntry(ctx context.Context, taskID string) (workflowID, stepID string, transitionID int64, err error)
}

type workflowStepTaskLister interface {
	ListTasksByWorkflowStep(ctx context.Context, workflowStepID string) ([]*models.Task, error)
}

type queuedTaskLister interface {
	ListQueuedTasks(ctx context.Context) ([]*models.Task, error)
}

func queuedMoveExitPending(task *models.Task) bool {
	if task == nil || task.Metadata == nil {
		return false
	}
	if _, pending := task.Metadata[models.MetaKeyQueuedMoveExitPending]; !pending {
		return false
	}
	_, completed := task.Metadata[models.MetaKeyQueuedMoveExitCompleted]
	return !completed
}

// operationLedger is the in-memory idempotency ledger every OperationID-keyed
// workflow trigger dedups against. Its zero value is usable: no constructor,
// no initialization statement, safe for concurrent use without external
// locking. A Service holds exactly one, as a direct field whose lifetime
// outlives any single workflowStore built from it (see
// docs/specs/workflow-engine-operation-ledger-lifetime/spec.md).
type operationLedger struct {
	applied sync.Map
}

func (l *operationLedger) isApplied(operationID string) bool {
	if operationID == "" {
		return false
	}
	_, ok := l.applied.Load(operationID)
	return ok
}

func (l *operationLedger) markApplied(operationID string) {
	if operationID == "" {
		return
	}
	l.applied.Store(operationID, true)
}

// workflowStore implements engine.TransitionStore by delegating to the
// orchestrator's existing repositories and services.
type workflowStore struct {
	repo                sessionExecutorStore
	workflowStepGetter  WorkflowStepGetter
	agentManager        executor.AgentManagerClient
	publishTaskUpdated  taskUpdatedPublisher
	publishTaskMoved    taskMovedPublisher
	publishTaskPromoted taskQueuePromotedPublisher
	publishStateChanged taskStateChangedPublisher
	logger              *logger.Logger
	stepHistoryRecorder StepHistoryRecorder
	guardedLifecycle    guardedTransitionLifecycle
	ledger              *operationLedger
	stepCache           *stepSpecCache
	// blockedPullCandidates lists the tasks that a pull into a step must pass
	// over because of an unresolved dependency.
	blockedPullCandidates func(context.Context, *wfmodels.WorkflowStep) ([]string, error)
}

func newWorkflowStore(
	repo sessionExecutorStore,
	stepGetter WorkflowStepGetter,
	agentMgr executor.AgentManagerClient,
	publishTaskUpdated taskUpdatedPublisher,
	log *logger.Logger,
	ledger *operationLedger,
	publishers ...interface{},
) *workflowStore {
	var moved taskMovedPublisher
	var promoted taskQueuePromotedPublisher
	var stateChanged taskStateChangedPublisher
	var history StepHistoryRecorder
	for _, publisher := range publishers {
		switch value := publisher.(type) {
		case taskMovedPublisher:
			moved = value
		case func(context.Context, *models.Task, string, string, string, string):
			moved = taskMovedPublisher(value)
		case taskQueuePromotedPublisher:
			promoted = value
		case StepHistoryRecorder:
			// Keep transition-history ownership in the workflow store for
			// queue promotions, which otherwise bypass the normal move API.
			history = value
		case func(context.Context, *models.Task):
			promoted = taskQueuePromotedPublisher(value)
		case taskStateChangedPublisher:
			stateChanged = value
		case func(context.Context, *models.Task, v1.TaskState):
			stateChanged = taskStateChangedPublisher(value)
		}
	}
	return &workflowStore{
		repo:                repo,
		workflowStepGetter:  stepGetter,
		agentManager:        agentMgr,
		publishTaskUpdated:  publishTaskUpdated,
		publishTaskMoved:    moved,
		publishTaskPromoted: promoted,
		publishStateChanged: stateChanged,
		logger:              log,
		stepHistoryRecorder: history,
		ledger:              ledger,
		stepCache:           newStepSpecCache(),
	}
}

func (s *workflowStore) setGuardedTransitionLifecycle(fn guardedTransitionLifecycle) {
	s.guardedLifecycle = fn
}

// LoadState tolerates a blank sessionID (the AC-62/F38 case of a task with
// zero task_sessions rows) by skipping the session lookup entirely rather
// than erroring: CurrentStepID always comes from the task row, matching the
// sessionID == "" sentinel convention already used elsewhere (AC-16a).
func (s *workflowStore) LoadState(ctx context.Context, taskID, sessionID string) (engine.MachineState, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return engine.MachineState{}, fmt.Errorf("load task %s: %w", taskID, err)
	}

	if sessionID == "" {
		return s.assembleMachineStateWithStepEntry(ctx, task, nil, false)
	}

	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return engine.MachineState{}, fmt.Errorf("load session %s: %w", sessionID, err)
	}

	isPassthrough := false
	if s.agentManager != nil {
		isPassthrough = s.agentManager.IsPassthroughSession(ctx, sessionID)
	}

	return s.assembleMachineStateWithStepEntry(ctx, task, session, isPassthrough)
}

func (s *workflowStore) assembleMachineStateWithStepEntry(
	ctx context.Context,
	task *models.Task,
	session *models.TaskSession,
	isPassthrough bool,
) (engine.MachineState, error) {
	state := assembleMachineState(task, session, isPassthrough)
	reader, ok := s.repo.(workflowTaskStepEntryReader)
	if !ok {
		return state, nil
	}
	workflowID, stepID, transitionID, err := reader.GetTaskWorkflowStepEntry(ctx, task.ID)
	if err != nil {
		return engine.MachineState{}, fmt.Errorf("load workflow step entry for task %s: %w", task.ID, err)
	}
	state.WorkflowID = workflowID
	state.CurrentStepID = stepID
	state.WorkflowStepTransitionID = transitionID
	return state, nil
}

// LoadStep returns stepID's compiled spec, serving it from the process-local
// stepCache when fresh. On a miss, concurrent callers for the same stepID
// coalesce onto one DB read + compile via stepCache's singleflight group. The
// returned StepSpec is shared across callers and must be treated as
// immutable — see stepSpecCache's doc comment.
func (s *workflowStore) LoadStep(ctx context.Context, _, stepID string) (engine.StepSpec, error) {
	fetch := func() (engine.StepSpec, error) {
		step, err := s.workflowStepGetter.GetStep(ctx, stepID)
		if err != nil {
			return engine.StepSpec{}, fmt.Errorf("load step %s: %w", stepID, err)
		}
		if step == nil {
			return engine.StepSpec{}, fmt.Errorf("step %s not found", stepID)
		}
		return engine.CompileStep(step), nil
	}
	if s.stepCache == nil {
		return fetch()
	}
	return s.stepCache.getOrLoadStep(stepID, fetch)
}

// LoadNextStep returns the compiled spec of the step after currentPosition in
// workflowID, serving it from stepCache when fresh and coalescing concurrent
// misses on the same position. See LoadStep on cache sharing/immutability.
func (s *workflowStore) LoadNextStep(ctx context.Context, workflowID string, currentPosition int) (engine.StepSpec, error) {
	fetch := func() (engine.StepSpec, error) {
		step, err := s.workflowStepGetter.GetNextStepByPosition(ctx, workflowID, currentPosition)
		if err != nil {
			return engine.StepSpec{}, fmt.Errorf("load next step after position %d: %w", currentPosition, err)
		}
		if step == nil {
			return engine.StepSpec{}, fmt.Errorf("no next step after position %d in workflow %s", currentPosition, workflowID)
		}
		return engine.CompileStep(step), nil
	}
	if s.stepCache == nil {
		return fetch()
	}
	return s.stepCache.getOrLoadPos(workflowID, posDirectionNext, currentPosition, fetch)
}

// LoadPreviousStep returns the compiled spec of the step before
// currentPosition in workflowID, serving it from stepCache when fresh and
// coalescing concurrent misses on the same position. See LoadStep on cache
// sharing/immutability.
func (s *workflowStore) LoadPreviousStep(ctx context.Context, workflowID string, currentPosition int) (engine.StepSpec, error) {
	fetch := func() (engine.StepSpec, error) {
		step, err := s.workflowStepGetter.GetPreviousStepByPosition(ctx, workflowID, currentPosition)
		if err != nil {
			return engine.StepSpec{}, fmt.Errorf("load previous step before position %d: %w", currentPosition, err)
		}
		if step == nil {
			return engine.StepSpec{}, fmt.Errorf("no previous step before position %d in workflow %s", currentPosition, workflowID)
		}
		return engine.CompileStep(step), nil
	}
	if s.stepCache == nil {
		return fetch()
	}
	return s.stepCache.getOrLoadPos(workflowID, posDirectionPrev, currentPosition, fetch)
}

func (s *workflowStore) ApplyTransition(ctx context.Context, taskID, sessionID, fromStepID, toStepID string, trigger engine.Trigger) error {
	_, err := s.applyTransition(ctx, taskID, sessionID, fromStepID, toStepID, trigger, "", nil)
	return err
}

// applyTransitionReportingApplied returns the commit result for callers that
// run the target step's lifecycle after the commit. Applied=false means the
// task row was not written, so the caller must not treat the move as done.
func (s *workflowStore) applyTransitionReportingApplied(
	ctx context.Context, taskID, sessionID, fromStepID, toStepID string, trigger engine.Trigger,
) (workflowTransitionCommitResult, error) {
	_, result, err := s.applyTransitionWithResult(ctx, taskID, sessionID, fromStepID, toStepID, trigger, "", nil)
	return result, err
}

func (s *workflowStore) ApplyDeferredMoveTransition(
	ctx context.Context,
	taskID, sessionID, fromStepID, toStepID, moveID string,
	record messagequeue.PendingMoveRecord,
) (int64, error) {
	return s.applyTransition(
		ctx, taskID, sessionID, fromStepID, toStepID, engine.TriggerOnEnter, moveID, &record,
	)
}

func (s *workflowStore) MarkDeferredMoveApplied(
	ctx context.Context,
	taskID, moveID string,
	record messagequeue.PendingMoveRecord,
) error {
	if moveID == "" {
		return nil
	}
	repo, ok := s.repo.(deferredMoveAdmissionRepository)
	if !ok {
		return fmt.Errorf("deferred move repository unavailable")
	}
	applied, err := repo.MarkDeferredMoveAppliedForSession(ctx, taskID, moveID, record)
	if err != nil {
		return fmt.Errorf("persist deferred move identity: %w", err)
	}
	if !applied {
		return errDeferredMoveAlreadyApplied
	}
	return nil
}

func (s *workflowStore) markDeferredMoveAppliedUnfenced(ctx context.Context, taskID, moveID string) error {
	if moveID == "" {
		return nil
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("load task for deferred move identity: %w", err)
	}
	if err := markDeferredMoveApplied(task, moveID); err != nil {
		return err
	}
	if err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task); err != nil {
		return fmt.Errorf("persist deferred move identity: %w", err)
	}
	return nil
}

func (s *workflowStore) applyTransition(
	ctx context.Context,
	taskID, sessionID, fromStepID, toStepID string,
	trigger engine.Trigger,
	moveID string,
	deferredMove *messagequeue.PendingMoveRecord,
) (int64, error) {
	transitionID, _, err := s.applyTransitionWithResult(ctx, taskID, sessionID, fromStepID, toStepID, trigger, moveID, deferredMove)
	return transitionID, err
}

func (s *workflowStore) applyTransitionWithResult(
	ctx context.Context,
	taskID, sessionID, fromStepID, toStepID string,
	trigger engine.Trigger,
	moveID string,
	deferredMove *messagequeue.PendingMoveRecord,
) (int64, workflowTransitionCommitResult, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return 0, workflowTransitionCommitResult{}, fmt.Errorf("load task for transition: %w", err)
	}
	targetStep, err := s.workflowStepGetter.GetStep(ctx, toStepID)
	if err != nil {
		return 0, workflowTransitionCommitResult{}, fmt.Errorf("load target step for transition: %w", err)
	}
	// Keep WorkflowID in sync with the target step's owning workflow. Most
	// callers transition within the same workflow (targetStep.WorkflowID ==
	// task.WorkflowID already), but applyPendingMove uses this path for
	// cross-workflow move_task_kandev hand-offs too — without this, the task
	// would end up with a step ID from a workflow its WorkflowID doesn't match.
	if err := markDeferredMoveApplied(task, moveID); err != nil {
		return 0, workflowTransitionCommitResult{}, err
	}

	oldWorkflowID, oldState := task.WorkflowID, task.State
	if targetStep != nil {
		task.WorkflowID = targetStep.WorkflowID
	}
	task.WorkflowStepID = toStepID
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	task.QueuedAt = nil
	if task.Metadata != nil {
		delete(task.Metadata, models.MetaKeyQueuedMoveExitPending)
		delete(task.Metadata, models.MetaKeyQueuedMoveExitCompleted)
		delete(task.Metadata, models.MetaKeyQueuePromotionPending)
	}
	// Publish the on_turn_complete signal's handoff on the same task snapshot
	// as admission so a queued destination cannot promote in between.
	s.carryStepHandoffForTransition(ctx, task, sessionID, fromStepID, toStepID, trigger)
	task.UpdatedAt = time.Now().UTC()
	// engine_transition applies only when no outer caller already declared a
	// trigger — applyPendingMove sets mcp_deferred_move before reaching this
	// path, and that must survive rather than be overwritten.
	transitionCtx := transitionContext(ctx, sessionID, trigger, targetStep)
	var admitted, applied bool
	if deferredMove != nil {
		admitted, applied, err = s.updateDeferredTransitionTask(
			transitionCtx, task, fromStepID, targetStep, *deferredMove,
		)
	} else {
		admitted, applied, err = s.updateTransitionTask(transitionCtx, task, fromStepID, targetStep)
	}
	if err != nil {
		return 0, workflowTransitionCommitResult{}, fmt.Errorf("update task workflow step: %w", err)
	}
	if !applied {
		return 0, workflowTransitionCommitResult{}, nil
	}
	if canceller, ok := s.repo.(interface {
		CancelWorkflowWaitsForDepartedStep(context.Context, string, string, string, time.Time) (int64, error)
	}); ok {
		if _, cancelErr := canceller.CancelWorkflowWaitsForDepartedStep(ctx, taskID, fromStepID,
			"moved", time.Now().UTC()); cancelErr != nil && s.logger != nil {
			s.logger.Warn("failed to clear workflow waits for departed step",
				zap.String("task_id", taskID), zap.String("step_id", fromStepID), zap.Error(cancelErr))
		}
	}

	// Pass the pre-move workflow ID through so cross-workflow transitions
	// carry old_workflow_id on the task.updated payload — the frontend uses
	// that field to remove the task from its previous workflow's snapshot
	// instead of leaving a stale duplicate until reload.
	s.publishTaskUpdated(ctx, task, oldWorkflowID)
	s.publishCommittedCompletion(ctx, task, oldState)

	if deferredMove == nil && task.QueuedForStepID == "" {
		if err := s.repo.UpdateSessionReviewStatus(ctx, sessionID, ""); err != nil {
			s.logger.Warn("failed to clear session review status",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}

	s.logger.Info("workflow transition applied",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("from_step_id", fromStepID),
		zap.String("to_step_id", toStepID))

	s.pullNextTaskOnVacate(ctx, fromStepID, taskID)

	wipLimit := 0
	if targetStep != nil {
		wipLimit = targetStep.WIPLimit
	}
	return task.WorkflowStepTransitionID, workflowTransitionCommitResult{
		Applied:        true,
		AdmissionKnown: targetStep != nil,
		WIPAdmitted:    admitted,
		WIPLimit:       wipLimit,
	}, nil
}

func (s *workflowStore) carryStepHandoffForTransition(
	ctx context.Context,
	task *models.Task,
	sessionID, fromStepID, toStepID string,
	trigger engine.Trigger,
) {
	if trigger != engine.TriggerOnTurnComplete {
		return
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Debug("failed to load session for step handoff carry",
			zap.String("session_id", sessionID), zap.Error(err))
		return
	}
	if session == nil {
		return
	}
	var consumedSignal *models.PendingStepCompletionSignal
	if signal, has := matchingWorkflowSignal(ctx, s.repo, task.ID, fromStepID, session); has {
		consumedSignal = signal
	}
	setStepHandoffCarryMetadata(task, toStepID, consumedSignal)
}

func transitionContext(
	ctx context.Context,
	sessionID string,
	trigger engine.Trigger,
	targetStep *wfmodels.WorkflowStep,
) context.Context {
	transitionCtx := ctx
	if !steptelemetry.HasTrigger(transitionCtx) {
		transitionCtx = engineTransitionAttribution(transitionCtx, sessionID, trigger)
	}
	if targetStep != nil {
		if _, wantsAllocation := stepentry.ResultHolderFromContext(ctx); wantsAllocation {
			if pending, ok := stepentry.BuildPendingAllocation(targetStep.ID, targetStep.Events.OnEnter); ok {
				transitionCtx = stepentry.WithPendingAllocation(transitionCtx, pending)
			}
		}
	}
	return transitionCtx
}

func (s *workflowStore) updateDeferredTransitionTask(
	ctx context.Context,
	task *models.Task,
	fromStepID string,
	targetStep *wfmodels.WorkflowStep,
	record messagequeue.PendingMoveRecord,
) (bool, bool, error) {
	repo, ok := s.repo.(deferredMoveAdmissionRepository)
	if !ok {
		return false, false, fmt.Errorf("deferred move repository unavailable")
	}
	admitted, applied, err := repo.UpdateTaskWithWorkflowStepAdmissionForDeferredMove(
		ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit, record,
	)
	if err != nil {
		return false, false, err
	}
	if !applied {
		return false, false, errDeferredMoveSourceChanged
	}
	return admitted, applied, nil
}

// ApplyTransitionIfAtStep is the AC-46/48 compare-and-swap variant of
// ApplyTransition used by the workflow engine's guarded-transition
// re-evaluation apply path (Engine.reevaluateGuardedTransitions). The service
// can install a lifecycle bridge so this CAS goes through the same
// orchestrator hooks as other engine transitions. applied=false means the
// task's persisted step no longer equals expectedStepID by the time the
// underlying repository checked — a concurrent transition already moved it —
// which is not an error.
func (s *workflowStore) ApplyTransitionIfAtStep(
	ctx context.Context, taskID, sessionID, expectedStepID, toStepID string, trigger engine.Trigger,
) (bool, error) {
	if s.guardedLifecycle != nil {
		return s.guardedLifecycle(ctx, taskID, sessionID, expectedStepID, toStepID, trigger)
	}
	return s.applyTransitionIfAtStep(ctx, taskID, sessionID, expectedStepID, toStepID, trigger)
}

func (s *workflowStore) applyTransitionIfAtStep(
	ctx context.Context, taskID, sessionID, expectedStepID, toStepID string, trigger engine.Trigger,
) (bool, error) {
	transitionCtx := ctx
	if !steptelemetry.HasTrigger(transitionCtx) {
		transitionCtx = engineTransitionAttribution(transitionCtx, sessionID, trigger)
	}
	task, oldWorkflowID, oldState, applied, _, err := s.applyTransitionIfAtStepRaw(transitionCtx, taskID, expectedStepID, toStepID)
	if err != nil {
		return false, err
	}
	if !applied {
		return false, nil
	}

	s.publishTaskUpdated(ctx, task, oldWorkflowID)
	s.publishCommittedCompletion(ctx, task, oldState)

	if task.QueuedForStepID == "" {
		if err := s.repo.UpdateSessionReviewStatus(ctx, sessionID, ""); err != nil {
			s.logger.Warn("failed to clear session review status",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}

	s.logger.Info("workflow transition applied (compare-and-swap)",
		zap.String("task_id", taskID),
		zap.String("session_id", sessionID),
		zap.String("from_step_id", expectedStepID),
		zap.String("to_step_id", toStepID))

	s.pullNextTaskOnVacate(ctx, expectedStepID, taskID)

	return true, nil
}

// applyTransitionIfAtStepRaw commits the guarded move without publishing
// events or changing session state. The service lifecycle wrapper uses this
// commit point after credential preflight and on_exit, then performs the
// remaining transition lifecycle after the CAS succeeds.
func (s *workflowStore) applyTransitionIfAtStepRaw(
	ctx context.Context, taskID, expectedStepID, toStepID string,
) (*models.Task, string, v1.TaskState, bool, int, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, "", "", false, 0, fmt.Errorf("load task for CAS transition: %w", err)
	}
	targetStep, err := s.workflowStepGetter.GetStep(ctx, toStepID)
	if err != nil {
		return nil, "", "", false, 0, fmt.Errorf("load target step for CAS transition: %w", err)
	}
	if targetStep == nil {
		return nil, "", "", false, 0, fmt.Errorf("target step %s not found for CAS transition", toStepID)
	}
	casRepo, ok := s.repo.(workflowMoveAdmissionCASRepository)
	if !ok {
		return nil, "", "", false, 0, fmt.Errorf("workflow step CAS admission repository unavailable for step %s", toStepID)
	}

	oldWorkflowID, oldState := task.WorkflowID, task.State
	task.WorkflowID = targetStep.WorkflowID
	task.WorkflowStepID = toStepID
	task.WIPAdmitted = true
	task.QueuedForStepID = ""
	task.QueuedAt = nil
	if task.Metadata != nil {
		delete(task.Metadata, models.MetaKeyQueuedMoveExitPending)
		delete(task.Metadata, models.MetaKeyQueuedMoveExitCompleted)
		delete(task.Metadata, models.MetaKeyQueuePromotionPending)
	}
	task.UpdatedAt = time.Now().UTC()

	var applied bool
	if effect := workflowEffectFromContext(ctx); effect != nil {
		if effectRepo, ok := s.repo.(workflowMoveAdmissionCASEffectRepository); ok {
			applied, err = effectRepo.UpdateTaskWithWorkflowStepAdmissionIfAtStepAndEffect(
				ctx, task, expectedStepID, toStepID, targetStep.WIPLimit, effect,
			)
		} else {
			applied, err = casRepo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(
				ctx, task, expectedStepID, toStepID, targetStep.WIPLimit,
			)
		}
	} else {
		applied, err = casRepo.UpdateTaskWithWorkflowStepAdmissionIfAtStep(
			ctx, task, expectedStepID, toStepID, targetStep.WIPLimit,
		)
	}
	if err != nil {
		return nil, "", "", false, 0, fmt.Errorf("update task workflow step (CAS): %w", err)
	}
	if !applied {
		return nil, oldWorkflowID, oldState, false, targetStep.WIPLimit, nil
	}
	return task, oldWorkflowID, oldState, true, targetStep.WIPLimit, nil
}

func (s *workflowStore) publishCommittedCompletion(ctx context.Context, task *models.Task, oldState v1.TaskState) {
	if task.State == v1.TaskStateCompleted && task.State != oldState && s.publishStateChanged != nil {
		s.publishStateChanged(ctx, task, oldState)
	}
}

func markDeferredMoveApplied(task *models.Task, moveID string) error {
	if moveID == "" {
		return nil
	}
	applied, _ := task.Metadata[models.MetaKeyAppliedDeferredMoves].(map[string]interface{})
	if _, exists := applied[moveID]; exists {
		return errDeferredMoveAlreadyApplied
	}
	if applied == nil {
		applied = make(map[string]interface{})
	}
	applied[moveID] = true
	if task.Metadata == nil {
		task.Metadata = make(map[string]interface{})
	}
	task.Metadata[models.MetaKeyAppliedDeferredMoves] = applied
	return nil
}

func (s *workflowStore) updateTransitionTask(ctx context.Context, task *models.Task, fromStepID string, targetStep *wfmodels.WorkflowStep) (admitted, applied bool, err error) {
	if _, guarded := models.WorkflowStepTransitionGuardFromContext(ctx, task.ID, fromStepID); guarded {
		applied, err = guardedStepCompletionMove(ctx, s.repo, task, fromStepID, targetStep)
		return targetStep == nil || task.QueuedForStepID != targetStep.ID || task.WIPAdmitted, applied, err
	}

	if targetStep == nil {
		err := s.repo.UpdateTaskPreservingDeferredLaunch(ctx, task)
		return true, err == nil, err
	}
	if effect := workflowEffectFromContext(ctx); effect != nil {
		if effectRepo, ok := s.repo.(workflowMoveAdmissionEffectRepository); ok {
			return effectRepo.UpdateTaskWithWorkflowStepAdmissionAndEffect(
				ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit, effect,
			)
		}
	}
	if appliedRepo, ok := s.repo.(workflowMoveAdmissionAppliedRepository); ok {
		return appliedRepo.UpdateTaskWithWorkflowStepAdmissionReportingApplied(
			ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit,
		)
	}
	admissionRepo, ok := s.repo.(workflowMoveAdmissionRepository)
	if !ok {
		return false, false, fmt.Errorf("workflow step admission repository unavailable for step %s", targetStep.ID)
	}
	admitted, err = admissionRepo.UpdateTaskWithWorkflowStepAdmission(ctx, task, fromStepID, targetStep.ID, targetStep.WIPLimit)
	return admitted, err == nil, err
}

func (s *workflowStore) pullNextTaskOnVacate(ctx context.Context, vacatedStepID, excludeTaskID string) {
	// A queue/WIP reconciliation is always wip_pull, unconditionally
	// overriding whatever trigger the caller that vacated the step declared
	// (or absent, for the ReconcileQueuedTasks restart sweep) — the vacating
	// move and the resulting pull are two distinct ledger rows with two
	// distinct causes, and no single session initiates a pull.
	ctx = steptelemetry.WithAttribution(ctx, steptelemetry.Attribution{
		Trigger:   steptelemetry.TriggerWIPPull,
		ActorKind: steptelemetry.ActorSystem,
	})
	vacatedStep := s.pullEnabledStep(ctx, vacatedStepID)
	if vacatedStep == nil {
		return
	}
	limitsRepo, pullRepo, limitedRepo, ok := s.pullRepositories(vacatedStep.ID)
	if !ok {
		return
	}
	occupants, ok := s.currentWIPOccupants(ctx, limitsRepo, vacatedStep.ID)
	if !ok || (vacatedStep.WIPLimit > 0 && occupants >= vacatedStep.WIPLimit) {
		return
	}
	skipped := map[string]struct{}{excludeTaskID: {}}
	if s.blockedPullCandidates != nil && vacatedStep.WIPLimit > 0 {
		blocked, err := s.blockedPullCandidates(ctx, vacatedStep)
		if err != nil {
			s.logger.Warn("cannot pull feeder task: failed to read dependencies",
				zap.String("step_id", vacatedStep.ID), zap.Error(err))
			return
		}
		for _, taskID := range blocked {
			skipped[taskID] = struct{}{}
		}
	}
	for vacatedStep.WIPLimit <= 0 || occupants < vacatedStep.WIPLimit {
		pulled := s.pullOneFeederTask(ctx, pullRepo, limitedRepo, vacatedStep, occupants, skipped)
		if !pulled {
			return
		}
		occupants++
	}
}

// ReconcileQueuedTasks repairs persisted queues after a restart and after
// workflow-step configuration changes. The destination marker makes this
// bounded to the set of steps that actually have work waiting.
func (s *workflowStore) ReconcileQueuedTasks(ctx context.Context) {
	lister, ok := s.repo.(queuedTaskLister)
	if !ok {
		return
	}
	queued, err := lister.ListQueuedTasks(ctx)
	if err != nil {
		s.logger.Warn("failed to list queued tasks for reconciliation", zap.Error(err))
		return
	}
	seen := make(map[string]struct{}, len(queued))
	for _, task := range queued {
		if task == nil || task.QueuedForStepID == "" {
			continue
		}
		if _, exists := seen[task.QueuedForStepID]; exists {
			continue
		}
		seen[task.QueuedForStepID] = struct{}{}
		s.pullNextTaskOnVacate(ctx, task.QueuedForStepID, "")
	}
}

func (s *workflowStore) pullEnabledStep(ctx context.Context, vacatedStepID string) *wfmodels.WorkflowStep {
	if s.workflowStepGetter == nil || vacatedStepID == "" {
		return nil
	}
	vacatedStep, err := s.workflowStepGetter.GetStep(ctx, vacatedStepID)
	if err != nil || vacatedStep == nil {
		return nil
	}
	if vacatedStep.PullFromStepID == vacatedStep.ID {
		return nil
	}
	return vacatedStep
}

func (s *workflowStore) pullRepositories(stepID string) (workflowMoveLimitsRepository, workflowPullRepository, workflowLimitedMoveRepository, bool) {
	limitsRepo, ok := s.repo.(workflowMoveLimitsRepository)
	if !ok {
		s.logger.Warn("cannot pull feeder task: WIP limit repository unavailable",
			zap.String("step_id", stepID))
		return nil, nil, nil, false
	}
	pullRepo, ok := s.repo.(workflowPullRepository)
	if !ok {
		s.logger.Warn("cannot pull feeder task: pull repository unavailable",
			zap.String("step_id", stepID))
		return nil, nil, nil, false
	}
	limitedRepo, ok := s.repo.(workflowLimitedMoveRepository)
	if !ok {
		s.logger.Warn("cannot pull feeder task: transactional WIP limit repository unavailable",
			zap.String("step_id", stepID))
		return nil, nil, nil, false
	}
	return limitsRepo, pullRepo, limitedRepo, true
}

func (s *workflowStore) currentWIPOccupants(ctx context.Context, limitsRepo workflowMoveLimitsRepository, stepID string) (int, bool) {
	if admittedRepo, ok := s.repo.(workflowAdmittedCountRepository); ok {
		occupants, err := admittedRepo.CountAdmittedTasksByWorkflowStep(ctx, stepID)
		if err != nil {
			s.logger.Warn("cannot pull feeder task: failed to count admitted tasks",
				zap.String("step_id", stepID), zap.Error(err))
			return 0, false
		}
		return occupants, true
	}
	occupants, err := limitsRepo.CountTasksByWorkflowStepExcludingTask(ctx, stepID, "")
	if err != nil {
		s.logger.Warn("cannot pull feeder task: failed to count vacated step",
			zap.String("step_id", stepID), zap.Error(err))
		return 0, false
	}
	return occupants, true
}

func (s *workflowStore) pullOneFeederTask(
	ctx context.Context,
	pullRepo workflowPullRepository,
	limitedRepo workflowLimitedMoveRepository,
	vacatedStep *wfmodels.WorkflowStep,
	position int,
	skipped map[string]struct{},
) bool {
	if candidate := s.nextQueuedSameStepTask(ctx, vacatedStep.ID, skipped); candidate != nil {
		return s.promoteSameStepTask(ctx, candidate, vacatedStep, position, skipped, pullRepo, limitedRepo)
	}
	if vacatedStep.PullFromStepID == "" {
		return false
	}
	if s.publishTaskMoved == nil {
		return false
	}
	for {
		var candidate *models.Task
		var err error
		if queuedRepo, ok := s.repo.(workflowQueuedPullRepository); ok {
			candidate, err = queuedRepo.NextQueuedTaskForStepExcluding(ctx, vacatedStep.PullFromStepID, vacatedStep.ID, skippedTaskIDs(skipped))
		} else {
			candidate, err = pullRepo.NextPullCandidateExcluding(ctx, vacatedStep.PullFromStepID, skippedTaskIDs(skipped))
		}
		if err != nil {
			s.logger.Warn("cannot pull feeder task: failed to select candidate",
				zap.String("step_id", vacatedStep.ID), zap.Error(err))
			return false
		}
		if candidate == nil {
			return false
		}
		if s.feederStartIntentMustStayInPlace(ctx, candidate) {
			skipped[candidate.ID] = struct{}{}
			continue
		}
		if queuedMoveExitPending(candidate) {
			skipped[candidate.ID] = struct{}{}
			continue
		}
		if s.feederCandidateBlocked(ctx, candidate.ID) {
			skipped[candidate.ID] = struct{}{}
			continue
		}
		fromWorkflowID := candidate.WorkflowID
		fromStepID := candidate.WorkflowStepID
		candidate.WorkflowID = vacatedStep.WorkflowID
		candidate.WorkflowStepID = vacatedStep.ID
		// A pulled task leaves the queued band: an admitted task carrying a
		// stale queue marker would hold a WIP slot while entry effects skip it.
		// The promotion predicate still matches the stored marker.
		candidate.WIPAdmitted = true
		candidate.QueuedForStepID = ""
		candidate.QueuedAt = nil
		if candidate.Metadata == nil {
			candidate.Metadata = make(map[string]interface{})
		}
		candidate.Metadata[models.MetaKeyQueuePromotionPending] = map[string]interface{}{"from_step_id": fromStepID}
		candidate.Position = position
		oldState, stateChanged, err := s.syncQueuedPromotionState(ctx, candidate, vacatedStep)
		if err != nil {
			s.logger.Warn("skipping feeder task: failed to prepare promotion state",
				zap.String("task_id", candidate.ID), zap.Error(err))
			skipped[candidate.ID] = struct{}{}
			continue
		}
		candidate.UpdatedAt = time.Now().UTC()
		if supported, claimed, err := s.promoteQueuedTaskAtomically(ctx, candidate, fromStepID, vacatedStep.ID, vacatedStep.WIPLimit, vacatedStep.WIPLimit > 0); supported {
			if err != nil {
				s.logger.Warn("failed to promote feeder task", zap.String("task_id", candidate.ID), zap.Error(err))
				return false
			}
			if !claimed {
				skipped[candidate.ID] = struct{}{}
				continue
			}
		} else if admissionRepo, ok := s.repo.(workflowMoveAdmissionRepository); ok {
			claimed, err := admissionRepo.UpdateTaskWithWorkflowStepAdmission(ctx, candidate, fromStepID, vacatedStep.ID, vacatedStep.WIPLimit)
			if err != nil {
				s.logger.Warn("failed to promote feeder task", zap.String("task_id", candidate.ID), zap.Error(err))
				skipped[candidate.ID] = struct{}{}
				continue
			}
			if !claimed {
				skipped[candidate.ID] = struct{}{}
				continue
			}
		} else if err := limitedRepo.UpdateTaskIfWorkflowStepHasCapacity(ctx, candidate, vacatedStep.ID, candidate.ID, vacatedStep.WIPLimit); err != nil {
			skipped[candidate.ID] = struct{}{}
			s.logger.Warn("skipping feeder task that could not be pulled",
				zap.String("task_id", candidate.ID), zap.Error(err))
			continue
		}
		s.publishTaskUpdated(ctx, candidate)
		if stateChanged && s.publishStateChanged != nil {
			s.publishStateChanged(ctx, candidate, oldState)
		}
		sessionID := ""
		if session, err := s.repo.GetActiveTaskSessionByTaskID(ctx, candidate.ID); err == nil && session != nil {
			sessionID = session.ID
		}
		if s.stepHistoryRecorder != nil && sessionID != "" {
			if asyncRecorder, ok := s.stepHistoryRecorder.(asyncStepHistoryRecorder); ok {
				asyncRecorder.EnqueueStepTransition(sessionID, fromStepID, vacatedStep.ID, wfmodels.StepTransitionTriggerQueuePromotion, nil, nil)
			} else if err := s.stepHistoryRecorder.CreateStepTransition(ctx, sessionID, fromStepID, vacatedStep.ID, wfmodels.StepTransitionTriggerQueuePromotion, nil, nil); err != nil {
				s.logger.Warn("failed to record queue promotion transition", zap.String("task_id", candidate.ID), zap.Error(err))
			}
		}
		s.publishTaskMoved(ctx, candidate, fromWorkflowID, fromStepID, vacatedStep.ID, sessionID)
		return true
	}
}

func (s *workflowStore) feederStartIntentMustStayInPlace(ctx context.Context, task *models.Task) bool {
	if task == nil || !models.HasStartWhenUnblockedIntent(task) {
		return false
	}
	if s.workflowStepGetter == nil {
		s.logger.Warn("cannot inspect feeder entry before pulling dependency launch",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID))
		return true
	}
	step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil {
		s.logger.Warn("cannot inspect feeder entry before pulling dependency launch",
			zap.String("task_id", task.ID), zap.String("step_id", task.WorkflowStepID), zap.Error(err))
		return true
	}
	return step != nil && step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent)
}

func (s *workflowStore) promoteQueuedTaskAtomically(ctx context.Context, task *models.Task, fromStepID, destinationStepID string, limit int, requireDependenciesResolved bool) (bool, bool, error) {
	if requireDependenciesResolved && s.blockedPullCandidates != nil {
		if promoter, ok := s.repo.(workflowDependencyAwareQueuedTaskPromoter); ok {
			unlock := taskdependencies.AcquireMutationLock()
			defer unlock()
			claimed, err := promoter.PromoteQueuedTaskIfWorkflowStepHasCapacityAndDependenciesResolved(
				ctx, task, fromStepID, destinationStepID, limit)
			return true, claimed, err
		}
	}
	promoter, ok := s.repo.(workflowQueuedTaskPromoter)
	if !ok {
		return false, false, nil
	}
	claimed, err := promoter.PromoteQueuedTaskIfWorkflowStepHasCapacity(ctx, task, fromStepID, destinationStepID, limit)
	return true, claimed, err
}

func (s *workflowStore) promoteSameStepTask(ctx context.Context, candidate *models.Task, step *wfmodels.WorkflowStep, position int, skipped map[string]struct{}, pullRepo workflowPullRepository, limitedRepo workflowLimitedMoveRepository) bool {
	fromStepID := candidate.WorkflowStepID
	if candidate.Metadata == nil {
		candidate.Metadata = make(map[string]interface{})
	}
	candidate.WIPAdmitted = true
	candidate.QueuedForStepID = ""
	candidate.QueuedAt = nil
	candidate.Metadata[models.MetaKeyQueuePromotionPending] = map[string]interface{}{"from_step_id": fromStepID}
	candidate.Position = position
	candidate.UpdatedAt = time.Now().UTC()
	oldState, stateChanged, err := s.syncQueuedPromotionState(ctx, candidate, step)
	if err != nil {
		s.logger.Warn("skipping queued task: failed to prepare promotion state",
			zap.String("task_id", candidate.ID), zap.Error(err))
		skipped[candidate.ID] = struct{}{}
		return s.pullOneFeederTask(ctx, pullRepo, limitedRepo, step, position, skipped)
	}
	if supported, claimed, err := s.promoteQueuedTaskAtomically(ctx, candidate, fromStepID, step.ID, step.WIPLimit, step.WIPLimit > 0); supported {
		if err != nil {
			s.logger.Warn("failed to promote same-step queued task", zap.String("task_id", candidate.ID), zap.Error(err))
			return false
		}
		if !claimed {
			skipped[candidate.ID] = struct{}{}
			return s.pullOneFeederTask(ctx, pullRepo, limitedRepo, step, position, skipped)
		}
	} else if admissionRepo, ok := s.repo.(workflowMoveAdmissionRepository); ok {
		claimed, err := admissionRepo.UpdateTaskWithWorkflowStepAdmission(ctx, candidate, fromStepID, step.ID, step.WIPLimit)
		if err != nil {
			s.logger.Warn("failed to promote same-step queued task", zap.String("task_id", candidate.ID), zap.Error(err))
			skipped[candidate.ID] = struct{}{}
			return s.pullOneFeederTask(ctx, pullRepo, limitedRepo, step, position, skipped)
		}
		if !claimed {
			skipped[candidate.ID] = struct{}{}
			return s.pullOneFeederTask(ctx, pullRepo, limitedRepo, step, position, skipped)
		}
	} else if err := limitedRepo.UpdateTaskIfWorkflowStepHasCapacity(ctx, candidate, step.ID, candidate.ID, step.WIPLimit); err != nil {
		s.logger.Warn("failed to promote same-step queued task", zap.String("task_id", candidate.ID), zap.Error(err))
		skipped[candidate.ID] = struct{}{}
		return s.pullOneFeederTask(ctx, pullRepo, limitedRepo, step, position, skipped)
	}
	s.publishTaskUpdated(ctx, candidate)
	if stateChanged && s.publishStateChanged != nil {
		s.publishStateChanged(ctx, candidate, oldState)
	}
	if s.publishTaskPromoted != nil {
		s.publishTaskPromoted(ctx, candidate)
	}
	return true
}

func (s *workflowStore) syncQueuedPromotionState(ctx context.Context, task *models.Task, targetStep *wfmodels.WorkflowStep) (v1.TaskState, bool, error) {
	if targetStep == nil || s.workflowStepGetter == nil {
		return task.State, false, nil
	}
	next, err := s.workflowStepGetter.GetNextStepByPosition(ctx, targetStep.WorkflowID, targetStep.Position)
	if err != nil {
		return task.State, false, fmt.Errorf("load next step after %s: %w", targetStep.ID, err)
	}
	oldState := task.State
	// Queue promotion derives lifecycle state from the completing-step policy.
	if wfmodels.CompletesTaskOnEnter(targetStep, next) {
		if !models.IsTerminalTaskState(task.State) {
			task.State = v1.TaskStateCompleted
		}
		return oldState, oldState != task.State, nil
	}
	if task.State == v1.TaskStateCompleted {
		task.State = v1.TaskStateTODO
	}
	return oldState, oldState != task.State, nil
}

func (s *workflowStore) nextQueuedSameStepTask(ctx context.Context, stepID string, skipped map[string]struct{}) *models.Task {
	lister, ok := s.repo.(workflowStepTaskLister)
	if !ok {
		return nil
	}
	candidates, err := lister.ListTasksByWorkflowStep(ctx, stepID)
	if err != nil {
		return nil
	}
	var best *models.Task
	for _, candidate := range candidates {
		if candidate == nil || candidate.WIPAdmitted || candidate.QueuedForStepID != stepID {
			continue
		}
		if queuedMoveExitPending(candidate) {
			continue
		}
		if _, seen := skipped[candidate.ID]; seen {
			continue
		}
		if best == nil || queuedTaskBefore(candidate, best) {
			best = candidate
		}
	}
	return best
}

// queuedTaskBefore is the WIP promotion comparator
// (REQ-TASKS-KANBAN-TASK-REORDERING-001.1, .36): position, priority rank,
// queued_at (coalesced to created_at when absent), created_at, id. Delegates
// to models.StepOrderLess, the single source of truth this comparator's
// byte-identical task/service copy and the reorder repository also use.
func queuedTaskBefore(left, right *models.Task) bool {
	return models.StepOrderLess(left, right)
}

func (s *workflowStore) feederCandidateBlocked(ctx context.Context, taskID string) bool {
	session, err := s.repo.GetActiveTaskSessionByTaskID(ctx, taskID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return false
		}
		s.logger.Warn("skipping feeder task after active session lookup failed",
			zap.String("task_id", taskID), zap.Error(err))
		return true
	}
	if session == nil {
		return false
	}
	return session.State == models.TaskSessionStateStarting ||
		session.State == models.TaskSessionStateRunning
}

func skippedTaskIDs(skipped map[string]struct{}) []string {
	ids := make([]string, 0, len(skipped))
	for id := range skipped {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *workflowStore) PersistData(ctx context.Context, sessionID string, data map[string]any) error {
	// Read existing workflow_data to merge new keys into it.
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("load session for data persist: %w", err)
	}
	existing, _ := session.Metadata["workflow_data"].(map[string]interface{})
	if existing == nil {
		existing = make(map[string]interface{})
	}
	for k, v := range data {
		existing[k] = v
	}
	// Use SetSessionMetadataKey (json_set) to atomically set workflow_data
	// without clobbering other metadata keys (plan_mode, prepare_result).
	if err := s.repo.SetSessionMetadataKey(ctx, sessionID, "workflow_data", existing); err != nil {
		return fmt.Errorf("persist workflow data: %w", err)
	}
	return nil
}

func (s *workflowStore) IsOperationApplied(_ context.Context, operationID string) (bool, error) {
	return s.ledger.isApplied(operationID), nil
}

func (s *workflowStore) MarkOperationApplied(_ context.Context, operationID string) error {
	s.ledger.markApplied(operationID)
	return nil
}

// Verify interface compliance at compile time.
var _ engine.TransitionStore = (*workflowStore)(nil)
