package repoerrors

import "errors"

// ErrWorkspaceCloneConfiguration reports a source setting that cannot be
// copied into an independent workspace.
var ErrWorkspaceCloneConfiguration = errors.New("workspace configuration cannot be cloned")

// ErrWorkspaceNameMismatch reports that a confirmed workspace delete did not
// match the workspace row's current name.
var ErrWorkspaceNameMismatch = errors.New("workspace name mismatch")

// ErrWorkspaceNotFound reports that no workspace row matched the supplied id.
var ErrWorkspaceNotFound = errors.New("workspace not found")

// ErrWorkflowNotFound reports that no workflow row matched the supplied id.
var ErrWorkflowNotFound = errors.New("workflow not found")

// ErrWorkflowAllocationRecorded reports a second destination allocation for
// the same accepted workflow entry.
var ErrWorkflowAllocationRecorded = errors.New("workflow entry already has a recorded allocation")

// ErrWorkflowAllocationStaleEntry reports that an allocation no longer belongs
// to the task's current workflow step entry.
var ErrWorkflowAllocationStaleEntry = errors.New("workflow allocation entry is no longer current")

// ErrOfficeTaskEditScope indicates a changed or inaccessible board relationship.
var ErrOfficeTaskEditScope = errors.New("task or parent is outside the authorized project")

// ErrTaskNotFound reports that no task row matched the supplied id.
var ErrTaskNotFound = errors.New("task not found")

// ErrProjectMembershipChanged reports that an Office project no longer has
// the workspace membership admitted before task creation.
var ErrProjectMembershipChanged = errors.New("project workspace membership changed")

// ErrTurnChangeSetNotFound reports that no historical turn-change summary
// matched the task, session, and server-owned change-set identity.
var ErrTurnChangeSetNotFound = errors.New("turn change set not found")

// ErrTurnChangeSetIdentityConflict reports a duplicate immutable turn identity.
var ErrTurnChangeSetIdentityConflict = errors.New("turn change set identity conflict")

// ErrTurnChangeRelationship reports a change-set identity whose task, session,
// turn, or environment ownership no longer matches.
var ErrTurnChangeRelationship = errors.New("turn change ownership relationship changed")

// ErrTurnChangeContentNotFound reports unavailable or expired retained content.
var ErrTurnChangeContentNotFound = errors.New("turn change content not found")

// ErrTaskVersionConflict reports an exact task update based on a stale
// workspace or resource version.
var ErrTaskVersionConflict = errors.New("task resource version changed")

// ErrTaskManagementClaimConflict reports a claim-version mismatch or a write
// made with an owner identity/generation that is no longer current.
var ErrTaskManagementClaimConflict = errors.New("task management claim changed")

// ErrTaskManagementClaimOwned reports that a different plugin instance owns
// the active task management claim.
var ErrTaskManagementClaimOwned = errors.New("task management claim already owned")

// ErrTaskCompletionGateBlocked reports an attempted completion with at least
// one missing, stale, or unverified task-owned criterion.
var ErrTaskCompletionGateBlocked = errors.New("task completion requirements are not satisfied")

// ErrTaskCompletionCriteriaConflict reports a stale criteria-set revision.
var ErrTaskCompletionCriteriaConflict = errors.New("task completion criteria changed")

// ErrTaskCompletionEvidenceChanged reports evidence that no longer identifies
// the criterion's required subject revision.
var ErrTaskCompletionEvidenceChanged = errors.New("task completion evidence changed")

// ErrTaskCompletionHumanConfirmationRequired reports that removing or changing
// an unmet criterion needs an explicit native human confirmation.
var ErrTaskCompletionHumanConfirmationRequired = errors.New("human confirmation required to weaken unmet completion criteria")

// ErrTaskOperationConflict reports reuse of an exact operation identity with
// a different task or payload.
var ErrTaskOperationConflict = errors.New("task operation identity conflict")

// ErrWorkflowCompletionVersionConflict reports a retry or link selection
// based on a workflow completion status that has changed.
var ErrWorkflowCompletionVersionConflict = errors.New("workflow completion status changed")

// ErrWorkflowCompletionLinkNotFound reports that a selected change request is
// not currently attached to the task in its workspace.
var ErrWorkflowCompletionLinkNotFound = errors.New("workflow completion link not found")

// ErrWorkflowCompletionRequestInvalid reports malformed retry or selection input.
var ErrWorkflowCompletionRequestInvalid = errors.New("workflow completion request is invalid")

