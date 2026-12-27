package hostutility

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
)

type hostSetupTestRunner struct {
	output      string
	outputErr   error
	account     string
	startErr    error
	outputCalls int
}

func (r *hostSetupTestRunner) Output(context.Context, []string) (string, error) {
	r.outputCalls++
	return r.output, r.outputErr
}

func (r *hostSetupTestRunner) Start(context.Context, []string) (hostcli.Process, error) {
	if r.startErr != nil {
		return nil, r.startErr
	}
	return &hostSetupTestProcess{
		stdout: strings.NewReader(`{"id":1,"result":{}}` + "\n" + `{"id":2,"result":` + r.account + `}` + "\n"),
		killed: make(chan struct{}),
	}, nil
}

type hostSetupTestProcess struct {
	stdout io.Reader
	killed chan struct{}
	once   sync.Once
}

func (*hostSetupTestProcess) Stdin() io.Writer    { return io.Discard }
func (p *hostSetupTestProcess) Stdout() io.Reader { return p.stdout }
func (p *hostSetupTestProcess) Wait() error       { <-p.killed; return nil }
func (p *hostSetupTestProcess) Kill() error {
	p.once.Do(func() { close(p.killed) })
	return nil
}

type hostSetupRuntimeAgent struct {
	agents.Agent
	env map[string]string
}

func (a *hostSetupRuntimeAgent) Runtime() *agents.RuntimeConfig {
	runtime := *a.Agent.Runtime()
	runtime.Env = a.env
	return &runtime
}

func (a *hostSetupRuntimeAgent) InferenceConfig() *agents.InferenceConfig {
	return a.Agent.(agents.InferenceAgent).InferenceConfig()
}

