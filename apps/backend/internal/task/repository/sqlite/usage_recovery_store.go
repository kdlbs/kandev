package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/task/models"
)

// UpsertTaskUsageTurnBinding persists the first immutable binding for a
// provider thread/turn. A repeated start with the same key never replaces an
// established attribution; a conflicting attribution returns an error.
func (r *Repository) UpsertTaskUsageTurnBinding(ctx context.Context, binding *models.TaskUsageTurnBinding) error {
	if binding == nil || binding.TaskID == "" || binding.ProviderThreadID == "" || binding.ProviderTurnID == "" || binding.TurnID == "" {
		return errors.New("invalid usage turn binding")
	}
	binding.BindingID = firstNonEmptyString(binding.BindingID, uuid.NewSHA1(usageAcceptanceNamespace, []byte("binding:"+binding.BindingID+"|"+binding.TaskID+"|"+binding.SessionID+"|"+binding.TurnID+"|"+binding.ProviderThreadID+"|"+binding.ProviderTurnID)).String())
	bindingKey := binding.TaskID + "\x1f" + binding.SessionID + "\x1f" + binding.TurnID + "\x1f" + binding.ProviderThreadID + "\x1f" + binding.ProviderTurnID
	if binding.CreatedAt.IsZero() {
		binding.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_turn_bindings (
			binding_key, binding_id, task_id, session_id, turn_id, usage_binding_id,
			provider, provider_thread_id, provider_turn_id, provider_response_id,
			model, prompt_generation, scope, parent_tool_call_id, workflow_run_id,
			workflow_step_id, agent_profile_id, execution_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(binding_key) DO NOTHING
	`), bindingKey, binding.BindingID, binding.TaskID, binding.SessionID, binding.TurnID, binding.UsageBindingID,
		binding.Provider, binding.ProviderThreadID, binding.ProviderTurnID, binding.ProviderResponseID,
		binding.Model, binding.PromptGeneration, binding.Scope, binding.ParentToolCallID, binding.WorkflowRunID,
		binding.WorkflowStepID, binding.AgentProfileID, binding.ExecutionID, binding.CreatedAt)
	if err != nil {
		return err
	}
	var stored models.TaskUsageTurnBinding
	err = r.db.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT binding_id, task_id, session_id, turn_id, usage_binding_id, provider,
		       provider_thread_id, provider_turn_id, model, prompt_generation, scope,
		       parent_tool_call_id, workflow_run_id, workflow_step_id, agent_profile_id,
		       execution_id, created_at
		  FROM task_usage_turn_bindings WHERE binding_key = ?
	`), bindingKey).Scan(&stored.BindingID, &stored.TaskID, &stored.SessionID, &stored.TurnID,
		&stored.UsageBindingID, &stored.Provider, &stored.ProviderThreadID, &stored.ProviderTurnID,
		&stored.Model, &stored.PromptGeneration, &stored.Scope, &stored.ParentToolCallID,
		&stored.WorkflowRunID, &stored.WorkflowStepID, &stored.AgentProfileID, &stored.ExecutionID, &stored.CreatedAt)
	if err != nil {
		return err
	}
	if stored.TurnID != binding.TurnID || stored.SessionID != binding.SessionID || stored.TaskID != binding.TaskID {
		return ErrUsageBindingConflict
	}
	binding.BindingID = stored.BindingID
	return nil
}

