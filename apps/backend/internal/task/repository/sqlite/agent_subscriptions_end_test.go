package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestAgentSubscriptionEndClearsNonTerminalPendingOccurrences(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	subscription, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit subscription: %v", err)
	}
	pending, changed, err := repo.RecordOccurrence(
		t.Context(), subscription.ID, "failed", "failure-1",
	)
	if err != nil || !changed {
		t.Fatalf("record occurrence changed=%t err=%v", changed, err)
	}
	_, changed, err = repo.MarkOccurrenceQueued(
		t.Context(), subscription.ID, "failed", pending.Occurrences["failed"].Pending.OccurrenceID,
		"recipient-session", "queue-entry", pending.UpdatedAt,
	)
	if err != nil || !changed {
		t.Fatalf("queue occurrence changed=%t err=%v", changed, err)
	}

	ended, changed, err := repo.EndAgentSubscription(
		t.Context(), subscription.ID, models.AgentSubscriptionEndUnsubscribed, "", "",
	)
	if err != nil || !changed {
		t.Fatalf("end subscription changed=%t err=%v", changed, err)
	}
	if ended.Status != models.AgentSubscriptionStatusEnded ||
		ended.EndReason != models.AgentSubscriptionEndUnsubscribed ||
		ended.Occurrences["failed"].Pending != nil {
		t.Fatalf("non-terminal end retained pending work: %+v", ended)
	}
}

func TestAgentSubscriptionEndRecordsTerminalOccurrenceAtomically(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	subscription, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit subscription: %v", err)
	}

	ended, changed, err := repo.EndAgentSubscription(
		t.Context(), subscription.ID, models.AgentSubscriptionEndTargetEnded, "ended", "session-closed",
	)
	if err != nil || !changed {
		t.Fatalf("terminal end changed=%t err=%v", changed, err)
	}
	pending := ended.Occurrences["ended"].Pending
	if ended.Status != models.AgentSubscriptionStatusEnded ||
		ended.EndReason != models.AgentSubscriptionEndTargetEnded ||
		ended.Occurrences["ended"].LastKey != "session-closed" ||
		pending == nil || pending.State != models.AgentSubscriptionPendingStatePending ||
		!pending.Terminal || pending.OccurrenceID != subscription.ID+":ended:session-closed" {
		t.Fatalf("terminal end occurrence = %+v", ended)
	}

	replay, changed, err := repo.EndAgentSubscription(
		t.Context(), subscription.ID, models.AgentSubscriptionEndTargetEnded, "ended", "session-closed",
	)
	if err != nil || changed || replay.Revision != ended.Revision {
		t.Fatalf("duplicate terminal end changed=%t err=%v revision=%d want=%d",
			changed, err, replay.Revision, ended.Revision)
	}
}
