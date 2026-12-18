package projects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

// WorkerActionPayload returns a stable hash for action idempotency.
func workerActionPayloadHash(action string, req WorkerActionRequest) string {
	data := mustJSON(map[string]interface{}{
		"action": action, "worker": req.WorkerTaskID, "report": req.ReportID,
		"generation": req.Generation, "message": req.Message,
	})
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func (s *Service) recordedWorkerAction(ctx context.Context, workerTaskID string, req WorkerActionRequest, action string, decode func([]byte) (*WorkerView, error)) (*WorkerView, bool, error) {
	if strings.TrimSpace(req.RequestID) == "" {
		return nil, false, fmt.Errorf("%w: request_id is required", ErrInvalidWorkerRequest)
	}
	hash := workerActionPayloadHash(action, req)
	storedHash, resultJSON, found, err := s.store.GetWorkerAction(ctx, workerTaskID, req.RequestID)
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}
	if storedHash != hash {
		return nil, false, ErrActionConflict
	}
	view, err := decode([]byte(resultJSON))
	if err != nil {
		return nil, true, err
	}
	return view, true, nil
}

func decodeWorkerViewJSON(data []byte) (*WorkerView, error) {
	var view WorkerView
	if err := json.Unmarshal(data, &view); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *Service) storeWorkerAction(ctx context.Context, workerTaskID string, req WorkerActionRequest, action string, view *WorkerView) error {
	encoded, err := json.Marshal(view)
	if err != nil {
		return err
	}
	return s.store.RecordWorkerAction(ctx, workerTaskID, req.RequestID, workerActionPayloadHash(action, req), string(encoded))
}

func workerMessageActionPayloadHash(workerTaskID, message string) string {
	data := mustJSON(map[string]string{"action": workerMessageAction, "worker": workerTaskID, "message": message})
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func workerActionClientQueueID(action, workerTaskID, requestID string) string {
	sum := sha256.Sum256([]byte(action + "\x00" + workerTaskID + "\x00" + requestID))
	return "project-action:" + hex.EncodeToString(sum[:])
}

func (s *Service) workerActionAdmission(
	ctx context.Context, coordinatorTaskID, workerTaskID, action, requestID, message string,
) (func() error, func() error) {
	clientQueueID := workerActionClientQueueID(action, workerTaskID, requestID)
	messenger, available := s.workerMessenger()
	if actionMessenger, ok := messenger.(projectWorkerActionMessenger); available && ok {
		admit := func() error {
			return actionMessenger.QueueProjectWorkerMessage(ctx, coordinatorTaskID, workerTaskID, clientQueueID, message, nil)
		}
		return admit, func() error { return actionMessenger.DrainProjectWorkerMessage(ctx, workerTaskID) }
	}
	if available {
		return func() error {
			_, err := messenger.MessageProjectWorker(ctx, coordinatorTaskID, workerTaskID, message, nil)
			return err
		}, nil
	}
	return func() error {
		return fmt.Errorf("%w: worker messenger is unavailable", ErrInvalidWorkerRequest)
	}, nil
}

// Prompt failures can synchronously complete a turn and re-enter MarkWorkerReportReady.
// Callers hold workerMu and persist the admission before dispatch.
func (s *Service) dispatchWorkerUnlocked(drain func() error) error {
	s.workerMu.Unlock()
	defer s.workerMu.Lock()
	if drain == nil {
		return nil
	}
	return drain()
}

func workerViewAfterInputAdmission(view *WorkerView, generation int64) *WorkerView {
	copyView := *view
	copyView.Generation = generation
	copyView.State = WorkerStateWorking
	copyView.ReviewState = WorkerStateWorking
	copyView.LatestReportID = nil
	copyView.LatestReportSummary = ""
	copyView.LatestReportArtifacts = nil
	copyView.BlockedReason = nil
	copyView.AllowedActions = []string{}
	return &copyView
}

func (s *Service) workerForReview(ctx context.Context, project *Project, workerTaskID string) (*models.Task, *WorkerReview, error) {
	task, err := s.tasks.GetTask(ctx, workerTaskID)
	if err != nil || task == nil || task.AgentProjectID != project.ID || task.WorkspaceID != project.WorkspaceID || task.ParentID != project.MainTaskID ||
		task.AgentProjectTier == models.AgentProjectTierCoordinator {
		return nil, nil, ErrInvalidProject
	}
	review, err := s.ensureWorkerReview(ctx, project.ID, task.ID)
	if err != nil {
		return nil, nil, err
	}
	return task, review, nil
}

func validateWorkerActionRequest(req WorkerActionRequest) error {
	if strings.TrimSpace(req.WorkerTaskID) == "" || strings.TrimSpace(req.ReportID) == "" || req.Generation <= 0 || strings.TrimSpace(req.RequestID) == "" {
		return fmt.Errorf("%w: worker_task_id, report_id, generation, and request_id are required", ErrInvalidWorkerRequest)
	}
	return nil
}

// AcceptWorkerByOperator accepts a worker revision on behalf of an authorized
// workspace operator. The project/worker membership is checked from route
// scope before any state changes.
func (s *Service) AcceptWorkerByOperator(ctx context.Context, workspaceID, projectID, workerTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	if project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	req.WorkerTaskID = workerTaskID
	return s.acceptWorker(ctx, project, req)
}

// AcceptWorkerByCoordinator accepts a worker on behalf of its direct coordinator.
func (s *Service) AcceptWorkerByCoordinator(ctx context.Context, coordinatorTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return nil, err
	}
	if project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	return s.acceptWorker(ctx, project, req)
}

