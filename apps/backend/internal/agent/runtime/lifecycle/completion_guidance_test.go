package lifecycle

import (
	"context"
	"testing"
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
