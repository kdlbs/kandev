package service

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/events"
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

// @covers AC-TASKS-CARD-LATEST-MESSAGE-001.1
func TestReconcileLeavesSummariesAloneWhenLatestMessagesAreOff(t *testing.T) {
	f := newUnreadRepairFixture(t)
	f.addMessage(t, "m1")
	if got := f.reconcile(t, nil); got == nil || got.LatestMessage != nil {
		t.Fatalf("summary = %+v, want one without a latest message", got)
	}
}
