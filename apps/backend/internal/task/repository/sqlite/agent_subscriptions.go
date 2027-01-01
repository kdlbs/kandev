package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const agentSubscriptionAdmissionLock = "agent-subscription-admission:"

type agentSubscriptionRow struct {
	ID                     string       `db:"id"`
	WorkspaceID            string       `db:"workspace_id"`
	SubscriberTaskID       string       `db:"subscriber_task_id"`
	SubscriberSessionID    string       `db:"subscriber_session_id"`
	TargetKind             string       `db:"target_kind"`
	TargetKey              string       `db:"target_key"`
	TargetTaskID           string       `db:"target_task_id"`
	TargetSessionID        string       `db:"target_session_id"`
	TargetURL              string       `db:"target_url"`
	TargetLabel            string       `db:"target_label"`
	TargetRef              string       `db:"target_ref"`
	PluginInstallationID   string       `db:"plugin_installation_id"`
	Events                 string       `db:"events"`
	Mode                   string       `db:"mode"`
	Status                 string       `db:"status"`
	EndReason              string       `db:"end_reason"`
	Occurrences            string       `db:"occurrences"`
	Revision               int64        `db:"revision"`
	LastEvent              string       `db:"last_event"`
	LastWakeAt             sql.NullTime `db:"last_wake_at"`
	LastRecipientSessionID string       `db:"last_recipient_session_id"`
	WakeCount              int64        `db:"wake_count"`
	LastObservedAt         sql.NullTime `db:"last_observed_at"`
	CreatedAt              time.Time    `db:"created_at"`
	UpdatedAt              time.Time    `db:"updated_at"`
	EndedAt                sql.NullTime `db:"ended_at"`
}

// AdmitAgentSubscription atomically inserts a new active target or updates the
// caller's existing active target without consuming another limit slot.
func (r *Repository) AdmitAgentSubscription(
	ctx context.Context,
	candidate *models.AgentSubscription,
	maxActive int,
) (*models.AgentSubscription, bool, error) {
	if err := validateAgentSubscriptionAdmission(candidate, maxActive); err != nil {
		return nil, false, err
	}
	now := r.nowUTC()
	normalizeAgentSubscriptionCandidate(candidate, now)

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockAgentSubscriptionAdmission(ctx, tx, r.db, candidate.WorkspaceID); err != nil {
		return nil, false, err
	}
	if err := validateAgentSubscriptionMembership(ctx, tx, candidate); err != nil {
		return nil, false, err
	}
	existing, found, err := findActiveAgentSubscription(ctx, tx, candidate.SubscriberSessionID, candidate.TargetKey)
	if err != nil {
		return nil, false, err
	}
	if err := resolveAgentSubscriptionMode(candidate, existing); err != nil {
		return nil, false, err
	}
	if err := rejectAgentSubscriptionCycle(ctx, tx, candidate, existing); err != nil {
		return nil, false, err
	}
	if found {
		if existing.WorkspaceID != candidate.WorkspaceID || existing.SubscriberTaskID != candidate.SubscriberTaskID {
			return nil, false, fmt.Errorf("active subscription identity changed")
		}
		mergeAgentSubscriptionUpdate(existing, candidate)
		if err := updateAgentSubscription(ctx, tx, existing, now); err != nil {
			return nil, false, err
		}
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return existing, false, nil
	}

	if err := insertAgentSubscriptionAtLimit(ctx, tx, candidate, maxActive); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return candidate, true, nil
}

func insertAgentSubscriptionAtLimit(ctx context.Context, tx *sqlx.Tx, candidate *models.AgentSubscription, maxActive int) error {
	var count int
	if err := tx.GetContext(ctx, &count, tx.Rebind(`SELECT COUNT(*) FROM agent_subscriptions WHERE subscriber_session_id = ? AND status = 'active'`), candidate.SubscriberSessionID); err != nil {
		return fmt.Errorf("count active agent subscriptions: %w", err)
	}
	if count >= maxActive {
		return repoerrors.ErrAgentSubscriptionLimit
	}
	return insertAgentSubscription(ctx, tx, candidate)
}

func resolveAgentSubscriptionMode(candidate, existing *models.AgentSubscription) error {
	if candidate.Mode == "" {
		if existing != nil {
			candidate.Mode = existing.Mode
		} else {
			candidate.Mode = models.AgentSubscriptionModeObserve
		}
	}
	if candidate.Mode != models.AgentSubscriptionModeObserve && candidate.Mode != models.AgentSubscriptionModeWait {
		return fmt.Errorf("invalid agent subscription mode")
	}
	return nil
}

