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

const projectDeliveryExpired = "expired"

// projectDeliveryQueue is the orchestrator/queue boundary used by worker
// reports and questions. Implementations must retain a durable receipt for the
// stable event ID and must not start a turn by themselves.
type projectDeliveryQueue interface {
	QueueProjectEvent(ctx context.Context, taskID, sessionID, eventID, content string, metadata map[string]interface{}) (string, error)
	DrainProjectAutoRun(ctx context.Context, sessionID string) (bool, error)
}

func (s *Service) SetDeliveryQueue(queue projectDeliveryQueue) {
	s.deliveryQueue = queue
}

func (s *Service) SetChangeBroadcaster(broadcaster func(workspaceID string, payload map[string]interface{})) {
	s.broadcaster = broadcaster
}

func (s *Service) publishProjectChanged(ctx context.Context, project *Project, workerTaskID string) {
	if s == nil || s.broadcaster == nil || project == nil {
		return
	}
	payload := map[string]interface{}{
		"workspace_id": project.WorkspaceID,
		"project_id":   project.ID,
	}
	if workerTaskID != "" {
		payload["worker_task_id"] = workerTaskID
	}
	s.broadcaster(project.WorkspaceID, payload)
}

func (s *Service) deliverPendingEvent(ctx context.Context, project *Project, event *ProjectWorkerEvent, live bool) (bool, error) {
	if event == nil {
		return false, ErrNotFound
	}
	if event.Delivery == ReportDeliveryDelivered {
		return true, nil
	}
	if project == nil {
		return false, ErrInvalidProject
	}
	if project.ArchivedAt != nil {
		return false, ErrInvalidProject
	}
	payload := map[string]interface{}{}
	_ = json.Unmarshal([]byte(event.PayloadJSON), &payload)
	prompt, _ := payload["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return false, fmt.Errorf("project event payload is missing")
	}
	workerTaskID, _ := payload["worker_task_id"].(string)
	if !s.projectEventWorkerIsCurrent(ctx, project, workerTaskID) {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, "", "", projectDeliveryExpired, "worker is no longer a direct project member")
		return false, nil
	}
	if event.Kind == EventKindQuestion && !s.projectQuestionEventIsLive(ctx, project, event, workerTaskID) {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, "", "", projectDeliveryExpired, "question is no longer pending")
		return false, nil
	}
	return s.deliverToCoordinator(ctx, project, event, live, prompt, eventMetadata(event, workerTaskID, payload))
}

func eventMetadata(event *ProjectWorkerEvent, workerTaskID string, payload map[string]interface{}) map[string]interface{} {
	metadata := map[string]interface{}{
		"project_id":         event.ProjectID,
		"project_event_id":   event.ID,
		"project_event_kind": event.Kind,
		"project_source_id":  event.SourceID,
		"project_sequence":   event.Seq,
	}
	if workerTaskID != "" {
		metadata["sender_task_id"] = workerTaskID
	}
	if workerSessionID, _ := payload["worker_session_id"].(string); workerSessionID != "" {
		metadata["sender_session_id"] = workerSessionID
	}
	if event.Kind == EventKindReport {
		metadata["project_report_id"] = event.SourceID
	} else {
		metadata["project_question_id"] = event.SourceID
	}
	if extra, ok := payload["metadata"].(map[string]interface{}); ok {
		for key, value := range extra {
			if _, exists := metadata[key]; !exists {
				metadata[key] = value
			}
		}
	}
	return metadata
}

func (s *Service) deliverToCoordinator(ctx context.Context, project *Project, event *ProjectWorkerEvent, live bool, prompt string, metadata map[string]interface{}) (bool, error) {
	sessionReader, ok := s.tasks.(projectSessionReader)
	if !ok {
		return false, nil
	}
	coordinatorSession, err := sessionReader.GetPrimarySession(ctx, project.MainTaskID)
	if err != nil || coordinatorSession == nil {
		return false, fmt.Errorf("coordinator session is unavailable")
	}
	if coordinatorSession.TaskID != project.MainTaskID {
		return false, fmt.Errorf("coordinator session does not match project membership")
	}
	if s.deliveryQueue == nil {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, ReportDeliveryPending, "delivery queue is unavailable")
		return false, nil
	}
	if event.SessionID != "" && event.SessionID != coordinatorSession.ID {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, projectDeliveryExpired, "coordinator session was replaced")
		return false, nil
	}
	if event.Incarnation != "" && event.Incarnation != coordinatorSession.QueueIncarnationID {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, projectDeliveryExpired, "coordinator session was replaced")
		return false, nil
	}
	return s.queueCoordinatorEvent(ctx, coordinatorSession, event, live, prompt, metadata)
}

