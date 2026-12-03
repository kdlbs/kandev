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

	"github.com/kandev/kandev/internal/agent/agents"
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

func TestBeginCapabilityGenerationForEpochIgnoresStaleRuntime(t *testing.T) {
	mgr := &Manager{runtimeEpoch: 2}
	if _, ok := mgr.beginCapabilityGenerationForEpoch("stale-acp", 1, false); ok {
		t.Fatal("stale runtime epoch allocated a capability generation")
	}
	if mgr.capabilityGenerations["stale-acp"] != 0 {
		t.Fatalf("stale epoch generation = %d, want 0", mgr.capabilityGenerations["stale-acp"])
	}
	generation, ok := mgr.beginCapabilityGenerationForEpoch("stale-acp", 2, false)
	require.True(t, ok)
	require.Equal(t, uint64(1), generation)

	mgr.stopped = true
	if _, ok := mgr.beginCapabilityGenerationForEpoch("stale-acp", 2, false); ok {
		t.Fatal("stopped manager allocated a capability generation")
	}
	require.Equal(t, uint64(1), mgr.capabilityGenerations["stale-acp"])
}

func TestRefreshWithCommandDoesNotReplaceNewerSnapshot(t *testing.T) {
	log := newTestLogger(t)
	reg := registry.NewRegistry(log)
	const agentType = "managed-acp"
	require.NoError(t, reg.Register(&installedInferenceAgent{id: agentType}))

	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/inference/probe":
			startOnce.Do(func() { close(started) })
			<-release
			w.Header().Set("Content-Type", "application/json")
			require.NoError(t, json.NewEncoder(w).Encode(agentctlutil.ProbeResponse{
				Success:        true,
				CurrentModelID: "stale-probe-model",
			}))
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

	done := make(chan error, 1)
	go func() {
		_, err := mgr.RefreshWithCommand(
			context.Background(),
			agentType,
			agents.NewCommand("npx", "@example/managed-acp"),
		)
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("override probe did not start")
	}

	mgr.PublishCapabilities(agentType, AgentCapabilities{
		AgentType:      agentType,
		Status:         StatusOK,
		CurrentModelID: "newer-model",
	})
	close(release)
	require.NoError(t, <-done)

	cached, ok := mgr.Get(agentType)
	require.True(t, ok)
	require.Equal(t, "newer-model", cached.CurrentModelID)
}