func (s *Service) acceptWorker(ctx context.Context, project *Project, req WorkerActionRequest) (*WorkerView, error) {
	if project != nil && project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	if err := validateWorkerActionRequest(req); err != nil {
		return nil, err
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	task, review, err := s.workerForReview(ctx, project, req.WorkerTaskID)
	if err != nil {
		return nil, err
	}
	if view, replay, err := s.recordedWorkerAction(ctx, req.WorkerTaskID, req, ActionAccept, decodeWorkerViewJSON); err != nil || replay {
		return view, err
	}
	return s.acceptWorkerReport(ctx, project, task, review, req)
}

func (s *Service) acceptWorkerReport(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, req WorkerActionRequest) (*WorkerView, error) {
	if review.Generation != req.Generation || review.LatestReportID != req.ReportID {
		return nil, ErrStaleWorkerState
	}
	report, err := s.loadAcceptableWorkerReport(ctx, task, review, req.ReportID)
	if err != nil {
		return nil, err
	}
	archiveState := "retained"
	if review.AutoArchive {
		archiveState = workerArchivePendingHandoff
		review.State = WorkerStateArchivePending
	} else {
		review.State = WorkerStateAccepted
	}
	review.BlockedReason = ""
	if err := s.store.AcceptReport(ctx, review, report, archiveState); err != nil {
		return nil, err
	}
	s.recordAcceptedWorkerArchiveState(ctx, project, task, review, report)
	view, err := s.workerViewForID(ctx, project.ID, task.ID)
	if err != nil {
		return nil, err
	}
	if err := s.storeWorkerAction(ctx, task.ID, req, ActionAccept, view); err != nil {
		return nil, err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	return view, nil
}

const workerArchivePendingHandoff = "pending"

func (s *Service) loadAcceptableWorkerReport(ctx context.Context, task *models.Task, review *WorkerReview, reportID string) (*WorkerReport, error) {
	if review.State != WorkerStateReviewable {
		return nil, ErrReviewIneligible
	}
	report, err := s.store.GetReport(ctx, reportID)
	if err != nil || report.WorkerTaskID != task.ID || report.Generation != review.Generation {
		return nil, ErrReviewIneligible
	}
	if err := s.validateAcceptanceEligibility(ctx, task, review, report); err != nil {
		return nil, err
	}
	return report, nil
}

func (s *Service) recordAcceptedWorkerArchiveState(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, report *WorkerReport) {
	if review.AutoArchive {
		if err := s.attemptWorkerArchive(ctx, project, task, review, report); err != nil {
			// Archive preflight failure is represented on the worker state;
			// acceptance itself remains durable.
			review.State = WorkerStateArchiveBlocked
			review.BlockedReason = err.Error()
			_ = s.store.UpdateReview(ctx, review)
			_ = s.store.UpdateHandoffArchiveState(ctx, report.ID, "blocked")
		}
	}
}

func (s *Service) validateAcceptanceEligibility(ctx context.Context, task *models.Task, review *WorkerReview, report *WorkerReport) error {
	if err := s.validateWorkerParent(ctx, task); err != nil {
		return err
	}
	if err := s.validateWorkerTurn(ctx, report); err != nil {
		return err
	}
	if err := s.validateWorkerSessions(ctx, task); err != nil {
		return err
	}
	return s.validateNoPendingWorkerInput(ctx, task, review)
}

func (s *Service) validateWorkerParent(ctx context.Context, task *models.Task) error {
	if task == nil || task.ArchivedAt != nil || task.ParentID == "" {
		return ErrReviewIneligible
	}
	parent, err := s.tasks.GetTask(ctx, task.ParentID)
	if err != nil || parent == nil || parent.AgentProjectID != task.AgentProjectID ||
		parent.AgentProjectTier != models.AgentProjectTierCoordinator || parent.ArchivedAt != nil {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) validateWorkerTurn(ctx context.Context, report *WorkerReport) error {
	if report.TurnID == "" {
		return ErrReviewIneligible
	}
	turnReader, ok := s.tasks.(projectTurnReader)
	if !ok {
		return nil
	}
	turn, err := turnReader.GetTurn(ctx, report.TurnID)
	if err != nil || turn == nil || turn.CompletedAt == nil || turnFailed(turn) {
		return ErrReviewIneligible
	}
	if active, err := turnReader.GetActiveTurn(ctx, turn.TaskSessionID); err == nil && active != nil && active.ID != "" {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) validateWorkerSessions(ctx context.Context, task *models.Task) error {
	reader, ok := s.tasks.(projectSessionReader)
	if !ok {
		return nil
	}
	sessions, err := reader.ListTaskSessions(ctx, task.ID)
	if err != nil {
		return err
	}
	var latest *models.TaskSession
	for _, session := range sessions {
		if session == nil {
			continue
		}
		if session.State == models.TaskSessionStateRunning || session.State == models.TaskSessionStateStarting {
			return ErrReviewIneligible
		}
		if latest == nil || session.UpdatedAt.After(latest.UpdatedAt) {
			latest = session
		}
	}
	if latest != nil && (latest.State == models.TaskSessionStateFailed || latest.State == models.TaskSessionStateCancelled) {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) validateNoPendingWorkerInput(ctx context.Context, task *models.Task, review *WorkerReview) error {
	checker, ok := s.tasks.(projectPendingInputChecker)
	if !ok {
		return nil
	}
	pending, err := checker.ProjectWorkerHasPendingInput(ctx, task.ID)
	if err != nil {
		return err
	}
	if pending {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) workerViewForID(ctx context.Context, projectID, workerTaskID string) (*WorkerView, error) {
	task, err := s.tasks.GetTask(ctx, workerTaskID)
	if err != nil || task == nil || task.AgentProjectID != projectID {
		return nil, ErrInvalidProject
	}
	view, err := s.workerView(ctx, projectID, TaskSummary{
		ID: task.ID, Title: task.Title, State: string(task.State), ParentID: task.ParentID,
		ArchivedAt: task.ArchivedAt, UpdatedAt: task.UpdatedAt,
	})
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *Service) RequestChangesByOperator(ctx context.Context, workspaceID, projectID, workerTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	req.WorkerTaskID = workerTaskID
	return s.requestWorkerChanges(ctx, project, req)
}

func (s *Service) RequestChangesByCoordinator(ctx context.Context, coordinatorTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return nil, err
	}
	return s.requestWorkerChanges(ctx, project, req)
}

func (s *Service) requestWorkerChanges(ctx context.Context, project *Project, req WorkerActionRequest) (*WorkerView, error) {
	if project != nil && project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	if err := validateWorkerActionRequest(req); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Message) == "" {
		return nil, fmt.Errorf("%w: message is required to request changes", ErrInvalidWorkerRequest)
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	task, review, err := s.workerForReview(ctx, project, req.WorkerTaskID)
	if err != nil {
		return nil, err
	}
	if view, replay, err := s.recordedWorkerAction(ctx, req.WorkerTaskID, req, ActionRequestChanges, decodeWorkerViewJSON); err != nil || replay {
		return s.replayRequestedChanges(ctx, project, task, view, replay, err, req)
	}
	if err := validateRequestChangesReview(review, req); err != nil {
		return nil, err
	}
	return s.admitWorkerRevision(ctx, project, task, review, req)
}

func (s *Service) replayRequestedChanges(ctx context.Context, project *Project, task *models.Task, view *WorkerView, replay bool, actionErr error, req WorkerActionRequest) (*WorkerView, error) {
	if actionErr != nil || !replay {
		return view, actionErr
	}
	_, drain := s.workerActionAdmission(ctx, project.MainTaskID, task.ID, ActionRequestChanges, req.RequestID, req.Message)
	if err := s.dispatchWorkerUnlocked(drain); err != nil {
		return view, err
	}
	return view, nil
}

func validateRequestChangesReview(review *WorkerReview, req WorkerActionRequest) error {
	if review.Generation != req.Generation || review.LatestReportID != req.ReportID {
		return ErrStaleWorkerState
	}
	if review.State != WorkerStateReviewable && review.State != WorkerStateAccepted {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) admitWorkerRevision(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, req WorkerActionRequest) (*WorkerView, error) {
	view, err := s.workerViewForID(ctx, project.ID, task.ID)
	if err != nil {
		return nil, err
	}
	nextView := workerViewAfterInputAdmission(view, review.Generation+1)
	encoded, err := json.Marshal(nextView)
	if err != nil {
		return nil, err
	}
	admit, drain := s.workerActionAdmission(ctx, project.MainTaskID, task.ID, ActionRequestChanges, req.RequestID, req.Message)
	if admit != nil {
		if err := admit(); err != nil {
			return nil, err
		}
	}
	resultJSON, replay, _, err := s.store.RecordWorkerActionWithGeneration(
		ctx, review, req.RequestID, workerActionPayloadHash(ActionRequestChanges, req), string(encoded),
	)
	if err != nil {
		return nil, err
	}
	if replay {
		view, err = decodeWorkerViewJSON([]byte(resultJSON))
		if err != nil {
			return nil, err
		}
	} else {
		view = nextView
	}
	s.publishProjectChanged(ctx, project, task.ID)
	if err := s.dispatchWorkerUnlocked(drain); err != nil {
		return view, err
	}
	return view, nil
}

func (s *Service) CancelCleanupByOperator(ctx context.Context, workspaceID, projectID, workerTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	return s.cleanupActionByOperator(ctx, workspaceID, projectID, workerTaskID, req, ActionCancelCleanup)
}

func (s *Service) CancelCleanupByCoordinator(ctx context.Context, coordinatorTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return nil, err
	}
	return s.cancelWorkerCleanup(ctx, project, req)
}

func (s *Service) RetryCleanupByOperator(ctx context.Context, workspaceID, projectID, workerTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	return s.cleanupActionByOperator(ctx, workspaceID, projectID, workerTaskID, req, ActionRetryCleanup)
}

func (s *Service) RetryCleanupByCoordinator(ctx context.Context, coordinatorTaskID string, req WorkerActionRequest) (*WorkerView, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return nil, err
	}
	return s.retryWorkerCleanup(ctx, project, req)
}

func (s *Service) cleanupActionByOperator(ctx context.Context, workspaceID, projectID, workerTaskID string, req WorkerActionRequest, action string) (*WorkerView, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	if project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	req.WorkerTaskID = workerTaskID
	if action == ActionCancelCleanup {
		return s.cancelWorkerCleanup(ctx, project, req)
	}
	return s.retryWorkerCleanup(ctx, project, req)
}

func (s *Service) cancelWorkerCleanup(ctx context.Context, project *Project, req WorkerActionRequest) (*WorkerView, error) {
	if project != nil && project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	if err := validateWorkerActionRequest(req); err != nil {
		return nil, err
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	task, review, err := s.workerForReview(ctx, project, req.WorkerTaskID)
	if err != nil {
		return nil, err
	}
	if view, replay, err := s.recordedWorkerAction(ctx, req.WorkerTaskID, req, ActionCancelCleanup, decodeWorkerViewJSON); err != nil || replay {
		return view, err
	}
	if review.Generation != req.Generation || review.LatestReportID != req.ReportID {
		return nil, ErrStaleWorkerState
	}
	if review.State != WorkerStateArchivePending && review.State != WorkerStateArchiveBlocked {
		return nil, ErrStaleWorkerState
	}
	review.CleanupEpoch++
	review.State = WorkerStateAccepted
	review.BlockedReason = ""
	if err := s.store.UpdateReview(ctx, review); err != nil {
		return nil, err
	}
	_ = s.store.UpdateHandoffArchiveState(ctx, req.ReportID, "retained")
	view, err := s.workerViewForID(ctx, project.ID, task.ID)
	if err != nil {
		return nil, err
	}
	if err := s.storeWorkerAction(ctx, task.ID, req, ActionCancelCleanup, view); err != nil {
		return nil, err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	return view, nil
}

func (s *Service) retryWorkerCleanup(ctx context.Context, project *Project, req WorkerActionRequest) (*WorkerView, error) {
	if project != nil && project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	if err := validateWorkerActionRequest(req); err != nil {
		return nil, err
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	task, review, err := s.workerForReview(ctx, project, req.WorkerTaskID)
	if err != nil {
		return nil, err
	}
	if view, replay, err := s.recordedWorkerAction(ctx, req.WorkerTaskID, req, ActionRetryCleanup, decodeWorkerViewJSON); err != nil || replay {
		return view, err
	}
	if err := validateRetryCleanupReview(review, req); err != nil {
		return nil, err
	}
	report, err := s.workerHandoffReportForRetry(ctx, task, review, req.ReportID)
	if err != nil {
		return nil, err
	}
	return s.performWorkerCleanupRetry(ctx, project, task, review, report, req)
}

func validateRetryCleanupReview(review *WorkerReview, req WorkerActionRequest) error {
	if review.Generation != req.Generation || review.LatestReportID != req.ReportID {
		return ErrStaleWorkerState
	}
	if review.State != WorkerStateArchiveBlocked && review.State != WorkerStateArchivePending {
		return ErrStaleWorkerState
	}
	return nil
}

func (s *Service) workerHandoffReportForRetry(ctx context.Context, task *models.Task, review *WorkerReview, reportID string) (*WorkerReport, error) {
	report, err := s.store.GetReport(ctx, reportID)
	if err != nil || report.WorkerTaskID != task.ID || report.Generation != review.Generation {
		return nil, ErrReviewIneligible
	}
	handoff, err := s.store.GetHandoffByReport(ctx, report.ID)
	if err != nil || handoff.WorkerTaskID != task.ID || handoff.Generation != review.Generation {
		return nil, ErrReviewIneligible
	}
	return report, nil
}

func (s *Service) performWorkerCleanupRetry(ctx context.Context, project *Project, task *models.Task, review *WorkerReview, report *WorkerReport, req WorkerActionRequest) (*WorkerView, error) {
	if err := s.attemptWorkerArchive(ctx, project, task, review, report); err != nil {
		review.State = WorkerStateArchiveBlocked
		review.BlockedReason = err.Error()
		_ = s.store.UpdateReview(ctx, review)
		_ = s.store.UpdateHandoffArchiveState(ctx, report.ID, "blocked")
	}
	view, err := s.workerViewForID(ctx, project.ID, task.ID)
	if err != nil {
		return nil, err
	}
	if err := s.storeWorkerAction(ctx, task.ID, req, ActionRetryCleanup, view); err != nil {
		return nil, err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	return view, nil
}

func (s *Service) workerMessenger() (projectWorkerMessenger, bool) {
	if s == nil || s.messenger == nil {
		return nil, false
	}
	return s.messenger, true
}

// SetWorkerMessenger wires worker follow-up admission for request-changes.
func (s *Service) SetWorkerMessenger(messenger projectWorkerMessenger) {
	s.messenger = messenger
}

// PendingWorkerInput lets admission paths report pending worker input to the
// review guard.
func (s *Service) PendingWorkerInput(ctx context.Context, taskID string) (bool, error) {
	if checker, ok := s.tasks.(projectPendingInputChecker); ok {
		return checker.ProjectWorkerHasPendingInput(ctx, taskID)
	}
	return false, nil
}
