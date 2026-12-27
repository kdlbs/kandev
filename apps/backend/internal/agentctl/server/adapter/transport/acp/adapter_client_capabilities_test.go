package acp

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/common/logger"
)

// initCaptureAgent records the InitializeRequest it was handed so a test can
// assert on what actually crossed the wire, not just on what a helper returned.
type initCaptureAgent struct {
	burstAgent
	mu  sync.Mutex
	req acp.InitializeRequest
}

func (a *initCaptureAgent) Initialize(_ context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	a.mu.Lock()
	a.req = req
	a.mu.Unlock()
	return acp.InitializeResponse{ProtocolVersion: req.ProtocolVersion}, nil
}

func (a *initCaptureAgent) captured() acp.InitializeRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.req
}

func newTestAdapterForAgent(agentID string) *Adapter {
	log, _ := logger.NewLogger(logger.LoggingConfig{
		Level:      "error",
		Format:     "json",
		OutputPath: "stderr",
	})
	return NewAdapter(&shared.Config{AgentID: agentID, WorkDir: "/tmp/test"}, log)
}

// handshakeMeta runs a real Initialize against a fake agent over pipes and
// returns the client capability meta the agent received.
func handshakeMeta(t *testing.T, agentID string) map[string]any {
	t.Helper()

	fake := &initCaptureAgent{}
	a := connectTestAgent(t, agentID, fake)
	initializeTestAgent(t, a)
	return fake.captured().ClientCapabilities.Meta
}

func connectTestAgent(t *testing.T, agentID string, fake acp.Agent) *Adapter {
	t.Helper()
	a := newTestAdapterForAgent(agentID)
	c2aR, c2aW := io.Pipe()
	a2cR, a2cW := io.Pipe()
	t.Cleanup(func() {
		_ = a.Close()
		_ = c2aR.Close()
		_ = c2aW.Close()
		_ = a2cR.Close()
		_ = a2cW.Close()
	})
	if err := a.Connect(c2aW, a2cR); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	acp.NewAgentSideConnection(fake, a2cW, c2aR)
	return a
}

func initializeTestAgent(t *testing.T, a *Adapter) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	drainEvents(a)
}

// Cursor decides its model picker mode from this one key, and it decides once
// per session. Without it a Cursor session is locked to the exploded
// fast=true model rows and cannot run at the regular tier.
func TestInitialize_AdvertisesParameterizedModelPickerToCursor(t *testing.T) {
	meta := handshakeMeta(t, acpcompat.CursorAgentID)

	if got := meta[acpcompat.ParameterizedModelPickerMetaKey]; got != true {
		t.Fatalf("cursor handshake meta[%q] = %v, want true (meta: %v)",
			acpcompat.ParameterizedModelPickerMetaKey, got, meta)
	}
	if got := meta["terminal_output"]; got != true {
		t.Errorf("cursor handshake dropped terminal_output: meta = %v", meta)
	}
}

// The opt-in is Cursor-specific: no other agent's handshake may change shape,
// since an unrecognized meta key is at best ignored and at worst a behavior
// change we did not ask for.
func TestInitialize_LeavesOtherAgentsHandshakeUnchanged(t *testing.T) {
	for _, agentID := range []string{"claude-acp", codexAgentID, grokAgentID, "opencode-acp"} {
		t.Run(agentID, func(t *testing.T) {
			meta := handshakeMeta(t, agentID)

			if _, ok := meta[acpcompat.ParameterizedModelPickerMetaKey]; ok {
				t.Errorf("%s handshake carries %q; it is Cursor-only (meta: %v)",
					agentID, acpcompat.ParameterizedModelPickerMetaKey, meta)
			}
			if got := meta["terminal_output"]; got != true {
				t.Errorf("%s handshake meta = %v, want terminal_output true", agentID, meta)
			}
		})
	}
}

func TestClientCapabilitiesForAgent(t *testing.T) {
	cursor := clientCapabilitiesForAgent(acpcompat.CursorAgentID, false, false, false)
	if cursor.Meta[acpcompat.ParameterizedModelPickerMetaKey] != true {
		t.Errorf("cursor meta = %v, want %q true", cursor.Meta, acpcompat.ParameterizedModelPickerMetaKey)
	}

	other := clientCapabilitiesForAgent("claude-acp", false, false, false)
	if _, ok := other.Meta[acpcompat.ParameterizedModelPickerMetaKey]; ok {
		t.Errorf("non-cursor meta = %v, want no %q", other.Meta, acpcompat.ParameterizedModelPickerMetaKey)
	}

	// Distinct maps per call: a shared map would let one agent's session leak
	// the key into another's handshake.
	cursor.Meta["test_isolation"] = true
	if _, ok := other.Meta["test_isolation"]; ok {
		t.Error("clientCapabilitiesForAgent returned a shared meta map")
	}
}

