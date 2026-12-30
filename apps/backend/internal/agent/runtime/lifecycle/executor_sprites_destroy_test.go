package lifecycle

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
)

type spritesDestroyRecorder struct {
	mu       sync.Mutex
	path     string
	auth     string
	status   int
	statuses []int
	auths    []string
	deletes  int
}

func (r *spritesDestroyRecorder) handler(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	r.deletes++
	r.path = req.Method + " " + req.URL.Path
	r.auth = req.Header.Get("Authorization")
	status := r.status
	if r.deletes <= len(r.statuses) {
		status = r.statuses[r.deletes-1]
	}
	r.auths = append(r.auths, r.auth)
	r.mu.Unlock()
	if status == 0 {
		status = http.StatusNoContent
	}
	if status == http.StatusNotFound {
		http.Error(w, `{"error":"not_found","message":"sprite not found"}`, status)
		return
	}
	w.WriteHeader(status)
}

func (r *spritesDestroyRecorder) snapshot() (int, string, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deletes, r.path, r.auth
}

func (r *spritesDestroyRecorder) snapshotAuths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.auths...)
}

func newSpritesDestroyManager(t *testing.T, exec *SpritesExecutor) *Manager {
	t.Helper()
	log := newTestRegistryLogger()
	registry := NewExecutorRegistry(log)
	registry.Register(exec)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, nil, nil, nil, ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)
	return mgr
}

func TestDestroySandboxWithMetadataUsesSecretReferenceAfterRestart(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := NewSpritesExecutor(
		&mockSecretStore{store: map[string]string{"sprite-secret": "api-token"}},
		nil, nil, 8765, newTestRegistryLogger(),
	)
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	err := mgr.DestroySandboxWithMetadata(
		context.Background(), "kandev-saved", "execution-after-restart",
		map[string]interface{}{MetadataKeySpritesTokenSecret: "sprite-secret"},
	)
	require.NoError(t, err)
	deletes, path, auth := recorder.snapshot()
	require.Equal(t, 1, deletes)
	require.Equal(t, "DELETE /v1/sprites/kandev-saved", path)
	require.Equal(t, "Bearer api-token", auth)
}

func TestDestroySandboxWithMetadataUsesLiteralToken(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	err := mgr.DestroySandboxWithMetadata(
		context.Background(), "kandev-literal", "execution-literal",
		map[string]interface{}{
			MetadataKeySpritesAPIToken: "literal-token",
			MetadataKeyCleanupScript:   "echo cleanup-must-not-run",
		},
	)
	require.NoError(t, err)
	deletes, path, auth := recorder.snapshot()
	require.Equal(t, 1, deletes)
	require.Equal(t, "DELETE /v1/sprites/kandev-literal", path)
	require.Equal(t, "Bearer literal-token", auth)
}

func TestDestroySandboxWithMetadataMissingTokenFailsAndPreservesSandbox(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	err := mgr.DestroySandboxWithMetadata(
		context.Background(), "kandev-orphan", "execution-orphan", nil,
	)
	require.ErrorContains(t, err, "no API token")
	deletes, _, _ := recorder.snapshot()
	require.Zero(t, deletes, "missing token must fail before calling the provider")
}

func TestDestroySandboxWithMetadataTreatsMissingProviderSpriteAsDestroyed(t *testing.T) {
	recorder := &spritesDestroyRecorder{status: http.StatusNotFound}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-secret": "api-token"}})
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	err := mgr.DestroySandboxWithMetadata(
		context.Background(), "kandev-already-gone", "execution-gone",
		map[string]interface{}{MetadataKeySpritesTokenSecret: "sprite-secret"},
	)
	require.NoError(t, err)
	deletes, _, _ := recorder.snapshot()
	require.Equal(t, 1, deletes)
}

func TestDestroySandboxWithMetadataRetryUsesCorrectedSecretAfterFailure(t *testing.T) {
	recorder := &spritesDestroyRecorder{statuses: []int{http.StatusUnauthorized, http.StatusNoContent}}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	secretStore := &mockSecretStore{store: map[string]string{"sprite-secret": "old-token"}}
	exec := NewSpritesExecutor(secretStore, nil, nil, 8765, newTestRegistryLogger())
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	metadata := map[string]interface{}{MetadataKeySpritesTokenSecret: "sprite-secret"}

	firstErr := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-retry", "execution-retry", metadata)
	require.Error(t, firstErr)
	secretStore.store["sprite-secret"] = "corrected-token"
	secondErr := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-retry", "execution-retry", metadata)
	require.NoError(t, secondErr)
	require.Equal(t, []string{"Bearer old-token", "Bearer corrected-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataUsesSuppliedTokenBeforeCache(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	exec.tokens["execution-resource"] = "cached-other-token"
	mgr := newSpritesDestroyManager(t, exec)

	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-resource", "execution-resource", map[string]interface{}{
		MetadataKeySpritesAPIToken: "resource-token",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer resource-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataEmptyExecutionIDDoesNotShareTokens(t *testing.T) {
	recorder := &spritesDestroyRecorder{statuses: []int{http.StatusUnauthorized, http.StatusNoContent}}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := NewSpritesExecutor(nil, nil, nil, 8765, newTestRegistryLogger())
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	firstErr := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-profile-a", "", map[string]interface{}{
		MetadataKeySpritesAPIToken: "profile-a-token",
	})
	require.Error(t, firstErr)
	secondErr := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-profile-b", "", map[string]interface{}{
		MetadataKeySpritesAPIToken: "profile-b-token",
	})
	require.NoError(t, secondErr)
	require.Equal(t, []string{"Bearer profile-a-token", "Bearer profile-b-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataProfileFallbackNotFoundRemainsError(t *testing.T) {
	recorder := &spritesDestroyRecorder{status: http.StatusNotFound}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(nil)
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-ambiguous", "execution-ambiguous", map[string]interface{}{
		MetadataKeySpritesAPIToken:             "current-profile-token",
		MetadataKeySpritesTokenProfileFallback: true,
	})
	require.Error(t, err)
	require.ErrorContains(t, err, "failed to destroy sprite")
}

