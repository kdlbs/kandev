package controller

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/discovery"
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/stretchr/testify/require"
)

type managedTestAgent struct {
	testAgent
	spec agents.ManagedNPMRuntimeSpec
}

func (a *managedTestAgent) ManagedNPMRuntime() agents.ManagedNPMRuntimeSpec {
	return a.spec
}

func TestAvailableAgentIncludesManagedRuntimeMetadata(t *testing.T) {
	ag := &managedTestAgent{
		testAgent: testAgent{id: "managed-acp", name: "Managed", enabled: true},
		spec:      agents.ManagedNPMRuntimeSpec{Package: "@example/managed-acp"},
	}
	ctrl := newTestController(map[string]agents.Agent{ag.ID(): ag})
	ctrl.SetRuntimeUpdater(&fakeRuntimeUpdater{
		current:      hostutility.AgentCapabilities{AgentVersion: "1.2.3"},
		currentFound: true,
	})

	item := ctrl.buildAvailableAgentDTO(context.Background(), ag, discovery.Availability{
		Name:      ag.ID(),
		Available: true,
	}, time.Now())

	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal available agent: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal available agent: %v", err)
	}
	runtimeUpdate, ok := payload["runtime_update"].(map[string]any)
	if !ok {
		t.Fatal("runtime_update missing, want managed runtime metadata")
	}
	if runtimeUpdate["package"] != "@example/managed-acp" {
		t.Fatalf("package = %#v, want @example/managed-acp", runtimeUpdate["package"])
	}
	if runtimeUpdate["supported"] != true {
		t.Fatalf("supported = %#v, want true", runtimeUpdate["supported"])
	}
	if runtimeUpdate["current_version"] != "1.2.3" {
		t.Fatalf("current_version = %#v, want 1.2.3", runtimeUpdate["current_version"])
	}
}

func TestUnavailableManagedAgentOmitsRuntimeMetadata(t *testing.T) {
	ag := &managedTestAgent{
		testAgent: testAgent{id: "managed-acp", name: "Managed", enabled: true},
		spec:      agents.ManagedNPMRuntimeSpec{Package: "@example/managed-acp"},
	}
	ctrl := newTestController(map[string]agents.Agent{ag.ID(): ag})
	item := ctrl.buildAvailableAgentDTO(
		context.Background(),
		ag,
		discovery.Availability{Name: ag.ID(), Available: false},
		time.Now(),
	)
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal available agent: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal available agent: %v", err)
	}
	if _, exists := payload["runtime_update"]; exists {
		t.Fatal("runtime_update present for unavailable agent")
	}
}

// @covers AC-AGENTS-SETUP-READINESS-001.1, AC-AGENTS-SETUP-READINESS-001.2, AC-AGENTS-SETUP-READINESS-001.5
func TestAvailableAgentsHostSetup(t *testing.T) {
	setupTime := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	setup := &hostutility.HostSetupReadiness{
		State: hostutility.HostSetupReady, ReasonCode: "verified", Scope: hostutility.HostSetupScopeKandevServer,
		RuntimeRevision: "opaque-revision", CheckedAt: setupTime, DurationMs: 42,
	}
	ag := &testAgent{id: "claude-acp", name: "Claude Code", enabled: true}
	controller := newTestController(map[string]agents.Agent{ag.ID(): ag})
	controller.hostUtility = &hostCLICapabilities{caps: hostutility.AgentCapabilities{
		AgentType: ag.ID(), Status: hostutility.StatusOK, HostSetup: setup,
	}}
	item := controller.buildAvailableAgentDTO(context.Background(), ag, discovery.Availability{
		Name: ag.ID(), Available: true,
	}, time.Now())
	if item.HostSetup == nil || item.HostSetup.State != string(hostutility.HostSetupReady) ||
		item.HostSetup.RuntimeRevision != "opaque-revision" || item.HostSetup.DurationMs != 42 {
		t.Fatalf("host setup DTO = %+v", item.HostSetup)
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private@example.test") || strings.Contains(string(encoded), "/home/") {
		t.Fatalf("setup DTO exposed account identity or host path: %s", encoded)
	}

	controller.hostUtility = nil
	initial := controller.buildHostSetupDTO("claude-acp")
	if initial == nil || initial.State != string(hostutility.HostSetupUnverified) || initial.Scope != hostutility.HostSetupScopeKandevServer {
		t.Fatalf("initial host setup = %+v, want unverified server scope", initial)
	}
	if controller.buildHostSetupDTO("opencode-acp") != nil {
		t.Fatal("host setup was included for an unsupported provider")
	}

	registryDiscovery, err := discovery.LoadRegistry(context.Background(), controller.agentRegistry, controller.logger)
	if err != nil {
		t.Fatal(err)
	}
	controller.discovery = registryDiscovery
	controller.hostUtility = &hostCLICapabilities{caps: hostutility.AgentCapabilities{
		AgentType: ag.ID(), Status: hostutility.StatusOK, HostSetup: setup,
	}}
	hub := &captureBroadcaster{}
	controller.hub = hub
	controller.BroadcastAvailableAgents()
	if len(hub.msg) != 1 || hub.msg[0].Action != "agent.available.updated" {
		t.Fatalf("broadcast = %+v, want available-agent update", hub.msg)
	}
	var payload struct {
		Agents []dto.AvailableAgentDTO `json:"agents"`
	}
	if err := json.Unmarshal(hub.msg[0].Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Agents) != 1 || payload.Agents[0].HostSetup == nil ||
		payload.Agents[0].HostSetup.RuntimeRevision != "opaque-revision" {
		t.Fatalf("available-agent event = %+v, want projected host setup", payload.Agents)
	}
}

