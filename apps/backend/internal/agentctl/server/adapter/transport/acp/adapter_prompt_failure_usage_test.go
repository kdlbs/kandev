package acp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
)

const failedUsageSessionID = "failed-usage-session"

type promptFailureUsageAgent struct {
	burstAgent
	conn             *sdk.AgentSideConnection
	failure          error
	emitUsage        bool
	disconnect       bool
	stderrDiagnostic bool
	adapter          *Adapter
	closeWire        func() error
}

func (a *promptFailureUsageAgent) NewSession(context.Context, sdk.NewSessionRequest) (sdk.NewSessionResponse, error) {
	return sdk.NewSessionResponse{SessionId: failedUsageSessionID}, nil
}

func (a *promptFailureUsageAgent) Prompt(ctx context.Context, _ sdk.PromptRequest) (sdk.PromptResponse, error) {
	if err := a.sendUsageUpdate(ctx); err != nil {
		return sdk.PromptResponse{}, err
	}
	if a.stderrDiagnostic {
		turn := a.adapter.currentPromptTurn()
		if turn == nil {
			return sdk.PromptResponse{}, errors.New("prompt turn was not registered")
		}
		turn.providerErrorCh <- openCodeStderrDiagnostic{
			SessionID: failedUsageSessionID,
			ProviderError: streams.ProviderError{
				Source:  streams.ProviderErrorSourceOpenCodeStderr,
				Message: "The provider rejected this prompt.", OccurredAt: time.Now().UTC(),
			},
		}
		<-ctx.Done()
		return sdk.PromptResponse{}, context.Cause(ctx)
	}
	if a.disconnect {
		_ = a.closeWire()
		return sdk.PromptResponse{}, errors.New("provider disconnected after usage update")
	}
	return sdk.PromptResponse{}, a.failure
}

func (a *promptFailureUsageAgent) sendUsageUpdate(ctx context.Context) error {
	if !a.emitUsage {
		return nil
	}
	const raw = `{"sessionId":"failed-usage-session","update":{"sessionUpdate":"usage_update","size":200000,"used":5000,"cost":{"amount":0.5,"currency":"USD"}}}`
	var notification sdk.SessionNotification
	if err := json.Unmarshal([]byte(raw), &notification); err != nil {
		return err
	}
	if err := a.conn.SessionUpdate(ctx, notification); err != nil {
		return err
	}
	if a.stderrDiagnostic || a.disconnect {
		// These failures bypass the SDK's response barrier. Wait for the
		// context window event to prove the adapter recorded the sample.
		return a.waitForUsageUpdate(ctx)
	}
	return nil
}

func (a *promptFailureUsageAgent) waitForUsageUpdate(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case event, ok := <-a.adapter.Updates():
			if !ok {
				return io.EOF
			}
			if event.Type == streams.EventTypeContextWindow && event.SessionID == failedUsageSessionID {
				return nil
			}
		}
	}
}

