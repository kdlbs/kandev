package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/taskdependencies"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// Task dependencies ("task B is blocked by task A") are peer-to-peer edges,
// distinct from the parent/child subtask hierarchy: a subtask means "part of",
// a dependency means "not until". Edges live in task_blockers and are read
// through BlockerRepository.
//
// Blocked state is DERIVED on every read, never stored. A denormalized
// is_blocked column would be read by the auto-start gate, and a stale value
// there would launch work whose predecessor never ran — the one failure this
// feature exists to prevent.

// Dependency resolution verdicts for a single predecessor.
const (
	// DependencyResolved means the predecessor finished successfully.
	DependencyResolved = "resolved"
	// DependencyFailed means the predecessor reached a terminal state that is
	// not success. It never resolves the edge.
	DependencyFailed = "failed"
	// DependencyPending means the predecessor has not finished. Archival
	// alone does not change whether the predecessor finished successfully.
	DependencyPending = "pending"
	// dependencyMissing marks an edge whose predecessor row is gone. Internal
	// only: such edges are dropped from the projection rather than reported.
	dependencyMissing = "missing"
)

// Blocked reasons reported on the task payload.
const (
	// BlockedReasonPending — at least one predecessor is unfinished.
	BlockedReasonPending = "pending"
	// BlockedReasonFailed — no predecessor is unfinished and at least one
	// failed, so the chain has halted and needs human action.
	BlockedReasonFailed = "failed"
	// BlockedReasonUnknown — the dependency store could not be read. The gate
	// fails closed: unknown counts as blocked.
	BlockedReasonUnknown = "unknown"
)

// dependencyCycleWalkLimit bounds the BFS in checkDependencyCycle. A walk that
// exceeds it rejects the edge rather than accepting an unverified one.
const dependencyCycleWalkLimit = 1000

const (
	maxTaskDependencyCount    = 512
	maxTaskDependencyIDLength = 128
)

// DependencyRef is one end of a dependency edge, carrying enough detail for the
// dependency chip to render without fetching each related task.
type DependencyRef struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	State       v1.TaskState `json:"state"`
	Status      string       `json:"status,omitempty"`
	WorkspaceID string       `json:"-"`
}

// DependencyView is the derived dependency state for one task.
type DependencyView struct {
	Blocked            bool
	BlockedReason      string
	DependsOn          []DependencyRef
	Blocks             []DependencyRef
	Related            []DependencyRef
	DependsOnTruncated bool
	BlocksTruncated    bool
}

// CycleError is returned when a proposed edge would close a cycle. Path lists
// the task IDs in traversal order (A, B, C, A) so callers can render
// "A → B → C → A".
type CycleError struct {
	Path []string
}

// Error implements the error interface.
func (e *CycleError) Error() string {
	if len(e.Path) == 0 {
		return "would create a dependency cycle"
	}
	return "would create a dependency cycle: " + strings.Join(e.Path, " → ")
}

// ErrDependencyRepositoryUnavailable is returned when the dependency store is
// not wired. Callers must treat it as "cannot determine", not "not blocked".
var ErrDependencyRepositoryUnavailable = fmt.Errorf("dependency repository not configured")

// ErrInvalidDependencySet identifies malformed full-set replacement input.
// Authorization errors intentionally do not use this sentinel, so foreign
// task IDs remain indistinguishable from missing IDs.
var ErrInvalidDependencySet = errors.New("invalid dependency set")

var errDependencyCrossWorkspace = errors.New("dependency tasks must share a workspace")

// ResolveStartWhenUnblocked decides whether a create request's agent start
// should become a start-when-unblocked intent instead of an immediate launch.
//
// A create with no dependencies is never deferred by this rule. A create WITH
// dependencies defaults to deferring, because `start_agent` defaults to true and
// every automated caller passes it: launching immediately would start every step
// of an agent-built chain at once, which is precisely the collision dependencies
// exist to prevent. An explicit `start_when_unblocked: false` opts out and
// creates the edges with no launch intent at all.
func ResolveStartWhenUnblocked(req *CreateTaskRequest) bool {
	if req == nil || len(req.BlockedBy) == 0 {
		return false
	}
	if req.StartWhenUnblocked == nil {
		return true
	}
	return *req.StartWhenUnblocked
}

// validateDependencyPair resolves both ends and rejects a cross-workspace edge.
// Both tasks must exist: an edge to a missing task would leave the dependent
// blocked on something that can never complete.
func (s *Service) validateDependencyPair(ctx context.Context, taskID, dependsOnTaskID string) error {
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("resolve task: %w", err)
	}
	if task == nil {
		return fmt.Errorf("%w: %s", taskrepo.ErrTaskNotFound, taskID)
	}
	dep, err := s.tasks.GetTask(ctx, dependsOnTaskID)
	if err != nil {
		return fmt.Errorf("resolve dependency task: %w", err)
	}
	if dep == nil {
		return fmt.Errorf("%w: %s", taskrepo.ErrTaskNotFound, dependsOnTaskID)
	}
	if task.WorkspaceID != "" && dep.WorkspaceID != "" && task.WorkspaceID != dep.WorkspaceID {
		return fmt.Errorf("%w: task %s belongs to a different workspace", errDependencyCrossWorkspace, dependsOnTaskID)
	}
	return nil
}

