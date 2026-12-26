package sqlite

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestAgentSubscriptionSettlementBlockersTrackActiveAndTerminalRows(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	subscription, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit subscription: %v", err)
	}
	blocked, err := repo.HasAgentSubscriptionSettlementBlocker(t.Context(), subscription.SubscriberSessionID)
	if err != nil || !blocked {
		t.Fatalf("active subscription blocker=%t err=%v, want blocked", blocked, err)
	}

	if _, changed, err := repo.EndAgentSubscription(
		t.Context(), subscription.ID, models.AgentSubscriptionEndUnsubscribed, "", "",
	); err != nil || !changed {
		t.Fatalf("end subscription changed=%t err=%v", changed, err)
	}
	blocked, err = repo.HasAgentSubscriptionSettlementBlocker(t.Context(), subscription.SubscriberSessionID)
	if err != nil || blocked {
		t.Fatalf("non-terminal ended row blocker=%t err=%v, want clear", blocked, err)
	}

	terminal, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(2, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit terminal subscription: %v", err)
	}
	ended, changed, err := repo.EndAgentSubscription(
		t.Context(), terminal.ID, models.AgentSubscriptionEndTargetEnded, "ended", "target-ended",
	)
	if err != nil || !changed {
		t.Fatalf("terminal end changed=%t err=%v", changed, err)
	}
	blocked, err = repo.HasAgentSubscriptionSettlementBlocker(t.Context(), terminal.SubscriberSessionID)
	if err != nil || !blocked {
		t.Fatalf("undelivered terminal blocker=%t err=%v, want blocked", blocked, err)
	}

	occurrenceID := ended.Occurrences["ended"].Pending.OccurrenceID
	cleared, err := repo.ClearAgentSubscriptionOccurrence(
		t.Context(), terminal.ID, "ended", occurrenceID,
	)
	if err != nil || !cleared {
		t.Fatalf("clear terminal occurrence cleared=%t err=%v", cleared, err)
	}
	blocked, err = repo.HasAgentSubscriptionSettlementBlocker(t.Context(), terminal.SubscriberSessionID)
	if err != nil || blocked {
		t.Fatalf("delivered terminal blocker=%t err=%v, want clear", blocked, err)
	}
}

func TestAgentSubscriptionsForReconciliationIncludesTerminalPendingRows(t *testing.T) {
	repo := newAgentSubscriptionTestRepo(t)
	active, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(1, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit active subscription: %v", err)
	}
	terminal, _, err := repo.AdmitAgentSubscription(
		t.Context(), testAgentSubscription(2, "failed"), 20,
	)
	if err != nil {
		t.Fatalf("admit terminal subscription: %v", err)
	}
	if _, _, err := repo.EndAgentSubscription(
		t.Context(), terminal.ID, models.AgentSubscriptionEndTargetEnded, "ended", "target-ended",
	); err != nil {
		t.Fatalf("end terminal subscription: %v", err)
	}

	rows, err := repo.ListAgentSubscriptionsForReconciliation(t.Context())
	if err != nil {
		t.Fatalf("list subscriptions for reconciliation: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != active.ID || rows[1].ID != terminal.ID {
		t.Fatalf("reconciliation rows = %+v, want active and terminal-pending rows", rows)
	}
}
