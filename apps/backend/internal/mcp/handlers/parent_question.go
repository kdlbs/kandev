package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/clarification"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const (
	parentQuestionStatusPending  = "pending"
	parentQuestionStatusAnswered = "answered"
	agentAuthorType              = "agent"
	parentQuestionIDKey          = "question_id"
	parentQuestionsKey           = "questions"
	senderSessionIDKey           = "sender_session_id"
	senderTaskIDKey              = "sender_task_id"
)

type parentQuestionRequest struct {
	SessionID string                   `json:"session_id"`
	TaskID    string                   `json:"task_id"`
	Questions []clarification.Question `json:"questions"`
	Context   string                   `json:"context"`
}

type parentQuestionError struct {
	code    string
	message string
}

func (e *parentQuestionError) Error() string {
	return e.message
}

type parentQuestionTarget struct {
	childSession  *models.TaskSession
	childTask     *models.Task
	parentTask    *models.Task
	parentSession *models.TaskSession
}

func parentQuestionRequestFromMessage(msg *ws.Message) (parentQuestionRequest, *parentQuestionError) {
	var req parentQuestionRequest
	// Checked before the typed decode, so a malformed image field gets the same
	// answer as a well-formed one instead of a generic payload error.
	if parentQuestionsHaveImages(msg.Payload) {
		return req, &parentQuestionError{ws.ErrorCodeValidation, "parent questions do not support images"}
	}
	if err := json.Unmarshal(msg.Payload, &req); err != nil {
		return req, &parentQuestionError{ws.ErrorCodeBadRequest, "Invalid payload: " + err.Error()}
	}
	if req.SessionID == "" {
		return req, &parentQuestionError{ws.ErrorCodeValidation, "session_id is required"}
	}
	if errMsg := clarification.NormalizeAndValidateQuestions(req.Questions); errMsg != "" {
		return req, &parentQuestionError{ws.ErrorCodeValidation, errMsg}
	}
	return req, nil
}

// parentQuestionsHaveImages reports whether any question or choice in the raw
// payload names an image field, whatever its value.
func parentQuestionsHaveImages(payload json.RawMessage) bool {
	var raw struct {
		Questions []struct {
			Images      json.RawMessage `json:"images"`
			ImageGroups json.RawMessage `json:"image_groups"`
			Options     []struct {
				Images json.RawMessage `json:"images"`
			} `json:"options"`
		} `json:"questions"`
	}
	if json.Unmarshal(payload, &raw) != nil {
		return false
	}
	for _, q := range raw.Questions {
		if q.Images != nil || q.ImageGroups != nil {
			return true
		}
		for _, option := range q.Options {
			if option.Images != nil {
				return true
			}
		}
	}
	return false
}

func (h *Handlers) loadParentQuestionTarget(ctx context.Context, req parentQuestionRequest) (*parentQuestionTarget, *parentQuestionError) {
	if h.taskSvc == nil || h.sessionRepo == nil || h.taskRepo == nil {
		return nil, &parentQuestionError{ws.ErrorCodeInternalError, "task services are not available"}
	}
	childSession, err := h.taskSvc.GetTaskSession(ctx, req.SessionID)
	if err != nil || childSession == nil {
		return nil, &parentQuestionError{ws.ErrorCodeNotFound, "child session not found"}
	}
	taskID := req.TaskID
	if taskID == "" {
		taskID = childSession.TaskID
	}
	if childSession.TaskID != taskID {
		return nil, &parentQuestionError{ws.ErrorCodeValidation, "session_id does not belong to task_id"}
	}
	childTask, err := h.taskSvc.GetTask(ctx, taskID)
	if err != nil || childTask == nil {
		return nil, &parentQuestionError{ws.ErrorCodeNotFound, "child task not found"}
	}
	parentTask, parentSession, parentErr := h.loadParentQuestionParent(ctx, childTask)
	if parentErr != nil {
		return nil, parentErr
	}
	return &parentQuestionTarget{
		childSession:  childSession,
		childTask:     childTask,
		parentTask:    parentTask,
		parentSession: parentSession,
	}, nil
}