// authorizeDependencyPair guards BOTH ends of an edge before any read or write.
//
// Both IDs are caller-supplied, so guarding only the dependent would let a
// caller link (or unlink) another user's task and infer its existence from the
// validation error. Denials surface as ErrTaskNotFound, so there is no
// existence leak.
func (s *Service) authorizeDependencyPair(ctx context.Context, taskID, dependsOnTaskID string) error {
	if err := s.authorizeTaskID(ctx, taskID); err != nil {
		return err
	}
	return s.authorizeTaskID(ctx, dependsOnTaskID)
}

// AddDependency records "taskID depends on dependsOnTaskID".
//
// This is the task-service validator for dependency edges. Self-edges,
// cross-workspace edges, and cycles of any length are rejected here. The task
// and Office mutation surfaces share the same process-wide mutation lock while
// they validate and write their respective repository adapters.
func (s *Service) AddDependency(ctx context.Context, taskID, dependsOnTaskID string) error {
	if s.blockers == nil {
		return ErrDependencyRepositoryUnavailable
	}
	if taskID == "" || dependsOnTaskID == "" {
		return fmt.Errorf("both task_id and depends_on_task_id are required")
	}
	if taskID == dependsOnTaskID {
		return fmt.Errorf("a task cannot depend on itself")
	}
	if len(dependsOnTaskID) > maxTaskDependencyIDLength {
		return fmt.Errorf("dependency task IDs cannot exceed %d characters", maxTaskDependencyIDLength)
	}
	if err := s.authorizeDependencyPair(ctx, taskID, dependsOnTaskID); err != nil {
		return err
	}
	// Serialize validate-then-insert. The cycle walk and the insert are two
	// statements, so two concurrent adds can each pass a walk that cannot yet
	// see the other's edge and commit a cycle between them, leaving both tasks
	// blocked forever. Kandev runs one backend process (see the run-scheduling
	// spec, which rules out multiple active processes), so a process-wide lock
	// is sufficient and keeps the check and the write atomic with respect to
	// each other.
	if err := s.insertDependencyEdge(ctx, taskID, dependsOnTaskID); err != nil {
		return err
	}
	// Publish OUTSIDE the lock: event delivery is synchronous, so holding the
	// lock across it would serialize every dependency mutation behind fan-out,
	// and a subscriber that called back into this method would deadlock on a
	// non-reentrant mutex.
	s.publishDependencyChange(ctx, taskID, dependsOnTaskID)
	return nil
}

// AddTaskRelationExact adds one dependency relation while preserving the
// shared workspace and cycle checks. Existing edges are a successful replay.
//
//nolint:cyclop // The relation command binds both task versions and cycle checks before insertion.
func (s *Service) AddTaskRelationExact(ctx context.Context, request ExactTaskRelationRequest) (bool, error) {
	if s.blockers == nil {
		return false, ErrDependencyRepositoryUnavailable
	}
	if request.WorkspaceID == "" || request.TaskID == "" || request.RelatedTaskID == "" {
		return false, ErrInvalidDependencySet
	}
	unlock := taskdependencies.AcquireMutationLock()
	if err := s.validateDependencyPair(ctx, request.TaskID, request.RelatedTaskID); err != nil {
		unlock()
		return false, err
	}
	task, err := s.tasks.GetTask(ctx, request.TaskID)
	if err != nil {
		unlock()
		return false, err
	}
	related, err := s.tasks.GetTask(ctx, request.RelatedTaskID)
	if err != nil {
		unlock()
		return false, err
	}
	if task.WorkspaceID != request.WorkspaceID || related.WorkspaceID != request.WorkspaceID {
		unlock()
		return false, errDependencyCrossWorkspace
	}
	if err := validateExactTaskRelationVersions(request, task, related); err != nil {
		unlock()
		return false, err
	}
	existing, err := s.blockers.ListTaskBlockers(ctx, request.TaskID)
	if err != nil {
		unlock()
		return false, err
	}
	for _, edge := range existing {
		if edge != nil && edge.BlockerTaskID == request.RelatedTaskID {
			unlock()
			return true, nil
		}
	}
	cycle, err := s.checkDependencyCycle(ctx, request.TaskID, request.RelatedTaskID)
	if err != nil {
		unlock()
		return false, err
	}
	if cycle != nil {
		unlock()
		return false, cycle
	}
	if exactRepository, ok := s.blockers.(exactTaskBlockerRepository); ok {
		_, err = exactRepository.AddTaskBlockerExact(
			ctx, request.TaskID, request.RelatedTaskID, request.WorkspaceID,
			request.ExpectedTaskResourceVersion, request.ExpectedRelatedResourceVersion, request.ClaimFence,
		)
	} else {
		err = s.createBlockerEdge(ctx, request.TaskID, request.RelatedTaskID)
	}
	unlock()
	if err != nil {
		return false, err
	}
	s.publishDependencyChange(ctx, request.TaskID, request.RelatedTaskID)
	return false, nil
}

