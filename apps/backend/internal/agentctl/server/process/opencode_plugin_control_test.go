package process

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

const (
	processPluginInstanceID = "instance-1"
	processPluginProcessID  = 4242
	processPluginDirectory  = "/workspace/test"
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
		InstanceID:      processPluginInstanceID,
		ProcessID:       processPluginProcessID,
		Directory:       processPluginDirectory,
		Runtime:         opencodeplugin.RuntimeInfo{Family: "opencode", Version: "2.99.0"},
		Behaviors: []opencodeplugin.BehaviorRef{
			{ID: opencodeplugin.BehaviorShellOutcomes, Version: opencodeplugin.ShellOutcomesVersion},
		},
	})
	require.ErrorContains(t, interrupt(), "unconfirmed", "a hello alone is not a completed handshake")
	post("/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+processPluginInstanceID, struct{}{})

	require.NoError(t, interrupt(), "a host without control uses ordinary cancel")
}

func postProcessPluginRequest(
	t *testing.T, bootstrap opencodeplugin.Bootstrap, path string, body any,
) int {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		payload, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(payload)
	}
	request, err := http.NewRequest(http.MethodPost, bootstrap.Endpoint+path, reader)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+bootstrap.Credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	return response.StatusCode
}

func TestAutomaticControlDuringPluginReload(t *testing.T) {
	manager := newOpenCodePluginManager(t, func(cfg *config.InstanceConfig) {
		cfg.OpenCodePluginRuntime.Version = "2.99.0"
	})
	manager.prepareOpenCodePlugin()
	host := manager.openCodePlugin()
	require.NotNil(t, host)
	raw, err := os.ReadFile(host.BootstrapPath())
	require.NoError(t, err)
	var bootstrap opencodeplugin.Bootstrap
	require.NoError(t, json.Unmarshal(raw, &bootstrap))

	hello := opencodeplugin.HelloRequest{
		ProtocolVersion: opencodeplugin.ProtocolVersion,
		LeaseID:         bootstrap.LeaseID,
		ArtifactHash:    bootstrap.ArtifactHash,
		InstanceID:      processPluginInstanceID,
		ProcessID:       processPluginProcessID,
		Directory:       processPluginDirectory,
		Runtime:         opencodeplugin.RuntimeInfo{Family: "opencode", Version: "2.99.0"},
		Behaviors: []opencodeplugin.BehaviorRef{
			{ID: opencodeplugin.BehaviorShellOutcomes, Version: opencodeplugin.ShellOutcomesVersion},
			{ID: opencodeplugin.BehaviorScheduledTurns, Version: opencodeplugin.ScheduledTurnsVersion},
			{ID: opencodeplugin.BehaviorAutomaticControl, Version: 1},
		},
	}
	require.Equal(t, http.StatusOK, postProcessPluginRequest(t, bootstrap, "/v1/hello", hello))
	require.Equal(t, http.StatusOK, postProcessPluginRequest(t, bootstrap,
		"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+processPluginInstanceID, nil))
	shellRaw, err := opencodeplugin.MarshalShellConfig(nil)
	require.NoError(t, err)
	require.True(t, host.SetBehaviorConfig(opencodeplugin.BehaviorShellOutcomes, shellRaw))

	require.Equal(t, http.StatusOK, postProcessPluginRequest(t, bootstrap, "/v1/release",
		opencodeplugin.ReleaseRequest{InstanceID: processPluginInstanceID}))
	require.False(t, host.Ready())

	_, err = manager.sendAutomaticControl(context.Background(), "session-1", 1, "interrupt")
	require.NoError(t, err, "stop during the reload gap uses ordinary cancel")

	promptStart := time.Now()
	manager.waitOpenCodePluginConfigApplied(host)
	require.Less(t, time.Since(promptStart), 200*time.Millisecond,
		"a prompt must not wait for configuration no instance can apply")

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	waitStart := time.Now()
	err = host.WaitConfigApplied(ctx, host.ConfigRevision())
	require.Error(t, err)
	require.Less(t, time.Since(waitStart), 200*time.Millisecond)

	reloaded := hello
	reloaded.InstanceID = "instance-2"
	require.Equal(t, http.StatusOK, postProcessPluginRequest(t, bootstrap, "/v1/hello", reloaded))
	require.Equal(t, http.StatusOK, postProcessPluginRequest(t, bootstrap,
		"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId=instance-2", nil))
	require.True(t, host.Ready())
}
