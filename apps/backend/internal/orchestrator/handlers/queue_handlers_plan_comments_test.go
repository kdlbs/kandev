package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/plancomments"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/plancommenttx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/previewfeedbacktx"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type planCommentQueueServiceStub struct {
	*messagequeue.Service
	request *messagequeue.PlanCommentQueueRequest
	result  *messagequeue.PlanCommentQueueResult
	err     error
}

func (s *planCommentQueueServiceStub) QueueMessageWithPlanComments(
	_ context.Context,
	req messagequeue.PlanCommentQueueRequest,
) (*messagequeue.PlanCommentQueueResult, error) {
	s.request = &req
	return s.result, s.err
}

func (s *planCommentQueueServiceStub) Snapshot(
	_ context.Context,
	identity messagequeue.QueueSessionIdentity,
) (*messagequeue.QueueStatus, error) {
	status := &messagequeue.QueueStatus{
		TaskID:               identity.TaskID,
		SessionID:            identity.SessionID,
		SessionIncarnationID: identity.SessionIncarnationID,
	}
	if s.result != nil && s.result.Message != nil {
		status.Entries = []messagequeue.QueuedMessage{*s.result.Message}
		status.Count = 1
	}
	return status, nil
}

type recordingPlanCommentQueueBus struct {
	subjects []string
	events   []*bus.Event
}

type recordingPlanCommentAttachmentPreparer struct {
	prepared []string
	claim    messagequeue.QueueAttachmentClaim
	err      error
	preview  []v1.MessageAttachment
}

func (p *recordingPlanCommentAttachmentPreparer) PreviewFeedbackAttachments(
	_ context.Context,
	_ string,
	_ []models.TaskPreviewFeedbackRef,
) ([]v1.MessageAttachment, error) {
	return p.preview, p.err
}

func (*recordingPlanCommentAttachmentPreparer) ClaimMessageAttachments(
	context.Context,
	string,
	string,
	[]v1.MessageAttachment,
) error {
	return nil
}

func (p *recordingPlanCommentAttachmentPreparer) PrepareQueueAttachmentClaim(
	_ context.Context,
	_ string,
	attachments []v1.MessageAttachment,
) (messagequeue.QueueAttachmentClaim, error) {
	for _, attachment := range attachments {
		if attachment.AttachmentID != "" {
			p.prepared = append(p.prepared, attachment.AttachmentID)
		}
	}
	return p.claim, p.err
}

func (b *recordingPlanCommentQueueBus) Publish(_ context.Context, subject string, event *bus.Event) error {
	b.subjects = append(b.subjects, subject)
	b.events = append(b.events, event)
	return nil
}

func (*recordingPlanCommentQueueBus) Subscribe(string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}

func (*recordingPlanCommentQueueBus) QueueSubscribe(string, string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}

func (*recordingPlanCommentQueueBus) Request(context.Context, string, *bus.Event, time.Duration) (*bus.Event, error) {
	return nil, nil
}

func (*recordingPlanCommentQueueBus) Close()            {}
func (*recordingPlanCommentQueueBus) IsConnected() bool { return true }

func TestWsQueueMessageAdmitsPlanCommentsAndPublishesSnapshot(t *testing.T) {
	handlers, service, eventBus := newPlanCommentQueueHandlers(t)
	refs := []models.TaskPlanCommentRef{{ID: "comment", Version: 2}}
	snapshot := &models.TaskPlanCommentSnapshot{TaskID: "task", PlanID: "plan", Revision: 5}
	service.result = &messagequeue.PlanCommentQueueResult{
		Message: &messagequeue.QueuedMessage{
			ID: "client-queue", SessionID: "session", TaskID: "task",
			Content: "resolved comments", QueuedBy: messagequeue.QueuedByUser,
		},
		Snapshot: snapshot,
	}

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"session_id":              "session",
		"task_id":                 "task",
		"session_incarnation_id":  "incarnation",
		"client_queue_id":         "client-queue",
		"plan_comment_refs":       refs,
		"require_primary_session": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.NotNil(t, service.request)
	require.Equal(t, "client-queue", service.request.ClientQueueID)
	require.Equal(t, "incarnation", service.request.SessionIncarnationID)
	require.Equal(t, refs, service.request.PlanCommentRefs)
	require.True(t, service.request.RequirePrimarySession)
	require.Equal(t, messagequeue.QueuedByUser, service.request.UserID)
	require.Equal(t, []string{events.TaskPlanCommentsChanged, events.MessageQueueStatusChanged}, eventBus.subjects)
	require.Same(t, snapshot, eventBus.events[0].Data)
}

func TestWsQueueMessageAdmitsPreviewFeedbackAndPublishesSnapshot(t *testing.T) {
	handlers, service, eventBus := newPlanCommentQueueHandlers(t)
	handlers.SetAttachmentClaimer(&recordingPlanCommentAttachmentPreparer{})
	refs := []models.TaskPreviewFeedbackRef{{ID: "preview", Version: 3}}
	snapshot := &models.TaskPreviewFeedbackSnapshot{TaskID: "task", Revision: 7}
	service.result = &messagequeue.PlanCommentQueueResult{
		Message: &messagequeue.QueuedMessage{
			ID: "client-queue", SessionID: "session", TaskID: "task",
			Content: "resolved feedback", QueuedBy: messagequeue.QueuedByUser,
		},
		PreviewSnapshot: snapshot,
	}

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"session_id": "session", "task_id": "task", "session_incarnation_id": "incarnation",
		"client_queue_id": "client-queue", "preview_feedback_refs": refs,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.NotNil(t, service.request)
	require.Equal(t, refs, service.request.PreviewFeedbackRefs)
	require.Equal(t, []string{events.TaskPreviewFeedbackChanged, events.MessageQueueStatusChanged}, eventBus.subjects)
	require.Same(t, snapshot, eventBus.events[0].Data)
}