// ReplaceDependencies replaces every direct predecessor of taskID in one
// validated operation. The complete desired set is checked before storage is
// changed, and the repository applies its edge diff in one transaction.
func (s *Service) ReplaceDependencies(ctx context.Context, taskID string, dependsOnTaskIDs []string) error {
	if s.blockers == nil {
		return ErrDependencyRepositoryUnavailable
	}
	if taskID == "" {
		return fmt.Errorf("%w: task_id is required", ErrInvalidDependencySet)
	}
	if err := s.authorizeTaskID(ctx, taskID); err != nil {
		return err
	}
	if err := validateDependencyIDs(taskID, dependsOnTaskIDs); err != nil {
		return err
	}
	for _, dependsOnTaskID := range dependsOnTaskIDs {
		if err := s.authorizeTaskID(ctx, dependsOnTaskID); err != nil {
			return err
		}
	}
	replacer, ok := s.blockers.(taskDependencyReplacer)
	if !ok {
		return ErrDependencyRepositoryUnavailable
	}
	changed, err := s.replaceDependencyEdges(ctx, taskID, dependsOnTaskIDs, replacer)
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		return nil
	}
	s.publishDependencyChange(ctx, append([]string{taskID}, changed...)...)
	return nil
}

func validateDependencyIDs(taskID string, dependsOnTaskIDs []string) error {
	if len(dependsOnTaskIDs) > maxTaskDependencyCount {
		return fmt.Errorf("%w: at most %d dependency task IDs are allowed", ErrInvalidDependencySet, maxTaskDependencyCount)
	}
	seen := make(map[string]struct{}, len(dependsOnTaskIDs))
	for _, dependsOnTaskID := range dependsOnTaskIDs {
		switch dependsOnTaskID {
		case "":
			return fmt.Errorf("%w: dependency task IDs cannot be empty", ErrInvalidDependencySet)
		case taskID:
			return fmt.Errorf("%w: a task cannot depend on itself", ErrInvalidDependencySet)
		}
		if len(dependsOnTaskID) > maxTaskDependencyIDLength {
			return fmt.Errorf("%w: dependency task IDs cannot exceed %d characters", ErrInvalidDependencySet, maxTaskDependencyIDLength)
		}
		if _, duplicate := seen[dependsOnTaskID]; duplicate {
			return fmt.Errorf("%w: dependency %s is listed more than once", ErrInvalidDependencySet, dependsOnTaskID)
		}
		seen[dependsOnTaskID] = struct{}{}
	}
	return nil
}

// replaceDependencyEdges holds the dependency lock across all reads that
// validate the graph and the repository's atomic replacement.
func (s *Service) replaceDependencyEdges(
	ctx context.Context,
	taskID string,
	dependsOnTaskIDs []string,
	replacer taskDependencyReplacer,
) ([]string, error) {
	unlock := taskdependencies.AcquireMutationLock()
	defer unlock()

	if err := s.validateReplacementSet(ctx, taskID, dependsOnTaskIDs); err != nil {
		return nil, err
	}
	existing, err := s.blockers.ListTaskBlockers(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task dependencies: %w", err)
	}
	for _, dependsOnTaskID := range dependsOnTaskIDs {
		cycle, err := s.checkDependencyCycle(ctx, taskID, dependsOnTaskID)
		if err != nil {
			return nil, fmt.Errorf("check dependency cycle: %w", err)
		}
		if cycle != nil {
			return nil, cycle
		}
	}
	changed := changedDependencyIDs(existing, dependsOnTaskIDs)
	if err := replacer.ReplaceTaskBlockers(ctx, taskID, dependsOnTaskIDs); err != nil {
		return nil, err
	}
	return changed, nil
}

func (s *Service) validateReplacementSet(ctx context.Context, taskID string, dependsOnTaskIDs []string) error {
	for _, dependsOnTaskID := range dependsOnTaskIDs {
		if err := s.validateDependencyPair(ctx, taskID, dependsOnTaskID); err != nil {
			if errors.Is(err, errDependencyCrossWorkspace) {
				return fmt.Errorf("%w: %w", ErrInvalidDependencySet, err)
			}
			return err
		}
	}
	return nil
}

// insertDependencyEdge holds the shared mutation lock across exactly the
// validate, cycle-walk and insert, and nothing else.
func (s *Service) insertDependencyEdge(ctx context.Context, taskID, dependsOnTaskID string) error {
	unlock := taskdependencies.AcquireMutationLock()
	defer unlock()
	if err := s.validateDependencyPair(ctx, taskID, dependsOnTaskID); err != nil {
		return err
	}
	if cycle, err := s.checkDependencyCycle(ctx, taskID, dependsOnTaskID); err != nil {
		return fmt.Errorf("check dependency cycle: %w", err)
	} else if cycle != nil {
		return cycle
	}
	return s.createBlockerEdge(ctx, taskID, dependsOnTaskID)
}

// RemoveDependency deletes a dependency edge. Removing an absent edge is a
// success no-op.
//
// Removing the last edge unblocks the task but deliberately does NOT consume
// its start-when-unblocked intent: that intent is consumed by dependency
// resolution, not by the absence of dependencies. A user who removes the edge
// is taking manual control.
func (s *Service) RemoveDependency(ctx context.Context, taskID, dependsOnTaskID string) error {
	if s.blockers == nil {
		return ErrDependencyRepositoryUnavailable
	}
	if err := s.authorizeDependencyPair(ctx, taskID, dependsOnTaskID); err != nil {
		return err
	}
	if err := s.deleteDependencyEdge(ctx, taskID, dependsOnTaskID); err != nil {
		return err
	}
	// Published outside the lock, for the same reason as AddDependency.
	s.publishDependencyChange(ctx, taskID, dependsOnTaskID)
	return nil
}

