package registry

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/zap"
)

// Provide creates and loads the agent registry.
//
// KANDEV_MOCK_AGENT controls mock-agent availability:
//   - "only"  → E2E mode: register virtual families and the mock agent,
//     skip all other inference agents
//   - "true"  → Dev mode: load all agents AND enable mock agent
//   - unset   → Production: load all agents, mock agent disabled
//
// KANDEV_MOCK_PROVIDERS is a comma-separated list of canonical routing
// provider IDs registered as additional MockAgent instances. This
// unblocks coverage of the office provider-routing feature: routing
// config validation requires real-looking provider IDs to be present
// in the registry, while every launch still routes through the mock
// binary. Entries not in RoutableProviderIDs are skipped with a
// warning. It is honoured only when explicitly set, in both dev and
// E2E modes, and is never honoured in production.
//
// For the routing UI without real CLIs installed, set
// `KANDEV_MOCK_PROVIDERS=claude-acp,codex-acp,opencode-acp` when
// launching `make dev`.
func Provide(log *logger.Logger, codexAppServerEnabled ...bool) (*Registry, func() error, error) {
	reg := NewRegistry(log)
	nativeEnabled := len(codexAppServerEnabled) > 0 && codexAppServerEnabled[0]

	mockMode := os.Getenv("KANDEV_MOCK_AGENT")
	mockProviders := os.Getenv("KANDEV_MOCK_PROVIDERS")
	if mockMode == "only" {
		// E2E mode keeps inference isolated to the mock provider, but virtual
		// families and disabled optional-agent descriptors remain available for
		// settings and historical profile retention. They cannot dispatch work.
		_ = reg.Register(agents.NewDynamicAgent())
		_ = reg.Register(agents.NewMockAgent())
		_ = reg.Register(agents.NewCodexAppServer(false))
		if strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") &&
			strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_COPILOT"), "true") {
			// Browser coverage needs a disposable Copilot settings identity.
			// Use the mock ACP peer so capability probes and accidental task
			// launches never require a native Copilot install or authentication.
			copilot := agents.NewMockAgentWithID(agents.CopilotACPAgentID, "Copilot", "Copilot")
			// Keep the disposable identity out of the default-profile seed,
			// which selects the first launchable profile by display order.
			copilot.SetDisplayOrder(1000)
			if err := reg.Register(copilot); err != nil {
				return nil, nil, err
			}
			configureMockAgent(reg, agents.CopilotACPAgentID, log)
		}
		if err := registerAntigravityMockAgent(reg, log); err != nil {
			return nil, nil, err
		}
		if err := registerOMPMockAgent(reg, log); err != nil {
			return nil, nil, err
		}
		if strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") &&
			strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_DEVIN"), "true") {
			// Browser coverage needs a disposable Devin settings identity. The
			// mock ACP peer supplies deterministic modes and capability
			// snapshots without a native install or account.
			devin := agents.NewMockAgentWithID(agents.DevinACPAgentID, "Devin", "Devin")
			// Keep the disposable identity out of the default-profile seed.
			devin.SetDisplayOrder(1001)
			if err := reg.Register(devin); err != nil {
				return nil, nil, err
			}
			configureMockAgent(reg, agents.DevinACPAgentID, log)
		}
		if strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") && strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_PI"), "true") {
			pi := agents.NewMockAgentWithID("pi-acp", "Pi", "Pi")
			pi.SetDisplayOrder(1002)
			if err := reg.Register(pi); err != nil {
				return nil, nil, err
			}
			configureMockAgent(reg, "pi-acp", log)
		}
		configureMockAgent(reg, "mock-agent", log)
		if strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") &&
			strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_AUGGIE"), "true") {
			// Explicit recovery E2E needs Auggie's provider identity and native ACP
			// resume capability, while still using the deterministic mock ACP peer.
			_ = reg.Register(agents.NewMockAgentWithID("auggie", "Auggie", "Auggie"))
			configureMockAgent(reg, "auggie", log)
		}
		registerExtraMockProviders(reg, log, mockProviders)
		validateMockProviders(reg, mockProviders, log)
	} else {
		reg.LoadDefaults(nativeEnabled)
		if mockMode == "true" {
			// Dev mode: enable the base mock agent alongside the real
			// agents. KANDEV_MOCK_PROVIDERS is opt-in — when set, the
			// listed canonicals are replaced with MockAgent aliases so
			// the routing UI is exercisable without the real CLIs.
			configureMockAgent(reg, "mock-agent", log)
			registerExtraMockProviders(reg, log, mockProviders)
			validateMockProviders(reg, mockProviders, log)
		}
		registerRealProvidersProber(reg, log)
	}
	reg.MarkLoaded()

	return reg, func() error { return nil }, nil
}

