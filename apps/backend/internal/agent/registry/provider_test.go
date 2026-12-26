package registry

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
)

type recordingManagedProviderAgent struct {
	agents.Agent
	selection agents.ManagedNPMRuntimeSpec
	opts      agents.CommandOptions
}

func (a *recordingManagedProviderAgent) BuildCommand(opts agents.CommandOptions) agents.Command {
	a.opts = opts
	return a.selection.ACPCommand(opts.ManagedRuntimeVersion)
}

func (a *recordingManagedProviderAgent) ManagedNPMRuntime() agents.ManagedNPMRuntimeSpec {
	return a.selection
}

type providerSelectionReader struct {
	selection managedruntime.Selection
	found     bool
	err       error
}

type providerOpenCodeSelectionStore struct {
	selection managedruntime.OpenCodeSelection
	err       error
}

func (s providerOpenCodeSelectionStore) Get(context.Context, string, string) (managedruntime.Selection, bool, error) {
	return managedruntime.Selection{}, false, nil
}

func (s providerOpenCodeSelectionStore) Save(context.Context, string, string, string) error {
	return nil
}
func (s providerOpenCodeSelectionStore) Delete(context.Context, string, string) error { return nil }

func (s providerOpenCodeSelectionStore) GetOpenCodeSelection(context.Context) (managedruntime.OpenCodeSelection, bool, error) {
	return s.selection, s.err == nil, s.err
}

func (s providerSelectionReader) Get(
	context.Context,
	string,
	string,
) (managedruntime.Selection, bool, error) {
	return s.selection, s.found, s.err
}

func TestProvide_MockAgentModes(t *testing.T) {
	tests := []struct {
		name              string
		envValue          string
		wantMockEnabled   bool
		wantOnlyMock      bool // only mock inference agent registered (virtual families remain)
		wantDefaultsCount int  // minimum expected agent count (0 = don't check)
	}{
		{
			name:              "unset: all defaults loaded, mock disabled",
			envValue:          "",
			wantMockEnabled:   false,
			wantOnlyMock:      false,
			wantDefaultsCount: 2, // at least auggie + mock-agent
		},
		{
			name:            "true: all defaults loaded, mock enabled",
			envValue:        "true",
			wantMockEnabled: true,
			wantOnlyMock:    false,
		},
		{
			name:            "only: mock-agent enabled, optional native descriptor disabled",
			envValue:        "only",
			wantMockEnabled: true,
			wantOnlyMock:    true,
		},
		{
			name:              "arbitrary value: treated as unset",
			envValue:          "false",
			wantMockEnabled:   false,
			wantOnlyMock:      false,
			wantDefaultsCount: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("KANDEV_MOCK_AGENT", tt.envValue)

			log := newTestLogger()
			reg, cleanup, err := Provide(log)
			if err != nil {
				t.Fatalf("Provide() error: %v", err)
			}
			defer cleanup() //nolint:errcheck
			if !reg.IsLoaded() {
				t.Fatal("Provide should return a loaded registry")
			}

			// Check mock-agent presence and enabled state
			mock, hasMock := reg.Get("mock-agent")
			if !hasMock {
				t.Fatal("mock-agent should always be registered")
			}
			if mock.Enabled() != tt.wantMockEnabled {
				t.Errorf("mock-agent Enabled() = %v, want %v", mock.Enabled(), tt.wantMockEnabled)
			}

			// Check agent count
			all := reg.List()
			if tt.wantOnlyMock {
				if len(all) != 3 {
					t.Errorf("only mode: expected mock agent, virtual family, and disabled native descriptor, got %d", len(all))
				}
			}
			if native, exists := reg.Get("codex-app-server"); !exists || native.Enabled() {
				t.Error("native Codex descriptor should remain registered but disabled by default")
			}
			if !reg.Exists(agents.DynamicAgentID) {
				t.Error("dynamic virtual family should always be registered")
			}
			if tt.wantDefaultsCount > 0 && len(all) < tt.wantDefaultsCount {
				t.Errorf("expected at least %d agents, got %d", tt.wantDefaultsCount, len(all))
			}

			// In non-only mode, verify other default agents exist
			if !tt.wantOnlyMock {
				if !reg.Exists("auggie") {
					t.Error("expected default agent 'auggie' to be loaded")
				}
			}
		})
	}
}

