package lifecycle

import (
	"context"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

// TestAdmissionRejectionReturnsUnsentSettlementError proves a prompt rejected
// before any transport write is classified as not sent, while preserving the
// settlement-fence cause that explains why admission was refused.
//
// @covers AC-PLATFORM-UNDELIVERED-PROMPT-001.1
func TestAdmissionRejectionReturnsUnsentSettlementError(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, func(f *dispatchCompletionFixture) {
		f.execution.promptLifecycleMu.Lock()
		f.execution.promptSettlementGeneration = 4
		f.execution.promptLifecycleMu.Unlock()
	}, nil)

	_, err := fixture.manager.PromptAgent(
		context.Background(), fixture.execution.ID, "successor prompt", nil, true,
	)

	require.Error(t, err)
	var notSent *agentctl.RequestNotSentError
	require.ErrorAs(t, err, &notSent, "a pre-write admission rejection is proven non-delivery")
	require.ErrorIs(t, err, ErrPromptSettlementPending,
		"the unsent error must preserve the fence cause")
}

func TestDeferredPromptAdmissionMarksPromptNotDispatched(t *testing.T) {
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	fixture.mock.handler = func(msg ws.Message) *ws.Message {
		if msg.Action != "agent.prompt" {
			return fixture.mock.defaultHandler(msg)
		}
		response, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
			"prompt admission deferred while an interaction is pending",
			map[string]interface{}{"kind": streams.PromptRefusalAdmissionDeferred})
		return response
	}

	_, err := fixture.manager.PromptAgent(
		context.Background(), fixture.execution.ID, "deferred prompt", nil, true,
	)

	require.ErrorIs(t, err, streams.ErrPromptAdmissionDeferred)
	require.ErrorIs(t, err, ErrPromptNotDispatched)
	var notSent *agentctl.RequestNotSentError
	require.ErrorAs(t, err, &notSent)
}