func validateAgentSubscriptionAdmission(candidate *models.AgentSubscription, maxActive int) error {
	if candidate == nil || maxActive < 1 {
		return fmt.Errorf("invalid agent subscription admission")
	}
	if candidate.WorkspaceID == "" || candidate.SubscriberTaskID == "" ||
		candidate.SubscriberSessionID == "" || candidate.TargetKey == "" ||
		candidate.TargetTaskID == "" || len(candidate.Events) == 0 {
		return fmt.Errorf("agent subscription identity and events are required")
	}
	return nil
}

func normalizeAgentSubscriptionCandidate(candidate *models.AgentSubscription, now time.Time) {
	if candidate.ID == "" {
		candidate.ID = uuid.NewString()
	}
	if candidate.Status == "" {
		candidate.Status = models.AgentSubscriptionStatusActive
	}
	if candidate.Revision < 1 {
		candidate.Revision = 1
	}
	if candidate.Occurrences == nil {
		candidate.Occurrences = make(map[string]models.AgentSubscriptionOccurrence)
	}
	if candidate.CreatedAt.IsZero() {
		candidate.CreatedAt = now
	}
	candidate.UpdatedAt = now
}

func lockAgentSubscriptionAdmission(
	ctx context.Context,
	tx *sqlx.Tx,
	database *sqlx.DB,
	workspaceID string,
) error {
	if !dialect.IsPostgres(database.DriverName()) {
		return nil
	}
	_, err := tx.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		agentSubscriptionAdmissionLock+workspaceID,
	)
	return err
}

func containsAgentSubscriptionEvent(events []string, target string) bool {
	for _, event := range events {
		if event == target {
			return true
		}
	}
	return false
}

func findActiveAgentSubscription(
	ctx context.Context,
	tx *sqlx.Tx,
	subscriberSessionID, targetKey string,
) (*models.AgentSubscription, bool, error) {
	var row agentSubscriptionRow
	err := tx.GetContext(ctx, &row, tx.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE subscriber_session_id = ? AND target_key = ? AND status = 'active'
	`), subscriberSessionID, targetKey)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	subscription, err := agentSubscriptionFromRow(row)
	return subscription, true, err
}

func mergeAgentSubscriptionUpdate(existing, candidate *models.AgentSubscription) {
	occurrences := make(map[string]models.AgentSubscriptionOccurrence, len(candidate.Events))
	for _, event := range candidate.Events {
		if current, ok := existing.Occurrences[event]; ok {
			occurrences[event] = current
			continue
		}
		if baseline, ok := candidate.Occurrences[event]; ok {
			occurrences[event] = baseline
		} else {
			occurrences[event] = models.AgentSubscriptionOccurrence{}
		}
	}
	if candidate.TargetKind == models.AgentSubscriptionTargetChangeRequest &&
		containsAgentSubscriptionEvent(candidate.Events, "checks_finished") {
		if current, ok := existing.Occurrences["checks_stalled"]; ok {
			occurrences["checks_stalled"] = current
		} else if baseline, ok := candidate.Occurrences["checks_stalled"]; ok {
			occurrences["checks_stalled"] = baseline
		}
	}
	existing.Mode = candidate.Mode
	existing.Events = append([]string(nil), candidate.Events...)
	existing.Occurrences = occurrences
	existing.TargetURL = candidate.TargetURL
	existing.TargetLabel = candidate.TargetLabel
	existing.TargetRef = append(existing.TargetRef[:0], candidate.TargetRef...)
	existing.PluginInstallationID = candidate.PluginInstallationID
	existing.Revision++
}

func updateAgentSubscription(ctx context.Context, tx *sqlx.Tx, subscription *models.AgentSubscription, now time.Time) error {
	events, err := json.Marshal(subscription.Events)
	if err != nil {
		return fmt.Errorf("encode agent subscription events: %w", err)
	}
	occurrences, err := json.Marshal(subscription.Occurrences)
	if err != nil {
		return fmt.Errorf("encode agent subscription occurrences: %w", err)
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE agent_subscriptions SET
			events = ?, mode = ?, occurrences = ?, target_url = ?, target_label = ?,
			target_ref = ?, plugin_installation_id = ?, revision = ?,
			updated_at = ?
		WHERE id = ? AND status = 'active' AND revision = ?
	`), string(events), subscription.Mode, string(occurrences), subscription.TargetURL,
		subscription.TargetLabel, jsonOrEmptyObject(subscription.TargetRef),
		subscription.PluginInstallationID, subscription.Revision, now,
		subscription.ID, subscription.Revision-1)
	if err != nil {
		return fmt.Errorf("update agent subscription: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("active agent subscription changed during admission")
	}
	subscription.UpdatedAt = now
	return nil
}

