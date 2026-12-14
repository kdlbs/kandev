package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/plancomments"
	"github.com/kdlbs/kandev/apps/backend/internal/task/previewfeedback"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/plancommenttx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func (r *messageAddSwitchRepo) ValidateMessageTaskFeedback(
	_ context.Context,
	_, _, content string,
	planRefs []models.TaskPlanCommentRef,
	previewRefs []models.TaskPreviewFeedbackRef,
	requirePrimary bool,
	_ models.TaskSessionState,
) error {
	if !requirePrimary || len(planRefs) != 0 || len(previewRefs) != 1 ||
		previewRefs[0] != (models.TaskPreviewFeedbackRef{ID: "preview-handler", Version: 2}) ||
		content != "" {
		return errors.New("preview feedback preflight was not forwarded")
	}
	return nil
}

func (r *messageAddSwitchRepo) ListTaskPreviewFeedback(
	context.Context,
	string,
) (*models.TaskPreviewFeedbackSnapshot, error) {
	return handlerPreviewFeedbackSnapshot(), nil
}

func (r *messageAddSwitchRepo) CreateMessageWithTaskFeedback(
	_ context.Context,
	message *models.Message,
	planRefs []models.TaskPlanCommentRef,
	previewRefs []models.TaskPreviewFeedbackRef,
	requirePrimary bool,
	_ models.TaskSessionState,
	_ *messagequeue.QueueAttachmentClaim,
) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error) {
	if !requirePrimary || len(planRefs) != 0 || len(previewRefs) != 1 ||
		previewRefs[0] != (models.TaskPreviewFeedbackRef{ID: "preview-handler", Version: 2}) {
		return nil, nil, errors.New("preview feedback request was not forwarded")
	}
	content, err := previewfeedback.AppendMarkdown(message.Content, handlerPreviewFeedbackSnapshot().Items)
	if err != nil {
		return nil, nil, err
	}
	message.Content = content
	r.messagesMu.Lock()
	message.PromptIndex = len(r.messages) + 1
	r.messages = append(r.messages, message)
	r.idempotentMessage = message
	r.messagesMu.Unlock()
	return nil, &models.TaskPreviewFeedbackSnapshot{TaskID: message.TaskID, Revision: 4, Items: []*models.TaskPreviewFeedback{}}, nil
}

func (r *messageAddSwitchRepo) CreateMessageWithTaskFeedbackAndQueue(
	ctx context.Context,
	message *models.Message,
	queued *messagequeue.QueuedMessage,
	planRefs []models.TaskPlanCommentRef,
	previewRefs []models.TaskPreviewFeedbackRef,
	requirePrimary bool,
	expectedState models.TaskSessionState,
	claim *messagequeue.QueueAttachmentClaim,
	_ int,
) (*models.TaskPlanCommentSnapshot, *models.TaskPreviewFeedbackSnapshot, error) {
	planSnapshot, previewSnapshot, err := r.CreateMessageWithTaskFeedback(
		ctx, message, planRefs, previewRefs, requirePrimary, expectedState, claim,
	)
	if err != nil {
		return nil, nil, err
	}
	queued.Content = message.Content
	copy := *queued
	r.queuedMessage = &copy
	return planSnapshot, previewSnapshot, nil
}

func handlerPreviewFeedbackSnapshot() *models.TaskPreviewFeedbackSnapshot {
	return &models.TaskPreviewFeedbackSnapshot{
		TaskID: "t1", Revision: 3,
		Items: []*models.TaskPreviewFeedback{{
			ID: "preview-handler", TaskID: "t1", Version: 2,
			Kind: models.TaskPreviewFeedbackText, Comment: "Generated copy is unclear",
			SourceKind: models.TaskPreviewFeedbackBrowser, SourceLabel: "Local app",
			PageRoute: "/generated", SelectedText: "Runtime label",
			TextAnchor: json.RawMessage(`{"start":{"node_path":[0],"offset":0},"end":{"node_path":[0],"offset":13},"containing_element":{"tag":"span","outer_html":"<span>Runtime label</span>"}}`),
		}},
	}
}

