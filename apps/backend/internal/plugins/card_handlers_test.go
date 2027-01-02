package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
)

func newCardHandlerEnv(
	t *testing.T, localAllowed bool, identity *authn.Identity,
) (*gin.Engine, *fakeDataViewSource, *CardStore, *fakeCardDrafts) {
	t.Helper()
	svc, _, _ := newTestService(t)
	svc.workbenchEnabled = true
	source := newFakeDataViewSource()
	svc.SetDataViewSource(source)
	drafts := newFakeCardDrafts()
	cards := NewCardStore(t.TempDir(), drafts, soloResult(true, false), nil)
	svc.SetChatCards(cards, localAllowed)
	gin.SetMode(gin.TestMode)
	router := gin.New()
	if identity != nil {
		router.Use(func(ctx *gin.Context) {
			authn.SetOnGin(ctx, *identity)
			ctx.Next()
		})
	}
	RegisterRoutes(router, svc, nil, testLogger(t))
	return router, source, cards, drafts
}

func TestChatCardRoutesRequireWorkbench(t *testing.T) {
	svc, _, _ := newTestService(t)
	router := gin.New()
	RegisterRoutes(router, svc, nil, testLogger(t))
	rec := cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusNotFound, rec.Code)

	svc.workbenchEnabled = true
	router = gin.New()
	RegisterRoutes(router, svc, nil, testLogger(t))
	rec = cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func cardHandlerRequest(
	t *testing.T, router http.Handler, method, path string, body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == nil {
		reader = strings.NewReader("")
	} else {
		data, err := json.Marshal(body)
		require.NoError(t, err)
		reader = strings.NewReader(string(data))
	}
	req := httptest.NewRequest(method, "/api/plugins/chat-card/v1/"+path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func decodeCardValue[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var wrapper struct {
		Value T `json:"value"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &wrapper), rec.Body.String())
	return wrapper.Value
}

func TestCardHandlersRequireIdentity(t *testing.T) {
	router, _, _, _ := newCardHandlerEnv(t, true, nil)
	paths := []struct{ method, path string }{
		{http.MethodGet, "state?workspace_id=ws-1"},
		{http.MethodGet, "module/digest?workspace_id=ws-1"},
		{http.MethodPost, "data"},
		{http.MethodPost, "claim"},
		{http.MethodPost, "entry"},
		{http.MethodPost, "confirm"},
		{http.MethodPost, "fail"},
		{http.MethodPost, "undo"},
		{http.MethodPost, "remove"},
		{http.MethodPost, "refresh"},
	}
	for _, tc := range paths {
		var body any
		if tc.method == http.MethodPost {
			body = map[string]any{}
		}
		rec := cardHandlerRequest(t, router, tc.method, tc.path, body)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s", tc.method, tc.path)
	}

	noSession := authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin}
	router, _, _, _ = newCardHandlerEnv(t, true, &noSession)
	rec := cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestCardHandlersDenyForbiddenCases(t *testing.T) {
	member := authn.Identity{UserID: "member-1", Role: authn.RoleMember, SessionID: "sess-member"}
	router, source, _, _ := newCardHandlerEnv(t, true, &member)
	source.workspaceErrors["ws-1"] = errors.New("not a member")

	rec := cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	require.Equal(t, "private, no-store", rec.Header().Get("Cache-Control"))

	rec = cardHandlerRequest(t, router, http.MethodGet, "state", nil)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	delete(source.workspaceErrors, "ws-1")
	rec = cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rec = cardHandlerRequest(t, router, http.MethodPost, "claim", map[string]any{
		"workspaceId": "ws-1", "operation": "op-1",
	})
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	rec = cardHandlerRequest(t, router, http.MethodPost, "undo", map[string]any{
		"workspaceId": "ws-1", "revision": 1, "requestId": "r1",
	})
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	rec = cardHandlerRequest(t, router, http.MethodPost, "remove", map[string]any{
		"workspaceId": "ws-1", "id": "chat-1", "revision": 1, "requestId": "r1",
	})
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	rec = cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": "chat-1", "action": cardRefreshActionPause,
	})
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	synthetic := dataSyntheticUser()
	router, _, _, _ = newCardHandlerEnv(t, false, &synthetic)
	rec = cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)
	rec = cardHandlerRequest(t, router, http.MethodPost, "claim", map[string]any{
		"workspaceId": "ws-1", "operation": "op-1",
	})
	requireDataCode(t, rec, http.StatusForbidden, dataCodeDenied)

	router, _, _, _ = newCardHandlerEnv(t, true, &synthetic)
	rec = cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state := decodeCardValue[CardState](t, rec)
	require.Nil(t, state.Card)
}

func TestCardHandlersTrialRoundTrip(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	module := []byte("window.registerKandevPlugin(\"chat-cards-1\", {});")
	candidate := drafts.add(author, "chat-cards-1", 1, "My agent", module)
	applied, err := cards.Apply(context.Background(), author, CardApplyRequest{
		RequestID: "apply-1", ID: candidate.ID, Draft: 1, Digest: candidate.Digest, BaseSelection: 0,
	})
	require.NoError(t, err)
	operation := applied.Pending.Operation

	rec := cardHandlerRequest(t, router, http.MethodPost, "claim", map[string]any{
		"workspaceId": "ws-1", "operation": operation,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Header().Get("Cache-Control"), "private, no-store")
	claim := decodeCardValue[CardClaim](t, rec)
	require.NotEmpty(t, claim.Handle)
	require.Equal(t, candidate.Digest, claim.Target.Digest)

	rec = cardHandlerRequest(t, router, http.MethodGet, "module/"+candidate.Digest+"?workspace_id=ws-1", nil)
	requireDataCode(t, rec, http.StatusNotFound, "notFound")

	entryBody := map[string]any{
		"workspaceId": "ws-1", "operation": operation, "handle": claim.Handle,
	}
	rec = cardHandlerRequest(t, router, http.MethodPost, "entry", entryBody)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript"))
	require.Equal(t, module, rec.Body.Bytes())
	rec = cardHandlerRequest(t, router, http.MethodPost, "entry", entryBody)
	requireDataCode(t, rec, http.StatusConflict, "conflict")

	rec = cardHandlerRequest(t, router, http.MethodPost, "confirm", map[string]any{
		"workspaceId": "ws-1", "operation": operation, "handle": claim.Handle,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	confirmed := decodeCardValue[CardState](t, rec)
	require.NotNil(t, confirmed.Card)
	require.Equal(t, candidate.Digest, confirmed.Card.Digest)
	require.True(t, confirmed.CanUndo)

	rec = cardHandlerRequest(t, router, http.MethodGet, "state?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state := decodeCardValue[CardState](t, rec)
	require.NotNil(t, state.Card)
	require.Equal(t, candidate.Digest, state.Card.Digest)

	rec = cardHandlerRequest(t, router, http.MethodGet, "module/"+candidate.Digest+"?workspace_id=ws-1", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.True(t, strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript"))
	require.Equal(t, module, rec.Body.Bytes())

	rec = cardHandlerRequest(t, router, http.MethodPost, "undo", map[string]any{
		"workspaceId": "ws-1", "revision": state.Revision, "requestId": "undo-1",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	removed := decodeCardValue[CardState](t, rec)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.NotNil(t, removed.Last)
	require.Equal(t, CardKindRemove, removed.Last.Kind)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)

	rec = cardHandlerRequest(t, router, http.MethodGet, "module/"+candidate.Digest+"?workspace_id=ws-1", nil)
	requireDataCode(t, rec, http.StatusNotFound, "notFound")
}

func TestCardHandlersValidateMutationBody(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, _, _ := newCardHandlerEnv(t, true, &synthetic)
	req := httptest.NewRequest(http.MethodPost, "/api/plugins/chat-card/v1/claim", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusUnsupportedMediaType, rec.Code)

	req = httptest.NewRequest(http.MethodPost, "/api/plugins/chat-card/v1/claim", strings.NewReader(`{`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCardDataHandlerUsesIndependentBodyLimit(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	live, candidate, _ := publishCard(t, cards, drafts, author, "chat-data-route", "Data", []byte("module"), 0)
	largeEnoughForSavedData := strings.Repeat("x", 8<<10)
	rec := cardHandlerRequest(t, router, http.MethodPost, "data", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "key": "notes", "value": largeEnoughForSavedData,
		"baseRevision": 0, "selection": live.Revision, "changed": 0, "digest": candidate.Digest, "requestId": "write-one",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	result := decodeCardValue[struct {
		Value     string `json:"value"`
		Revision  uint64 `json:"revision"`
		Selection uint64 `json:"selection"`
		Changed   uint64 `json:"changed"`
		Digest    string `json:"digest"`
	}](t, rec)
	require.Equal(t, largeEnoughForSavedData, result.Value)
	require.Equal(t, uint64(1), result.Revision)
	require.Equal(t, live.Revision, result.Selection)
	require.Equal(t, candidate.Digest, result.Digest)

	tooLargeForRequest := strings.Repeat("x", cardSavedDataBodyLimit)
	rec = cardHandlerRequest(t, router, http.MethodPost, "data", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "key": "large", "value": tooLargeForRequest,
		"baseRevision": 0, "selection": live.Revision, "changed": 0, "digest": candidate.Digest, "requestId": "write-too-large",
	})
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestCardRefreshHandlerTimezoneAndActions(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "session-1"}
	_, candidate, _ := publishCard(t, cards, drafts, author, "refresh-route", "Summary", []byte("const note = useSaved('summary');"), 0)
	_, err := cards.SetRefresh(author, CardRefreshRequest{
		ID: candidate.ID, DailyAt: "08:00", Timezone: "Europe/Lisbon", Instruction: "Update the summary",
	})
	require.NoError(t, err)

	writes := 0
	cards.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
		if step == cardSaveRefresh {
			writes++
		}
		return nil
	}}
	rec := cardHandlerRequest(t, router, http.MethodGet,
		"state?workspace_id=ws-1&timezone=Europe%2FParis", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "Europe/Paris", readCardRefreshFile(t, cards, author).DefaultTimezone)
	require.Equal(t, 1, writes)
	rec = cardHandlerRequest(t, router, http.MethodGet,
		"state?workspace_id=ws-1&timezone=Europe%2FParis", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, writes, "the latest identical timezone must not rewrite refresh.json")
	rec = cardHandlerRequest(t, router, http.MethodGet,
		"state?workspace_id=ws-1&timezone=Mars%2FOlympus", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state := decodeCardValue[CardState](t, rec)
	view, ok := cardByID(state, candidate.ID)
	require.True(t, ok, "an unknown browser timezone cannot hide cards")
	require.Equal(t, 1, writes)

	rec = cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "action": cardRefreshActionPause,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state = decodeCardValue[CardState](t, rec)
	view, ok = cardByID(state, candidate.ID)
	require.True(t, ok)
	require.True(t, view.Refresh.Paused)
	require.Equal(t, cardRefreshPauseUser, view.Refresh.PauseReason)

	rec = cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "action": cardRefreshActionResume,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state = decodeCardValue[CardState](t, rec)
	view, _ = cardByID(state, candidate.ID)
	require.False(t, view.Refresh.Paused)
	require.Empty(t, view.Refresh.PauseReason)

	rec = cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "action": cardRefreshActionStop,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	state = decodeCardValue[CardState](t, rec)
	view, _ = cardByID(state, candidate.ID)
	require.Nil(t, view.Refresh)

	rec = cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "action": "invalid",
	})
	requireDataCode(t, rec, http.StatusBadRequest, "invalidRequest")
}

func TestCardRefreshHandlerExplainsWhyGoneChatCannotResume(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1", TaskID: "task-1", SessionID: "session-1"}
	_, candidate, _ := publishCard(t, cards, drafts, author, "refresh-gone-route", "Summary", []byte("const note = useSaved('summary');"), 0)
	_, err := cards.SetRefresh(author, CardRefreshRequest{
		ID: candidate.ID, EveryMinutes: refreshInterval(30), Instruction: "Update the summary",
	})
	require.NoError(t, err)
	updateCardRefreshForTest(t, cards, author, candidate.ID, func(schedule *cardRefreshSchedule) {
		schedule.Paused = true
		schedule.PauseReason = cardRefreshPauseChatGone
	})

	rec := cardHandlerRequest(t, router, http.MethodPost, "refresh", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "action": cardRefreshActionResume,
	})
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var response struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "invalidRequest", response.Code)
	require.Equal(t, "The chat is no longer available. Set this schedule again from the chat.", response.Message)
}

func TestCardStateReturnsCardsWhenTimezoneSaveFails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(*testing.T, *CardStore, Author)
	}{
		{
			name: "corrupt refresh file",
			prepare: func(t *testing.T, cards *CardStore, author Author) {
				require.NoError(t, os.WriteFile(cards.refreshPath(cardOwnerOf(author)), []byte("not json"), 0o600))
			},
		},
		{
			name: "refresh file write failure",
			prepare: func(_ *testing.T, cards *CardStore, _ Author) {
				cards.hooks = &cardStoreHooks{after: func(step cardSaveStep) error {
					if step == cardSaveRefresh {
						return errors.New("refresh file is not writable")
					}
					return nil
				}}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synthetic := dataSyntheticUser()
			router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
			author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
			_, candidate, _ := publishCard(t, cards, drafts, author, "timezone-failure", "Visible card", []byte("module-a"), 0)
			tc.prepare(t, cards, author)

			rec := cardHandlerRequest(t, router, http.MethodGet,
				"state?workspace_id=ws-1&timezone=Europe%2FParis", nil)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			state := decodeCardValue[CardState](t, rec)
			_, ok := cardByID(state, candidate.ID)
			require.True(t, ok, "timezone persistence errors must not hide Home cards")
		})
	}
}

func TestCardHandlersRemoveRoute(t *testing.T) {
	synthetic := dataSyntheticUser()
	router, _, cards, drafts := newCardHandlerEnv(t, true, &synthetic)
	author := Author{UserID: synthetic.UserID, Synthetic: true, WorkspaceID: "ws-1"}
	live, candidate, _ := publishCard(t, cards, drafts, author, "chat-1", "My agent", []byte("module-a"), 0)
	rec := cardHandlerRequest(t, router, http.MethodPost, "remove", map[string]any{
		"workspaceId": "ws-1", "id": candidate.ID, "revision": live.Revision, "requestId": "remove-1",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, rec.Header().Get("Cache-Control"), "private, no-store")
	removed := decodeCardValue[CardState](t, rec)
	require.Nil(t, removed.Card)
	require.True(t, removed.CanUndo)
	require.Equal(t, live.Revision+1, removed.Revision)
	require.NotNil(t, removed.Last)
	require.Equal(t, CardKindRemove, removed.Last.Kind)
	require.Equal(t, CardStatusRemoved, removed.Last.Status)

	rec = cardHandlerRequest(t, router, http.MethodGet, "module/"+candidate.Digest+"?workspace_id=ws-1", nil)
	requireDataCode(t, rec, http.StatusNotFound, "notFound")

	rec = cardHandlerRequest(t, router, http.MethodPost, "undo", map[string]any{
		"workspaceId": "ws-1", "revision": removed.Revision, "requestId": "undo-1",
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	restoring := decodeCardValue[CardState](t, rec)
	require.Nil(t, restoring.Card)
	require.NotNil(t, restoring.Pending)
	require.Equal(t, candidate.Digest, restoring.Pending.Target.Digest)
}
