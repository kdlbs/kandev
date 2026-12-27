package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/entityrefs"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type recordingQueueAdmissionReadinessChecker struct {
	calls    int
	identity messagequeue.QueueSessionIdentity
}

type recordingUserQueueAdmissionController struct {
	accepted []bool
}

func (c *recordingUserQueueAdmissionController) DrainQueuedMessage(context.Context, string) (bool, error) {
	return false, nil
}

func (c *recordingUserQueueAdmissionController) WithUserQueueAdmission(
	_ context.Context,
	_ string,
	admit func() (bool, error),
) error {
	accepted, err := admit()
	c.accepted = append(c.accepted, accepted)
	return err
}

type denyingQueueIdentityAccess struct {
	allowQueueIdentityAccess
}

type taskInactiveQueueService struct {
	*messagequeue.Service
}

func (taskInactiveQueueService) QueueMessageWithMetadata(
	context.Context,
	string,
	string,
	string,
	string,
	string,
	bool,
	[]messagequeue.MessageAttachment,
	map[string]interface{},
) (*messagequeue.QueuedMessage, error) {
	return nil, messagequeue.ErrTaskInactive
}

func (denyingQueueIdentityAccess) AuthorizeTaskSessionIncarnationAccess(
	context.Context,
	string,
	string,
	string,
) error {
	return errors.New("session is unavailable")
}

func (c *recordingQueueAdmissionReadinessChecker) DrainQueuedMessage(context.Context, string) (bool, error) {
	return false, nil
}

func (c *recordingQueueAdmissionReadinessChecker) CheckQueueAdmissionReadiness(
	_ context.Context,
	identity messagequeue.QueueSessionIdentity,
) {
	c.calls++
	c.identity = identity
}

// @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.3
// @covers AC-TASKS-RESUME-PROMPT-QUEUE-001.4
func TestWsQueueMessageChecksReadinessAfterSuccessfulAdmission(t *testing.T) {
	log := logger.Default()
	queue := messagequeue.NewServiceMemory(log)
	checker := &recordingQueueAdmissionReadinessChecker{}
	handlers := NewQueueHandlers(
		queue,
		&mockEventBus{},
		log,
		checker,
		allowQueueIdentityAccess{},
		nil,
	)

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"content":                "resume me",
	}))

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	require.Equal(t, 1, checker.calls)
	require.Equal(t, messagequeue.QueueSessionIdentity{
		TaskID:               "task-1",
		SessionID:            "session-1",
		SessionIncarnationID: "memory:session-1",
	}, checker.identity)
}

// @covers AC-TASKS-QUEUE-ADMISSION-001.1
func TestWsQueueMessagePreservesOrdinaryClientAdmissionIdentity(t *testing.T) {
	log := logger.Default()
	queue := messagequeue.NewServiceMemory(log)
	handlers := NewQueueHandlers(
		queue,
		&mockEventBus{},
		log,
		nil,
		allowQueueIdentityAccess{},
		nil,
	)

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"client_queue_id":        "ordinary-admission-1",
		"content":                "send once",
	}))

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	var queued messagequeue.QueuedMessage
	require.NoError(t, json.Unmarshal(response.Payload, &queued))
	require.Equal(t, "ordinary-admission-1", queued.ID)
	entries, _, err := queue.SnapshotSession(context.Background(), "session-1")
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, []string{"ordinary-admission-1"}, entries[0].Metadata[messagequeue.MetadataQueueAdmissionIDs])
}

func TestWsQueueMessagePreservesLegacyTaskInactiveError(t *testing.T) {
	log := logger.Default()
	service := taskInactiveQueueService{Service: messagequeue.NewServiceMemory(log)}
	handlers := NewQueueHandlers(service, &mockEventBus{}, log, nil, allowQueueAccess{}, nil)

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"task_id":    "task-1",
		"session_id": "session-1",
		"content":    "legacy submission",
	}))

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type)
	queueError := parseError(t, response)
	require.Equal(t, ws.ErrorCodeValidation, queueError.Code)
	require.Equal(t, "Task is no longer active", queueError.Message)
}