func (r *messageAddSwitchRepo) ValidateMessagePlanComments(
	_ context.Context,
	_, _, content string,
	refs []models.TaskPlanCommentRef,
	requirePrimary bool,
	_ models.TaskSessionState,
) error {
	if r.preflightErr != nil {
		return r.preflightErr
	}
	if !requirePrimary || len(refs) != 1 || refs[0].ID != "comment-handler" || refs[0].Version != 3 ||
		!plancomments.ContainsReservedPlaceholder(content) {
		return errors.New("plan comment preflight was not forwarded")
	}
	return nil
}

func (r *messageAddSwitchRepo) CreateMessageWithPlanComments(
	_ context.Context,
	message *models.Message,
	refs []models.TaskPlanCommentRef,
	requirePrimary bool,
	_ models.TaskSessionState,
	_ *messagequeue.QueueAttachmentClaim,
) (*models.TaskPlanCommentSnapshot, error) {
	if !requirePrimary || len(refs) != 1 || refs[0].ID != "comment-handler" || refs[0].Version != 3 {
		return nil, errors.New("plan comment request was not forwarded")
	}
	content, err := plancomments.ResolvePlaceholder(message.Content, []*models.TaskPlanComment{{
		ID: "comment-handler", Body: "stored feedback", SelectedText: "selection",
	}})
	if err != nil {
		return nil, err
	}
	message.Content = content
	r.messagesMu.Lock()
	message.PromptIndex = len(r.messages) + 1
	r.messages = append(r.messages, message)
	r.idempotentMessage = message
	r.messagesMu.Unlock()
	return &models.TaskPlanCommentSnapshot{TaskID: message.TaskID, PlanID: "plan-handler", Revision: 4}, nil
}

func (r *messageAddSwitchRepo) CreateMessageWithPlanCommentsAndQueue(
	ctx context.Context,
	message *models.Message,
	queued *messagequeue.QueuedMessage,
	refs []models.TaskPlanCommentRef,
	requirePrimary bool,
	expectedState models.TaskSessionState,
	claim *messagequeue.QueueAttachmentClaim,
	_ int,
) (*models.TaskPlanCommentSnapshot, error) {
	snapshot, err := r.CreateMessageWithPlanComments(ctx, message, refs, requirePrimary, expectedState, claim)
	if err != nil {
		return nil, err
	}
	queued.Content = message.Content
	copy := *queued
	r.queuedMessage = &copy
	return snapshot, nil
}

type blockingPlanCommentTurnStart struct {
	*switchingTurnStartOrchestrator
	entered chan struct{}
	release chan struct{}
}

func (o *blockingPlanCommentTurnStart) ProcessOnTurnStart(
	context.Context,
	string,
	string,
) (orchestrator.ProcessOnTurnStartResult, error) {
	close(o.entered)
	<-o.release
	return orchestrator.ProcessOnTurnStartResult{}, nil
}

func TestWSAddMessageAcceptsEmptyBodyWithPlanCommentsAndUsesResolvedContent(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "IN_PROGRESS", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := NewMessageHandlers(svc, &firstTurnCaptureOrchestrator{}, log)
	req, err := ws.NewRequest("req-plan-comments", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "content": "",
		"client_message_id":       "message-handler-plan-comments",
		"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
		"require_primary_session": true,
	})
	require.NoError(t, err)

	response, err := h.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))
	stored := repo.firstMessageContent()
	require.Contains(t, stored, "### Plan Comments")
	require.Contains(t, stored, "> stored feedback")
	require.False(t, strings.ContainsRune(stored, '\x00'))
}

func TestWSAddMessageAcceptsEmptyBodyWithPreviewFeedbackAndUsesResolvedContent(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "IN_PROGRESS", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := NewMessageHandlers(svc, &firstTurnCaptureOrchestrator{}, log)
	req, err := ws.NewRequest("req-preview-feedback", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "content": "",
		"client_message_id":       "message-handler-preview-feedback",
		"preview_feedback_refs":   []map[string]interface{}{{"id": "preview-handler", "version": 2}},
		"require_primary_session": true,
	})
	require.NoError(t, err)

	response, err := h.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))
	stored := repo.firstMessageContent()
	require.Contains(t, stored, "### Web Preview Feedback")
	require.Contains(t, stored, "Runtime label")
	require.Contains(t, stored, "containing_element")
}