func TestProvide_MockOnlyKeepsNativeCodexDisabled(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")

	reg, cleanup, err := Provide(newTestLogger(), true)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	native, exists := reg.Get("codex-app-server")
	if !exists {
		t.Fatal("native Codex descriptor should remain registered")
	}
	if native.Enabled() {
		t.Fatal("native Codex must stay disabled while mock-only mode isolates inference")
	}
}

func TestResolveProviderCommandUsesActiveManagedRuntimeVersion(t *testing.T) {
	log := newTestLogger()
	reg := NewRegistry(log)
	agent := &recordingManagedProviderAgent{
		Agent:     agents.NewOpenCodeACP(),
		selection: agents.NewOpenCodeACP().ManagedNPMRuntime(),
	}
	if err := reg.Register(agent); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg.SetManagedRuntimeSelectionStore(providerSelectionReader{
		selection: managedruntime.Selection{Package: "opencode-ai", Version: "1.18.5"},
		found:     true,
	})

	args, _, ok := reg.resolveProviderCommand(context.Background(), agent.ID())
	if !ok {
		t.Fatal("resolveProviderCommand returned !ok")
	}
	if len(args) < 6 || args[3] != "--prefix" || args[4] != managedruntime.NPMProjectPrefix {
		t.Fatalf("command args = %#v, want managed npm project prefix", args)
	}
	if got := args[5]; got != "opencode-ai@1.18.5" {
		t.Fatalf("package arg = %q, want exact active version", got)
	}
	if agent.opts.Runtime != agentruntime.RuntimeStandalone {
		t.Fatalf("runtime = %q, want standalone", agent.opts.Runtime)
	}
}

func TestResolveProviderCommandFailsClosedOnSelectionReadError(t *testing.T) {
	log := newTestLogger()
	reg := NewRegistry(log)
	agent := &recordingManagedProviderAgent{
		Agent:     agents.NewOpenCodeACP(),
		selection: agents.NewOpenCodeACP().ManagedNPMRuntime(),
	}
	if err := reg.Register(agent); err != nil {
		t.Fatalf("Register: %v", err)
	}
	wantErr := errors.New("selection unavailable")
	reg.SetManagedRuntimeSelectionStore(providerSelectionReader{err: wantErr})

	args, _, ok := reg.resolveProviderCommand(context.Background(), agent.ID())
	if ok || args != nil {
		t.Fatalf("resolveProviderCommand = (%v, ..., %v), want fail closed", args, ok)
	}
}

func TestResolveProviderCommandUsesSelectedOpenCodeFamily(t *testing.T) {
	reg := NewRegistry(newTestLogger())
	openCode := agents.NewOpenCodeACP()
	if err := reg.Register(openCode); err != nil {
		t.Fatalf("Register: %v", err)
	}
	reg.SetManagedRuntimeSelectionStore(providerOpenCodeSelectionStore{selection: managedruntime.OpenCodeSelection{
		SchemaVersion: 1, Family: managedruntime.OpenCodeFamilyV2, Source: managedruntime.OpenCodeSourceManaged,
		Package: "@opencode/cli", SelectedVersion: "2.0.18", AppliedDefaultVersion: "2.0.18", Revision: 1,
	}})

	args, _, ok := reg.resolveProviderCommand(context.Background(), openCode.ID())
	if !ok {
		t.Fatal("resolveProviderCommand returned !ok")
	}
	want := []string{"npx", "--yes", "--prefer-offline", "--prefix", managedruntime.NPMProjectPrefix,
		"@opencode/cli@2.0.18", "acp", "--print-logs"}
	if len(args) != len(want) {
		t.Fatalf("command args = %#v, want %#v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("command args = %#v, want %#v", args, want)
		}
	}
}

