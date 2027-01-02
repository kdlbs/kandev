package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/ctxmutex"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/taskdependencies"
	orchmodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/task/archivecascade"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const (
	archiveCleanupCancellationRetryInterval = 100 * time.Millisecond
	taskUnarchiveCleanupWaitTimeout         = 20 * time.Second
)

// ErrTaskNotArchived identifies an unarchive request for an active task.
var ErrTaskNotArchived = errors.New("task is not archived")

// ErrArchiveCleanupStillRunning identifies an archive cleanup that outlived
// the bounded unarchive wait.
var ErrArchiveCleanupStillRunning = errors.New("archive cleanup is still running")

type workspaceEnvironmentRepository interface {
	taskEnvironmentOwnerTransferer
	GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error)
	GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error)
}

type workspaceScopedTaskReparenter interface {
	ReparentDirectChildrenInWorkspaceReturningIDs(
		ctx context.Context,
		oldParentID, newParentID, workspaceID string,
		childIDs []string,
	) ([]string, error)
}

type expectedWorkspaceTaskReparenter interface {
	ReparentDirectChildrenInWorkspaceReturningIDsWithExpectedRoot(
		ctx context.Context,
		rootID, newParentID, expectedWorkspaceID string,
		childIDs []string,
	) ([]string, error)
}

type structuralChildLister interface {
	ListStructuralChildrenLimited(ctx context.Context, parentID string, limit int) ([]*models.Task, error)
}
type taskDependencySnapshotter interface {
	ListTaskBlockers(context.Context, string) ([]*orchmodels.TaskBlocker, error)
	ListTasksBlockedBy(context.Context, string) ([]string, error)
}
type taskNoCascadeChildCompensationRestorer interface {
	RestoreNoCascadeChildIfUnchanged(context.Context, *models.Task, *models.Task, bool) error
}

type noCascadeChildState struct {
	snapshot            *models.Task
	expected            *models.Task
	workspaceNormalized bool
	parentReparented    bool
}

type taskDependencySnapshot struct {
	taskID   string
	outgoing []*orchmodels.TaskBlocker
	incoming []string
}
type autoArchiveTaskRepository interface {
	ArchiveTaskIfAutoArchiveEligible(
		ctx context.Context, id string, expectedUpdatedAt time.Time, cascadeID string,
	) (bool, error)
}

type workspaceEnvironmentOwnershipTransfer struct {
	groupID             string
	environmentID       string
	oldOwnerTaskID      string
	newOwnerTaskID      string
	resultingGeneration int64
}

func (s *HandoffService) lockArchiveCascade(ctx context.Context, rootID string) (func(), error) {
	stored, _ := s.archiveCascadeLock.LoadOrStore(rootID, &ctxmutex.Mutex{})
	lock := stored.(*ctxmutex.Mutex)
	if err := lock.LockContext(ctx); err != nil {
		return nil, err
	}
	return lock.Unlock, nil
}

// publishUpdatedTask re-reads the task row and forwards it to the event
// publisher. Used by ArchiveTaskTree after stamping archived_at so the
// WS payload reflects the new column value (the frontend keys off
// archived_at to remove a card from the kanban).
func (s *HandoffService) publishUpdatedTask(ctx context.Context, taskID string) error {
	if s.eventPublisher == nil {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("reload task %s for lifecycle event: %w", taskID, err)
	}
	if task == nil {
		return fmt.Errorf("task %s disappeared before lifecycle event", taskID)
	}
	s.eventPublisher.PublishTaskUpdated(ctx, task)
	return nil
}

// evaluateWorkspaceGroupCleanup runs the cleanup-pending state machine
// for a workspace group after a member release. User-owned groups
// (owned_by_kandev=false / cleanup policy never_delete) are a safety
// no-op. Kandev-owned groups whose last active member just left are
// transitioned to cleanup_pending and then to cleaned (or
// cleanup_failed) by dispatching to the configured WorkspaceCleaner.
//
// Disk operations are gated by THREE separate conditions:
//  1. group.OwnedByKandev=true (set only by MarkWorkspaceMaterialized)
//  2. group.CleanupPolicy=delete_when_last_member_archived_or_deleted
//  3. The cleaner's per-kind managed-root guard
//
// All three must hold before any file is touched.
func (s *HandoffService) evaluateWorkspaceGroupCleanup(ctx context.Context, groupID string) error {
	if s.wsGroups == nil {
		return nil
	}
	g, err := s.wsGroups.GetWorkspaceGroup(ctx, groupID)
	if err != nil || g == nil {
		return err
	}
	if !g.OwnedByKandev || g.CleanupPolicy != orchmodels.WorkspaceCleanupPolicyDeleteWhenLastMemberArchivedOrDel {
		// User-owned or never-delete groups: stop. Cleanup_status is
		// left untouched so unarchive sees the prior state.
		return nil
	}
	members, err := s.wsGroups.ListActiveWorkspaceGroupMembers(ctx, groupID)
	if err != nil {
		return err
	}
	if len(members) > 0 {
		return nil
	}
	// Cleanup must refuse to delete a shared workspace while any member
	// session still has an executor row that may be writing to it.
	// Confirm every member session is stopped before deleting its files.
	hasActive, err := s.hasActiveExecutionsForGroup(ctx, groupID)
	if err != nil {
		return err
	}
	if hasActive {
		// Leave the group in cleanup_pending with a clear reason so
		// the operator (and a follow-up evaluation after the executor
		// stops) can find it.
		return s.wsGroups.UpdateWorkspaceGroupCleanupStatus(ctx, groupID,
			orchmodels.WorkspaceCleanupStatusPending,
			"active executor still bound to group's member session", nil)
	}
	// Claim this ownership generation before invoking the cleaner. A stale
	// evaluator or a concurrent membership admission cannot pass this write.
	claimed, err := claimWorkspaceGroupCleanup(ctx, s.wsGroups, g)
	if err != nil {
		return err
	}
	if !claimed {
		return nil
	}
	if s.cleaner == nil {
		// No cleaner wired — leave the group in cleanup_pending so the
		// operator can see it awaiting a cleaner upgrade. This matches
		// pre-wiring behaviour.
		return nil
	}
	if err := s.runWorkspaceGroupCleanup(ctx, g); err != nil {
		_ = completeWorkspaceGroupCleanup(ctx, s.wsGroups, g,
			orchmodels.WorkspaceCleanupStatusFailed, err.Error(), nil)
		return err
	}
	now := time.Now().UTC()
	return completeWorkspaceGroupCleanup(ctx, s.wsGroups, g,
		orchmodels.WorkspaceCleanupStatusCleaned, "", &now)
}

// hasActiveExecutionsForGroup walks every task that ever belonged to
// the group (active + released) and checks whether any session row fails to
// confirm runtime termination. Returns true on the first hit so cleanup can
// short-circuit. Missing session evidence is an error, never proof of inactivity.
func (s *HandoffService) hasActiveExecutionsForGroup(ctx context.Context, groupID string) (bool, error) {
	if s.wsGroups == nil {
		return false, errors.New("workspace group repository unavailable for workspace cleanup")
	}
	all, err := s.wsGroups.ListWorkspaceGroupMembers(ctx, groupID)
	if err != nil {
		return false, err
	}
	if len(all) == 0 {
		return false, nil
	}
	if s.sessions == nil {
		return false, errors.New("session reader unavailable for workspace cleanup")
	}
	for _, m := range all {
		sessions, err := s.sessions.ListTaskSessions(ctx, m.TaskID)
		if err != nil {
			return false, err
		}
		for _, sess := range sessions {
			running, err := s.sessions.HasActiveExecutorRunningRow(ctx, sess.ID)
			if err != nil {
				return false, err
			}
			if running {
				return true, nil
			}
		}
	}
	return false, nil
}

// CascadeOutcome summarises an ArchiveTaskTree / DeleteTaskTree run.
// Returned to callers (HTTP/MCP handlers) so they can render the right
// audit log + UI activity entries.
type CascadeOutcome struct {
	CascadeID        string
	ArchivedTaskIDs  []string // tasks whose archived_at was set by THIS cascade
	SkippedTaskIDs   []string // descendants already archived → left untouched
	ReleasedGroupIDs []string // workspace groups whose membership was released
}

// CascadePostCommitError reports housekeeping failure after the lifecycle
// mutation has committed. Callers can acknowledge the durable task outcome
// while retaining the error for observability and retry handling.
type CascadePostCommitError struct {
	Err error
}

func (e *CascadePostCommitError) Error() string {
	return e.Err.Error()
}

func (e *CascadePostCommitError) Unwrap() error {
	return e.Err
}

func cascadePostCommitError(out *CascadeOutcome, err error) error {
	if err == nil || out == nil || len(out.ArchivedTaskIDs) == 0 {
		return err
	}
	return &CascadePostCommitError{Err: err}
}

// ArchiveTaskTree archives rootID and every non-archived descendant under
// a single cascade ID. Already-archived descendants are skipped so the
// later UnarchiveTaskTree restores exactly what this cascade owned.
//
// When cascade=false, only rootID is archived; descendants are left
// alone (used when subtasks might still be in progress).
//
// Steps (in order):
//  1. Collect the descendant set (BFS over parent_id).
//  2. Transfer a shared environment off a departing owner when another
//     active group member will remain, then snapshot cleanup handles.
//  3. Cancel active sessions / runs for every task in the set before
//     touching the task row, so the agent isn't writing to a workspace
//     we're about to release / clean.
//  4. CAS-archive each task with the cascade ID.
//  5. Release workspace-group membership for the tasks this cascade
//     archived, stamping the cascade ID on the released row.
//  6. Evaluate cleanup once per affected group.
func (s *HandoffService) ArchiveTaskTree(ctx context.Context, rootID string, cascade bool) (*CascadeOutcome, error) {
	return s.archiveTaskTree(ctx, rootID, cascade, nil, nil, nil, false)
}

// ArchiveAgentProjectTree archives a project coordinator and its workers as a
// single retryable lifecycle operation.
func (s *HandoffService) ArchiveAgentProjectTree(ctx context.Context, projectID, rootID string) (*CascadeOutcome, error) {
	if err := s.authorizeAgentProjectRoot(ctx, projectID, rootID); err != nil {
		return nil, err
	}
	return s.archiveTaskTree(ctx, rootID, true, nil, nil, nil, true)
}

func (s *HandoffService) authorizeAgentProjectRoot(ctx context.Context, projectID, taskID string) error {
	if projectID == "" || taskID == "" || s.agentProjectActionCheck == nil {
		return ErrAgentProjectTaskForbidden
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil || task.AgentProjectID != projectID || task.ParentID != "" {
		return ErrAgentProjectTaskForbidden
	}
	return s.agentProjectActionCheck(ctx, projectID, taskID)
}

// ArchiveTaskCurrentGuard fences an archive to the task placement observed by
// the caller. A move or edit after that observation loses the conditional
// archive instead of archiving the task in a new workflow.
type ArchiveTaskCurrentGuard struct {
	TaskID      string
	WorkspaceID string
	WorkflowID  string
	UpdatedAt   time.Time

	// Project worker leaf guards extend the same guarded archive path with
	// empty-workflow, project, parent, accepted-handoff, generation and
	// cleanup-epoch fencing.
	ProjectWorker bool
	ProjectID     string
	ParentID      string
	ReportID      string
	Generation    int64
	CleanupEpoch  int64
}

// ProjectWorkerArchiveGuard is the public identity of one accepted project
// worker handoff eligible for guarded automatic archive.
type ProjectWorkerArchiveGuard struct {
	TaskID       string
	WorkspaceID  string
	ProjectID    string
	ParentID     string
	ReportID     string
	Generation   int64
	CleanupEpoch int64
}

// ArchiveAgentProjectWorkerLeaf archives one accepted project worker leaf
// through the shared cascade internals with an atomic project-aware stamp.
func (s *HandoffService) ArchiveAgentProjectWorkerLeaf(
	ctx context.Context,
	guard ProjectWorkerArchiveGuard,
	preflight func(context.Context) error,
) (*CascadeOutcome, error) {
	if guard.TaskID == "" || guard.WorkspaceID == "" || guard.ProjectID == "" ||
		guard.ParentID == "" || guard.ReportID == "" || guard.Generation <= 0 || guard.CleanupEpoch < 0 {
		return nil, errors.New("project worker archive guard is incomplete")
	}
	if preflight == nil {
		return nil, errors.New("project worker archive preflight is required")
	}
	synchronous, ok := s.runCanceller.(SynchronousRunCanceller)
	if !ok {
		return nil, errors.New("synchronous project worker runtime cancellation is unavailable")
	}
	extended := &ArchiveTaskCurrentGuard{
		TaskID: guard.TaskID, WorkspaceID: guard.WorkspaceID,
		ProjectWorker: true, ProjectID: guard.ProjectID, ParentID: guard.ParentID,
		ReportID: guard.ReportID, Generation: guard.Generation, CleanupEpoch: guard.CleanupEpoch,
	}
	return s.archiveTaskTreeWithAdmission(ctx, guard.TaskID, false, nil, nil, extended, false, func(admissionCtx context.Context) error {
		if err := synchronous.CancelTaskExecutionSynchronously(
			admissionCtx, guard.TaskID, models.SessionArchiveTreeCancelReason, false,
		); err != nil {
			return fmt.Errorf("stop project worker before archive: %w", err)
		}
		return preflight(admissionCtx)
	})
}

// ArchiveTaskTreeIfCurrent archives a tree only when its root still matches
// the supplied workspace, workflow and revision at the archive write.
func (s *HandoffService) ArchiveTaskTreeIfCurrent(
	ctx context.Context,
	rootID string,
	cascade bool,
	guard ArchiveTaskCurrentGuard,
) (*CascadeOutcome, error) {
	if guard.TaskID != rootID || guard.WorkspaceID == "" || guard.WorkflowID == "" || guard.UpdatedAt.IsZero() {
		return nil, repoerrors.ErrTaskVersionConflict
	}
	return s.archiveTaskTree(ctx, rootID, cascade, nil, nil, &guard, false)
}

// ArchiveTaskTreeForExternalManagement admits each resolved target at its
// current workspace and fences each final archive write to that workspace.
func (s *HandoffService) ArchiveTaskTreeForExternalManagement(
	ctx context.Context,
	rootID string,
	cascade bool,
	authorize ExternalTaskLifecycleAuthorizer,
) (*CascadeOutcome, error) {
	if authorize == nil {
		return nil, ErrExternalTaskLifecycleAdmissionRequired
	}
	return s.archiveTaskTree(ctx, rootID, cascade, nil, authorize, nil, false)
}

// ArchiveAutoTask archives a candidate only if the task row and its current
// workflow step still satisfy the auto-archive policy.
func (s *HandoffService) ArchiveAutoTask(ctx context.Context, candidate *models.Task) (*CascadeOutcome, error) {
	if candidate == nil {
		return nil, errors.New("auto-archive candidate is required")
	}
	return s.archiveTaskTree(ctx, candidate.ID, false, candidate, nil, nil, false)
}

func (s *HandoffService) acquireArchiveRoot(ctx context.Context, rootID string, guard *ArchiveTaskCurrentGuard, projectLifecycle bool) (func(), error) {
	if err := s.validateArchiveRootRequest(ctx, rootID); err != nil {
		return nil, err
	}
	unlock, err := s.lockArchiveCascade(ctx, rootID)
	if err != nil {
		return nil, err
	}
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		unlock()
		return nil, err
	}
	if root == nil {
		unlock()
		return nil, taskrepo.ErrTaskNotFound
	}
	if err := validateArchiveRootLifecycle(root, guard, projectLifecycle); err != nil {
		unlock()
		return nil, err
	}
	return unlock, nil
}