func (h *Handlers) loadParentQuestionParent(ctx context.Context, childTask *models.Task) (*models.Task, *models.TaskSession, *parentQuestionError) {
	projectWorker := isProjectWorkerTask(childTask)
	if !childTask.Autopilot && !projectWorker {
		return nil, nil, &parentQuestionError{ws.ErrorCodeValidation, "ask_parent_question_kandev is only available to autopilot tasks or project workers"}
	}
	if childTask.ParentID == "" {
		return nil, nil, &parentQuestionError{ws.ErrorCodeValidation, "an autopilot root task has no parent to ask"}
	}
	parentTask, err := h.taskSvc.GetTask(ctx, childTask.ParentID)
	if err != nil || parentTask == nil {
		return nil, nil, &parentQuestionError{ws.ErrorCodeNotFound, "direct parent task not found"}
	}
	if projectWorker && (parentTask.AgentProjectID != childTask.AgentProjectID ||
		parentTask.AgentProjectTier != models.AgentProjectTierCoordinator || parentTask.ParentID != "") {
		return nil, nil, &parentQuestionError{ws.ErrorCodeForbidden, "project worker question requires its direct project coordinator"}
	}
	parentSession, err := h.taskSvc.GetPrimarySession(ctx, parentTask.ID)
	if err != nil || parentSession == nil {
		if projectWorker {
			return parentTask, nil, nil
		}
		return nil, nil, &parentQuestionError{ws.ErrorCodeNotFound, "direct parent task has no primary session"}
	}
	return parentTask, parentSession, nil
}

func isProjectWorkerTask(task *models.Task) bool {
	if task == nil || task.AgentProjectID == "" || task.ParentID == "" {
		return false
	}
	return task.AgentProjectTier == models.AgentProjectTierEconomy || task.AgentProjectTier == models.AgentProjectTierFrontier
}