// TestCopilotNativeCapabilitySubscription pins the provider-scoped opt-in:
// only a Copilot launch that negotiated native events advertises the vendor
// subscription, and the standard compaction capability stays independent.
func TestCopilotNativeCapabilitySubscription(t *testing.T) {
	enabled := clientCapabilitiesForAgent(copilotAgentID, false, true, false)
	meta, ok := enabled.Meta[copilotCapabilityMetaKey].(map[string]any)
	if !ok {
		t.Fatalf("copilot meta = %#v, want %q", enabled.Meta, copilotCapabilityMetaKey)
	}
	events, ok := meta["events"].([]string)
	if !ok {
		t.Fatalf("events = %#v, want []string", meta["events"])
	}
	want := []string{
		copilotNativeTypeCompactionStart,
		copilotNativeTypeCompactionComplete,
		copilotNativeTypeUsage,
		copilotNativeTypeSystemNotification,
	}
	if len(events) != len(want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("events[%d] = %q, want %q", i, events[i], want[i])
		}
	}
	if enabled.Session == nil || enabled.Session.Compaction == nil {
		t.Fatal("standard compaction capability must remain advertised")
	}

	disabled := clientCapabilitiesForAgent(copilotAgentID, false, false, false)
	if _, exists := disabled.Meta[copilotCapabilityMetaKey]; exists {
		t.Fatalf("disabled copilot capabilities unexpectedly advertise %q", copilotCapabilityMetaKey)
	}

	other := clientCapabilitiesForAgent("claude-acp", false, true, false)
	if _, exists := other.Meta[copilotCapabilityMetaKey]; exists {
		t.Fatalf("non-copilot capabilities unexpectedly advertise %q", copilotCapabilityMetaKey)
	}
}

// TestCopilotSkillBudgetCapabilitySubscription pins the separate warning
// opt-in. The warning event is never advertised without both the native
// subscription and the backend's ability to persist it.
func TestCopilotSkillBudgetCapabilitySubscription(t *testing.T) {
	enabled := clientCapabilitiesForAgent(copilotAgentID, false, true, true)
	meta, ok := enabled.Meta[copilotCapabilityMetaKey].(map[string]any)
	if !ok {
		t.Fatalf("copilot meta = %#v, want %q", enabled.Meta, copilotCapabilityMetaKey)
	}
	events, _ := meta["events"].([]string)
	found := false
	for _, event := range events {
		if event == copilotNativeTypeWarning {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %#v, want %q", events, copilotNativeTypeWarning)
	}

	withoutProjector := clientCapabilitiesForAgent(copilotAgentID, false, true, false)
	meta, _ = withoutProjector.Meta[copilotCapabilityMetaKey].(map[string]any)
	events, _ = meta["events"].([]string)
	for _, event := range events {
		if event == copilotNativeTypeWarning {
			t.Fatalf("events = %#v, must not include %q without the opt-in", events, copilotNativeTypeWarning)
		}
	}

	withoutNative := clientCapabilitiesForAgent(copilotAgentID, false, false, true)
	if _, exists := withoutNative.Meta[copilotCapabilityMetaKey]; exists {
		t.Fatalf("warning opt-in without native events advertised %q", copilotCapabilityMetaKey)
	}
}

func TestInitialize_GoalNegotiation(t *testing.T) {
	for _, id := range []string{codexAgentID, claudeAgentID, grokAgentID, "custom-acp"} {
		t.Run(id, func(t *testing.T) {
			meta := handshakeMeta(t, id)
			if id != codexAgentID && id != claudeAgentID {
				if _, ok := meta["jetbrains"]; ok {
					t.Fatalf("unexpected Air negotiation for %s", id)
				}
				return
			}
			jb, _ := nestedMap(meta, "jetbrains")
			air, _ := nestedMap(jb, "air")
			caps, ok := air["capabilities"].([]any)
			if !ok || len(caps) != 0 || air["version"] != float64(1) {
				t.Fatalf("expected Air v1 with empty optional capabilities, got %v", meta)
			}
		})
	}
}