func insertAgentSubscription(ctx context.Context, tx *sqlx.Tx, subscription *models.AgentSubscription) error {
	events, err := json.Marshal(subscription.Events)
	if err != nil {
		return fmt.Errorf("encode agent subscription events: %w", err)
	}
	occurrences, err := json.Marshal(subscription.Occurrences)
	if err != nil {
		return fmt.Errorf("encode agent subscription occurrences: %w", err)
	}
	_, err = tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO agent_subscriptions (
			id, workspace_id, subscriber_task_id, subscriber_session_id,
			target_kind, target_key, target_task_id, target_session_id,
			target_url, target_label, target_ref, plugin_installation_id,
			events, mode, status, end_reason, occurrences, revision,
			last_event, last_wake_at, last_recipient_session_id, wake_count,
			last_observed_at, created_at, updated_at, ended_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), subscription.ID, subscription.WorkspaceID, subscription.SubscriberTaskID,
		subscription.SubscriberSessionID, subscription.TargetKind, subscription.TargetKey,
		subscription.TargetTaskID, subscription.TargetSessionID, subscription.TargetURL,
		subscription.TargetLabel, jsonOrEmptyObject(subscription.TargetRef),
		subscription.PluginInstallationID, string(events), subscription.Mode, subscription.Status,
		subscription.EndReason, string(occurrences), subscription.Revision,
		subscription.LastEvent, subscription.LastWakeAt, subscription.LastRecipientSessionID,
		subscription.WakeCount, subscription.LastObservedAt, subscription.CreatedAt,
		subscription.UpdatedAt, subscription.EndedAt)
	if err != nil {
		return fmt.Errorf("insert agent subscription: %w", err)
	}
	return nil
}

func jsonOrEmptyObject(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	return string(raw)
}

func agentSubscriptionFromRow(row agentSubscriptionRow) (*models.AgentSubscription, error) {
	subscription := &models.AgentSubscription{
		ID:                     row.ID,
		WorkspaceID:            row.WorkspaceID,
		SubscriberTaskID:       row.SubscriberTaskID,
		SubscriberSessionID:    row.SubscriberSessionID,
		TargetKind:             models.AgentSubscriptionTargetKind(row.TargetKind),
		TargetKey:              row.TargetKey,
		TargetTaskID:           row.TargetTaskID,
		TargetSessionID:        row.TargetSessionID,
		TargetURL:              row.TargetURL,
		TargetLabel:            row.TargetLabel,
		TargetRef:              json.RawMessage(row.TargetRef),
		PluginInstallationID:   row.PluginInstallationID,
		Mode:                   models.AgentSubscriptionMode(row.Mode),
		Status:                 models.AgentSubscriptionStatus(row.Status),
		EndReason:              models.AgentSubscriptionEndReason(row.EndReason),
		Revision:               row.Revision,
		LastEvent:              row.LastEvent,
		LastRecipientSessionID: row.LastRecipientSessionID,
		WakeCount:              row.WakeCount,
		CreatedAt:              row.CreatedAt,
		UpdatedAt:              row.UpdatedAt,
	}
	if row.LastWakeAt.Valid {
		subscription.LastWakeAt = &row.LastWakeAt.Time
	}
	if row.LastObservedAt.Valid {
		subscription.LastObservedAt = &row.LastObservedAt.Time
	}
	if row.EndedAt.Valid {
		subscription.EndedAt = &row.EndedAt.Time
	}
	if err := json.Unmarshal([]byte(row.Events), &subscription.Events); err != nil {
		return nil, fmt.Errorf("decode agent subscription events: %w", err)
	}
	if err := json.Unmarshal([]byte(row.Occurrences), &subscription.Occurrences); err != nil {
		return nil, fmt.Errorf("decode agent subscription occurrences: %w", err)
	}
	return subscription, nil
}

func (r *Repository) RecordOccurrence(
	ctx context.Context,
	subscriptionID, event, key string,
) (*models.AgentSubscription, bool, error) {
	return r.RecordOccurrenceWithDetail(ctx, subscriptionID, event, key, "")
}

