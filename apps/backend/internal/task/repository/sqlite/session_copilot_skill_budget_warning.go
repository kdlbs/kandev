package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// RecordTaskSessionCopilotSkillBudgetWarning commits the latest warning text
// for legacy delivery. The first receipt time never changes; a different text
// advances the revision. Identical reports leave the session value untouched.
func (r *Repository) RecordTaskSessionCopilotSkillBudgetWarning(
	ctx context.Context,
	sessionID string,
	at time.Time,
	text string,
) (models.CopilotSkillBudgetWarningProjection, error) {
	var projection models.CopilotSkillBudgetWarningProjection
	if sessionID == "" {
		return projection, fmt.Errorf("%w: empty session id", models.ErrTaskSessionNotFound)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return projection, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockSessionTurnWrites(ctx, tx, r.db.DriverName(), sessionID); err != nil {
		return projection, err
	}
	projection, err = recordTaskSessionCopilotSkillBudgetWarningTx(
		ctx, tx, r.db.Rebind, sessionID, at, text,
	)
	if err != nil {
		return projection, err
	}
	if err := tx.Commit(); err != nil {
		return projection, err
	}
	return projection, nil
}

func recordTaskSessionCopilotSkillBudgetWarningTx(
	ctx context.Context,
	tx *sqlx.Tx,
	rebind func(string) string,
	sessionID string,
	at time.Time,
	text string,
) (models.CopilotSkillBudgetWarningProjection, error) {
	var projection models.CopilotSkillBudgetWarningProjection
	if sessionID == "" {
		return projection, fmt.Errorf("%w: empty session id", models.ErrTaskSessionNotFound)
	}
	text = strings.TrimSpace(text)
	if text == "" || at.IsZero() {
		return projection, fmt.Errorf("skill budget warning requires text and receipt time")
	}
	var currentAt sql.NullTime
	var currentText sql.NullString
	var currentRevision int64
	err := tx.QueryRowxContext(ctx, rebind(`
		SELECT copilot_skill_budget_warning_at,
		       copilot_skill_budget_warning_text,
		       copilot_skill_budget_warning_revision
		FROM task_sessions WHERE id = ?`), sessionID).Scan(&currentAt, &currentText, &currentRevision)
	if err == sql.ErrNoRows {
		return projection, fmt.Errorf("%w: %s", models.ErrTaskSessionNotFound, sessionID)
	}
	if err != nil {
		return projection, err
	}

	projection.CommittedAt = at.UTC()
	projection.Text = text
	projection.Revision = currentRevision
	changed := !currentAt.Valid || !currentText.Valid || currentText.String != text
	if currentAt.Valid {
		projection.CommittedAt = currentAt.Time.UTC()
	}
	if !changed {
		return projection, nil
	}
	if currentAt.Valid {
		projection.Revision = currentRevision + 1
	}
	if _, err := tx.ExecContext(ctx, rebind(`
		UPDATE task_sessions
		SET copilot_skill_budget_warning_at = COALESCE(copilot_skill_budget_warning_at, ?),
		    copilot_skill_budget_warning_text = ?,
		    copilot_skill_budget_warning_revision = ?
		WHERE id = ?`), at.UTC(), text, projection.Revision, sessionID); err != nil {
		return projection, err
	}
	projection.Changed = true
	return projection, nil
}

// copilotSkillBudgetWarningProjectionTx applies the warning to its session
// inside the canonical delivery transaction.
func (r *Repository) copilotSkillBudgetWarningProjectionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	stored models.AgentDeliveryEvent,
) (models.CopilotSkillBudgetWarningProjection, error) {
	var projection models.CopilotSkillBudgetWarningProjection
	if stored.EventType != streams.EventTypeCopilotSkillBudgetWarning {
		return projection, nil
	}
	current, err := r.copilotSkillBudgetWarningOwnerCurrentTx(ctx, tx, &stored)
	if err != nil {
		return projection, err
	}
	if !current {
		// A superseded execution must not overwrite the replacement's value.
		// The receipt still projects so recovery does not replay it forever,
		// and the skipped marker lets retention accept that result.
		projection.Skipped = true
		return projection, nil
	}
	var event streams.AgentEvent
	if err := json.Unmarshal(stored.Payload, &event); err != nil {
		return projection, fmt.Errorf("decode Copilot skill budget warning: %w", err)
	}
	text, _ := event.Data[streams.AgentEventDataCopilotSkillBudgetWarningText].(string)
	return recordTaskSessionCopilotSkillBudgetWarningTx(
		ctx, tx, r.db.Rebind, stored.SessionID, stored.ReceivedAt, text,
	)
}
