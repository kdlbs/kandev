package acp

import (
	"context"
	"errors"
	"io"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
)

type titleTestAgent struct {
	*sessionRequestCaptureAgent
	requests []acpsdk.SetSessionTitleRequest
	err      error
}

func (a *titleTestAgent) SetSessionTitle(
	_ context.Context, request acpsdk.SetSessionTitleRequest,
) (acpsdk.SetSessionTitleResponse, error) {
	a.requests = append(a.requests, request)
	return acpsdk.SetSessionTitleResponse{Title: "my tab"}, a.err
}

func newTitleTestAdapter(t *testing.T, agentID, version string) (*Adapter, *titleTestAgent) {
	t.Helper()
	agent := &titleTestAgent{sessionRequestCaptureAgent: &sessionRequestCaptureAgent{}}
	adapter := newTestAdapter()
	adapter.agentID = agentID
	adapter.agentInfo = &AgentInfo{Name: agentID, Version: version}
	adapter.sessionID = "session-1"
	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	adapter.acpConn = acpsdk.NewClientSideConnection(acpclient.NewClient(), clientToAgentWriter, agentToClientReader)
	_ = acpsdk.NewAgentSideConnection(agent, agentToClientWriter, clientToAgentReader)
	t.Cleanup(func() {
		_ = adapter.Close()
		_ = clientToAgentWriter.Close()
		_ = agentToClientWriter.Close()
	})
	return adapter, agent
}

func providerTitle(adapter *Adapter, title string) *AgentEvent {
	return adapter.convertNotification(acpsdk.SessionNotification{
		SessionId: "session-1",
		Update:    acpsdk.SessionUpdate{SessionInfoUpdate: &acpsdk.SessionSessionInfoUpdate{Title: &title}},
	})
}

func TestSetSessionTitle(t *testing.T) {
	adapter, agent := newTitleTestAdapter(t, "opencode-acp", "2.6.7")

	_, err := adapter.SetSessionTitle(t.Context(), "session-1", "My tab")
	require.ErrorContains(t, err, "does not advertise session.title")
	require.True(t, providerTitle(adapter, "Repair login").TaskTitleCandidate, "an unsent rename changes nothing")

	adapter.capabilities.SessionCapabilities.Title = &acpsdk.SessionTitleCapabilities{}
	_, err = adapter.SetSessionTitle(t.Context(), "other-session", "My tab")
	require.ErrorContains(t, err, "session changed")
	require.Empty(t, agent.requests)

	accepted, err := adapter.SetSessionTitle(t.Context(), "session-1", "My tab")
	require.NoError(t, err)
	require.Equal(t, "my tab", accepted)
	require.Equal(t, []acpsdk.SetSessionTitleRequest{{SessionId: "session-1", Title: "My tab"}}, agent.requests)
	require.False(t, providerTitle(adapter, "my tab").TaskTitleCandidate, "a rename echo must not name the task")

	agent.err = errors.New("rejected")
	_, err = adapter.SetSessionTitle(t.Context(), "session-1", "My tab")
	require.ErrorContains(t, err, "set session title failed")
}

func TestTaskTitleCandidate(t *testing.T) {
	for name, tc := range map[string]struct {
		agent, version, title string
		loading, want         bool
	}{
		"qualified":       {"opencode-acp", "2.6.7", "Repair login", false, true},
		"older version":   {"opencode-acp", "2.6.6", "Repair login", false, false},
		"other agent":     {"codex-acp", "2.18.0", "Repair login", false, false},
		"loading history": {"opencode-acp", "2.6.7", "Repair login", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			adapter, _ := newTitleTestAdapter(t, tc.agent, tc.version)
			adapter.isLoadingSession = tc.loading
			if event := providerTitle(adapter, tc.title); event != nil {
				require.Equal(t, tc.want, event.TaskTitleCandidate)
			} else {
				require.False(t, tc.want)
			}
		})
	}
}
