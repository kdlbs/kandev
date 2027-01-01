package acp

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type zcodePeer struct {
	capabilityAgent
	ready atomic.Bool
}

func (p *zcodePeer) Authenticate(_ context.Context, req acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	if req.MethodId != "zcode-credentials" {
		return acp.AuthenticateResponse{}, acp.NewInvalidParams(nil)
	}
	if !p.ready.Load() {
		return acp.AuthenticateResponse{}, acp.NewAuthRequired("private detail")
	}
	return acp.AuthenticateResponse{}, nil
}

func (p *zcodePeer) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	const value = `builtin:bigmodel-coding-plan\GLM-5.3`
	model := sessionConfigSnapshot("build", value, "low")[1]
	model.Select.Options.Ungrouped = &acp.SessionConfigSelectOptionsUngrouped{{Value: value, Name: "GLM-5.3"}}
	model.Select.Meta = map[string]any{"zcode": map[string]any{"currentProviderId": "builtin:bigmodel-coding-plan"}}
	return acp.NewSessionResponse{SessionId: "ready", ConfigOptions: []acp.SessionConfigOption{model}}, nil
}

// @covers AC-AGENTS-ZCODE-002.1 AC-AGENTS-ZCODE-002.3 AC-AGENTS-ZCODE-002.4
func TestZCodeSessionReadiness(t *testing.T) {
	a := newTestAdapterForAgent("zcode-acp")
	in, writer := io.Pipe()
	reader, out := io.Pipe()
	t.Cleanup(func() {
		_ = a.Close()
		_ = in.Close()
		_ = out.Close()
		_ = reader.Close()
		_ = writer.Close()
	})
	if err := a.Connect(writer, reader); err != nil {
		t.Fatal(err)
	}
	peer := &zcodePeer{}
	peer.response = acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber,
		AuthMethods:     []acp.AuthMethod{{Agent: &acp.AuthMethodAgent{Id: "zcode-credentials", Name: "ZCode"}}},
	}
	acp.NewAgentSideConnection(peer, out, in)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := a.NewSession(ctx, nil)
	failure := ProjectSessionOperationFailure(err, a.GetSessionOperationAuthMethods())
	if failure == nil || failure.Code != types.SessionOperationFailureCodeAuthenticationRequired || a.GetSessionID() != "" || a.GetSessionModelState() != nil {
		t.Fatalf("expected auth failure before binding session, got failure=%v session=%q", failure, a.GetSessionID())
	}
	if strings.Contains(err.Error(), "private detail") {
		t.Fatal("provider detail leaked")
	}
	found := false
	for _, event := range drainEvents(a) {
		if event.Type == streams.EventTypeAuthRequired && len(event.AuthMethods) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing authentication event")
	}
	peer.ready.Store(true)
	if id, err := a.NewSession(ctx, nil); err != nil || id != "ready" || a.GetSessionModelState() == nil {
		t.Fatalf("retry: id=%q err=%v", id, err)
	}
}