func (r *Repository) RecordOccurrenceWithDetail(
	ctx context.Context,
	subscriptionID, event, key, detail string,
) (*models.AgentSubscription, bool, error) {
	if subscriptionID == "" || event == "" || key == "" {
		return nil, false, fmt.Errorf("subscription occurrence identity is required")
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
	if subscription.Status != models.AgentSubscriptionStatusActive ||
		(!containsAgentSubscriptionEvent(subscription.Events, event) &&
			!agentSubscriptionAllowsAutomaticStall(subscription, event)) {
		return subscription, false, nil
	}
	occurrence := subscription.Occurrences[event]
	if occurrence.LastKey == key {
		return subscription, false, nil
	}
	if agentSubscriptionTracksSeenKeys(subscription, event) {
		for _, baselineKey := range occurrence.SeenKeys {
			if baselineKey == key {
				return subscription, false, nil
			}
		}
	}
	occurrence.LastKey = key
	if agentSubscriptionTracksSeenKeys(subscription, event) {
		occurrence.SeenKeys = append(occurrence.SeenKeys, key)
		if len(occurrence.SeenKeys) > models.AgentSubscriptionSeenKeyLimit {
			occurrence.SeenKeys = append(
				[]string(nil),
				occurrence.SeenKeys[len(occurrence.SeenKeys)-models.AgentSubscriptionSeenKeyLimit:]...,
			)
		}
	}
	occurrence.Pending = &models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: subscription.ID + ":" + event + ":" + key,
		State:        models.AgentSubscriptionPendingStatePending,
		Detail:       detail,
	}
	occurrence.WakeID = occurrence.Pending.OccurrenceID
	subscription.Occurrences[event] = occurrence
	now := r.nowUTC()
	if err := updateAgentSubscriptionOccurrences(ctx, tx, subscription, now, false); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return subscription, true, nil
}

func agentSubscriptionAllowsAutomaticStall(subscription *models.AgentSubscription, event string) bool {
	return subscription.TargetKind == models.AgentSubscriptionTargetChangeRequest && event == "checks_stalled" &&
		containsAgentSubscriptionEvent(subscription.Events, "checks_finished")
}