// RemoveTaskRelationExact removes one dependency relation. An absent edge is
// a successful replay and does not publish a duplicate change event.
//
//nolint:cyclop // The relation command binds both task versions before deleting the edge.
func (s *Service) RemoveTaskRelationExact(ctx context.Context, request ExactTaskRelationRequest) (bool, error) {
	if s.blockers == nil {
		return false, ErrDependencyRepositoryUnavailable
	}
	if request.WorkspaceID == "" || request.TaskID == "" || request.RelatedTaskID == "" {
		return false, ErrInvalidDependencySet
	}
	unlock := taskdependencies.AcquireMutationLock()
	if err := s.validateDependencyPair(ctx, request.TaskID, request.RelatedTaskID); err != nil {
		unlock()
		return false, err
	}
	task, err := s.tasks.GetTask(ctx, request.TaskID)
	if err != nil {
		unlock()
		return false, err
	}
	related, err := s.tasks.GetTask(ctx, request.RelatedTaskID)
	if err != nil {
		unlock()
		return false, err
	}
	if task.WorkspaceID != request.WorkspaceID || related.WorkspaceID != request.WorkspaceID {
		unlock()
		return false, errDependencyCrossWorkspace
	}
	if err := validateExactTaskRelationVersions(request, task, related); err != nil {
		unlock()
		return false, err
	}
	existing, err := s.blockers.ListTaskBlockers(ctx, request.TaskID)
	if err != nil {
		unlock()
		return false, err
	}
	found := false
	for _, edge := range existing {
		if edge != nil && edge.BlockerTaskID == request.RelatedTaskID {
			found = true
			break
		}
	}
	if !found {
		unlock()
		return true, nil
	}
	if exactRepository, ok := s.blockers.(exactTaskBlockerRepository); ok {
		_, err = exactRepository.RemoveTaskBlockerExact(
			ctx, request.TaskID, request.RelatedTaskID, request.WorkspaceID,
			request.ExpectedTaskResourceVersion, request.ExpectedRelatedResourceVersion, request.ClaimFence,
		)
	} else {
		err = s.blockers.DeleteTaskBlocker(ctx, request.TaskID, request.RelatedTaskID)
	}
	unlock()
	if err != nil {
		return false, err
	}
	s.publishDependencyChange(ctx, request.TaskID, request.RelatedTaskID)
	return false, nil
}

func validateExactTaskRelationVersions(request ExactTaskRelationRequest, task, related *models.Task) error {
	expectedTask, taskErr := time.Parse(time.RFC3339Nano, request.ExpectedTaskResourceVersion)
	expectedRelated, relatedErr := time.Parse(time.RFC3339Nano, request.ExpectedRelatedResourceVersion)
	if taskErr != nil || relatedErr != nil || !task.UpdatedAt.Equal(expectedTask) || !related.UpdatedAt.Equal(expectedRelated) {
		return repoerrors.ErrTaskVersionConflict
	}
	return nil
}

// deleteDependencyEdge holds the shared mutation lock across the delete only.
func (s *Service) deleteDependencyEdge(ctx context.Context, taskID, dependsOnTaskID string) error {
	unlock := taskdependencies.AcquireMutationLock()
	defer unlock()
	return s.blockers.DeleteTaskBlocker(ctx, taskID, dependsOnTaskID)
}

// publishDependencyChange emits task.updated for both ends of a mutated edge so
// every client refreshes its badge, chip and graph. Task mutations must go
// through the event publisher; walking the repository alone breaks WS-driven UI.
func (s *Service) publishDependencyChange(ctx context.Context, taskIDs ...string) {
	for _, id := range taskIDs {
		if id == "" {
			continue
		}
		task, err := s.tasks.GetTask(ctx, id)
		if err != nil || task == nil {
			continue
		}
		// Carry the recomputed projection on the event. A bare task.updated
		// omits these keys, and the client reads an omitted projection as
		// "unchanged" (it must, because most task.updated publishers are
		// lightweight) — so without them every other open board would keep a
		// stale chip and badge until a full refetch.
		s.publishTaskEventWithExtra(ctx, events.TaskUpdated, task, nil, s.dependencyEventFields(ctx, task))
	}
}

// PublishDependencyChange refreshes surviving task projections after a
// lifecycle deletion removes dependency edges.
func (s *Service) PublishDependencyChange(ctx context.Context, taskIDs ...string) {
	s.publishDependencyChange(ctx, taskIDs...)
}

// dependencyEventFields renders one task's derived projection in the wire shape
// the client's task.updated mapper reads.
func (s *Service) dependencyEventFields(ctx context.Context, task *models.Task) map[string]interface{} {
	views := s.BuildDependencyViews(ctx, []*models.Task{task})
	view := views[task.ID]
	return map[string]interface{}{
		"blocked":        view.Blocked,
		"blocked_reason": view.BlockedReason,
		"depends_on":     view.DependsOn,
		"blocks":         view.Blocks,
		"related":        view.Related,
	}
}

// checkDependencyCycle walks forward from dependsOnTaskID through existing
// edges. If any path reaches taskID, adding the edge would close a cycle, and
// the returned *CycleError carries the path for the caller to surface.
func (s *Service) checkDependencyCycle(ctx context.Context, taskID, dependsOnTaskID string) (*CycleError, error) {
	// parent[x] is the node we reached x from, so a hit can be walked back
	// into a readable path instead of only reporting "there is a cycle".
	parent := map[string]string{dependsOnTaskID: ""}
	queue := []string{dependsOnTaskID}
	walked := 0
	for len(queue) > 0 {
		if walked > dependencyCycleWalkLimit {
			return &CycleError{}, nil
		}
		current := queue[0]
		queue = queue[1:]
		walked++
		if current == taskID {
			return &CycleError{Path: buildCyclePath(parent, taskID, dependsOnTaskID)}, nil
		}
		blockers, err := s.blockers.ListTaskBlockers(ctx, current)
		if err != nil {
			return nil, err
		}
		for _, b := range blockers {
			if _, seen := parent[b.BlockerTaskID]; seen {
				continue
			}
			parent[b.BlockerTaskID] = current
			queue = append(queue, b.BlockerTaskID)
		}
	}
	return nil, nil
}

