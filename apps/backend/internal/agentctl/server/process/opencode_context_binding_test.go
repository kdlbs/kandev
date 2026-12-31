package process

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
)

type contextBindingAdapter struct {
	adapter.AgentAdapter
	binding opencodeplugin.ContextWindowBinding
}

func (a *contextBindingAdapter) OpenCodePluginContextBinding() (
	opencodeplugin.ContextWindowBinding, bool,
) {
	return a.binding, true
}

func TestOpenCodeContextBindingWaitsForPluginConfigApplication(t *testing.T) {
	manager := newIncrementalShellManager(t)
	fixture := startScheduledTurnHost(t, manager)
	handshakeContextHost(t, fixture.bootstrap)
	manager.SetOpenCodePluginHost(fixture.host)
	source := &contextBindingAdapter{binding: opencodeplugin.ContextWindowBinding{
		NativeSessionID: "ses-root", NativeGeneration: 1, TurnID: "7",
	}}
	synced := make(chan struct{})
	go func() {
		manager.syncOpenCodePluginClaims(source)
		close(synced)
	}()
	require.Eventually(t, func() bool { return fixture.host.ConfigRevision() > 0 },
		2*time.Second, 5*time.Millisecond)
	select {
	case <-synced:
		t.Fatal("context binding sync returned before the plugin applied its configuration")
	case <-time.After(50 * time.Millisecond):
	}
	revision := fixture.host.ConfigRevision()
	requestCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet,
		fixture.bootstrap.Endpoint+"/v1/config?lease="+fixture.bootstrap.LeaseID+
			"&revision="+strconv.FormatUint(revision, 10)+"&instanceId="+processPluginInstanceID, nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer "+fixture.bootstrap.Credential)
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		response, requestErr := http.DefaultClient.Do(request)
		if requestErr == nil {
			_ = response.Body.Close()
		}
	}()
	select {
	case <-synced:
	case <-time.After(2 * time.Second):
		t.Fatal("context binding sync did not resume after the plugin requested its config revision")
	}
	cancel()
	<-requestDone
}

func handshakeContextHost(t *testing.T, bootstrap opencodeplugin.Bootstrap) {
	t.Helper()
	status, raw := scheduledHostHTTP(t, bootstrap, http.MethodPost, "/v1/hello",
		opencodeplugin.HelloRequest{
			ProtocolVersion: opencodeplugin.ProtocolVersion,
			LeaseID:         bootstrap.LeaseID,
			ArtifactHash:    bootstrap.ArtifactHash,
			InstanceID:      processPluginInstanceID,
			ProcessID:       processPluginProcessID,
			Directory:       processPluginDirectory,
			Runtime:         opencodeplugin.RuntimeInfo{Family: "opencode", Version: "2.5.1"},
			Behaviors: []opencodeplugin.BehaviorRef{{
				ID: opencodeplugin.BehaviorContextWindow, Version: opencodeplugin.ContextWindowVersion,
			}},
		})
	require.Equal(t, http.StatusOK, status, string(raw))
	status, raw = scheduledHostHTTP(t, bootstrap, http.MethodPost,
		"/v1/activate?lease="+bootstrap.LeaseID+"&instanceId="+processPluginInstanceID, nil)
	require.Equal(t, http.StatusOK, status, string(raw))
	var response opencodeplugin.HelloResponse
	require.NoError(t, json.Unmarshal(raw, &response))
	require.True(t, response.Ready)
}
