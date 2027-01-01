package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

const workerMessageAction = "message_worker"

// MessageWorker enqueues a coordinator follow-up or question answer to a
// direct worker while keeping review generation and question ownership checks.
func (s *Service) MessageWorker(ctx context.Context, coordinatorTaskID string, req MessageWorkerRequest) (*MessageWorkerResult, error) {
	coordinator, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return nil, err
	}
	if project.ArchivedAt != nil {
		return nil, ErrInvalidProject
	}
	req.WorkerTaskID = strings.TrimSpace(req.WorkerTaskID)
	req.Message = strings.TrimSpace(req.Message)
	if req.WorkerTaskID == "" || req.Message == "" {
		return nil, fmt.Errorf("%w: worker_task_id and message are required", ErrInvalidWorkerRequest)
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	task, review, err := s.workerForReview(ctx, project, req.WorkerTaskID)
	if err != nil {
		return nil, err
	}
	if review.State == WorkerStateArchived || review.State == WorkerStateArchivePending || review.State == WorkerStateArchiveBlocked {
		return nil, ErrCleanupBlocked
	}
	if req.ReplyToQuestionID != "" {
		status, err := s.answerWorkerQuestion(ctx, coordinator, project, task, req.ReplyToQuestionID, req.Message)
		if err != nil {
			return nil, err
		}
		return &MessageWorkerResult{Status: status}, nil
	}
	return s.admitWorkerFollowup(ctx, coordinator, project, task, review, req)
}

func (s *Service) admitWorkerFollowup(ctx context.Context, coordinator *models.Task, project *Project, task *models.Task, review *WorkerReview, req MessageWorkerRequest) (*MessageWorkerResult, error) {
	requestID := strings.TrimSpace(req.RequestID)
	if requestID == "" {
		requestID = uuid.NewString()
	}
	actionHash := workerMessageActionPayloadHash(task.ID, req.Message)
	if result, found, err := s.replayWorkerMessageAction(ctx, coordinator, task.ID, requestID, req.Message, actionHash); found || err != nil {
		return result, err
	}
	result := &MessageWorkerResult{Status: "queued"}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	admit, drain := s.workerActionAdmission(ctx, coordinator.ID, task.ID, workerMessageAction, requestID, req.Message)
	if err := admit(); err != nil {
		return nil, err
	}
	resultJSON, replayed, _, err := s.store.RecordWorkerActionWithGeneration(ctx, review, requestID, actionHash, string(encoded))
	if err != nil {
		return nil, err
	}
	if replayed {
		result, err = decodeMessageWorkerResult([]byte(resultJSON))
		if err != nil {
			return nil, err
		}
	}
	s.publishProjectChanged(ctx, project, task.ID)
	if err := s.dispatchWorkerUnlocked(drain); err != nil {
		return result, err
	}
	return result, nil
}

func (s *Service) replayWorkerMessageAction(ctx context.Context, coordinator *models.Task, workerTaskID, requestID, message, actionHash string) (*MessageWorkerResult, bool, error) {
	storedHash, resultJSON, found, err := s.store.GetWorkerAction(ctx, workerTaskID, requestID)
	if err != nil || !found {
		return nil, false, err
	}
	if storedHash != actionHash {
		return nil, true, ErrActionConflict
	}
	result, err := decodeMessageWorkerResult([]byte(resultJSON))
	if err != nil {
		return nil, true, err
	}
	_, drain := s.workerActionAdmission(ctx, coordinator.ID, workerTaskID, workerMessageAction, requestID, message)
	if err := s.dispatchWorkerUnlocked(drain); err != nil {
		return result, true, err
	}
	return result, true, nil
}