func (r *Repository) ApplyAgentSubscriptionEvaluation(
	ctx context.Context,
	subscriptionID string,
	observedAt time.Time,
	events []models.AgentSubscriptionEvaluationEvent,
) (*models.AgentSubscription, []string, bool, error) {
	if subscriptionID == "" {
		return nil, nil, false, fmt.Errorf("subscription evaluation identity is required")
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	subscription, err := getAgentSubscriptionForUpdate(ctx, tx, r.db, subscriptionID)
	if err != nil {
		return nil, nil, false, err
	}
	if subscription.Status != models.AgentSubscriptionStatusActive {
		return subscription, nil, false, nil
	}
	changed := updateAgentSubscriptionLastObservedAt(subscription, observedAt)
	created := make([]string, 0, len(events))
	for _, candidate := range events {
		createdEvent, changedEvent := applyAgentSubscriptionEvaluationCandidate(subscription, candidate)
		if changedEvent {
			changed = true
		}
		if createdEvent {
			created = append(created, candidate.Event)
		}
	}
	if !changed {
		return subscription, nil, false, nil
	}
	encoded, err := json.Marshal(subscription.Occurrences)
	if err != nil {
		return nil, nil, false, fmt.Errorf("encode agent subscription evaluation: %w", err)
	}
	var lastObserved any
	if subscription.LastObservedAt != nil {
		lastObserved = *subscription.LastObservedAt
	}
	now := r.nowUTC()
	expectedRevision := subscription.Revision
	subscription.Revision++
	subscription.UpdatedAt = now
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE agent_subscriptions SET
			occurrences = ?, last_observed_at = ?, revision = ?, updated_at = ?
		WHERE id = ? AND status = 'active' AND revision = ?
	`), string(encoded), lastObserved, subscription.Revision, now, subscription.ID, expectedRevision)
	if err != nil {
		return nil, nil, false, fmt.Errorf("persist agent subscription evaluation: %w", err)
	}
	if err := requireAgentSubscriptionUpdate(result); err != nil {
		return nil, nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, false, err
	}
	return subscription, created, true, nil
}

func updateAgentSubscriptionLastObservedAt(subscription *models.AgentSubscription, observedAt time.Time) bool {
	if observedAt.IsZero() || (subscription.LastObservedAt != nil && !observedAt.After(*subscription.LastObservedAt)) {
		return false
	}
	copy := observedAt
	subscription.LastObservedAt = &copy
	return true
}

func applyAgentSubscriptionEvaluationCandidate(
	subscription *models.AgentSubscription,
	candidate models.AgentSubscriptionEvaluationEvent,
) (created, changed bool) {
	if !agentSubscriptionCandidateAllowed(subscription, candidate.Event) {
		return false, false
	}
	occurrence := subscription.Occurrences[candidate.Event]
	changed, stale := updateAgentSubscriptionOccurrenceSourceVersion(&occurrence, candidate.SourceUpdatedAt)
	if stale {
		return false, false
	}
	if !agentSubscriptionCandidateKeyMatches(occurrence, candidate) {
		if changed {
			subscription.Occurrences[candidate.Event] = occurrence
		}
		return false, changed
	}
	if agentSubscriptionShouldFireCandidate(subscription, occurrence, candidate) {
		recordAgentSubscriptionCandidateWake(subscription, &occurrence, candidate)
		subscription.Occurrences[candidate.Event] = occurrence
		return true, true
	}
	if candidate.UpdateBaseline && occurrence.LastKey != candidate.Key {
		occurrence.LastKey = candidate.Key
		subscription.Occurrences[candidate.Event] = occurrence
		return false, true
	}
	if changed {
		subscription.Occurrences[candidate.Event] = occurrence
	}
	return false, changed
}

func agentSubscriptionCandidateAllowed(subscription *models.AgentSubscription, event string) bool {
	if event == "" {
		return false
	}
	return containsAgentSubscriptionEvent(subscription.Events, event) ||
		agentSubscriptionAllowsAutomaticStall(subscription, event)
}

func updateAgentSubscriptionOccurrenceSourceVersion(
	occurrence *models.AgentSubscriptionOccurrence,
	observedVersion time.Time,
) (changed, stale bool) {
	if observedVersion.IsZero() {
		return false, false
	}
	version := observedVersion.UTC().Truncate(time.Microsecond)
	storedVersion := occurrence.SourceUpdatedAt.UTC().Truncate(time.Microsecond)
	if !occurrence.SourceUpdatedAt.IsZero() && version.Before(storedVersion) {
		return false, true
	}
	if occurrence.SourceUpdatedAt.IsZero() || version.After(storedVersion) {
		occurrence.SourceUpdatedAt = version
		return true, false
	}
	return false, false
}

func agentSubscriptionCandidateKeyMatches(
	occurrence models.AgentSubscriptionOccurrence,
	candidate models.AgentSubscriptionEvaluationEvent,
) bool {
	if candidate.Key == "" {
		return false
	}
	return !candidate.CompareLastKey || occurrence.LastKey == candidate.ExpectedLastKey
}

func agentSubscriptionShouldFireCandidate(
	subscription *models.AgentSubscription,
	occurrence models.AgentSubscriptionOccurrence,
	candidate models.AgentSubscriptionEvaluationEvent,
) bool {
	return candidate.Fire && occurrence.LastKey != candidate.Key &&
		!agentSubscriptionEvaluationKeySeen(subscription, candidate.Event, occurrence, candidate.Key)
}

func recordAgentSubscriptionCandidateWake(
	subscription *models.AgentSubscription,
	occurrence *models.AgentSubscriptionOccurrence,
	candidate models.AgentSubscriptionEvaluationEvent,
) {
	occurrence.LastKey = candidate.Key
	appendAgentSubscriptionEvaluationKey(subscription, candidate.Event, occurrence, candidate.Key)
	occurrence.Pending = &models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: agentSubscriptionEvaluationOccurrenceID(
			subscription.ID, candidate.Event, candidate.Key, subscription.Revision+1,
		),
		State:        models.AgentSubscriptionPendingStatePending,
		Detail:       candidate.Detail,
		HeadSHA:      candidate.HeadSHA,
		CheckWake:    candidate.CheckWake,
		FeedbackWake: candidate.FeedbackWake,
	}
	occurrence.WakeID = occurrence.Pending.OccurrenceID
}

func agentSubscriptionEvaluationKeySeen(
	subscription *models.AgentSubscription,
	event string,
	occurrence models.AgentSubscriptionOccurrence,
	key string,
) bool {
	if !agentSubscriptionTracksSeenKeys(subscription, event) {
		return false
	}
	for _, prior := range occurrence.SeenKeys {
		if prior == key {
			return true
		}
	}
	return false
}

func appendAgentSubscriptionEvaluationKey(
	subscription *models.AgentSubscription,
	event string,
	occurrence *models.AgentSubscriptionOccurrence,
	key string,
) {
	if !agentSubscriptionTracksSeenKeys(subscription, event) {
		return
	}
	occurrence.SeenKeys = append(occurrence.SeenKeys, key)
	if len(occurrence.SeenKeys) > models.AgentSubscriptionSeenKeyLimit {
		occurrence.SeenKeys = append([]string(nil),
			occurrence.SeenKeys[len(occurrence.SeenKeys)-models.AgentSubscriptionSeenKeyLimit:]...)
	}
}

func agentSubscriptionEvaluationOccurrenceID(subscriptionID, event, key string, revision int64) string {
	if event != agentSubscriptionEventNewFeedback {
		return subscriptionID + ":" + event + ":" + key
	}
	return fmt.Sprintf("%s:%s:%s:%d", subscriptionID, event, key, revision)
}

const (
	agentSubscriptionEventNeedsInput  = "needs_input"
	agentSubscriptionEventFailed      = "failed"
	agentSubscriptionEventNewFeedback = "new_feedback"
)

func agentSubscriptionTracksSeenKeys(subscription *models.AgentSubscription, event string) bool {
	if subscription.TargetKind == models.AgentSubscriptionTargetChangeRequest {
		return event == "checks_finished" || event == "checks_stalled"
	}
	if subscription.TargetKind != models.AgentSubscriptionTargetSession &&
		subscription.TargetKind != models.AgentSubscriptionTargetTask {
		return false
	}
	return event == agentSubscriptionEventNeedsInput || event == agentSubscriptionEventFailed
}

// EndAgentSubscription ends an active row and optionally records its terminal
// notice in the same transaction. Non-terminal ends discard all pending
// occurrences so a later dispatcher cannot mistake them for eligible work.
func (r *Repository) EndAgentSubscription(
	ctx context.Context,
	subscriptionID string,
	reason models.AgentSubscriptionEndReason,
	terminalEvent, occurrenceKey string,
) (*models.AgentSubscription, bool, error) {
	if subscriptionID == "" || reason == "" {
		return nil, false, fmt.Errorf("agent subscription end identity is required")
	}
	if (terminalEvent == "") != (occurrenceKey == "") {
		return nil, false, fmt.Errorf("terminal event and occurrence key must be provided together")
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
	if subscription.Status != models.AgentSubscriptionStatusActive {
		return subscription, false, nil
	}

	now := r.nowUTC()
	if terminalEvent != "" {
		for event, occurrence := range subscription.Occurrences {
			occurrence.Pending = nil
			subscription.Occurrences[event] = occurrence
		}
		occurrence := subscription.Occurrences[terminalEvent]
		occurrence.LastKey = occurrenceKey
		occurrence.Pending = &models.AgentSubscriptionPendingOccurrence{
			OccurrenceID: subscription.ID + ":" + terminalEvent + ":" + occurrenceKey,
			State:        models.AgentSubscriptionPendingStatePending,
			Terminal:     true,
		}
		occurrence.WakeID = occurrence.Pending.OccurrenceID
		subscription.Occurrences[terminalEvent] = occurrence
	} else {
		for event, occurrence := range subscription.Occurrences {
			occurrence.Pending = nil
			subscription.Occurrences[event] = occurrence
		}
	}
	occurrences, err := json.Marshal(subscription.Occurrences)
	if err != nil {
		return nil, false, fmt.Errorf("encode ended agent subscription occurrences: %w", err)
	}
	expectedRevision := subscription.Revision
	subscription.Status = models.AgentSubscriptionStatusEnded
	subscription.EndReason = reason
	subscription.EndedAt = &now
	subscription.Revision++
	subscription.UpdatedAt = now
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE agent_subscriptions SET
			status = ?, end_reason = ?, ended_at = ?, occurrences = ?,
			revision = ?, updated_at = ?
		WHERE id = ? AND status = 'active' AND revision = ?
	`), subscription.Status, subscription.EndReason, subscription.EndedAt,
		string(occurrences), subscription.Revision, now, subscription.ID, expectedRevision)
	if err != nil {
		return nil, false, fmt.Errorf("end agent subscription: %w", err)
	}
	if err := requireAgentSubscriptionUpdate(result); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return subscription, true, nil
}

