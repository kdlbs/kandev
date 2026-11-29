package hostutility

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/registry"
	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-SETUP-READINESS-001.2
func TestRefreshDoesNotReturnSupersededCapabilityProbe(t *testing.T) {
	log := newTestLogger(t)
	reg := registry.NewRegistry(log)
	const agentType = "refresh-generation-acp"
	require.NoError(t, reg.Register(&installedInferenceAgent{id: agentType}))

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var probeCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/inference/probe":
			call := probeCalls.Add(1)
			if call == 1 {
				close(firstStarted)
				<-releaseFirst
			}
			model := "new-probe-model"
			if call == 1 {
				model = "superseded-probe-model"
			}
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(agentctlutil.ProbeResponse{
				Success:        true,
				CurrentModelID: model,
			}); err != nil {
				t.Errorf("encode probe response: %v", err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	host, port := serverHostPort(t, server)
	mgr := NewManager(reg, host, port, nil, log)
	mgr.instances[agentType] = &instance{
		agentType: agentType,
		workDir:   t.TempDir(),
		client:    agentctlclient.NewClient(host, port, log),
	}
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseFirst) }) }
	defer release()

	type refreshResult struct {
		caps AgentCapabilities
		err  error
	}
	firstDone := make(chan refreshResult, 1)
	go func() {
		caps, err := mgr.Refresh(context.Background(), agentType)
		firstDone <- refreshResult{caps: caps, err: err}
	}()
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first capability probe did not start")
	}

	secondDone := make(chan refreshResult, 1)
	go func() {
		caps, err := mgr.Refresh(context.Background(), agentType)
		secondDone <- refreshResult{caps: caps, err: err}
	}()
	var second refreshResult
	select {
	case second = <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("newer capability probe did not finish")
	}
	require.NoError(t, second.err)
	require.Equal(t, "new-probe-model", second.caps.CurrentModelID)
	release()

	var first refreshResult
	select {
	case first = <-firstDone:
	case <-time.After(time.Second):
		t.Fatal("superseded capability probe did not finish")
	}
	require.ErrorIs(t, first.err, errCapabilityRefreshSuperseded)
	require.Empty(t, first.caps)
	cached, ok := mgr.Get(agentType)
	require.True(t, ok)
	require.Equal(t, "new-probe-model", cached.CurrentModelID)
}