func (s *HandoffService) validateArchiveRootRequest(ctx context.Context, rootID string) error {
	if err := s.authorizeTask(ctx, rootID); err != nil {
		return err
	}
	if rootID == "" {
		return errors.New("rootID is required")
	}
	if s.tasks == nil {
		return errors.New("task repo not configured")
	}
	return nil
}

func validateArchiveRootLifecycle(root *models.Task, guard *ArchiveTaskCurrentGuard, projectLifecycle bool) error {
	if root.AgentProjectID != "" && root.ParentID == "" && !projectLifecycle {
		return ErrAgentProjectCoordinatorActionRequired
	}
	if guard == nil {
		return nil
	}
	if guard.ProjectWorker {
		return validateProjectWorkerRoot(root, guard)
	}
	if root.ArchivedAt != nil || root.WorkspaceID != guard.WorkspaceID ||
		root.WorkflowID != guard.WorkflowID || !root.UpdatedAt.Equal(guard.UpdatedAt) {
		return repoerrors.ErrTaskVersionConflict
	}
	return nil
}

func (s *HandoffService) archiveTaskTree(
	ctx context.Context,
	rootID string,
	cascade bool,
	autoArchiveCandidate *models.Task,
	authorize ExternalTaskLifecycleAuthorizer,
	guard *ArchiveTaskCurrentGuard,
	projectLifecycle bool,
) (*CascadeOutcome, error) {
	return s.archiveTaskTreeWithAdmission(
		ctx, rootID, cascade, autoArchiveCandidate, authorize, guard, projectLifecycle, nil,
	)
}

func (s *HandoffService) archiveTaskTreeWithAdmission(
	ctx context.Context,
	rootID string,
	cascade bool,
	autoArchiveCandidate *models.Task,
	authorize ExternalTaskLifecycleAuthorizer,
	guard *ArchiveTaskCurrentGuard,
	projectLifecycle bool,
	admit func(context.Context) error,
) (*CascadeOutcome, error) {
	archiveDeadline := archivecascade.ArchiveDeadline(ctx)
	archiveCtx, cancelArchive := context.WithDeadline(ctx, archiveDeadline)
	defer cancelArchive()
	unlockCascade, err := s.acquireArchiveRoot(archiveCtx, rootID, guard, projectLifecycle)
	if err != nil {
		return nil, err
	}
	defer unlockCascade()
	if admit != nil {
		if err := admit(archiveCtx); err != nil {
			return nil, err
		}
	}
	cascadeID, all, err := s.resolveArchiveCascade(archiveCtx, rootID, cascade)
	if err != nil {
		return nil, err
	}
	expectedWorkspaces, err := s.authorizeExternalLifecycleTargets(archiveCtx, all, authorize)
	if err != nil {
		return nil, err
	}
	out := &CascadeOutcome{CascadeID: cascadeID}
	// Archive cleanup must not tear down a shared workspace while an active
	// group member remains. Transfer ownership before taking the cleanup
	// snapshot, using the same ownership handoff as delete cascades.
	transferCompensationCtx, cancelTransferCompensation := archivecascade.ContinuationContextUntil(ctx, archiveDeadline)
	defer cancelTransferCompensation()
	ownershipTransfers, cleanupOps, err := s.prepareArchiveMutations(
		archiveCtx, transferCompensationCtx, archiveDeadline, all, cascadeID, cascade && guard == nil)
	if err != nil {
		return out, err
	}
	postArchiveCtx, cancelArchiveContinuation := archivecascade.ContinuationContextUntil(ctx, archiveDeadline)
	defer cancelArchiveContinuation()

	// Capture active session repositories before cancellation and archive
	// mutation. Snapshot failures are best effort, matching the legacy path.
	s.captureArchiveSnapshots(postArchiveCtx, all)
	if guard == nil {
		s.cancelArchiveRunsForCandidate(postArchiveCtx, all, autoArchiveCandidate)
	}
	vacatedStepIDs := make(map[string]struct{})
	defer func() {
		s.pullTasksForVacatedSteps(postArchiveCtx, archiveDeadline, vacatedStepIDs)
	}()
	cleanupErrors, mutationErr := s.applyArchiveTaskMutations(
		postArchiveCtx, archiveDeadline, all, cascadeID, autoArchiveCandidate,
		cleanupOps, out, vacatedStepIDs, expectedWorkspaces, guard,
	)
	if mutationErr != nil {
		if guard != nil && len(out.ArchivedTaskIDs) == 0 {
			return out, s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(transferCompensationCtx, ownershipTransfers, mutationErr)
		}
		if guard != nil {
			return out, cascadePostCommitError(out, mutationErr)
		}
		return out, mutationErr
	}
	cleanupErrors, finishErr := s.finishArchiveTaskTree(
		postArchiveCtx, transferCompensationCtx, archiveDeadline,
		rootID, cascade, cascadeID, ownershipTransfers,
		autoArchiveCandidate, out, cleanupErrors,
	)
	if finishErr != nil {
		return out, finishErr
	}
	return out, cascadePostCommitError(out, errors.Join(cleanupErrors...))
}

// Guarded cascades commit the root first. Its cascade ID provides retry
// provenance without a metadata write that would change the guarded version.
func (s *HandoffService) prepareArchiveMutations(
	ctx, compensationCtx context.Context, deadline time.Time, ids []string, cascadeID string, needsMarker bool,
) ([]workspaceEnvironmentOwnershipTransfer, map[string]string, error) {
	transfers, err := s.transferSharedWorkspaceEnvironmentOwnership(ctx, compensationCtx, ids, true)
	if err != nil {
		return nil, nil, err
	}
	ops, err := s.prepareCascadeResourceCleanupWithCompensation(
		ctx, compensationCtx, deadline, ids, cascadeID, models.TaskResourceCleanupTriggerCascadeArchive, false)
	if err == nil && needsMarker {
		rootID := ids[0]
		s.rememberPartialArchiveCascade(rootID, cascadeID)
		if err = s.persistPartialArchiveCascadeMarker(ctx, rootID, cascadeID); err != nil {
			s.forgetPartialArchiveCascade(rootID)
			err = errors.Join(err, s.cancelCascadeResourceCleanupRange(compensationCtx, ids, ops))
		}
	}
	if err != nil {
		return nil, nil, s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(compensationCtx, transfers, err)
	}
	return transfers, ops, nil
}

func (s *HandoffService) finishArchiveTaskTree(
	postArchiveCtx, transferCompensationCtx context.Context,
	archiveDeadline time.Time,
	rootID string,
	cascade bool,
	cascadeID string,
	ownershipTransfers []workspaceEnvironmentOwnershipTransfer,
	autoArchiveCandidate *models.Task,
	out *CascadeOutcome,
	cleanupErrors []error,
) ([]error, error) {
	if cascade {
		if err := s.clearPartialArchiveCascadeMarker(postArchiveCtx, rootID); err != nil {
			cleanupErrors = append(cleanupErrors, err)
		}
		s.forgetPartialArchiveCascade(rootID)
	}
	cleanupErrors = append(cleanupErrors, s.rollbackAutoArchiveCASLoss(
		transferCompensationCtx, ownershipTransfers, autoArchiveCandidate, out,
		cleanupErrors,
	))
	groupIDs, membershipErrors, membershipErr := s.releaseAndEvaluateMemberships(
		postArchiveCtx, out.ArchivedTaskIDs,
		orchmodels.WorkspaceReleaseReasonArchived, cascadeID,
	)
	out.ReleasedGroupIDs = groupIDs
	cleanupErrors = append(cleanupErrors, membershipErrors...)
	if membershipErr != nil {
		return cleanupErrors, cascadePostCommitError(
			out, errors.Join(membershipErr, errors.Join(cleanupErrors...)),
		)
	}
	return cleanupErrors, nil
}

func (s *HandoffService) applyArchiveTaskMutations(
	ctx context.Context,
	archiveDeadline time.Time,
	all []string,
	cascadeID string,
	autoArchiveCandidate *models.Task,
	cleanupOps map[string]string,
	out *CascadeOutcome,
	vacatedStepIDs map[string]struct{},
	expectedWorkspaces map[string]string,
	guard *ArchiveTaskCurrentGuard,
) ([]error, error) {
	// The loop walks backwards. Fence the root before changing descendants,
	// then keep the usual deepest-first order for the remaining tasks.
	if guard != nil && len(all) > 1 {
		all = slices.Concat(all[1:], all[:1])
	}
	var cleanupErrors []error
	for i := len(all) - 1; i >= 0; i-- {
		vacatedStepID, ok, err := s.archiveTaskWithVacatedStep(
			ctx, all[i], cascadeID, autoArchiveCandidate, expectedWorkspaces, guard,
		)
		if err != nil {
			cancelErr := s.cancelCascadeResourceCleanupRange(ctx, all[:i+1], cleanupOps)
			return nil, errors.Join(fmt.Errorf("archive %s: %w", all[i], err), cancelErr)
		}
		if ok {
			out.ArchivedTaskIDs = append(out.ArchivedTaskIDs, all[i])
			recordVacatedStep(vacatedStepIDs, vacatedStepID)
			if autoArchiveCandidate != nil || guard != nil && !guard.ProjectWorker {
				s.cancelActiveRuns(ctx, []string{all[i]}, models.SessionArchiveTreeCancelReason)
			}
			cleanupErrors = appendTaskCleanupError(
				cleanupErrors,
				s.finalizeActiveSessions(ctx, archiveDeadline, all[i], models.SessionArchiveTreeCancelReason),
			)
			if err := s.publishUpdatedTask(ctx, all[i]); err != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("publish archived task %s: %w", all[i], err))
			}
			s.markOrphanedInheritParentChildren(ctx, &models.Task{ID: all[i]})
			if operationID := cleanupOps[all[i]]; operationID != "" {
				if err := s.startCascadeResourceCleanup(ctx, operationID); err != nil {
					cleanupErrors = append(cleanupErrors, fmt.Errorf("start cleanup %s: %w", operationID, err))
				}
			} else if s.resourceCleaner != nil {
				s.resourceCleaner.CleanupTaskResources(ctx, all[i], false)
			}
		} else {
			if err := s.cancelSkippedCascadeResourceCleanup(ctx, all[i], cascadeID, cleanupOps[all[i]]); err != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("cancel cleanup %s: %w", cleanupOps[all[i]], err))
			}
			out.SkippedTaskIDs = append(out.SkippedTaskIDs, all[i])
		}
	}

	return cleanupErrors, nil
}

func (s *HandoffService) cancelSkippedCascadeResourceCleanup(
	ctx context.Context,
	taskID, cascadeID, operationID string,
) error {
	if operationID == "" {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return err
	}
	if task != nil && task.ArchivedByCascadeID == cascadeID {
		return nil
	}
	return s.cancelCascadeResourceCleanup(ctx, operationID)
}

func appendTaskCleanupError(cleanupErrors []error, err error) []error {
	if err == nil {
		return cleanupErrors
	}
	return append(cleanupErrors, err)
}
func (s *HandoffService) captureArchiveSnapshots(ctx context.Context, taskIDs []string) {
	if s.gitArchiveCapture == nil || s.sessions == nil {
		return
	}
	reader, ok := s.sessions.(activeTaskSessionReader)
	if !ok {
		return
	}
	for _, taskID := range taskIDs {
		activeSessions, err := reader.ListActiveTaskSessionsByTaskID(ctx, taskID)
		if err != nil {
			s.logf().Warn("failed to list active sessions for archive snapshot",
				zap.String("task_id", taskID), zap.Error(err))
			continue
		}
		for _, session := range activeSessions {
			if session == nil || session.ID == "" {
				continue
			}
			snapshotCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := s.gitArchiveCapture.CaptureArchiveSnapshot(snapshotCtx, session.ID)
			cancel()
			if err != nil {
				s.logf().Warn("failed to capture git archive snapshot",
					zap.String("task_id", taskID),
					zap.String("session_id", session.ID),
					zap.Error(err))
			}
		}
	}
}

func (s *HandoffService) releaseAndEvaluateMemberships(
	ctx context.Context,
	taskIDs []string,
	reason, cascadeID string,
) ([]string, []error, error) {
	groupIDs, releaseErr := s.releaseMembershipsForCascade(ctx, taskIDs, reason, cascadeID)
	cleanupErrors := s.evaluateWorkspaceGroups(ctx, groupIDs)
	return groupIDs, cleanupErrors, releaseErr
}

func (s *HandoffService) evaluateWorkspaceGroups(ctx context.Context, groupIDs []string) []error {
	var cleanupErrors []error
	for _, gid := range groupIDs {
		if err := s.evaluateWorkspaceGroupCleanup(ctx, gid); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("evaluate workspace group cleanup %s: %w", gid, err))
		}
	}
	return cleanupErrors
}

// DeleteTaskTree is the inverse-of-archive operation: it walks rootID's
// descendants, cancels active runs, releases workspace-group
// memberships with reason=deleted, and removes every task row. Unlike
// archive, delete is permanent — there is no Undelete cascade.
//
// When cascade=false, only rootID is deleted; its direct children are
// reparented to root (parent_id="") before the row is removed so the
// orphaned subtasks stay queryable instead of holding a dangling
// pointer.
//
// Group memberships are released with reason=deleted so the cleanup
// evaluation runs the same path archive does (last active member gone
// → cleanup_pending → optionally cleaned). Tasks the user manually
// archived but not deleted before this cascade are still removed
// because deletion is unconditional; the cascade ID is stamped only
// for symmetry with archive.
func (s *HandoffService) DeleteTaskTree(ctx context.Context, rootID string, cascade bool) (*CascadeOutcome, error) {
	return s.DeleteTaskTreeWithOptions(ctx, rootID, cascade, DeleteTaskOptions{})
}

