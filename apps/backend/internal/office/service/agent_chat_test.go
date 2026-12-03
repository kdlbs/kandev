package service_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/service"
)

func TestOfficeAgentChatReplyAndFollowUp(t *testing.T) {
	svc, eb := newTestServiceWithBus(t)
	ctx := context.Background()
	svc.ExecSQL(t, "INSERT INTO workspaces(id,office_workflow_id) VALUES('chat-ws','office-flow')")
	repo := svc.RepoForTest()
	first, err := repo.SaveAgentChatMessage(ctx, "chat-ws", "lead", "owner", "first", "Where are we?", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"other", "lead", "lead"} {
		event := bus.NewEvent(events.AgentTurnMessageSaved, "orchestrator", map[string]string{
			"task_id": first.TaskID, "session_id": "session", "turn_id": "turn", "agent_text": "Testing patrol.", "agent_profile_id": actor,
		})
		if err := eb.Publish(ctx, events.AgentTurnMessageSaved, event); err != nil {
			t.Fatal(err)
		}
	}
	// Give the earlier turn a distinct timestamp on platforms with coarse clocks.
	svc.ExecSQL(t, "UPDATE task_comments SET created_at='2025-01-01 10:00:00' WHERE author_type='user'")
	svc.ExecSQL(t, "UPDATE task_comments SET created_at='2025-01-01 10:00:01' WHERE author_type='agent'")
	follow, err := repo.SaveAgentChatMessage(ctx, "chat-ws", "lead", "owner", "second", "Which patrol?", "")
	if err != nil {
		t.Fatal(err)
	}
	page, err := repo.AgentChatHistory(ctx, "chat-ws", "lead", "")
	if err != nil || len(page.Messages) != 3 || page.Messages[1].AuthorID != "lead" {
		t.Fatalf("transcript %+v, %v", page, err)
	}
	pc := service.BuildPromptContextForTest(svc, ctx, service.RunReasonTaskComment, fmt.Sprintf(`{"task_id":%q,"comment_id":%q}`, follow.TaskID, follow.ID))
	prompt := service.BuildPrompt(pc)
	for _, want := range []string{"Where are we?", "Testing patrol.", "Which patrol?"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q in prompt: %s", want, prompt)
		}
	}
}
