package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type fakePluginAuthorizer struct {
	author plugins.Author
	err    error
	tasks  []string
	sess   []string
}

func (f *fakePluginAuthorizer) Authorize(_ context.Context, taskID, sessionID string) (plugins.Author, error) {
	f.tasks = append(f.tasks, taskID)
	f.sess = append(f.sess, sessionID)
	if f.err != nil {
		return plugins.Author{}, f.err
	}
	return f.author, nil
}

type fakeDraftService struct {
	createReqs  []plugins.DraftCreateRequest
	checkReqs   []plugins.DraftCheckRequest
	listReqs    []plugins.DraftListRequest
	authors     []plugins.Author
	createValue any
	checkValue  any
	listValue   any
	createErr   error
	checkErr    error
	listErr     error
}

func (f *fakeDraftService) CreateDraft(_ context.Context, author plugins.Author, req plugins.DraftCreateRequest) (any, error) {
	f.authors = append(f.authors, author)
	f.createReqs = append(f.createReqs, req)
	return f.createValue, f.createErr
}

func (f *fakeDraftService) CheckDraft(_ context.Context, author plugins.Author, req plugins.DraftCheckRequest) (any, error) {
	f.authors = append(f.authors, author)
	f.checkReqs = append(f.checkReqs, req)
	return f.checkValue, f.checkErr
}

func (f *fakeDraftService) ListDrafts(_ context.Context, author plugins.Author, req plugins.DraftListRequest) (any, error) {
	f.authors = append(f.authors, author)
	f.listReqs = append(f.listReqs, req)
	return f.listValue, f.listErr
}

func newPluginAuthoringHandlersForTest(
	t *testing.T, authorizer pluginAuthorizer, drafts plugins.DraftService,
) (*Handlers, *ws.Dispatcher) {
	t.Helper()
	h := NewHandlers(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, testLogger(t))
	if authorizer != nil || drafts != nil {
		h.SetPluginAuthoring(authorizer, drafts)
	}
	d := ws.NewDispatcher()
	h.RegisterHandlers(d)
	return h, d
}

func authorHandlerAuthorizer() *fakePluginAuthorizer {
	return &fakePluginAuthorizer{author: plugins.Author{
		UserID: "user-1", WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "session-1",
	}}
}

func TestAuthorToolsHandlersAbsentWithoutWiring(t *testing.T) {
	_, dispatcher := newPluginAuthoringHandlersForTest(t, nil, nil)
	for _, action := range []string{ws.ActionMCPCreatePlugin, ws.ActionMCPCheckPlugin, ws.ActionMCPListPlugins} {
		require.False(t, dispatcher.HasHandler(action))
	}
	_, authorizerOnly := newPluginAuthoringHandlersForTest(t, authorHandlerAuthorizer(), nil)
	require.False(t, authorizerOnly.HasHandler(ws.ActionMCPCreatePlugin))
	_, draftsOnly := newPluginAuthoringHandlersForTest(t, nil, &fakeDraftService{})
	require.False(t, draftsOnly.HasHandler(ws.ActionMCPCreatePlugin))
}

func TestAuthorToolsHandlersRequireBoundExecutionContext(t *testing.T) {
	authorizer := authorHandlerAuthorizer()
	drafts := &fakeDraftService{listValue: plugins.DraftListResult{}}
	_, dispatcher := newPluginAuthoringHandlersForTest(t, authorizer, drafts)
	message := makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{})

	response, err := dispatcher.Dispatch(context.Background(), message)
	require.NoError(t, err)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeUnauthorized, payload.Code)
	require.Empty(t, authorizer.tasks)
	require.Empty(t, drafts.listReqs)
}

func TestAuthorToolsHandlersRejectIdentityFields(t *testing.T) {
	authorizer := authorHandlerAuthorizer()
	drafts := &fakeDraftService{}
	_, dispatcher := newPluginAuthoringHandlersForTest(t, authorizer, drafts)
	cases := []struct {
		action  string
		payload map[string]any
	}{
		{ws.ActionMCPCreatePlugin, map[string]any{
			"requestId": "r1", "title": "My agent", "recipe": "status", "task_id": "task-foreign",
		}},
		{ws.ActionMCPCheckPlugin, map[string]any{
			"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1, "title": "My agent",
			"source": "x", "session_id": "session-foreign",
		}},
		{ws.ActionMCPListPlugins, map[string]any{"workspace_id": "ws-foreign"}},
		{ws.ActionMCPListPlugins, map[string]any{"user_id": "user-foreign"}},
	}
	for _, tc := range cases {
		response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, tc.action, tc.payload))
		require.NoError(t, err)
		var payload ws.ErrorPayload
		require.NoError(t, json.Unmarshal(response.Payload, &payload))
		require.Equal(t, ws.ErrorCodeBadRequest, payload.Code, tc.action)
	}
	require.Empty(t, authorizer.tasks)
	require.Empty(t, drafts.createReqs)
	require.Empty(t, drafts.checkReqs)
	require.Empty(t, drafts.listReqs)
}

func TestAuthorToolsHandlersDenyBeforeDraftService(t *testing.T) {
	for name, authErr := range map[string]error{
		"denied reason": fmt.Errorf("%w: start a chat from Home", plugins.ErrAuthoringDenied),
		"unexpected":    errors.New("internal detail that must not leak"),
	} {
		t.Run(name, func(t *testing.T) {
			authorizer := &fakePluginAuthorizer{err: authErr}
			drafts := &fakeDraftService{}
			_, dispatcher := newPluginAuthoringHandlersForTest(t, authorizer, drafts)
			message := makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
				"requestId": "r1", "title": "My agent", "recipe": "status",
			})
			response, err := dispatcher.Dispatch(canvasExecutionContext(), message)
			require.NoError(t, err)
			var payload ws.ErrorPayload
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, ws.ErrorCodeForbidden, payload.Code)
			require.NotContains(t, payload.Message, "internal detail")
			require.Empty(t, drafts.createReqs)
		})
	}
}