func (s *Service) queueCoordinatorEvent(ctx context.Context, coordinatorSession *models.TaskSession, event *ProjectWorkerEvent, live bool, prompt string, metadata map[string]interface{}) (bool, error) {
	receiptMessageID, consumedAt, receiptErr := s.store.GetQueueReceipt(ctx, event.ID)
	if receiptErr == nil && consumedAt != nil {
		_ = s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, ReportDeliveryDelivered, "")
		event.Delivery = ReportDeliveryDelivered
		return true, nil
	}
	needsAdmission := receiptErr != nil || strings.TrimSpace(receiptMessageID) == ""
	if needsAdmission {
		messageID, err := s.deliveryQueue.QueueProjectEvent(
			ctx, coordinatorSession.TaskID, coordinatorSession.ID, event.ID, prompt, metadata,
		)
		if err != nil {
			_ = s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, ReportDeliveryPending, err.Error())
			return false, err
		}
		if err := s.store.RecordQueueReceipt(ctx, event.ID, messageID, false); err != nil {
			return false, err
		}
	}
	if needsAdmission || event.Delivery != ReportDeliveryQueued {
		if err := s.store.UpdateEventDelivery(ctx, event.ID, coordinatorSession.ID, coordinatorSession.QueueIncarnationID, ReportDeliveryQueued, ""); err != nil {
			return false, err
		}
		event.Delivery = ReportDeliveryQueued
		event.SessionID = coordinatorSession.ID
		event.Incarnation = coordinatorSession.QueueIncarnationID
	}
	if live {
		// DrainQueuedMessageIfAutoRun preserves manual holds, busy turns and
		// clarification barriers. A refusal leaves the event queued for a
		// later explicit open or resume.
		_, _ = s.deliveryQueue.DrainProjectAutoRun(ctx, coordinatorSession.ID)
	}
	return true, nil
}

func (s *Service) projectEventWorkerIsCurrent(ctx context.Context, project *Project, workerTaskID string) bool {
	if strings.TrimSpace(workerTaskID) == "" {
		return false
	}
	task, err := s.tasks.GetTask(ctx, workerTaskID)
	if err != nil || task == nil || task.AgentProjectID != project.ID || task.ParentID != project.MainTaskID {
		return false
	}
	return task.AgentProjectTier != models.AgentProjectTierCoordinator
}

func (s *Service) projectQuestionEventIsLive(ctx context.Context, project *Project, event *ProjectWorkerEvent, workerTaskID string) bool {
	reader, ok := s.tasks.(interface {
		GetMessage(context.Context, string) (*models.Message, error)
	})
	if !ok {
		return false
	}
	message, err := reader.GetMessage(ctx, event.SourceID)
	if err != nil || message == nil || message.Type != models.MessageTypeClarificationRequest {
		return false
	}
	if !pendingWorkerQuestion(message, project, workerTaskID) {
		return false
	}
	sessions, ok := s.tasks.(interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
	})
	if !ok {
		return false
	}
	session, err := sessions.GetTaskSession(ctx, message.TaskSessionID)
	if err != nil || session == nil || session.TaskID != workerTaskID ||
		session.State != models.TaskSessionStateWaitingForInput {
		return false
	}
	return true
}

func pendingWorkerQuestion(message *models.Message, project *Project, workerTaskID string) bool {
	parentMarker, _ := message.Metadata[models.MetaKeyParentQuestion].(bool)
	status, _ := message.Metadata[models.MetaKeyParentQuestionStatus].(string)
	parentID, _ := message.Metadata[models.MetaKeyParentQuestionParentID].(string)
	childID, _ := message.Metadata[models.MetaKeyParentQuestionChildID].(string)
	if !parentMarker || status != "pending" || !message.RequestsInput ||
		parentID != project.MainTaskID || childID != workerTaskID || message.TaskID != workerTaskID {
		return false
	}
	return true
}

func (s *Service) flushProjectEvents(ctx context.Context, projectID string, live bool) {
	events, err := s.store.ListPendingEvents(ctx, projectID)
	if err != nil {
		return
	}
	for index := range events {
		event := &events[index]
		project, err := s.store.GetWorkspaceScoped(ctx, event.ProjectID)
		if err != nil {
			continue
		}
		if event.Delivery == projectDeliveryExpired {
			continue
		}
		if _, err := s.deliverPendingEvent(ctx, project, event, live); err != nil {
			// Preserve sequence ordering: later events wait behind a pending
			// earlier event in the same project.
			return
		}
	}
}

