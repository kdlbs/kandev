// Package sqlite provides SQLite-based repository implementations.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
)

// subagentContextUnknownExecutionID is the reserved sentinel (AC-31) for "no
// execution identity available" — never NULL, never "", never omitted.
const subagentContextUnknownExecutionID = "unknown"

// upsertSubagentContextSQL is a single atomic INSERT ... ON CONFLICT DO UPDATE.
// No read-then-write anywhere (AC-14): every merge, terminality, and
// write-once rule lives in the conflict clause.
//
//   - turn_id: the *original* turn wins (AC-2a); a later turn never
//     re-attributes the fan-out.
//   - every other nullable column: fill-forward — an absent/empty reported
//     value never blanks a value already learned (AC-4, AC-5).
//   - tool_status: frozen once settled_at is set (AC-12); until then it fills
//     forward like any other column.
//   - is_async: sticky — a later frame reporting false never resets it.
//   - settled_at: write-once (AC-11).
//   - source, observed_at, agent_execution_id, id: absent from the SET list
//     entirely — write-once, so a backfilled row is never relabelled live
//     (AC-22), the first observation wins (AC-1a), and a row's execution
//     identity never changes after creation (AC-30/AC-32).
const upsertSubagentContextSQL = `
	INSERT INTO task_session_subagents (
		id, task_session_id, task_id, turn_id, tool_call_id, agent_execution_id, parent_tool_call_id,
		subagent_type, description, agent_id, child_session_id, model,
		agent_status, tool_status, is_async, total_tokens, tool_use_count,
		duration_ms, source, observed_at, settled_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (task_session_id, agent_execution_id, tool_call_id) DO UPDATE SET
		turn_id = COALESCE(task_session_subagents.turn_id, excluded.turn_id),
		parent_tool_call_id = COALESCE(excluded.parent_tool_call_id, task_session_subagents.parent_tool_call_id),
		subagent_type = COALESCE(excluded.subagent_type, task_session_subagents.subagent_type),
		description = COALESCE(excluded.description, task_session_subagents.description),
		agent_id = COALESCE(excluded.agent_id, task_session_subagents.agent_id),
		child_session_id = COALESCE(excluded.child_session_id, task_session_subagents.child_session_id),
		model = COALESCE(excluded.model, task_session_subagents.model),
		agent_status = COALESCE(excluded.agent_status, task_session_subagents.agent_status),
		tool_status = CASE
			WHEN task_session_subagents.settled_at IS NOT NULL THEN task_session_subagents.tool_status
			ELSE COALESCE(excluded.tool_status, task_session_subagents.tool_status)
		END,
		is_async = CASE WHEN excluded.is_async = 1 THEN 1 ELSE task_session_subagents.is_async END,
		total_tokens = COALESCE(excluded.total_tokens, task_session_subagents.total_tokens),
		tool_use_count = COALESCE(excluded.tool_use_count, task_session_subagents.tool_use_count),
		duration_ms = COALESCE(excluded.duration_ms, task_session_subagents.duration_ms),
		settled_at = COALESCE(task_session_subagents.settled_at, excluded.settled_at),
		updated_at = excluded.updated_at
`

// subagentContextSourceLive is the default models.SubagentContext.Source for
// a row observed on the live orchestrator frame path, as opposed to "backfill".
const subagentContextSourceLive = "live"

// UpsertSubagentContext inserts or merges one subagent invocation row, keyed
// on (task_session_id, agent_execution_id, tool_call_id). Safe under
// concurrent calls for the same key (AC-14) and for different keys in the
// same turn (AC-15): the merge is expressed entirely in the statement's
// conflict clause, never in Go-level read-then-write.
func (r *Repository) UpsertSubagentContext(ctx context.Context, sc *models.SubagentContext) error {
	if sc.ID == "" {
		sc.ID = uuid.New().String()
	}
	if sc.Source == "" {
		sc.Source = subagentContextSourceLive
	}
	if sc.AgentExecutionID == "" {
		sc.AgentExecutionID = subagentContextUnknownExecutionID
	}
	now := time.Now().UTC()
	if sc.ObservedAt.IsZero() {
		sc.ObservedAt = now
	}
	if sc.UpdatedAt.IsZero() {
		sc.UpdatedAt = now
	}

	_, err := r.db.ExecContext(ctx, r.db.Rebind(upsertSubagentContextSQL),
		sc.ID, sc.TaskSessionID, sc.TaskID, sc.TurnID, sc.ToolCallID, sc.AgentExecutionID, sc.ParentToolCallID,
		sc.SubagentType, sc.Description, sc.AgentID, sc.ChildSessionID, sc.Model,
		sc.AgentStatus, sc.ToolStatus, dialect.BoolToInt(sc.IsAsync), sc.TotalTokens, sc.ToolUseCount,
		sc.DurationMs, sc.Source, sc.ObservedAt, sc.SettledAt, sc.UpdatedAt,
	)
	return err
}

const selectSubagentContextColumns = `
	id, task_session_id, task_id, turn_id, tool_call_id, agent_execution_id, parent_tool_call_id,
	subagent_type, description, agent_id, child_session_id, model,
	agent_status, tool_status, is_async, total_tokens, tool_use_count,
	duration_ms, source, observed_at, settled_at, updated_at
`

const selectSubagentContextByCallSQL = `
	SELECT ` + selectSubagentContextColumns + `
	FROM task_session_subagents
	WHERE task_session_id = ? AND agent_execution_id = ? AND tool_call_id = ?
`

