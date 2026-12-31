package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type agentSubscriptionHandlerFixture struct {
	handler       *Handlers
	service       *orchestrator.Service
	repo          *sqliterepo.Repository
	senderTask    *models.Task
	targetTask    *models.Task
	senderSession *models.TaskSession
	targetSession *models.TaskSession
}

type subscriptionAdmissionRaceService struct {
	AgentSubscriptionMCPService
	beforeAdmit func(context.Context)
}

type changeRequestHandlerService struct {
	AgentSubscriptionMCPService
	repo       *sqliterepo.Repository
	target     *models.AgentSubscription
	resolveErr error
	state      string
	detail     string
}

func (s changeRequestHandlerService) ResolveAgentSubscriptionChangeRequest(
	context.Context, string, string, string,
) (*models.AgentSubscription, error) {
	if s.resolveErr != nil {
		return nil, s.resolveErr
	}
	copy := *s.target
	return &copy, nil
}

func (s changeRequestHandlerService) AdmitAgentSubscriptionWithState(
	ctx context.Context, candidate *models.AgentSubscription,
) (*models.AgentSubscription, bool, string, string, error) {
	subscription, created, err := s.repo.AdmitAgentSubscription(ctx, candidate, 20)
	return subscription, created, s.state, s.detail, err
}

func (s subscriptionAdmissionRaceService) AdmitAgentSubscriptionWithState(ctx context.Context, candidate *models.AgentSubscription) (*models.AgentSubscription, bool, string, string, error) {
	s.beforeAdmit(ctx)
	return s.AgentSubscriptionMCPService.AdmitAgentSubscriptionWithState(ctx, candidate)
}

func TestSubscribeKandevTargetEndsDuringAdmission(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	f.handler.SetAgentSubscriptionService(subscriptionAdmissionRaceService{
		AgentSubscriptionMCPService: f.service,
		beforeAdmit: func(ctx context.Context) {
			require.NoError(t, f.repo.UpdateTaskSessionState(ctx, f.targetSession.ID, models.TaskSessionStateCompleted, ""))
		},
	})
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe,
		map[string]any{"target": "session:" + f.targetSession.ID, "events": []string{"failed"}})
	requireSubscriptionToolError(t, response, subscriptionErrorTargetEnded)
}

func TestParseSubscriptionTargetAcceptsCanonicalGitHubPullRequestURLs(t *testing.T) {
	urls := []string{
		"https://GitHub.COM/Acme/App/pull/482",
		"https://github.com/acme/app/pull/482/files?diff=split#files",
		"https://GITHUB.com/ACME/APP/pull/482/commits?sha=head-a",
	}
	var identity string
	for _, target := range urls {
		kind, parsed, err := parseSubscriptionTarget(target)
		require.NoError(t, err, "target %q should be accepted", target)
		require.Equal(t, models.AgentSubscriptionTargetChangeRequest, kind)
		require.NotEmpty(t, parsed)
		if identity == "" {
			identity = parsed
		}
		require.Equal(t, identity, parsed, "URL presentation variants must resolve to one target")
	}
}

func TestSubscribeKandevChangeRequest(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	service := changeRequestHandlerService{
		AgentSubscriptionMCPService: f.service,
		repo:                        f.repo,
		target: &models.AgentSubscription{
			TargetKind: models.AgentSubscriptionTargetChangeRequest,
			TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: f.senderTask.ID,
			TargetURL: "https://github.com/acme/app/pull/482", TargetLabel: "acme/app#482",
		},
		state: "checks_running", detail: "1 unfinished: Full CI Gate",
	}
	f.handler.SetAgentSubscriptionService(service)
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "https://GitHub.COM/Acme/App/pull/482/files?diff=split#files",
		"events": []string{"new_feedback", "checks_finished"},
	})
	payload := subscriptionResponsePayload(t, response)
	require.Equal(t, "checks_running", payload["state"])
	require.Equal(t, true, payload["created"])
	require.Equal(t, []any{"checks_finished", "new_feedback"}, payload["events"])
	require.Contains(t, payload["label"], "acme/app#482")

	unlinkedService := service
	unlinkedService.resolveErr = repoerrors.ErrAgentSubscriptionNotLinked
	f.handler.SetAgentSubscriptionService(unlinkedService)
	unlinked := callAgentSubscription(t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "https://github.com/acme/app/pull/482", "events": []string{"new_feedback"},
	})
	requireSubscriptionToolError(t, unlinked, subscriptionErrorNotLinked)
}

