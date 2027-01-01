package engine

import (
	"context"
	"testing"
)

func TestQueueRunCallback_OnCommentUsesAdmittedRecipientAndSession(t *testing.T) {
	q := &fakeRunQueue{}
	cb := QueueRunCallback{Adapter: q, Primary: fakePrimary{id: "agent-primary"}}
	in := newQueueRunInput("primary", "this")
	in.OperationID = "task_comment:c-target"
	in.Payload = OnCommentPayload{
		CommentID:            "c-target",
		AuthorID:             "user-1",
		TargetAgentProfileID: "agent-selected",
		TargetSessionID:      "session-selected",
	}
	in.Action.QueueRun.Payload = nil

	if _, err := cb.Execute(context.Background(), in); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(q.calls) != 1 {
		t.Fatalf("expected 1 queue run call, got %d", len(q.calls))
	}
	got := q.calls[0]
	if got.AgentProfileID != "agent-selected" {
		t.Fatalf("agent_profile_id = %q, want admitted recipient agent-selected", got.AgentProfileID)
	}
	if got.Payload["target_session_id"] != "session-selected" {
		t.Fatalf("target_session_id = %v, want session-selected", got.Payload["target_session_id"])
	}
}
