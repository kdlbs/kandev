package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type agentSubscriptionRoleWorkspaceRepo struct {
	repository.WorkspaceRepository
	roles map[string]string
}

func (*agentSubscriptionRoleWorkspaceRepo) GetWorkspace(
	_ context.Context,
	id string,
) (*models.Workspace, error) {
	return &models.Workspace{ID: id, OwnerID: "workspace-owner"}, nil
}

func (r *agentSubscriptionRoleWorkspaceRepo) GetWorkspaceMember(
	_ context.Context,
	workspaceID, userID string,
) (*models.WorkspaceMember, error) {
	role, ok := r.roles[userID]
	if !ok {
		return nil, nil
	}
	return &models.WorkspaceMember{WorkspaceID: workspaceID, UserID: userID, Role: role}, nil
}

type agentSubscriptionsHandlerOrchestrator struct {
	captureOrchestrator
	rows       []*models.AgentSubscription
	byID       map[string]*models.AgentSubscription
	listTaskID string
	endReason  models.AgentSubscriptionEndReason
	endCalls   int
}

func (o *agentSubscriptionsHandlerOrchestrator) ListAgentSubscriptionsForTaskPanel(
	_ context.Context, taskID string,
) ([]*models.AgentSubscription, error) {
	o.listTaskID = taskID
	return o.rows, nil
}

func (o *agentSubscriptionsHandlerOrchestrator) GetAgentSubscription(
	_ context.Context, id string,
) (*models.AgentSubscription, error) {
	subscription := o.byID[id]
	if subscription == nil {
		return nil, sql.ErrNoRows
	}
	return subscription, nil
}

func (o *agentSubscriptionsHandlerOrchestrator) EndAgentSubscription(
	_ context.Context,
	id string,
	reason models.AgentSubscriptionEndReason,
) (*models.AgentSubscription, bool, error) {
	o.endCalls++
	o.endReason = reason
	subscription, ok := o.byID[id]
	if !ok {
		return nil, false, sql.ErrNoRows
	}
	if subscription.Status == models.AgentSubscriptionStatusEnded {
		return subscription, false, nil
	}
	subscription.Status = models.AgentSubscriptionStatusEnded
	subscription.EndReason = reason
	return subscription, true, nil
}

type fixedTaskPRAutomationSummaryReader struct {
	rows []TaskPRAutomationSummary
	err  error
}

func (r fixedTaskPRAutomationSummaryReader) ListTaskPRAutomationSummaries(
	context.Context,
	string,
) ([]TaskPRAutomationSummary, error) {
	return r.rows, r.err
}

func newAgentSubscriptionsRouter(
	t *testing.T,
	orchestrator *agentSubscriptionsHandlerOrchestrator,
) *gin.Engine {
	return newAgentSubscriptionsRouterWithPRAutomation(t, orchestrator, nil)
}

func newAgentSubscriptionsRouterWithPRAutomation(
	t *testing.T,
	orchestrator *agentSubscriptionsHandlerOrchestrator,
	reader TaskPRAutomationSummaryReader,
) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := newForeignSessionHandlers(t)
	h.orchestrator = orchestrator
	h.SetTaskPRAutomationSummaryReader(reader)
	h.registerHTTP(router)
	return router
}