// TestProvide_MockProviders_RegistersExtraAliases ensures that when
// KANDEV_MOCK_AGENT=only and KANDEV_MOCK_PROVIDERS lists canonical
// routing provider IDs, each accepted ID is registered as an extra
// MockAgent instance so routing config validation accepts them.
func TestProvide_MockProviders_RegistersExtraAliases(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_MOCK_PROVIDERS", "claude-acp,codex-acp")

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	for _, id := range []string{"mock-agent", "claude-acp", "codex-acp"} {
		ag, ok := reg.Get(id)
		if !ok {
			t.Fatalf("expected agent %q to be registered", id)
		}
		if _, isMock := ag.(*agents.MockAgent); !isMock {
			t.Errorf("agent %q should be *agents.MockAgent, got %T", id, ag)
		}
		if !ag.Enabled() {
			t.Errorf("agent %q should be enabled", id)
		}
	}

	// opencode-acp not in the env var, must not be registered.
	if reg.Exists("opencode-acp") {
		t.Error("opencode-acp should NOT be registered when not in KANDEV_MOCK_PROVIDERS")
	}
}

func TestProvide_E2EMockAuggieIsExplicitlyOptIn(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_E2E_MOCK", "true")
	t.Setenv("KANDEV_E2E_MOCK_AUGGIE", "true")

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	provider, ok := reg.Get("auggie")
	if !ok {
		t.Fatal("expected explicit E2E Auggie mock alias")
	}
	if _, isMock := provider.(*agents.MockAgent); !isMock {
		t.Fatalf("auggie provider = %T, want *agents.MockAgent", provider)
	}
	if !provider.Enabled() {
		t.Fatal("explicit E2E Auggie mock alias must be enabled")
	}
}

// TestProvide_MockProviders_SkipsUnknownIDs verifies that entries in
// KANDEV_MOCK_PROVIDERS not present in RoutableProviderIDs are skipped
// with a warning (not registered).
func TestProvide_MockProviders_SkipsUnknownIDs(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_MOCK_PROVIDERS", "claude-acp,bogus-provider, ,not-real")

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	if !reg.Exists("claude-acp") {
		t.Error("claude-acp should be registered")
	}
	if reg.Exists("bogus-provider") {
		t.Error("bogus-provider should NOT be registered")
	}
	if reg.Exists("not-real") {
		t.Error("not-real should NOT be registered")
	}
}

// TestProvide_MockProviders_DevModeExplicitOverridesReal pins the
// updated dev-mode behavior: when KANDEV_MOCK_AGENT=true and the user
// explicitly sets KANDEV_MOCK_PROVIDERS, the named real-provider agents
// are replaced with MockAgent aliases so the routing UI runs against
// the mock binary instead of requiring the real CLI to be installed.
func TestProvide_MockProviders_DevModeExplicitOverridesReal(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "true")
	t.Setenv("KANDEV_MOCK_PROVIDERS", "claude-acp,codex-acp")

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	for _, id := range []string{"claude-acp", "codex-acp"} {
		ag, ok := reg.Get(id)
		if !ok {
			t.Fatalf("expected agent %q to be registered in dev mode", id)
		}
		if _, isMock := ag.(*agents.MockAgent); !isMock {
			t.Errorf("agent %q should be the MockAgent alias in dev mode, got %T", id, ag)
		}
	}
	// opencode-acp was not in the explicit env var; the real agent
	// loaded by LoadDefaults must still be present.
	if oc, ok := reg.Get("opencode-acp"); ok {
		if _, isMock := oc.(*agents.MockAgent); isMock {
			t.Error("opencode-acp should remain the real agent when not listed in KANDEV_MOCK_PROVIDERS")
		}
	}
}

