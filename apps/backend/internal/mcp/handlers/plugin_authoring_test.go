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

func TestParsePluginCardDataUndoAllowsMissingScope(t *testing.T) {
	request, err := parsePluginCardDataChange(map[string]json.RawMessage{
		"id": json.RawMessage(`"chat-card"`), "undo": json.RawMessage(`true`),
	})
	require.NoError(t, err)
	require.True(t, request.Undo)
	require.False(t, request.ScopeProvided)

	_, err = parsePluginCardDataChange(map[string]json.RawMessage{
		"id": json.RawMessage(`"chat-card"`), "undo": json.RawMessage(`true`),
		"selection": json.RawMessage(`3`),
	})
	require.Error(t, err, "scope arguments must be passed together when supplied")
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

type fakePluginCards struct {
	applyReqs     []plugins.CardApplyRequest
	rollbackReqs  []plugins.CardRollbackRequest
	removeReqs    []plugins.CardRemoveRequest
	pageReqs      []plugins.CardPageRequest
	refreshReqs   []plugins.CardRefreshRequest
	authors       []plugins.Author
	state         plugins.CardState
	applyValue    plugins.CardState
	rollbackValue plugins.CardState
	removeValue   plugins.CardState
	pageValue     plugins.CardState
	refreshValue  plugins.CardState
	applyErr      error
	rollbackErr   error
	removeErr     error
	pageErr       error
	stateErr      error
	dataReadReqID string
	dataChanges   []plugins.CardDataChangeRequest
	dataResult    plugins.CardDataResult
	dataErr       error
}

func (f *fakePluginCards) Apply(_ context.Context, author plugins.Author, req plugins.CardApplyRequest) (plugins.CardState, error) {
	f.authors = append(f.authors, author)
	f.applyReqs = append(f.applyReqs, req)
	return f.applyValue, f.applyErr
}

func (f *fakePluginCards) Rollback(author plugins.Author, req plugins.CardRollbackRequest) (plugins.CardState, error) {
	f.authors = append(f.authors, author)
	f.rollbackReqs = append(f.rollbackReqs, req)
	return f.rollbackValue, f.rollbackErr
}

func (f *fakePluginCards) Remove(author plugins.Author, req plugins.CardRemoveRequest) (plugins.CardState, error) {
	f.authors = append(f.authors, author)
	f.removeReqs = append(f.removeReqs, req)
	return f.removeValue, f.removeErr
}

func (f *fakePluginCards) Page(author plugins.Author, req plugins.CardPageRequest) (plugins.CardState, error) {
	f.authors = append(f.authors, author)
	f.pageReqs = append(f.pageReqs, req)
	return f.pageValue, f.pageErr
}

func (f *fakePluginCards) SetRefresh(author plugins.Author, req plugins.CardRefreshRequest) (plugins.CardState, error) {
	f.authors = append(f.authors, author)
	f.refreshReqs = append(f.refreshReqs, req)
	return f.refreshValue, nil
}

func (f *fakePluginCards) State(viewer plugins.Author) (plugins.CardState, error) {
	f.authors = append(f.authors, viewer)
	return f.state, f.stateErr
}

func (f *fakePluginCards) ReadData(viewer plugins.Author, id string) (plugins.CardDataResult, error) {
	f.authors = append(f.authors, viewer)
	f.dataReadReqID = id
	return f.dataResult, f.dataErr
}

func (f *fakePluginCards) ChangeData(author plugins.Author, req plugins.CardDataChangeRequest) (plugins.CardDataResult, error) {
	f.authors = append(f.authors, author)
	f.dataChanges = append(f.dataChanges, req)
	return f.dataResult, f.dataErr
}

func newPluginAuthoringHandlersWithCardsForTest(
	t *testing.T, authorizer pluginAuthorizer, drafts plugins.DraftService, cards pluginCards,
) (*Handlers, *ws.Dispatcher) {
	t.Helper()
	h, d := newPluginAuthoringHandlersForTest(t, authorizer, drafts)
	if cards != nil {
		h.SetPluginCards(cards)
		h2 := ws.NewDispatcher()
		h.RegisterHandlers(h2)
		return h, h2
	}
	return h, d
}

func TestAuthorToolsHandlersAbsentWithoutWiring(t *testing.T) {
	_, dispatcher := newPluginAuthoringHandlersForTest(t, nil, nil)
	for _, action := range []string{
		ws.ActionMCPCreatePlugin, ws.ActionMCPCheckPlugin, ws.ActionMCPListPlugins,
		ws.ActionMCPApplyPlugin, ws.ActionMCPRollbackPlugin, ws.ActionMCPRemovePlugin, ws.ActionMCPSetPluginPage,
		ws.ActionMCPReadPluginCardData, ws.ActionMCPChangePluginCardData, ws.ActionMCPSetPluginRefresh,
	} {
		require.False(t, dispatcher.HasHandler(action))
	}
	_, authorizerOnly := newPluginAuthoringHandlersForTest(t, authorHandlerAuthorizer(), nil)
	require.False(t, authorizerOnly.HasHandler(ws.ActionMCPCreatePlugin))
	_, draftsOnly := newPluginAuthoringHandlersForTest(t, nil, &fakeDraftService{})
	require.False(t, draftsOnly.HasHandler(ws.ActionMCPCreatePlugin))
	_, withoutCards := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, nil,
	)
	require.True(t, withoutCards.HasHandler(ws.ActionMCPListPlugins))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPApplyPlugin))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPRollbackPlugin))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPRemovePlugin))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPSetPluginPage))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPReadPluginCardData))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPChangePluginCardData))
	require.False(t, withoutCards.HasHandler(ws.ActionMCPSetPluginRefresh))
	_, withCards := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, &fakePluginCards{},
	)
	require.True(t, withCards.HasHandler(ws.ActionMCPApplyPlugin))
	require.True(t, withCards.HasHandler(ws.ActionMCPRollbackPlugin))
	require.True(t, withCards.HasHandler(ws.ActionMCPRemovePlugin))
	require.True(t, withCards.HasHandler(ws.ActionMCPSetPluginPage))
	require.True(t, withCards.HasHandler(ws.ActionMCPReadPluginCardData))
	require.True(t, withCards.HasHandler(ws.ActionMCPChangePluginCardData))
	require.True(t, withCards.HasHandler(ws.ActionMCPSetPluginRefresh))
}

