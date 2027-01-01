package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) MarkOccurrenceQueued(
	ctx context.Context,
	subscriptionID, event, occurrenceID, recipientSessionID, entryID string,
	queuedAt time.Time,
) (*models.AgentSubscription, bool, error) {
	if err := validateAgentSubscriptionQueueIdentity(
		subscriptionID, event, occurrenceID, recipientSessionID, entryID,
	); err != nil {
		return nil, false, err
	}
	if queuedAt.IsZero() {
		queuedAt = r.nowUTC()
	} else {
		queuedAt = queuedAt.UTC()
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	subscription, err := getAgentSubscriptionForUpdate(ctx, tx, r.db, subscriptionID)
	if err != nil {
		return nil, false, err
	}
	occurrence, ok := subscription.Occurrences[event]
	if !ok || occurrence.Pending == nil ||
		occurrence.Pending.OccurrenceID != occurrenceID ||
		occurrence.Pending.State != models.AgentSubscriptionPendingStatePending {
		return subscription, false, nil
	}
	if subscription.Status != models.AgentSubscriptionStatusActive && !occurrence.Pending.Terminal {
		return subscription, false, nil
	}
	occurrence.Pending.State = models.AgentSubscriptionPendingStateQueued
	occurrence.Pending.RecipientSessionID = recipientSessionID
	occurrence.Pending.EntryID = entryID
	subscription.Occurrences[event] = occurrence
	subscription.LastEvent = event
	subscription.LastWakeAt = &queuedAt
	subscription.LastRecipientSessionID = recipientSessionID
	subscription.WakeCount++
	if err := updateAgentSubscriptionOccurrences(ctx, tx, subscription, queuedAt, true); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return subscription, true, nil
}

func validateAgentSubscriptionQueueIdentity(
	subscriptionID, event, occurrenceID, recipientSessionID, entryID string,
) error {
	if subscriptionID == "" || event == "" || occurrenceID == "" ||
		recipientSessionID == "" || entryID == "" {
		return fmt.Errorf("queued subscription occurrence identity is required")
	}
	return nil
}