// TestProvide_MockProviders_VisibleThroughRoutingCatalogue confirms that
// providers registered via KANDEV_MOCK_PROVIDERS are visible through
// reg.Exists() — the path used by routing.KnownProviders to build the
// routing catalogue. When any requested provider is missing from
// reg.Exists, KnownProviders returns an empty slice and every
// non-empty provider_order is rejected with "max 0 allowed".
func TestProvide_MockProviders_VisibleThroughRoutingCatalogue(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_MOCK_PROVIDERS", "claude-acp,codex-acp,opencode-acp")

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	// Simulate what routing.KnownProviders does: iterate RoutableProviderIDs
	// and check reg.Exists(id). All three requested providers must be visible.
	for _, id := range []string{"claude-acp", "codex-acp", "opencode-acp"} {
		if !reg.Exists(id) {
			t.Errorf("provider %q is registered via KANDEV_MOCK_PROVIDERS but reg.Exists returns false; "+
				"routing.KnownProviders would exclude it and reject any provider_order containing it", id)
		}
	}

	// Providers NOT in KANDEV_MOCK_PROVIDERS must not be in the registry
	// (no silently-materialised extras that could pollute agent counts).
	for _, id := range []string{"copilot-acp", "amp-acp"} {
		if reg.Exists(id) {
			t.Errorf("provider %q was NOT requested in KANDEV_MOCK_PROVIDERS but is in the registry", id)
		}
	}
}

// TestProvide_DevModeDoesNotMockCanonicalsByDefault pins the dev-mode
// default: when KANDEV_MOCK_AGENT=true and KANDEV_MOCK_PROVIDERS is
// unset, the real canonical agents remain — devs see Claude/Codex/
// OpenCode, not Mock aliases. Routing-UI testing is opt-in via an
// explicit KANDEV_MOCK_PROVIDERS value.
func TestProvide_DevModeDoesNotMockCanonicalsByDefault(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "true")
	// Intentionally clear KANDEV_MOCK_PROVIDERS — neither unset nor set
	// should trigger the mock aliasing.
	if _, ok := os.LookupEnv("KANDEV_MOCK_PROVIDERS"); ok {
		if err := os.Unsetenv("KANDEV_MOCK_PROVIDERS"); err != nil {
			t.Fatalf("unset env: %v", err)
		}
	}

	log := newTestLogger()
	reg, cleanup, err := Provide(log)
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	if mock, ok := reg.Get("mock-agent"); !ok || !mock.Enabled() {
		t.Fatal("mock-agent must remain enabled in dev mode")
	}

	for _, id := range []string{"claude-acp", "codex-acp", "opencode-acp"} {
		ag, ok := reg.Get(id)
		if !ok {
			t.Fatalf("expected canonical %q registered (real agent) in dev mode", id)
		}
		if _, isMock := ag.(*agents.MockAgent); isMock {
			t.Errorf("canonical %q should remain the real agent when KANDEV_MOCK_PROVIDERS is unset, got MockAgent", id)
		}
	}
}

func TestProvide_E2ECopilotIdentitySortsAfterDefaultAgent(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_E2E_MOCK", "true")
	t.Setenv("KANDEV_E2E_MOCK_COPILOT", "true")

	reg, cleanup, err := Provide(newTestLogger())
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	copilot, ok := reg.Get(agents.CopilotACPAgentID)
	if !ok {
		t.Fatal("expected the disposable Copilot identity")
	}
	if _, ok := copilot.(*agents.MockAgent); !ok {
		t.Fatalf("Copilot E2E identity = %T, want the mock ACP peer", copilot)
	}
	mock, ok := reg.Get("mock-agent")
	if !ok {
		t.Fatal("mock-agent missing")
	}
	if copilot.DisplayOrder() <= mock.DisplayOrder() {
		t.Fatalf("Copilot display order %d must sort after mock-agent %d so the E2E seed keeps the default profile",
			copilot.DisplayOrder(), mock.DisplayOrder())
	}
}

func TestProvide_E2ECopilotIdentityRequiresBothFlags(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_E2E_MOCK", "true")
	t.Setenv("KANDEV_E2E_MOCK_COPILOT", "")

	reg, cleanup, err := Provide(newTestLogger())
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck
	if _, ok := reg.Get(agents.CopilotACPAgentID); ok {
		t.Fatal("Copilot identity must require the explicit E2E flag")
	}
}