func TestSubscribeKandevGitLabMergeRequest(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	f.handler.SetAgentSubscriptionService(changeRequestHandlerService{
		AgentSubscriptionMCPService: f.service,
		repo:                        f.repo,
		target: &models.AgentSubscription{
			TargetKind: models.AgentSubscriptionTargetChangeRequest,
			TargetKey:  "change_request:gitlab:gitlab.example.com/acme/app#42", TargetTaskID: f.senderTask.ID,
			TargetURL: "https://gitlab.example.com/acme/app/-/merge_requests/42", TargetLabel: "acme/app!42",
		},
	})
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "https://GitLab.example.com/acme/app/-/merge_requests/42/diffs?view=parallel#changes",
		"events": []string{"checks_finished", "new_feedback"},
	})
	payload := subscriptionResponsePayload(t, response)
	require.Equal(t, true, payload["created"])
	require.Equal(t, []any{"checks_finished", "new_feedback"}, payload["events"])
	require.Contains(t, payload["label"], "acme/app!42")
}

func TestSubscribeKandevChangeRequestRejectsNonSelectableEvents(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	f.handler.SetAgentSubscriptionService(changeRequestHandlerService{
		AgentSubscriptionMCPService: f.service,
		repo:                        f.repo,
		target: &models.AgentSubscription{
			TargetKind: models.AgentSubscriptionTargetChangeRequest,
			TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: f.senderTask.ID,
		},
	})
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "https://github.com/acme/app/pull/482", "events": []string{"checks_stalled"},
	})
	requireSubscriptionToolError(t, response, subscriptionErrorUnsupportedEvent)

	kind, mergeRequest, err := parseSubscriptionTarget("https://GitLab.example.com/acme/app/-/merge_requests/42/diffs?view=parallel#changes")
	require.NoError(t, err)
	require.Equal(t, models.AgentSubscriptionTargetChangeRequest, kind)
	require.Equal(t, "gitlab:gitlab.example.com/acme/app#42", mergeRequest)
}

func newAgentSubscriptionHandlerFixture(t *testing.T) agentSubscriptionHandlerFixture {
	t.Helper()
	taskSvc, repo, eventBus := newTestTaskServiceWithEventBus(t)
	senderTask, targetTask, targetSession := seedTaskWithSession(
		t, taskSvc, repo, models.TaskSessionStateRunning,
	)
	senderSession, err := repo.GetTaskSession(context.Background(), "sender-sess-1")
	require.NoError(t, err)
	orchestratorService := orchestrator.NewService(
		orchestrator.DefaultServiceConfig(),
		eventBus,
		nil,
		&mcpReadinessSchedulerTaskRepo{repo: repo},
		repo,
		nil,
		nil,
		nil,
		testLogger(t),
	)
	handler := NewHandlers(
		taskSvc, nil, nil, nil, nil, repo, repo, eventBus,
		nil, nil, orchestratorService, orchestratorService.GetMessageQueue(), testLogger(t),
	)
	handler.SetAgentSubscriptionService(orchestratorService)
	return agentSubscriptionHandlerFixture{
		handler:       handler,
		service:       orchestratorService,
		repo:          repo,
		senderTask:    senderTask,
		targetTask:    targetTask,
		senderSession: senderSession,
		targetSession: targetSession,
	}
}

func (f agentSubscriptionHandlerFixture) context() context.Context {
	return mcpTestKanbanContext(
		context.Background(),
		f.senderTask.WorkspaceID,
		f.senderTask.ID,
		f.senderSession.ID,
	)
}

func callAgentSubscription(
	t *testing.T,
	handler func(context.Context, *ws.Message) (*ws.Message, error),
	ctx context.Context,
	action string,
	payload map[string]any,
) *ws.Message {
	t.Helper()
	response, err := handler(ctx, makeWSMessage(t, action, payload))
	require.NoError(t, err)
	require.NotNil(t, response)
	return response
}

func subscriptionResponsePayload(t *testing.T, response *ws.Message) map[string]any {
	t.Helper()
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	return payload
}