func TestWsQueueMessageValidatesPlanCommentAdmission(t *testing.T) {
	tests := []struct {
		name    string
		payload map[string]interface{}
	}{
		{
			name: "requires client queue id",
			payload: map[string]interface{}{
				"session_id": "session", "task_id": "task",
				"plan_comment_refs": []models.TaskPlanCommentRef{{ID: "comment", Version: 1}},
			},
		},
		{
			name: "rejects duplicate refs",
			payload: map[string]interface{}{
				"session_id": "session", "task_id": "task", "client_queue_id": "queue",
				"plan_comment_refs": []models.TaskPlanCommentRef{{ID: "comment", Version: 1}, {ID: "comment", Version: 1}},
			},
		},
		{
			name: "rejects invalid ref version",
			payload: map[string]interface{}{
				"session_id": "session", "task_id": "task", "client_queue_id": "queue",
				"plan_comment_refs": []models.TaskPlanCommentRef{{ID: "comment"}},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handlers, service, eventBus := newPlanCommentQueueHandlers(t)
			response, err := handlers.wsQueueMessage(
				context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, test.payload),
			)
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeError, response.Type)
			require.Equal(t, ws.ErrorCodeValidation, parseError(t, response).Code)
			require.Nil(t, service.request)
			require.Empty(t, eventBus.subjects)
		})
	}
}

func TestWsQueueMessageMapsPlanCommentConflicts(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code string
	}{
		{
			name: "comments changed",
			err: &plancommenttx.CommentsChangedError{Snapshot: &models.TaskPlanCommentSnapshot{
				TaskID: "task", PlanID: "plan", Revision: 8,
			}},
			code: ws.ErrorCodePlanCommentsChanged,
		},
		{
			name: "preview feedback changed",
			err: &previewfeedbacktx.FeedbackChangedError{Snapshot: &models.TaskPreviewFeedbackSnapshot{
				TaskID: "task", Revision: 9,
			}},
			code: ws.ErrorCodePreviewFeedbackChanged,
		},
		{
			name: "primary changed",
			err: &plancommenttx.PrimarySessionChangedError{
				SessionID: "new-primary", State: models.TaskSessionStateWaitingForInput,
			},
			code: ws.ErrorCodePrimarySessionChanged,
		},
		{
			name: "session became terminal",
			err: &plancommenttx.SessionUnavailableError{
				SessionID: "session", State: models.TaskSessionStateCompleted,
			},
			code: queueErrorCodeNotPromptable,
		},
		{name: "queue id reused", err: messagequeue.ErrQueueIDConflict, code: ws.ErrorCodeValidation},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handlers, service, eventBus := newPlanCommentQueueHandlers(t)
			handlers.SetAttachmentClaimer(&recordingPlanCommentAttachmentPreparer{})
			service.err = test.err
			response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
				"session_id": "session", "task_id": "task", "client_queue_id": "queue",
				"plan_comment_refs": []models.TaskPlanCommentRef{{ID: "comment", Version: 1}},
			}))
			require.NoError(t, err)
			require.Equal(t, ws.MessageTypeError, response.Type)
			require.Equal(t, test.code, parseError(t, response).Code)
			require.Empty(t, eventBus.subjects)
		})
	}
}

func TestWsQueueMessagePassesPreparedAttachmentClaimToAtomicCommentAdmission(t *testing.T) {
	handlers, service, eventBus := newPlanCommentQueueHandlers(t)
	service.err = messagequeue.ErrQueueFull
	attachments := &recordingPlanCommentAttachmentPreparer{claim: messagequeue.QueueAttachmentClaim{
		OwnerID: "owner", WorkspaceID: "workspace", IDs: []string{"attachment"},
	}}
	handlers.SetAttachmentClaimer(attachments)

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"session_id": "session", "task_id": "task", "client_queue_id": "queue",
		"plan_comment_refs": []models.TaskPlanCommentRef{{ID: "comment", Version: 1}},
		"attachments": []messagequeue.MessageAttachment{{
			Type: "resource", AttachmentID: "attachment", MimeType: "text/plain", Name: "note.txt", SizeBytes: 4,
		}},
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type)
	require.Equal(t, []string{"attachment"}, attachments.prepared)
	require.Equal(t, &attachments.claim, service.request.AttachmentClaim)
	require.Empty(t, eventBus.subjects)
}

func TestValidatePlanCommentQueueRequestRejectsReservedMarker(t *testing.T) {
	require.Equal(t, "content contains a reserved plan comment marker", validatePlanCommentQueueRequest(wsQueueMessageRequest{
		ClientQueueID: "queue", Content: plancomments.WithPlaceholder("typed"),
		PlanCommentRefs: []models.TaskPlanCommentRef{{ID: "comment", Version: 1}},
	}))
}

func newPlanCommentQueueHandlers(
	t *testing.T,
) (*QueueHandlers, *planCommentQueueServiceStub, *recordingPlanCommentQueueBus) {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
	require.NoError(t, err)
	service := &planCommentQueueServiceStub{Service: messagequeue.NewServiceMemory(log)}
	eventBus := &recordingPlanCommentQueueBus{}
	handlers := NewQueueHandlers(service, eventBus, log, nil, allowQueueAccess{}, nil)
	return handlers, service, eventBus
}

var _ QueueService = (*planCommentQueueServiceStub)(nil)
var _ bus.EventBus = (*recordingPlanCommentQueueBus)(nil)
var _ QueueAttachmentClaimer = (*recordingPlanCommentAttachmentPreparer)(nil)
var _ QueueAttachmentClaimPreparer = (*recordingPlanCommentAttachmentPreparer)(nil)