func newPromptFailureUsageFixture(t *testing.T, fake *promptFailureUsageAgent) *Adapter {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stderr"})
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	a := NewAdapter(&shared.Config{
		AgentID:           openCodeAgentID,
		WorkDir:           "/tmp/test",
		UsageAccountID:    "synthetic-opencode-account",
		UsageCounterEpoch: "synthetic-opencode-epoch",
	}, log)
	clientToAgentR, clientToAgentW := io.Pipe()
	agentToClientR, agentToClientW := io.Pipe()
	if err := a.Connect(clientToAgentW, agentToClientR); err != nil {
		t.Fatalf("connect adapter: %v", err)
	}
	fake.conn = sdk.NewAgentSideConnection(fake, agentToClientW, clientToAgentR)
	fake.adapter = a
	fake.closeWire = agentToClientW.Close
	t.Cleanup(func() {
		_ = a.Close()
		_ = clientToAgentW.Close()
		_ = clientToAgentR.Close()
		_ = agentToClientW.Close()
		_ = agentToClientR.Close()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Initialize(ctx); err != nil {
		t.Fatalf("initialize adapter: %v", err)
	}
	if _, err := a.NewSession(ctx, nil); err != nil {
		t.Fatalf("create session: %v", err)
	}
	return a
}

func TestPromptFailureCarriesUsage(t *testing.T) {
	for _, test := range []struct {
		name             string
		failure          error
		disconnect       bool
		stderrDiagnostic bool
	}{
		{name: "generic provider error", failure: genericPromptError("Internal error")},
		{name: "capacity provider error", failure: genericPromptError("Model capacity reached")},
		{name: "disconnect", disconnect: true},
		{name: "OpenCode stderr diagnostic", stderrDiagnostic: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fake := &promptFailureUsageAgent{
				failure: test.failure, emitUsage: true, disconnect: test.disconnect,
				stderrDiagnostic: test.stderrDiagnostic,
			}
			a := newPromptFailureUsageFixture(t, fake)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			err := a.Prompt(ctx, "prompt", nil, 31)
			if test.stderrDiagnostic {
				var diagnostic *providerPromptError
				if !errors.As(err, &diagnostic) || diagnostic.ProviderError.Source != streams.ProviderErrorSourceOpenCodeStderr {
					t.Fatalf("prompt error = %v, want correlated OpenCode stderr diagnostic", err)
				}
			}
			var usage *streams.PromptUsage
			if err != nil {
				var carrier interface{ PromptUsage() *streams.PromptUsage }
				if !errors.As(err, &carrier) {
					t.Fatalf("prompt error %v did not carry failed-turn usage", err)
				}
				usage = carrier.PromptUsage()
			} else {
				usage = waitForEventType(t, a, streams.EventTypeError).Usage
			}
			if usage == nil {
				t.Fatal("failed terminal has no usage")
			}
			if usage.ProviderReportedCostCumulativeSubcents != 5000 || !usage.ProviderReportedCostCumulativePresent {
				t.Fatalf("cumulative provider cost = %d, present %v; want 5000, true", usage.ProviderReportedCostCumulativeSubcents, usage.ProviderReportedCostCumulativePresent)
			}
			if usage.CounterKey == "" || usage.CounterMode != "cumulative" || usage.CostCurrency != "USD" {
				t.Fatalf("counter identity = %+v, want verified USD cumulative counter", usage)
			}
			if usage.InputTokens != 0 || usage.OutputTokens != 0 || usage.TotalTokens != 0 || usage.Estimated {
				t.Fatalf("failed terminal invented token usage: %+v", usage)
			}
		})
	}
}

func TestPromptFailureWithoutUsageDoesNotSynthesizeTokens(t *testing.T) {
	fake := &promptFailureUsageAgent{failure: genericPromptError("Internal error")}
	a := newPromptFailureUsageFixture(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := a.Prompt(ctx, "prompt", nil, 32); err != nil {
		t.Fatalf("prompt returned an error instead of a retained failure event: %v", err)
	}
	failure := waitForEventType(t, a, streams.EventTypeError)
	if failure.Usage != nil {
		t.Fatalf("failure without provider sample carried usage: %+v", failure.Usage)
	}
}

func TestFailedPromptUsagePreservesTypedResponseTokens(t *testing.T) {
	a := newAntigravityTestAdapter()
	defer func() { _ = a.Close() }()

	usage := a.promptUsageForTerminal("failed-typed-usage", &sdk.PromptResponse{
		Usage: &sdk.Usage{InputTokens: sdk.Ptr(40), OutputTokens: sdk.Ptr(8), TotalTokens: 48},
	}, true)
	if usage == nil || usage.InputTokens != 40 || usage.OutputTokens != 8 || usage.TotalTokens != 48 {
		t.Fatalf("failed terminal typed usage = %+v, want provider-reported 40/8/48", usage)
	}
	if usage.Estimated || usage.ProviderReportedCostPresent || usage.ProviderReportedCostCumulativePresent {
		t.Fatalf("failed terminal synthesized usage or cost: %+v", usage)
	}
}