func TestAuthorToolsHandlersNeverApproveOrAllow(t *testing.T) {
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, &fakePluginCards{},
	)
	for _, action := range []string{
		"mcp.approve_home_card", "mcp.allow_home_card", "mcp.consent_home_card",
	} {
		require.False(t, dispatcher.HasHandler(action), action)
	}
}

func TestAuthorToolsHandlersListIncludesCardState(t *testing.T) {
	drafts := &fakeDraftService{
		listValue: plugins.DraftListResult{Drafts: []plugins.DraftSummary{{
			ID: "chat-0123456789abcdef", Title: "My agent", Revision: 2, Checked: true, Digest: "digest",
		}}},
	}
	cards := &fakePluginCards{state: plugins.CardState{
		Revision: 4,
		Card:     &plugins.CardVersion{DraftID: "chat-0123456789abcdef", DraftRevision: 2, Title: "My agent", Digest: "digest"},
		CanUndo:  true,
		Last:     &plugins.CardOutcome{Operation: "op-1", Kind: plugins.CardKindApply, Status: plugins.CardStatusApplied},
		Cards: []plugins.CardView{{
			ID: "chat-0123456789abcdef", Title: "My agent", Revision: 4, CanUndo: true,
			Card: &plugins.CardVersion{DraftID: "chat-0123456789abcdef", DraftRevision: 2, Title: "My agent", Digest: "digest"},
			Last: &plugins.CardOutcome{Operation: "op-1", Kind: plugins.CardKindApply, Status: plugins.CardStatusApplied},
		}},
	}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(t, authorHandlerAuthorizer(), drafts, cards)

	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	var payload struct {
		Drafts []plugins.DraftSummary `json:"drafts"`
		Card   plugins.CardState      `json:"card"`
		Cards  []pluginCardSummary    `json:"cards"`
		Next   string                 `json:"next"`
	}
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(response.Payload, &fields))
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Len(t, payload.Drafts, 1)
	require.Equal(t, "chat-0123456789abcdef", payload.Drafts[0].ID)
	require.Equal(t, uint64(4), payload.Card.Revision)
	require.True(t, payload.Card.CanUndo)
	require.NotNil(t, payload.Card.Card)
	require.Equal(t, "My agent", payload.Card.Card.Title)
	require.Equal(t, plugins.CardStatusApplied, payload.Card.Last.Status)
	require.NotContains(t, fields, "state")
	require.Len(t, payload.Cards, 1)
	require.Equal(t, "live", payload.Cards[0].State)
	require.Empty(t, payload.Cards[0].Next)
	require.Equal(t, "To add a card call create_home_card_kandev. To change one call check_home_card_kandev with its id and complete source.", payload.Next)
}