func getAgentSubscriptionForUpdate(
	ctx context.Context,
	tx *sqlx.Tx,
	database *sqlx.DB,
	subscriptionID string,
) (*models.AgentSubscription, error) {
	query := `SELECT * FROM agent_subscriptions WHERE id = ?`
	if dialect.IsPostgres(database.DriverName()) {
		query += forUpdateClause
	}
	var row agentSubscriptionRow
	if err := tx.GetContext(ctx, &row, tx.Rebind(query), subscriptionID); err != nil {
		return nil, err
	}
	return agentSubscriptionFromRow(row)
}

func updateAgentSubscriptionOccurrences(
	ctx context.Context,
	tx *sqlx.Tx,
	subscription *models.AgentSubscription,
	updatedAt time.Time,
	updateWakeSummary bool,
) error {
	occurrences, err := json.Marshal(subscription.Occurrences)
	if err != nil {
		return fmt.Errorf("encode agent subscription occurrences: %w", err)
	}
	expectedRevision := subscription.Revision
	subscription.Revision++
	if updateWakeSummary {
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE agent_subscriptions SET
				occurrences = ?, revision = ?, updated_at = ?,
				last_event = ?, last_wake_at = ?, last_recipient_session_id = ?,
				wake_count = ?
			WHERE id = ? AND status = ? AND revision = ?
		`), string(occurrences), subscription.Revision, updatedAt,
			subscription.LastEvent, subscription.LastWakeAt,
			subscription.LastRecipientSessionID, subscription.WakeCount,
			subscription.ID, subscription.Status, expectedRevision)
		if err != nil {
			return fmt.Errorf("mark agent subscription occurrence queued: %w", err)
		}
		return requireAgentSubscriptionUpdate(result)
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE agent_subscriptions SET occurrences = ?, revision = ?, updated_at = ?
		WHERE id = ? AND status = ? AND revision = ?
	`), string(occurrences), subscription.Revision, updatedAt,
		subscription.ID, subscription.Status, expectedRevision)
	if err != nil {
		return fmt.Errorf("record agent subscription occurrence: %w", err)
	}
	return requireAgentSubscriptionUpdate(result)
}

