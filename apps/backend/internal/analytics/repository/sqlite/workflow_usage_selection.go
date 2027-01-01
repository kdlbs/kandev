package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"

	"github.com/kandev/kandev/internal/analytics/models"
	"github.com/kandev/kandev/internal/task/stepusage"
)

// selectedWorkflowEvents projects each selected metric with its own provenance.
func selectedWorkflowEvents(input stepusage.Input, facts []models.UsageCanonicalFact) []stepusage.Event {
	return selectedWorkflowEventsWithSplits(input, facts, nil)
}

func selectedWorkflowEventsWithSplits(input stepusage.Input, facts []models.UsageCanonicalFact, splits map[string][]usageAggregateSplit) []stepusage.Event {
	evidence := selectedWorkflowEvidence{
		native: make(map[string]stepusage.Event, len(input.Events)),
		turns:  indexWorkflowTurns(input.Turns),
	}
	for _, event := range input.Events {
		if event.ID != "" {
			evidence.native[event.ID] = event
		}
	}
	events := make([]stepusage.Event, 0, len(facts))
	for _, fact := range facts {
		if !fact.TokenMetricAbsent && fact.TokenSource != nil {
			base := evidence.tokenEvent(fact, fact.TokenSource)
			events = appendMetricEvents(events, base, fact, fact.TokenSource, splits, true)
		}
		source := fact.CostSource
		if source == nil {
			// Usage without a selected price stays visible as unpriced.
			source = fact.TokenSource
		}
		if !fact.CostMetricAbsent && source != nil {
			base := evidence.costEvent(fact, source)
			events = appendMetricEvents(events, base, fact, source, splits, false)
		}
	}
	return events
}

func appendMetricEvents(events []stepusage.Event, base stepusage.Event, fact models.UsageCanonicalFact, source *models.UsageMetricSource, splits map[string][]usageAggregateSplit, tokens bool) []stepusage.Event {
	rows := splits[usageOwnershipFactSplitKey(source.ItemID, fact.Measurement.Revision)]
	if source.Source == usageSourceNative || len(rows) == 0 {
		return append(events, base)
	}
	added := 0
	for _, row := range rows {
		if tokens {
			if !row.TokensPresent {
				continue
			}
			event := base
			event.Stamp = row.Stamp
			event.Tokens = stepusage.Tokens{
				In: splitTokenValue(row.InputTokens), CachedRead: splitTokenValue(row.CacheReadTokens),
				CachedWrite: splitTokenValue(row.CacheWriteTokens), Out: splitTokenValue(row.OutputTokens),
				Thought: splitTokenValue(row.ReasoningTokens), Total: splitTokenValue(row.TotalTokens),
			}
			events = append(events, event)
			added++
			continue
		}
		if !row.CostPresent {
			continue
		}
		event := base
		event.Stamp = row.Stamp
		if row.CostAmountPresent && row.CostSubcents != nil {
			event.Cost = *row.CostSubcents
			basis := row.CostBasis
			if basis == "" {
				basis = fact.Measurement.CostBasis
			}
			event.CostSource = basis
			event.Estimated = fact.Measurement.Estimated || basis == models.UsageCostBasisEstimated
		} else {
			event.Cost = 0
			event.CostSource = stepusage.CostSourceUnpriced
			event.Estimated = false
		}
		events = append(events, event)
		added++
	}
	if added == 0 {
		return append(events, base)
	}
	return events
}