func performAgentSubscriptionRequest(
	router http.Handler,
	method, path, userID string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, nil)
	request = request.WithContext(authn.WithIdentity(
		request.Context(),
		authn.Identity{UserID: userID, Role: authn.RoleMember},
	))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestAgentSubscriptionsHandlersReadFiltersAndBoundsHistory(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	active := func(id, subscriberTaskID, targetTaskID string, kind models.AgentSubscriptionTargetKind) *models.AgentSubscription {
		return &models.AgentSubscription{
			ID: id, WorkspaceID: "ws-b", SubscriberTaskID: subscriberTaskID,
			SubscriberSessionID: "session-" + subscriberTaskID, TargetTaskID: targetTaskID,
			TargetKind: kind, Status: models.AgentSubscriptionStatusActive, CreatedAt: now,
		}
	}
	rows := []*models.AgentSubscription{
		active("watching", "task-b", "task-other", models.AgentSubscriptionTargetSession),
		active("watched-by", "task-other", "task-b", models.AgentSubscriptionTargetTask),
		active("same-task-watch", "task-b", "task-b", models.AgentSubscriptionTargetSession),
		active("cr-not-watched-by", "task-other", "task-b", models.AgentSubscriptionTargetChangeRequest),
	}
	rows[0].Revision = 7
	rows[0].Occurrences = map[string]models.AgentSubscriptionOccurrence{
		"failed": {
			LastKey:  "session-a:turn-a",
			SeenKeys: []string{"session-a:turn-a", "session-b:turn-b"},
			Pending: &models.AgentSubscriptionPendingOccurrence{
				OccurrenceID: "watching:failed:session-b:turn-b",
				State:        models.AgentSubscriptionPendingStateQueued,
			},
		},
	}
	for i := 0; i < 51; i++ {
		endedAt := now.Add(time.Duration(100-i) * time.Minute)
		rows = append(rows, &models.AgentSubscription{
			ID: "history-" + strconv.Itoa(i), WorkspaceID: "ws-b", SubscriberTaskID: "task-b",
			SubscriberSessionID: "session-task-b", TargetTaskID: "task-other",
			TargetKind: models.AgentSubscriptionTargetTask, Status: models.AgentSubscriptionStatusEnded,
			CreatedAt: now.Add(time.Duration(i) * time.Minute),
			EndedAt:   &endedAt,
		})
	}
	rows = append(rows, &models.AgentSubscription{
		ID: "foreign-workspace", WorkspaceID: "ws-foreign", SubscriberTaskID: "task-b",
		TargetTaskID: "task-other", TargetKind: models.AgentSubscriptionTargetTask,
		Status: models.AgentSubscriptionStatusActive, CreatedAt: now.Add(time.Hour),
	})
	orchestrator := &agentSubscriptionsHandlerOrchestrator{rows: rows}
	router := newAgentSubscriptionsRouter(t, orchestrator)
	recorder := performAgentSubscriptionRequest(
		router, http.MethodGet, "/api/v1/tasks/task-b/subscriptions", "user-b",
	)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.Equal(t, "task-b", orchestrator.listTaskID)

	var body struct {
		Watching  []*models.AgentSubscription `json:"watching"`
		WatchedBy []*models.AgentSubscription `json:"watched_by"`
		History   []*models.AgentSubscription `json:"history"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Len(t, body.Watching, 2)
	require.Equal(t, "watching", body.Watching[0].ID)
	require.ElementsMatch(t, []string{"same-task-watch", "watching"}, []string{
		body.Watching[0].ID, body.Watching[1].ID,
	})
	require.EqualValues(t, 7, body.Watching[0].Revision)
	require.Len(t, body.WatchedBy, 2)
	require.Equal(t, "watched-by", body.WatchedBy[0].ID)
	require.ElementsMatch(t, []string{"same-task-watch", "watched-by"}, []string{
		body.WatchedBy[0].ID, body.WatchedBy[1].ID,
	})
	require.Len(t, body.History, 50)
	require.Equal(t, "history-0", body.History[0].ID)
	require.Equal(t, "history-49", body.History[49].ID)
	require.NotContains(t, recorder.Body.String(), "seen_keys")
	require.Contains(t, recorder.Body.String(), `"occurrence_id":"watching:failed:session-b:turn-b"`)
}

func TestAgentSubscriptionsHandlersIncludesPRsWithEnabledAutomation(t *testing.T) {
	orchestrator := &agentSubscriptionsHandlerOrchestrator{}
	reader := fixedTaskPRAutomationSummaryReader{rows: []TaskPRAutomationSummary{
		{Provider: "github", Number: 812, URL: "https://github.test/acme/app/pull/812",
			Switches: []string{"auto_fix", "prompt_on_merged"}},
	}}
	router := newAgentSubscriptionsRouterWithPRAutomation(t, orchestrator, reader)
	recorder := performAgentSubscriptionRequest(
		router, http.MethodGet, "/api/v1/tasks/task-b/subscriptions", "user-b",
	)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var body struct {
		PRAutomation []TaskPRAutomationSummary `json:"pr_automation"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, reader.rows, body.PRAutomation)
}