// ErrSilentRestoreAttemptConflict reports reuse of a restore-attempt ID for a
// different durable source identity.
var ErrSilentRestoreAttemptConflict = errors.New("silent restore attempt identity conflict")

// ErrNoPrimarySession reports that a task exists but has no primary session.
// Callers can repair that state without hiding other repository failures.
var ErrNoPrimarySession = errors.New("no primary session")

// ErrInitialTaskBriefStale reports that a prepared task's description changed
// before its first direct message could be admitted.
var ErrInitialTaskBriefStale = errors.New("initial task brief is stale")

// ErrMessageNotFound reports that no message row matched the supplied id.
var ErrMessageNotFound = errors.New("message not found")

// ErrMessageIdentityConflict reports that a deterministic message id already
// belongs to a different immutable message identity.
var ErrMessageIdentityConflict = errors.New("message identity conflict")

// ErrTaskParentMismatch reports that a task no longer has the parent/workspace
// relation a cross-task mutation was authorized against.
var ErrTaskParentMismatch = errors.New("task parent relation no longer matches")

// ErrTaskRepositoryPlacementChanged reports a write prepared for a workspace the
// task no longer belongs to: the repository registration or the captured
// workspace is not the task's current one.
var ErrTaskRepositoryPlacementChanged = errors.New("task repository placement changed")

// ErrTaskReservationLost is the cause of a canceled context whose reservation
// could not be renewed. The task may move, so the work must stop.
var ErrTaskReservationLost = errors.New("task reservation could not be renewed")

// ErrTaskPlanNotFound reports that no task plan row matched the supplied task id.
var ErrTaskPlanNotFound = errors.New("task plan not found")

// ErrTaskPlanCommentsChanged reports that a comment mutation was based on a
// stale plan identity, row version, or caller-generated comment identity.
var ErrTaskPlanCommentsChanged = errors.New("task plan comments changed")

// ErrTaskPreviewFeedbackChanged reports an optimistic-version conflict in a
// task's pending rendered-page feedback collection.
var ErrTaskPreviewFeedbackChanged = errors.New("task preview feedback changed")

// ErrPrimarySessionChanged reports that a guarded delivery no longer targets
// the task's current primary session.
var ErrPrimarySessionChanged = errors.New("primary session changed")

// ErrTaskSessionMismatch reports that a delivery target does not belong to its task.
var ErrTaskSessionMismatch = errors.New("session does not belong to task")

// ErrTaskSessionUnavailable reports that a message or queue target became
// terminal or otherwise changed state before final prompt admission.
var ErrTaskSessionUnavailable = errors.New("session is unavailable for prompt admission")

// ErrRepositoryNotFound reports that no live repository row matched the supplied id.
var ErrRepositoryNotFound = errors.New("repository not found")

// ErrRepositorySetNotFound reports that no repository set row matched the supplied id.
var ErrRepositorySetNotFound = errors.New("repository set not found")

// ErrRepositoryBranchPolicyNotFound reports that no policy row matched the id.
var ErrRepositoryBranchPolicyNotFound = errors.New("repository branch policy not found")

// ErrRepositoryBranchPoliciesExist reports that a Gitflow starter cannot seed
// a repository that already has one or more policies.
var ErrRepositoryBranchPoliciesExist = errors.New("repository branch policies already exist")

// ErrTaskEnvironmentNotFound reports that no task environment row matched the supplied id.
var ErrTaskEnvironmentNotFound = errors.New("task environment not found")

// ErrTaskEnvironmentOwnershipChanged reports that an ownership transfer's
// expected owner or generation is no longer current.
var ErrTaskEnvironmentOwnershipChanged = errors.New("task environment ownership changed")

// ErrExternalIDConflict reports that a task insert lost the uniqueness race
// on uniq_tasks_external_id — the TOCTOU backstop for the create sequence's
// step-3 lookup (docs/specs/tasks/system-design/external-id-idempotency.md). Callers
// must re-read by (workspace_id, external_id) and return the winner as a
// Found outcome rather than surfacing this error.
var ErrExternalIDConflict = errors.New("external_id already claimed by another task")

// ErrTaskCleanupInProgress reports that a task lifecycle cleanup barrier is
// active, so new sessions or physical worktrees cannot be admitted for the
// task. Creation races resolve by rejecting the late comer; the cleanup
// inventory was captured under the same barrier.
var ErrTaskCleanupInProgress = errors.New("task cleanup in progress")

// ErrArchiveCleanupInProgress reports that an archive cleanup job appeared
// after unarchive's preflight cancellation scan. The caller can retry once the
// archived task's cleanup has settled.
var ErrArchiveCleanupInProgress = errors.New("archive cleanup in progress")

