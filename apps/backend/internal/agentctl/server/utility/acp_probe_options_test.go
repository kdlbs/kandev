package utility

import (
	"context"
	"io"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type optionsProbeAgent struct {
	probeCaptureAgent
	options []acp.SessionConfigOption
	err     error
	stall   bool
	opened  int
}

func (*optionsProbeAgent) Initialize(_ context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	response := acp.InitializeResponse{ProtocolVersion: req.ProtocolVersion}
	response.AgentCapabilities.SessionCapabilities.Options = &acp.SessionOptionsCapabilities{}
	return response, nil
}

func (a *optionsProbeAgent) SessionOptions(ctx context.Context, _ acp.SessionOptionsRequest) (acp.SessionOptionsResponse, error) {
	if a.stall {
		<-ctx.Done()
		return acp.SessionOptionsResponse{}, ctx.Err()
	}
	return acp.SessionOptionsResponse{ConfigOptions: a.options}, a.err
}

func (a *optionsProbeAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	a.opened++
	return acp.NewSessionResponse{
		SessionId:     "probe-session",
		ConfigOptions: []acp.SessionConfigOption{probeSelect("model", "m1")},
		Modes: &acp.SessionModeState{CurrentModeId: "build", AvailableModes: []acp.SessionMode{
			{Id: "build", Name: "Build"}, {Id: "plan", Name: "Plan"},
		}},
	}, nil
}

func probeSelect(category, value string) acp.SessionConfigOption {
	kind := acp.SessionConfigOptionCategory(category)
	return acp.SessionConfigOption{Select: &acp.SessionConfigOptionSelect{
		Id: acp.SessionConfigId(category), Name: category, Type: "select", Category: &kind,
		CurrentValue: acp.SessionConfigValueId(value),
		Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
			{Value: acp.SessionConfigValueId(value), Name: value},
		}},
	}}
}

func TestProbeSessionOptions(t *testing.T) {
	for name, tc := range map[string]struct {
		agent  *optionsProbeAgent
		opened int
		modes  int
	}{
		"complete options open no session": {
			agent: &optionsProbeAgent{options: []acp.SessionConfigOption{probeSelect("model", "m1"), probeSelect("mode", "ask")}},
			modes: 1,
		},
		"options without modes open a session": {
			agent:  &optionsProbeAgent{options: []acp.SessionConfigOption{probeSelect("model", "m1")}},
			opened: 1, modes: 2,
		},
		"failed options open a session": {
			agent:  &optionsProbeAgent{err: acp.NewInternalError(map[string]any{"error": "fixture"})},
			opened: 1, modes: 2,
		},
	} {
		t.Run(name, func(t *testing.T) {
			agentIn, clientOut := io.Pipe()
			clientIn, agentOut := io.Pipe()
			t.Cleanup(func() {
				_ = clientOut.Close()
				_ = agentOut.Close()
			})
			acp.NewAgentSideConnection(tc.agent, agentOut, agentIn)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			out, err := NewACPInferenceExecutor(zap.NewNop()).probeACPSessionWithContext(
				ctx, clientOut, clientIn, t.TempDir(), "fixture-acp", "", "", nil, nil,
			)
			require.NoError(t, err)
			require.Len(t, out.Models, 1)
			require.Len(t, out.Modes, tc.modes)
			require.Equal(t, tc.opened, tc.agent.opened)
		})
	}
}

func probeFixtureAgent(t *testing.T, agent *optionsProbeAgent, timeout time.Duration) (*ProbeResponse, error) {
	t.Helper()
	agentIn, clientOut := io.Pipe()
	clientIn, agentOut := io.Pipe()
	t.Cleanup(func() {
		_ = clientOut.Close()
		_ = agentOut.Close()
	})
	acp.NewAgentSideConnection(agent, agentOut, agentIn)
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	t.Cleanup(cancel)
	return NewACPInferenceExecutor(zap.NewNop()).probeACPSessionWithContext(
		ctx, clientOut, clientIn, t.TempDir(), "fixture-acp", "", "", nil, nil,
	)
}

func TestProbeSessionOptionsKeepsTimeForTheFallback(t *testing.T) {
	agent := &optionsProbeAgent{stall: true}

	out, err := probeFixtureAgent(t, agent, 4*time.Second)

	require.NoError(t, err)
	require.Len(t, out.Models, 1)
	require.Equal(t, 1, agent.opened)
}

func TestProbeSessionOptionsReportsAuthenticationFailure(t *testing.T) {
	agent := &optionsProbeAgent{err: acp.NewAuthRequired(nil)}

	out, err := probeFixtureAgent(t, agent, 5*time.Second)

	require.Error(t, err)
	require.Equal(t, ProbeFailureAuthenticationRequired, out.FailureCode)
	require.Zero(t, agent.opened, "a new session must not hide the failure")
}