func TestAuthorToolsHandlersApplyAndRollback(t *testing.T) {
	cards := &fakePluginCards{
		applyValue: plugins.CardState{
			Revision: 4,
			Pending: &plugins.CardPendingState{
				Operation: "op-apply", Kind: plugins.CardKindApply,
				Target: plugins.CardVersion{DraftID: "chat-0123456789abcdef", DraftRevision: 2, Title: "My agent", Digest: "digest"},
			},
		},
		rollbackValue: plugins.CardState{Revision: 5, CanUndo: false},
		removeValue:   plugins.CardState{Revision: 6, CanUndo: true},
		pageValue:     plugins.CardState{Revision: 7, CanUndo: true},
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)

	applied, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPApplyPlugin, map[string]any{
		"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": "digest", "baseSelection": 3,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, applied.Type)
	require.Equal(t, []plugins.CardApplyRequest{{
		RequestID: "r3", ID: "chat-0123456789abcdef", Draft: 2, Digest: "digest", BaseSelection: 3,
	}}, cards.applyReqs)

	rolledBack, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPRollbackPlugin, map[string]any{
		"requestId": "r4", "id": "chat-0123456789abcdef", "baseSelection": 4,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, rolledBack.Type)
	require.Equal(t, []plugins.CardRollbackRequest{{
		RequestID: "r4", ID: "chat-0123456789abcdef", BaseSelection: 4, RequireRemovalConfirmation: true,
	}}, cards.rollbackReqs)

	removed, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPRemovePlugin, map[string]any{
		"requestId": "r5", "id": "chat-0123456789abcdef", "baseSelection": 5,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, removed.Type)
	require.Equal(t, []plugins.CardRemoveRequest{{
		RequestID: "r5", ID: "chat-0123456789abcdef", BaseSelection: 5,
	}}, cards.removeReqs)
	paged, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPSetPluginPage, map[string]any{
		"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": 6, "page": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, paged.Type)
	require.Equal(t, []plugins.CardPageRequest{{
		RequestID: "r6", ID: "chat-0123456789abcdef", BaseSelection: 6, Page: true,
	}}, cards.pageReqs)
	require.Len(t, cards.authors, 4)
	require.Equal(t, "user-1", cards.authors[0].UserID)
	require.Equal(t, "ws-1", cards.authors[0].WorkspaceID)
	require.Equal(t, "session-1", cards.authors[1].SessionID)
	require.Equal(t, "session-1", cards.authors[2].SessionID)
	require.Equal(t, "session-1", cards.authors[3].SessionID)
}

func TestAuthorToolsHandlersApplyRollbackParseStrictly(t *testing.T) {
	cards := &fakePluginCards{}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	cases := []struct {
		action  string
		payload map[string]any
	}{
		{ws.ActionMCPApplyPlugin, map[string]any{"id": "chat-0123456789abcdef", "draft": 2, "digest": "digest", "baseSelection": 0}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": "digest", "baseSelection": 0, "extra": true}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": "digest"}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": "2", "digest": "digest", "baseSelection": 0}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 0, "digest": "digest", "baseSelection": 0}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 1.5, "digest": "digest", "baseSelection": 0}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": "digest", "baseSelection": -1}},
		{ws.ActionMCPApplyPlugin, map[string]any{"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": nil, "baseSelection": 0}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r4", "draft": 2, "baseSelection": 1}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r4", "id": "chat-0123456789abcdef"}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r4", "id": "chat-0123456789abcdef", "baseSelection": "1"}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r4", "id": "chat-0123456789abcdef", "baseSelection": 1.5}},
		{ws.ActionMCPRollbackPlugin, map[string]any{"requestId": "r4", "id": "chat-0123456789abcdef", "baseSelection": 1, "other": true}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r5", "baseSelection": 1}},
		{ws.ActionMCPRemovePlugin, map[string]any{"id": "chat-0123456789abcdef", "baseSelection": 1}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r5", "id": "chat-0123456789abcdef"}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r5", "id": "chat-0123456789abcdef", "baseSelection": "1"}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r5", "id": "chat-0123456789abcdef", "baseSelection": -1}},
		{ws.ActionMCPRemovePlugin, map[string]any{"requestId": "r5", "id": "chat-0123456789abcdef", "baseSelection": 1, "approve": true}},
		{ws.ActionMCPSetPluginPage, map[string]any{"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": 1}},
		{ws.ActionMCPSetPluginPage, map[string]any{"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": 1, "page": "yes"}},
		{ws.ActionMCPSetPluginPage, map[string]any{"requestId": "r6", "id": "chat-0123456789abcdef", "baseSelection": 1, "page": true, "extra": true}},
	}
	for _, tc := range cases {
		response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, tc.action, tc.payload))
		require.NoError(t, err)
		var payload ws.ErrorPayload
		require.NoError(t, json.Unmarshal(response.Payload, &payload))
		require.Equal(t, ws.ErrorCodeBadRequest, payload.Code, "%s %v", tc.action, tc.payload)
	}
	require.Empty(t, cards.applyReqs)
	require.Empty(t, cards.rollbackReqs)
	require.Empty(t, cards.removeReqs)
	require.Empty(t, cards.pageReqs)
	require.Empty(t, cards.refreshReqs)
}

