package sprites

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	spritesapi "github.com/superfly/sprites-go"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func TestNormalizeSpriteStatus(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "running", input: "Running", want: "running"},
		{name: "cold", input: "Cold", want: "cold"},
		{name: "stopped", input: "STOPPED", want: "stopped"},
		{name: "with whitespace", input: "  Running  ", want: "running"},
		{name: "empty string", input: "", want: "unknown"},
		{name: "whitespace only", input: "   ", want: "unknown"},
		{name: "already lowercase", input: "starting", want: "starting"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeSpriteStatus(tt.input)
			require.Equal(t, tt.want, got)
		})
	}
}

// wsHandler is the signature shared by every sprites WS handler.
type wsHandler func(context.Context, *ws.Message) (*ws.Message, error)

// newTestHandler builds a Handler with no secret store, so every code path
// short-circuits on "API token not configured" before touching the network.
func newTestHandler(t *testing.T) *Handler {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	return NewHandler(nil, log)
}

func newTestMessage(action string, payload string) *ws.Message {
	msg := &ws.Message{ID: "req-1", Type: ws.MessageTypeRequest, Action: action}
	if payload != "" {
		msg.Payload = json.RawMessage(payload)
	}
	return msg
}

func requireErrorPayload(t *testing.T, resp *ws.Message, action, code string) ws.ErrorPayload {
	t.Helper()
	require.Equal(t, ws.MessageTypeError, resp.Type)
	require.Equal(t, "req-1", resp.ID)
	require.Equal(t, action, resp.Action)

	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	require.Equal(t, code, payload.Code)
	return payload
}

func TestWSHandlersRejectMalformedPayload(t *testing.T) {
	h := newTestHandler(t)

	handlers := []struct {
		name   string
		action string
		fn     wsHandler
	}{
		{name: "status", action: ws.ActionSpritesStatus, fn: h.wsStatus},
		{name: "instances list", action: ws.ActionSpritesInstancesList, fn: h.wsListInstances},
		{name: "instances destroy", action: ws.ActionSpritesInstancesDestroy, fn: h.wsDestroyInstance},
		{name: "test", action: ws.ActionSpritesTest, fn: h.wsTest},
		{name: "network policy get", action: ws.ActionSpritesNetworkPolicyGet, fn: h.wsGetNetworkPolicy},
		{name: "network policy update", action: ws.ActionSpritesNetworkPolicyUpdate, fn: h.wsUpdateNetworkPolicy},
	}
	payloads := []struct {
		name string
		body string
	}{
		{name: "truncated json", body: `{"secret_id":`},
		{name: "wrong field type", body: `{"secret_id": 42}`},
		{name: "not an object", body: `["secret-1"]`},
	}

	for _, handler := range handlers {
		for _, payload := range payloads {
			t.Run(handler.name+"/"+payload.name, func(t *testing.T) {
				resp, err := handler.fn(context.Background(), newTestMessage(handler.action, payload.body))
				require.NoError(t, err)

				errPayload := requireErrorPayload(t, resp, handler.action, ws.ErrorCodeBadRequest)
				require.Equal(t, "invalid payload", errPayload.Message)
			})
		}
	}
}

func TestWSStatusAcceptsValidPayload(t *testing.T) {
	h := newTestHandler(t)

	// An absent payload is legal: ParsePayload treats a nil payload as a no-op,
	// so the handler answers for the zero-valued secret ID instead of erroring.
	for _, body := range []string{"", `{"secret_id":"sec-1"}`} {
		resp, err := h.wsStatus(context.Background(), newTestMessage(ws.ActionSpritesStatus, body))
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, resp.Type)
		require.Equal(t, ws.ActionSpritesStatus, resp.Action)

		var status SpritesStatus
		require.NoError(t, json.Unmarshal(resp.Payload, &status))
		require.False(t, status.TokenConfigured)
		require.False(t, status.Connected)
	}
}

func TestWSListInstancesAcceptsValidPayload(t *testing.T) {
	h := newTestHandler(t)

	for _, body := range []string{"", `{"secret_id":"sec-1"}`} {
		resp, err := h.wsListInstances(context.Background(), newTestMessage(ws.ActionSpritesInstancesList, body))
		require.NoError(t, err)

		// No secret store is wired, so the request gets past payload parsing and
		// fails downstream — an internal error, never a bad request.
		errPayload := requireErrorPayload(t, resp, ws.ActionSpritesInstancesList, ws.ErrorCodeInternalError)
		require.Contains(t, errPayload.Message, "API token not configured")
	}
}

