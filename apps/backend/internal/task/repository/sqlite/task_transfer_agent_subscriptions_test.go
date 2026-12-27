package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestTransferTaskEndsAgentSubscriptions(t *testing.T) {
	repo, task := seedTaskTransferFixture(t)
	ctx := context.Background()
	for _, pair := range [][2]string{{"other-task", "other-session"}, {"other-subscriber-task", "other-subscriber-session"}} {
		if err := repo.CreateTask(ctx, &models.Task{ID: pair[0], WorkspaceID: "ws-source", WorkflowID: "wf-source", Title: pair[0], Priority: "medium"}); err != nil {
			t.Fatal(err)
		}
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: pair[1], TaskID: pair[0], State: models.TaskSessionStateRunning}); err != nil {
			t.Fatal(err)
		}
	}
	subscriber := &models.AgentSubscription{
		WorkspaceID:         "ws-source",
		SubscriberTaskID:    task.ID,
		SubscriberSessionID: "session-running",
		TargetKind:          models.AgentSubscriptionTargetSession,
		TargetKey:           "session:other-session",
		TargetTaskID:        "other-task",
		TargetSessionID:     "other-session",
		Events:              []string{"failed"},
		Status:              models.AgentSubscriptionStatusActive,
	}
	target := &models.AgentSubscription{
		WorkspaceID:         "ws-source",
		SubscriberTaskID:    "other-subscriber-task",
		SubscriberSessionID: "other-subscriber-session",
		TargetKind:          models.AgentSubscriptionTargetTask,
		TargetKey:           "task:" + task.ID,
		TargetTaskID:        task.ID,
		Events:              []string{"settled"},
		Status:              models.AgentSubscriptionStatusActive,
	}
	for _, row := range []*models.AgentSubscription{subscriber, target} {
		if _, _, err := repo.AdmitAgentSubscription(ctx, row, 20); err != nil {
			t.Fatalf("admit subscription for task %s: %v", row.SubscriberTaskID, err)
		}
		event := row.Events[0]
		recorded, changed, err := repo.RecordOccurrence(ctx, row.ID, event, "transfer-pending")
		if err != nil || !changed {
			t.Fatalf("record transfer occurrence for %s: changed=%v err=%v", row.ID, changed, err)
		}
		pending := recorded.Occurrences[event].Pending
		if pending == nil {
			t.Fatalf("subscription %s has no pending occurrence", row.ID)
		}
		if _, changed, err := repo.MarkOccurrenceQueued(
			ctx, row.ID, event, pending.OccurrenceID, row.SubscriberSessionID,
			"entry-"+row.ID, time.Now().UTC(),
		); err != nil || !changed {
			t.Fatalf("mark transfer occurrence queued for %s: changed=%v err=%v", row.ID, changed, err)
		}
	}

	receipt, err := repo.TransferTask(ctx, taskTransferCommand(task))
	if err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	for _, row := range []*models.AgentSubscription{subscriber, target} {
		stored, err := repo.GetAgentSubscription(ctx, row.ID)
		if err != nil {
			t.Fatalf("load subscription %s: %v", row.ID, err)
		}
		if stored.Status != models.AgentSubscriptionStatusEnded ||
			stored.EndReason != models.AgentSubscriptionEndTaskTransferred {
			t.Errorf("subscription %s after transfer = status %q reason %q",
				row.ID, stored.Status, stored.EndReason)
		}
		if pending := stored.Occurrences[row.Events[0]].Pending; pending != nil {
			t.Errorf("subscription %s retained pending occurrence after transfer: %+v", row.ID, pending)
		}
		var transferRow *models.TaskTransferAgentSubscriptionReceipt
		for i := range receipt.AgentSubscriptions {
			if receipt.AgentSubscriptions[i].ID == row.ID {
				transferRow = &receipt.AgentSubscriptions[i]
				break
			}
		}
		if transferRow == nil {
			t.Errorf("subscription %s missing from transfer receipt", row.ID)
			continue
		}
		if transferRow.Status != models.AgentSubscriptionStatusEnded ||
			transferRow.EndReason != models.AgentSubscriptionEndTaskTransferred {
			t.Errorf("subscription %s transfer receipt = status %q reason %q",
				row.ID, transferRow.Status, transferRow.EndReason)
		}
		if len(transferRow.Pending) != 1 ||
			transferRow.Pending[0].EntryID != "entry-"+row.ID ||
			transferRow.Pending[0].RecipientSessionID != row.SubscriberSessionID {
			t.Errorf("subscription %s transfer receipt lacks cleanup entry: %+v",
				row.ID, transferRow.Pending)
		}
	}
}