func TestAvailableAgentIgnoresMismatchedManagedRuntimeSelection(t *testing.T) {
	ag := &managedTestAgent{
		testAgent: testAgent{id: "managed-acp", name: "Managed", enabled: true},
		spec: agents.ManagedNPMRuntimeSpec{
			Package:        "@example/managed-acp",
			DefaultVersion: "1.2.3",
		},
	}
	selectionStore := newRecoverySelectionStore()
	selectionStore.values["managed-acp\x00@example/managed-acp"] = managedruntime.Selection{
		Package: "@other/managed-acp",
		Version: "9.9.9",
	}
	ctrl := newTestController(map[string]agents.Agent{ag.ID(): ag})
	ctrl.SetManagedRuntimeSelectionStore(selectionStore)

	item := ctrl.buildAvailableAgentDTO(
		context.Background(),
		ag,
		discovery.Availability{Name: ag.ID(), Available: true},
		time.Now(),
	)
	if item.RuntimeUpdate == nil {
		t.Fatal("runtime_update missing")
	}
	if item.RuntimeUpdate.ActiveVersion != "" {
		t.Fatalf("active_version = %q, want empty for mismatched selection", item.RuntimeUpdate.ActiveVersion)
	}
	if item.RuntimeUpdate.EffectiveVersion != "1.2.3" {
		t.Fatalf("effective_version = %q, want default 1.2.3", item.RuntimeUpdate.EffectiveVersion)
	}
}

type opencodeDiscoverySelectionStore struct {
	*recoverySelectionStore
	selection managedruntime.OpenCodeSelection
}

func (s *opencodeDiscoverySelectionStore) GetOpenCodeSelection(context.Context) (managedruntime.OpenCodeSelection, bool, error) {
	return s.selection, true, nil
}

func TestAvailableOpenCodeRuntimeMetadataUsesSelectedFamily(t *testing.T) {
	openCode := agents.NewOpenCodeACP()
	defaultVersion := agents.MustDefaultManagedNPMRuntimeVersion(managedruntime.OpenCodeV2Package)
	store := &opencodeDiscoverySelectionStore{
		recoverySelectionStore: newRecoverySelectionStore(),
		selection: managedruntime.OpenCodeSelection{
			SchemaVersion:         1,
			Family:                managedruntime.OpenCodeFamilyV2,
			Source:                managedruntime.OpenCodeSourceManaged,
			Package:               managedruntime.OpenCodeV2Package,
			SelectedVersion:       "2.0.19",
			AppliedDefaultVersion: defaultVersion,
			Revision:              3,
		},
	}
	controller := newTestController(map[string]agents.Agent{openCode.ID(): openCode})
	controller.SetManagedRuntimeSelectionStore(store)
	controller.SetRuntimeUpdater(&fakeRuntimeUpdater{
		current:      hostutility.AgentCapabilities{AgentVersion: "2.0.19"},
		currentFound: true,
	})

	item := controller.buildRuntimeUpdateDTO(context.Background(), openCode, true)
	if item == nil {
		t.Fatal("runtime metadata missing")
	}
	if item.Package != managedruntime.OpenCodeV2Package || item.DefaultVersion != defaultVersion ||
		item.ActiveVersion != "2.0.19" || item.EffectiveVersion != "2.0.19" {
		t.Fatalf("OpenCode runtime metadata = %+v, want selected v2 package and version", item)
	}
}

func TestAvailableACPInferenceAgentIsDynamicBeforeProbeSnapshot(t *testing.T) {
	ag := agents.NewMockAgent()
	ag.SetEnabled(true)
	ctrl := newTestController(map[string]agents.Agent{ag.ID(): ag})

	item := ctrl.buildAvailableAgentDTO(
		context.Background(),
		ag,
		discovery.Availability{Name: ag.ID(), Available: true},
		time.Now(),
	)

	if !item.ModelConfig.SupportsDynamicModels {
		t.Fatal("supports_dynamic_models = false, want true before the probe snapshot is cached")
	}
	if item.ModelConfig.Status != "not_configured" {
		t.Fatalf("status = %q, want not_configured without a host utility", item.ModelConfig.Status)
	}
}