// DeleteAgentProjectTree deletes a coordinator and every worker after the
// project service has checked capacity and worktree consent.
func (s *HandoffService) DeleteAgentProjectTree(ctx context.Context, projectID, rootID string, options DeleteTaskOptions) (*CascadeOutcome, error) {
	if err := s.authorizeAgentProjectRoot(ctx, projectID, rootID); err != nil {
		return nil, err
	}
	return s.deleteTaskTreeWithReasonAndOptions(ctx, rootID, true, "", options, nil, true)
}

// DeleteTaskTreeWithReason preserves the machine-readable reason on the
// task.deleted event while using the same cascade lifecycle.
func (s *HandoffService) DeleteTaskTreeWithReason(
	ctx context.Context, rootID string, cascade bool, reason string,
) (*CascadeOutcome, error) {
	return s.deleteTaskTreeWithReasonAndOptions(ctx, rootID, cascade, reason, DeleteTaskOptions{}, nil, false)
}

// DeleteTaskTreeWithOptions deletes a task tree after all owned worktrees have
// passed the dirty-worktree admission check. Consent is persisted in each
// cleanup snapshot before any task row is mutated.
func (s *HandoffService) DeleteTaskTreeWithOptions(
	ctx context.Context, rootID string, cascade bool, options DeleteTaskOptions,
) (*CascadeOutcome, error) {
	return s.deleteTaskTreeWithReasonAndOptions(ctx, rootID, cascade, "", options, nil, false)
}

// DeleteTaskTreeWithOptionsForExternalManagement admits every row the delete
// or non-cascade reparent can affect before preparing cleanup and fences each
// destructive task-row write to its admitted workspace.
func (s *HandoffService) DeleteTaskTreeWithOptionsForExternalManagement(
	ctx context.Context,
	rootID string,
	cascade bool,
	options DeleteTaskOptions,
	authorize ExternalTaskLifecycleAuthorizer,
) (*CascadeOutcome, error) {
	if authorize == nil {
		return nil, ErrExternalTaskLifecycleAdmissionRequired
	}
	return s.deleteTaskTreeWithReasonAndOptions(ctx, rootID, cascade, "", options, authorize, false)
}

func (s *HandoffService) deleteTaskTreeWithReasonAndOptions(
	ctx context.Context, rootID string, cascade bool, reason string, options DeleteTaskOptions,
	authorize ExternalTaskLifecycleAuthorizer,
	projectLifecycle bool,
) (*CascadeOutcome, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	deleteDeadline := archivecascade.ArchiveDeadline(ctx)
	deleteCtx, cancelDelete := context.WithDeadline(ctx, deleteDeadline)
	defer cancelDelete()
	if err := s.authorizeTask(deleteCtx, rootID); err != nil {
		return nil, err
	}
	if rootID == "" {
		return nil, errors.New("rootID is required")
	}
	if s.tasks == nil {
		return nil, errors.New("task repo not configured")
	}
	unlockCascade, err := s.lockArchiveCascade(deleteCtx, rootID)
	if err != nil {
		return nil, err
	}
	defer unlockCascade()
	root, err := s.tasks.GetTask(deleteCtx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, taskrepo.ErrTaskNotFound
	}
	if root.AgentProjectID != "" && root.ParentID == "" && !projectLifecycle {
		return nil, ErrAgentProjectCoordinatorActionRequired
	}
	cascadeID := uuid.New().String()
	out := &CascadeOutcome{CascadeID: cascadeID}
	all, err := s.resolveDeleteSet(deleteCtx, rootID, cascade)
	if err != nil {
		return nil, err
	}
	targetIDs, err := s.externalDeleteTargetIDs(deleteCtx, rootID, all, cascade, authorize)
	if err != nil {
		return nil, err
	}
	expectedWorkspaces, err := s.authorizeExternalLifecycleTargets(deleteCtx, targetIDs, authorize)
	if err != nil {
		return nil, err
	}
	if err := s.refuseOfficeAgentChatDeletion(deleteCtx, all); err != nil {
		return nil, err
	}
	if err := s.validateDeleteCascadeAdmission(deleteCtx, all, options); err != nil {
		return nil, err
	}
	if authorize != nil {
		if err := s.revalidateExternalDeleteTargets(
			deleteCtx, rootID, cascade, targetIDs, expectedWorkspaces, authorize,
		); err != nil {
			return nil, err
		}
	}

	transferCompensationCtx, cancelTransferCompensation :=
		archivecascade.ContinuationContextUntil(ctx, deleteDeadline)
	defer cancelTransferCompensation()
	ownershipTransfers, cleanupOps, err := s.prepareDeleteCascade(
		deleteCtx, transferCompensationCtx, deleteDeadline, all, cascadeID,
		options,
	)
	if err != nil {
		return out, err
	}
	deleteCompensationCtx, cancelDeleteCompensation := archivecascade.ContinuationContextUntil(ctx, deleteDeadline)
	defer cancelDeleteCompensation()
	postDeleteCtx := deleteCompensationCtx
	if err := s.cancelDeleteRuns(postDeleteCtx, all, options); err != nil {
		cancelErr := s.cancelDeletePreparedCleanups(deleteCompensationCtx, all, cleanupOps)
		rollbackErr := s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(deleteCompensationCtx, ownershipTransfers, nil)
		return out, errors.Join(err, cancelErr, rollbackErr)
	}
	var noCascadeChanges []*noCascadeChildState
	if !cascade {
		noCascadeChanges, err = s.reparentNoCascadeChildren(postDeleteCtx, rootID, expectedWorkspaces)
		if err != nil {
			cancelErr := s.cancelCascadeResourceCleanupRange(deleteCompensationCtx, all, cleanupOps)
			// The rollback helper returns err itself (joined with any rollback
			// failure), so it replaces err rather than being joined to it.
			err = s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(
				deleteCompensationCtx, ownershipTransfers, err)
			return out, errors.Join(err, cancelErr)
		}
	}
	// Release memberships BEFORE deleting the task rows so the
	// membership cleanup evaluation sees the group's full audit
	// history. Once tasks(id) cascade-deletes member rows we can no
	// longer log who left.
	groupIDs, err := s.releaseMembershipsForCascade(postDeleteCtx, all, orchmodels.WorkspaceReleaseReasonDeleted, cascadeID)
	if err != nil {
		cancelErr := s.cancelCascadeResourceCleanupRange(deleteCompensationCtx, all, cleanupOps)
		err = s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(
			deleteCompensationCtx, ownershipTransfers, err)
		restoreErr := s.restoreReleasedMemberships(deleteCompensationCtx, all, cascadeID, nil)
		childRestoreErr := s.restoreNoCascadeChildren(deleteCompensationCtx, noCascadeChanges)
		return out, errors.Join(err, cancelErr, restoreErr, childRestoreErr)
	}
	out.ReleasedGroupIDs = groupIDs

	// Delete deepest first; failures abort the cascade and surface so the
	// caller can retry. We do NOT roll back partial deletions —
	// delete is destructive by design and re-running is idempotent.

	vacatedStepIDs := make(map[string]struct{})
	defer func() {
		s.pullTasksForVacatedSteps(postDeleteCtx, deleteDeadline, vacatedStepIDs)
	}()
	cleanupErrors, err := s.deleteTaskTreeRows(
		postDeleteCtx, deleteCompensationCtx, deleteDeadline, all, cleanupOps,
		out, ownershipTransfers, vacatedStepIDs, reason, expectedWorkspaces,
	)
	if err != nil {
		return out, errors.Join(err, s.compensateDeleteFailure(
			deleteCompensationCtx, all, cascadeID, out.ArchivedTaskIDs, noCascadeChanges,
		))
	}

	cleanupErrors = append(cleanupErrors, s.evaluateWorkspaceGroups(postDeleteCtx, groupIDs)...)
	return out, cascadePostCommitError(out, errors.Join(cleanupErrors...))
}

func (s *HandoffService) refuseOfficeAgentChatDeletion(ctx context.Context, taskIDs []string) error {
	tasks, err := s.tasks.GetTasksByIDs(ctx, taskIDs)
	if err != nil {
		return err
	}
	for _, task := range tasks {
		if task != nil && task.Origin == models.TaskOriginOfficeAgentChat {
			return ErrForbidden
		}
	}
	return nil
}

func (s *HandoffService) prepareDeleteCascade(
	deleteCtx, compensationCtx context.Context,
	deadline time.Time,
	taskIDs []string,
	cascadeID string,
	options DeleteTaskOptions,
) ([]workspaceEnvironmentOwnershipTransfer, map[string]string, error) {
	ownershipTransfers, err := s.transferSharedWorkspaceEnvironmentOwnership(
		deleteCtx, compensationCtx, taskIDs, false,
	)
	if err != nil {
		return nil, nil, err
	}
	cleanupOps, err := s.prepareCascadeResourceCleanupWithCompensation(
		deleteCtx, compensationCtx, deadline, taskIDs, cascadeID,
		models.TaskResourceCleanupTriggerCascadeDelete, options.DiscardWorktreeChanges, options,
	)
	if err != nil {
		return nil, nil, s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(
			compensationCtx, ownershipTransfers, err,
		)
	}
	return ownershipTransfers, cleanupOps, nil
}

func (s *HandoffService) restoreReleasedMemberships(
	ctx context.Context,
	taskIDs []string,
	cascadeID string,
	deletedTaskIDs []string,

) error {
	if s.wsGroups == nil || cascadeID == "" {
		return nil
	}
	deleted := make(map[string]struct{}, len(deletedTaskIDs))
	for _, taskID := range deletedTaskIDs {
		deleted[taskID] = struct{}{}
	}
	var errs []error
	for _, taskID := range taskIDs {
		if _, ok := deleted[taskID]; ok {
			continue
		}
		if err := s.wsGroups.RestoreWorkspaceGroupMemberByCascade(ctx, taskID, cascadeID); err != nil {
			errs = append(errs, fmt.Errorf("restore membership for task %s: %w", taskID, err))
		}
	}
	return errors.Join(errs...)
}
func (s *HandoffService) compensateDeleteFailure(
	ctx context.Context,
	taskIDs []string,
	cascadeID string,
	deletedTaskIDs []string,
	noCascadeChanges []*noCascadeChildState,
) error {
	restoreErr := s.restoreReleasedMemberships(ctx, taskIDs, cascadeID, deletedTaskIDs)
	if len(deletedTaskIDs) == 0 {
		restoreErr = errors.Join(restoreErr, s.restoreNoCascadeChildren(ctx, noCascadeChanges))
	}
	return restoreErr
}

func (s *HandoffService) deleteTaskTreeRows(
	postDeleteCtx, deleteCompensationCtx context.Context,
	deleteDeadline time.Time,
	all []string,
	cleanupOps map[string]string,
	out *CascadeOutcome,
	ownershipTransfers []workspaceEnvironmentOwnershipTransfer,
	vacatedStepIDs map[string]struct{},
	reason string,
	expectedWorkspaces map[string]string,
) ([]error, error) {
	var cleanupErrors []error
	for i := len(all) - 1; i >= 0; i-- {
		// Snapshot the task row BEFORE deletion so the published event
		// carries workflow_id / workspace_id. A reload failure is fatal:
		// deleting without the snapshot would silently lose the lifecycle event.
		var snapshot *models.Task
		if s.eventPublisher != nil || expectedWorkspaces != nil {
			var snapshotErr error
			snapshot, snapshotErr = s.tasks.GetTask(postDeleteCtx, all[i])
			if snapshotErr != nil || snapshot == nil || requireExternalLifecycleWorkspace(expectedWorkspaces, snapshot) != nil {
				cancelErr := s.cancelCascadeResourceCleanupRange(deleteCompensationCtx, all[:i+1], cleanupOps)
				if len(out.ArchivedTaskIDs) == 0 {
					snapshotErr = s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(
						deleteCompensationCtx, ownershipTransfers,
						errors.Join(snapshotErr, errors.New("task snapshot is missing before delete")),
					)
				}
				return nil, errors.Join(snapshotErr, cancelErr)
			}
		}
		// Remove dependency edges before the task row so a transient cleanup
		// failure cannot leave edges pointing at a deleted task. Keep the
		// process-wide mutation boundary through deletion and compensation.
		dependencyUnlock := taskdependencies.AcquireMutationLock()
		dependencySnapshot, err := s.deleteTaskDependencyEdgesLocked(postDeleteCtx, all[i])
		if err != nil {
			restoreErr := s.restoreTaskDependencyEdgesLocked(deleteCompensationCtx, dependencySnapshot)
			dependencyUnlock()
			cancelErr := s.cancelCascadeResourceCleanupRange(deleteCompensationCtx, all[:i+1], cleanupOps)
			deleteErr := fmt.Errorf("clean up task dependencies %s: %w", all[i], err)
			if len(out.ArchivedTaskIDs) == 0 {
				deleteErr = s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(deleteCompensationCtx, ownershipTransfers, deleteErr)
			}
			return nil, errors.Join(deleteErr, restoreErr, cancelErr)
		}
		// Tear down runtime resources BEFORE the DB delete so the env / worktree
		// rows are still queryable for the gather step. The actual destroy work
		// runs async after this returns. Delete cascade removes the env row.
		vacatedStepID, err := s.deleteTaskWithVacatedStep(
			postDeleteCtx, all[i], expectedWorkspaces[all[i]],
		)
		if err != nil {
			restoreErr := s.restoreTaskDependencyEdgesLocked(deleteCompensationCtx, dependencySnapshot)
			dependencyUnlock()
			cancelErr := s.cancelCascadeResourceCleanupRange(deleteCompensationCtx, all[:i+1], cleanupOps)
			deleteErr := fmt.Errorf("delete %s: %w", all[i], err)
			if len(out.ArchivedTaskIDs) == 0 {
				deleteErr = s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(deleteCompensationCtx, ownershipTransfers, deleteErr)
			}
			return nil, errors.Join(deleteErr, restoreErr, cancelErr)
		}
		dependencyUnlock()
		s.publishDeletedTaskDependencies(postDeleteCtx, dependencySnapshot)
		recordVacatedStep(vacatedStepIDs, vacatedStepID)
		out.ArchivedTaskIDs = append(out.ArchivedTaskIDs, all[i])
		cleanupErrors = appendTaskCleanupError(
			cleanupErrors,
			s.finalizeActiveSessions(postDeleteCtx, deleteDeadline, all[i], "task tree deleted"),
		)
		if operationID := cleanupOps[all[i]]; operationID != "" {
			if err := s.startCascadeResourceCleanup(postDeleteCtx, operationID); err != nil {
				cleanupErrors = append(cleanupErrors, fmt.Errorf("start cleanup %s: %w", operationID, err))
			}
		} else if s.resourceCleaner != nil {
			s.resourceCleaner.CleanupTaskResources(postDeleteCtx, all[i], true)
		}
		if s.eventPublisher != nil && snapshot != nil {
			s.publishDeletedTaskEvent(postDeleteCtx, snapshot, reason)
		}
	}
	return cleanupErrors, nil
}