// buildCyclePath renders the discovered cycle in depends-on order, starting and
// ending at the task the new edge would block: taskID → dependsOn → … → taskID.
//
// parent[x] is the node whose blocker list contained x, so walking parent back
// from taskID yields the chain from taskID to dependsOn reversed. The proposed
// edge (taskID depends on dependsOn) closes the loop, so taskID is PREPENDED —
// the reversed chain already ends at taskID, and appending it again produced a
// duplicated final hop like "A → B → C → C" instead of "C → A → B → C".
func buildCyclePath(parent map[string]string, taskID, dependsOnTaskID string) []string {
	reverse := []string{taskID}
	for node := parent[taskID]; node != ""; node = parent[node] {
		reverse = append(reverse, node)
		if node == dependsOnTaskID {
			break
		}
	}
	path := make([]string, 0, len(reverse)+1)
	path = append(path, taskID)
	for i := len(reverse) - 1; i >= 0; i-- {
		path = append(path, reverse[i])
	}
	return path
}

// maxDependencyFanOut is the maximum number of distinct edge ends one
// derivation batch may resolve. It bounds a paginated or preview flow's query
// cost independently of the per-task display limit: many small predecessor or
// dependent lists across a page can still name thousands of distinct tasks.
const maxDependencyFanOut = 4096

// ErrDependencyFanOutExceeded is returned by BuildDependencyViewsBounded when
// a batch's distinct edge-end count exceeds maxDependencyFanOut. This is a
// refusal, not a derivation failure: it must never produce the withheld
// verdict, and callers report it as an oversized response
// (response_too_large / ResourceExhausted) before serializing any task, not
// as "blocked: true, blocked_reason: unknown".
var ErrDependencyFanOutExceeded = errors.New("dependency fan-out exceeds maximum")

// BuildDependencyViews returns derived dependency state for a batch of tasks.
//
// Batched deliberately: the Kanban board reads a whole workflow at once, so a
// per-task query would add one round trip per card to every board load.
func (s *Service) BuildDependencyViews(ctx context.Context, tasks []*models.Task) map[string]DependencyView {
	// The fan-out maximum is never enforced here: this entry point backs flows
	// that return exactly one task and the Kanban board, which paginates tasks
	// rather than distinct edge ends. BuildDependencyViewsBounded is for
	// callers that must enforce it.
	views, _ := s.buildDependencyViews(ctx, tasks, false)
	return views
}

// BuildDependencyViewsBounded is BuildDependencyViews for a paginated or
// preview flow that can return more than one task: it refuses with
// ErrDependencyFanOutExceeded when the batch's distinct edge-end count would
// exceed maxDependencyFanOut, checked before the expensive edge-end
// resolution read and before any task is serialized.
func (s *Service) BuildDependencyViewsBounded(ctx context.Context, tasks []*models.Task) (map[string]DependencyView, error) {
	return s.buildDependencyViews(ctx, tasks, true)
}

func (s *Service) buildDependencyViews(
	ctx context.Context, tasks []*models.Task, enforceFanOut bool,
) (map[string]DependencyView, error) {
	out := make(map[string]DependencyView, len(tasks))
	if len(tasks) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(tasks))
	for _, t := range tasks {
		if t != nil {
			ids = append(ids, t.ID)
		}
	}
	if s.blockers == nil {
		// No dependency store wired: unlike DependencyGate (where this means no
		// edges can exist), the projection reports the withheld verdict here,
		// because an omitted map entry reads as the zero-value DependencyView
		// (Blocked: false) — an indistinguishable, silent "not blocked".
		views := withheldDependencyViews(ids)
		if s.relations != nil {
			related, relationErr := s.relations.ListRelationsForTasks(ctx, ids)
			if relationErr != nil {
				s.logger.Warn("failed to load task relations", zap.Error(relationErr))
			} else if enforceFanOut && distinctEdgeEndCount(nil, nil, related) > maxDependencyFanOut {
				return nil, ErrDependencyFanOutExceeded
			} else if refs, refErr := s.resolveDependencyRefs(ctx, nil, nil, related); refErr != nil {
				s.logger.Warn("failed to resolve related task refs", zap.Error(refErr))
			} else {
				for _, id := range ids {
					view := views[id]
					view.Related = relatedRefs(related[id], refs)
					views[id] = view
				}
			}
		}
		return views, nil
	}
	if ctx.Err() != nil {
		return withheldDependencyViews(ids), nil
	}
	predecessors, err := s.blockers.ListBlockersForTasks(ctx, ids)
	if err != nil {
		if !isRequestCancellationError(ctx, err) {
			s.logger.Warn("failed to load task dependencies", zap.Error(err))
		}
		return withheldDependencyViews(ids), nil
	}
	if ctx.Err() != nil {
		return withheldDependencyViews(ids), nil
	}
	dependents, err := s.blockers.ListDependentsForTasks(ctx, ids)
	if err != nil {
		if !isRequestCancellationError(ctx, err) {
			s.logger.Warn("failed to load task dependents", zap.Error(err))
		}
		return withheldDependencyViews(ids), nil
	}
	if ctx.Err() != nil {
		return withheldDependencyViews(ids), nil
	}
	// Cut the dependent direction to the display limit BEFORE resolution: no
	// verdict reads a dependent's far row (dependent entries carry no
	// resolution status), and the edge order is already decidable from the
	// edge rows alone, so there is no reason to resolve title/state for an
	// end that would only be truncated away afterward.
	dependents, blocksTruncated := cutDependentsForResolution(dependents)
	var related map[string][]string
	if s.relations != nil {
		var relationErr error
		related, relationErr = s.relations.ListRelationsForTasks(ctx, ids)
		if relationErr != nil {
			s.logger.Warn("failed to load task relations", zap.Error(relationErr))
			related = nil
		}
	}
	if enforceFanOut && distinctEdgeEndCount(predecessors, dependents, related) > maxDependencyFanOut {
		return nil, ErrDependencyFanOutExceeded
	}
	refs, err := s.resolveDependencyRefs(ctx, predecessors, dependents, related)
	if err != nil {
		if !isRequestCancellationError(ctx, err) {
			s.logger.Warn("failed to resolve dependency edge ends", zap.Error(err))
		}
		return withheldDependencyViews(ids), nil
	}
	if ctx.Err() != nil {
		return withheldDependencyViews(ids), nil
	}
	for _, id := range ids {
		view := buildDependencyView(refs, predecessors[id], dependents[id], blocksTruncated[id])
		view.Related = relatedRefs(related[id], refs)
		out[id] = view
	}
	return out, nil
}