func TestConfigOptionDTOsPreserveDescriptions(t *testing.T) {
	dtos := configOptionDTOs([]hostutility.ConfigOption{{
		Type:         "select",
		ID:           "reasoning_effort",
		Name:         "Reasoning effort",
		Description:  "Controls reasoning depth.",
		CurrentValue: "high",
		Options: []hostutility.ConfigOptionChoice{{
			Value:       "high",
			Name:        "High",
			Description: "More thorough reasoning.",
		}},
	}})

	raw, err := json.Marshal(dtos)
	if err != nil {
		t.Fatalf("marshal config option DTOs: %v", err)
	}
	var payload []map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal config option DTOs: %v", err)
	}
	if got := payload[0]["description"]; got != "Controls reasoning depth." {
		t.Errorf("option description = %#v, want provider description", got)
	}
	values := payload[0]["options"].([]any)
	if got := values[0].(map[string]any)["description"]; got != "More thorough reasoning." {
		t.Errorf("value description = %#v, want provider description", got)
	}
}

// TestResolveDefaultModel_MockAgentSeedsAdvertisedModel pins the mock agent's
// seeded default profile model to one the mock agent actually advertises
// (mock-fast). The no-silent-model-fallback policy fails session start
// explicitly when the profile model is absent from the advertised list, so a
// sentinel like "mock-default" would break every default-profile session in
// the E2E environment.
func TestResolveDefaultModel_MockAgentSeedsAdvertisedModel(t *testing.T) {
	model, isPassthroughOnly, err := resolveDefaultModel(agents.NewMockAgent(), "")
	if err != nil {
		t.Fatalf("resolveDefaultModel: %v", err)
	}
	if isPassthroughOnly {
		t.Fatal("mock agent must not be seeded as passthrough-only")
	}
	if model != "mock-fast" {
		t.Fatalf("mock default profile model = %q, want %q (an advertised model)", model, "mock-fast")
	}
}

type catalogProbe struct {
	testAgent
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int32
}

func (a *catalogProbe) IsInstalled(ctx context.Context) (*agents.DiscoveryResult, error) {
	if a.calls.Add(1) == 1 {
		close(a.entered)
	}
	select {
	case <-a.release:
		return &agents.DiscoveryResult{Available: true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestCatalogSweepLifetime(t *testing.T) {
	t.Setenv("KANDEV_E2E_MOCK", "false")
	probe := &catalogProbe{testAgent: testAgent{id: "catalog", name: "catalog", enabled: true}, entered: make(chan struct{}), release: make(chan struct{})}
	ctrl := newTestController(map[string]agents.Agent{probe.ID(): probe})
	var err error
	ctrl.discovery, err = discovery.LoadRegistry(t.Context(), ctrl.agentRegistry, ctrl.logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	leader, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { _, err := ctrl.ListDiscovery(leader); done <- err }()
	select {
	case <-probe.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stop()
	if err := <-done; err != context.Canceled {
		t.Fatalf("leader: %v", err)
	}
	close(probe.release)
	list, err := ctrl.ListAvailableAgents(ctx)
	if err != nil || len(list.Agents) != 1 || !list.Agents[0].Available || probe.calls.Load() != 1 {
		t.Fatalf("catalog: %v err %v calls %d", list, err, probe.calls.Load())
	}
}

type failingProbe struct{ testAgent }

func (*failingProbe) IsInstalled(context.Context) (*agents.DiscoveryResult, error) {
	return nil, errors.New("probe failed")
}

func TestInitialProfilesSurviveFailedDiscovery(t *testing.T) {
	t.Setenv("KANDEV_E2E_MOCK", "false")
	broken := &failingProbe{testAgent{id: "broken", name: "broken", enabled: true}}
	ctrl := newTestController(map[string]agents.Agent{broken.ID(): broken})
	var err error
	ctrl.discovery, err = discovery.LoadRegistry(t.Context(), ctrl.agentRegistry, ctrl.logger)
	require.NoError(t, err)

	_, err = ctrl.ListDiscovery(t.Context())
	require.ErrorIs(t, err, discovery.ErrDiscoveryFailed)
	require.NoError(t, ctrl.EnsureInitialAgentProfiles(t.Context()), "startup must not fail")
	_, err = ctrl.ListAvailableAgents(t.Context())
	require.NoError(t, err, "the catalog lists agents as unavailable")
}