func (s *HandoffService) publishDeletedTaskEvent(
	ctx context.Context,
	task *models.Task,
	reason string,
) {
	if reason != "" {
		if publisher, ok := s.eventPublisher.(TaskDeletedEventPublisherWithExtra); ok {
			publisher.PublishTaskDeletedWithExtra(ctx, task, map[string]interface{}{"reason": reason})
			return
		}
	}
	s.eventPublisher.PublishTaskDeleted(ctx, task)
}
func (s *HandoffService) publishDeletedTaskDependencies(
	ctx context.Context,
	snapshot *taskDependencySnapshot,
) {
	if snapshot == nil {
		return
	}
	publisher, ok := s.eventPublisher.(dependencyChangePublisher)
	if !ok {
		return
	}
	affected := append([]string{}, snapshot.incoming...)
	for _, blocker := range snapshot.outgoing {
		if blocker != nil {
			affected = append(affected, blocker.BlockerTaskID)
		}
	}
	// Deleting this task changes both surviving dependents' blocked
	// projections and surviving predecessors' dependent projections.
	publisher.PublishDependencyChange(ctx, affected...)
}
func (s *HandoffService) archiveTaskWithVacatedStep(
	ctx context.Context,
	taskID string,
	cascadeID string,
	autoArchiveCandidate *models.Task,
	expectedWorkspaces map[string]string,
	guard *ArchiveTaskCurrentGuard,
) (string, bool, error) {
	if guard != nil && guard.TaskID == taskID && guard.ProjectWorker {
		repo, ok := s.tasks.(interface {
			ArchiveAgentProjectWorkerIfCurrent(context.Context, string, string, string, string, string, string, int64, int64) (bool, error)
		})
		if !ok {
			return "", false, errors.New("task repo cannot fence project worker archive identity")
		}
		changed, err := repo.ArchiveAgentProjectWorkerIfCurrent(
			ctx, taskID, cascadeID, guard.WorkspaceID, guard.ProjectID, guard.ParentID,
			guard.ReportID, guard.Generation, guard.CleanupEpoch,
		)
		if err == nil && !changed {
			err = repoerrors.ErrTaskVersionConflict
		}
		return "", changed, err
	}
	if guard != nil && guard.TaskID == taskID {
		repo, ok := s.tasks.(versionedWorkspaceCascadeArchiveTaskRepository)
		if !ok {
			return "", false, errors.New("task repo cannot fence workflow archive identity")
		}
		step, changed, err := repo.ArchiveTaskIfActiveWithVacatedStepInWorkspaceAndVersion(
			ctx, taskID, cascadeID, guard.WorkspaceID, guard.WorkflowID, guard.UpdatedAt,
		)
		if err == nil && !changed {
			err = repoerrors.ErrTaskVersionConflict
		}
		return step, changed, err
	}
	if autoArchiveCandidate != nil {
		repo, ok := s.tasks.(autoArchiveTaskRepository)
		if !ok {
			return "", false, errors.New("task repo cannot validate auto-archive eligibility atomically")
		}
		changed, err := repo.ArchiveTaskIfAutoArchiveEligible(
			ctx, taskID, autoArchiveCandidate.UpdatedAt, cascadeID,
		)
		if !changed || err != nil {
			return "", changed, err
		}
		return autoArchiveCandidate.WorkflowStepID, true, nil
	}
	if expectedWorkspaceID := expectedWorkspaces[taskID]; expectedWorkspaceID != "" {
		repo, ok := s.tasks.(workspaceCascadeArchiveTaskRepository)
		if !ok {
			return "", false, errors.New("task repo cannot fence external archive workspace")
		}
		return repo.ArchiveTaskIfActiveWithVacatedStepInWorkspace(
			ctx, taskID, cascadeID, expectedWorkspaceID,
		)
	}
	repo, ok := s.tasks.(cascadeArchiveTaskRepository)
	if !ok {
		return "", false, errors.New("task repo cannot capture archive vacancy atomically")
	}
	return repo.ArchiveTaskIfActiveWithVacatedStep(ctx, taskID, cascadeID)
}

func (s *HandoffService) deleteTaskDependencyEdgesLocked(
	ctx context.Context,
	taskID string,
) (*taskDependencySnapshot, error) {
	if s.blockers == nil {
		return nil, nil
	}
	cleaner, ok := s.blockers.(taskDependencyCleaner)
	if !ok {
		return nil, errors.New("blocker repository cannot delete task dependency edges")
	}
	var snapshot *taskDependencySnapshot
	if snapshotter, ok := s.blockers.(taskDependencySnapshotter); ok {
		outgoing, err := snapshotter.ListTaskBlockers(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("snapshot outgoing task dependencies: %w", err)
		}
		incoming, err := snapshotter.ListTasksBlockedBy(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("snapshot incoming task dependencies: %w", err)
		}
		snapshot = &taskDependencySnapshot{taskID: taskID, outgoing: outgoing, incoming: incoming}
	}
	if err := cleaner.DeleteTaskBlockersForTask(ctx, taskID); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func (s *HandoffService) restoreTaskDependencyEdgesLocked(
	ctx context.Context,
	snapshot *taskDependencySnapshot,
) error {
	if snapshot == nil || s.blockers == nil {
		return nil
	}
	var errs []error
	for _, blocker := range snapshot.outgoing {
		if blocker == nil {
			continue
		}
		if err := s.blockers.CreateTaskBlocker(ctx, blocker); err != nil {
			errs = append(errs, err)
		}
	}
	for _, dependentID := range snapshot.incoming {
		if err := s.blockers.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
			TaskID: dependentID, BlockerTaskID: snapshot.taskID,
		}); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *HandoffService) deleteTaskWithVacatedStep(
	ctx context.Context,
	taskID string,
	expectedWorkspaceID string,
) (string, error) {
	if expectedWorkspaceID != "" {
		repo, ok := s.tasks.(workspaceCascadeDeleteTaskRepository)
		if !ok {
			return "", errors.New("task repo cannot fence external delete workspace")
		}
		return repo.DeleteTaskWithVacatedStepInWorkspace(ctx, taskID, expectedWorkspaceID)
	}
	repo, ok := s.tasks.(cascadeDeleteTaskRepository)
	if !ok {
		return "", errors.New("task repo cannot capture delete vacancy atomically")
	}
	return repo.DeleteTaskWithVacatedStep(ctx, taskID)
}

func recordVacatedStep(stepIDs map[string]struct{}, stepID string) {
	if stepID == "" {
		return
	}
	stepIDs[stepID] = struct{}{}
}

func (s *HandoffService) pullTasksForVacatedSteps(
	ctx context.Context,
	deadline time.Time,
	stepIDs map[string]struct{},
) {
	if s.vacancyReconciler == nil || len(stepIDs) == 0 {
		return
	}
	orderedStepIDs := make([]string, 0, len(stepIDs))
	for stepID := range stepIDs {
		orderedStepIDs = append(orderedStepIDs, stepID)
	}
	sort.Strings(orderedStepIDs)
	pullCtx, cancel := archivecascade.ContinuationContextUntil(ctx, deadline)
	defer cancel()
	for _, stepID := range orderedStepIDs {
		s.vacancyReconciler.ReconcileVacatedStep(pullCtx, stepID)
	}
}

// transferSharedWorkspaceEnvironmentOwnership moves a materialized environment
// off a task about to leave its workspace group when another active member will
// remain. Lifecycle cleanup is scoped by task owner, so leaving the environment
// attached to the departing member could destroy shared workspace state before
// group cleanup gets a chance to enforce its last-member rule.
func (s *HandoffService) transferSharedWorkspaceEnvironmentOwnership(
	ctx context.Context,
	compensationCtx context.Context,
	taskIDs []string,
	tolerateAbsentEnvironment bool,
) ([]workspaceEnvironmentOwnershipTransfer, error) {
	if s.wsGroups == nil || len(taskIDs) == 0 {
		return nil, nil
	}
	departing := make(map[string]struct{}, len(taskIDs))
	for _, taskID := range taskIDs {
		departing[taskID] = struct{}{}
	}
	seenGroups := make(map[string]struct{})
	transfers := make([]workspaceEnvironmentOwnershipTransfer, 0)
	for _, taskID := range taskIDs {
		group, err := s.wsGroups.GetWorkspaceGroupForTask(ctx, taskID)
		if err != nil {
			cause := fmt.Errorf("lookup workspace group for task %s: %w", taskID, err)
			return nil, s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(compensationCtx, transfers, cause)
		}
		if group == nil || group.MaterializedEnvironmentID == "" {
			continue
		}
		if _, seen := seenGroups[group.ID]; seen {
			continue
		}
		seenGroups[group.ID] = struct{}{}
		transfer, err := s.transferWorkspaceGroupEnvironmentOwnership(ctx, group, departing, tolerateAbsentEnvironment)
		if err != nil {
			return nil, s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(compensationCtx, transfers, err)
		}
		if transfer != nil {
			transfers = append(transfers, *transfer)
		}
	}
	return transfers, nil
}

func (s *HandoffService) transferWorkspaceGroupEnvironmentOwnership(
	ctx context.Context,
	group *orchmodels.WorkspaceGroup,
	departing map[string]struct{},
	tolerateAbsentEnvironment bool,
) (*workspaceEnvironmentOwnershipTransfer, error) {
	for taskID := range departing {
		task, taskErr := s.tasks.GetTask(ctx, taskID)
		if taskErr != nil {
			return nil, fmt.Errorf("load task %s for workspace group %s: %w", taskID, group.ID, taskErr)
		}
		if task == nil {
			return nil, fmt.Errorf("task %s for workspace group %s not found", taskID, group.ID)
		}
		if group.WorkspaceID != "" && task.WorkspaceID != group.WorkspaceID {
			return nil, fmt.Errorf("workspace group %s belongs to workspace %s, task %s belongs to workspace %s",
				group.ID, group.WorkspaceID, taskID, task.WorkspaceID)
		}
	}
	mu := s.workspaceGroupLock.lockFor(group.ID)
	mu.Lock()
	defer mu.Unlock()
	environments, ok := s.tasks.(workspaceEnvironmentRepository)
	if !ok {
		return nil, fmt.Errorf("preserve workspace group %s: task environment repository unavailable", group.ID)
	}
	env, err := environments.GetTaskEnvironment(ctx, group.MaterializedEnvironmentID)
	// A positively absent environment carries no ownership, so there is nothing
	// to transfer and an archive caller may proceed. Absence must come from the
	// typed sentinel or a nil row returned with a nil error: any other failure
	// is an uncertain signal and stays fatal, so ownership is never abandoned on
	// a transient error. Skipping the transfer is not evidence that the group's
	// physical resources are gone and never authorizes teardown, so a caller
	// about to delete does not get this tolerance.
	if errors.Is(err, taskrepo.ErrTaskEnvironmentNotFound) {
		if tolerateAbsentEnvironment {
			return nil, nil
		}
		return nil, fmt.Errorf("load materialized environment %s for workspace group %s: %w",
			group.MaterializedEnvironmentID, group.ID, err)
	}
	if err != nil {
		return nil, fmt.Errorf("load materialized environment %s for workspace group %s: %w",
			group.MaterializedEnvironmentID, group.ID, err)
	}
	if env == nil {
		if tolerateAbsentEnvironment {
			return nil, nil
		}
		return nil, fmt.Errorf("materialized environment %s for workspace group %s not found",
			group.MaterializedEnvironmentID, group.ID)
	}
	if _, leaving := departing[env.TaskID]; !leaving {
		return nil, nil
	}
	members, err := s.wsGroups.ListActiveWorkspaceGroupMembers(ctx, group.ID)
	if err != nil {
		return nil, fmt.Errorf("list active workspace group members for %s: %w", group.ID, err)
	}
	candidates := survivingWorkspaceMemberIDs(group.OwnerTaskID, members, departing)
	if len(candidates) == 0 {
		// Every active member is departing, so last-member cleanup owns the
		// environment teardown and no ownership transfer is needed.
		return nil, nil
	}
	newOwner, err := availableWorkspaceEnvironmentOwner(ctx, environments, env.ID, candidates)
	if err != nil {
		return nil, fmt.Errorf("select workspace environment owner for group %s: %w", group.ID, err)
	}
	if newOwner == "" {
		return nil, fmt.Errorf("preserve workspace group %s: no surviving member can own environment %s", group.ID, env.ID)
	}
	if err := environments.TransferTaskEnvironmentOwnership(
		ctx, env.ID, env.TaskID, env.OwnershipGeneration, newOwner,
	); err != nil {
		return nil, fmt.Errorf("transfer workspace environment %s to task %s: %w", env.ID, newOwner, err)
	}
	s.logf().Info("transferred shared workspace environment before task lifecycle cleanup",
		zap.String("group_id", group.ID),
		zap.String("environment_id", env.ID),
		zap.String("old_owner_task_id", env.TaskID),
		zap.String("new_owner_task_id", newOwner))
	return &workspaceEnvironmentOwnershipTransfer{
		groupID:             group.ID,
		environmentID:       env.ID,
		oldOwnerTaskID:      env.TaskID,
		newOwnerTaskID:      newOwner,
		resultingGeneration: env.OwnershipGeneration + 1,
	}, nil
}

func (s *HandoffService) rollbackWorkspaceEnvironmentOwnershipAfterFailure(
	ctx context.Context,
	transfers []workspaceEnvironmentOwnershipTransfer,
	cause error,
) error {

	rollbackErr := s.rollbackWorkspaceEnvironmentOwnershipTransfers(ctx, transfers)
	if rollbackErr == nil {
		return cause
	}
	return errors.Join(cause, fmt.Errorf("rollback shared workspace environment ownership: %w", rollbackErr))
}
func (s *HandoffService) rollbackAutoArchiveCASLoss(
	ctx context.Context,
	transfers []workspaceEnvironmentOwnershipTransfer,
	candidate *models.Task,
	out *CascadeOutcome,
	cleanupErrors []error,
) error {
	if candidate == nil || out == nil || len(out.ArchivedTaskIDs) > 0 {
		return nil
	}
	return s.rollbackWorkspaceEnvironmentOwnershipAfterFailure(
		ctx, transfers, errors.Join(cleanupErrors...),
	)
}