func requireSubscriptionToolError(t *testing.T, response *ws.Message, code string) {
	t.Helper()
	require.Equal(t, ws.MessageTypeError, response.Type)
	var payload struct {
		Details map[string]any `json:"details"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, code, payload.Details["error"])
	message, ok := payload.Details["message"].(string)
	require.True(t, ok)
	require.LessOrEqual(t, len([]rune(message)), 160)
}

func TestSubscribeKandevSessionUpsertAndList(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	target := "session:" + f.targetSession.ID
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": target,
		"events": []string{"settled", "failed", "settled"},
	})
	var first struct {
		ID      string   `json:"id"`
		Label   string   `json:"label"`
		Events  []string `json:"events"`
		State   string   `json:"state"`
		Created bool     `json:"created"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &first))
	require.NotEmpty(t, first.ID)
	require.Equal(t, `Session "sess-1" in task "Target task"`, first.Label)
	require.Equal(t, []string{"failed", "settled"}, first.Events)
	require.Equal(t, "running", first.State)
	require.True(t, first.Created)
	require.LessOrEqual(t, len(response.Payload), 400)

	repeat := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": target, "events": []string{"failed"},
	})
	var second struct {
		ID      string `json:"id"`
		Created bool   `json:"created"`
	}
	require.NoError(t, json.Unmarshal(repeat.Payload, &second))
	require.Equal(t, first.ID, second.ID)
	require.False(t, second.Created)

	list := callAgentSubscription(t, f.handler.handleListAgentSubscriptions, ctx, ws.ActionMCPListSubscriptions, map[string]any{})
	listPayload := subscriptionResponsePayload(t, list)
	require.NotContains(t, listPayload, "sources")
	subscriptions, ok := listPayload["subscriptions"].([]any)
	require.True(t, ok)
	require.Len(t, subscriptions, 1)
	row := subscriptions[0].(map[string]any)
	require.Equal(t, target, row["target"])
	require.Equal(t, []any{"failed"}, row["events"])
	require.NotContains(t, row, "last")
	require.NotContains(t, row, "last_at")

	for _, args := range []map[string]any{
		{"sources": true},
		{"ref": map[string]any{}},
	} {
		response := callAgentSubscription(
			t,
			f.handler.handleListAgentSubscriptions,
			ctx,
			ws.ActionMCPListSubscriptions,
			args,
		)
		requireSubscriptionToolError(t, response, subscriptionErrorInvalidArgument)
	}
}

func TestSubscriptionResponseBoundsUnicodeLabelAndDetail(t *testing.T) {
	response, err := boundedSubscriptionResponse(&ws.Message{ID: "1", Action: ws.ActionMCPSubscribe}, map[string]any{
		"id": "subscription-id", "label": strings.Repeat("界", 100),
		"detail": strings.Repeat("waiting ", 25), "state": "waiting",
		"events": []string{"failed", "needs_input", "settled"}, "created": true,
	}, 400)
	require.NoError(t, err)
	require.LessOrEqual(t, len(response.Payload), 400)
	require.Equal(t, "subscription-id", subscriptionResponsePayload(t, response)["id"])
}

func TestListSubscriptionsKandevIncludesWakeMetadata(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	target := "session:" + f.targetSession.ID
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": target, "events": []string{"failed"},
	})
	var woken struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &woken))
	require.NotEmpty(t, woken.ID)
	callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "task:" + f.targetTask.ID, "events": []string{"failed"},
	})

	recorded, changed, err := f.repo.RecordOccurrence(ctx, woken.ID, "failed", "failure-1")
	require.NoError(t, err)
	require.True(t, changed)
	require.NotNil(t, recorded.Occurrences["failed"].Pending)
	queuedAt := time.Date(2026, 12, 24, 10, 2, 11, 0, time.UTC)
	_, queued, err := f.repo.MarkOccurrenceQueued(
		ctx, woken.ID, "failed", recorded.Occurrences["failed"].Pending.OccurrenceID,
		f.senderSession.ID, "entry-1", queuedAt,
	)
	require.NoError(t, err)
	require.True(t, queued)

	list := callAgentSubscription(t, f.handler.handleListAgentSubscriptions, ctx, ws.ActionMCPListSubscriptions, map[string]any{})
	rows, ok := subscriptionResponsePayload(t, list)["subscriptions"].([]any)
	require.True(t, ok)
	require.Len(t, rows, 2)
	for _, rawRow := range rows {
		row := rawRow.(map[string]any)
		if row["target"] == target {
			require.Equal(t, "failed", row["last"])
			require.Equal(t, "2026-12-24T10:02:11Z", row["last_at"])
			continue
		}
		require.Equal(t, "task:"+f.targetTask.ID, row["target"])
		require.NotContains(t, row, "last")
		require.NotContains(t, row, "last_at")
	}
}