func TestAuthorToolsHandlersHappyPath(t *testing.T) {
	authorizer := authorHandlerAuthorizer()
	drafts := &fakeDraftService{
		createValue: plugins.DraftCreateResult{ID: "chat-0123456789abcdef", Revision: 1, Title: "My agent", Recipe: "status", Source: "starter"},
		checkValue:  plugins.DraftCheckResult{ID: "chat-0123456789abcdef", Revision: 2, OK: true, Digest: "digest"},
		listValue:   plugins.DraftListResult{Drafts: []plugins.DraftSummary{{ID: "chat-0123456789abcdef", Title: "My agent", Revision: 2, Checked: true, Digest: "digest"}}},
	}
	_, dispatcher := newPluginAuthoringHandlersForTest(t, authorizer, drafts)

	created, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCreatePlugin, map[string]any{
		"requestId": "r1", "title": "My agent", "recipe": "status",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, created.Type)
	require.Equal(t, []plugins.DraftCreateRequest{{RequestID: "r1", Title: "My agent", Recipe: "status"}}, drafts.createReqs)

	checked, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1, "title": "My agent", "source": "source",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, checked.Type)
	require.Equal(t, []plugins.DraftCheckRequest{{
		RequestID: "r2", ID: "chat-0123456789abcdef", BaseDraft: 1, Title: "My agent", Source: "source",
	}}, drafts.checkReqs)

	listed, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{
		"id": "chat-0123456789abcdef",
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, listed.Type)
	require.Equal(t, []plugins.DraftListRequest{{ID: "chat-0123456789abcdef"}}, drafts.listReqs)

	require.Equal(t, []string{"task-1", "task-1", "task-1"}, authorizer.tasks)
	require.Equal(t, []string{"session-1", "session-1", "session-1"}, authorizer.sess)
	require.Len(t, drafts.authors, 3)
	require.Equal(t, "user-1", drafts.authors[0].UserID)
	require.Equal(t, "ws-1", drafts.authors[0].WorkspaceID)
}

func TestAuthorToolsHandlersParseArgumentsStrictly(t *testing.T) {
	authorizer := authorHandlerAuthorizer()
	drafts := &fakeDraftService{}
	_, dispatcher := newPluginAuthoringHandlersForTest(t, authorizer, drafts)
	cases := []struct {
		action  string
		payload map[string]any
	}{
		{ws.ActionMCPCreatePlugin, map[string]any{"requestId": "r1", "title": "My agent"}},
		{ws.ActionMCPCreatePlugin, map[string]any{"requestId": "r1", "title": "My agent", "recipe": "status", "extra": true}},
		{ws.ActionMCPCreatePlugin, map[string]any{"requestId": 1, "title": "My agent", "recipe": "status"}},
		{ws.ActionMCPCheckPlugin, map[string]any{"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1, "title": "My agent"}},
		{ws.ActionMCPCheckPlugin, map[string]any{"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": "1", "title": "My agent", "source": "x"}},
		{ws.ActionMCPCheckPlugin, map[string]any{"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 0, "title": "My agent", "source": "x"}},
		{ws.ActionMCPCheckPlugin, map[string]any{"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1.5, "title": "My agent", "source": "x"}},
		{ws.ActionMCPCheckPlugin, map[string]any{"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1, "title": "My agent", "source": nil}},
		{ws.ActionMCPListPlugins, map[string]any{"id": 4}},
		{ws.ActionMCPListPlugins, map[string]any{"other": "x"}},
	}
	for _, tc := range cases {
		response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, tc.action, tc.payload))
		require.NoError(t, err)
		var payload ws.ErrorPayload
		require.NoError(t, json.Unmarshal(response.Payload, &payload))
		require.Equal(t, ws.ErrorCodeBadRequest, payload.Code, "%s %v", tc.action, tc.payload)
	}
	require.Empty(t, drafts.createReqs)
	require.Empty(t, drafts.checkReqs)
	require.Empty(t, drafts.listReqs)
}

func TestAuthorToolsHandlersMapDraftErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		code     string
		revision float64
	}{
		{name: "not found", err: plugins.ErrDraftNotFound, code: ws.ErrorCodeNotFound},
		{name: "conflict", err: &plugins.DraftConflictError{Reason: "draft has changed", CurrentRevision: 3}, code: ws.ErrorCodeConflict, revision: 3},
		{name: "validation", err: fmt.Errorf("%w: title is required", plugins.ErrDraftValidation), code: ws.ErrorCodeValidation},
		{name: "denied", err: fmt.Errorf("%w: no", plugins.ErrAuthoringDenied), code: ws.ErrorCodeForbidden},
		{name: "internal", err: errors.New("secret /private/path detail"), code: ws.ErrorCodeInternalError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			drafts := &fakeDraftService{listErr: tc.err}
			_, dispatcher := newPluginAuthoringHandlersForTest(t, authorHandlerAuthorizer(), drafts)
			response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
			require.NoError(t, err)
			var payload ws.ErrorPayload
			require.NoError(t, json.Unmarshal(response.Payload, &payload))
			require.Equal(t, tc.code, payload.Code)
			require.NotContains(t, payload.Message, "secret")
			require.NotContains(t, payload.Message, "/private/path")
			if tc.revision > 0 {
				require.Equal(t, tc.revision, payload.Details["revision"])
			}
		})
	}
}