func TestDestroyInstanceRejectsNonKandevNameBeforeTokenLookup(t *testing.T) {
	h := newTestHandler(t)
	var clientCreations atomic.Int32
	var reveals atomic.Int32
	h.secretStore = handlerTestSecretStore{token: "fixture-token", reveals: &reveals}
	h.clientFactory = func(token string) *spritesapi.Client {
		clientCreations.Add(1)
		return spritesapi.New(token, spritesapi.WithDisableControl())
	}

	resp, err := h.wsDestroyInstance(context.Background(), newTestMessage(
		ws.ActionSpritesInstancesDestroy,
		`{"secret_id":"missing","name":"customer-sprite"}`,
	))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	var payload ws.ErrorPayload
	require.NoError(t, json.Unmarshal(resp.Payload, &payload))
	require.Equal(t, ws.ErrorCodeBadRequest, payload.Code)

	router := gin.New()
	h.registerHTTP(router)
	request := httptest.NewRequest(http.MethodDelete, "/api/v1/sprites/instances/customer-sprite?secret_id=missing", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Zero(t, clientCreations.Load())
	require.Zero(t, reveals.Load())
}

func TestDestroyInstancesRejectsAllNamesBeforeTokenLookup(t *testing.T) {
	h := newTestHandler(t)
	var clientCreations atomic.Int32
	var reveals atomic.Int32
	h.secretStore = handlerTestSecretStore{token: "fixture-token", reveals: &reveals}
	h.clientFactory = func(token string) *spritesapi.Client {
		clientCreations.Add(1)
		return spritesapi.New(token, spritesapi.WithDisableControl())
	}
	router := gin.New()
	h.registerHTTP(router)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sprites/instances/destroy", strings.NewReader(
		`{"secret_id":"missing","names":["kandev-valid-1","customer-sprite"]}`,
	))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Zero(t, clientCreations.Load())
	require.Zero(t, reveals.Load())
}

type handlerTestSecretStore struct {
	token     string
	revealErr error
	reveals   *atomic.Int32
}

func (s handlerTestSecretStore) Create(context.Context, *secrets.SecretWithValue) error { return nil }
func (s handlerTestSecretStore) Get(context.Context, string) (*secrets.Secret, error) {
	return nil, nil
}
func (s handlerTestSecretStore) Reveal(context.Context, string) (string, error) {
	if s.reveals != nil {
		s.reveals.Add(1)
	}
	return s.token, s.revealErr
}
func (s handlerTestSecretStore) Update(context.Context, string, *secrets.UpdateSecretRequest) error {
	return nil
}
func (s handlerTestSecretStore) Delete(context.Context, string) error { return nil }
func (s handlerTestSecretStore) List(context.Context) ([]*secrets.SecretListItem, error) {
	return nil, nil
}
func (s handlerTestSecretStore) Close() error { return nil }

type handlerTestSpriteUsage map[string]bool

func (u handlerTestSpriteUsage) SpriteNamesInUse(_ context.Context, names []string) (map[string]bool, error) {
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = u[name]
	}
	return result, nil
}

type handlerTestSpriteLaunchUsage map[string]bool

func (u handlerTestSpriteLaunchUsage) SpriteNamesInUse(names []string) (map[string]bool, error) {
	result := make(map[string]bool, len(names))
	for _, name := range names {
		result[name] = u[name]
	}
	return result, nil
}

type handlerTestProbe func(context.Context, string, func(id, state, reason string)) (string, error)

func (p handlerTestProbe) ProbeSpritesToken(ctx context.Context, token string, report func(id, state, reason string)) (string, error) {
	return p(ctx, token, report)
}

