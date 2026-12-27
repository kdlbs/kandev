package hostutility

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
)

func TestProfileBaselineReuseAcrossProfiles(t *testing.T) {
	var calls atomic.Int32
	manager, server := newProfileProbeTestManager(t, agents.NewClaudeACP(), nil, func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"success":true,"models":[{"id":"model","name":"Model"}]}`))
	})
	defer server.Close()
	probe := func(scope string, refresh bool) ProfileCapabilityResult {
		t.Helper()
		result, err := manager.ProbeProfileCapabilities(context.Background(), "claude-acp", ProfileCapabilityRequest{Context: ProfileProbeContext{Scope: scope, ReuseScope: "user-1"}, Refresh: refresh})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first := probe("user-1:first", false)
	second := probe("user-1:second", false)
	if calls.Load() != 1 {
		t.Fatalf("provider executions = %d, want 1", calls.Load())
	}
	if first.ContextRevision == second.ContextRevision {
		t.Fatal("duplicate retained source revision")
	}
	if _, ok := manager.profileCache.getCapability(profileCapabilityKey(manager.profileKey, second.ContextRevision), time.Now()); ok {
		t.Fatal("borrowed baseline was promoted into the receiving profile cache")
	}
	for _, other := range []ProfileProbeContext{
		{Scope: "user-2:first", ReuseScope: "user-2"},
		{Scope: "user-1:changed", ReuseScope: "user-1", Env: map[string]string{"TOKEN": "changed"}},
	} {
		if _, err := manager.ProbeProfileCapabilities(context.Background(), "claude-acp", ProfileCapabilityRequest{Context: other}); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("isolated contexts executions = %d, want 3", calls.Load())
	}
	probe("user-1:second", true)
	if calls.Load() != 4 {
		t.Fatalf("refresh executions = %d, want 4", calls.Load())
	}
}

func TestProfileRecentBaselineExpires(t *testing.T) {
	cache := newProfileCapabilityCache()
	now := time.Now()
	cache.setRecentBaseline("recent", "agent", ProfileCapabilityResult{Capabilities: AgentCapabilities{Status: StatusOK}}, now, 0)
	if _, ok := cache.getCapability("recent", now.Add(29*time.Second)); !ok {
		t.Fatal("fresh baseline missing")
	}
	if _, ok := cache.getCapability("recent", now.Add(30*time.Second)); ok {
		t.Fatal("expired baseline reused")
	}
	cache.setRecentBaseline("failed", "agent", ProfileCapabilityResult{Capabilities: AgentCapabilities{Status: StatusFailed}}, now, 0)
	if _, ok := cache.getCapability("failed", now); ok {
		t.Fatal("failure reused")
	}
}

func TestProfileFailedRefreshEvictsBaseline(t *testing.T) {
	var calls atomic.Int32
	manager, server := newProfileProbeTestManager(t, agents.NewClaudeACP(), nil, func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"success":true,"models":[{"id":"old","name":"Old"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":false,"error":"unavailable"}`))
	})
	defer server.Close()
	for i, scope := range []string{"first", "first", "first", "second"} {
		result, err := manager.ProbeProfileCapabilities(context.Background(), "claude-acp", ProfileCapabilityRequest{Context: ProfileProbeContext{Scope: scope, ReuseScope: "user"}, Refresh: i == 1})
		if i > 0 && err == nil && result.Capabilities.Status == StatusOK {
			t.Fatalf("request %d reused stale success", i)
		}
	}
}

func TestProfileRecentRefreshFailureAndPendingWrite(t *testing.T) {
	for _, failure := range []struct {
		name   string
		result ProfileCapabilityResult
		err    error
	}{
		{name: "status", result: ProfileCapabilityResult{Capabilities: AgentCapabilities{Status: StatusFailed}}},
		{name: "error", err: errors.New("unavailable")},
	} {
		t.Run(failure.name, func(t *testing.T) {
			manager := &Manager{profileCache: newProfileCapabilityCache()}
			success := ProfileCapabilityResult{Capabilities: AgentCapabilities{Status: StatusOK}}
			started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				_, _ = manager.withRecentBaseline("shared", "agent", false, reuseProfileBaselineForTest, func() (ProfileCapabilityResult, error) {
					close(started)
					<-release
					return success, nil
				})
			}()
			<-started
			_, _ = manager.withRecentBaseline("shared", "agent", true, reuseProfileBaselineForTest, func() (ProfileCapabilityResult, error) { return failure.result, failure.err })
			close(release)
			<-done
			called := false
			_, _ = manager.withRecentBaseline("shared", "agent", false, reuseProfileBaselineForTest, func() (ProfileCapabilityResult, error) { called = true; return success, nil })
			if !called {
				t.Fatal("pre-refresh completion restored a stale baseline")
			}
			_, _ = manager.withRecentBaseline("shared", "agent", true, reuseProfileBaselineForTest, func() (ProfileCapabilityResult, error) { return failure.result, failure.err })
			if _, ok := manager.profileCache.getCapability("shared", time.Now()); ok {
				t.Fatal("failed refresh retained success")
			}
		})
	}
}

func TestProfileCopilotPreflightFailureIsNotCached(t *testing.T) {
	configDir, runner := copilotUtilityFixture(t)
	manager, server := newProfileProbeTestManager(t, agents.NewCopilotACP(), nil, func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
		_, _ = w.Write([]byte(`{"success":true,"models":[{"id":"model","name":"Model"}]}`))
	})
	defer server.Close()
	manager.SetManagedRuntimeSelectionStore(&copilotUtilitySelection{version: "1.0.104"})
	manager.SetCopilotPluginRunner(runner)
	mount := t.TempDir()
	manifest := filepath.Join(mount, "plugin.json")
	if err := os.WriteFile(manifest, []byte(`{"name":"spark","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	req := ProfileCapabilityRequest{Context: ProfileProbeContext{
		CLIFlags: []string{"--plugin-dir", mount},
		Scope:    "user:profile", ReuseScope: "user", Env: map[string]string{"COPILOT_HOME": configDir},
		CopilotSelectedPlugins: []string{"installed:m/spark"},
	}}
	first, err := manager.ProbeProfileCapabilities(t.Context(), agents.CopilotACPAgentID, req)
	if err != nil || first.Capabilities.Status != StatusUnsupported {
		t.Fatalf("first preflight = %s, %v", first.Capabilities.Status, err)
	}
	if err := os.WriteFile(manifest, []byte(`{"name":"other","version":"1.0.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := manager.ProbeProfileCapabilities(t.Context(), agents.CopilotACPAgentID, req)
	if err != nil || second.Capabilities.Status != StatusOK || runner.calls != 2 {
		t.Fatalf("repaired preflight = %s, %v; calls = %d", second.Capabilities.Status, err, runner.calls)
	}
}

func reuseProfileBaselineForTest(result ProfileCapabilityResult) (ProfileCapabilityResult, error) {
	return result, nil
}