// distinctEdgeEndCount returns the number of distinct task ids named on either
// side of any displayed edge, mirroring the union resolveDependencyRefs reads.
func distinctEdgeEndCount(predecessors, dependents, related map[string][]string) int {
	seen := map[string]struct{}{}
	for _, group := range []map[string][]string{predecessors, dependents, related} {
		for _, ids := range group {
			for _, id := range ids {
				seen[id] = struct{}{}
			}
		}
	}
	return len(seen)
}

// cutDependentsForResolution caps each task's dependent id list to
// maxTaskDependencyCount, preserving edge order, and reports which tasks were
// cut so the truncation flag survives to the derived view.
func cutDependentsForResolution(dependents map[string][]string) (map[string][]string, map[string]bool) {
	truncated := make(map[string]bool, len(dependents))
	cut := make(map[string][]string, len(dependents))
	for id, depIDs := range dependents {
		if len(depIDs) > maxTaskDependencyCount {
			cut[id] = depIDs[:maxTaskDependencyCount]
			truncated[id] = true
		} else {
			cut[id] = depIDs
		}
	}
	return cut, truncated
}

// withheldDependencyViews reports the fail-closed verdict for every id: a
// derivation step could not be completed, so every task in the batch is
// blocked with an unknown reason rather than silently reporting "not
// blocked" for the ones an empty map would otherwise omit.
func withheldDependencyViews(ids []string) map[string]DependencyView {
	out := make(map[string]DependencyView, len(ids))
	for _, id := range ids {
		out[id] = DependencyView{Blocked: true, BlockedReason: BlockedReasonUnknown}
	}
	return out
}

// resolveDependencyRefs loads title/state for every task named on either side
// of any edge in the batch, in one query. A read failure here fails the whole
// batch closed: a derivation step that cannot complete blocks every task in
// the batch, not just the tasks whose edges could not resolve.
func (s *Service) resolveDependencyRefs(
	ctx context.Context, predecessors, dependents, related map[string][]string,
) (map[string]DependencyRef, error) {
	seen := map[string]struct{}{}
	for _, group := range []map[string][]string{predecessors, dependents, related} {
		for _, ids := range group {
			for _, id := range ids {
				seen[id] = struct{}{}
			}
		}
	}
	refs := make(map[string]DependencyRef, len(seen))
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	// One batched read: a board payload references every edge on every card, so
	// a per-edge query turned one board load into N round trips.
	found, err := s.tasks.GetTasksByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*models.Task, len(found))
	for _, task := range found {
		if task != nil {
			byID[task.ID] = task
		}
	}
	for _, id := range ids {
		task := byID[id]
		if task == nil {
			// Absent row: a deleted predecessor/dependent, i.e. a dangling edge
			// left behind by a failed cleanup. It must not block forever.
			refs[id] = DependencyRef{ID: id, Status: dependencyMissing}
			continue
		}
		refs[id] = DependencyRef{
			ID:          id,
			Title:       task.Title,
			State:       task.State,
			Status:      DependencyStatusForTask(task),
			WorkspaceID: task.WorkspaceID,
		}
	}
	return refs, nil
}

// relatedRefs resolves non-blocking "related" edge ends to the same
// id/title/state shape the depends-on and blocks lists use, so the frontend
// has one consumer contract for every edge kind. A related edge carries no
// resolution verdict, so Status is always cleared; a dangling edge to a
// deleted task is dropped rather than rendered as a blank link.
func relatedRefs(ids []string, refs map[string]DependencyRef) []DependencyRef {
	if len(ids) == 0 {
		return nil
	}
	out := make([]DependencyRef, 0, len(ids))
	for _, id := range ids {
		ref := refs[id]
		if ref.Status == dependencyMissing {
			continue
		}
		ref.Status = ""
		out = append(out, ref)
	}
	return out
}

