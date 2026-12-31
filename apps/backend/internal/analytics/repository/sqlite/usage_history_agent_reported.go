package sqlite

import (
	"context"
	"strings"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kdlbs/kandev/pluginsdk"
)

// agentReportedUsageTx computes the first-row agent completeness status from
// finished turns and immutable native events. Zero tokens or cost, partial
// token evidence, unpriced or estimated cost, and accepted counter gaps do not
// qualify. Active turns do not enter the sum until they finish.
func (r *Repository) agentReportedUsageTx(ctx context.Context, tx *sqlx.Tx, sessionID string) (*pluginsdk.UsageAgentReportedUsageV1, error) {
	if sessionID == "" {
		return nil, nil
	}
	var turns, missingTurns, badEvents int64
	var input, output, cacheRead, cacheWrite, reasoning, total, cost int64
	err := tx.QueryRowxContext(ctx, r.db.Rebind(`SELECT
		COUNT(DISTINCT t.id),
		COALESCE(SUM(CASE WHEN e.usage_event_id IS NULL THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN e.usage_event_id IS NOT NULL AND (
			LOWER(COALESCE(e.usage_completeness,'')) IN ('partial','incomplete','estimated') OR
			e.cost_source NOT IN ('provider_reported','reported','actual') OR
			e.estimated <> 0 OR e.tokens_total <= 0 OR e.cost_subcents <= 0) THEN 1 ELSE 0 END),0),
		COALESCE(SUM(COALESCE(e.tokens_in,0)),0),
		COALESCE(SUM(COALESCE(e.tokens_out,0)),0),
		COALESCE(SUM(COALESCE(e.tokens_cached_read,0)),0),
		COALESCE(SUM(COALESCE(e.tokens_cached_write,0)),0),
		COALESCE(SUM(COALESCE(e.reasoning_output_tokens,COALESCE(e.tokens_thought,0))),0),
		COALESCE(SUM(e.tokens_total),0),
		COALESCE(SUM(e.cost_subcents),0)
		FROM task_session_turns t
		LEFT JOIN task_usage_events e ON e.session_id = t.task_session_id AND e.turn_id = t.id
		WHERE t.task_session_id = ? AND t.completed_at IS NOT NULL`), sessionID).
		Scan(&turns, &missingTurns, &badEvents, &input, &output, &cacheRead, &cacheWrite, &reasoning, &total, &cost)
	if err != nil {
		if strings.Contains(err.Error(), "no such column: e.") || (strings.Contains(err.Error(), "column e.") && strings.Contains(err.Error(), "does not exist")) {
			// Minimal/legacy fixtures may omit native event columns; that
			// evidence cannot prove a complete report.
			return nil, nil
		}
		return nil, err
	}
	qualified := turns > 0 && missingTurns == 0 && badEvents == 0 && total > 0 && cost > 0
	if qualified {
		gap, err := r.agentReportedReceiptGapTx(ctx, tx, sessionID)
		if err != nil {
			return nil, err
		}
		qualified = !gap
	}
	return &pluginsdk.UsageAgentReportedUsageV1{
		Reported: qualified,
		Tokens: &pluginsdk.UsageTokenAmountsV1{
			InputTokens: &input, OutputTokens: &output, CacheReadTokens: &cacheRead,
			CacheWriteTokens: &cacheWrite, ReasoningTokens: &reasoning, TotalTokens: &total,
		},
		CostSubcents: cost, Currency: "USD",
	}, nil
}

func (r *Repository) agentReportedReceiptGapTx(
	ctx context.Context, tx *sqlx.Tx, sessionID string,
) (bool, error) {
	receiptsExist, err := db.TableExistsContext(ctx, tx, "task_usage_receipts")
	if err != nil {
		return false, err
	}
	if !receiptsExist {
		return false, nil
	}
	var gap bool
	err = tx.GetContext(ctx, &gap, r.db.Rebind(`SELECT EXISTS(SELECT 1 FROM task_usage_receipts r
		WHERE r.session_id = ? AND r.status = 'gap' AND r.turn_id IN (
			SELECT t.id FROM task_session_turns t WHERE t.task_session_id = ? AND t.completed_at IS NOT NULL))`),
		sessionID, sessionID)
	return gap, err
}

func (r *Repository) attachAgentReportedUsageTx(ctx context.Context, tx *sqlx.Tx, target *retainedTarget) error {
	if target == nil || target.SessionID == "" || target.SourceScopeStatus != usageSourceEligible {
		return nil
	}
	reported, err := r.agentReportedUsageTx(ctx, tx, target.SessionID)
	if err != nil {
		return err
	}
	target.AgentReportedUsage = reported
	return nil
}

func scalarUsageToken(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
