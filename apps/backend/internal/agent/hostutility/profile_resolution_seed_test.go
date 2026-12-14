package hostutility

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	agentctlutil "github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/utility"
)

const (
	seedTestAgent       = "claude-acp"
	seedTestModelID     = "seed-model"
	seedTestModeID      = "default"
	seedTestOtherModel  = "other-model"
	seedTestScope       = "user-1:seed-profile"
	seedTestOptionID    = "effort"
	seedTestOptionValue = "medium"
)

func TestProfileProbeSeedsDefaultModelResolution(t *testing.T) {
	var probes atomic.Int32
	manager, _ := newProfileProbeTestManager(
		t, agents.NewClaudeACP(), nil,
		func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
			probes.Add(1)
			writeSeedTestProbeResponse(w, true)
		},
	)
	profileContext := ProfileProbeContext{Scope: seedTestScope}
	baseline, err := manager.ProbeProfileCapabilities(
		context.Background(), seedTestAgent, ProfileCapabilityRequest{Context: profileContext},
	)
	if err != nil {
		t.Fatalf("ProbeProfileCapabilities: %v", err)
	}
	if got := probes.Load(); got != 1 {
		t.Fatalf("provider probes after baseline = %d, want 1", got)
	}

	for _, mode := range []string{"", seedTestModeID} {
		resolution, err := manager.ResolveModelConfig(
			context.Background(), seedTestAgent,
			ModelConfigResolutionRequest{
				Model: seedTestModelID, Mode: mode, ProfileContext: &profileContext,
			},
		)
		if err != nil {
			t.Fatalf("ResolveModelConfig(mode=%q): %v", mode, err)
		}
		if resolution.Status != StatusOK || resolution.ContextRevision != baseline.ContextRevision {
			t.Fatalf("resolution(mode=%q) = %#v, want seeded ok revision %q", mode, resolution, baseline.ContextRevision)
		}
		if len(resolution.ConfigOptions) != 1 ||
			resolution.ConfigOptions[0].ID != seedTestOptionID ||
			resolution.ConfigOptions[0].CurrentValue != seedTestOptionValue {
			t.Fatalf("resolution(mode=%q) options = %#v, want seeded effort option", mode, resolution.ConfigOptions)
		}
		if got := probes.Load(); got != 1 {
			t.Fatalf("provider probes after seeded hit(mode=%q) = %d, want 1", mode, got)
		}
	}

	if _, err := manager.ResolveModelConfig(
		context.Background(), seedTestAgent,
		ModelConfigResolutionRequest{Model: seedTestOtherModel, ProfileContext: &profileContext},
	); err != nil {
		t.Fatalf("ResolveModelConfig(other model): %v", err)
	}
	if got := probes.Load(); got != 2 {
		t.Fatalf("provider probes after non-default model = %d, want 2", got)
	}

	if _, err := manager.ResolveModelConfig(
		context.Background(), seedTestAgent,
		ModelConfigResolutionRequest{Model: seedTestModelID, ProfileContext: &profileContext, Refresh: true},
	); err != nil {
		t.Fatalf("ResolveModelConfig(refresh): %v", err)
	}
	if got := probes.Load(); got != 3 {
		t.Fatalf("provider probes after explicit refresh = %d, want 3", got)
	}

	manager.invalidateProfileCapabilities(seedTestAgent)
	if _, err := manager.ResolveModelConfig(
		context.Background(), seedTestAgent,
		ModelConfigResolutionRequest{Model: seedTestModelID, ProfileContext: &profileContext},
	); err != nil {
		t.Fatalf("ResolveModelConfig(after invalidation): %v", err)
	}
	if got := probes.Load(); got != 4 {
		t.Fatalf("provider probes after runtime invalidation = %d, want 4", got)
	}
}

func TestProfileProbeDoesNotSeedResolutionForFailedProbe(t *testing.T) {
	var probes atomic.Int32
	manager, _ := newProfileProbeTestManager(
		t, agents.NewClaudeACP(), nil,
		func(w http.ResponseWriter, _ agentctlutil.ProbeRequest) {
			probes.Add(1)
			writeSeedTestProbeResponse(w, false)
		},
	)
	profileContext := ProfileProbeContext{Scope: seedTestScope}
	baseline, err := manager.ProbeProfileCapabilities(
		context.Background(), seedTestAgent, ProfileCapabilityRequest{Context: profileContext},
	)
	if err != nil {
		t.Fatalf("ProbeProfileCapabilities: %v", err)
	}
	if baseline.Capabilities.Status != StatusFailed {
		t.Fatalf("baseline status = %q, want failed", baseline.Capabilities.Status)
	}
	resolution, err := manager.ResolveModelConfig(
		context.Background(), seedTestAgent,
		ModelConfigResolutionRequest{Model: seedTestModelID, ProfileContext: &profileContext},
	)
	if err != nil {
		t.Fatalf("ResolveModelConfig: %v", err)
	}
	if resolution.Status != StatusFailed {
		t.Fatalf("resolution status = %q, want failed", resolution.Status)
	}
	if got := probes.Load(); got != 2 {
		t.Fatalf("provider probes = %d, want fresh resolution probe after failed baseline", got)
	}
}

func writeSeedTestProbeResponse(w http.ResponseWriter, success bool) {
	response := agentctlutil.ProbeResponse{
		Success:        success,
		CurrentModelID: seedTestModelID,
		CurrentModeID:  seedTestModeID,
		Models:         []agentctlutil.ProbeModel{{ID: seedTestModelID, Name: "Seed model"}},
		Modes:          []agentctlutil.ProbeMode{{ID: seedTestModeID, Name: "Default"}},
		ConfigOptions: []agentctlutil.ProbeConfigOption{{
			Type:         "select",
			ID:           seedTestOptionID,
			Name:         "Effort",
			CurrentValue: seedTestOptionValue,
			Options: []agentctlutil.ProbeConfigOptionChoice{
				{Value: seedTestOptionValue, Name: "Medium"},
			},
		}},
	}
	if !success {
		response.Error = "profile probe failed"
	}
	data, _ := json.Marshal(response)
	_, _ = w.Write(data)
}