func decodeMessageWorkerResult(data []byte) (*MessageWorkerResult, error) {
	var result MessageWorkerResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// MessageWorkerForOperator applies the same generation guard for operator chat.
func (s *Service) AdmitOperatorWorkerInput(ctx context.Context, workspaceID, projectID, workerTaskID, message string) error {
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
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	_, review, err := s.workerForReview(ctx, project, workerTaskID)
	if err != nil {
		return err
	}
	switch review.State {
	case WorkerStateArchivePending, WorkerStateArchiveBlocked:
		return ErrCleanupBlocked
	case WorkerStateArchived:
		return ErrStaleWorkerState
	}
	_, err = s.store.AdvanceWorkerReviewGeneration(ctx, workerTaskID, false)
	return err
}

func (s *Service) answerWorkerQuestion(ctx context.Context, coordinator *models.Task, project *Project, worker *models.Task, questionID, answer string) (string, error) {
	message, status, err := s.loadProjectWorkerQuestion(ctx, coordinator, project, worker, questionID)
	if err != nil {
		return "", err
	}
	if status == parentQuestionStatusAnswered {
		return parentQuestionStatusAnswered, nil
	}
	if status != parentQuestionStatusPending || !message.RequestsInput {
		return "", ErrStaleWorkerState
	}
	return s.sendWorkerQuestionAnswer(ctx, coordinator, message, questionID, answer)
}

func (s *Service) loadProjectWorkerQuestion(ctx context.Context, coordinator *models.Task, project *Project, worker *models.Task, questionID string) (*models.Message, string, error) {
	if coordinator == nil || worker == nil || project == nil || strings.TrimSpace(questionID) == "" {
		return nil, "", ErrInvalidWorkerRequest
	}
	reader, ok := s.tasks.(interface {
		GetMessage(context.Context, string) (*models.Message, error)
	})
	if !ok {
		return nil, "", fmt.Errorf("%w: worker question service is unavailable", ErrInvalidWorkerRequest)
	}
	message, err := reader.GetMessage(ctx, questionID)
	if err != nil || message == nil {
		return nil, "", ErrWorkerNotFound
	}
	if err := validateProjectWorkerQuestion(message, coordinator, project, worker); err != nil {
		return nil, "", err
	}
	if err := s.validateWaitingWorkerQuestionSession(ctx, message.TaskSessionID, worker.ID); err != nil {
		return nil, "", err
	}
	status, _ := message.Metadata[models.MetaKeyParentQuestionStatus].(string)
	return message, status, nil
}

func validateProjectWorkerQuestion(message *models.Message, coordinator *models.Task, project *Project, worker *models.Task) error {
	if message.Type != models.MessageTypeClarificationRequest || message.TaskID != worker.ID || message.TaskSessionID == "" {
		return ErrReviewIneligible
	}
	parentMarker, _ := message.Metadata[models.MetaKeyParentQuestion].(bool)
	parentID, _ := message.Metadata[models.MetaKeyParentQuestionParentID].(string)
	childID, _ := message.Metadata[models.MetaKeyParentQuestionChildID].(string)
	if !parentMarker || parentID != coordinator.ID || childID != worker.ID ||
		worker.ParentID != coordinator.ID || worker.AgentProjectID != project.ID {
		return ErrReviewIneligible
	}
	return nil
}

func (s *Service) validateWaitingWorkerQuestionSession(ctx context.Context, sessionID, workerTaskID string) error {
	sessions, ok := s.tasks.(interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
	})
	if !ok {
		return fmt.Errorf("%w: worker question session is unavailable", ErrInvalidWorkerRequest)
	}
	session, err := sessions.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.TaskID != workerTaskID || session.State != models.TaskSessionStateWaitingForInput {
		return ErrStaleWorkerState
	}
	return nil
}

func (s *Service) sendWorkerQuestionAnswer(ctx context.Context, coordinator *models.Task, message *models.Message, questionID, answer string) (string, error) {
	if s.messenger == nil {
		return "", fmt.Errorf("%w: worker messenger is unavailable", ErrInvalidWorkerRequest)
	}
	writer, ok := s.tasks.(projectQuestionMessageUpdater)
	if !ok {
		return "", fmt.Errorf("%w: worker question service is unavailable", ErrInvalidWorkerRequest)
	}
	originalMetadata := cloneProjectMessageMetadata(message.Metadata)
	originalRequestsInput := message.RequestsInput
	metadata := cloneProjectMessageMetadata(message.Metadata)
	metadata["status"] = parentQuestionStatusAnswered
	metadata[models.MetaKeyParentQuestionStatus] = parentQuestionStatusAnswered
	metadata[models.MetaKeyParentQuestionResponse] = answer
	metadata["parent_question_answered_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	message.Metadata = metadata
	message.RequestsInput = false
	if err := writer.UpdateMessage(ctx, message); err != nil {
		return "", err
	}
	answerMetadata := map[string]interface{}{
		models.MetaKeyParentQuestionID: questionID,
		"sender_task_id":               coordinator.ID,
		"sender_session_id":            coordinator.ID,
		"worker_session_id":            message.TaskSessionID,
	}
	messenger := s.messenger
	if err := s.dispatchWorkerUnlocked(func() error {
		_, err := messenger.MessageProjectWorker(ctx, coordinator.ID, message.TaskID, answer, answerMetadata)
		return err
	}); err != nil {
		message.Metadata = originalMetadata
		message.RequestsInput = originalRequestsInput
		if restoreErr := writer.UpdateMessage(ctx, message); restoreErr != nil {
			return "", fmt.Errorf("send worker answer: %w (restore pending question: %v)", err, restoreErr)
		}
		return "", err
	}
	return parentQuestionStatusAnswered, nil
}

func cloneProjectMessageMetadata(metadata map[string]interface{}) map[string]interface{} {
	cloned := make(map[string]interface{}, len(metadata)+1)
	for key, value := range metadata {
		cloned[key] = value
	}
	return cloned
}

const parentQuestionStatusPending = "pending"
const parentQuestionStatusAnswered = "answered"