// FindTaskUsageTurnBinding resolves a provider thread/turn only inside the
// verified task/session ownership boundary.
func (r *Repository) FindTaskUsageTurnBinding(ctx context.Context, taskID, sessionID, providerThreadID, providerTurnID string) (*models.TaskUsageTurnBinding, error) {
	var binding models.TaskUsageTurnBinding
	err := r.ro.QueryRowxContext(ctx, r.db.Rebind(`
		SELECT binding_id, task_id, session_id, turn_id, usage_binding_id, provider,
		       provider_thread_id, provider_turn_id, model, prompt_generation, scope,
		       parent_tool_call_id, workflow_run_id, workflow_step_id, agent_profile_id,
		       execution_id, created_at
		  FROM task_usage_turn_bindings
		 WHERE task_id = ? AND session_id = ? AND provider_thread_id = ? AND provider_turn_id = ?
		 ORDER BY created_at ASC, binding_key ASC LIMIT 1
	`), taskID, sessionID, providerThreadID, providerTurnID).Scan(
		&binding.BindingID, &binding.TaskID, &binding.SessionID, &binding.TurnID,
		&binding.UsageBindingID, &binding.Provider, &binding.ProviderThreadID, &binding.ProviderTurnID,
		&binding.Model, &binding.PromptGeneration, &binding.Scope, &binding.ParentToolCallID,
		&binding.WorkflowRunID, &binding.WorkflowStepID, &binding.AgentProfileID, &binding.ExecutionID, &binding.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &binding, nil
}

// UsageBindingConflict is returned when a repeated provider thread/turn start
// tries to replace an established attribution.
var ErrUsageBindingConflict = errors.New("usage turn binding conflict")

// SaveTaskUsagePendingObservation persists one bounded unresolved native
// observation without any raw provider frame.
func (r *Repository) SaveTaskUsagePendingObservation(ctx context.Context, pendingID, scopeKey, taskID, sessionID string, payload []byte, expiresAt time.Time) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		INSERT INTO task_usage_pending_observations (
			pending_id, scope_key, task_id, session_id, payload, payload_bytes,
			attempts, reason, created_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, 0, 'unresolved_binding', ?, ?)
		ON CONFLICT(pending_id) DO NOTHING
	`), pendingID, scopeKey, taskID, sessionID, string(payload), int64(len(payload)), time.Now().UTC(), expiresAt)
	return err
}

// ListTaskUsagePendingObservations returns bounded persisted unresolved native
// observations for restart recovery.
func (r *Repository) ListTaskUsagePendingObservations(ctx context.Context, limit int) ([]*models.TaskUsagePendingObservation, error) {
	if limit <= 0 || limit > 500 {
		limit = 256
	}
	rows, err := r.ro.QueryxContext(ctx, r.db.Rebind(`
		SELECT pending_id, scope_key, task_id, session_id, payload, payload_bytes,
		       attempts, reason, created_at, expires_at
		  FROM task_usage_pending_observations
		 ORDER BY expires_at ASC, pending_id ASC LIMIT ?
	`), limit)
	if err != nil {
		if isMissingTableOrColumnError(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]*models.TaskUsagePendingObservation, 0)
	for rows.Next() {
		var item models.TaskUsagePendingObservation
		if err := rows.Scan(&item.PendingID, &item.ScopeKey, &item.TaskID, &item.SessionID,
			&item.Payload, &item.PayloadBytes, &item.Attempts, &item.Reason,
			&item.CreatedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, &item)
	}
	return out, rows.Err()
}

// MarkTaskUsagePendingAttempt increments the bounded retry counter.
func (r *Repository) MarkTaskUsagePendingAttempt(ctx context.Context, pendingID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`UPDATE task_usage_pending_observations
		SET attempts = attempts + 1 WHERE pending_id = ?`), pendingID)
	return err
}

// DeleteTaskUsagePendingObservation removes a resolved or expired pending
// observation.
func (r *Repository) DeleteTaskUsagePendingObservation(ctx context.Context, pendingID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM task_usage_pending_observations WHERE pending_id = ?`), pendingID)
	return err
}

// RecordTaskUsageGap records an explicit diagnostic gap receipt without any
// ledger row or rollup effect.
func (r *Repository) RecordTaskUsageGap(ctx context.Context, event *models.TaskUsageEvent, reason string) (*models.TaskUsageAcceptance, error) {
	if event == nil || event.TaskID == "" {
		return nil, errors.New("usage gap requires task")
	}
	if event.UsageEventID == "" {
		event.UsageEventID = uuid.NewSHA1(usageAcceptanceNamespace, []byte("gap:"+event.TaskID+"|"+event.SessionID+"|"+event.TurnID+"|"+reason)).String()
	}
	if event.DedupeKey == "" {
		event.DedupeKey = "gap:" + event.UsageEventID
	}
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	return r.recordGapReceipt(ctx, event, reason)
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
