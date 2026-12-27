package main

import (
	"context"
	"strings"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

func TestHandleDynamicFallbackDeliveryUsesCandidateModel(t *testing.T) {
	const sessionID acp.SessionId = "dynamic-fallback-delivery-test"

	agent := &mockAgent{}
	if _, err, handled := agent.handleDynamicFallbackDelivery(
		context.Background(), sessionID, "/other-command", modelFast,
	); handled || err != nil {
		t.Fatalf("unrelated prompt = handled %v, error %v; want unhandled without error", handled, err)
	}
	updater := newCapturingUpdater()
	agent.conn = updater
	composedPrompt := "Prepare the fallback delivery session.\n\n" +
		dynamicFallbackDeliveryPrompt + "\nPredecessor failure: the previous agent attempt failed."
	response, err, handled := agent.handleDynamicFallbackDelivery(
		context.Background(), sessionID, composedPrompt, modelSmart,
	)
	if !handled || err != nil || response.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("composed successor prompt = handled %v, error %v, response %+v; want handled success", handled, err, response)
	}

	_, err, handled = agent.handleDynamicFallbackDelivery(
		context.Background(), sessionID, dynamicFallbackDeliveryPrompt, modelFast,
	)
	if !handled {
		t.Fatal("mock-fast candidate did not handle the fallback fixture")
	}
	reqErr, ok := err.(*acp.RequestError)
	if !ok || !strings.Contains(reqErr.Message, "529 Overloaded") {
		t.Fatalf("mock-fast error = %#v, want the production 529 request error", err)
	}

	updater = newCapturingUpdater()
	agent.conn = updater
	response, err, handled = agent.handleDynamicFallbackDelivery(
		context.Background(), sessionID, dynamicFallbackDeliveryPrompt, modelSmart,
	)
	if !handled || err != nil {
		t.Fatalf("mock-smart successor = handled %v, error %v; want success", handled, err)
	}
	if response.StopReason != acp.StopReasonEndTurn {
		t.Fatalf("successor stop reason = %v, want end-turn", response.StopReason)
	}
	if got := updater.textMessages(); len(got) != 1 || got[0] != dynamicFallbackDeliveryResponse {
		t.Fatalf("successor text = %v, want [%q]", got, dynamicFallbackDeliveryResponse)
	}

	t.Setenv("E2E_MOCK_AGENT_REJECT_DYNAMIC_FALLBACK", "true")
	_, err, handled = agent.handleDynamicFallbackDelivery(
		context.Background(), sessionID, composedPrompt, modelSmart,
	)
	if !handled {
		t.Fatal("mock-smart successor did not handle rejected fallback fixture")
	}
	reqErr, ok = err.(*acp.RequestError)
	if !ok || reqErr.Message != "mock dynamic fallback prompt rejected by E2E fixture" {
		t.Fatalf("mock-smart rejection error = %#v, want E2E fallback prompt rejection", err)
	}
}

func TestMockAvailableCommandsAdvertisesDynamicFallbackDelivery(t *testing.T) {
	for _, command := range mockAvailableCommands() {
		if command.Name == "e2e:dynamic-fallback-delivery" {
			return
		}
	}
	t.Fatal("mockAvailableCommands does not advertise e2e:dynamic-fallback-delivery")
}
