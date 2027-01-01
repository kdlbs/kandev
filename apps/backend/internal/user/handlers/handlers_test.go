package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/user/controller"
	"github.com/kandev/kandev/internal/user/dto"
	"github.com/kandev/kandev/internal/user/models"
	"github.com/kandev/kandev/internal/user/service"
	userstore "github.com/kandev/kandev/internal/user/store"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

func TestHTTPUpdateSidebarDraftFromCleanSettings(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	repo, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })

	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewHandlers(controller.NewController(service.NewService(repo, nil, log)), log).registerHTTP(router)

	resetRequest := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/user/settings",
		bytes.NewReader([]byte(`{"sidebar_views":[]}`)),
	)
	resetRequest.Header.Set("Content-Type", "application/json")
	resetResponse := httptest.NewRecorder()
	router.ServeHTTP(resetResponse, resetRequest)
	if resetResponse.Code != http.StatusOK {
		t.Fatalf("PATCH empty sidebar views status = %d, want %d: %s", resetResponse.Code, http.StatusOK, resetResponse.Body.String())
	}
	resetGetResponse := httptest.NewRecorder()
	router.ServeHTTP(resetGetResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	if resetGetResponse.Code != http.StatusOK {
		t.Fatalf("GET reset user settings status = %d, want %d: %s", resetGetResponse.Code, http.StatusOK, resetGetResponse.Body.String())
	}
	var resetPayload dto.UserSettingsResponse
	if err := json.NewDecoder(resetGetResponse.Body).Decode(&resetPayload); err != nil {
		t.Fatalf("decode reset user settings: %v", err)
	}
	if len(resetPayload.Settings.SidebarViews) != 1 || resetPayload.Settings.SidebarViews[0].ID != "view-all-tasks" {
		t.Fatalf("reset sidebar views = %+v, want canonical All tasks view", resetPayload.Settings.SidebarViews)
	}
	if resetPayload.Settings.SidebarActiveViewID != "view-all-tasks" {
		t.Fatalf("reset active sidebar view = %q, want %q", resetPayload.Settings.SidebarActiveViewID, "view-all-tasks")
	}

	patch := []byte(`{
		"sidebar_active_view_id":"view-all-tasks",
		"sidebar_draft":{
			"base_view_id":"view-all-tasks",
			"filters":[],
			"sort":{"key":"updatedAt","direction":"desc"},
			"group":"workflow"
		}
	}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PATCH clean sidebar settings status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET user settings status = %d, want %d: %s", getResponse.Code, http.StatusOK, getResponse.Body.String())
	}
	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(getResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode user settings: %v", err)
	}
	if len(payload.Settings.SidebarViews) != 1 || payload.Settings.SidebarViews[0].ID != "view-all-tasks" {
		t.Fatalf("sidebar views = %+v, want canonical All tasks view", payload.Settings.SidebarViews)
	}
	if payload.Settings.SidebarActiveViewID != "view-all-tasks" {
		t.Fatalf("active sidebar view = %q, want %q", payload.Settings.SidebarActiveViewID, "view-all-tasks")
	}
	if payload.Settings.SidebarDraft == nil || payload.Settings.SidebarDraft.Group != "workflow" {
		t.Fatalf("sidebar draft = %+v, want workflow draft", payload.Settings.SidebarDraft)
	}
}

func newTestUserSettingsRouter(t *testing.T) *gin.Engine {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	repo, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })

	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	NewHandlers(controller.NewController(service.NewService(repo, nil, log)), log).registerHTTP(router)
	return router
}

func TestHTTPUpdateUserSettingsKanbanHiddenStepIDsRoundTrip(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	patch := []byte(`{"kanban_hidden_step_ids":{"wf-1":["step-a","step-b"]}}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PATCH kanban_hidden_step_ids status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET user settings status = %d, want %d: %s", getResponse.Code, http.StatusOK, getResponse.Body.String())
	}
	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(getResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode user settings: %v", err)
	}
	got := payload.Settings.KanbanHiddenStepIDs["wf-1"]
	if len(got) != 2 || got[0] != "step-a" || got[1] != "step-b" {
		t.Fatalf("kanban_hidden_step_ids[wf-1] = %v, want [step-a step-b]", got)
	}
}