func requireAgentSubscriptionUpdate(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return fmt.Errorf("agent subscription changed during occurrence update")
	}
	return nil
}

func (r *Repository) GetAgentSubscription(ctx context.Context, subscriptionID string) (*models.AgentSubscription, error) {
	var row agentSubscriptionRow
	if err := r.ro.GetContext(ctx, &row, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions WHERE id = ?
	`), subscriptionID); err != nil {
		return nil, err
	}
	return agentSubscriptionFromRow(row)
}

func (r *Repository) ListActiveByTargetKey(
	ctx context.Context,
	workspaceID, targetKey string,
) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE workspace_id = ? AND target_key = ? AND status = 'active'
		ORDER BY created_at, id
	`), workspaceID, targetKey)
}

func (r *Repository) ListBySubscriberSession(
	ctx context.Context,
	sessionID string,
) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE subscriber_session_id = ?
		ORDER BY created_at DESC, id DESC
	`), sessionID)
}

func (r *Repository) ListBySubscriberTask(
	ctx context.Context,
	taskID string,
) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE subscriber_task_id = ?
		ORDER BY created_at DESC, id DESC
	`), taskID)
}

func (r *Repository) ListForTaskPanel(ctx context.Context, taskID string) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE subscriber_task_id = ?
		   OR (target_task_id = ? AND target_kind IN ('session', 'task'))
		ORDER BY created_at DESC, id DESC
	`), taskID, taskID)
}

// ListAgentSubscriptionsForReconciliation returns live subscriptions and
// terminal notices whose delivery still blocks their subscriber session.
func (r *Repository) ListAgentSubscriptionsForReconciliation(
	ctx context.Context,
) ([]*models.AgentSubscription, error) {
	return r.listAgentSubscriptions(ctx, r.ro.Rebind(`
		SELECT * FROM agent_subscriptions
		WHERE status = 'active'
		   OR (status = 'ended' AND occurrences LIKE '%"terminal":true%')
		ORDER BY created_at, id
	`))
}

// HasAgentSubscriptionSettlementBlocker reports active watches and terminal
// notices that have not yet been dispatched or discarded for a session.
func (r *Repository) HasAgentSubscriptionSettlementBlocker(
	ctx context.Context,
	sessionID string,
) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	var rows []struct {
		Status      string `db:"status"`
		Mode        string `db:"mode"`
		Occurrences string `db:"occurrences"`
	}
	if err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(`
		SELECT status, mode, occurrences FROM agent_subscriptions
		WHERE subscriber_session_id = ?
	`), sessionID); err != nil {
		return false, fmt.Errorf("list subscriber session blockers: %w", err)
	}
	for _, row := range rows {
		if row.Mode != string(models.AgentSubscriptionModeWait) {
			continue
		}
		if row.Status == string(models.AgentSubscriptionStatusActive) {
			return true, nil
		}
		var occurrences map[string]models.AgentSubscriptionOccurrence
		if err := json.Unmarshal([]byte(row.Occurrences), &occurrences); err != nil {
			return false, fmt.Errorf("decode subscriber session blockers: %w", err)
		}
		for _, occurrence := range occurrences {
			if occurrence.Pending != nil && occurrence.Pending.Terminal {
				return true, nil
			}
		}
	}
	return false, nil
}

// ClearAgentSubscriptionOccurrence clears a pending occurrence only when the
// dispatched entry still owns that exact occurrence.
func (r *Repository) ClearAgentSubscriptionOccurrence(
	ctx context.Context,
	subscriptionID, event, occurrenceID string,
) (bool, error) {
	if subscriptionID == "" || event == "" || occurrenceID == "" {
		return false, fmt.Errorf("agent subscription occurrence identity is required")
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
	if !ok || occurrence.Pending == nil || occurrence.Pending.OccurrenceID != occurrenceID {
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

func endTaskAgentSubscriptionsForTransfer(
	ctx context.Context,
	tx *sqlx.Tx,
	database *sqlx.DB,
	taskID string,
	endedAt time.Time,
) ([]models.TaskTransferAgentSubscriptionReceipt, error) {
	var ids []string
	if err := tx.SelectContext(ctx, &ids, tx.Rebind(`
		SELECT id FROM agent_subscriptions
		WHERE status = 'active'
		  AND (subscriber_task_id = ? OR target_task_id = ?)
		ORDER BY id
	`), taskID, taskID); err != nil {
		return nil, fmt.Errorf("list task subscriptions for transfer: %w", err)
	}
	ended := make([]models.TaskTransferAgentSubscriptionReceipt, 0, len(ids))
	for _, id := range ids {
		subscription, err := getAgentSubscriptionForUpdate(ctx, tx, database, id)
		if err != nil {
			return nil, fmt.Errorf("lock subscription %s for task transfer: %w", id, err)
		}
		if subscription.Status != models.AgentSubscriptionStatusActive {
			continue
		}
		snapshot := models.TaskTransferAgentSubscriptionReceipt{
			ID: id, WorkspaceID: subscription.WorkspaceID,
			SubscriberTaskID:    subscription.SubscriberTaskID,
			SubscriberSessionID: subscription.SubscriberSessionID,
			TargetTaskID:        subscription.TargetTaskID, TargetKind: subscription.TargetKind,
			Status:    models.AgentSubscriptionStatusEnded,
			EndReason: models.AgentSubscriptionEndTaskTransferred,
			Revision:  subscription.Revision + 1,
		}
		events := make([]string, 0, len(subscription.Occurrences))
		for event := range subscription.Occurrences {
			events = append(events, event)
		}
		sort.Strings(events)
		for _, event := range events {
			occurrence := subscription.Occurrences[event]
			if pending := occurrence.Pending; pending != nil {
				snapshot.Pending = append(snapshot.Pending,
					models.TaskTransferAgentSubscriptionPendingReceipt{
						Event: event, OccurrenceID: pending.OccurrenceID,
						RecipientSessionID: pending.RecipientSessionID,
						EntryID:            pending.EntryID,
					})
			}
			occurrence.Pending = nil
			subscription.Occurrences[event] = occurrence
		}
		occurrences, err := json.Marshal(subscription.Occurrences)
		if err != nil {
			return nil, fmt.Errorf("encode subscription %s for task transfer: %w", id, err)
		}
		expectedRevision := subscription.Revision
		subscription.Revision++
		result, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE agent_subscriptions SET
				status = ?, end_reason = ?, ended_at = ?, occurrences = ?,
				revision = ?, updated_at = ?
			WHERE id = ? AND status = 'active' AND revision = ?
		`), models.AgentSubscriptionStatusEnded, models.AgentSubscriptionEndTaskTransferred,
			endedAt, string(occurrences), subscription.Revision, endedAt, id, expectedRevision)
		if err != nil {
			return nil, fmt.Errorf("end subscription %s for task transfer: %w", id, err)
		}
		if err := requireAgentSubscriptionUpdate(result); err != nil {
			return nil, err
		}
		ended = append(ended, snapshot)
	}
	return ended, nil
}

func (r *Repository) listAgentSubscriptions(
	ctx context.Context,
	query string,
	args ...any,
) ([]*models.AgentSubscription, error) {
	var rows []agentSubscriptionRow
	if err := r.ro.SelectContext(ctx, &rows, query, args...); err != nil {
		return nil, err
	}
	subscriptions := make([]*models.AgentSubscription, 0, len(rows))
	for _, row := range rows {
		subscription, err := agentSubscriptionFromRow(row)
		if err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, subscription)
	}
	return subscriptions, nil
}

func (r *Repository) DeleteBySubscriberTask(ctx context.Context, taskID string) error {
	if taskID == "" {
		return fmt.Errorf("subscriber task id is required")
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		DELETE FROM agent_subscriptions WHERE subscriber_task_id = ?
	`), taskID)
	return err
}
