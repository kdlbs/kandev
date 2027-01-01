package controller

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostutility"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type loginStatusHostUtility struct {
	fakeModelConfigHostUtility
	release   chan struct{}
	refreshed chan string
	err       error
}

func (f *loginStatusHostUtility) Refresh(_ context.Context, agentType string) (hostutility.AgentCapabilities, error) {
	<-f.release
	f.refreshed <- agentType
	return hostutility.AgentCapabilities{}, f.err
}

type loginStatusBroadcaster struct{ messages chan *ws.Message }

func (b *loginStatusBroadcaster) Broadcast(msg *ws.Message) { b.messages <- msg }

func newLoginStatusController(refreshErr error) (*Controller, *loginStatusHostUtility, *loginStatusBroadcaster) {
	mock := agents.NewMockAgent()
	mock.SetEnabled(true)
	ctrl := newTestController(map[string]agents.Agent{mock.ID(): mock})
	host := &loginStatusHostUtility{
		release:   make(chan struct{}),
		refreshed: make(chan string, 1),
		err:       refreshErr,
	}
	hub := &loginStatusBroadcaster{messages: make(chan *ws.Message, 1)}
	ctrl.hostUtility = host
	ctrl.hub = hub
	return ctrl, host, hub
}

func TestLoginStatusRefreshProbesAgentThenBroadcasts(t *testing.T) {
	for name, refreshErr := range map[string]error{"ok": nil, "failed probe": errors.New("boom")} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("KANDEV_E2E_MOCK", "true")
			ctrl, host, hub := newLoginStatusController(refreshErr)
			agentID := agents.NewMockAgent().ID()

			// Returns while the probe is still blocked: session cleanup must not wait.
			ctrl.RefreshAgentStatusAfterLogin(agentID)
			close(host.release)

			select {
			case got := <-host.refreshed:
				if got != agentID {
					t.Fatalf("refreshed %q, want %q", got, agentID)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("agent status was not refreshed")
			}
			select {
			case msg := <-hub.messages:
				if msg.Action != ws.ActionAgentAvailableUpdated {
					t.Fatalf("action = %q", msg.Action)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("available agents were not broadcast")
			}
		})
	}
}

func TestLoginStatusRefreshIgnoresNonAgentSessions(t *testing.T) {
	ctrl, host, _ := newLoginStatusController(nil)
	close(host.release)

	ctrl.RefreshAgentStatusAfterLogin("_host_shell")

	select {
	case got := <-host.refreshed:
		t.Fatalf("refreshed %q for a non-agent session", got)
	case <-time.After(100 * time.Millisecond):
	}
}