func normalizeSubagentExecutionID(executionID string) string {
	if strings.TrimSpace(executionID) == "" {
		return subagentContextUnknownExecutionID
	}
	return executionID
}

// GetSubagentContextByCall returns the durable invocation binding for the same
// session, execution, and launching tool call. Absence is reported as
// sql.ErrNoRows so callers can preserve unresolved output instead of borrowing
// another execution's or turn's ownership.
func (r *Repository) GetSubagentContextByCall(
	ctx context.Context,
	sessionID, executionID, toolCallID string,
) (*models.SubagentContext, error) {
	if sessionID == "" || toolCallID == "" {
		return nil, sql.ErrNoRows
	}
	sc := &models.SubagentContext{}
	var isAsync int
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(selectSubagentContextByCallSQL),
		sessionID, normalizeSubagentExecutionID(executionID), toolCallID,
	).Scan(
		&sc.ID, &sc.TaskSessionID, &sc.TaskID, &sc.TurnID, &sc.ToolCallID, &sc.AgentExecutionID, &sc.ParentToolCallID,
		&sc.SubagentType, &sc.Description, &sc.AgentID, &sc.ChildSessionID, &sc.Model,
		&sc.AgentStatus, &sc.ToolStatus, &isAsync, &sc.TotalTokens, &sc.ToolUseCount,
		&sc.DurationMs, &sc.Source, &sc.ObservedAt, &sc.SettledAt, &sc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	sc.IsAsync = isAsync == 1
	return sc, nil
}

// resolveCanonicalDeliveryChildOriginTx resolves a child frame's ParentToolCallID
// against the durable invocation binding in the same session and execution.
// Missing bindings, unbound turns, foreign turns, and explicit conflicting
// turn identities remain unresolved instead of borrowing the latest active
// turn. Database errors are returned so the projection transaction and cursor
// roll back together.
func (r *Repository) resolveCanonicalDeliveryChildOriginTx(
	ctx context.Context,
	tx *sqlx.Tx,
	event *models.AgentDeliveryEvent,
	agentEvent streams.AgentEvent,
) (string, bool, error) {
	if agentEvent.ParentToolCallID == "" {
		return "", false, nil
	}
	var turnID sql.NullString
	err := tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT turn_id FROM task_session_subagents
		WHERE task_session_id = ? AND agent_execution_id = ? AND tool_call_id = ?`),
		event.SessionID, normalizeSubagentExecutionID(event.ExecutionID), agentEvent.ParentToolCallID,
	).Scan(&turnID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("load canonical child invocation binding: %w", err)
	}
	if !turnID.Valid || strings.TrimSpace(turnID.String) == "" {
		return "", false, nil
	}
	if agentEvent.TurnID != "" && agentEvent.TurnID != turnID.String {
		return "", false, nil
	}
	var member int
	err = tx.QueryRowxContext(ctx, tx.Rebind(`
		SELECT 1 FROM task_session_turns WHERE id = ? AND task_session_id = ?`),
		turnID.String, event.SessionID,
	).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("validate canonical child origin turn: %w", err)
	}
	return turnID.String, true, nil
}

// ListSubagentContextsBySession returns every subagent context for a session,
// ordered observed_at ASC, tool_call_id ASC, agent_execution_id ASC. This is
// AC-13's read order: tool_call_id is the primary tiebreak (unique within a
// session by construction, stable across replays, and total on its own once
// agent_execution_id is folded in for the cross-execution-collision case),
// agent_execution_id the final tiebreak — the generated id is deliberately
// never used.
func (r *Repository) ListSubagentContextsBySession(ctx context.Context, sessionID string) ([]*models.SubagentContext, error) {
	return r.listSubagentContexts(ctx, "task_session_id", sessionID)
}

// ListSubagentContextsByTurn returns every subagent context recorded under a
// turn, in the same observed_at ASC, tool_call_id ASC, agent_execution_id ASC
// order. A subagent whose tool_call_id was later re-attributed away from this
// turn (AC-2a preserves the original turn) never appears here for the newer
// turn.
func (r *Repository) ListSubagentContextsByTurn(ctx context.Context, turnID string) ([]*models.SubagentContext, error) {
	return r.listSubagentContexts(ctx, "turn_id", turnID)
}

// listSubagentContexts concatenates column directly into the query. Safe by
// construction ONLY because both call sites above pass a hardcoded literal
// ("task_session_id", "turn_id") — column must never be, or be derived from,
// caller/request input.
func (r *Repository) listSubagentContexts(ctx context.Context, column, value string) ([]*models.SubagentContext, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+selectSubagentContextColumns+`
		FROM task_session_subagents
		WHERE `+column+` = ?
		ORDER BY observed_at ASC, tool_call_id ASC, agent_execution_id ASC
	`), value)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var result []*models.SubagentContext
	for rows.Next() {
		sc := &models.SubagentContext{}
		var isAsync int
		if err := rows.Scan(
			&sc.ID, &sc.TaskSessionID, &sc.TaskID, &sc.TurnID, &sc.ToolCallID, &sc.AgentExecutionID, &sc.ParentToolCallID,
			&sc.SubagentType, &sc.Description, &sc.AgentID, &sc.ChildSessionID, &sc.Model,
			&sc.AgentStatus, &sc.ToolStatus, &isAsync, &sc.TotalTokens, &sc.ToolUseCount,
			&sc.DurationMs, &sc.Source, &sc.ObservedAt, &sc.SettledAt, &sc.UpdatedAt,
		); err != nil {
			return nil, err
		}
		sc.IsAsync = isAsync == 1
		result = append(result, sc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