func TestAuthorToolsHandlersApplyConflictReportsCardRevision(t *testing.T) {
	cards := &fakePluginCards{
		applyErr: &plugins.DraftConflictError{Reason: "the card has changed; list and retry", CurrentRevision: 7},
	}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPApplyPlugin, map[string]any{
		"requestId": "r3", "id": "chat-0123456789abcdef", "draft": 2, "digest": "digest", "baseSelection": 6,
	}))
	require.NoError(t, err)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Equal(t, ws.ErrorCodeConflict, payload.Code)
	require.Equal(t, "the card has changed; list and retry", payload.Message)
	require.Equal(t, float64(7), payload.Details["revision"])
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
		"requestId": "r1", "title": "My agent", "recipe": "status", "draftOnly": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, created.Type)
	require.Equal(t, []plugins.DraftCreateRequest{{RequestID: "r1", Title: "My agent", Recipe: "status", DraftOnly: true}}, drafts.createReqs)

	checked, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPCheckPlugin, map[string]any{
		"requestId": "r2", "id": "chat-0123456789abcdef", "baseDraft": 1, "title": "My agent", "source": "source", "draftOnly": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, checked.Type)
	require.Equal(t, []plugins.DraftCheckRequest{{
		RequestID: "r2", ID: "chat-0123456789abcdef", BaseDraft: 1, Title: "My agent", Source: "source", DraftOnly: true,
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

func TestAuthorToolsHandlersListIncludesLeftoverLast(t *testing.T) {
	cards := &fakePluginCards{state: plugins.CardState{
		Leftovers: []plugins.CardView{{
			ID: "chat-dead", Title: "Declined card", Revision: 0,
			Last: &plugins.CardOutcome{Operation: "op-1", Kind: plugins.CardKindApply, Status: plugins.CardStatusDeclined},
		}},
	}}
	_, dispatcher := newPluginAuthoringHandlersWithCardsForTest(
		t, authorHandlerAuthorizer(), &fakeDraftService{}, cards,
	)
	response, err := dispatcher.Dispatch(canvasExecutionContext(), makeWSMessage(t, ws.ActionMCPListPlugins, map[string]any{}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, response.Type)
	var payload struct {
		Cards []pluginCardSummary `json:"cards"`
		Card  plugins.CardState   `json:"card"`
	}
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	require.Len(t, payload.Cards, 1)
	require.Equal(t, "chat-dead", payload.Cards[0].ID)
	require.Equal(t, "Declined card", payload.Cards[0].Title)
	require.NotNil(t, payload.Cards[0].Last)
	require.Equal(t, plugins.CardStatusDeclined, payload.Cards[0].Last.Status)
	require.Equal(t, "not_on_home", payload.Cards[0].State)
	require.Equal(t, "The user chose Not now. Tell them; do not try again unless they ask.", payload.Cards[0].Next)
	require.Empty(t, payload.Card.Cards)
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

func TestPluginCardSummariesIncludePageAndAddress(t *testing.T) {
	cards := []plugins.CardView{
		{ID: "chat-a", Title: "A", Page: true},
		{ID: "chat-b", Title: "B"},
	}
	summaries := pluginCardSummaries(cards, "", false)
	require.True(t, summaries[0].Page)
	require.Equal(t, "/pages/chat-a", summaries[0].Address)
	require.False(t, summaries[1].Page)
	require.Empty(t, summaries[1].Address)
}