func TestAgentSubscriptionsHandlersHideForeignTaskAndRemoveIdempotently(t *testing.T) {
	subscription := &models.AgentSubscription{
		ID: "subscription-1", WorkspaceID: "ws-b", SubscriberTaskID: "task-b",
		TargetTaskID: "task-a", Status: models.AgentSubscriptionStatusActive,
	}
	orchestrator := &agentSubscriptionsHandlerOrchestrator{
		byID: map[string]*models.AgentSubscription{"subscription-1": subscription},
	}
	router := newAgentSubscriptionsRouter(t, orchestrator)

	foreignRead := performAgentSubscriptionRequest(
		router, http.MethodGet, "/api/v1/tasks/task-b/subscriptions", "user-a",
	)
	require.Equal(t, http.StatusNotFound, foreignRead.Code)
	require.Empty(t, orchestrator.listTaskID)

	foreignRemove := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/subscription-1", "user-a",
	)
	require.Equal(t, http.StatusNotFound, foreignRemove.Code)
	require.Zero(t, orchestrator.endCalls)

	ownerRemove := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/subscription-1", "user-b",
	)
	require.Equal(t, http.StatusOK, ownerRemove.Code, ownerRemove.Body.String())
	require.Equal(t, models.AgentSubscriptionEndRemovedByUser, orchestrator.endReason)

	var first struct {
		Ended bool `json:"ended"`
	}
	require.NoError(t, json.Unmarshal(ownerRemove.Body.Bytes(), &first))
	require.True(t, first.Ended)

	repeat := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/subscription-1", "user-b",
	)
	require.Equal(t, http.StatusOK, repeat.Code, repeat.Body.String())
	var second struct {
		Ended bool `json:"ended"`
	}
	require.NoError(t, json.Unmarshal(repeat.Body.Bytes(), &second))
	require.False(t, second.Ended)
	require.Equal(t, 2, orchestrator.endCalls)

	missing := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/missing", "user-b",
	)
	require.Equal(t, http.StatusNotFound, missing.Code)
}

func TestAgentSubscriptionRemoveRequiresTaskWrite(t *testing.T) {
	subscription := &models.AgentSubscription{
		ID: "subscription-write", WorkspaceID: "ws-b", SubscriberTaskID: "task-b",
		TargetTaskID: "task-a", Status: models.AgentSubscriptionStatusActive,
	}
	orchestrator := &agentSubscriptionsHandlerOrchestrator{
		byID: map[string]*models.AgentSubscription{"subscription-write": subscription},
	}
	log := newTestLogger(t)
	repo := &agentSubscriptionRoleWorkspaceRepo{roles: map[string]string{
		"user-viewer": "viewer", "user-member": "collaborator",
	}}
	taskSvc := taskservice.NewService(
		taskservice.Repos{Workspaces: repo}, nil, log,
		taskservice.RepositoryDiscoveryConfig{},
	)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := &TaskHandlers{service: taskSvc, logger: log, orchestrator: orchestrator}
	h.registerHTTP(router)

	viewer := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/subscription-write", "user-viewer",
	)
	require.Equal(t, http.StatusForbidden, viewer.Code, viewer.Body.String())
	require.Zero(t, orchestrator.endCalls, "read-only viewer must not end the row")

	member := performAgentSubscriptionRequest(
		router, http.MethodDelete, "/api/v1/agent-subscriptions/subscription-write", "user-member",
	)
	require.Equal(t, http.StatusOK, member.Code, member.Body.String())
	require.Equal(t, 1, orchestrator.endCalls)
	require.Equal(t, models.AgentSubscriptionEndRemovedByUser, orchestrator.endReason)
}