func TestProvide_E2EOMPIdentity(t *testing.T) {
	for name, test := range map[string]struct {
		mockAgent, e2eMock, ompMock string
		wantMock                    bool
	}{
		"both E2E flags":       {mockAgent: "only", e2eMock: "true", ompMock: "true", wantMock: true},
		"without the OMP flag": {mockAgent: "only", e2eMock: "true"},
		"without the E2E flag": {mockAgent: "only", ompMock: "true"},
		"development profile":  {mockAgent: "true", e2eMock: "true", ompMock: "true"},
		"production registry":  {e2eMock: "true", ompMock: "true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("KANDEV_MOCK_AGENT", test.mockAgent)
			t.Setenv("KANDEV_E2E_MOCK", test.e2eMock)
			t.Setenv("KANDEV_E2E_MOCK_OMP", test.ompMock)

			reg, cleanup, err := Provide(newTestLogger())
			if err != nil {
				t.Fatalf("Provide() error: %v", err)
			}
			defer cleanup() //nolint:errcheck

			omp, registered := reg.Get("omp-acp")
			_, isMock := omp.(*agents.MockAgent)
			if isMock != test.wantMock {
				t.Fatalf("omp-acp = %T (registered %v), want mock %v", omp, registered, test.wantMock)
			}
			if test.mockAgent != "only" {
				if _, isReal := omp.(*agents.OmpACP); !isReal || !omp.Enabled() {
					t.Fatalf("omp-acp = %T (registered %v), want the enabled real agent", omp, registered)
				}
				command := omp.BuildCommand(agents.CommandOptions{}).Args()
				if !slices.Equal(command, []string{"omp", "acp"}) {
					t.Fatalf("omp-acp command = %v, want [omp acp]", command)
				}
				return
			}
			if !test.wantMock {
				if registered {
					t.Fatalf("omp-acp = %T, want no OMP agent in mock-only mode", omp)
				}
				return
			}
			mock, ok := reg.Get("mock-agent")
			if !ok {
				t.Fatal("mock-agent missing")
			}
			if !omp.Enabled() || omp.DisplayOrder() <= mock.DisplayOrder() {
				t.Fatalf("OMP identity enabled=%v order=%d, want enabled and after mock-agent %d",
					omp.Enabled(), omp.DisplayOrder(), mock.DisplayOrder())
			}
		})
	}
}

func TestProvide_E2EDevinIdentitySortsAfterDefaultAgent(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_E2E_MOCK", "true")
	t.Setenv("KANDEV_E2E_MOCK_DEVIN", "true")

	reg, cleanup, err := Provide(newTestLogger())
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck

	devin, ok := reg.Get(agents.DevinACPAgentID)
	if !ok {
		t.Fatal("expected the disposable Devin identity")
	}
	if _, ok := devin.(*agents.MockAgent); !ok {
		t.Fatalf("Devin E2E identity = %T, want the mock ACP peer", devin)
	}
	mock, ok := reg.Get("mock-agent")
	if !ok {
		t.Fatal("mock-agent missing")
	}
	if devin.DisplayOrder() <= mock.DisplayOrder() {
		t.Fatalf("Devin display order %d must sort after mock-agent %d so the E2E seed keeps the default profile",
			devin.DisplayOrder(), mock.DisplayOrder())
	}
}

func TestProvide_E2EDevinIdentityRequiresBothFlags(t *testing.T) {
	t.Setenv("KANDEV_MOCK_AGENT", "only")
	t.Setenv("KANDEV_E2E_MOCK", "true")
	t.Setenv("KANDEV_E2E_MOCK_DEVIN", "")

	reg, cleanup, err := Provide(newTestLogger())
	if err != nil {
		t.Fatalf("Provide() error: %v", err)
	}
	defer cleanup() //nolint:errcheck
	if _, ok := reg.Get(agents.DevinACPAgentID); ok {
		t.Fatal("Devin identity must require the explicit E2E flag")
	}
}