// QueueWorkerQuestion records and delivers a worker's parent question through
// the coordinator outbox. The worker remains paused; the coordinator answers
// with message_agent_project_worker_kandev and reply_to_question_id.
func (s *Service) QueueWorkerQuestion(
	ctx context.Context,
	workerTaskID, questionID, prompt string,
	metadata map[string]interface{},
) (string, error) {
	if err := s.requireEnabled(); err != nil {
		return "", err
	}
	if strings.TrimSpace(questionID) == "" || strings.TrimSpace(prompt) == "" {
		return "", fmt.Errorf("%w: question_id and prompt are required", ErrInvalidWorkerRequest)
	}
	task, project, err := s.workerTaskAndProject(ctx, workerTaskID)
	if err != nil {
		return "", err
	}
	if project.ArchivedAt != nil || task.ArchivedAt != nil {
		return "", ErrInvalidProject
	}
	if existing, err := s.store.GetEventBySource(ctx, EventKindQuestion, questionID); err == nil {
		if existing.ProjectID != project.ID {
			return "", ErrInvalidProject
		}
		s.flushProjectEvents(ctx, project.ID, true)
		return s.eventDelivery(ctx, existing.ID), nil
	} else if !errors.Is(err, ErrNotFound) {
		return "", err
	}
	event := &ProjectWorkerEvent{
		ID: uuid.NewString(), ProjectID: project.ID, Kind: EventKindQuestion, SourceID: questionID,
		Delivery: ReportDeliveryPending, PayloadJSON: mustJSON(map[string]interface{}{
			"prompt": prompt, "metadata": metadata, "worker_task_id": task.ID,
			"worker_session_id": questionSessionID(metadata),
		}),
	}
	if err := s.store.InsertWorkerEvent(ctx, event); err != nil {
		return "", err
	}
	s.publishProjectChanged(ctx, project, task.ID)
	s.flushProjectEvents(ctx, project.ID, true)
	return s.eventDelivery(ctx, event.ID), nil
}

func (s *Service) eventDelivery(ctx context.Context, eventID string) string {
	event, err := s.store.GetEvent(ctx, eventID)
	if err != nil || event == nil {
		return ReportDeliveryPending
	}
	switch event.Delivery {
	case ReportDeliveryQueued:
		return ReportDeliveryQueued
	case ReportDeliveryDelivered:
		return ReportDeliveryDelivered
	default:
		return ReportDeliveryPending
	}
}

// MarkProjectQueueConsumed updates the durable receipt and outbox state when a
// queued project message has been persisted to the coordinator transcript.
func (s *Service) MarkProjectQueueConsumed(ctx context.Context, eventID, messageID string) error {
	if eventID == "" {
		return nil
	}
	if err := s.store.RecordQueueReceipt(ctx, eventID, messageID, true); err != nil {
		return err
	}
	event, err := s.store.GetEvent(ctx, eventID)
	if err != nil {
		return nil
	}
	if event.Delivery == ReportDeliveryDelivered {
		return nil
	}
	if err := s.store.UpdateEventDelivery(ctx, eventID, event.SessionID, event.Incarnation, ReportDeliveryDelivered, ""); err != nil {
		return err
	}
	if project, err := s.store.GetWorkspaceScoped(ctx, event.ProjectID); err == nil {
		s.publishProjectChanged(ctx, project, "")
	}
	return nil
}

// RecoverProjectDeliveries reconciles pending outbox rows after a restart
// without launching any agent. Pending events stay queued until an explicit
// open, resume, or retry drains them under the manual Auto-run policy.
func (s *Service) RecoverProjectDeliveries(ctx context.Context) {
	if s == nil || !s.enabled {
		return
	}
	events, err := s.store.ListPendingEvents(ctx, "")
	if err != nil {
		return
	}
	queuedProjects := make(map[string]bool)
	for _, event := range events {
		if queuedProjects[event.ProjectID] {
			continue
		}
		queuedProjects[event.ProjectID] = true
		project, err := s.store.GetWorkspaceScoped(ctx, event.ProjectID)
		if err != nil {
			continue
		}
		s.flushProjectEvents(ctx, project.ID, false)
	}
}

// OpenProjectDeliveries is the explicit coordinator open/resume drain hook.
func (s *Service) OpenProjectDeliveries(ctx context.Context, workspaceID, projectID string) error {
	if err := s.requireEnabled(); err != nil {
		return err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return err
	}
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return err
	}
	if project.ArchivedAt != nil {
		return ErrInvalidProject
	}
	s.flushProjectEvents(ctx, project.ID, true)
	return nil
}

// ResumeWorkerQuestionDelivery drains after an answer or clarification barrier
// clears without cancelling the worker turn.
func (s *Service) ResumeWorkerQuestionDelivery(ctx context.Context, workerTaskID string) error {
	task, project, err := s.workerTaskAndProject(ctx, workerTaskID)
	if err != nil || task == nil {
		return err
	}
	s.flushProjectEvents(ctx, project.ID, true)
	return nil
}

// PendingInputExists reports whether a worker has a live clarification or
// queued input that blocks acceptance. Used by coordinator-side guards.
func (s *Service) PendingInputExists(ctx context.Context, workerTaskID string) (bool, error) {
	if checker, ok := s.tasks.(projectPendingInputChecker); ok {
		return checker.ProjectWorkerHasPendingInput(ctx, workerTaskID)
	}
	return false, nil
}

func questionSessionID(metadata map[string]interface{}) string {
	for _, key := range []string{"sender_session_id", "worker_session_id", "session_id"} {
		if value, _ := metadata[key].(string); value != "" {
			return value
		}
	}
	return ""
}