func registerAntigravityMockAgent(reg *Registry, log *logger.Logger) error {
	if !strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") ||
		!strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_ANTIGRAVITY"), "true") {
		return nil
	}
	// Browser coverage needs Antigravity's curated profile settings without a native install.
	agent := agents.NewMockAgentWithID(agents.AntigravityACPAgentID, "Antigravity ACP Agent", "Antigravity")
	agent.SetDisplayOrder(1003)
	if err := reg.Register(agent); err != nil {
		return err
	}
	configureMockAgent(reg, agents.AntigravityACPAgentID, log)
	return nil
}

func registerOMPMockAgent(reg *Registry, log *logger.Logger) error {
	if !strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true") ||
		!strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK_OMP"), "true") {
		return nil
	}
	// Browser coverage needs the OMP identity that selects its background job
	// tracking, without a native install or provider key.
	const id = "omp-acp"
	agent := agents.NewMockAgentWithID(id, "Oh My Pi ACP Agent", "omp")
	// Keep the disposable identity out of the default-profile seed.
	agent.SetDisplayOrder(1004)
	if err := reg.Register(agent); err != nil {
		return err
	}
	configureMockAgent(reg, id, log)
	return nil
}

// validateMockProviders logs an error if any provider listed in the raw
// comma-separated string is missing from the registry after
// registerExtraMockProviders. A missing provider means the routing
// catalogue will reject every non-empty provider_order, causing 400s
// in the office-routing-* E2E specs. Failing loudly here surfaces the
// root cause instead of leaving it to cascade into opaque HTTP errors.
func validateMockProviders(reg *Registry, raw string, log *logger.Logger) {
	if raw == "" {
		return
	}
	for _, entry := range strings.Split(raw, ",") {
		id := strings.TrimSpace(entry)
		if id == "" || !IsRoutableProviderID(id) {
			continue
		}
		if !reg.Exists(id) {
			log.Error("KANDEV_MOCK_PROVIDERS: provider missing from registry after registration — routing catalogue will be empty",
				zap.String("id", id))
		}
	}
}

// registerRealProvidersProber wires the shared ACP probe to each
// routable real provider. The probe spawns the agent's CLI via
// BuildCommand, performs a JSON-RPC initialize, and tears down — no
// session ever starts. Called once at boot in non-mock mode so the
// HTTP /routing/retry endpoint can flip a degraded provider back to
// healthy without waiting for the next real launch.
func registerRealProvidersProber(reg *Registry, log *logger.Logger) {
	resolver := func(ctx context.Context, providerID string) ([]string, map[string]string, bool) {
		return reg.resolveProviderCommand(ctx, providerID)
	}
	probe := routingerr.NewACPProbe(resolver, log)
	probe.Admit = func() (func(), error) { return reg.executionPolicy.Admit("local") }
	for _, id := range RoutableProviderIDs {
		// Skip ids that are not actually loaded (e.g. an agent type
		// that was removed from LoadDefaults but still appears in the
		// routable list). The probe is harmless to register against a
		// missing agent — but registering only loaded ones keeps the
		// boot log noise minimal.
		if !reg.Exists(id) {
			continue
		}
		routingerr.RegisterProber(id, probe)
	}
}

// resolveProviderCommand builds the host command used by a recovery probe.
// Managed agents must use the same persisted selection as ordinary host
// launches. A selection read failure therefore returns no command instead of
// silently probing the unversioned package.
func (r *Registry) resolveProviderCommand(
	ctx context.Context,
	providerID string,
) ([]string, map[string]string, bool) {
	ag, ok := r.Get(providerID)
	if !ok || !ag.Enabled() {
		return nil, nil, false
	}
	managedRuntimeVersion, ok := r.resolveManagedProviderVersion(ctx, providerID, ag)
	if !ok {
		return nil, nil, false
	}
	opts := agents.CommandOptions{
		Runtime:               agentruntime.RuntimeStandalone,
		ManagedRuntimeVersion: managedRuntimeVersion,
	}
	if openCode, isOpenCode := ag.(*agents.OpenCodeACP); isOpenCode {
		selection, err := openCode.ResolveSelectedRuntime(ctx)
		if err != nil {
			return nil, nil, false
		}
		opts.ManagedRuntimeFamily = selection.Family
		opts.ManagedRuntimeSource = selection.Source
		opts.ManagedRuntimeVersion = selection.Version
		if selection.Source == managedruntime.OpenCodeSourceNative && selection.Spec.NativeBinaryOnPath() {
			native, found, err := agents.DetectOpenCodeNativeRuntime(ctx)
			if err != nil || !found {
				return nil, nil, false
			}
			opts.PreferNativeBinary = true
			opts.NativeRuntimeVersion = native.Version
			opts.NativeRuntimeVersionEvidence = native.Version
		}
	}
	cmd := ag.BuildCommand(opts)
	if cmd.IsEmpty() {
		return nil, nil, false
	}
	var env map[string]string
	if rt := ag.Runtime(); rt != nil && len(rt.Env) > 0 {
		env = make(map[string]string, len(rt.Env))
		for k, v := range rt.Env {
			env[k] = v
		}
	}
	return cmd.Args(), env, true
}

