package handlers

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type catchUpOrderLog struct {
	mu     sync.Mutex
	events []string
}

func (l *catchUpOrderLog) record(event string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *catchUpOrderLog) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

type catchUpOrderRepo struct {
	*messageAddSwitchRepo
	log *catchUpOrderLog
}

func (r *catchUpOrderRepo) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	r.log.record("session-read")
	return r.messageAddSwitchRepo.GetTaskSession(ctx, id)
}

type catchUpRecordingOrchestrator struct {
	*firstTurnCaptureOrchestrator
	log        *catchUpOrderLog
	catchUpErr error
}

func (o *catchUpRecordingOrchestrator) CatchUpSessionStream(context.Context, string) error {
	o.log.record("catch-up")
	return o.catchUpErr
}

func (o *catchUpRecordingOrchestrator) ProcessOnTurnStart(ctx context.Context, taskID, sessionID string) (orchestrator.ProcessOnTurnStartResult, error) {
	o.log.record("turn-start")
	return o.firstTurnCaptureOrchestrator.ProcessOnTurnStart(ctx, taskID, sessionID)
}

func newCatchUpMessageFixture(t *testing.T, catchUpErr error) (*MessageHandlers, *catchUpOrderRepo, *catchUpRecordingOrchestrator, *catchUpOrderLog) {
	t.Helper()
	now := time.Now().UTC()
	log := &catchUpOrderLog{}
	repo := &catchUpOrderRepo{
		messageAddSwitchRepo: &messageAddSwitchRepo{
			tasks: map[string]*models.Task{
				"t1": {ID: "t1", State: v1.TaskStateInProgress, UpdatedAt: now},
			},
			sessions: map[string]*models.TaskSession{
				"s1": {
					ID: "s1", TaskID: "t1", State: models.TaskSessionStateWaitingForInput,
					AgentProfileID: "profile-1", UpdatedAt: now,
				},
			},
			primaryID: "s1",
		},
		log: log,
	}
	appLog, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, appLog, service.RepositoryDiscoveryConfig{})
	orch := &catchUpRecordingOrchestrator{
		firstTurnCaptureOrchestrator: &firstTurnCaptureOrchestrator{started: make(chan capturedFirstTurn, 1)},
		log:                          log,
		catchUpErr:                   catchUpErr,
	}
	return NewMessageHandlers(svc, orch, appLog), repo, orch, log
}

func TestAddMessageCatchesUpBeforeTurnReadsStateAndTurnHooks(t *testing.T) {
	h, repo, _, order := newCatchUpMessageFixture(t, nil)

	req, err := ws.NewRequest("req-catch-up", ws.ActionMessageAdd, map[string]interface{}{
		"task_id":    "t1",
		"session_id": "s1",
		"content":    "continue polling the CI",
	})
	require.NoError(t, err)
	resp, err := h.wsAddMessage(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)

	events := order.snapshot()
	catchUpIndex := -1
	turnStartIndex := -1
	for index, event := range events {
		if event == "catch-up" && catchUpIndex < 0 {
			catchUpIndex = index
		}
		if event == "turn-start" {
			turnStartIndex = index
		}
	}
	require.Greater(t, catchUpIndex, 0, "catch-up must run after authorization reads the session: %v", events)
	require.Greater(t, turnStartIndex, catchUpIndex, "catch-up must run before turn-start hooks: %v", events)
	require.Equal(t, 1, countEvent(events[:catchUpIndex], "session-read"),
		"authorization reads the session once before catch-up: %v", events)
	require.Equal(t, 1, countEvent(events[catchUpIndex:turnStartIndex], "session-read"),
		"session state is read after catch-up and before turn-start hooks: %v", events)
	require.Equal(t, 1, repo.messageCount())
}

func TestAddMessageAuthorizationFailureSkipsCatchUp(t *testing.T) {
	h, _, _, order := newCatchUpMessageFixture(t, nil)
	req, err := ws.NewRequest("req-unauthorized", ws.ActionMessageAdd, map[string]interface{}{
		"task_id":    "other-task",
		"session_id": "s1",
		"content":    "must not catch up",
	})
	require.NoError(t, err)
	resp, err := h.wsAddMessage(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	assert.Zero(t, countEvent(order.snapshot(), "catch-up"))
}

func TestAddMessageCatchUpFailureNeverRejectsMessage(t *testing.T) {
	h, repo, _, order := newCatchUpMessageFixture(t, errors.New("catch-up timed out"))

	req, err := ws.NewRequest("req-catch-up-fail", ws.ActionMessageAdd, map[string]interface{}{
		"task_id":    "t1",
		"session_id": "s1",
		"content":    "still admitted",
	})
	require.NoError(t, err)
	resp, err := h.wsAddMessage(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	assert.Equal(t, 1, countEvent(order.snapshot(), "catch-up"))
	assert.Equal(t, 1, repo.messageCount())
}

func countEvent(events []string, target string) int {
	count := 0
	for _, event := range events {
		if event == target {
			count++
		}
	}
	return count
}
