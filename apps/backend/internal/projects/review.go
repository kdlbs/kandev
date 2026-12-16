package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	maxReportSummaryRunes = 65536
	maxReportArtifacts    = 100
	maxArtifactPathRunes  = 4096
	maxSubmissionIDRunes  = 200
)

type projectSessionReader interface {
	GetPrimarySession(context.Context, string) (*models.TaskSession, error)
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
	ListTaskSessions(context.Context, string) ([]*models.TaskSession, error)
}

type projectTurnReader interface {
	GetActiveTurn(context.Context, string) (*models.Turn, error)
	GetTurn(context.Context, string) (*models.Turn, error)
}

type projectPendingInputChecker interface {
	ProjectWorkerHasPendingInput(context.Context, string) (bool, error)
}

type projectWorkerMessenger interface {
	MessageProjectWorker(context.Context, string, string, string, map[string]interface{}) (string, error)
}

type projectWorkerActionMessenger interface {
	QueueProjectWorkerMessage(context.Context, string, string, string, string, map[string]interface{}) error
	DrainProjectWorkerMessage(context.Context, string) error
}

type projectQuestionMessageUpdater interface {
	UpdateMessage(context.Context, *models.Message) error
}

// SubmitWorkerReport records one worker-authored submission and enqueues its
// delivery to the project coordinator. The worker identity and turn are bound
// by the authenticated caller/session.
func (s *Service) SubmitWorkerReport(
	ctx context.Context,
	workerTaskID, sessionID string,
	req WorkerReportRequest,
) (*WorkerReportResult, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := validateWorkerReportRequest(req); err != nil {
		return nil, err
	}
	task, project, turnID, err := s.authorizeReportSubmission(ctx, workerTaskID, sessionID)
	if err != nil {
		return nil, err
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	review, err := s.ensureWorkerReview(ctx, project.ID, task.ID)
	if err != nil {
		return nil, err
	}
	if result, found, err := s.existingWorkerReportResult(ctx, task.ID, review.Generation, turnID, req); found || err != nil {
		return result, err
	}
	review, err = s.store.GetReview(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	return s.createWorkerReport(ctx, task, project, review.Generation, turnID, req)
}

func (s *Service) authorizeReportSubmission(ctx context.Context, workerTaskID, sessionID string) (*models.Task, *Project, string, error) {
	task, project, err := s.workerTaskAndProject(ctx, workerTaskID)
	if err != nil {
		return nil, nil, "", err
	}
	if project.ArchivedAt != nil || task.WorkspaceID != project.WorkspaceID || task.AgentProjectID != project.ID {
		return nil, nil, "", ErrInvalidProject
	}
	if err := s.authorizeWorkerSession(ctx, task.ID, sessionID); err != nil {
		return nil, nil, "", err
	}
	turnID, err := s.resolveActiveWorkerTurn(ctx, task.ID, sessionID)
	if err != nil {
		return nil, nil, "", err
	}
	return task, project, turnID, nil
}

func (s *Service) existingWorkerReportResult(ctx context.Context, taskID string, generation int64, turnID string, req WorkerReportRequest) (*WorkerReportResult, bool, error) {
	existing, err := s.store.GetReportBySubmission(ctx, taskID, generation, req.SubmissionID)
	if errors.Is(err, ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if existing.TurnID != turnID || existing.Summary != req.Summary || !sameStringSlice(existing.Artifacts, req.Artifacts) {
		return nil, true, ErrReportConflict
	}
	result, err := s.reportResultFor(ctx, existing)
	return result, true, err
}

func (s *Service) createWorkerReport(ctx context.Context, task *models.Task, project *Project, generation int64, turnID string, req WorkerReportRequest) (*WorkerReportResult, error) {
	report := &WorkerReport{
		ID: uuid.NewString(), WorkerTaskID: task.ID, ProjectID: project.ID,
		Generation: generation, TurnID: turnID, SubmissionID: req.SubmissionID,
		Summary: req.Summary, Artifacts: append([]string{}, req.Artifacts...), CreatedAt: nowMillis(),
	}
	prompt := formatWorkerReportPrompt(task, generation, req)
	event := &ProjectWorkerEvent{
		ID: uuid.NewString(), ProjectID: project.ID, Kind: EventKindReport, SourceID: report.ID,
		Delivery: ReportDeliveryPending, PayloadJSON: mustJSON(map[string]interface{}{
			"worker_task_id": task.ID, "report_id": report.ID, "generation": generation,
			"prompt": prompt,
		}),
	}
	if err := s.store.InsertReportAndEvent(ctx, report, event); err != nil {
		if result, found, lookupErr := s.existingWorkerReportResult(ctx, task.ID, generation, report.TurnID, req); found || lookupErr != nil {
			return result, lookupErr
		}
		return nil, err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	s.flushProjectEvents(ctx, project.ID, true)
	return s.reportResultFor(ctx, report)
}

func validateWorkerReportRequest(req WorkerReportRequest) error {
	req.SubmissionID = strings.TrimSpace(req.SubmissionID)
	if req.SubmissionID == "" || len([]rune(req.SubmissionID)) > maxSubmissionIDRunes {
		return fmt.Errorf("%w: submission_id is required", ErrInvalidWorkerRequest)
	}
	if strings.TrimSpace(req.Summary) == "" || len([]rune(req.Summary)) > maxReportSummaryRunes {
		return fmt.Errorf("%w: summary is required and must be bounded", ErrInvalidWorkerRequest)
	}
	if len(req.Artifacts) > maxReportArtifacts {
		return fmt.Errorf("%w: too many artifacts", ErrInvalidWorkerRequest)
	}
	for _, artifact := range req.Artifacts {
		if strings.TrimSpace(artifact) == "" || len([]rune(artifact)) > maxArtifactPathRunes || strings.ContainsRune(artifact, 0) {
			return fmt.Errorf("%w: invalid artifact reference", ErrInvalidWorkerRequest)
		}
	}
	return nil
}

func (s *Service) workerTaskAndProject(ctx context.Context, workerTaskID string) (*models.Task, *Project, error) {
	if strings.TrimSpace(workerTaskID) == "" {
		return nil, nil, ErrInvalidProject
	}
	task, err := s.tasks.GetTask(ctx, workerTaskID)
	if err != nil || task == nil || task.AgentProjectID == "" || task.ParentID == "" || task.AgentProjectTier == models.AgentProjectTierCoordinator {
		return nil, nil, ErrInvalidProject
	}
	project, err := s.store.Get(ctx, task.WorkspaceID, task.AgentProjectID)
	if err != nil || project.MainTaskID != task.ParentID {
		return nil, nil, ErrInvalidProject
	}
	return task, project, nil
}

func (s *Service) authorizeWorkerSession(ctx context.Context, taskID, sessionID string) error {
	if sessionID == "" {
		return ErrInvalidWorkerRequest
	}
	reader, ok := s.tasks.(interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
	})
	if !ok {
		return nil
	}
	session, err := reader.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != taskID {
		return ErrInvalidWorkerRequest
	}
	return nil
}

func (s *Service) resolveActiveWorkerTurn(ctx context.Context, taskID, sessionID string) (string, error) {
	if reader, ok := s.tasks.(projectTurnReader); ok {
		turn, err := reader.GetActiveTurn(ctx, sessionID)
		if err != nil || turn == nil || turn.ID == "" {
			return "", fmt.Errorf("%w: active worker turn is required", ErrInvalidWorkerRequest)
		}
		return turn.ID, nil
	}
	if _, ok := s.tasks.(projectSessionReader); ok {
		return "", fmt.Errorf("%w: active worker turn is unavailable", ErrInvalidWorkerRequest)
	}
	// Focused service fixtures may not provide turn storage. Bind the turn to
	// the caller session identity so report readiness still has a stable key.
	return sessionID, nil
}

func (s *Service) ensureWorkerReview(ctx context.Context, projectID, workerTaskID string) (*WorkerReview, error) {
	review, err := s.store.GetReview(ctx, workerTaskID)
	if err == nil {
		return review, nil
	}
	if !errors.Is(err, ErrWorkerNotFound) {
		return nil, err
	}
	review = defaultWorkerReview(projectID, workerTaskID)
	if err := s.store.EnsureReview(ctx, *review); err != nil {
		return nil, err
	}
	return s.store.GetReview(ctx, workerTaskID)
}

func defaultWorkerReview(projectID, workerTaskID string) *WorkerReview {
	return &WorkerReview{
		WorkerTaskID: workerTaskID, ProjectID: projectID, Generation: 1,
		State: WorkerStateWorking, UpdatedAt: nowMillis(),
	}
}

func (s *Service) reportResultFor(ctx context.Context, report *WorkerReport) (*WorkerReportResult, error) {
	delivery := ReportDeliveryPending
	if event, err := s.store.GetEventBySource(ctx, EventKindReport, report.ID); err == nil {
		delivery = event.Delivery
		if delivery == "" || delivery == "expired" {
			delivery = ReportDeliveryPending
		}
	}
	return &WorkerReportResult{ReportID: report.ID, Generation: report.Generation, Delivery: delivery}, nil
}

func formatWorkerReportPrompt(task *models.Task, generation int64, req WorkerReportRequest) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Project worker %s (%s) submitted report for generation %d.\n\n%s\n\nSubmission: %s", task.Title, task.ID, generation, strings.TrimSpace(req.Summary), req.SubmissionID)
	if len(req.Artifacts) > 0 {
		b.WriteString("\n\nArtifacts:\n")
		for _, artifact := range req.Artifacts {
			b.WriteString("- ")
			b.WriteString(artifact)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func mustJSON(value interface{}) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func sameStringSlice(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

// MarkWorkerReportReady advances a worker to reviewable when its latest report
// belongs to a successfully completed turn. Called after a turn completion.
func (s *Service) MarkWorkerReportReady(ctx context.Context, sessionID, turnID string) error {
	if s == nil || !s.enabled {
		return nil
	}
	session, task, eligible, err := s.workerReportReadyTarget(ctx, sessionID)
	if err != nil || !eligible {
		return nil
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	return s.markLatestWorkerReportReady(ctx, task, session, turnID)
}

func (s *Service) workerReportReadyTarget(ctx context.Context, sessionID string) (*models.TaskSession, *models.Task, bool, error) {
	reader, ok := s.tasks.(projectSessionReader)
	if !ok {
		return nil, nil, false, nil
	}
	session, err := reader.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return nil, nil, false, err
	}
	task, err := s.tasks.GetTask(ctx, session.TaskID)
	if err != nil || task == nil || task.AgentProjectID == "" || task.ParentID == "" {
		return nil, nil, false, err
	}
	return session, task, true, nil
}

func (s *Service) markLatestWorkerReportReady(ctx context.Context, task *models.Task, session *models.TaskSession, turnID string) error {
	review, err := s.store.GetReview(ctx, task.ID)
	if err != nil {
		return nil
	}
	if !s.latestReportCanBecomeReviewable(ctx, review, session, turnID) {
		return nil
	}
	review.State = WorkerStateReviewable
	review.BlockedReason = ""
	if err := s.store.UpdateReview(ctx, review); err != nil {
		return err
	}
	if project, err := s.store.Get(ctx, task.WorkspaceID, task.AgentProjectID); err == nil {
		s.publishProjectChanged(ctx, project, task.ID)
	}
	return nil
}

func (s *Service) latestReportCanBecomeReviewable(ctx context.Context, review *WorkerReview, session *models.TaskSession, turnID string) bool {
	if review.State != WorkerStateWorking || review.LatestReportID == "" ||
		session.State == models.TaskSessionStateFailed || session.State == models.TaskSessionStateCancelled {
		return false
	}
	report, err := s.store.GetReport(ctx, review.LatestReportID)
	return err == nil && report.Generation == review.Generation && report.TurnID == turnID && s.completedWorkerTurnIsReady(ctx, turnID)
}

func (s *Service) completedWorkerTurnIsReady(ctx context.Context, turnID string) bool {
	turnReader, ok := s.tasks.(projectTurnReader)
	if !ok {
		return true
	}
	turn, err := turnReader.GetTurn(ctx, turnID)
	return err == nil && turn != nil && turn.CompletedAt != nil && !turnFailed(turn)
}

func turnFailed(turn *models.Turn) bool {
	if turn == nil || turn.Metadata == nil {
		return false
	}
	for _, key := range []string{"error", "failed", "cancelled", "canceled", "outcome"} {
		if value, ok := turn.Metadata[key]; ok && value != nil && value != false && value != "" && value != "success" && value != "completed" {
			return true
		}
	}
	return false
}

// WorkerHistory returns accepted handoffs in stable order.
func (s *Service) WorkerHistory(ctx context.Context, workspaceID, projectID, cursor string, limit int) ([]HistoryItem, string, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, "", err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, "", err
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return nil, "", err
	}
	return s.store.ListHistory(ctx, projectID, cursor, limit)
}