// ErrWorkflowResolutionConflict reports that a caller's expected current
// workflow (passed to guard a write against a concurrent reassignment) no
// longer matches the task's persisted workflow_id, checked atomically inside
// the write transaction immediately before the row is updated. The write is
// rejected rather than silently reverting whatever the concurrent move just
// did. See task/service.MoveTaskOptions.ExpectedWorkflowID for the caller
// contract.
var ErrWorkflowResolutionConflict = errors.New("task workflow changed since resolution")

// ErrTaskTransferConflict is the stable, non-leaking result for a stale,
// ambiguous, incompatible, or idempotency-mismatched transfer request.
var ErrTaskTransferConflict = errors.New("task transfer conflict")

// ErrWorkflowChangeConflict reports that an explicit change-workflow request
// no longer matches the task source or task version it was opened against.
var ErrWorkflowChangeConflict = errors.New("task changed since workflow change was opened")

// ErrRunnerMutabilityConflict wraps one of the ten ordered mutability reason
// codes rejecting a runner switch. Reason is always a member of the same
// closed vocabulary the projection uses, never "eligible" and never empty.
type ErrRunnerMutabilityConflict struct {
	Reason string
}

func (e *ErrRunnerMutabilityConflict) Error() string {
	return "runner switch rejected: " + e.Reason
}

// ErrRunnerCompatibilityConflict reports that the mutability gate passed but
// the target runner cannot materialize the task's repository. Unlike
// ErrRunnerMutabilityConflict this code is never projected on the task's
// runner_ineligible_reason field — it describes the target, not the task.
var ErrRunnerCompatibilityConflict = errors.New("target cannot materialize repository")

// ErrExecutorProfileNotFound reports that no executor profile row matched
// the supplied id.
var ErrExecutorProfileNotFound = errors.New("executor profile not found")

// ErrRunnerEvaluationUnavailable reports that a runner switch could not be
// decided or applied — a failed read, a failed lock acquisition, a stale
// compatibility-gate snapshot, a failed metadata write, or a failed commit.
// It is the one retriable outcome: a caller may repeat the request.
var ErrRunnerEvaluationUnavailable = errors.New("runner switch evaluation unavailable")

// ErrStepChanged reports that a reorder's submitted band membership no
// longer exactly matches the band's persisted membership
// (REQ-TASKS-KANBAN-TASK-REORDERING-001.19). The whole request is rejected
// atomically and the caller reconciles to the authoritative order the error
// carries, silently rather than showing the user a message.
var ErrStepChanged = errors.New("step_changed")

// ErrInvalidReorder reports a malformed reorder request
// (REQ-TASKS-KANBAN-TASK-REORDERING-001.18): no valid band named, an empty or
// duplicate id list, or an id that names a task outside the named step/band.
// Unlike ErrStepChanged this implies nothing about the persisted order.
var ErrInvalidReorder = errors.New("invalid_reorder")

// ErrRepositoryBranchPolicyNameConflict reports a duplicate policy name in its repository.
var ErrRepositoryBranchPolicyNameConflict = errors.New("repository branch policy name already used")

// ErrTaskHierarchyConflict means a child arrived before final parent deletion.
var ErrTaskHierarchyConflict = errors.New("task has children at final deletion; retry the task deletion")

// ErrChatTaskWriteScope reports that an Office chat no longer has write scope for a task.
var ErrChatTaskWriteScope = errors.New("task out of scope")

// ErrAgentSubscriptionLimit reports that a subscriber reached the active-row limit.
var ErrAgentSubscriptionLimit = errors.New("active subscription limit reached")

// ErrAgentSubscriptionWouldNeverSettle reports a settled watch cycle that is self-blocking.
var ErrAgentSubscriptionWouldNeverSettle = errors.New("settled subscription would never complete")

// ErrRepositoryActiveTaskSessions reports a conditional delete blocked by active sessions.
var ErrRepositoryActiveTaskSessions = errors.New("repository has active task sessions")

// ErrWorkflowStepRoutingConflict reports that a move's validated step agent
// choice no longer matches the task, workflow, step, or saved choice rows at
// commit time. The task, saved map, and destination queue stay unchanged.
var ErrWorkflowStepRoutingConflict = errors.New("workflow step routing changed while validating")

// ErrAgentSubscriptionTargetUnavailable reports a stale or ended admission target.
var ErrAgentSubscriptionTargetUnavailable = errors.New("subscription target unavailable")