// buildDependencyView derives blocked/reason plus both edge lists for one
// task. dependentsTruncated carries forward the pre-resolution cut already
// applied to dependentIDs, so the flag survives even when the dangling-edge
// drop below leaves the displayed list shorter than the limit.
func buildDependencyView(
	refs map[string]DependencyRef, predecessorIDs, dependentIDs []string, dependentsTruncated bool,
) DependencyView {
	view := DependencyView{
		DependsOn:       make([]DependencyRef, 0, len(predecessorIDs)),
		Blocks:          make([]DependencyRef, 0, len(dependentIDs)),
		BlocksTruncated: dependentsTruncated,
	}
	tally := dependencyTally{}
	for _, id := range predecessorIDs {
		ref := refs[id]
		if ref.ID == "" {
			ref = DependencyRef{ID: id, Status: DependencyPending}
		}
		if ref.Status == dependencyMissing {
			// Dangling edge to a deleted task: not shown and not counted, so a
			// failed cleanup cannot block a dependent forever.
			continue
		}
		// The predecessor direction is resolved in full so the verdict can
		// account for every predecessor, but the displayed list is cut to the
		// same limit as the dependent direction, keeping the first entries in
		// edge order.
		if len(view.DependsOn) < maxTaskDependencyCount {
			view.DependsOn = append(view.DependsOn, ref)
		} else {
			view.DependsOnTruncated = true
		}
		tally.add(ref.Status)
	}
	for _, id := range dependentIDs {
		ref := refs[id]
		if ref.ID == "" {
			ref = DependencyRef{ID: id, Status: DependencyPending}
		}
		if ref.Status == dependencyMissing {
			// Dangling edge to a deleted task: dropped from both directions, not
			// just the predecessor side, so a removed dependent cannot leave a
			// stale entry in the board's blocks list.
			continue
		}
		view.Blocks = append(view.Blocks, ref)
	}
	view.Blocked, view.BlockedReason = tally.verdict()
	return view
}

// DependencyStatusForTask classifies one predecessor.
//
// Resolution requires SUCCESS. This is deliberately stricter than the
// on_children_completed trigger, which counts FAILED as terminal: a chain must
// never proceed on a failed step. Archival does not change the persisted
// outcome: an archived completed predecessor remains resolved.
func DependencyStatusForTask(task *models.Task) string {
	if task == nil {
		return DependencyPending
	}
	switch task.State {
	case v1.TaskStateCompleted:
		return DependencyResolved
	case v1.TaskStateFailed, v1.TaskStateCancelled:
		return DependencyFailed
	default:
		return DependencyPending
	}
}

// DependencyGate reports whether taskID may be started by an automated path.
//
// Returns blocked=true on ANY read error. The gate fails closed on purpose:
// failing open would launch work whose predecessor may not have run.
func (s *Service) DependencyGate(ctx context.Context, taskID string) (blocked bool, reason string, err error) {
	if s.blockers == nil {
		// No dependency store wired means no edges can exist, so nothing is
		// blocked. This is not a read failure.
		return false, "", nil
	}
	blockers, listErr := s.blockers.ListTaskBlockers(ctx, taskID)
	if listErr != nil {
		return true, BlockedReasonUnknown, listErr
	}
	if len(blockers) == 0 {
		return false, "", nil
	}
	tally := dependencyTally{}
	for _, b := range blockers {
		predecessor, getErr := s.tasks.GetTask(ctx, b.BlockerTaskID)
		if getErr != nil && !errors.Is(getErr, taskrepo.ErrTaskNotFound) {
			return true, BlockedReasonUnknown, getErr
		}
		if predecessor == nil {
			// The predecessor row is genuinely gone: this is a dangling edge
			// left behind when delete-time cleanup failed. Counting it as
			// pending would block the dependent forever, since a deleted task
			// can never reach a terminal state. A deleted predecessor is
			// specified to unblock (without firing a launch intent), so ignore
			// the edge and prune it opportunistically.
			//
			// This is NOT the fail-open case: a read ERROR above still fails
			// closed. Only a confirmed-absent row is ignored.
			s.pruneDanglingEdge(ctx, taskID, b.BlockerTaskID)
			continue
		}
		tally.add(DependencyStatusForTask(predecessor))
	}
	blocked, reason = tally.verdict()
	return blocked, reason, nil
}

// dependencyTally accumulates predecessor verdicts and applies the single
// precedence rule. The gate and the derived projection both use it: two copies
// of "pending wins over failed" could drift, and the fail-closed behaviour is
// exactly the thing that must not.
type dependencyTally struct {
	anyPending bool
	anyFailed  bool
}

func (d *dependencyTally) add(status string) {
	switch status {
	case DependencyFailed:
		d.anyFailed = true
	case DependencyResolved, dependencyMissing:
		// Resolved satisfies the edge; missing is a dangling edge that is
		// dropped entirely, so neither blocks.
	default:
		d.anyPending = true
	}
}

func (d *dependencyTally) verdict() (bool, string) {
	switch {
	case d.anyPending:
		return true, BlockedReasonPending
	case d.anyFailed:
		return true, BlockedReasonFailed
	}
	return false, ""
}