func TestWSAddMessageRunRejectsPrimaryReplacedByOnTurnStart(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "IN_PROGRESS", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
			"s2": {ID: "s2", TaskID: "t1", State: models.TaskSessionStateCreated, UpdatedAt: now},
		},
		primaryID: "s1",
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &switchingTurnStartOrchestrator{repo: repo, switchPrimary: true}
	handler := NewMessageHandlers(svc, orch, log)
	req, err := ws.NewRequest("req-run-primary", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "client_message_id": "message-run-primary",
		"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
		"require_primary_session": true,
	})
	require.NoError(t, err)

	response, err := handler.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type, string(response.Payload))
	var errorPayload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &errorPayload))
	require.Equal(t, ws.ErrorCodePrimarySessionChanged, errorPayload.Code)
	require.Equal(t, "s2", errorPayload.Details["primary_session_id"])
	require.Empty(t, repo.messages)
}

func TestWSAddMessageRejectsStaleCommentsBeforeTurnStartSideEffects(t *testing.T) {
	now := time.Now().UTC()
	snapshot := &models.TaskPlanCommentSnapshot{TaskID: "t1", PlanID: "plan", Revision: 4}
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{"t1": {ID: "t1", State: "REVIEW", UpdatedAt: now}},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID:    "s1",
		preflightErr: &plancommenttx.CommentsChangedError{Snapshot: snapshot},
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo, Executors: repo, Environments: repo,
		TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &switchingTurnStartOrchestrator{repo: repo}
	handler := NewMessageHandlers(svc, orch, log)
	req, err := ws.NewRequest("req-stale", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "client_message_id": "message-stale",
		"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
		"require_primary_session": true,
	})
	require.NoError(t, err)

	response, err := handler.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodePlanCommentsChanged, payload.Code)
	require.Zero(t, orch.turnStartCalls)
	require.Empty(t, repo.messages)
	require.Empty(t, repo.turns)
	require.Equal(t, "REVIEW", string(repo.tasks["t1"].State))
}

func TestWSAddMessageHoldsCommentAdmissionAcrossTurnStart(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{"t1": {ID: "t1", State: "IN_PROGRESS", UpdatedAt: now}},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo, Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo, Executors: repo, Environments: repo,
		TaskEnvironments: repo, Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &blockingPlanCommentTurnStart{
		switchingTurnStartOrchestrator: &switchingTurnStartOrchestrator{repo: repo},
		entered:                        make(chan struct{}),
		release:                        make(chan struct{}),
	}
	handler := NewMessageHandlers(svc, orch, log)
	req, err := ws.NewRequest("req-lease", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "client_message_id": "message-lease",
		"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
		"require_primary_session": true,
	})
	require.NoError(t, err)
	responseDone := make(chan *ws.Message, 1)
	go func() {
		response, _ := handler.wsAddMessage(context.Background(), req)
		responseDone <- response
	}()
	select {
	case <-orch.entered:
	case <-time.After(time.Second):
		t.Fatal("turn-start hook did not begin")
	}
	competingAdmission := make(chan error, 1)
	go func() {
		release, acquireErr := plancommenttx.AcquireLocalAdmission(context.Background(), "t1")
		if acquireErr == nil {
			release()
		}
		competingAdmission <- acquireErr
	}()
	select {
	case acquireErr := <-competingAdmission:
		t.Fatalf("competing comment mutation crossed turn-start boundary: %v", acquireErr)
	case <-time.After(50 * time.Millisecond):
	}
	close(orch.release)
	select {
	case response := <-responseDone:
		require.Equal(t, ws.MessageTypeResponse, response.Type, string(response.Payload))
	case <-time.After(time.Second):
		t.Fatal("message admission did not finish")
	}
	select {
	case acquireErr := <-competingAdmission:
		require.NoError(t, acquireErr)
	case <-time.After(time.Second):
		t.Fatal("competing comment mutation did not resume")
	}
}