// handleAskParentQuestion records a durable question for an autopilot child,
// sends the question to its direct parent, and pauses the child turn. It does
// not wait for the answer: the parent answers with message_task_kandev and the
// child starts a new turn through the normal message dispatch path.
func (h *Handlers) handleAskParentQuestion(ctx context.Context, msg *ws.Message) (*ws.Message, error) {
	req, requestErr := parentQuestionRequestFromMessage(msg)
	if requestErr != nil {
		return ws.NewError(msg.ID, msg.Action, requestErr.code, requestErr.message, nil)
	}
	target, targetErr := h.loadParentQuestionTarget(ctx, req)
	if targetErr != nil {
		return ws.NewError(msg.ID, msg.Action, targetErr.code, targetErr.message, nil)
	}

	questionID := uuid.NewString()
	questionMetadata := parentQuestionMetadata(questionID, target.parentTask, target.childTask, req.Questions, req.Context)
	question, err := h.taskSvc.CreateMessageWithID(ctx, questionID, &service.CreateMessageRequest{
		TaskSessionID: target.childSession.ID,
		TaskID:        target.childTask.ID,
		Content:       req.Questions[0].Prompt,
		AuthorType:    agentAuthorType,
		Type:          string(models.MessageTypeClarificationRequest),
		Metadata:      questionMetadata,
		RequestsInput: true,
	})
	if err != nil {
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to persist parent question: "+err.Error(), nil)
	}

	// Establish the child's durable pause before notifying the parent. Parent
	// replies resume the child immediately, so delivering the question first
	// lets an answer race the cancellation of the turn that asked it.
	h.setSessionWaitingForInput(ctx, target.childTask.ID, target.childSession.ID)
	if h.inputPauser != nil {
		pauseCtx := context.WithoutCancel(ctx)
		var pauseErr error
		if pauser, ok := h.inputPauser.(clarificationInputPauserWithOptions); ok {
			_, pauseErr = pauser.PauseForClarificationInputWithOptions(
				pauseCtx,
				target.childSession.ID,
				orchestrator.ClarificationPauseOptions{},
			)
		} else {
			_, pauseErr = h.inputPauser.PauseForClarificationInput(pauseCtx, target.childSession.ID)
		}
		if pauseErr != nil {
			h.logger.Warn("failed to pause autopilot child before parent question delivery",
				zap.String("question_id", questionID), zap.String("session_id", target.childSession.ID), zap.Error(pauseErr))
		}
	}

	// The hard pause cancels the agent turn's request context. Keep delivery
	// operations independent of that cancellation so the parent still receives
	// the durable question after the child has been paused.
	deliveryCtx := context.WithoutCancel(ctx)
	parentPrompt := formatParentQuestionPrompt(questionID, target.parentTask, target.childTask, req.Questions, req.Context)
	parentMetadata := map[string]interface{}{
		models.MetaKeyParentQuestionID:       questionID,
		models.MetaKeyParentQuestion:         true,
		models.MetaKeyParentQuestionParentID: target.parentTask.ID,
		models.MetaKeyParentQuestionChildID:  target.childTask.ID,
		senderTaskIDKey:                      target.childTask.ID,
		"sender_task_title":                  target.childTask.Title,
		senderSessionIDKey:                   target.childSession.ID,
	}
	if isProjectWorkerTask(target.childTask) {
		if h.agentProjectSvc == nil {
			_ = h.taskSvc.DeleteMessage(deliveryCtx, question.ID)
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "project worker question service is unavailable", nil)
		}
		if _, queueErr := h.agentProjectSvc.QueueWorkerQuestion(
			deliveryCtx, target.childTask.ID, questionID, parentPrompt, parentMetadata,
		); queueErr != nil {
			_ = h.taskSvc.DeleteMessage(deliveryCtx, question.ID)
			return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to queue worker question for coordinator: "+queueErr.Error(), nil)
		}
	} else if _, dispatchErr := h.dispatchTaskMessage(deliveryCtx, target.parentTask.ID, target.parentSession, parentPrompt, parentMetadata, false, false); dispatchErr != nil {
		_ = h.taskSvc.DeleteMessage(deliveryCtx, question.ID)
		return ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "failed to send question to direct parent: "+dispatchErr.Error(), nil)
	}

	return ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		parentQuestionIDKey: questionID,
		stopTaskStatusKey:   "waiting_for_parent",
		"parent_task_id":    target.parentTask.ID,
	})
}

// parentQuestionReply is the result of validating a reply_to_question_id.
// A terminal answer is returned as alreadyAnswered so retries do not dispatch
// the same answer twice.
type parentQuestionReply struct {
	message         *models.Message
	alreadyAnswered bool
}

func (h *Handlers) validateParentQuestionReply(ctx context.Context, questionID, targetTaskID string, senderTask, targetTask *models.Task) (*parentQuestionReply, error) {
	if strings.TrimSpace(questionID) == "" {
		return nil, nil
	}
	if h.taskSvc == nil {
		return nil, errors.New("task service is not available")
	}
	question, err := h.taskSvc.GetMessage(ctx, questionID)
	if err != nil || question == nil {
		return nil, fmt.Errorf("parent question %q not found", questionID)
	}
	if err := validateParentQuestionOwnership(question, targetTaskID, senderTask, targetTask); err != nil {
		return nil, err
	}
	metadata := question.Metadata
	status, _ := metadata[models.MetaKeyParentQuestionStatus].(string)
	if status == parentQuestionStatusAnswered {
		return &parentQuestionReply{message: question, alreadyAnswered: true}, nil
	}
	if status != parentQuestionStatusPending {
		return nil, fmt.Errorf("parent question %q is no longer pending", questionID)
	}
	return &parentQuestionReply{message: question}, nil
}

func validateParentQuestionOwnership(question *models.Message, targetTaskID string, senderTask, targetTask *models.Task) error {
	if question.Type != models.MessageTypeClarificationRequest || question.TaskID != targetTaskID || targetTask == nil || senderTask == nil {
		return errors.New("reply_to_question_id does not belong to the target child task")
	}
	metadata := question.Metadata
	parentMarker, _ := metadata[models.MetaKeyParentQuestion].(bool)
	parentID, _ := metadata[models.MetaKeyParentQuestionParentID].(string)
	childID, _ := metadata[models.MetaKeyParentQuestionChildID].(string)
	if !parentMarker || parentID == "" || childID == "" || parentID != senderTask.ID || targetTask.ParentID != senderTask.ID || childID != targetTask.ID {
		return errors.New("only the direct parent task can answer this question")
	}
	return nil
}

