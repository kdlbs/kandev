package utility

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
	"go.uber.org/zap"
)

type zcodeProbePeer struct {
	gatewayProbeAgent
	method   string
	local    bool
	multiple bool
	prompted atomic.Bool
}

func (p *zcodeProbePeer) Initialize(_ context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{ProtocolVersion: req.ProtocolVersion, AuthMethods: []acp.AuthMethod{
		{Agent: &acp.AuthMethodAgent{Id: acp.AuthMethodId(p.method), Name: "ZCode"}},
	}}, nil
}

func (p *zcodeProbePeer) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	provider := "builtin:bigmodel-coding-plan"
	if p.local {
		provider = "local"
	}
	opts := probeModelConfigOptions(provider + `\GLM-5.3`)
	if p.multiple {
		choices := opts[0].Select.Options.Ungrouped
		*choices = append(*choices, acp.SessionConfigSelectOption{Value: "local-model", Name: "Local"})
	}
	opts[0].Select.Meta = map[string]any{"zcode": map[string]any{"currentProviderId": provider}}
	return acp.NewSessionResponse{SessionId: "probe", ConfigOptions: opts}, nil
}

func (p *zcodeProbePeer) Prompt(context.Context, acp.PromptRequest) (acp.PromptResponse, error) {
	p.prompted.Store(true)
	return acp.PromptResponse{}, nil
}

// @covers AC-AGENTS-ZCODE-001.2 AC-AGENTS-ZCODE-002.4
func TestZCodeUtilityReadiness(t *testing.T) {
	const agent, credentials = "zcode-acp", "zcode-credentials"
	for _, tc := range []struct {
		name, id, method       string
		authErr                error
		wantCheck, wantSession bool
	}{
		{"missing", agent, credentials, acp.NewAuthRequired("private detail"), true, false},
		{"mixed", agent, credentials, acp.NewAuthRequired(nil), false, true},
		{"local", agent, credentials, acp.NewAuthRequired(nil), false, true},
		{"configured", agent, credentials, nil, true, true},
		{"other agent", "codex-acp", credentials, acp.NewAuthRequired(nil), false, true},
		{"other method", agent, "interactive", acp.NewAuthRequired(nil), false, true},
		{"unsupported", agent, credentials, acp.NewMethodNotFound("authenticate"), true, true},
		{"broken", agent, credentials, errors.New("failure"), true, false},
	} {
		for _, op := range []string{"probe", "inference"} {
			t.Run(tc.name+"/"+op, func(t *testing.T) {
				peer := &zcodeProbePeer{method: tc.method, local: tc.name == "local", multiple: tc.name == "mixed"}
				peer.authErr = tc.authErr
				in, out := gatewayPipes(t, peer)
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				e := NewACPInferenceExecutor(zap.NewNop())
				var err error
				if op == "probe" {
					var resp *ProbeResponse
					resp, err = e.probeACPSessionWithContext(ctx, in, out, t.TempDir(), tc.id, "", "", nil, nil)
					var auth *probeAuthRequiredError
					if errors.As(err, &auth) != (tc.name == "missing") {
						t.Fatalf("unexpected auth status: %v", err)
					}
					if auth != nil && (resp == nil || resp.Success || resp.FailureCode != ProbeFailureAuthenticationRequired || len(resp.Models) != 0) {
						t.Fatalf("unexpected auth failure: %+v", resp)
					}
				} else {
					_, err = e.executeACPSession(ctx, in, out, t.TempDir(), tc.id, "hello", "", nil, "", nil, nil, nil)
				}
				if (err == nil) != tc.wantSession || (op == "inference" && peer.prompted.Load() != tc.wantSession) {
					t.Fatalf("prompted=%v err=%v", peer.prompted.Load(), err)
				}
				if err != nil && strings.Contains(err.Error(), "private detail") {
					t.Fatal("provider detail leaked")
				}
				req, seen := peer.authSnapshot()
				if seen != tc.wantCheck || (seen && req.MethodId != credentials) {
					t.Fatalf("authenticate=%v method=%q", seen, req.MethodId)
				}
			})
		}
	}
}
