package hostutility

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/registry"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
)

// @covers AC-AGENTS-CODEX-LOGIN-001.5
func TestCodexLoginOwner(t *testing.T) {
	owner := CodexLoginOwner{Identity: authn.Identity{UserID: "one", SessionID: "s"}, Client: "one"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := &codexAttempt{owner: owner, cancel: cancel, done: make(chan struct{}), snapshot: CodexLoginSnapshot{AttemptID: "id", LoginProgress: hostcli.LoginProgress{State: "waiting", Code: "private"}}}
	m := &Manager{codexLogin: a}
	for _, other := range []CodexLoginOwner{{Identity: owner.Identity, Client: "two"}, {Identity: authn.Identity{UserID: "one", SessionID: "other"}, Client: "one"}} {
		if s, ok := m.CodexLogin(ctx, other, "id", true); ok || s.Code != "" || ctx.Err() != nil {
			t.Fatal("foreign caller reached login")
		}
	}
	close(a.done)
	if s, ok := m.CodexLogin(ctx, owner, "id", true); !ok || s.Code != "" || s.State != "cancelled" || ctx.Err() == nil {
		t.Fatal("cancellation did not discard interaction")
	}
	a.retainUntil = time.Now().Add(-time.Second)
	if _, ok := m.CodexLogin(ctx, owner, "id", false); ok {
		t.Fatal("retained expired snapshot")
	}
}

func loginManager(t *testing.T) *Manager {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err = os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("CODEX_PATH", "")
	t.Setenv("OPENAI_BASE_URL", "")
	return &Manager{log: log, registry: registry.NewRegistry(log), cache: newCache(), runtimeCtx: t.Context(), profileKey: []byte("fixture")}
}

// @covers AC-AGENTS-CODEX-LOGIN-001.1 AC-AGENTS-CODEX-LOGIN-001.4
func TestCodexLoginRuntimeSelection(t *testing.T) {
	m := loginManager(t)
	for _, agent := range []agents.Agent{agents.NewCodexACP(), agents.NewCodexAppServer(true)} {
		if err := m.registry.Register(agent); err != nil {
			t.Fatal(err)
		}
		caps := AgentCapabilities{AgentType: agent.ID(), Status: StatusAuthRequired}
		ia := agent.(agents.InferenceAgent)
		path, err := hostLoginExecutable(agent.ID())
		if err != nil {
			t.Fatal(err)
		}
		revision := m.hostSetupRuntimeRevision(t.Context(), agent.ID(), ia, path, agents.Command{})
		caps.HostSetup = &HostSetupReadiness{State: HostSetupSignInRequired, RuntimeRevision: revision}
		m.cache.set(caps)
		args, err := m.codexLoginCommand(t.Context(), agent.ID(), revision, true)
		if err != nil || args[len(args)-1] != "app-server" {
			t.Fatalf("invalid command for %s: %v", agent.ID(), err)
		}
		if _, err = m.codexLoginCommand(t.Context(), agent.ID(), "stale", true); err == nil {
			t.Fatal("accepted stale revision")
		}
		m.codexLogin = &codexAttempt{}
		if _, err = m.StartCodexLogin(t.Context(), CodexLoginOwner{}, agent.ID(), revision, "device"); !errors.Is(err, ErrCodexLoginBusy) {
			t.Fatal("concurrent login allowed")
		}
	}
}

type loginPipeRunner struct {
	hostSetupTestRunner
	pipes chan *io.PipeWriter
}
type loginPipeProcess struct {
	hostSetupTestProcess
	reader *io.PipeReader
}

func (p *loginPipeProcess) Kill() error { _ = p.reader.Close(); return p.hostSetupTestProcess.Kill() }
func (r *loginPipeRunner) Start(context.Context, []string) (hostcli.Process, error) {
	reader, writer := io.Pipe()
	r.pipes <- writer
	return &loginPipeProcess{hostSetupTestProcess: hostSetupTestProcess{stdout: reader, killed: make(chan struct{})}, reader: reader}, nil
}

func beginTestLogin(t *testing.T, m *Manager, owner CodexLoginOwner, revision string) (CodexLoginSnapshot, *io.PipeWriter) {
	t.Helper()
	snapshot, err := m.StartCodexLogin(t.Context(), owner, hostSetupAgentCodexACP, revision, "device")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case pipe := <-m.hostCLIRunner.(*loginPipeRunner).pipes:
		_, err = io.WriteString(pipe, `{"id":1,"result":{}}
{"id":2,"result":{"type":"chatgptDeviceCode","loginId":"a","verificationUrl":"https://auth.openai.com/codex/device","userCode":"TEST-CODE"}}
`)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot, pipe
	case <-time.After(5 * time.Second):
		t.Fatal("login did not start")
	}
	return snapshot, nil
}