func TestHTTPUpdateUserSettingsSidebarTaskColorsRoundTrip(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	patch := []byte(`{"sidebar_task_color_patch":{"colors":{"task-red":"red","task-cleared":null}}}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PATCH sidebar task colors status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode settings response: %v", err)
	}
	if value := payload.Settings.SidebarTaskColors["task-red"]; value == nil || *value != "red" {
		t.Fatalf("response task-red = %#v, want red", value)
	}
	if value, present := payload.Settings.SidebarTaskColors["task-cleared"]; !present || value != nil {
		t.Fatalf("response task-cleared = (%#v, %t), want (nil, true)", value, present)
	}
}

// TestHTTPUpdateUserSettingsKanbanSortAndPriorityFilterTokensRoundTrip verifies both new fields
// persist and read back over the HTTP transport (AC-004.1).
func TestHTTPUpdateUserSettingsKanbanSortAndPriorityFilterTokensRoundTrip(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	patch := []byte(`{"kanban_sort":"priority_desc","kanban_priority_filter_tokens":["low","critical"]}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PATCH kanban_sort/kanban_priority_filter_tokens status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("GET user settings status = %d, want %d: %s", getResponse.Code, http.StatusOK, getResponse.Body.String())
	}
	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(getResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode user settings: %v", err)
	}
	if payload.Settings.KanbanSort != "priority_desc" {
		t.Fatalf("kanban_sort = %q, want priority_desc", payload.Settings.KanbanSort)
	}
	// Stored in priority rank order (AC-004.9), not request order.
	if len(payload.Settings.KanbanPriorityFilterTokens) != 2 ||
		payload.Settings.KanbanPriorityFilterTokens[0] != "critical" ||
		payload.Settings.KanbanPriorityFilterTokens[1] != "low" {
		t.Fatalf("kanban_priority_filter_tokens = %v, want [critical low]", payload.Settings.KanbanPriorityFilterTokens)
	}
}

// TestHTTPUpdateUserSettingsInvalidPriorityFilterMemberCommitsSiblingField verifies the R5-F1
// disposition over the HTTP transport: an invalid priority-filter member is dropped rather than
// rejecting the whole request, so an unrelated field in the same PATCH still commits.
func TestHTTPUpdateUserSettingsInvalidPriorityFilterMemberCommitsSiblingField(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	patch := []byte(`{"kanban_priority_filter_tokens":["critical","urgent"],"kanban_hidden_step_ids":{"wf-1":["step-a"]}}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("PATCH status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(getResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode user settings: %v", err)
	}
	if len(payload.Settings.KanbanPriorityFilterTokens) != 1 || payload.Settings.KanbanPriorityFilterTokens[0] != "critical" {
		t.Fatalf("kanban_priority_filter_tokens = %v, want [critical] (urgent dropped)", payload.Settings.KanbanPriorityFilterTokens)
	}
	if got := payload.Settings.KanbanHiddenStepIDs["wf-1"]; len(got) != 1 || got[0] != "step-a" {
		t.Fatalf("kanban_hidden_step_ids[wf-1] = %v, want [step-a] (sibling field must still commit)", got)
	}
}

// TestHTTPUpdateUserSettingsInvalidKanbanSortRejectsWholeRequest verifies an invalid kanban_sort
// rejects the whole request (unlike the priority-filter list field above).
func TestHTTPUpdateUserSettingsInvalidKanbanSortRejectsWholeRequest(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	patch := []byte(`{"kanban_sort":"bogus","kanban_hidden_step_ids":{"wf-1":["step-a"]}}`)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(patch))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("PATCH invalid kanban_sort status = %d, want %d: %s", response.Code, http.StatusBadRequest, response.Body.String())
	}

	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/user/settings", nil))
	var payload dto.UserSettingsResponse
	if err := json.NewDecoder(getResponse.Body).Decode(&payload); err != nil {
		t.Fatalf("decode user settings: %v", err)
	}
	if len(payload.Settings.KanbanHiddenStepIDs) != 0 {
		t.Fatalf("kanban_hidden_step_ids = %v, want empty (whole request rejected)", payload.Settings.KanbanHiddenStepIDs)
	}
}

// TestHTTPUpdateUserSettingsWrongJSONTypeRejectsRequest verifies AC-004.8's fourth request-boundary
// case (wrong JSON type) over the HTTP transport: a numeric kanban_sort and a bare-string
// kanban_priority_filter_tokens each fail decode and reject the whole request with 400, distinct
// from the correctly-typed-but-invalid-value "bogus" case covered above.
func TestHTTPUpdateUserSettingsWrongJSONTypeRejectsRequest(t *testing.T) {
	tests := []struct {
		name  string
		patch string
	}{
		{name: "numeric kanban_sort", patch: `{"kanban_sort":5}`},
		{name: "bare-string kanban_priority_filter_tokens", patch: `{"kanban_priority_filter_tokens":"critical"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := newTestUserSettingsRouter(t)

			request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader([]byte(tt.patch)))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("PATCH %s status = %d, want %d: %s", tt.patch, response.Code, http.StatusBadRequest, response.Body.String())
			}
		})
	}
}