func (r *Registry) resolveManagedProviderVersion(
	ctx context.Context,
	providerID string,
	ag agents.Agent,
) (string, bool) {
	managed, ok := ag.(agents.ManagedNPMRuntimeAgent)
	if !ok {
		return "", true
	}
	if openCode, ok := ag.(*agents.OpenCodeACP); ok {
		selection, err := openCode.ResolveSelectedRuntime(ctx)
		if err != nil {
			return "", false
		}
		return selection.Version, true
	}
	selectionStore := r.managedRuntimeSelectionReader()
	if selectionStore == nil {
		return "", false
	}
	spec := managed.ManagedNPMRuntime()
	selection, found, err := selectionStore.Get(ctx, providerID, spec.Package)
	if err != nil {
		return "", false
	}
	if !found || selection.Package != spec.Package {
		return spec.DefaultVersion, true
	}
	if selection.Version == "" {
		return spec.DefaultVersion, true
	}
	return selection.Version, true
}

// registerExtraMockProviders parses the supplied comma-separated list
// of provider IDs and registers each accepted entry as a MockAgent
// alias under that canonical provider ID.
//
// In KANDEV_MOCK_AGENT=only (E2E) mode the canonicals are not loaded by
// LoadDefaults so each entry is a fresh registration. In
// KANDEV_MOCK_AGENT=true (dev) mode the real agents were just loaded —
// we Replace the entry with a MockAgent so the routing UI exercises
// the mock binary instead of requiring the real CLI to be installed
// on the developer's machine.
func registerExtraMockProviders(reg *Registry, log *logger.Logger, raw string) {
	if raw == "" {
		return
	}
	for _, entry := range strings.Split(raw, ",") {
		id := strings.TrimSpace(entry)
		if id == "" {
			continue
		}
		if !IsRoutableProviderID(id) {
			log.Warn("KANDEV_MOCK_PROVIDERS: skipping unknown provider id",
				zap.String("id", id),
				zap.Strings("allowed", RoutableProviderIDs))
			continue
		}
		displayName := mockDisplayNameFor(id)
		ag := agents.NewMockAgentWithID(id, displayName, displayName)
		if err := reg.Replace(ag); err != nil {
			log.Warn("KANDEV_MOCK_PROVIDERS: register failed",
				zap.String("id", id), zap.Error(err))
			continue
		}
		configureMockAgent(reg, id, log)
		// Register an E2E-only prober so /routing/retry can mark the
		// provider healthy without depending on a follow-up launch.
		// The prober consults the live injection map: if KANDEV_PROVIDER_
		// FAILURES still names this provider, the probe fails with that
		// code; otherwise it succeeds (provider flips healthy).
		routingerr.RegisterProber(id, &mockProvProber{providerID: id})
	}
}

// mockProvProber is the E2E-only ProviderProber wired in
// registerExtraMockProviders. It mirrors how a real prober for
// claude-acp/codex-acp would behave: a cheap availability check that
// returns the injected error when the test has armed one, and nil
// when the injection has been cleared.
type mockProvProber struct{ providerID string }

func (p *mockProvProber) Probe(_ context.Context, _ routingerr.ProbeInput) *routingerr.Error {
	if _, ok := routingerr.InjectedCode(p.providerID); ok {
		return routingerr.Classify(routingerr.Input{
			Phase:      routingerr.PhaseProcessStart,
			ProviderID: p.providerID,
		})
	}
	return nil
}

// mockDisplayNameFor returns a friendly display name for a routable
// provider id (e.g. "Mock Claude" for "claude-acp"). Falls back to the
// id itself when the prefix is unknown.
func mockDisplayNameFor(id string) string {
	switch id {
	case "claude-acp":
		return "Mock Claude"
	case "codex-acp":
		return "Mock Codex"
	case "opencode-acp":
		return "Mock OpenCode"
	case "copilot-acp":
		return "Mock Copilot"
	case "amp-acp":
		return "Mock Amp"
	default:
		return "Mock " + id
	}
}

// configureMockAgent enables and configures the mock agent binary path and capabilities.
// KANDEV_MOCK_AGENT_MCP=false disables MCP support (defaults to enabled).
func configureMockAgent(reg *Registry, id string, log *logger.Logger) {
	ag, ok := reg.Get(id)
	if !ok {
		return
	}
	mock, ok := ag.(*agents.MockAgent)
	if !ok {
		return
	}
	mock.SetEnabled(true)
	if os.Getenv("KANDEV_MOCK_AGENT_MCP") == "false" {
		mock.SetSupportsMCP(false)
	}
	// Resolve binary path: same directory as the running executable.
	// On Windows the binary is mock-agent.exe — exec.Command on Windows
	// only auto-appends .exe for PATH lookups, not absolute paths, so
	// the basename must include the extension here.
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	binaryName := "mock-agent"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binaryPath := filepath.Join(filepath.Dir(exePath), binaryName)
	mock.SetBinaryPath(binaryPath)
	log.Info("mock agent enabled",
		zap.String("id", id),
		zap.String("cmd", binaryPath),
		zap.Bool("supports_mcp", mock.SupportsMCPEnabled()))
}