func (h *Handlers) markParentQuestionAnswered(ctx context.Context, question *models.Message, answer string) error {
	if question == nil || h.taskSvc == nil {
		return errors.New("parent question is not available")
	}
	metadata := cloneTaskMessageMetadataMap(question.Metadata)
	metadata[stopTaskStatusKey] = parentQuestionStatusAnswered
	metadata[models.MetaKeyParentQuestionStatus] = parentQuestionStatusAnswered
	metadata[models.MetaKeyParentQuestionResponse] = answer
	metadata["parent_question_answered_at"] = time.Now().UTC().Format(time.RFC3339Nano)
	question.Metadata = metadata
	question.RequestsInput = false
	return h.taskSvc.UpdateMessage(ctx, question)
}

func (h *Handlers) restoreParentQuestionPending(ctx context.Context, question *models.Message) error {
	if question == nil || h.taskSvc == nil {
		return errors.New("parent question is not available")
	}
	metadata := cloneTaskMessageMetadataMap(question.Metadata)
	metadata[stopTaskStatusKey] = parentQuestionStatusPending
	metadata[models.MetaKeyParentQuestionStatus] = parentQuestionStatusPending
	delete(metadata, models.MetaKeyParentQuestionResponse)
	delete(metadata, "parent_question_answered_at")
	question.Metadata = metadata
	question.RequestsInput = true
	return h.taskSvc.UpdateMessage(ctx, question)
}

func parentQuestionMetadata(questionID string, parentTask, childTask *models.Task, questions []clarification.Question, questionContext string) map[string]interface{} {
	questionData := make([]clarification.Question, len(questions))
	copy(questionData, questions)
	return map[string]interface{}{
		stopTaskStatusKey:                    parentQuestionStatusPending,
		"pending_id":                         questionID,
		parentQuestionIDKey:                  questionID,
		parentQuestionsKey:                   questionData,
		"question":                           questions[0],
		"context":                            questionContext,
		models.MetaKeyParentQuestionID:       questionID,
		models.MetaKeyParentQuestion:         true,
		models.MetaKeyParentQuestionParentID: parentTask.ID,
		models.MetaKeyParentQuestionChildID:  childTask.ID,
		models.MetaKeyParentQuestionStatus:   parentQuestionStatusPending,
	}
}

func formatParentQuestionPrompt(questionID string, parentTask, childTask *models.Task, questions []clarification.Question, questionContext string) string {
	data, _ := json.MarshalIndent(questions, "", "  ")
	contextLine := strings.TrimSpace(questionContext)
	if contextLine == "" {
		contextLine = "(no additional context)"
	}
	heading := "AUTOPILOT CHILD QUESTION"
	replyInstruction := fmt.Sprintf("Reply to this child with message_task_kandev using task_id=%s, reply_to_question_id=%s, and your answer as the prompt. Do not use ask_user_question_kandev for this child question. The child turn is paused until you answer.", childTask.ID, questionID)
	if isProjectWorkerTask(childTask) {
		heading = "PROJECT WORKER QUESTION"
		replyInstruction = fmt.Sprintf("Reply with message_agent_project_worker_kandev using worker_task_id=%s, reply_to_question_id=%s and message=<answer>. Do not use ask_user_question_kandev for this child question. The worker turn is paused until you answer.", childTask.ID, questionID)
	}
	return fmt.Sprintf("%s\n\nChild task: %s (%s)\nParent task: %s (%s)\nQuestion ID: %s\nContext: %s\n\nQuestions:\n%s\n\n%s", heading, childTask.Title, childTask.ID, parentTask.Title, parentTask.ID, questionID, contextLine, data, replyInstruction)
}