// TestWSUpdateUserSettingsKanbanSortAndPriorityFilterTokensRoundTrip verifies both new fields
// persist over the WebSocket transport too (AC-004.1: "at every hop ... the transport").
func TestWSUpdateUserSettingsKanbanSortAndPriorityFilterTokensRoundTrip(t *testing.T) {
	log := mustNopLogger(t)
	h := NewHandlers(controller.NewController(service.NewService(mustProvideRepoForWS(t), nil, log)), log)

	msg, err := ws.NewRequest("settings-1", ws.ActionUserSettingsUpdate, map[string]any{
		"kanban_sort":                   "priority_desc",
		"kanban_priority_filter_tokens": []string{"low", "critical"},
	})
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	response, err := h.wsUpdateUserSettings(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsUpdateUserSettings returned error: %v", err)
	}
	if response.Type == ws.MessageTypeError {
		var payload ws.ErrorPayload
		_ = response.ParsePayload(&payload)
		t.Fatalf("wsUpdateUserSettings error response: %+v", payload)
	}
	var settingsResp dto.UserSettingsResponse
	if err := response.ParsePayload(&settingsResp); err != nil {
		t.Fatalf("parse response payload: %v", err)
	}
	if settingsResp.Settings.KanbanSort != "priority_desc" {
		t.Fatalf("kanban_sort = %q, want priority_desc", settingsResp.Settings.KanbanSort)
	}
	if len(settingsResp.Settings.KanbanPriorityFilterTokens) != 2 ||
		settingsResp.Settings.KanbanPriorityFilterTokens[0] != "critical" ||
		settingsResp.Settings.KanbanPriorityFilterTokens[1] != "low" {
		t.Fatalf("kanban_priority_filter_tokens = %v, want [critical low]", settingsResp.Settings.KanbanPriorityFilterTokens)
	}
}

// mustProvideRepoForWS opens a fresh in-memory SQLite-backed repository, mirroring
// newTestUserSettingsRouter's setup for a test that talks to Handlers directly (WS path) rather
// than through the HTTP router.
func mustProvideRepoForWS(t *testing.T) userstore.Repository {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	repo, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("create user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	return repo
}

func mustNopLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	return log
}

func TestHTTPUpdateUserSettingsBodyTooLarge(t *testing.T) {
	router := newTestUserSettingsRouter(t)

	oversized := append(bytes.Repeat([]byte(" "), maxUpdateUserSettingsBodyBytes+10), []byte("{}")...)
	request := httptest.NewRequest(http.MethodPatch, "/api/v1/user/settings", bytes.NewReader(oversized))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("PATCH oversized body status = %d, want %d: %s", response.Code, http.StatusRequestEntityTooLarge, response.Body.String())
	}
}

// conflictSettingsRepository forces every conditional settings write to
// exercise the service retry limit without requiring a live database race.
type conflictSettingsRepository struct {
	userstore.Repository
}