// PendingDependencyLaunch is a task that will start on its own once its
// dependencies resolve.
type PendingDependencyLaunch struct {
	TaskID         string
	WorkflowStepID string
}

// ListPendingDependencyLaunches returns every non-archived task that has
// dependency edges AND a start-when-unblocked intent.
//
// Backs the orchestrator's startup sweep: task.dependencies_resolved is
// in-memory and is not replayed, so a restart between a predecessor completing
// and its dependent launching would otherwise stall the chain silently. Scoped
// by "has edges" so the sweep is bounded by pending chain steps, not the board.
func (s *Service) ListPendingDependencyLaunches(ctx context.Context) ([]PendingDependencyLaunch, error) {
	if s.blockers == nil {
		return nil, nil
	}
	lister, ok := s.blockers.(dependentTaskLister)
	if !ok {
		return nil, nil
	}
	ids, err := lister.ListTasksWithDependencies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PendingDependencyLaunch, 0, len(ids))
	for _, id := range ids {
		task, err := s.tasks.GetTask(ctx, id)
		if err != nil || task == nil || task.ArchivedAt != nil || task.IsEphemeral {
			continue
		}
		if !HasStartWhenUnblockedIntent(task) {
			continue
		}
		out = append(out, PendingDependencyLaunch{TaskID: task.ID, WorkflowStepID: task.WorkflowStepID})
	}
	return out, nil
}

// dependentTaskLister is the optional "which tasks have edges" read, kept off
// BlockerRepository so existing test doubles keep compiling.
type dependentTaskLister interface {
	ListTasksWithDependencies(ctx context.Context) ([]string, error)
}

// HasStartWhenUnblockedIntent reports whether the task's deferred launch intent
// belongs to a dependency chain rather than to WIP overflow.
//
// Thin re-export of the models helper so the orchestrator, the DTO layer and
// this service cannot drift on what counts as a chain intent.
func HasStartWhenUnblockedIntent(task *models.Task) bool {
	return models.HasStartWhenUnblockedIntent(task)
}

// pruneDanglingEdge removes an edge whose predecessor row no longer exists.
//
// Best-effort and non-fatal: the caller has already decided to ignore the edge,
// so a failed prune only means the next read prunes it again.
func (s *Service) pruneDanglingEdge(ctx context.Context, taskID, missingTaskID string) {
	if s.blockers == nil {
		return
	}
	unlock := taskdependencies.AcquireMutationLock()
	defer unlock()
	if err := s.blockers.DeleteTaskBlocker(ctx, taskID, missingTaskID); err != nil {
		s.logger.Warn("failed to prune dangling dependency edge",
			zap.String("task_id", taskID),
			zap.String("missing_task_id", missingTaskID),
			zap.Error(err))
	}
}

// ListDependentTaskIDs returns the tasks directly blocked by taskID.
func (s *Service) ListDependentTaskIDs(ctx context.Context, taskID string) ([]string, error) {
	if s.blockers == nil {
		return nil, ErrDependencyRepositoryUnavailable
	}
	return s.blockers.ListTasksBlockedBy(ctx, taskID)
}

// deleteDependencyEdgesForTask removes both directions of every edge touching
// taskID. task_blockers predates the tasks foreign key, so nothing cascades.
func (s *Service) deleteDependencyEdgesForTask(ctx context.Context, taskID string) {
	var related []string
	if s.relations != nil {
		var err error
		related, err = s.relations.ListRelationsForTask(ctx, taskID)
		if err != nil {
			s.logger.Warn("failed to list related tasks before edge cleanup",
				zap.String("task_id", taskID), zap.Error(err))
		}
		if err := s.relations.RemoveRelationsForTask(ctx, taskID); err != nil {
			s.logger.Warn("failed to clean up task relations",
				zap.String("task_id", taskID), zap.Error(err))
		}
	}
	refreshIDs := append([]string(nil), related...)
	if s.blockers == nil {
		s.publishDependencyChange(ctx, refreshIDs...)
		return
	}
	cleaner, ok := s.blockers.(taskDependencyCleaner)
	if !ok {
		s.publishDependencyChange(ctx, refreshIDs...)
		return
	}
	var dependents, blockers []string
	var cleanupErr error
	func() {
		unlock := taskdependencies.AcquireMutationLock()
		defer unlock()
		var err error
		dependents, err = s.blockers.ListTasksBlockedBy(ctx, taskID)
		if err != nil {
			s.logger.Warn("failed to list dependents before edge cleanup",
				zap.String("task_id", taskID), zap.Error(err))
		}
		predecessors, err := s.blockers.ListBlockersForTasks(ctx, []string{taskID})
		if err != nil {
			s.logger.Warn("failed to list blockers before edge cleanup",
				zap.String("task_id", taskID), zap.Error(err))
		} else {
			blockers = append(blockers, predecessors[taskID]...)
		}
		cleanupErr = cleaner.DeleteTaskBlockersForTask(ctx, taskID)
	}()
	if cleanupErr != nil {
		s.logger.Warn("failed to clean up dependency edges for deleted task",
			zap.String("task_id", taskID), zap.Error(cleanupErr))
	}
	// Dependents may now be unblocked, and blockers may have lost a
	// dependent. Refresh both surviving sides without auto-starting anything.
	refreshIDs = append(refreshIDs, dependents...)
	refreshIDs = append(refreshIDs, blockers...)
	s.publishDependencyChange(ctx, refreshIDs...)
}