func testLoginRuntime(t *testing.T) (*Manager, string) {
	t.Helper()
	m := loginManager(t)
	m.hostCLIRunner = &loginPipeRunner{pipes: make(chan *io.PipeWriter, 1)}
	ag := agents.NewCodexACP()
	if err := m.registry.Register(ag); err != nil {
		t.Fatal(err)
	}
	path, err := hostLoginExecutable(ag.ID())
	if err != nil {
		t.Fatal(err)
	}
	revision := m.hostSetupRuntimeRevision(t.Context(), ag.ID(), ag, path, agents.Command{})
	m.cache.set(AgentCapabilities{AgentType: ag.ID(), Status: StatusAuthRequired, HostSetup: &HostSetupReadiness{State: HostSetupSignInRequired, RuntimeRevision: revision}})
	t.Cleanup(func() { m.Stop(context.Background()) })
	return m, revision
}

// @covers AC-AGENTS-CODEX-LOGIN-001.3 AC-AGENTS-CODEX-LOGIN-001.4
func TestCodexLoginCompletion(t *testing.T) {
	for _, tc := range []struct{ name, want string }{{"refresh", "succeeded"}, {"change", "failed"}, {"stop", "cancelled"}, {"expire", "expired"}} {
		t.Run(tc.name, func(t *testing.T) {
			m, revision := testLoginRuntime(t)
			owner := CodexLoginOwner{Client: "one"}
			finishTestLogin(t, m, owner, revision, tc.name)
			select {
			case <-m.codexLogin.done:
			case <-time.After(5 * time.Second):
				t.Fatal("login did not finish")
			}
			got := m.codexLogin.snapshot
			if got.State != tc.want || got.URL != "" || got.Code != "" {
				t.Errorf("unexpected final state %s", got.State)
			}
		})
	}
}

func TestCodexLoginReload(t *testing.T) {
	m, revision := testLoginRuntime(t)
	owner := CodexLoginOwner{Client: "one"}
	first, _ := beginTestLogin(t, m, owner, revision)
	if _, err := m.StartCodexLogin(t.Context(), CodexLoginOwner{Client: "two"}, hostSetupAgentCodexACP, revision, "device"); !errors.Is(err, ErrCodexLoginBusy) {
		t.Fatal("foreign owner replaced login")
	}
	previous := m.codexLogin
	second, _ := beginTestLogin(t, m, owner, revision)
	if first.AttemptID == second.AttemptID || previous.snapshot.State != "cancelled" {
		t.Fatal("reload did not retire previous login")
	}
	if _, ok := m.CodexLogin(t.Context(), owner, first.AttemptID, true); ok {
		t.Fatal("old ID cancelled new login")
	}
}

func finishTestLogin(t *testing.T, m *Manager, owner CodexLoginOwner, revision, scenario string) {
	t.Helper()
	if scenario == "expire" {
		ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
		defer cancel()
		m.runtimeCtx = ctx
		if _, err := m.StartCodexLogin(t.Context(), owner, hostSetupAgentCodexACP, revision, "device"); err != nil {
			t.Fatal(err)
		}
		return
	}
	_, pipe := beginTestLogin(t, m, owner, revision)
	if scenario == "stop" {
		m.Stop(t.Context())
		return
	}

	m.beginCapabilityGeneration(hostSetupAgentCodexACP, true)
	if scenario == "change" {
		t.Setenv("CODEX_HOME", t.TempDir())
	}
	_, err := io.WriteString(pipe, `{"method":"account/login/completed","params":{"loginId":"a","success":true}}
{"id":3,"result":{"requiresOpenaiAuth":true,"account":{"type":"chatgpt"}}}
`)
	if err != nil {
		t.Fatal(err)
	}
}