func TestSubscribeKandevTaskTargetState(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	response := callAgentSubscription(
		t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe,
		map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"failed"}},
	)
	var result struct {
		Label  string `json:"label"`
		State  string `json:"state"`
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &result))
	require.Equal(t, `Task "Target task"`, result.Label)
	require.Equal(t, "running", result.State)
	require.Empty(t, result.Detail)
}

func TestSubscribeKandevModeUpsert(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	args := map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"failed"}, "mode": "wait"}
	created := subscriptionResponsePayload(t, callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, args))
	require.Equal(t, "wait", created["mode"])
	delete(args, "mode")
	updated := subscriptionResponsePayload(t, callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, args))
	require.Equal(t, created["id"], updated["id"])
	require.Equal(t, "wait", updated["mode"])
	args["mode"] = "invalid"
	requireSubscriptionToolError(t, callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, args), subscriptionErrorInvalidArgument)
	list := subscriptionResponsePayload(t, callAgentSubscription(t, f.handler.handleListAgentSubscriptions, ctx, ws.ActionMCPListSubscriptions, map[string]any{}))
	rows := list["subscriptions"].([]any)
	require.Equal(t, "wait", rows[0].(map[string]any)["mode"])
}

func TestSubscriptionToolErrorCodes(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	cases := []struct {
		name    string
		payload map[string]any
		code    string
	}{
		{"invalid target", map[string]any{"target": "other:thing", "events": []string{"failed"}}, subscriptionErrorInvalidArgument},
		{"unknown argument", map[string]any{"target": "task:x", "events": []string{"failed"}, "task_id": "forged"}, subscriptionErrorInvalidArgument},
		{"unsupported event", map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"ready"}}, subscriptionErrorUnsupportedEvent},
		{"ref on task", map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"failed"}, "ref": map[string]any{}}, subscriptionErrorInvalidArgument},
		{"plugin source target not supported", map[string]any{"target": "plugin:plugin/deploy", "events": []string{"failed"}, "ref": map[string]any{}}, subscriptionErrorInvalidArgument},
		{"plugin event target not supported", map[string]any{"target": "plugin:plugin/deploy", "events": []string{"deployment_complete"}}, subscriptionErrorInvalidArgument},
		{"change-request target rejects session event", map[string]any{"target": "https://github.com/kdlbs/kandev/pull/1", "events": []string{"failed"}}, subscriptionErrorUnsupportedEvent},
		{"self session", map[string]any{"target": "session:" + f.senderSession.ID, "events": []string{"failed"}}, subscriptionErrorSelfTarget},
		{"own task settled", map[string]any{"target": "task:" + f.senderTask.ID, "events": []string{"settled"}, "mode": "wait"}, subscriptionErrorWouldNeverSettle},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, tc.payload)
			requireSubscriptionToolError(t, response, tc.code)
		})
	}
}

