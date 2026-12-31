package sqlite

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
)

// ClearAgentSubscriptionQueuedOccurrence clears only the queued entry that
// still owns the pending occurrence.
func (r *Repository) ClearAgentSubscriptionQueuedOccurrence(
	ctx context.Context,
	subscriptionID, event string,
	expected models.AgentSubscriptionPendingOccurrence,
) (bool, error) {
	if subscriptionID == "" || event == "" || expected.OccurrenceID == "" ||
		expected.State != models.AgentSubscriptionPendingStateQueued ||
		expected.EntryID == "" || expected.RecipientSessionID == "" {
		return false, fmt.Errorf("queued subscription occurrence identity is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	subscription, err := getAgentSubscriptionForUpdate(ctx, tx, r.db, subscriptionID)
	if err != nil {
		return false, err
	}
	occurrence, ok := subscription.Occurrences[event]
	if !ok || !matchesQueuedSubscriptionOccurrence(occurrence.Pending, expected) {
		return false, nil
	}
	occurrence.Pending = nil
	subscription.Occurrences[event] = occurrence
	if err := updateAgentSubscriptionOccurrences(ctx, tx, subscription, r.nowUTC(), false); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func matchesQueuedSubscriptionOccurrence(
	pending *models.AgentSubscriptionPendingOccurrence,
	expected models.AgentSubscriptionPendingOccurrence,
) bool {
	return pending != nil &&
		pending.OccurrenceID == expected.OccurrenceID &&
		pending.State == models.AgentSubscriptionPendingStateQueued &&
		pending.EntryID == expected.EntryID &&
		pending.RecipientSessionID == expected.RecipientSessionID &&
		pending.Terminal == expected.Terminal
}

// ListAgentSubscriptionRecoveryPage bounds both reads and per-pass memory, even
// when there are no pending wakes and the evaluator is rebuilding current state.
func (r *Repository) ListAgentSubscriptionRecoveryPage(ctx context.Context, after string, limit int, reevaluate bool) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
 SELECT * FROM agent_subscriptions WHERE id > ? AND (
   (status = 'active' AND ?) OR occurrences LIKE '%"pending":{%'
 ) ORDER BY id LIMIT ?`), after, reevaluate, limit)
}

// SetAgentSubscriptionRetry compares the snapshot that failed, including the
// exact queue identity when reserved. A newer occurrence owns its own schedule.
func (r *Repository) SetAgentSubscriptionRetry(ctx context.Context, id, event string, revision int64, expected models.AgentSubscriptionPendingOccurrence) (*models.AgentSubscription, bool, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := getAgentSubscriptionForUpdate(ctx, tx, r.db, id)
	if err != nil {
		return nil, false, err
	}
	occurrence, ok := row.Occurrences[event]
	if !ok || row.Revision != revision || !matchesAgentSubscriptionRetry(row, event, occurrence, expected) {
		return row, false, nil
	}
	occurrence.Pending = &expected
	row.Occurrences[event] = occurrence
	if err := updateAgentSubscriptionOccurrences(ctx, tx, row, r.nowUTC(), false); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return row, true, nil
}

// ReopenAgentSubscriptionQueueOccurrence makes an undelivered occurrence
// eligible again after its exact retained queue entry has disappeared.
func (r *Repository) ReopenAgentSubscriptionQueueOccurrence(
	ctx context.Context,
	id, event string,
	expected models.AgentSubscriptionPendingOccurrence,
) (*models.AgentSubscription, bool, error) {
	if !validAgentSubscriptionQueueOccurrenceIdentity(id, event, expected) {
		return nil, false, fmt.Errorf("queued subscription occurrence identity is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := getAgentSubscriptionForUpdate(ctx, tx, r.db, id)
	if err != nil {
		return nil, false, err
	}
	occurrence, ok := row.Occurrences[event]
	if !ok || !agentSubscriptionQueueOccurrenceCanReopen(row, event, occurrence, expected) {
		return row, false, nil
	}
	reopened := expected
	if occurrence.Pending != nil {
		reopened = *occurrence.Pending
	}
	reopened.State = models.AgentSubscriptionPendingStatePending
	reopened.EntryID = ""
	reopened.RecipientSessionID = ""
	occurrence.Pending = &reopened
	row.Occurrences[event] = occurrence
	if err := updateAgentSubscriptionOccurrences(ctx, tx, row, r.nowUTC(), false); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return row, true, nil
}

func validAgentSubscriptionQueueOccurrenceIdentity(
	id, event string,
	expected models.AgentSubscriptionPendingOccurrence,
) bool {
	return id != "" && event != "" && expected.OccurrenceID != "" &&
		expected.EntryID != "" && expected.RecipientSessionID != "" &&
		expected.State == models.AgentSubscriptionPendingStateQueued
}

func agentSubscriptionQueueOccurrenceCanReopen(
	row *models.AgentSubscription,
	event string,
	occurrence models.AgentSubscriptionOccurrence,
	expected models.AgentSubscriptionPendingOccurrence,
) bool {
	if !occurrence.IsCurrentOccurrenceID(row.ID, event, expected.OccurrenceID) ||
		!agentSubscriptionQueueOccurrenceEligible(row, expected.Terminal) {
		return false
	}
	pending := occurrence.Pending
	return pending == nil || pending.OccurrenceID == expected.OccurrenceID &&
		pending.State == models.AgentSubscriptionPendingStateQueued &&
		pending.EntryID == expected.EntryID &&
		pending.RecipientSessionID == expected.RecipientSessionID &&
		pending.Terminal == expected.Terminal
}

func agentSubscriptionQueueOccurrenceEligible(
	row *models.AgentSubscription,
	terminal bool,
) bool {
	if terminal {
		return row.Status == models.AgentSubscriptionStatusEnded &&
			row.EndReason == models.AgentSubscriptionEndTargetEnded
	}
	return row.Status == models.AgentSubscriptionStatusActive
}

func matchesAgentSubscriptionRetry(row *models.AgentSubscription, event string, occurrence models.AgentSubscriptionOccurrence, expected models.AgentSubscriptionPendingOccurrence) bool {
	if !occurrence.IsCurrentOccurrenceID(row.ID, event, expected.OccurrenceID) {
		return false
	}
	if expected.Terminal {
		if row.Status != models.AgentSubscriptionStatusEnded || row.EndReason != models.AgentSubscriptionEndTargetEnded {
			return false
		}
	} else if row.Status != models.AgentSubscriptionStatusActive {
		return false
	}
	if pending := occurrence.Pending; pending != nil {
		return pending.OccurrenceID == expected.OccurrenceID && pending.State == expected.State &&
			pending.EntryID == expected.EntryID && pending.RecipientSessionID == expected.RecipientSessionID && pending.Terminal == expected.Terminal
	}
	// An unaccepted queue reservation can still exist after the earlier guard
	// cleared its marker. It retains the original queue and occurrence identities.
	return expected.State == models.AgentSubscriptionPendingStateQueued && expected.EntryID != "" && expected.RetryAttempt > 0
}