func splitTokenValue(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

type selectedWorkflowEvidence struct {
	native map[string]stepusage.Event
	turns  workflowTurnIndex
}

func (e selectedWorkflowEvidence) tokenEvent(fact models.UsageCanonicalFact, source *models.UsageMetricSource) stepusage.Event {
	m := fact.Measurement
	out := stepusage.Event{Model: m.Model, SessionID: m.SessionID}
	if m.CoverageStart != nil {
		out.OccurredAt = *m.CoverageStart
	}
	if source.Source != usageSourceNative {
		out.Stamp, out.ProfileID = e.turns.attribute(m)
		out.Tokens = selectedWorkflowTokens(m)
		out.TokensAbsent = !usageMeasurementHasCanonicalTokens(m)
		out.TokensPartial = out.TokensAbsent || fact.Partial || m.Coverage != models.UsageCoverageComplete
		out.CostAbsent = true
		return out
	}
	if evidence, ok := e.native[source.ItemID]; ok &&
		evidence.SessionID == m.SessionID && out.OccurredAt.Equal(evidence.OccurredAt) {
		out.TurnID, out.Stamp = evidence.TurnID, evidence.Stamp
		out.ProfileID, out.NativeScope = evidence.ProfileID, evidence.NativeScope
	}
	out.Tokens = selectedWorkflowTokens(m)
	out.TokensAbsent = !usageMeasurementHasCanonicalTokens(m)
	out.TokensPartial = out.TokensAbsent || fact.Partial || m.Coverage != models.UsageCoverageComplete
	out.CostAbsent = true
	return out
}

func (e selectedWorkflowEvidence) costEvent(fact models.UsageCanonicalFact, source *models.UsageMetricSource) stepusage.Event {
	m := fact.Measurement
	out := stepusage.Event{Model: m.Model, SessionID: m.SessionID}
	if m.CoverageStart != nil {
		out.OccurredAt = *m.CoverageStart
	}
	if source.Source != usageSourceNative {
		out.Stamp, out.ProfileID = e.turns.attribute(m)
	} else if evidence, ok := e.native[source.ItemID]; ok &&
		evidence.SessionID == m.SessionID && out.OccurredAt.Equal(evidence.OccurredAt) {
		out.TurnID, out.Stamp = evidence.TurnID, evidence.Stamp
		out.ProfileID, out.NativeScope = evidence.ProfileID, evidence.NativeScope
	}
	out.TokensAbsent = true
	out.CostSource = stepusage.CostSourceUnpriced
	if price := m.CostSubcents; price != nil && m.Currency == ownershipCostCurrencyUSD {
		out.Cost, out.CostSource = *price, m.CostBasis
		out.Estimated = m.Estimated || out.CostSource == models.UsageCostBasisEstimated
	}
	out.CostPartial = fact.Partial || m.CostCoverage != models.UsageCoverageComplete
	return out
}

func selectedWorkflowTokens(m models.SessionUsageMeasurement) stepusage.Tokens {
	return stepusage.Tokens{
		In: selectedUsageAmount(m.InputTokens), CachedRead: selectedUsageAmount(m.CacheReadTokens),
		CachedWrite: selectedUsageAmount(m.CacheWriteTokens), Out: selectedUsageAmount(m.OutputTokens),
		Thought: selectedUsageAmount(m.ReasoningTokens), Total: selectedUsageAmount(m.TotalTokens),
		Reasoning: selectedUsageAmount(m.ReasoningOutputTokens),
	}
}

func selectedUsageAmount(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

// ReadSelectedTaskWorkflowUsage reads the authorized task and its last published
// selected facts in one snapshot. A nil report requests the native fallback, and
// the flag says whether a publication is still expected to replace it.
func (r *Repository) ReadSelectedTaskWorkflowUsage(ctx context.Context, workspaceID, taskID string, now time.Time) (*stepusage.Report, bool, error) {
	if !r.usageHistoryIsEnabled() || r.stepUsage == nil || workspaceID == "" {
		return nil, false, nil
	}
	ctx, release, err := r.beginAnalyticsOperation(ctx)
	if err != nil {
		return nil, false, err
	}
	defer release()
	tx, err := r.ro.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	scope, err := selectedTaskScope(ctx, tx, workspaceID, taskID)
	if err != nil || scope == "" {
		return nil, false, err
	}
	snapshot, err := r.usageReportingReadSnapshotTx(ctx, tx, scope)
	if err != nil || snapshot.Generation == "" {
		return nil, snapshot.Pending, err
	}
	read, err := r.stepUsage(ctx, tx, workspaceID, now)
	if err != nil {
		return nil, false, err
	}
	rows, err := read(ctx, []string{taskID})
	if err != nil {
		return nil, false, err
	}
	evidence := rows[taskID]
	if evidence == nil {
		return nil, false, repoerrors.ErrTaskNotFound
	}
	if err := evidence.Reconcile(stepusage.Build(evidence.Input, stepusage.Options{})); err != nil {
		return nil, false, err
	}
	filter := models.SessionUsageFilter{TaskIDs: []string{taskID}}
	facts, err := selectedWorkflowFacts(ctx, tx, scope, snapshot.generation, filter)
	if err != nil {
		return nil, false, err
	}
	splits, err := loadUsageOwnershipSplitsTx(ctx, tx, scope, facts)
	if err != nil {
		return nil, false, err
	}
	evidence.Selected = &stepusage.Selection{Lifetime: selectedWorkflowEventsWithSplits(evidence.Input, facts, splits)}
	report := stepusage.Build(evidence.UsageInput(stepusage.Window{}), stepusage.Options{})
	report.UsageSource = "selected"
	report.UsagePending = snapshot.Pending
	return &report, snapshot.Pending, nil
}

func selectedTaskScope(ctx context.Context, tx *sqlx.Tx, workspaceID, taskID string) (string, error) {
	var org string
	err := tx.GetContext(ctx, &org, tx.Rebind(`SELECT COALESCE(w.org_id, '') FROM tasks t
		JOIN workspaces w ON w.id=t.workspace_id WHERE t.id=? AND w.id=?`), taskID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", repoerrors.ErrTaskNotFound
	}
	if err != nil {
		return "", err
	}
	return readableWorkflowScope(ctx, tx, workspaceID, org)
}

func readableWorkflowScope(ctx context.Context, tx *sqlx.Tx, workspaceID, org string) (string, error) {
	var erased bool
	err := tx.GetContext(ctx, &erased, tx.Rebind(`SELECT EXISTS(SELECT 1 FROM usage_scope_fences
		WHERE state <> 'active' AND ((fence_kind='workspace' AND fence_id=?) OR (fence_kind='organization' AND fence_id=?)))`), workspaceID, org)
	if err != nil || erased {
		return "", err
	}
	return usageScopeID(workspaceID, org), nil
}

func selectedWorkflowFacts(ctx context.Context, tx *sqlx.Tx, scope, generation string, filter models.SessionUsageFilter) ([]models.UsageCanonicalFact, error) {
	query, args := projectedUsageFactBaseQuery(scope, generation, filter)
	rows, err := tx.QueryxContext(ctx, tx.Rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var facts []models.UsageCanonicalFact
	for rows.Next() {
		var payload usageProjectedFactPayload
		if err := rows.StructScan(&payload); err != nil {
			return nil, err
		}
		var fact models.UsageCanonicalFact
		if err := decodeUsageProjection(payload.Payload, &fact); err != nil {
			return nil, err
		}
		if !payload.KeepTokens {
			clearUsageFactTokens(&fact)
		}
		if !payload.KeepCost {
			clearUsageFactCost(&fact)
		}
		facts = append(facts, fact)
	}
	return facts, rows.Err()
}

type workflowUsagePublication struct {
	scope, generation string
}

func (r *Repository) workflowUsagePublication(ctx context.Context, tx *sqlx.Tx, workspaceID string) (workflowUsagePublication, error) {
	if !r.usageHistoryIsEnabled() {
		return workflowUsagePublication{}, nil
	}
	var org string
	if err := tx.GetContext(ctx, &org, tx.Rebind(`SELECT COALESCE(org_id, '') FROM workspaces WHERE id=?`), workspaceID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return workflowUsagePublication{}, nil
		}
		return workflowUsagePublication{}, err
	}
	scope, err := readableWorkflowScope(ctx, tx, workspaceID, org)
	if err != nil || scope == "" {
		return workflowUsagePublication{}, err
	}
	snapshot, err := r.usageReportingReadSnapshotTx(ctx, tx, scope)
	if err != nil || snapshot.Generation == "" {
		return workflowUsagePublication{}, err
	}
	return workflowUsagePublication{scope, snapshot.generation}, nil
}

func (p workflowUsagePublication) selectBatch(ctx context.Context, tx *sqlx.Tx, ids []string, evidence map[string]*stepusage.Evidence, window stepusage.Window) error {
	if p.generation == "" {
		return nil
	}
	filter := models.SessionUsageFilter{TaskIDs: ids}
	lifetime, err := selectedWorkflowFacts(ctx, tx, p.scope, p.generation, filter)
	if err != nil {
		return err
	}
	lifetimeSplits, err := loadUsageOwnershipSplitsTx(ctx, tx, p.scope, lifetime)
	if err != nil {
		return err
	}
	byTask := groupWorkflowFacts(lifetime)
	timed := byTask
	timedSplits := lifetimeSplits
	if !window.From.IsZero() || !window.To.IsZero() {
		filter.GroupBy = "day"
		if !window.From.IsZero() {
			filter.Start = &window.From
		}
		if !window.To.IsZero() {
			filter.End = &window.To
		}
		facts, err := selectedWorkflowFacts(ctx, tx, p.scope, p.generation, filter)
		if err != nil {
			return err
		}
		timedSplits, err = loadUsageOwnershipSplitsTx(ctx, tx, p.scope, facts)
		if err != nil {
			return err
		}
		timed = groupWorkflowFacts(facts)
	}
	for id, found := range evidence {
		found.Selected = &stepusage.Selection{
			Lifetime: selectedWorkflowEventsWithSplits(found.Input, byTask[id], lifetimeSplits),
			Dated:    clampSelectedEvents(selectedWorkflowEventsWithSplits(found.Input, timed[id], timedSplits), window.From),
		}
	}
	return nil
}

// clampSelectedEvents keeps an aggregate that starts before the window but
// overlaps it. Its amount cannot be divided, so it is disclosed as partial.
func clampSelectedEvents(events []stepusage.Event, from time.Time) []stepusage.Event {
	for i := range events {
		event := &events[i]
		if from.IsZero() || event.OccurredAt.IsZero() || !event.OccurredAt.Before(from) {
			continue
		}
		event.OccurredAt = from
		event.TokensPartial = !event.TokensAbsent || event.TokensPartial
		event.CostPartial = !event.CostAbsent || event.CostPartial
	}
	return events
}

func groupWorkflowFacts(facts []models.UsageCanonicalFact) map[string][]models.UsageCanonicalFact {
	out := make(map[string][]models.UsageCanonicalFact)
	for _, fact := range facts {
		id := fact.Measurement.TaskID
		out[id] = append(out[id], fact)
	}
	return out
}

// ReadSelectedSessionUsage returns the user-facing session summary from one
// publication, while leaving native event and turn endpoints untouched.
func (r *Repository) ReadSelectedSessionUsage(ctx context.Context, workspaceID, taskID, sessionID string) (*taskmodels.TaskUsageTotals, bool, error) {
	if !r.usageHistoryIsEnabled() || workspaceID == "" {
		return nil, false, nil
	}
	ctx, release, err := r.beginAnalyticsOperation(ctx)
	if err != nil {
		return nil, false, err
	}
	defer release()
	tx, err := r.ro.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	scope, err := selectedTaskScope(ctx, tx, workspaceID, taskID)
	if err != nil || scope == "" {
		return nil, false, err
	}
	var bound bool
	if err := tx.GetContext(ctx, &bound, tx.Rebind(`SELECT EXISTS(SELECT 1 FROM task_sessions WHERE id=? AND task_id=?)`), sessionID, taskID); err != nil {
		return nil, false, err
	}
	if !bound {
		return nil, false, repoerrors.ErrTaskNotFound
	}
	snapshot, err := r.usageReportingReadSnapshotTx(ctx, tx, scope)
	if err != nil || snapshot.Generation == "" {
		return nil, snapshot.Pending, err
	}
	filter := models.SessionUsageFilter{TaskIDs: []string{taskID}, SessionIDs: []string{sessionID}}
	facts, err := selectedWorkflowFacts(ctx, tx, scope, snapshot.generation, filter)
	if err != nil {
		return nil, false, err
	}
	splits, err := loadUsageOwnershipSplitsTx(ctx, tx, scope, facts)
	if err != nil {
		return nil, false, err
	}
	report := stepusage.Build(stepusage.Input{Events: selectedWorkflowEventsWithSplits(stepusage.Input{}, facts, splits)}, stepusage.Options{})
	return selectedSessionTotals(report.Totals.Usage, snapshot.Pending), snapshot.Pending, nil
}

func selectedSessionTotals(usage stepusage.Usage, pending bool) *taskmodels.TaskUsageTotals {
	cost := usage.Cost()
	return &taskmodels.TaskUsageTotals{
		TokensIn: usage.Tokens.In, TokensCachedRead: usage.Tokens.CachedRead, TokensCachedWrite: usage.Tokens.CachedWrite,
		TokensOut: usage.Tokens.Out, TokensThought: usage.Tokens.Thought, TokensTotal: usage.Tokens.Total, CostSubcents: cost.Value,
		EventCount: int64(usage.Events), EstimatedEventCount: int64(usage.Estimated), UnpricedEventCount: int64(usage.Unpriced),
		OutputTokensComplete: usage.HasTokens() && !usage.TokenPartial,
		CoverageComplete:     !pending && !usage.TokenPartial && !cost.IsPartial(),
		Display:              &taskmodels.UsageDisplayMetadata{Source: "selected", Pending: pending, CostKnown: cost.Known, CostPartial: cost.IsPartial(), TokensKnown: usage.HasTokens()},
	}
}
