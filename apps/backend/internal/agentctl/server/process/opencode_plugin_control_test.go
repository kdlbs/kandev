package process

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

// The handshake, not the release number, decides how an interrupt is reported.
func TestOpenCodeInterruptOutcomeFollowsHandshake(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.OpenCodePluginRuntime.Version = "2.99.0"
	})
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host)
	interrupt := func() error {
		_, err := manager.sendAutomaticControl(context.Background(), "session-1", 1, "interrupt")
		return err
	}
	require.ErrorContains(t, interrupt(), "unconfirmed")

	raw, err := os.ReadFile(host.BootstrapPath())
	require.NoError(t, err)
	var bootstrap opencodeplugin.Bootstrap
	require.NoError(t, json.Unmarshal(raw, &bootstrap))
	post := func(path string, body any) {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		request, err := http.NewRequest(http.MethodPost, bootstrap.Endpoint+path, bytes.NewReader(payload))
		require.NoError(t, err)
		request.Header.Set("Authorization", "Bearer "+bootstrap.Credential)
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		require.Equal(t, http.StatusOK, response.StatusCode)
	}
	post("/v1/hello", opencodeplugin.HelloRequest{
		ProtocolVersion: opencodeplugin.ProtocolVersion,
		LeaseID:         bootstrap.LeaseID,
		ArtifactHash:    bootstrap.ArtifactHash,
		Runtime:         opencodeplugin.RuntimeInfo{Family: "opencode", Version: "2.99.0"},
		Behaviors: []opencodeplugin.BehaviorRef{
			{ID: opencodeplugin.BehaviorShellOutcomes, Version: opencodeplugin.ShellOutcomesVersion},
		},
	})
	require.ErrorContains(t, interrupt(), "unconfirmed", "a hello alone is not a completed handshake")
	post("/v1/activate?lease="+bootstrap.LeaseID, struct{}{})

	require.NoError(t, interrupt(), "a host without control uses ordinary cancel")
}