func TestWsQueueMessageMapsDeniedIdentifiedSessionToAdmissionUnavailable(t *testing.T) {
	log := logger.Default()
	handlers := NewQueueHandlers(
		messagequeue.NewServiceMemory(log),
		&mockEventBus{},
		log,
		nil,
		denyingQueueIdentityAccess{},
		nil,
	)

	response, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"client_queue_id":        "ordinary-admission-denied",
		"content":                "retain this draft",
	}))

	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, response.Type)
	require.Equal(t, "queue_session_unavailable", parseError(t, response).Code)
}

// @covers AC-TASKS-QUEUE-ADMISSION-001.2
// @covers AC-TASKS-QUEUE-ADMISSION-001.3
func TestWsQueueMessageReplaysOrdinaryAdmissionWithoutDuplicatingContent(t *testing.T) {
	log := logger.Default()
	queue := messagequeue.NewServiceMemory(log)
	handlers := NewQueueHandlers(queue, &mockEventBus{}, log, nil, allowQueueIdentityAccess{}, nil)
	payload := map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"client_queue_id":        "ordinary-admission-2",
		"content":                "send once",
	}

	first, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, first.Type)
	second, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, second.Type)
	entries, _, err := queue.SnapshotSession(context.Background(), "session-1")
	require.NoError(t, err)
	require.Len(t, entries, 1)

	payload["content"] = "changed"
	conflict, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, conflict.Type)
	require.Equal(t, "queue_id_conflict", parseError(t, conflict).Code)
}

func TestWsQueueMessageReportsReplayAsNotAcceptedToUserAdmission(t *testing.T) {
	log := logger.Default()
	queue := messagequeue.NewServiceMemory(log)
	controller := &recordingUserQueueAdmissionController{}
	handlers := NewQueueHandlers(queue, &mockEventBus{}, log, controller, allowQueueIdentityAccess{}, nil)
	payload := map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"client_queue_id":        "low-disk-user-replay",
		"content":                "send once",
	}
	first, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, first.Type)
	second, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, second.Type)
	require.Equal(t, []bool{true, false}, controller.accepted)
}

// @covers AC-TASKS-QUEUE-ADMISSION-001.2
func TestWsQueueMessageReplaysBeforeMutableReferenceValidation(t *testing.T) {
	reference := v1.EntityReference{
		Version:  v1.EntityReferenceVersion,
		Ref:      entityrefs.CanonicalRef("kandev", "task", "workspace-1", "task-2"),
		Provider: "kandev", Kind: "task", ID: "task-2",
		Title: "Referenced task", URL: "/t/task-2", Scope: "workspace-1",
	}
	validator := &fakeReferenceSubmissionValidator{result: []v1.EntityReference{reference}}
	queue := messagequeue.NewServiceMemory(logger.Default())
	handlers := NewQueueHandlers(queue, &mockEventBus{}, logger.Default(), nil, allowQueueIdentityAccess{}, nil, validator)
	handlers.Start(context.Background())
	t.Cleanup(handlers.Stop)
	payload := map[string]interface{}{
		"task_id":                "task-1",
		"session_id":             "session-1",
		"session_incarnation_id": "memory:session-1",
		"client_queue_id":        "reference-replay-1",
		"content":                "send once",
		"entity_references":      []v1.EntityReference{reference},
	}

	first, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, first.Type)
	require.Equal(t, 1, validator.calls)

	validator.err = entityrefs.ErrUnauthorizedReference
	second, err := handlers.wsQueueMessage(context.Background(), createTestMessage(t, ws.ActionMessageQueueAdd, payload))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, second.Type)
	require.Equal(t, 1, validator.calls, "exact replay must not reauthorize mutable references")
	entries, _, err := queue.SnapshotSession(context.Background(), "session-1")
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
