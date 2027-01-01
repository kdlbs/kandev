package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/stretchr/testify/require"
)

func TestSpritesAccountTokenStaysInBackend(t *testing.T) {
	const accountToken = "sprite-account-fixture-token"
	gotAuthorization := make(chan string, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization <- r.Header.Get("Authorization")
		if r.URL.Path != "/v1/sprites/fixture" {
			t.Errorf("provider request path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"name":"fixture","backend":"sprites_2"}`))
	}))
	defer provider.Close()

	req := &ExecutorCreateRequest{
		Env: map[string]string{
			"SPRITES_API_TOKEN": accountToken,
			"GH_TOKEN":          "github-fixture-token",
			"OPENAI_API_KEY":    "agent-fixture-key",
		},
		AgentConfig: &fakeRuntimeAgent{
			MockAgent: agents.NewMockAgent(),
			id:        "codex",
			stripEnv:  []string{"NODE_OPTIONS"},
		},
		Metadata: map[string]interface{}{},
	}
	executor := newTestSpritesExecutor(nil)

	setupEnv := strings.Join(executor.buildSpriteEnv(req.Env), "\n")
	require.NotContains(t, setupEnv, "SPRITES_API_TOKEN=")
	require.Contains(t, setupEnv, "GH_TOKEN=github-fixture-token")

	instanceReq := agentctlInstanceRequest(req, spritesWorkspacePath)
	require.NotContains(t, instanceReq.Env, "SPRITES_API_TOKEN")
	require.Equal(t, "agent-fixture-key", instanceReq.Env["OPENAI_API_KEY"])
	require.Equal(t, "github-fixture-token", instanceReq.Env["GH_TOKEN"])
	require.Equal(t, []string{"NODE_OPTIONS", "SPRITES_API_TOKEN"}, instanceReq.StripEnv)
	encoded, err := json.Marshal(instanceReq)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), accountToken)

	backend, err := readSpriteBackend(context.Background(), req.Env["SPRITES_API_TOKEN"], "fixture", provider.URL)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend)
	require.Equal(t, "Bearer "+accountToken, <-gotAuthorization)
}
