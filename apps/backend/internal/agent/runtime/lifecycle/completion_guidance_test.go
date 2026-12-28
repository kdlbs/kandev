package lifecycle

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestCompletionPolicyDispatch(t *testing.T) {
	sm := &SessionManager{}
	e := &AgentExecution{TaskID: "task", SessionID: "session"}
	mode := "review"
	sm.completionGuidance = func(_ context.Context, task, session, turn string) string {
		if task != "task" || session != "session" {
			t.Fatal("wrong dispatch binding")
		}
		return mode
	}
	for _, mode = range []string{"review", "repair", "analysis"} {
		if got := sm.withCompletionGuidance(t.Context(), e, "follow up"); got != mode+"\n\nfollow up" {
			t.Fatal(got)
		}
	}
	for _, cmd := range []string{"/model x", "/compact", "  /plan"} {
		if got := sm.withCompletionGuidance(t.Context(), e, cmd); got != cmd {
			t.Fatalf("command changed: %q", got)
		}
	}
	const pathPrompt = "/root/app/main.go fails to build"
	if got := sm.withCompletionGuidance(t.Context(), e, pathPrompt); got != "analysis\n\n"+pathPrompt {
		t.Fatalf("absolute path prompt lost workflow guidance: %q", got)
	}
	e.IsPassthrough = true
	if got := sm.withCompletionGuidance(t.Context(), e, "follow up"); got != "follow up" {
		t.Fatal(got)
	}
}

func TestCompletionGuidanceCommandFrames(t *testing.T) {
	h := newSteerHarness(t)
	h.mgr.SetCompletionGuidance(func(context.Context, string, string, string) string { return "guidance" })
	sm := h.mgr.sessionManager
	if err := sm.callAgentctlPrompt(h.ctx, h.exec, "/model mock-smart", nil, 1, false, ""); err != nil {
		t.Fatal(err)
	}
	if got := h.probe.next(t); got.text != "/model mock-smart" {
		t.Fatal(got)
	}
	done := h.startForegroundTurn(t, 1)
	_, err := sm.SendPromptSteerWithDispatchCallback(h.ctx, h.exec, "/compact", false, nil, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.probe.next(t); got.text != "/compact" || !got.steer {
		t.Fatal(got)
	}
	h.mgr.handleAgentEvent(h.exec, streams.AgentEvent{Type: streams.EventTypeComplete, PromptGeneration: 1, Data: map[string]any{"stop_reason": "end_turn"}})
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
