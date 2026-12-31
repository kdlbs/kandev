package service

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/statussummary"
)

func (f *unreadRepairFixture) publishedSummaries() int {
	count := 0
	for _, event := range f.eventBus.GetPublishedEvents() {
		if event.Type == events.TaskStatusSummaryUpdated {
			count++
		}
	}
	return count
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.5
func TestReconcileShowsTheLatestMessageOfExistingTasks(t *testing.T) {
	f := newUnreadRepairFixture(t)
	f.repo.SetLatestMessageEnabled(true)
	f.addMessage(t, "m1")
	stored := f.storeSummary(t, statussummary.TaskStatusSummary{Revision: 4, UpdatedAt: time.Now().UTC(), QueuedPromptCount: 2})

	first := f.reconcile(t, map[string]*statussummary.TaskStatusSummary{f.task.ID: stored})
	if first.LatestMessage == nil || first.LatestMessage.Preview != "output" || first.LatestMessage.MessageID != "m1" {
		t.Fatalf("latest message = %+v", first.LatestMessage)
	}
	if first.Revision <= stored.Revision || first.QueuedPromptCount != 2 {
		t.Fatalf("repair must be a newer revision that keeps other fields: %+v", first)
	}
	published := f.publishedSummaries()
	second := f.reconcile(t, map[string]*statussummary.TaskStatusSummary{f.task.ID: first})
	if second.Revision != first.Revision || f.publishedSummaries() != published {
		t.Fatalf("an unchanged message was written again: revision %d to %d", first.Revision, second.Revision)
	}
}

func TestReconcileBuildsMissingSummariesWithTheLatestMessage(t *testing.T) {
	f := newUnreadRepairFixture(t)
	f.repo.SetLatestMessageEnabled(true)
	f.addMessage(t, "m1")
	got := f.reconcile(t, nil)
	if got == nil || got.Revision != 1 || got.LatestMessage == nil || got.LatestMessage.MessageID != "m1" {
		t.Fatalf("rebuilt summary = %+v", got)
	}
}

func TestReconcileRefreshesPendingActionBeforeRepairingLatestMessage(t *testing.T) {
	f := newUnreadRepairFixture(t)
	f.repo.SetLatestMessageEnabled(true)
	ctx := context.Background()
	questionAt := f.clock.Add(time.Second)
	question := &models.Message{
		ID: "question", TaskSessionID: unreadRepairSessionID, TaskID: f.task.ID,
		TurnID: unreadRepairTurnID, AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeClarificationRequest, Content: "Which region?",
		Metadata: map[string]interface{}{
			"pending_id": "pending-1", "question_index": 0, "status": "pending",
		},
		CreatedAt: questionAt, UpdatedAt: questionAt,
	}
	if err := f.repo.CreateMessage(ctx, question); err != nil {
		t.Fatalf("create question: %v", err)
	}
	intro := &models.Message{
		ID: "intro", TaskSessionID: unreadRepairSessionID, TaskID: f.task.ID,
		TurnID: unreadRepairTurnID, AuthorType: models.MessageAuthorAgent,
		Type: models.MessageTypeMessage, Content: "I need one detail.",
		CreatedAt: questionAt.Add(time.Second), UpdatedAt: questionAt.Add(time.Second),
	}
	if err := f.repo.CreateMessage(ctx, intro); err != nil {
		t.Fatalf("create introduction: %v", err)
	}
	initial, err := f.svc.loadSummaryLatestMessages(ctx, []string{f.task.ID})
	if err != nil {
		t.Fatalf("load initial messages: %v", err)
	}
	current := f.storeSummary(t, statussummary.TaskStatusSummary{
		Revision: 1, UpdatedAt: questionAt,
		LatestMessage: &statussummary.LatestMessageSummary{
			SessionID: unreadRepairSessionID, MessageID: "previous", CreatedAt: questionAt.Add(-time.Second), Preview: "Previous text",
		},
	})
	answered, err := f.repo.GetMessage(ctx, question.ID)
	if err != nil {
		t.Fatalf("read question: %v", err)
	}
	answered.Metadata["status"] = "answered"
	answered.UpdatedAt = questionAt.Add(2 * time.Second)
	if err := f.repo.UpdateMessage(ctx, answered); err != nil {
		t.Fatalf("answer question: %v", err)
	}
	f.svc.messages = &authoritativePendingMessageRepository{
		MessageRepository: f.repo,
		actions:           map[string]models.TaskPendingAction{},
	}
	got, err := f.svc.reconcileSummaryLatestMessage(ctx, f.task, current,
		map[string]string{unreadRepairSessionID: string(models.TaskPendingActionClarification)}, initial[f.task.ID])
	if err != nil {
		t.Fatalf("repair latest message: %v", err)
	}
	if got.LatestMessage == nil || got.LatestMessage.MessageID != "intro" {
		t.Fatalf("repaired preview = %+v, want text after the answered question", got.LatestMessage)
	}
}

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
func TestReconcileLeavesSummariesAloneWhenLatestMessagesAreOff(t *testing.T) {
	f := newUnreadRepairFixture(t)
	f.addMessage(t, "m1")
	if got := f.reconcile(t, nil); got == nil || got.LatestMessage != nil {
		t.Fatalf("summary = %+v, want one without a latest message", got)
	}
}