func TestSubscribeKandevScopeEndAndAdmissionFailures(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	now := time.Now().UTC()
	require.NoError(t, f.repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-foreign-sub", Name: "Other", CreatedAt: now, UpdatedAt: now}))
	require.NoError(t, f.repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-foreign-sub", WorkspaceID: "ws-foreign-sub", Name: "Other"}))
	foreignResult, err := f.handler.taskSvc.CreateTask(ctx, &service.CreateTaskRequest{
		WorkspaceID: "ws-foreign-sub", WorkflowID: "wf-foreign-sub", Title: "Foreign task",
	})
	require.NoError(t, err)
	response := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "task:" + foreignResult.Task.ID, "events": []string{"failed"},
	})
	requireSubscriptionToolError(t, response, subscriptionErrorNotFound)

	missingSession := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "session:missing-session", "events": []string{"failed"},
	})
	requireSubscriptionToolError(t, missingSession, subscriptionErrorNotFound)

	require.NoError(t, f.repo.UpdateTaskSessionState(
		ctx, f.targetSession.ID, models.TaskSessionStateCompleted, "",
	))
	ended := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "session:" + f.targetSession.ID, "events": []string{"failed"},
	})
	requireSubscriptionToolError(t, ended, subscriptionErrorTargetEnded)

	limitFixture := newAgentSubscriptionHandlerFixture(t)
	for index := 1; index < 20; index++ {
		targetID := fmt.Sprintf("admission-target-%02d", index)
		require.NoError(t, limitFixture.repo.CreateTask(context.Background(), &models.Task{
			ID: targetID, WorkspaceID: limitFixture.senderTask.WorkspaceID,
			WorkflowID: limitFixture.targetTask.WorkflowID, Title: targetID,
			State: "in_progress", Priority: "medium",
		}))
	}
	for index := 0; index < 20; index++ {
		targetID := fmt.Sprintf("admission-target-%02d", index)
		if index == 0 {
			targetID = limitFixture.targetTask.ID
		}
		_, _, err := limitFixture.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
			WorkspaceID:      limitFixture.senderTask.WorkspaceID,
			SubscriberTaskID: limitFixture.senderTask.ID, SubscriberSessionID: limitFixture.senderSession.ID,
			TargetKind: models.AgentSubscriptionTargetTask, TargetKey: "task:" + targetID,
			TargetTaskID: targetID, Events: []string{"failed"},
		})
		require.NoError(t, err)
	}
	existing := callAgentSubscription(t, limitFixture.handler.handleSubscribeAgent, limitFixture.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "task:" + limitFixture.targetTask.ID, "events": []string{"failed"},
	})
	var existingResult struct {
		Created bool `json:"created"`
	}
	require.NoError(t, json.Unmarshal(existing.Payload, &existingResult))
	require.False(t, existingResult.Created, "re-subscribing to an existing target succeeds at the limit")
	limited := callAgentSubscription(t, limitFixture.handler.handleSubscribeAgent, limitFixture.context(), ws.ActionMCPSubscribe, map[string]any{
		"target": "session:" + limitFixture.targetSession.ID, "events": []string{"failed"},
	})
	requireSubscriptionToolError(t, limited, subscriptionErrorLimitReached)
}

func TestSubscribeKandevRejectsReciprocalSettledWatches(t *testing.T) {
	t.Run("session target", func(t *testing.T) {
		f := newAgentSubscriptionHandlerFixture(t)
		_, _, err := f.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
			WorkspaceID: f.senderTask.WorkspaceID, SubscriberTaskID: f.targetTask.ID,
			SubscriberSessionID: f.targetSession.ID, TargetKind: models.AgentSubscriptionTargetSession,
			TargetKey: "session:" + f.senderSession.ID, TargetTaskID: f.senderTask.ID,
			TargetSessionID: f.senderSession.ID, Events: []string{"settled"}, Mode: models.AgentSubscriptionModeWait,
		})
		require.NoError(t, err)
		response := callAgentSubscription(
			t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe,
			map[string]any{"target": "session:" + f.targetSession.ID, "events": []string{"settled"}, "mode": "wait"},
		)
		requireSubscriptionToolError(t, response, subscriptionErrorWouldNeverSettle)
	})

	t.Run("task target", func(t *testing.T) {
		f := newAgentSubscriptionHandlerFixture(t)
		_, _, err := f.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
			WorkspaceID: f.senderTask.WorkspaceID, SubscriberTaskID: f.targetTask.ID,
			SubscriberSessionID: f.targetSession.ID, TargetKind: models.AgentSubscriptionTargetTask,
			TargetKey: "task:" + f.senderTask.ID, TargetTaskID: f.senderTask.ID, Events: []string{"settled"}, Mode: models.AgentSubscriptionModeWait,
		})
		require.NoError(t, err)
		response := callAgentSubscription(
			t, f.handler.handleSubscribeAgent, f.context(), ws.ActionMCPSubscribe,
			map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"settled"}, "mode": "wait"},
		)
		requireSubscriptionToolError(t, response, subscriptionErrorWouldNeverSettle)
	})
}

func TestSubscribeKandevRequiresSession(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	response := callAgentSubscription(
		t, f.handler.handleSubscribeAgent, context.Background(), ws.ActionMCPSubscribe,
		map[string]any{"target": "task:" + f.targetTask.ID, "events": []string{"failed"}},
	)
	requireSubscriptionToolError(t, response, subscriptionErrorNoSession)
}

