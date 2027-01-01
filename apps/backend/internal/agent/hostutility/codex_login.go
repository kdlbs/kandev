package hostutility

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/auth/authn"
)

var ErrCodexLoginBusy = errors.New("codex login already active")
var errLoginContext = errors.New("codex runtime unavailable")

type CodexLoginOwner struct {
	Identity authn.Identity
	Client   string
}
type CodexLoginSnapshot struct {
	hostcli.LoginProgress
	AttemptID string    `json:"attempt_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

type codexAttempt struct {
	owner       CodexLoginOwner
	snapshot    CodexLoginSnapshot
	cancel      context.CancelFunc
	done        chan struct{}
	retainUntil time.Time
}

// Both Codex adapters use the server user's Codex home. Only one attempt
// may modify it at a time, including while a cancelled process is reaped.
func (m *Manager) StartCodexLogin(ctx context.Context, owner CodexLoginOwner, agent, revision, method string) (CodexLoginSnapshot, error) {
	argv, err := m.codexLoginCommand(ctx, agent, revision, true)
	if err != nil {
		return CodexLoginSnapshot{}, err
	}
	if err := m.retireCodexLogin(ctx, owner); err != nil {
		return CodexLoginSnapshot{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || m.runtimeCtx == nil {
		return CodexLoginSnapshot{}, errLoginContext
	}
	if m.codexLogin != nil && m.codexLogin.retainUntil.IsZero() {
		return CodexLoginSnapshot{}, ErrCodexLoginBusy
	}
	expires := time.Now().Add(10 * time.Minute)
	run, cancel := context.WithDeadline(m.runtimeCtx, expires)
	a := &codexAttempt{owner: owner, cancel: cancel, done: make(chan struct{}), snapshot: CodexLoginSnapshot{
		AttemptID: uuid.NewString(), ExpiresAt: expires, LoginProgress: hostcli.LoginProgress{State: "starting"},
	}}
	m.codexLogin = a
	go m.runCodexLogin(run, a, agent, revision, method, argv)
	return a.snapshot, nil
}

// A reload can lose the start response. Reap only this client's previous
// process, then let StartCodexLogin check the slot again under the lock.
func (m *Manager) retireCodexLogin(ctx context.Context, owner CodexLoginOwner) error {
	m.mu.Lock()
	a := m.codexLogin
	if a == nil || !a.retainUntil.IsZero() {
		m.mu.Unlock()
		return nil
	}
	if a.owner != owner || owner.Client == "" {
		m.mu.Unlock()
		return ErrCodexLoginBusy
	}
	a.cancel()
	m.mu.Unlock()
	select {
	case <-a.done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *Manager) codexLoginCommand(ctx context.Context, agent, revision string, starting bool) ([]string, error) {
	if agent != hostSetupAgentCodexACP && agent != hostSetupAgentCodexAppServer {
		return nil, errLoginContext
	}
	caps, ok := m.Get(agent)
	if !ok || caps.HostSetup == nil || revision == "" || caps.HostSetup.RuntimeRevision != revision ||
		(starting && caps.HostSetup.State != HostSetupSignInRequired) {
		return nil, errLoginContext
	}
	ia, ok := m.registry.GetInferenceAgent(agent)
	if !ok || !hostSetupCredentialContextSupported(agent, ia) {
		return nil, errLoginContext
	}
	path, err := hostLoginExecutable(agent)
	if err != nil || m.hostSetupRuntimeRevision(ctx, agent, ia, path, agents.Command{}) != revision {
		return nil, errLoginContext
	}
	if agent == hostSetupAgentCodexACP {
		return []string{path, "app-server"}, nil
	}
	return m.nativeLoginCommand(ctx, ia)
}

func (m *Manager) nativeLoginCommand(ctx context.Context, ia agents.InferenceAgent) ([]string, error) {
	cmd, env, err := m.resolveInferenceCommand(ctx, hostSetupAgentCodexAppServer, ia, agents.Command{})
	argv := cmd.Args()
	if err != nil || len(env) != 0 || len(argv) < 2 || argv[len(argv)-1] != "app-server" {
		return nil, errLoginContext
	}
	return argv, nil
}

func (m *Manager) runCodexLogin(ctx context.Context, a *codexAttempt, agent, revision, method string, argv []string) {
	started := time.Now()
	defer close(a.done)
	defer a.cancel()
	state := hostcli.RunCodexLogin(ctx, m.hostCLIProcessRunner(), argv, method, func(p hostcli.LoginProgress) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if ctx.Err() == nil {
			a.snapshot.LoginProgress = p
		}
	})
	if state == "succeeded" {
		current, err := m.codexLoginCommand(ctx, agent, revision, false)
		if err != nil || !slices.Equal(current, argv) {
			state = "failed"
		}
	}
	m.mu.Lock()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		state = "expired"
	} else if ctx.Err() != nil {
		state = "cancelled"
	}
	a.snapshot.LoginProgress = hostcli.LoginProgress{State: state}
	a.retainUntil = time.Now().Add(time.Minute)
	m.mu.Unlock()
	m.log.Info("Codex sign-in finished", zap.String("agent_type", agent), zap.String("method", method), zap.Duration("elapsed", time.Since(started)), zap.String("outcome", state))
}

func (m *Manager) CodexLogin(ctx context.Context, owner CodexLoginOwner, id string, cancel bool) (CodexLoginSnapshot, bool) {
	m.mu.Lock()
	a := m.codexLogin
	if a == nil || a.owner != owner || a.snapshot.AttemptID != id || (!a.retainUntil.IsZero() && time.Now().After(a.retainUntil)) {
		m.mu.Unlock()
		return CodexLoginSnapshot{}, false
	}
	if cancel && a.retainUntil.IsZero() {
		a.cancel()
		a.snapshot.LoginProgress = hostcli.LoginProgress{State: "cancelled"}
	}
	result := a.snapshot
	m.mu.Unlock()
	if cancel {
		select {
		case <-a.done:
		case <-ctx.Done():
		}
	}
	return result, true
}
