package orchestrator

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

func reasoningPayload(fixture unclassifiedWorkflowFenceFixture, executionID string, generation uint64) *lifecycle.AgentStreamEventPayload {
	return &lifecycle.AgentStreamEventPayload{
		TaskID: fixture.taskID, SessionID: fixture.sessionID, ExecutionID: executionID,
		OwnerKind: lifecycle.ExecutionOwnerTask,
		Data: &lifecycle.AgentStreamEventData{
			Type: string(streams.EventTypeReasoning), PromptGeneration: generation,
			Text: "thinking through the answer",
		},
	}
}

func contextLengthFailurePayload(fixture unclassifiedWorkflowFenceFixture, executionID string, generation uint64) *lifecycle.AgentStreamEventPayload {
	message := "Error: maximum context length is 8192 tokens"
	return &lifecycle.AgentStreamEventPayload{
		TaskID: fixture.taskID, SessionID: fixture.sessionID, ExecutionID: executionID,
		AgentType: "provider-x", OwnerKind: lifecycle.ExecutionOwnerTask,
		Data: &lifecycle.AgentStreamEventData{
			Type: agentEventError, PromptGeneration: generation, Error: message,
			ProviderError: &streams.ProviderError{
				Source: streams.ProviderErrorSourceACPPrompt, ProviderID: "provider-x",
				Message: message, DiagnosticIdentityComplete: true, OccurredAt: time.Now().UTC(),
			},
		},
	}
}

// A normal end_turn with only reasoning has no answer, plan, or tool activity,
// so it counts as an empty turn. Reasoning must not clear the streak it builds.
func TestReasoningOnlyEndTurnCountsAsEmptyTurn(t *testing.T) {
	fixture := newUnclassifiedWorkflowFenceFixture(t, false, false)
	defer fixture.svc.stopDynamicSuccessorWorkers()

	beginEmptyTurnPrompt(fixture, "execution-one", 1)
	fixture.svc.handleAgentStreamEvent(fixture.ctx, reasoningPayload(fixture, "execution-one", 1))
	fixture.svc.handleAgentStreamEvent(fixture.ctx, emptyTurnCompletePayload(fixture, "execution-one", 1, endTurnData()))

	status, candidate, generation, streak := loadEmptyTurnPolicy(t, fixture)
	if status != "action_required" || candidate != "candidate-a" || generation != 1 {
		t.Fatalf("route after first reasoning-only turn = %s/%s/%d, want action_required/candidate-a/1", status, candidate, generation)
	}
	if streak == nil || streak.Count != 1 {
		t.Fatalf("streak after first reasoning-only turn = %+v, want count 1", streak)
	}

	fixture.resume(t, "execution-two")
	fixture.persistRunningExecution(t, "execution-two")
	beginEmptyTurnPrompt(fixture, "execution-two", 2)
	fixture.svc.handleAgentStreamEvent(fixture.ctx, reasoningPayload(fixture, "execution-two", 2))
	fixture.svc.handleAgentStreamEvent(fixture.ctx, emptyTurnCompletePayload(fixture, "execution-two", 2, endTurnData()))

	_, candidate, generation, _ = loadEmptyTurnPolicy(t, fixture)
	if candidate != "candidate-b" || generation != 2 {
		t.Fatalf("route after threshold reasoning-only turn = %s/%d, want candidate-b/2", candidate, generation)
	}
}

// Reasoning observed before a provider failure is still output for that
// failure origin, so the otherwise-eligible failure must not count for replay.
func TestReasoningBeforeProviderFailureVetoesReplay(t *testing.T) {
	fixture := newUnclassifiedWorkflowFenceFixture(t, false, false)
	defer fixture.svc.stopDynamicSuccessorWorkers()

	beginEmptyTurnPrompt(fixture, "execution-one", 1)
	fixture.svc.handleAgentStreamEvent(fixture.ctx, reasoningPayload(fixture, "execution-one", 1))
	fixture.svc.handleAgentErrorEvent(fixture.ctx, contextLengthFailurePayload(fixture, "execution-one", 1))

	_, candidate, generation, streak := loadEmptyTurnPolicy(t, fixture)
	if candidate != "candidate-a" || generation != 1 {
		t.Fatalf("route after reasoning then failure = %s/%d, want candidate-a/1", candidate, generation)
	}
	if streak != nil && streak.Count != 0 {
		t.Fatalf("streak after reasoning then failure = %+v, want none", streak)
	}
	if len(fixture.agentManager.startAgentProcessCalls) != 0 {
		t.Fatalf("successor launches after reasoning then failure = %d, want none", len(fixture.agentManager.startAgentProcessCalls))
	}
}

// Control for TestReasoningBeforeProviderFailureVetoesReplay: the same failure
// without reasoning is eligible, so the veto above is what suppresses it.
func TestContextLengthFailureWithoutReasoningCountsForReplay(t *testing.T) {
	fixture := newUnclassifiedWorkflowFenceFixture(t, false, false)
	defer fixture.svc.stopDynamicSuccessorWorkers()

	beginEmptyTurnPrompt(fixture, "execution-one", 1)
	fixture.svc.handleAgentErrorEvent(fixture.ctx, contextLengthFailurePayload(fixture, "execution-one", 1))

	if _, _, _, streak := loadEmptyTurnPolicy(t, fixture); streak == nil || streak.Count != 1 {
		t.Fatalf("streak after failure without reasoning = %+v, want count 1", streak)
	}
}