func (s *HandoffService) rollbackWorkspaceEnvironmentOwnershipTransfers(
	ctx context.Context,
	transfers []workspaceEnvironmentOwnershipTransfer,
) error {
	if len(transfers) == 0 {
		return nil
	}
	environments, ok := s.tasks.(workspaceEnvironmentRepository)
	if !ok {
		return errors.New("task environment repository unavailable")
	}
	var errs []error
	for i := len(transfers) - 1; i >= 0; i-- {
		transfer := transfers[i]
		mu := s.workspaceGroupLock.lockFor(transfer.groupID)
		mu.Lock()
		env, err := environments.GetTaskEnvironment(ctx, transfer.environmentID)
		if err == nil {
			switch {
			case env == nil:
				err = errors.New("environment not found")
			case env.TaskID == transfer.oldOwnerTaskID:
				// A concurrent retry already restored this transfer.
			case env.TaskID != transfer.newOwnerTaskID:
				err = fmt.Errorf("owner changed from rollback target %s to %s", transfer.newOwnerTaskID, env.TaskID)
			case env.OwnershipGeneration != transfer.resultingGeneration:
				err = fmt.Errorf("ownership generation changed from rollback target %d to %d", transfer.resultingGeneration, env.OwnershipGeneration)
			default:
				err = environments.TransferTaskEnvironmentOwnership(
					ctx, transfer.environmentID, transfer.newOwnerTaskID, transfer.resultingGeneration, transfer.oldOwnerTaskID,
				)
			}
		}
		mu.Unlock()
		if err != nil {
			errs = append(errs, fmt.Errorf("environment %s: %w", transfer.environmentID, err))
			continue
		}
		s.logf().Info("restored shared workspace environment ownership after aborted task lifecycle mutation",
			zap.String("group_id", transfer.groupID),
			zap.String("environment_id", transfer.environmentID),
			zap.String("owner_task_id", transfer.oldOwnerTaskID))
	}
	return errors.Join(errs...)
}

func survivingWorkspaceMemberIDs(
	ownerTaskID string,
	members []orchmodels.WorkspaceGroupMember,
	departing map[string]struct{},
) []string {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		if member.TaskID == "" {
			continue
		}
		if _, leaving := departing[member.TaskID]; leaving {
			continue
		}
		ids = append(ids, member.TaskID)
	}
	sort.Strings(ids)
	for i, taskID := range ids {
		if taskID == ownerTaskID {
			ids[0], ids[i] = ids[i], ids[0]
			break
		}
	}
	return ids
}

func availableWorkspaceEnvironmentOwner(
	ctx context.Context,
	environments workspaceEnvironmentRepository,
	environmentID string,
	candidates []string,
) (string, error) {
	for _, taskID := range candidates {
		owned, err := environments.GetTaskEnvironmentByTaskID(ctx, taskID)
		if err != nil {
			return "", err
		}
		if owned == nil || owned.ID == environmentID {
			return taskID, nil
		}
	}
	return "", nil
}

func (s *HandoffService) prepareCascadeResourceCleanupWithCompensation(
	ctx, compensationCtx context.Context,
	deadline time.Time,
	taskIDs []string,
	cascadeID string,
	trigger models.TaskResourceCleanupTrigger,
	discardWorktreeChanges bool,
	deleteOptions ...DeleteTaskOptions,
) (map[string]string, error) {
	options := DeleteTaskOptions{DiscardWorktreeChanges: discardWorktreeChanges}
	if len(deleteOptions) > 0 {
		options = deleteOptions[0]
	}
	if options.retainsWorkspace() {
		if _, ok := s.resourceCleaner.(taskResourceRetentionCoordinator); !ok {
			return nil, errors.New("durable workspace retention unavailable")
		}
	}
	coordinator, ok := s.resourceCleaner.(taskResourceCleanupCoordinator)
	if !ok {
		return nil, nil
	}
	operations := make(map[string]string, len(taskIDs))
	for _, taskID := range taskIDs {
		operationID := string(trigger) + ":" + cascadeID + ":" + taskID
		operations[taskID] = operationID
		deleteEnvironmentRow := trigger == models.TaskResourceCleanupTriggerCascadeDelete
		var err error
		if retaining, ok := s.resourceCleaner.(taskResourceRetentionCoordinator); ok && (options.retainsWorkspace() || options.AllowUnverifiedWorkspaceChanges) {
			err = retaining.PrepareTaskResourceCleanupWithDeleteOptions(ctx, taskID, trigger, operationID, deleteEnvironmentRow, options)
		} else if withOptions, supportsOptions := s.resourceCleaner.(taskResourceCleanupCoordinatorWithOptions); supportsOptions {
			err = withOptions.PrepareTaskResourceCleanupWithOptions(
				ctx, taskID, trigger, operationID, deleteEnvironmentRow, discardWorktreeChanges,
			)
		} else {
			err = coordinator.PrepareTaskResourceCleanup(ctx, taskID, trigger, operationID, deleteEnvironmentRow)
		}
		if err != nil {
			cancelCtx, cancel := archivecascade.ContinuationContextUntil(compensationCtx, deadline)
			cancelErr := s.cancelCascadeResourceCleanupRange(cancelCtx, taskIDs, operations)
			cancel()
			return nil, errors.Join(fmt.Errorf("prepare cleanup %s: %w", taskID, err), cancelErr)
		}
	}
	return operations, nil
}
func (s *HandoffService) cancelCascadeResourceCleanupRange(
	ctx context.Context,
	taskIDs []string,
	operations map[string]string,
) error {
	var errs []error
	for _, taskID := range taskIDs {
		if err := s.cancelCascadeResourceCleanup(ctx, operations[taskID]); err != nil {
			errs = append(errs, fmt.Errorf("cancel cleanup %s: %w", operations[taskID], err))
		}
	}
	return errors.Join(errs...)
}

type taskResourceCleanupDeadlineCanceller interface {
	CancelPreparedTaskResourceCleanupWithinDeadline(context.Context, string) error
}