func (conflictSettingsRepository) GetUserSettings(_ context.Context, userID string) (*models.UserSettings, error) {
	return &models.UserSettings{UserID: userID}, nil
}

func (conflictSettingsRepository) UpsertUserSettingsPreservingTaskCreateLastUsed(
	context.Context,
	*models.UserSettings,
	*models.TaskCreateLastUsed,
	int64,
) (*models.UserSettings, error) {
	return nil, userstore.ErrUserSettingsRevisionConflict
}

func newConflictHandlers(t *testing.T) *Handlers {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	svc := service.NewService(conflictSettingsRepository{}, nil, log)
	return NewHandlers(controller.NewController(svc), log)
}

func TestHTTPUpdateUserSettingsRevisionConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	newConflictHandlers(t).registerHTTP(router)

	request := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/user/settings",
		bytes.NewReader([]byte(`{"last_seen_display":"relative"}`)),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("PATCH revision conflict status = %d, want %d: %s", response.Code, http.StatusConflict, response.Body.String())
	}
}

func TestWSUpdateUserSettingsRevisionConflict(t *testing.T) {
	h := newConflictHandlers(t)
	msg, err := ws.NewRequest("settings-1", ws.ActionUserSettingsUpdate, map[string]string{
		"last_seen_display": "relative",
	})
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	response, err := h.wsUpdateUserSettings(context.Background(), msg)
	if err != nil {
		t.Fatalf("wsUpdateUserSettings returned error: %v", err)
	}
	if response.Type != ws.MessageTypeError {
		t.Fatalf("response type = %q, want %q", response.Type, ws.MessageTypeError)
	}
	var payload ws.ErrorPayload
	if err := response.ParsePayload(&payload); err != nil {
		t.Fatalf("parse error payload: %v", err)
	}
	if payload.Code != ws.ErrorCodeConflict {
		t.Fatalf("error code = %q, want %q", payload.Code, ws.ErrorCodeConflict)
	}
}

// @covers AC-TASKS-REPO-ORDER-002.1
func TestRepositoryPickerSortRoundTrip(t *testing.T) {
	repo := mustProvideRepoForWS(t)
	log := mustNopLogger(t)
	for _, user := range []string{"a", "b"} {
		require.NoError(t, repo.(userstore.AccountRepository).CreateUser(t.Context(), &models.User{ID: user, Email: user + "@example.org", Role: models.RoleMember, Status: models.StatusActive}))
	}
	router := gin.New()
	h := NewHandlers(controller.NewController(service.NewService(repo, nil, log)), log)
	h.registerHTTP(router)
	request := func(user, method, body string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/user/settings", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(authn.WithIdentity(req.Context(), authn.Identity{UserID: user, Role: authn.RoleMember}))
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		require.Equal(t, status, resp.Code, resp.Body.String())
		var payload struct {
			Settings map[string]any `json:"settings"`
		}
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &payload))
		return payload.Settings
	}
	read := func(user string) any { return request(user, "GET", "", 200)["repository_picker_sort"] }
	require.Equal(t, "recent", read("a"))
	for _, value := range []string{"frequent", "alphabetical"} {
		request("a", "PATCH", `{"repository_picker_sort":"`+value+`"}`, 200)
		require.Equal(t, value, read("a"))
	}
	request("a", "PATCH", `{"kanban_sort":"priority_desc"}`, 200)
	request("a", "PATCH", `{"repository_picker_sort":"unknown","kanban_sort":"created_desc"}`, 400)
	require.Equal(t, "alphabetical", read("a"))
	require.Equal(t, "priority_desc", request("a", "GET", "", 200)["kanban_sort"])
	require.Equal(t, "recent", read("b"))
	msg, err := ws.NewRequest("settings-1", ws.ActionUserSettingsUpdate, map[string]any{"repository_picker_sort": "recent"})
	require.NoError(t, err)
	resp, err := h.wsUpdateUserSettings(authn.WithIdentity(t.Context(), authn.Identity{UserID: "a", Role: authn.RoleMember}), msg)
	require.NoError(t, err)
	require.NotEqual(t, ws.MessageTypeError, resp.Type)
	require.Equal(t, "recent", read("a"))
}