func TestDestroySandboxWithMetadataUsesResolvedResourceTokenForNotFound(t *testing.T) {
	recorder := &spritesDestroyRecorder{status: http.StatusNotFound}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := NewSpritesExecutor(&mockSecretStore{store: map[string]string{"s": "api-token"}}, nil, nil, 8765, newTestRegistryLogger())
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-already-gone", "execution-resource", map[string]interface{}{
		MetadataKeySpritesTokenSecret:                "s",
		MetadataKeySpritesTokenProfileFallbackSecret: "s",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer api-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataUsesProfileFallbackWhenRecordedSecretIsUnavailable(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{}})
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	metadata := map[string]interface{}{
		MetadataKeySpritesTokenSecret:                  "deleted-resource-secret",
		MetadataKeySpritesTokenProfileFallbackAPIToken: "current-profile-token",
	}

	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-secret-rotated", "execution-rotated", metadata)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer current-profile-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataUsesProfileFallbackSecretWhenRecordedSecretIsUnavailable(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{
		"replacement-profile-secret": "current-profile-token",
	}})
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	metadata := map[string]interface{}{
		MetadataKeySpritesTokenSecret:                "deleted-resource-secret",
		MetadataKeySpritesTokenProfileFallbackSecret: "replacement-profile-secret",
	}

	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-secret-rotated", "execution-rotated", metadata)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer current-profile-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataUsesCachedTokenBeforeProfileFallback(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{}})
	exec.spriteAPIBaseURL = server.URL
	exec.cacheSpriteToken("execution-rotated", "cached-resource-token")
	mgr := newSpritesDestroyManager(t, exec)
	metadata := map[string]interface{}{
		MetadataKeySpritesTokenSecret:                  "deleted-resource-secret",
		MetadataKeySpritesTokenProfileFallbackAPIToken: "current-profile-token",
	}

	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-secret-rotated", "execution-rotated", metadata)
	require.NoError(t, err)
	require.Equal(t, []string{"Bearer cached-resource-token"}, recorder.snapshotAuths())
}

func TestDestroySandboxWithMetadataKeepsProfileFallbackNotFoundAsError(t *testing.T) {
	recorder := &spritesDestroyRecorder{status: http.StatusNotFound}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{}})
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)
	metadata := map[string]interface{}{
		MetadataKeySpritesTokenSecret:                  "deleted-resource-secret",
		MetadataKeySpritesTokenProfileFallbackAPIToken: "current-profile-token",
	}

	err := mgr.DestroySandboxWithMetadata(context.Background(), "kandev-secret-rotated", "execution-rotated", metadata)
	require.ErrorContains(t, err, "failed to destroy sprite")
	require.Equal(t, []string{"Bearer current-profile-token"}, recorder.snapshotAuths())
}

// Task deletion stops the session with StopReasonTaskDeleted. After a backend
// restart the in-memory token cache is empty, so the persisted secret reference
// must still reach the Sprites delete endpoint.
func TestSpritesTaskDeletedStopDestroysSandboxAfterRestart(t *testing.T) {
	recorder := &spritesDestroyRecorder{}
	server := httptest.NewServer(http.HandlerFunc(recorder.handler))
	defer server.Close()

	exec := NewSpritesExecutor(
		&mockSecretStore{store: map[string]string{"sprite-secret": "api-token"}},
		nil, nil, 8765, newTestRegistryLogger(),
	)
	exec.spriteAPIBaseURL = server.URL
	mgr := newSpritesDestroyManager(t, exec)

	execution := &AgentExecution{
		ID:          "execution-check",
		TaskID:      "task-check",
		SessionID:   "session-check",
		RuntimeName: executor.NameSprites,
	}
	execution.setMetadataValue(MetadataKeySpriteName, "kandev-check")
	execution.setMetadataValue(MetadataKeySpritesTokenSecret, "sprite-secret")
	require.NoError(t, mgr.executionStore.Add(execution))

	require.NoError(t, mgr.StopAgentWithReason(context.Background(), execution.ID, StopReasonTaskDeleted, true))
	deletes, path, auth := recorder.snapshot()
	require.Equal(t, 1, deletes)
	require.Equal(t, "DELETE /v1/sprites/kandev-check", path)
	require.Equal(t, "Bearer api-token", auth)
}

func TestSpritesTaskDeletedStopMissingTokenReturnsError(t *testing.T) {
	exec := newTestSpritesExecutor(nil)
	mgr := newSpritesDestroyManager(t, exec)
	execution := &AgentExecution{
		ID:          "execution-check-missing-token",
		TaskID:      "task-check",
		SessionID:   "session-check",
		RuntimeName: executor.NameSprites,
	}
	execution.setMetadataValue(MetadataKeySpriteName, "kandev-check")
	require.NoError(t, mgr.executionStore.Add(execution))

	err := mgr.StopAgentWithReason(context.Background(), execution.ID, StopReasonTaskDeleted, true)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "no API token"))
	_, exists := mgr.executionStore.Get(execution.ID)
	require.True(t, exists, "failed destroy must keep the execution row for retry")
}