func (s *HandoffService) cancelDeletePreparedCleanups(ctx context.Context, taskIDs []string, operations map[string]string) error {
	coordinator, ok := s.resourceCleaner.(taskResourceCleanupDeadlineCanceller)
	if !ok {
		return s.cancelCascadeResourceCleanupRange(ctx, taskIDs, operations)
	}
	var errs []error
	for _, taskID := range taskIDs {
		if operationID := operations[taskID]; operationID != "" {
			if err := coordinator.CancelPreparedTaskResourceCleanupWithinDeadline(ctx, operationID); err != nil {
				errs = append(errs, fmt.Errorf("cancel delete cleanup %s: %w", operationID, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (s *HandoffService) startCascadeResourceCleanup(ctx context.Context, operationID string) error {
	coordinator, ok := s.resourceCleaner.(taskResourceCleanupCoordinator)
	if !ok || operationID == "" {
		return nil
	}
	if err := coordinator.StartPreparedTaskResourceCleanup(ctx, operationID); err != nil {
		s.logf().Error("start cascade resource cleanup", zap.String("operation_id", operationID), zap.Error(err))
		return err
	}
	return nil
}

func (s *HandoffService) cancelCascadeResourceCleanup(ctx context.Context, operationID string) error {
	coordinator, ok := s.resourceCleaner.(taskResourceCleanupCoordinator)
	if !ok || operationID == "" {
		return nil
	}
	if err := coordinator.CancelPreparedTaskResourceCleanup(ctx, operationID); err != nil {
		s.logf().Error("cancel cascade resource cleanup", zap.String("operation_id", operationID), zap.Error(err))
		return err
	}
	return nil
}

// cancelActiveRuns invokes the configured RunCanceller for every task in the
// cascade set. Session rows are finalized after the matching archive/delete
// mutation commits, because finalizing them here could leave a task active in
// the database when the caller's lifecycle mutation is cancelled.
func (s *HandoffService) cancelActiveRuns(ctx context.Context, taskIDs []string, reason string) {
	for _, id := range taskIDs {
		if err := s.cancelTaskRun(ctx, id, reason); err != nil {
			s.logf().Warn("cascade: cancel task execution failed",
				zap.String("task_id", id), zap.Error(err))
		}
	}
}

func (s *HandoffService) cancelTaskRun(ctx context.Context, taskID, reason string) error {
	if s.runCanceller == nil {
		return nil
	}
	if synchronous, ok := s.runCanceller.(SynchronousRunCanceller); ok {
		return synchronous.CancelTaskExecutionSynchronously(ctx, taskID, reason, false)
	}
	return s.runCanceller.CancelTaskExecution(ctx, taskID, reason, false)
}

func (s *HandoffService) cancelDeleteRuns(ctx context.Context, taskIDs []string, options DeleteTaskOptions) error {
	if options.retainsWorkspace() || options.AllowUnverifiedWorkspaceChanges {
		s.cancelActiveRuns(ctx, taskIDs, "task tree deleted")
		return nil
	}
	for _, taskID := range taskIDs {
		if err := s.cancelTaskRun(ctx, taskID, "task tree deleted"); err != nil {
			return fmt.Errorf("stop task %s before deletion: %w", taskID, err)
		}
	}
	return nil
}

func (s *HandoffService) cancelArchiveRunsForCandidate(
	ctx context.Context,
	taskIDs []string,
	candidate *models.Task,
) {
	if candidate != nil {
		return
	}
	s.cancelActiveRuns(ctx, taskIDs, models.SessionArchiveTreeCancelReason)
}

func (s *HandoffService) finalizeActiveSessions(
	ctx context.Context,
	deadline time.Time,
	taskID, reason string,
) error {
	canceller, ok := s.sessions.(activeTaskSessionCanceller)
	if !ok {
		return nil
	}
	finalizeCtx, cancel := archivecascade.ContinuationContextUntil(ctx, deadline)
	defer cancel()
	cancelled, err := canceller.CancelActiveTaskSessionsByTaskID(finalizeCtx, taskID, reason)
	if err != nil {
		wrapped := fmt.Errorf("finalize active task sessions %s: %w", taskID, err)
		s.logf().Warn("cascade: finalize active task sessions failed",
			zap.String("task_id", taskID), zap.Error(err))
		return wrapped
	}
	if len(cancelled) == 0 {
		return nil
	}
	if publisher, ok := s.eventPublisher.(taskSessionCancellationPublisher); ok {
		publisher.PublishTaskSessionsCancelled(finalizeCtx, taskID, cancelled, reason)
	}
	// Bulk writer: every returned row is released unconditionally rather than
	// branched on state, since RETURNING reports post-update CANCELLED for all
	// of them (AC-51e). Releasing an id that held no reservation is a defined
	// no-op.
	if s.sessionCeilingReleaser != nil {
		for _, session := range cancelled {
			if session == nil || session.ID == "" {
				continue
			}
			s.sessionCeilingReleaser.ReleaseCeilingReservation(session.ID)
		}
	}
	return nil
}

// UnarchiveTaskTree restores only members archived by the root's cascade.
// Manual archives and members of earlier cascades remain archived.
// The cascade ID scope prevents resurrection of unrelated archive rows.
func (s *HandoffService) UnarchiveTaskTree(ctx context.Context, rootID string) (*CascadeOutcome, error) {
	return s.unarchiveTaskTree(ctx, rootID, nil, false)
}

// UnarchiveAgentProjectTree restores a project archive through its project
// lifecycle boundary.
func (s *HandoffService) UnarchiveAgentProjectTree(ctx context.Context, projectID, rootID string) (*CascadeOutcome, error) {
	if err := s.authorizeAgentProjectRoot(ctx, projectID, rootID); err != nil {
		return nil, err
	}
	return s.unarchiveTaskTree(ctx, rootID, nil, true)
}

// UnarchiveTaskTreeForExternalManagement admits the root and every archived
// cascade member before cleanup cancellation, then fences each restore write.
func (s *HandoffService) UnarchiveTaskTreeForExternalManagement(
	ctx context.Context,
	rootID string,
	authorize ExternalTaskLifecycleAuthorizer,
) (*CascadeOutcome, error) {
	if authorize == nil {
		return nil, ErrExternalTaskLifecycleAdmissionRequired
	}
	return s.unarchiveTaskTree(ctx, rootID, authorize, false)
}

func (s *HandoffService) unarchiveTaskTree(
	ctx context.Context,
	rootID string,
	authorize ExternalTaskLifecycleAuthorizer,
	projectLifecycle bool,
) (*CascadeOutcome, error) {
	operationDeadline := archivecascade.ArchiveDeadline(ctx)
	operationCtx, cancelOperation := archivecascade.ContinuationContextUntil(ctx, operationDeadline)
	defer cancelOperation()
	preRestoreDeadline := operationDeadline
	if !projectLifecycle {
		waitTimeout := s.unarchiveCleanupWaitTimeout
		if waitTimeout <= 0 {
			waitTimeout = taskUnarchiveCleanupWaitTimeout
		}
		waitDeadline := time.Now().Add(waitTimeout)
		if waitDeadline.Before(preRestoreDeadline) {
			preRestoreDeadline = waitDeadline
		}
	}
	preRestoreCtx, cancelPreRestore := context.WithDeadline(operationCtx, preRestoreDeadline)
	defer cancelPreRestore()
	if err := s.authorizeTask(preRestoreCtx, rootID); err != nil {
		return nil, err
	}
	if rootID == "" {
		return nil, errors.New("rootID is required")
	}
	unlockCascade, err := s.lockArchiveCascade(preRestoreCtx, rootID)
	if err != nil {
		return nil, err
	}
	defer unlockCascade()
	root, err := s.tasks.GetTask(preRestoreCtx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("task %s not found", rootID)
	}
	if root.AgentProjectID != "" && root.ParentID == "" && !projectLifecycle {
		return nil, ErrAgentProjectCoordinatorActionRequired
	}
	if root.ArchivedAt == nil {
		return nil, ErrTaskNotArchived
	}
	if root.ArchivedByCascadeID == "" {
		expectedWorkspaces, err := s.authorizeExternalLifecycleTargets(
			preRestoreCtx, []string{rootID}, authorize,
		)
		if err != nil {
			return nil, err
		}
		return s.unarchiveManualRoot(preRestoreCtx, operationCtx, root, expectedWorkspaces[rootID])
	}
	return s.unarchiveCascadeTree(
		preRestoreCtx, operationCtx, rootID, root.ArchivedByCascadeID, authorize, projectLifecycle,
	)
}

func (s *HandoffService) unarchiveCascadeTree(
	preRestoreCtx context.Context,
	operationCtx context.Context,
	rootID, cascadeID string,
	authorize ExternalTaskLifecycleAuthorizer,
	projectLifecycle bool,
) (*CascadeOutcome, error) {
	out := &CascadeOutcome{CascadeID: cascadeID}
	all, err := s.collectArchivedTreeByCascade(preRestoreCtx, rootID, cascadeID)
	if err != nil {
		return nil, err
	}
	expectedWorkspaces, err := s.authorizeExternalLifecycleTargets(preRestoreCtx, all, authorize)
	if err != nil {
		return nil, err
	}
	cancelledCleanupOperations, err := s.cancelCascadeArchiveCleanup(preRestoreCtx, operationCtx, all, cascadeID)
	if err != nil {
		return out, err
	}
	restoreCancelledCleanup := func() error {
		return s.restoreCancelledCleanupOperations(operationCtx, cancelledCleanupOperations)
	}
	out, restorationErrors, mutationErr := s.restoreCascadeArchivedTasks(
		operationCtx, all, cascadeID, expectedWorkspaces, restoreCancelledCleanup,
	)
	groupRestoreCtx, cancelGroupRestore := cascadeRestoreGroupContext(
		operationCtx, operationCtx, mutationErr,
	)
	defer cancelGroupRestore()
	groupIDs, membershipRestoreFailed, membershipErrors := s.restoreCascadeWorkspaceMemberships(
		groupRestoreCtx, out.ArchivedTaskIDs, cascadeID,
	)
	restorationErrors = append(restorationErrors, membershipErrors...)
	if membershipRestoreFailed {
		restorationErrors = append(restorationErrors, s.preserveCascadeAfterMembershipFailure(
			groupRestoreCtx, rootID, cascadeID, out.ArchivedTaskIDs, restoreCancelledCleanup,
		))
	}
	if len(groupIDs) > 0 {
		ids := make([]string, 0, len(groupIDs))
		for id := range groupIDs {
			ids = append(ids, id)
		}
		out.ReleasedGroupIDs = ids
		restorationErrors = append(restorationErrors, s.restoreCleanedGroups(groupRestoreCtx, ids))
	}
	return out, cascadePostCommitError(out, errors.Join(restorationErrors...))
}

func (s *HandoffService) cancelCascadeArchiveCleanup(
	ctx context.Context,
	recoveryCtx context.Context,
	all []string,
	cascadeID string,
) ([]string, error) {
	operations := make([]string, 0, len(all))
	seen := make(map[string]struct{}, len(all))
	for _, id := range all {
		operationID := string(models.TaskResourceCleanupTriggerCascadeArchive) + ":" + cascadeID + ":" + id
		cancelled, err := s.waitAndCancelArchiveResourceCleanup(ctx, id, operationID)
		for _, cancelledID := range cancelled {
			if cancelledID == "" {
				continue
			}
			if _, found := seen[cancelledID]; found {
				continue
			}
			seen[cancelledID] = struct{}{}
			operations = append(operations, cancelledID)
		}
		if err != nil {
			return operations, errors.Join(
				fmt.Errorf("cancel archive cleanup %s: %w", id, err),
				s.restoreCancelledCleanupOperations(recoveryCtx, operations),
			)
		}
	}
	return operations, nil
}

func (s *HandoffService) restoreCascadeArchivedTasks(
	ctx context.Context,
	all []string,
	cascadeID string,
	expectedWorkspaces map[string]string,
	restoreCleanup func() error,
) (*CascadeOutcome, []error, error) {
	out := &CascadeOutcome{CascadeID: cascadeID}
	var restorationErrors []error
	var mutationErr error
	for i := len(all) - 1; i >= 0; i-- {
		id := all[i]
		ok, err := s.unarchiveCascadeTask(ctx, id, cascadeID, expectedWorkspaces[id])
		if err != nil {
			if errors.Is(err, taskrepo.ErrArchiveCleanupInProgress) {
				err = fmt.Errorf("%w: %w", ErrCleanupCancellationRace, err)
				if len(out.ArchivedTaskIDs) == 0 {
					err = fmt.Errorf("%w: %w", ErrArchiveCleanupStillRunning, err)
				}
			}
			mutationErr = fmt.Errorf("unarchive %s: %w", id, err)
			break
		}
		if !ok {
			out.SkippedTaskIDs = append(out.SkippedTaskIDs, id)
			continue
		}
		out.ArchivedTaskIDs = append(out.ArchivedTaskIDs, id)
		if err := s.publishUpdatedTask(ctx, id); err != nil {
			restorationErrors = append(restorationErrors,
				fmt.Errorf("publish restored task %s: %w", id, err))
		}
		s.clearOrphanedInheritParentChildren(ctx, id)
	}
	if mutationErr != nil {
		restorationErrors = append(restorationErrors, mutationErr, restoreCleanup())
	}
	return out, restorationErrors, mutationErr
}

func cascadeRestoreGroupContext(
	recoveryCtx, operationCtx context.Context,
	mutationErr error,
) (context.Context, context.CancelFunc) {
	if mutationErr == nil {
		return operationCtx, func() {}
	}
	return archivecascade.ContinuationContext(context.WithoutCancel(recoveryCtx))
}

func (s *HandoffService) restoreCascadeWorkspaceMemberships(
	ctx context.Context,
	taskIDs []string,
	cascadeID string,
) (map[string]bool, bool, []error) {
	groupIDs := make(map[string]bool)
	var restorationErrors []error
	membershipRestoreFailed := false
	if s.wsGroups == nil {
		return groupIDs, false, nil
	}
	for _, taskID := range taskIDs {
		group, err := s.restoreCascadeWorkspaceMembership(ctx, taskID, cascadeID)
		if err != nil {
			membershipRestoreFailed = true
			restorationErrors = append(restorationErrors, err)
			continue
		}
		if group != nil {
			groupIDs[group.ID] = true
		}
	}
	return groupIDs, membershipRestoreFailed, restorationErrors
}

func (s *HandoffService) restoreCascadeWorkspaceMembership(
	ctx context.Context,
	taskID, cascadeID string,
) (*orchmodels.WorkspaceGroup, error) {
	group, err := s.wsGroups.GetWorkspaceGroupForTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("lookup workspace group for task %s: %w", taskID, err)
	}
	if group == nil {
		mu := s.workspaceGroupLock.lockFor(taskID)
		mu.Lock()
		err := s.wsGroups.RestoreWorkspaceGroupMemberByCascade(ctx, taskID, cascadeID)
		mu.Unlock()
		if err != nil {
			return nil, fmt.Errorf("restore membership for task %s: %w", taskID, err)
		}
		group, err = s.wsGroups.GetWorkspaceGroupForTask(ctx, taskID)
		if err != nil {
			return nil, fmt.Errorf("lookup restored workspace group for task %s: %w", taskID, err)
		}
		return group, nil
	}
	mu := s.workspaceGroupLock.lockFor(group.ID)
	mu.Lock()
	err = s.wsGroups.RestoreWorkspaceGroupMemberByCascade(ctx, taskID, cascadeID)
	mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("restore membership for task %s: %w", taskID, err)
	}
	return group, nil
}

func (s *HandoffService) preserveCascadeAfterMembershipFailure(
	ctx context.Context,
	rootID, cascadeID string,
	restoredTaskIDs []string,
	restoreCleanup func() error,
) error {
	archiver, ok := s.tasks.(interface {
		ArchiveTaskIfActive(context.Context, string, string) (bool, error)
	})
	if !ok {
		return errors.New("task repository cannot preserve cascade provenance after membership failure")
	}
	preserveCtx := ctx
	var cancel context.CancelFunc
	if ctx.Err() != nil {
		preserveCtx, cancel = archivecascade.ContinuationContext(context.WithoutCancel(ctx))
		defer cancel()
	}
	restoreIDs := append([]string{rootID}, restoredTaskIDs...)
	var errs []error
	for _, id := range restoreIDs {
		changed, err := archiver.ArchiveTaskIfActive(preserveCtx, id, cascadeID)
		if err != nil {
			errs = append(errs, fmt.Errorf("preserve cascade restore for task %s: %w", id, err))
			continue
		}
		if changed {
			if err := s.publishUpdatedTask(preserveCtx, id); err != nil {
				errs = append(errs, fmt.Errorf("publish preserved cascade task %s: %w", id, err))
			}
		}
	}
	errs = append(errs, restoreCleanup())
	return errors.Join(errs...)
}

// unarchiveManualRoot restores a single task that was archived without a
// cascade stamp (legacy Service.ArchiveTask path or rows predating the
// cascade infrastructure). Only the root is restored — its descendants
// were archived independently, so resurrecting them here would reintroduce
// the resurrection bug the cascade scoping fixed.
func (s *HandoffService) unarchiveManualRoot(
	preRestoreCtx context.Context,
	operationCtx context.Context,
	root *models.Task,
	expectedWorkspaceID string,
) (*CascadeOutcome, error) {
	if root.ArchivedAt == nil {
		return nil, ErrTaskNotArchived
	}
	out := &CascadeOutcome{}
	var restorationErrors []error
	var cancelledCleanupOperations []string
	var cancelErr error
	cancelledCleanupOperations, cancelErr = s.waitAndCancelArchiveResourceCleanup(preRestoreCtx, root.ID, "")
	if cancelErr != nil {
		return out, errors.Join(fmt.Errorf("cancel archive cleanup %s: %w", root.ID, cancelErr),
			s.restoreCancelledCleanupOperations(operationCtx, cancelledCleanupOperations))
	}
	ok, err := s.unarchiveManualTask(operationCtx, root.ID, expectedWorkspaceID)
	if err != nil {
		if errors.Is(err, taskrepo.ErrArchiveCleanupInProgress) {
			err = fmt.Errorf("%w: %w", ErrCleanupCancellationRace, err)
			err = fmt.Errorf("%w: %w", ErrArchiveCleanupStillRunning, err)
		}
		return out, errors.Join(fmt.Errorf("unarchive %s: %w", root.ID, err),
			s.restoreCancelledCleanupOperations(operationCtx, cancelledCleanupOperations))
	}

	if !ok {
		out.SkippedTaskIDs = append(out.SkippedTaskIDs, root.ID)
		return out, nil
	}
	out.ArchivedTaskIDs = append(out.ArchivedTaskIDs, root.ID)
	if err := s.publishUpdatedTask(operationCtx, root.ID); err != nil {
		restorationErrors = append(restorationErrors, fmt.Errorf("publish unarchived task %s: %w", root.ID, err))
	}
	s.clearOrphanedInheritParentChildren(operationCtx, root.ID)
	// Legacy archives never released group memberships, but the group may
	// have been cleaned since (e.g. by a later cascade on another member).
	// Restore the group's materialized workspace if it was cleaned. Best
	// effort, like the cascade path: restoreCleanedGroups marks failures as
	// restore_status=restore_failed so they surface via the context API.
	if s.wsGroups != nil {
		g, err := s.wsGroups.GetWorkspaceGroupForTask(operationCtx, root.ID)
		if err != nil {
			restorationErrors = append(restorationErrors,
				fmt.Errorf("lookup workspace group for unarchived task: %w", err))
		} else if g != nil {
			out.ReleasedGroupIDs = []string{g.ID}
			if err := s.restoreCleanedGroups(operationCtx, []string{g.ID}); err != nil {
				restorationErrors = append(restorationErrors, err)
			}
		}
	}
	return out, cascadePostCommitError(out, errors.Join(restorationErrors...))
}

func (s *HandoffService) unarchiveCascadeTask(
	ctx context.Context,
	taskID, cascadeID, expectedWorkspaceID string,
) (bool, error) {
	if expectedWorkspaceID == "" {
		return s.tasks.UnarchiveTaskByCascade(ctx, taskID, cascadeID)
	}
	repo, ok := s.tasks.(workspaceCascadeUnarchiveTaskRepository)
	if !ok {
		return false, errors.New("task repo cannot fence external cascade restore workspace")
	}
	return repo.UnarchiveTaskByCascadeInWorkspace(ctx, taskID, cascadeID, expectedWorkspaceID)
}

func (s *HandoffService) unarchiveManualTask(
	ctx context.Context,
	taskID, expectedWorkspaceID string,
) (bool, error) {
	if expectedWorkspaceID == "" {
		return s.tasks.UnarchiveTask(ctx, taskID)
	}
	repo, ok := s.tasks.(workspaceManualUnarchiveTaskRepository)
	if !ok {
		return false, errors.New("task repo cannot fence external restore workspace")
	}
	return repo.UnarchiveTaskInWorkspace(ctx, taskID, expectedWorkspaceID)
}

func (s *HandoffService) restoreCancelledCleanupOperations(ctx context.Context, operationIDs []string) error {
	restorer, ok := s.resourceCleaner.(taskResourceCleanupRestorer)
	if !ok || len(operationIDs) == 0 {
		return nil
	}
	recoveryCtx, cancel := archivecascade.ContinuationContext(context.WithoutCancel(ctx))
	defer cancel()
	var errs []error
	for _, operationID := range operationIDs {
		if err := restorer.RestoreCancelledTaskResourceCleanup(recoveryCtx, operationID); err != nil {
			errs = append(errs, fmt.Errorf("restore archive cleanup %s: %w", operationID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *HandoffService) waitAndCancelArchiveResourceCleanup(
	ctx context.Context,
	taskID, operationID string,
) ([]string, error) {
	ticker := time.NewTicker(archiveCleanupCancellationRetryInterval)
	defer ticker.Stop()
	var cancelledOperations []string
	seen := make(map[string]struct{})
	var lastRace error
	for {
		if err := ctx.Err(); err != nil {
			return cancelledOperations, archiveCleanupWaitError(lastRace, err)
		}
		cancelled, err := s.cancelArchiveResourceCleanup(ctx, taskID, operationID)
		for _, id := range cancelled {
			if _, found := seen[id]; found {
				continue
			}
			seen[id] = struct{}{}
			cancelledOperations = append(cancelledOperations, id)
		}
		if err == nil || !errors.Is(err, ErrCleanupCancellationRace) {
			return cancelledOperations, err
		}
		lastRace = err
		if waitErr := ctx.Err(); waitErr != nil {
			return cancelledOperations, archiveCleanupWaitError(lastRace, waitErr)
		}
		select {
		case <-ctx.Done():
			return cancelledOperations, archiveCleanupWaitError(lastRace, ctx.Err())
		case <-ticker.C:
		}
	}
}

func archiveCleanupWaitError(lastRace, contextErr error) error {
	if !errors.Is(contextErr, context.DeadlineExceeded) || lastRace == nil {
		return errors.Join(lastRace, contextErr)
	}
	return errors.Join(fmt.Errorf("%w: %w", ErrArchiveCleanupStillRunning, lastRace), contextErr)
}

func (s *HandoffService) cancelArchiveResourceCleanup(ctx context.Context, taskID, operationID string) ([]string, error) {
	if canceller, ok := s.resourceCleaner.(archiveTaskResourceCleanupOperationsCanceller); ok {
		return canceller.CancelArchiveTaskResourceCleanupWithOperations(ctx, taskID)
	}
	if coordinator, ok := s.resourceCleaner.(taskResourceCleanupCoordinator); ok && operationID != "" {
		if err := coordinator.CancelPreparedTaskResourceCleanup(ctx, operationID); err != nil {
			return nil, err
		}
		return []string{operationID}, nil
	}
	canceller, ok := s.resourceCleaner.(archiveTaskResourceCleanupCanceller)
	if !ok {
		return nil, nil
	}
	return nil, canceller.CancelArchiveTaskResourceCleanup(ctx, taskID)
}

// resolveDeleteSet returns the set of task IDs DeleteTaskTree should
// remove. When cascade is true that's the full descendant tree
// (including archived rows). When cascade is false it's just rootID,
// and the helper first reparents direct children to root so the
// soon-deleted parent_id pointer doesn't dangle, then publishes a
// task.updated event for each reparented child so WS-driven clients
// refresh their cached parent_id.
func (s *HandoffService) resolveDeleteSet(ctx context.Context, rootID string, cascade bool) ([]string, error) {
	if cascade {
		// Delete must walk archived descendants too so every descendant
		// is removed rather than only currently active children.
		return s.collectTaskTreeIncludingArchived(ctx, rootID)
	}
	return []string{rootID}, nil
}

func (s *HandoffService) reparentNoCascadeChildren(
	ctx context.Context,
	rootID string,
	expectedWorkspaces map[string]string,
) ([]*noCascadeChildState, error) {
	root, children, err := s.loadNoCascadeChildren(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if err := validateNoCascadeChildWorkspaces(root, children); err != nil {
		return nil, err
	}
	if err := requireNoCascadeExpectedWorkspaces(expectedWorkspaces, root, children); err != nil {
		return nil, err
	}
	states := snapshotNoCascadeChildren(children)
	restore := func(operationErr error) ([]*noCascadeChildState, error) {
		return nil, errors.Join(operationErr, s.restoreNoCascadeChildren(ctx, states))
	}
	if err := s.normalizeNoCascadeChildren(ctx, states, expectedWorkspaces); err != nil {
		return restore(err)
	}
	reparentedChildIDs, err := s.reparentChildrenInWorkspace(
		ctx, root, rootID, noCascadeChildIDs(states), expectedWorkspaces[rootID],
	)
	if err != nil {
		return restore(err)
	}
	if err := s.applyNoCascadeReparentResults(ctx, rootID, states, reparentedChildIDs); err != nil {
		return restore(err)
	}
	if err := s.verifyNoCascadeChildrenDetached(ctx, rootID); err != nil {
		return restore(err)
	}
	for _, state := range states {
		if err := s.publishDetachedTask(ctx, state.snapshot.ID); err != nil {
			return restore(err)
		}
	}
	return states, nil
}

func noCascadeChildIDs(states []*noCascadeChildState) []string {
	childIDs := make([]string, 0, len(states))
	for _, state := range states {
		childIDs = append(childIDs, state.snapshot.ID)
	}
	return childIDs
}

func (s *HandoffService) applyNoCascadeReparentResults(
	ctx context.Context,
	rootID string,
	states []*noCascadeChildState,
	reparentedChildIDs map[string]struct{},
) error {
	for _, state := range states {
		if _, ok := reparentedChildIDs[state.snapshot.ID]; ok {
			state.expected.ParentID = ""
			state.parentReparented = true
		}
		current, err := s.tasks.GetTask(ctx, state.snapshot.ID)
		if err != nil {
			return fmt.Errorf("reload child task %s after reparent: %w", state.snapshot.ID, err)
		}
		if current == nil {
			return fmt.Errorf("child task %s disappeared after reparent", state.snapshot.ID)
		}
		if current.ParentID == rootID {
			return fmt.Errorf("child task %s remains attached after reparent", state.snapshot.ID)
		}
	}
	return nil
}

func (s *HandoffService) verifyNoCascadeChildrenDetached(ctx context.Context, rootID string) error {
	_, remainingChildren, err := s.loadNoCascadeChildren(ctx, rootID)
	if err != nil {
		return fmt.Errorf("check direct children after reparent for %s: %w", rootID, err)
	}
	if len(remainingChildren) > 0 {
		return fmt.Errorf("task %s still has direct children after reparent", rootID)
	}
	return nil
}

func snapshotNoCascadeChildren(children []*models.Task) []*noCascadeChildState {
	states := make([]*noCascadeChildState, 0, len(children))
	for _, child := range children {
		if child == nil {
			continue
		}
		snapshot := *child
		snapshot.Metadata = cloneTaskMetadata(child.Metadata)
		if workspace, ok := snapshot.Metadata["workspace"].(map[string]interface{}); ok {
			snapshot.Metadata["workspace"] = cloneTaskMetadata(workspace)
		}
		expected := snapshot
		expected.Metadata = cloneTaskMetadata(snapshot.Metadata)
		if workspace, ok := expected.Metadata["workspace"].(map[string]interface{}); ok {
			expected.Metadata["workspace"] = cloneTaskMetadata(workspace)
		}
		states = append(states, &noCascadeChildState{snapshot: &snapshot, expected: &expected})
	}
	return states
}

func (s *HandoffService) restoreNoCascadeChildren(ctx context.Context, states []*noCascadeChildState) error {
	var errs []error
	for _, state := range states {
		if state == nil || state.snapshot == nil {
			continue
		}
		if err := s.restoreNoCascadeChild(ctx, state); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *HandoffService) restoreNoCascadeChild(ctx context.Context, state *noCascadeChildState) error {
	if !state.workspaceNormalized && !state.parentReparented {
		return nil
	}
	snapshot := state.snapshot
	restorer, ok := s.tasks.(taskNoCascadeChildCompensationRestorer)
	if !ok {
		return wrapTaskDeleteCompensationError(
			fmt.Errorf("task repo cannot restore child %s conditionally", snapshot.ID),
		)
	}
	if err := restorer.RestoreNoCascadeChildIfUnchanged(
		ctx, state.expected, snapshot, state.workspaceNormalized,
	); err != nil {
		return wrapTaskDeleteCompensationError(fmt.Errorf("restore child task %s: %w", snapshot.ID, err))
	}
	if err := s.publishDetachedTask(ctx, snapshot.ID); err != nil {
		return wrapTaskDeleteCompensationError(
			fmt.Errorf("publish restored child %s: %w", snapshot.ID, err),
		)
	}
	return nil
}

func (s *HandoffService) loadNoCascadeChildren(
	ctx context.Context,
	rootID string,
) (*models.Task, []*models.Task, error) {
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return nil, nil, fmt.Errorf("load root task %s: %w", rootID, err)
	}
	if root == nil {
		return nil, nil, fmt.Errorf("task %s not found", rootID)
	}
	structural, ok := s.tasks.(structuralChildLister)
	if !ok {
		return nil, nil, errors.New("task repo lacks unfiltered structural child query")
	}
	children, err := structural.ListStructuralChildrenLimited(ctx, rootID, archiveCascadeMaxMembers+1)
	if err != nil {
		return nil, nil, fmt.Errorf("list direct children of %s: %w", rootID, err)
	}
	if len(children) > archiveCascadeMaxMembers {
		return nil, nil, &archivecascade.SizeExceededError{
			Dimension: cascadeMembersDimension, Limit: archiveCascadeMaxMembers, Submitted: len(children),
		}
	}
	return root, children, nil
}

func validateNoCascadeChildWorkspaces(root *models.Task, children []*models.Task) error {
	for _, child := range children {
		if child.WorkspaceID != root.WorkspaceID {
			return &archivecascade.CrossWorkspaceDescendantError{
				TaskID: child.ID, WorkspaceID: child.WorkspaceID, ExpectedWorkspaceID: root.WorkspaceID,
			}
		}
	}
	return nil
}

func (s *HandoffService) normalizeNoCascadeChildren(
	ctx context.Context,
	states []*noCascadeChildState,
	expectedWorkspaces map[string]string,
) error {
	for _, state := range states {
		child := state.snapshot
		if taskWorkspaceMode(child.Metadata) != workspaceModeInheritParent {
			continue
		}
		workspace, _ := child.Metadata["workspace"].(map[string]interface{})
		if workspace == nil {
			continue
		}
		// Archived inherited children must also be normalized before promotion.
		guard := models.ObservedWorkspaceGuard(workspace)
		guard.RequireParentID = child.ParentID
		guard.RequireWorkspaceID = expectedWorkspaces[child.ID]
		updatedWorkspace := cloneTaskMetadata(workspace)
		updatedWorkspace["mode"] = workspaceModeSharedGroup
		clearOrphanedWorkspaceMetadata(updatedWorkspace)
		updatedTask := *child
		updatedTask.Metadata = cloneTaskMetadata(child.Metadata)
		updatedTask.Metadata["workspace"] = updatedWorkspace
		landed, err := s.updateWorkspaceMetadata(ctx, &updatedTask, guard)
		if err != nil {
			return fmt.Errorf("normalize workspace mode for child %s before delete: %w", child.ID, err)
		}
		if !landed {
			return &TaskDeleteChildWorkspaceConflictError{
				ChildID: child.ID, Reason: s.noCascadeChildConflictReason(ctx, child),
			}
		}
		state.expected.Metadata = cloneTaskMetadata(child.Metadata)
		state.expected.Metadata["workspace"] = cloneTaskMetadata(updatedWorkspace)
		state.workspaceNormalized = true
	}
	return nil
}

func (s *HandoffService) publishDetachedTask(ctx context.Context, taskID string) error {
	if s.eventPublisher == nil {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("reload task %s for lifecycle event: %w", taskID, err)
	}
	if task == nil {
		return fmt.Errorf("task %s disappeared before lifecycle event", taskID)
	}
	if task.ParentID != "" {
		s.eventPublisher.PublishTaskUpdated(ctx, task)
		return nil
	}
	if publisher, ok := s.eventPublisher.(TaskUpdatedEventPublisherWithExtra); ok {
		publisher.PublishTaskUpdatedWithExtra(ctx, task, map[string]interface{}{parentIDEventField: nil})
	} else {
		s.eventPublisher.PublishTaskUpdated(ctx, task)
	}
	return nil
}

// noCascadeChildConflictReason re-reads a child whose guarded workspace write
// matched no row and reports what changed. A failed re-read falls back to the
// workspace reason, which is what the guard compares.
func (s *HandoffService) noCascadeChildConflictReason(
	ctx context.Context, observed *models.Task,
) TaskDeleteChildConflictReason {
	current, err := s.tasks.GetTask(ctx, observed.ID)
	switch {
	case err == nil && current == nil, errors.Is(err, taskrepo.ErrTaskNotFound):
		return TaskDeleteChildDeleted
	case err == nil && current.ParentID != observed.ParentID:
		return TaskDeleteChildReparented
	default:
		return TaskDeleteChildWorkspaceChanged
	}
}

func (s *HandoffService) reparentChildrenInWorkspace(
	ctx context.Context,
	root *models.Task,
	rootID string,
	childIDs []string,
	expectedWorkspaceID string,
) (map[string]struct{}, error) {
	if expectedWorkspaceID != "" {
		fenced, ok := s.tasks.(expectedWorkspaceTaskReparenter)
		if !ok {
			return nil, errors.New("task repo cannot fence external no-cascade reparent workspace")
		}
		return s.reparentChildrenWithExpectedWorkspace(ctx, fenced, rootID, root.WorkspaceID, childIDs)
	}
	scoped, ok := s.tasks.(workspaceScopedTaskReparenter)
	if !ok {
		return nil, errors.New("task repo lacks workspace-scoped reparent operation with affected child IDs")
	}
	reparentedChildIDs, err := scoped.ReparentDirectChildrenInWorkspaceReturningIDs(ctx, rootID, "", root.WorkspaceID, childIDs)
	if err != nil {
		return nil, fmt.Errorf("reparent direct children of %s: %w", rootID, err)
	}
	reparented := make(map[string]struct{}, len(reparentedChildIDs))
	for _, childID := range reparentedChildIDs {
		reparented[childID] = struct{}{}
	}
	return reparented, nil
}

func (s *HandoffService) reparentChildrenWithExpectedWorkspace(
	ctx context.Context,
	repo expectedWorkspaceTaskReparenter,
	rootID, workspaceID string,
	childIDs []string,
) (map[string]struct{}, error) {
	ids, err := repo.ReparentDirectChildrenInWorkspaceReturningIDsWithExpectedRoot(
		ctx, rootID, "", workspaceID, childIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("reparent direct children of %s: %w", rootID, err)
	}
	return externalTaskIDSet(ids), nil
}

func externalTaskIDSet(ids []string) map[string]struct{} {
	result := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		result[id] = struct{}{}
	}
	return result
}

// collectTaskTree returns rootID followed by every NON-ARCHIVED
// descendant in BFS order. Used by ArchiveTaskTree where the cascade
// only ever needs to archive currently-active rows.
func (s *HandoffService) collectTaskTree(ctx context.Context, rootID string) ([]string, error) {
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("task %s not found", rootID)
	}
	return s.collectTreeBFS(ctx, rootID, root.WorkspaceID, s.listCascadeChildren)
}

// collectTaskTreeIncludingArchived returns rootID followed by every
// descendant including already-archived rows. Delete cascades must remove
// every descendant from the task tree.
func (s *HandoffService) collectTaskTreeIncludingArchived(ctx context.Context, rootID string) ([]string, error) {
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("task %s not found", rootID)
	}
	return s.collectTreeBFS(ctx, rootID, root.WorkspaceID, s.listCascadeChildrenIncludingArchived)
}

func (s *HandoffService) resolveArchiveCascade(ctx context.Context, rootID string, cascade bool) (string, []string, error) {
	cascadeID := uuid.New().String()
	if !cascade {
		return cascadeID, []string{rootID}, nil
	}
	all, err := s.collectTaskTree(ctx, rootID)
	if err != nil {
		return "", nil, err

	}
	retryID, retryAll, err := s.findArchiveRetryCascade(ctx, rootID)
	if err != nil {
		return "", nil, err
	}
	if retryID != "" {
		return retryID, retryAll, nil
	}
	return cascadeID, all, nil
}

const partialArchiveCascadeMetadataKey = "partial_archive_cascade_id"

type taskMetadataMutationRepository interface {
	SetTaskMetadataKey(context.Context, string, string, interface{}) error
	RemoveTaskMetadataKey(context.Context, string, string) (bool, error)
}

func (s *HandoffService) persistPartialArchiveCascadeMarker(ctx context.Context, taskID, cascadeID string) error {
	repo, ok := s.tasks.(taskMetadataMutationRepository)
	if !ok {
		return nil
	}
	if err := repo.SetTaskMetadataKey(ctx, taskID, partialArchiveCascadeMetadataKey, cascadeID); err != nil {
		return fmt.Errorf("persist partial archive cascade %s: %w", cascadeID, err)
	}
	return nil
}

func (s *HandoffService) clearPartialArchiveCascadeMarker(ctx context.Context, taskID string) error {
	repo, ok := s.tasks.(taskMetadataMutationRepository)
	if !ok {
		return nil
	}
	if _, err := repo.RemoveTaskMetadataKey(ctx, taskID, partialArchiveCascadeMetadataKey); err != nil {
		return fmt.Errorf("clear partial archive cascade marker: %w", err)
	}
	return nil
}

func (s *HandoffService) partialArchiveCascadeID(rootID string) string {
	s.partialArchiveMu.Lock()
	defer s.partialArchiveMu.Unlock()
	return s.partialArchiveIDs[rootID]
}

func (s *HandoffService) rememberPartialArchiveCascade(rootID, cascadeID string) {
	s.partialArchiveMu.Lock()
	defer s.partialArchiveMu.Unlock()
	if s.partialArchiveIDs == nil {
		s.partialArchiveIDs = make(map[string]string)
	}
	s.partialArchiveIDs[rootID] = cascadeID
}

func (s *HandoffService) forgetPartialArchiveCascade(rootID string) {
	s.partialArchiveMu.Lock()
	defer s.partialArchiveMu.Unlock()
	delete(s.partialArchiveIDs, rootID)
}

// findArchiveRetryCascade discovers a prior cascade after a partial archive
// mutation. Reusing its identity keeps already-archived descendants in the
// same resumable unarchive scope.
func (s *HandoffService) findArchiveRetryCascade(ctx context.Context, rootID string) (string, []string, error) {
	if cascadeID := s.partialArchiveCascadeID(rootID); cascadeID != "" {
		all, err := s.collectArchiveRetryTree(ctx, rootID, cascadeID)
		if err != nil {
			return "", nil, err
		}
		return cascadeID, all, nil
	}
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return "", nil, err
	}
	if root != nil && root.Metadata != nil {
		if cascadeID, ok := root.Metadata[partialArchiveCascadeMetadataKey].(string); ok && cascadeID != "" {
			all, err := s.collectArchiveRetryTree(ctx, rootID, cascadeID)
			if err != nil {
				return "", nil, err
			}
			return cascadeID, all, nil
		}
	}
	if root == nil || root.ArchivedByCascadeID == "" {
		// An active root provides no provenance for archived descendants.
		// They may belong to independent manual or auto archives.
		return "", nil, nil
	}
	all, err := s.collectArchiveRetryTree(ctx, rootID, root.ArchivedByCascadeID)
	if err != nil {
		return "", nil, err
	}
	return root.ArchivedByCascadeID, all, nil
}

type childLister func(ctx context.Context, parentID string) ([]*models.Task, error)

type boundedCascadeChildRepository interface {
	ListChildrenLimited(ctx context.Context, parentID string, limit int) ([]*models.Task, error)
	ListChildrenIncludingArchivedLimited(ctx context.Context, parentID string, limit int) ([]*models.Task, error)
	ListChildrenIncludingArchivedByCascadeLimited(ctx context.Context, parentID, cascadeID string, limit int) ([]*models.Task, error)
}

func (s *HandoffService) listCascadeChildren(ctx context.Context, parentID string) ([]*models.Task, error) {
	if repo, ok := s.tasks.(boundedCascadeChildRepository); ok {
		return repo.ListChildrenLimited(ctx, parentID, archiveCascadeMaxMembers+1)
	}
	return nil, errors.New("task repo lacks bounded cascade child query")
}

func (s *HandoffService) listCascadeChildrenIncludingArchived(ctx context.Context, parentID string) ([]*models.Task, error) {
	if repo, ok := s.tasks.(boundedCascadeChildRepository); ok {
		return repo.ListChildrenIncludingArchivedLimited(ctx, parentID, archiveCascadeMaxMembers+1)
	}
	return nil, errors.New("task repo lacks bounded cascade child query")
}

func (s *HandoffService) listCascadeChildrenIncludingArchivedByCascade(
	ctx context.Context,
	parentID, cascadeID string,
) ([]*models.Task, error) {
	if repo, ok := s.tasks.(boundedCascadeChildRepository); ok {
		return repo.ListChildrenIncludingArchivedByCascadeLimited(
			ctx, parentID, cascadeID, archiveCascadeMaxMembers+1,
		)
	}
	return nil, errors.New("task repo lacks bounded archive cascade child query")
}

const (
	archiveCascadeMaxMembers = 10000
	archiveCascadeMaxDepth   = 256
	cascadeMembersDimension  = "members"
	cascadeDepthDimension    = "depth"
	cascadeStructureCycle    = "cycle_or_duplicate"
)

type cascadeTreeNode struct {
	id    string
	depth int
}

func (s *HandoffService) collectTreeBFS(
	ctx context.Context,
	rootID, workspaceID string,
	list childLister,
) ([]string, error) {
	out := make([]string, 1, archiveCascadeMaxMembers+1)
	out[0] = rootID
	queue := make([]cascadeTreeNode, 1, archiveCascadeMaxMembers+1)
	queue[0] = cascadeTreeNode{id: rootID}
	visited := make(map[string]struct{}, archiveCascadeMaxMembers+1)
	visited[rootID] = struct{}{}
	for cursor := 0; cursor < len(queue); cursor++ {
		node := queue[cursor]
		children, err := list(ctx, node.id)
		if err != nil {
			return nil, err
		}
		if node.depth >= archiveCascadeMaxDepth && len(children) > 0 {
			return nil, &archivecascade.SizeExceededError{
				Dimension: cascadeDepthDimension,
				Limit:     archiveCascadeMaxDepth,
				Submitted: node.depth + 1,
			}
		}
		for _, c := range children {
			if c.WorkspaceID != workspaceID {
				return nil, &archivecascade.CrossWorkspaceDescendantError{
					TaskID:              c.ID,
					WorkspaceID:         c.WorkspaceID,
					ExpectedWorkspaceID: workspaceID,
				}
			}
			if _, exists := visited[c.ID]; exists {
				return nil, &archivecascade.StructureError{Kind: cascadeStructureCycle, TaskID: c.ID}
			}
			visited[c.ID] = struct{}{}
			out = append(out, c.ID)
			if len(out) > archiveCascadeMaxMembers {
				return nil, &archivecascade.SizeExceededError{
					Dimension: cascadeMembersDimension,
					Limit:     archiveCascadeMaxMembers,
					Submitted: len(out),
				}
			}
			queue = append(queue, cascadeTreeNode{id: c.ID, depth: node.depth + 1})
		}
	}
	return out, nil
}

// collectArchiveRetryTree returns active descendants plus descendants already
// stamped by cascadeID. Independently archived branches are boundaries and
// are neither included nor traversed.
func (s *HandoffService) collectArchiveRetryTree(ctx context.Context, rootID, cascadeID string) ([]string, error) {
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("task %s not found", rootID)
	}
	out := make([]string, 1, archiveCascadeMaxMembers+1)
	out[0] = rootID
	queue := make([]cascadeTreeNode, 1, archiveCascadeMaxMembers+1)
	queue[0] = cascadeTreeNode{id: rootID}
	visited := map[string]struct{}{rootID: {}}
	for cursor := 0; cursor < len(queue); cursor++ {
		node := queue[cursor]
		children, err := s.listCascadeChildrenIncludingArchived(ctx, node.id)
		if err != nil {
			return nil, err
		}
		if len(children) > archiveCascadeMaxMembers {
			return nil, &archivecascade.SizeExceededError{
				Dimension: cascadeMembersDimension,
				Limit:     archiveCascadeMaxMembers,
				Submitted: len(children),
			}
		}
		for _, child := range children {
			if child.ArchivedAt != nil && child.ArchivedByCascadeID != cascadeID {
				continue
			}
			if child.WorkspaceID != root.WorkspaceID {
				return nil, &archivecascade.CrossWorkspaceDescendantError{
					TaskID: child.ID, WorkspaceID: child.WorkspaceID,
					ExpectedWorkspaceID: root.WorkspaceID,
				}
			}
			if _, exists := visited[child.ID]; exists {
				return nil, &archivecascade.StructureError{Kind: cascadeStructureCycle, TaskID: child.ID}
			}
			visited[child.ID] = struct{}{}
			if node.depth >= archiveCascadeMaxDepth {
				return nil, &archivecascade.SizeExceededError{
					Dimension: cascadeDepthDimension,
					Limit:     archiveCascadeMaxDepth,
					Submitted: node.depth + 1,
				}
			}
			out = append(out, child.ID)
			if len(out) > archiveCascadeMaxMembers {
				return nil, &archivecascade.SizeExceededError{
					Dimension: cascadeMembersDimension,
					Limit:     archiveCascadeMaxMembers,
					Submitted: len(out),
				}
			}
			queue = append(queue, cascadeTreeNode{id: child.ID, depth: node.depth + 1})
		}
	}
	return out, nil
}

// task tagged with the named cascade ID. Visits archived rows too so the
// full descendant set is reachable; we filter by cascade id rather than
// archived state so manual mid-cascade archives don't leak in.
func (s *HandoffService) collectArchivedTreeByCascade(ctx context.Context, rootID, cascadeID string) ([]string, error) {
	root, err := s.tasks.GetTask(ctx, rootID)
	if err != nil {
		return nil, err
	}
	if root == nil {
		return nil, fmt.Errorf("task %s not found", rootID)
	}
	out := make([]string, 1, archiveCascadeMaxMembers+1)
	out[0] = rootID
	queue := make([]cascadeTreeNode, 1, archiveCascadeMaxMembers+1)
	queue[0] = cascadeTreeNode{id: rootID}
	visited := make(map[string]struct{}, archiveCascadeMaxMembers+1)
	visited[rootID] = struct{}{}
	for cursor := 0; cursor < len(queue); cursor++ {
		node := queue[cursor]
		t, err := s.tasks.GetTask(ctx, node.id)
		if err != nil {
			return nil, fmt.Errorf("get task %s during archive recovery: %w", node.id, err)
		}
		if t == nil {
			return nil, fmt.Errorf("task %s not found during archive recovery", node.id)
		}
		children, err := s.allChildrenIncludingArchived(ctx, node.id, cascadeID)
		if err != nil {
			return nil, err
		}
		for _, c := range children {
			if c.ArchivedByCascadeID != cascadeID {
				continue
			}
			if c.WorkspaceID != root.WorkspaceID {
				return nil, &archivecascade.CrossWorkspaceDescendantError{
					TaskID:              c.ID,
					WorkspaceID:         c.WorkspaceID,
					ExpectedWorkspaceID: root.WorkspaceID,
				}
			}
			if _, exists := visited[c.ID]; exists {
				return nil, &archivecascade.StructureError{Kind: cascadeStructureCycle, TaskID: c.ID}
			}
			visited[c.ID] = struct{}{}
			if node.depth >= archiveCascadeMaxDepth && len(children) > 0 {
				return nil, &archivecascade.SizeExceededError{
					Dimension: cascadeDepthDimension,
					Limit:     archiveCascadeMaxDepth,
					Submitted: node.depth + 1,
				}
			}
			out = append(out, c.ID)
			if len(out) > archiveCascadeMaxMembers {
				return nil, &archivecascade.SizeExceededError{
					Dimension: cascadeMembersDimension,
					Limit:     archiveCascadeMaxMembers,
					Submitted: len(out),
				}
			}
			queue = append(queue, cascadeTreeNode{id: c.ID, depth: node.depth + 1})
		}
	}
	return out, nil
}

// allChildrenIncludingArchived returns every child of parentID, archived
// or not, so the unarchive walk can find tasks tagged with the matching
// cascade ID even after they were archived by ArchiveTaskTree.
func (s *HandoffService) allChildrenIncludingArchived(ctx context.Context, parentID, cascadeID string) ([]*models.Task, error) {
	return s.listCascadeChildrenIncludingArchivedByCascade(ctx, parentID, cascadeID)
}

// releaseMembershipsForCascade releases group membership for each task
// in the input slice and returns the unique set of group IDs that had
// at least one member released. It attempts every task so cleanup
// evaluation can run for all groups changed before an individual failure.
func (s *HandoffService) releaseMembershipsForCascade(ctx context.Context, taskIDs []string, reason, cascadeID string) ([]string, error) {
	if s.wsGroups == nil {
		return nil, nil
	}
	seen := map[string]bool{}
	var groups []string
	var errs []error
	for _, id := range taskIDs {
		g, err := s.wsGroups.GetWorkspaceGroupForTask(ctx, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("lookup group for task %s: %w", id, err))
			continue
		}
		if g == nil {
			continue
		}
		task, taskErr := s.tasks.GetTask(ctx, id)
		if taskErr != nil {
			errs = append(errs, fmt.Errorf("load task %s for workspace group %s: %w", id, g.ID, taskErr))
			continue
		}
		if task == nil {
			errs = append(errs, fmt.Errorf("task %s for workspace group %s not found", id, g.ID))
			continue
		}
		if g.WorkspaceID != "" && task.WorkspaceID != g.WorkspaceID {
			errs = append(errs, fmt.Errorf("workspace group %s belongs to workspace %s, task %s belongs to workspace %s",
				g.ID, g.WorkspaceID, id, task.WorkspaceID))
			continue
		}
		if err := s.wsGroups.ReleaseWorkspaceGroupMember(ctx, g.ID, id, reason, cascadeID); err != nil {
			// A transient repository failure must not be acknowledged as a
			// successful archive while the membership remains active.
			if retryErr := s.wsGroups.ReleaseWorkspaceGroupMember(ctx, g.ID, id, reason, cascadeID); retryErr != nil {
				errs = append(errs, fmt.Errorf("release membership for task %s from group %s: %w", id, g.ID, errors.Join(err, retryErr)))
				continue
			}
		}
		if !seen[g.ID] {
			seen[g.ID] = true
			groups = append(groups, g.ID)
		}
	}
	return groups, errors.Join(errs...)
}

func (s *HandoffService) logf() *logger.Logger {
	if s.logger == nil {
		return logger.Default()
	}
	return s.logger
}