func TestPlanCommentMessageErrorMapsSessionUnavailable(t *testing.T) {
	request := &ws.Message{ID: "request", Action: ws.ActionMessageAdd}
	response := planCommentMessageError(request, &plancommenttx.SessionUnavailableError{
		SessionID: "session", State: models.TaskSessionStateCompleted,
	})
	require.NotNil(t, response)
	require.Equal(t, ws.MessageTypeError, response.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Equal(t, "session", payload.Details["session_id"])
	require.Equal(t, string(models.TaskSessionStateCompleted), payload.Details["session_state"])
}

func TestValidateAddMessageRequestRejectsReservedPlanCommentMarker(t *testing.T) {
	errMessage := validateAddMessageRequest(wsAddMessageRequest{
		TaskID: "task", TaskSessionID: "session", ClientMessageID: "message",
		Content:         plancomments.WithPlaceholder("typed"),
		PlanCommentRefs: []models.TaskPlanCommentRef{{ID: "comment", Version: 1}},
	})
	require.Equal(t, "content contains a reserved plan comment marker", errMessage)
}

func TestWSAddMessageRejectsChangedPlanCommentReplayBeforeSessionHooks(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "IN_PROGRESS", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	h := NewMessageHandlers(svc, &firstTurnCaptureOrchestrator{}, log)
	request := func(content string, requirePrimary bool) *ws.Message {
		message, requestErr := ws.NewRequest("req-replay", ws.ActionMessageAdd, map[string]interface{}{
			"task_id": "t1", "session_id": "s1", "content": content,
			"client_message_id":       "message-handler-replay",
			"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
			"require_primary_session": requirePrimary,
		})
		require.NoError(t, requestErr)
		return message
	}

	first, err := h.wsAddMessage(t.Context(), request("original", true))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, first.Type, string(first.Payload))
	replayed, err := h.wsAddMessage(t.Context(), request("changed", false))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, replayed.Type, string(replayed.Payload))
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(replayed.Payload, &payload))
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Len(t, repo.messages, 1)
}

func TestWSAddMessageRechecksReplayAfterPlanCommentAdmissionLease(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "REVIEW", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
		idempotentMessage: &models.Message{
			ID:         "message-cross-process-replay",
			TaskID:     "t1",
			AuthorType: models.MessageAuthorUser,
			Metadata: map[string]interface{}{
				plancomments.MetadataClientMessageFingerprint: "different-request",
			},
		},
		idempotentMessageAfterLookup: 2,
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &switchingTurnStartOrchestrator{repo: repo}
	handler := NewMessageHandlers(svc, orch, log)
	req, err := ws.NewRequest("req-cross-process-replay", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "client_message_id": "message-cross-process-replay",
		"plan_comment_refs":       []map[string]interface{}{{"id": "comment-handler", "version": 3}},
		"require_primary_session": true,
	})
	require.NoError(t, err)

	response, err := handler.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type, string(response.Payload))
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Contains(t, payload.Message, "client_message_id is already used")
	require.Equal(t, 2, repo.messageLookupCalls)
	require.Zero(t, repo.taskStateUpdateCalls)
	require.Zero(t, orch.turnStartCalls)
	require.Empty(t, repo.messages)
	require.Equal(t, "REVIEW", string(repo.tasks["t1"].State))
}

func TestWSAddMessageRechecksOrdinaryReplayAfterMessageAdmissionLease(t *testing.T) {
	now := time.Now().UTC()
	repo := &messageAddSwitchRepo{
		tasks: map[string]*models.Task{
			"t1": {ID: "t1", State: "REVIEW", UpdatedAt: now},
		},
		sessions: map[string]*models.TaskSession{
			"s1": {ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput, UpdatedAt: now},
		},
		primaryID: "s1",
		idempotentMessage: &models.Message{
			ID:         "ordinary-cross-process-replay",
			TaskID:     "t1",
			AuthorType: models.MessageAuthorUser,
			Metadata: map[string]interface{}{
				plancomments.MetadataClientMessageFingerprint: "different-request",
			},
		},
		idempotentMessageAfterLookup: 2,
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	orch := &switchingTurnStartOrchestrator{repo: repo}
	handler := NewMessageHandlers(svc, orch, log)
	req, err := ws.NewRequest("req-ordinary-cross-process", ws.ActionMessageAdd, map[string]interface{}{
		"task_id": "t1", "session_id": "s1", "client_message_id": "ordinary-cross-process-replay",
		"content": "losing request",
	})
	require.NoError(t, err)

	response, err := handler.wsAddMessage(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type, string(response.Payload))
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeValidation, payload.Code)
	require.Contains(t, payload.Message, "client_message_id is already used")
	require.Equal(t, 2, repo.messageLookupCalls)
	require.Zero(t, repo.taskStateUpdateCalls)
	require.Zero(t, orch.turnStartCalls)
	require.Empty(t, repo.messages)
	require.Equal(t, "REVIEW", string(repo.tasks["t1"].State))
}
