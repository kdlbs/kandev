package sqlite

import (
	"context"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/analytics/models"
)

// usageNativeWindow totals the agent-reported points inside one transcript
// window. Gaps counts points without proven, complete token evidence.
type usageNativeWindow struct {
	Points     int64 `db:"points"`
	Tokens     int64 `db:"tokens"`
	Cost       int64 `db:"cost"`
	Gaps       int64 `db:"gaps"`
	Unreported int64 `db:"unreported"`
	Unpriced   int64 `db:"unpriced"`
}

// preferNativeUsageTx picks one source per metric when a transcript window and
// agent-reported points describe the same work. The two are never added.
//
// A positive report for every finished turn is authoritative, whatever the
// transcript estimate says. Without a reported cost, complete native tokens are
// kept only when the transcript has no more. A native zero is weak evidence
// because agents also send it when they have no measurement.
func (r *Repository) preferNativeUsageTx(ctx context.Context, tx *sqlx.Tx, scope, work string, choice *usageSegmentChoice) error {
	window, costOnly, ok := choice.transcriptWindow()
	if !ok {
		return nil
	}
	native, err := r.usageNativeWindowTx(ctx, tx, scope, work, window)
	if err != nil || native.Points == 0 {
		return err
	}
	// Without transcript tokens only a complete agent report can be compared.
	if costOnly && !native.reported() {
		return nil
	}
	if native.Tokens <= 0 && native.Cost <= 0 {
		choice.Ambiguous = choice.Rival
	}
	if !native.covers(choice.TokenQuality.Tokens) {
		return nil
	}
	missing, err := r.usageUnreportedTurnsTx(ctx, tx, scope, work, window)
	if err != nil || missing {
		return err
	}
	choice.preferNative(native)
	return nil
}

func (native usageNativeWindow) reported() bool { return native.Unreported == 0 }

func (native usageNativeWindow) covers(transcriptTokens int64) bool {
	return native.Gaps == 0 && native.Tokens > 0 && (native.reported() || native.Tokens >= transcriptTokens)
}

func (choice *usageSegmentChoice) preferNative(native usageNativeWindow) {
	bundle := usageSourceBundle(usageSourceNative, usageSegmentUnpartitioned)
	choice.Tokens = bundle
	choice.Ambiguous = choice.Rival && !native.reported()
	priced := native.Unpriced == 0 && native.Cost > 0 &&
		choice.CostQuality.Basis < usageCostBasisRank(models.UsageCostBasisReported)
	if native.reported() || priced || choice.Cost == "" {
		choice.Cost = bundle
	}
}

// transcriptWindow returns the collector window that competes with native
// points. Metrics from different windows have no common total to compare.
func (choice usageSegmentChoice) transcriptWindow() (window usageSegmentWindow, costOnly, ok bool) {
	tokens, cost := choice.TokenQuality, choice.CostQuality
	quality := tokens
	costOnly = (!tokens.Present || !tokens.Coarse) && cost.Coarse
	if costOnly {
		quality = cost
	}
	if !quality.Present || !quality.Coarse || !quality.Known || quality.Window.Start == nil || quality.Window.End == nil {
		return usageSegmentWindow{}, false, false
	}
	return quality.Window, costOnly, costOnly || !cost.Present || cost.Coverage == tokens.Coverage
}

func (r *Repository) usageNativeWindowTx(ctx context.Context, tx *sqlx.Tx, scope, work string, window usageSegmentWindow) (usageNativeWindow, error) {
	var total usageNativeWindow
	for _, table := range []string{usageMeasurementsTable, usageBucketsTable} {
		var part usageNativeWindow
		if err := tx.GetContext(ctx, &part, r.db.Rebind(`SELECT COUNT(*) AS points,
			COALESCE(SUM(total_tokens),0) AS tokens,COALESCE(SUM(cost_subcents),0) AS cost,
			COALESCE(SUM(CASE WHEN total_tokens IS NULL OR coverage<>'complete' OR work_status<>'proven' THEN 1 ELSE 0 END),0) AS gaps,
			COALESCE(SUM(CASE WHEN cost_basis='reported' AND cost_subcents>0 THEN 0 ELSE 1 END),0) AS unreported,
			COALESCE(SUM(CASE WHEN cost_subcents IS NULL THEN 1 ELSE 0 END),0) AS unpriced
			FROM `+table+` WHERE scope_id=? AND selection_partition=? AND retired=0 AND source='native'
				AND selection_scan_key>=? AND selection_scan_key<?`),
			scope, work, usageSegmentTimeKey(window.Start), usageSegmentTimeKey(window.End)); err != nil {
			return total, err
		}
		total.Points += part.Points
		total.Tokens += part.Tokens
		total.Cost += part.Cost
		total.Gaps += part.Gaps
		total.Unreported += part.Unreported
		total.Unpriced += part.Unpriced
	}
	return total, nil
}

// usageUnreportedTurnsTx reports whether a finished turn overlapping the window has no
// native usage event. An open turn has not reported yet and does not count.
func (r *Repository) usageUnreportedTurnsTx(ctx context.Context, tx *sqlx.Tx, scope, work string, window usageSegmentWindow) (bool, error) {
	var missing bool
	err := tx.GetContext(ctx, &missing, r.db.Rebind(`SELECT EXISTS(SELECT 1 FROM task_session_turns t
		WHERE t.completed_at IS NOT NULL AND t.started_at<? AND t.completed_at>=?
			AND t.task_session_id IN (
				SELECT session_id FROM `+usageMeasurementsTable+` WHERE scope_id=? AND selection_partition=? AND retired=0
				UNION SELECT session_id FROM `+usageBucketsTable+` WHERE scope_id=? AND selection_partition=? AND retired=0)
			AND NOT EXISTS (SELECT 1 FROM task_usage_events e WHERE e.session_id=t.task_session_id AND e.turn_id=t.id))`),
		window.End.UTC(), window.Start.UTC(), scope, work, scope, work)
	return missing, err
}