// @covers AC-AGENTS-SETUP-READINESS-001.1, AC-AGENTS-SETUP-READINESS-001.2, AC-AGENTS-SETUP-READINESS-001.5
func TestHostSetupReadiness(t *testing.T) {
	binDir := t.TempDir()
	for _, name := range []string{"claude", "codex"} {
		path := filepath.Join(binDir, name)
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
		if err := os.WriteFile(path, []byte("command fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)
	for _, key := range []string{
		"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY",
		"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_USE_BEDROCK",
		"CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY", "CODEX_HOME",
		"CODEX_PATH", "OPENAI_API_KEY", "OPENAI_BASE_URL",
	} {
		t.Setenv(key, "")
	}

	t.Run("Claude first-party sign-in", func(t *testing.T) {
		runner := &hostSetupTestRunner{output: `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		started := time.Now()
		setup := manager.hostSetupReadiness(context.Background(), agents.NewClaudeACP(), AgentCapabilities{
			AgentType: "claude-acp", Status: StatusOK, AgentVersion: "2.1.1",
		}, nil, started)
		if setup.State != HostSetupReady || setup.ReasonCode != hostSetupReasonVerified {
			t.Fatalf("setup = %+v, want ready first-party evidence", setup)
		}
		if setup.Scope != HostSetupScopeKandevServer || setup.RuntimeRevision == "" || setup.CheckedAt.IsZero() {
			t.Fatalf("setup scope/revision/time = %+v", setup)
		}
	})

	t.Run("Claude explicit sign-out", func(t *testing.T) {
		runner := &hostSetupTestRunner{output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		setup := manager.hostSetupReadiness(context.Background(), agents.NewClaudeACP(), AgentCapabilities{
			AgentType: "claude-acp", Status: StatusOK,
		}, nil, time.Now())
		if setup.State != HostSetupSignInRequired {
			t.Fatalf("state = %q, want sign-in required", setup.State)
		}
	})

	t.Run("ACP rejection overrides a positive CLI result", func(t *testing.T) {
		runner := &hostSetupTestRunner{output: `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		setup := manager.hostSetupReadiness(context.Background(), agents.NewClaudeACP(), AgentCapabilities{
			AgentType: "claude-acp", Status: StatusAuthRequired,
		}, nil, time.Now())
		if setup.State != HostSetupSignInRequired || runner.outputCalls != 0 {
			t.Fatalf("setup = %+v, status calls = %d", setup, runner.outputCalls)
		}
	})

	t.Run("Codex account read and launcher-only runtime", func(t *testing.T) {
		runner := &hostSetupTestRunner{account: `{"account":{"type":"chatgpt"},"requiresOpenaiAuth":false}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		setup := manager.hostSetupReadiness(context.Background(), agents.NewCodexACP(), AgentCapabilities{
			AgentType: "codex-acp", Status: StatusOK,
		}, nil, time.Now())
		if setup.State != HostSetupReady {
			t.Fatalf("setup = %+v, want current ChatGPT account", setup)
		}
	})

	t.Run("Codex app-server typed account result", func(t *testing.T) {
		manager := &Manager{profileKey: []byte("revision-key")}
		ia := agents.NewCodexAppServer(true)
		setup := manager.hostSetupReadiness(context.Background(), ia, AgentCapabilities{
			AgentType: "codex-app-server", Status: StatusOK,
		}, &agentctlutil.ProbeSetupAuth{State: agentctlutil.ProbeSetupAuthSignedIn, ReasonCode: "verified"}, time.Now())
		if setup.State != HostSetupReady {
			t.Fatalf("setup = %+v, want app-server account evidence", setup)
		}
	})

	t.Run("Codex app-server account does not verify a custom provider context", func(t *testing.T) {
		t.Setenv("OPENAI_BASE_URL", "")
		manager := &Manager{profileKey: []byte("revision-key")}
		ia := &hostSetupRuntimeAgent{
			Agent: agents.NewCodexAppServer(true),
			env:   map[string]string{"OPENAI_BASE_URL": "https://gateway.example.test"},
		}
		setup := manager.hostSetupReadiness(context.Background(), ia, AgentCapabilities{
			AgentType: "codex-app-server", Status: StatusOK,
		}, &agentctlutil.ProbeSetupAuth{State: agentctlutil.ProbeSetupAuthSignedIn, ReasonCode: "verified"}, time.Now())
		if setup.State != HostSetupUnverified || setup.ReasonCode != hostSetupReasonUnsupportedContext {
			t.Fatalf("setup = %+v, want unverified custom provider context", setup)
		}
	})

	t.Run("Codex app-server sign-in remains available through npx", func(t *testing.T) {
		binDir := t.TempDir()
		npxPath := filepath.Join(binDir, "npx")
		if runtime.GOOS == "windows" {
			npxPath += ".exe"
		}
		if err := os.WriteFile(npxPath, []byte("npx fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir)
		manager := &Manager{profileKey: []byte("revision-key")}
		setup := manager.hostSetupReadiness(context.Background(), agents.NewCodexAppServer(true), AgentCapabilities{
			AgentType: "codex-app-server", Status: StatusOK,
		}, &agentctlutil.ProbeSetupAuth{State: agentctlutil.ProbeSetupAuthSignedOut, ReasonCode: "not_signed_in"}, time.Now())
		if setup.State != HostSetupSignInRequired || setup.ReasonCode != hostSetupReasonNotSignedIn {
			t.Fatalf("setup = %+v, want actionable sign-in through npx", setup)
		}
	})

	t.Run("custom runtime credential context is unverified", func(t *testing.T) {
		runner := &hostSetupTestRunner{output: `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty"}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		ia := &hostSetupRuntimeAgent{Agent: agents.NewClaudeACP(), env: map[string]string{"CLAUDE_CONFIG_DIR": "/profile/config"}}
		setup := manager.hostSetupReadiness(context.Background(), ia, AgentCapabilities{
			AgentType: "claude-acp", Status: StatusOK,
		}, nil, time.Now())
		if setup.State != HostSetupUnverified || setup.ReasonCode != hostSetupReasonUnsupportedContext || runner.outputCalls != 0 {
			t.Fatalf("setup = %+v, status calls = %d", setup, runner.outputCalls)
		}
	})

	t.Run("runtime prerequisite keeps sign-in unverified", func(t *testing.T) {
		runner := &hostSetupTestRunner{output: `{"loggedIn":false,"authMethod":"none","apiProvider":"firstParty"}`}
		manager := &Manager{profileKey: []byte("revision-key"), hostCLIRunner: runner}
		setup := manager.hostSetupReadiness(context.Background(), agents.NewClaudeACP(), AgentCapabilities{
			AgentType: "claude-acp", Status: StatusNotInstalled,
		}, nil, time.Now())
		if setup.State != HostSetupUnverified || setup.ReasonCode != hostSetupReasonRuntimeNotReady || runner.outputCalls != 0 {
			t.Fatalf("setup = %+v, status calls = %d", setup, runner.outputCalls)
		}
	})

	t.Run("unsupported providers omit setup", func(t *testing.T) {
		manager := &Manager{profileKey: []byte("revision-key")}
		if setup := manager.hostSetupReadiness(context.Background(), nil, AgentCapabilities{AgentType: "opencode-acp"}, nil, time.Now()); setup != nil {
			t.Fatalf("setup = %+v, want omitted", setup)
		}
	})
}

// @covers AC-AGENTS-SETUP-READINESS-001.2
func TestHostSetupCapabilityGenerationRejectsLateResults(t *testing.T) {
	manager := &Manager{cache: newCache(), runtimeEpoch: 3}
	first := manager.beginCapabilityGeneration("claude-acp", true)
	second := manager.beginCapabilityGeneration("claude-acp", true)
	manager.publishCapabilitiesForEpoch(3, nil, AgentCapabilities{
		AgentType: "claude-acp", Status: StatusOK,
		HostSetup: &HostSetupReadiness{State: HostSetupReady, RuntimeRevision: "new-revision"},
	}, second)
	manager.publishCapabilitiesForEpoch(3, nil, AgentCapabilities{
		AgentType: "claude-acp", Status: StatusAuthRequired,
		HostSetup: &HostSetupReadiness{State: HostSetupSignInRequired, RuntimeRevision: "old-revision"},
	}, first)
	got, ok := manager.cache.get("claude-acp")
	if !ok || got.HostSetup == nil || got.HostSetup.RuntimeRevision != "new-revision" {
		t.Fatalf("cached capabilities = %+v, want newer runtime revision", got)
	}
}

func TestHostSetupRuntimeRevisionChangesWithCredentialContext(t *testing.T) {
	manager := &Manager{profileKey: []byte("revision-key")}
	ia := agents.NewClaudeACP()

	t.Setenv("CLAUDE_CONFIG_DIR", "/home/user/.claude")
	first := manager.hostSetupRuntimeRevision(t.Context(), "claude-acp", ia, "/usr/bin/claude", agents.Command{})
	t.Setenv("CLAUDE_CONFIG_DIR", "/home/other/.claude")
	second := manager.hostSetupRuntimeRevision(t.Context(), "claude-acp", ia, "/usr/bin/claude", agents.Command{})
	if first == second || strings.Contains(first, "/home/user") || strings.Contains(second, "/home/other") {
		t.Fatalf("revisions must change opaquely: first=%q second=%q", first, second)
	}
}

func TestHostSetupRevisionTracksSelectedVersion(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	ia := agents.NewClaudeACP()
	reader := managedRuntimeSelectionReader{found: true, selection: managedruntime.Selection{Package: ia.ManagedNPMRuntime().Package, Version: "1.0.0"}}
	m := &Manager{managedRuntimeSelections: &reader}
	first := m.hostSetupRuntimeRevision(t.Context(), ia.ID(), ia, "claude", agents.Command{})
	reader.selection.Version = "1.0.1"
	second := m.hostSetupRuntimeRevision(t.Context(), ia.ID(), ia, "claude", agents.Command{})
	if first == "" || second == "" || first == second {
		t.Fatal("selected version did not change revision")
	}
}

func TestHostSetupRevisionAfterAuthentication(t *testing.T) {
	m := &Manager{profileKey: []byte("revision"), hostCLIRunner: &hostSetupTestRunner{}}
	for _, ag := range []agents.Agent{agents.NewClaudeACP(), agents.NewCodexACP(), agents.NewCodexAppServer(true)} {
		ia := ag.(agents.InferenceAgent)
		caps := AgentCapabilities{AgentType: ag.ID(), Status: StatusAuthRequired}
		before := m.hostSetupReadiness(t.Context(), ia, caps, nil, time.Now())
		caps.Status = StatusOK
		caps.AgentVersion = "1.2.3"
		caps.RuntimeInfo = &agents.RuntimeInfo{Scope: "host"}
		after := m.hostSetupReadiness(t.Context(), ia, caps, nil, time.Now())
		if before.RuntimeRevision == "" || before.RuntimeRevision != after.RuntimeRevision {
			t.Errorf("%s changed revision on sign-in", ag.ID())
		}
	}
}