func TestListInstancesPagesAndMarksUse(t *testing.T) {
	pageRequests := atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "kandev-", r.URL.Query().Get("prefix"))
		pageRequests.Add(1)
		var sprites []spritesapi.SpriteInfo
		if r.URL.Query().Get("continuation_token") == "" {
			for index := 0; index < 100; index++ {
				sprites = append(sprites, spritesapi.SpriteInfo{Name: fmt.Sprintf("kandev-%03d", index), Status: "Running", CreatedAt: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)})
			}
			_ = json.NewEncoder(w).Encode(spritesapi.SpriteList{Sprites: sprites, HasMore: true, NextContinuationToken: "second-page"})
			return
		}
		assert.Equal(t, "second-page", r.URL.Query().Get("continuation_token"))
		sprites = append(sprites, spritesapi.SpriteInfo{Name: "kandev-100", Status: "Cold", CreatedAt: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)})
		_ = json.NewEncoder(w).Encode(spritesapi.SpriteList{Sprites: sprites})
	}))
	defer server.Close()

	h := newTestHandler(t)
	h.secretStore = handlerTestSecretStore{token: "fixture-token"}
	h.clientFactory = func(token string) *spritesapi.Client {
		return spritesapi.New(token, spritesapi.WithBaseURL(server.URL), spritesapi.WithDisableControl())
	}
	h.useReader = handlerTestSpriteUsage{"kandev-000": true, "kandev-100": true}
	h.launchUseReader = handlerTestSpriteLaunchUsage{"kandev-050": true}
	instances, err := h.listInstances(context.Background(), "fixture")
	require.NoError(t, err)
	require.Len(t, instances, 101)
	require.Equal(t, int32(2), pageRequests.Load())
	require.True(t, instances[0].InUse)
	require.True(t, instances[50].InUse)
	require.True(t, instances[100].InUse)
	require.Equal(t, "kandev-100", instances[100].Name)
}

func TestListInstancesReturnsEmptyArrayAndFailsClosedWithoutUsageReader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(spritesapi.SpriteList{Sprites: []spritesapi.SpriteInfo{}})
	}))
	defer server.Close()

	h := newTestHandler(t)
	h.secretStore = handlerTestSecretStore{token: "fixture-token"}
	h.clientFactory = func(token string) *spritesapi.Client {
		return spritesapi.New(token, spritesapi.WithBaseURL(server.URL), spritesapi.WithDisableControl())
	}
	instances, err := h.listInstances(context.Background(), "fixture")
	require.Error(t, err)
	require.Nil(t, instances)

	h.launchUseReader = handlerTestSpriteLaunchUsage{}
	instances, err = h.listInstances(context.Background(), "fixture")
	require.Error(t, err)
	require.Nil(t, instances)

	h.useReader = handlerTestSpriteUsage{}
	instances, err = h.listInstances(context.Background(), "fixture")
	require.NoError(t, err)
	require.NotNil(t, instances)
	require.Empty(t, instances)
}

func TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency(t *testing.T) {
	var active atomic.Int32
	var maximum atomic.Int32
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodDelete, r.Method)
		require.Equal(t, "Bearer fixture-token", r.Header.Get("Authorization"))
		current := active.Add(1)
		defer active.Add(-1)
		for {
			prior := maximum.Load()
			if current <= prior || maximum.CompareAndSwap(prior, current) {
				break
			}
		}
		requests.Add(1)
		time.Sleep(20 * time.Millisecond)
		switch r.URL.Path {
		case "/v1/sprites/kandev-ok", "/v1/sprites/kandev-ok-2", "/v1/sprites/kandev-ok-3", "/v1/sprites/kandev-ok-4":
			w.WriteHeader(http.StatusNoContent)
		case "/v1/sprites/kandev-gone":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not_found","message":"not found"}`))
		case "/v1/sprites/kandev-failed":
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"internal","message":"private provider detail"}`))
		default:
			t.Errorf("unexpected deletion path %q", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	h := newTestHandler(t)
	h.secretStore = handlerTestSecretStore{token: "fixture-token"}
	h.clientFactory = func(token string) *spritesapi.Client {
		return spritesapi.New(token, spritesapi.WithBaseURL(server.URL), spritesapi.WithDisableControl())
	}
	router := gin.New()
	h.registerHTTP(router)
	names := []string{"kandev-ok", "kandev-gone", "kandev-failed", "kandev-ok-2", "kandev-ok-3", "kandev-ok-4"}
	body, err := json.Marshal(map[string]any{"secret_id": "fixture", "names": names})
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sprites/instances/destroy", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)

	var response SpriteDestroyResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Results, len(names))
	for index, name := range names {
		require.Equal(t, name, response.Results[index].Name)
	}
	require.True(t, response.Results[0].Destroyed)
	require.True(t, response.Results[1].Destroyed)
	require.False(t, response.Results[2].Destroyed)
	require.Equal(t, "provider returned HTTP 500", response.Results[2].Reason)
	require.NotContains(t, response.Results[2].Reason, "private provider detail")
	require.EqualValues(t, len(names), requests.Load())
	require.LessOrEqual(t, maximum.Load(), int32(destroyParallelism))
	require.Greater(t, maximum.Load(), int32(1))
}

func TestWSTestAcceptsValidPayload(t *testing.T) {
	h := newTestHandler(t)

	for _, body := range []string{"", `{"secret_id":"sec-1"}`} {
		resp, err := h.wsTest(context.Background(), newTestMessage(ws.ActionSpritesTest, body))
		require.NoError(t, err)
		require.Equal(t, ws.MessageTypeResponse, resp.Type)
		require.Equal(t, ws.ActionSpritesTest, resp.Action)

		var result SpritesTestResult
		require.NoError(t, json.Unmarshal(resp.Payload, &result))
		require.False(t, result.Success)
		require.Len(t, result.Steps, 5)
		require.Equal(t, "token", result.Steps[0].ID)
		require.Equal(t, "failure", result.Steps[0].State)
		require.False(t, result.Steps[0].Success)
		require.Equal(t, []string{"token", "list", "create", "command", "delete"}, []string{
			result.Steps[0].ID, result.Steps[1].ID, result.Steps[2].ID, result.Steps[3].ID, result.Steps[4].ID,
		})
	}
}

func TestSpritesTestConnectionKeepsStableProbeStepsAndRemainingName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(spritesapi.SpriteList{Sprites: []spritesapi.SpriteInfo{}})
	}))
	defer server.Close()

	h := newTestHandler(t)
	h.secretStore = handlerTestSecretStore{token: "fixture-token"}
	h.clientFactory = func(token string) *spritesapi.Client {
		return spritesapi.New(token, spritesapi.WithBaseURL(server.URL), spritesapi.WithDisableControl())
	}
	h.useReader = handlerTestSpriteUsage{}
	h.launchUseReader = handlerTestSpriteLaunchUsage{}
	h.tokenProbe = handlerTestProbe(func(_ context.Context, _ string, report func(id, state, reason string)) (string, error) {
		report("create", "running", "")
		report("create", "success", "")
		report("command", "running", "")
		report("command", "failure", "provider returned HTTP 403")
		report("delete", "running", "")
		report("delete", "success", "")
		return "", errors.New("private probe detail")
	})

	result := h.testConnection(context.Background(), "fixture")
	require.False(t, result.Success)
	require.Equal(t, "provider returned HTTP 403", result.Error)
	require.Empty(t, result.SpriteName)
	require.Equal(t, []string{"token", "list", "create", "command", "delete"}, []string{
		result.Steps[0].ID, result.Steps[1].ID, result.Steps[2].ID, result.Steps[3].ID, result.Steps[4].ID,
	})
	require.Equal(t, []string{"success", "success", "success", "failure", "success"}, []string{
		result.Steps[0].State, result.Steps[1].State, result.Steps[2].State, result.Steps[3].State, result.Steps[4].State,
	})
	require.NotContains(t, result.Error, "private probe detail")
}

func TestSpritesHandlersDoNotExposeRawErrors(t *testing.T) {
	const private = "private-provider-sentinel"
	h := newTestHandler(t)
	h.secretStore = handlerTestSecretStore{revealErr: errors.New(private)}
	result := h.testConnection(context.Background(), "sec-1")
	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), private)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(private))
	}))
	defer server.Close()
	h.secretStore = handlerTestSecretStore{token: "fixture-token"}
	h.clientFactory = func(token string) *spritesapi.Client {
		return spritesapi.New(token, spritesapi.WithBaseURL(server.URL), spritesapi.WithDisableControl())
	}
	router := gin.New()
	h.registerHTTP(router)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodDelete, "/api/v1/sprites/instances/kandev-a?secret_id=sec-1", nil))
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.NotContains(t, recorder.Body.String(), private)
	require.Contains(t, recorder.Body.String(), "provider returned HTTP 403")
}

func TestDestroyInstancesRejectsOversizedBody(t *testing.T) {
	h := newTestHandler(t)
	var reveals atomic.Int32
	h.secretStore = handlerTestSecretStore{token: "fixture-token", reveals: &reveals}
	router := gin.New()
	h.registerHTTP(router)
	body := `{"secret_id":"sec-1","names":["kandev-` + strings.Repeat("a", 2<<20) + `"]}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/sprites/instances/destroy", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Zero(t, reveals.Load())
}