func TestSubscribeKandevReciprocalSettledUpgradeLeavesExistingWatchUnchanged(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	ctx := f.context()
	first := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "session:" + f.targetSession.ID, "events": []string{"failed"},
	})
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(first.Payload, &created))
	for index := 0; index < 19; index++ {
		targetID := fmt.Sprintf("upgrade-limit-target-%02d", index)
		require.NoError(t, f.repo.CreateTask(ctx, &models.Task{ID: targetID, WorkspaceID: f.senderTask.WorkspaceID, WorkflowID: f.targetTask.WorkflowID, Title: targetID, State: "in_progress", Priority: "medium"}))
		_, _, err := f.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
			WorkspaceID: f.senderTask.WorkspaceID, SubscriberTaskID: f.senderTask.ID,
			SubscriberSessionID: f.senderSession.ID, TargetKind: models.AgentSubscriptionTargetTask,
			TargetKey: "task:" + targetID, TargetTaskID: targetID, Events: []string{"failed"},
		})
		require.NoError(t, err)
	}
	_, _, err := f.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
		WorkspaceID: f.senderTask.WorkspaceID, SubscriberTaskID: f.targetTask.ID,
		SubscriberSessionID: f.targetSession.ID, TargetKind: models.AgentSubscriptionTargetSession,
		TargetKey: "session:" + f.senderSession.ID, TargetTaskID: f.senderTask.ID,
		TargetSessionID: f.senderSession.ID, Events: []string{"settled"}, Mode: models.AgentSubscriptionModeWait,
	})
	require.NoError(t, err)

	upgrade := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "session:" + f.targetSession.ID, "events": []string{"failed", "settled"}, "mode": "wait",
	})
	requireSubscriptionToolError(t, upgrade, subscriptionErrorWouldNeverSettle)
	stored, err := f.service.GetAgentSubscription(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"failed"}, stored.Events)
}

func TestUnsubscribeKandevRequiresSessionAndEnforcesOwnership(t *testing.T) {
	f := newAgentSubscriptionHandlerFixture(t)
	noSession := callAgentSubscription(t, f.handler.handleListAgentSubscriptions, context.Background(), ws.ActionMCPListSubscriptions, map[string]any{})
	requireSubscriptionToolError(t, noSession, subscriptionErrorNoSession)
	noSessionUnsubscribe := callAgentSubscription(t, f.handler.handleUnsubscribeAgent, context.Background(), ws.ActionMCPUnsubscribe, map[string]any{
		"subscription_id": "not-found",
	})
	requireSubscriptionToolError(t, noSessionUnsubscribe, subscriptionErrorNoSession)

	ctx := f.context()
	owned, _, err := f.service.AdmitAgentSubscription(context.Background(), &models.AgentSubscription{
		WorkspaceID: f.targetTask.WorkspaceID, SubscriberTaskID: f.targetTask.ID,
		SubscriberSessionID: f.targetSession.ID, TargetKind: models.AgentSubscriptionTargetTask,
		TargetKey: "task:" + f.senderTask.ID, TargetTaskID: f.senderTask.ID, Events: []string{"failed"},
	})
	require.NoError(t, err)
	crossOwner := callAgentSubscription(t, f.handler.handleUnsubscribeAgent, ctx, ws.ActionMCPUnsubscribe, map[string]any{
		"subscription_id": owned.ID,
	})
	requireSubscriptionToolError(t, crossOwner, subscriptionErrorNotFound)

	own := callAgentSubscription(t, f.handler.handleSubscribeAgent, ctx, ws.ActionMCPSubscribe, map[string]any{
		"target": "task:" + f.targetTask.ID, "events": []string{"failed"},
	})
	var result struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(own.Payload, &result))
	removed := callAgentSubscription(t, f.handler.handleUnsubscribeAgent, ctx, ws.ActionMCPUnsubscribe, map[string]any{
		"subscription_id": result.ID,
	})
	require.Equal(t, true, subscriptionResponsePayload(t, removed)["ended"])
	repeated := callAgentSubscription(t, f.handler.handleUnsubscribeAgent, ctx, ws.ActionMCPUnsubscribe, map[string]any{
		"subscription_id": result.ID,
	})
	require.Equal(t, false, subscriptionResponsePayload(t, repeated)["ended"])
}

func TestSubscriptionAdmissionErrorsMapStableCodes(t *testing.T) {
	response, err := subscriptionAdmissionError(
		&ws.Message{ID: "1", Action: ws.ActionMCPSubscribe},
		repoerrors.ErrAgentSubscriptionWouldNeverSettle,
	)
	require.NoError(t, err)
	requireSubscriptionToolError(t, response, subscriptionErrorWouldNeverSettle)
}
