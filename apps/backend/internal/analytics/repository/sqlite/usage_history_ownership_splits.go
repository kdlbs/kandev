package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/analytics/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/stepusage"
	"github.com/kdlbs/kandev/pluginsdk"
)

type ownershipSplitContribution struct {
	Stamp    stepusage.Stamp
	Tokens   *pluginsdk.UsageTokenAmountsV1
	ExactUSD *float64
	Rank     int64
	Ordinal  int64
	Identity string
}

type usageAggregateSplit struct {
	ItemID            string
	Revision          int64
	BindingID         string
	Stamp             stepusage.Stamp
	TokensPresent     bool
	InputTokens       *int64
	OutputTokens      *int64
	CacheReadTokens   *int64
	CacheWriteTokens  *int64
	ReasoningTokens   *int64
	TotalTokens       *int64
	CostPresent       bool
	CostAmountPresent bool
	CostSubcents      *int64
	Currency          string
	CostBasis         string
}

func usageOwnershipFactSplitKey(itemID string, revision int64) string {
	return itemID + "|" + strconv.FormatInt(revision, 10)
}

func (r *Repository) replaceUsageOwnershipAggregateSplitsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	generation usageOwnershipGenerationRow,
	group *ownershipUsageAggregate,
	itemID string,
	revision int64,
) error {
	if group == nil || len(group.Contributions) == 0 {
		return nil
	}
	if itemID == "" {
		return errors.New("usage ownership aggregate split requires its published item")
	}
	rows, err := ownershipSplitRowsForAggregate(group, itemID, revision)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_ownership_aggregate_splits
		WHERE scope_id=? AND collector=? AND item_id=?`), generation.ScopeID, generation.Collector, itemID); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := tx.ExecContext(ctx, r.db.Rebind(`INSERT INTO usage_ownership_aggregate_splits
			(scope_id,collector,item_id,revision,binding_id,step_id,transition_id,tokens_present,
			 input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,total_tokens,
			 cost_present,cost_amount_present,cost_subcents,currency,cost_basis)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`),
			generation.ScopeID, generation.Collector, row.ItemID, row.Revision, row.BindingID,
			row.Stamp.StepID, row.Stamp.TransitionID, boolInt(row.TokensPresent),
			row.InputTokens, row.OutputTokens, row.CacheReadTokens, row.CacheWriteTokens, row.ReasoningTokens, row.TotalTokens,
			boolInt(row.CostPresent), boolInt(row.CostAmountPresent), row.CostSubcents, row.Currency, row.CostBasis); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) deleteUsageOwnershipAggregateSplitsTx(ctx context.Context, tx *sqlx.Tx, scope, collector, itemID string) error {
	_, err := tx.ExecContext(ctx, r.db.Rebind(`DELETE FROM usage_ownership_aggregate_splits
		WHERE scope_id=? AND collector=? AND item_id=?`), scope, collector, itemID)
	return err
}

type ownershipSplitTokenAccumulator struct {
	values  [6]int64
	present [6]bool
}

type ownershipSplitStampAccumulator struct {
	stamp     stepusage.Stamp
	tokens    ownershipSplitTokenAccumulator
	exactCost *big.Rat
}

func ownershipSplitTokenFields(tokens *pluginsdk.UsageTokenAmountsV1) [6]*int64 {
	if tokens == nil {
		return [6]*int64{}
	}
	return [6]*int64{
		tokens.InputTokens, tokens.OutputTokens, tokens.CacheReadTokens,
		tokens.CacheWriteTokens, tokens.ReasoningTokens, tokens.TotalTokens,
	}
}

func orderedOwnershipSplitContributions(group *ownershipUsageAggregate) []int {
	order := make([]int, len(group.Contributions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := group.Contributions[order[i]], group.Contributions[order[j]]
		if left.Rank != right.Rank {
			return left.Rank < right.Rank
		}
		if left.Ordinal != right.Ordinal {
			return left.Ordinal < right.Ordinal
		}
		return left.Identity < right.Identity
	})
	return order
}

func accumulateOwnershipSplits(
	group *ownershipUsageAggregate,
	order []int,
) (map[stepusage.Stamp]*ownershipSplitStampAccumulator, []stepusage.Stamp, error) {
	byStamp := make(map[stepusage.Stamp]*ownershipSplitStampAccumulator)
	keys := make([]stepusage.Stamp, 0)
	observation := group.Observation
	tokensPresent := observation.Tokens != nil
	costAmountPresent := observation.Cost != nil && observation.Cost.Amount != nil
	for _, index := range order {
		contribution := group.Contributions[index]
		acc := byStamp[contribution.Stamp]
		if acc == nil {
			acc = &ownershipSplitStampAccumulator{stamp: contribution.Stamp}
			byStamp[contribution.Stamp] = acc
			keys = append(keys, contribution.Stamp)
		}
		if tokensPresent {
			for field, value := range ownershipSplitTokenFields(contribution.Tokens) {
				if value == nil {
					continue
				}
				acc.tokens.values[field] += *value
				acc.tokens.present[field] = true
			}
		}
		if costAmountPresent && contribution.ExactUSD != nil {
			rat := new(big.Rat).SetFloat64(*contribution.ExactUSD)
			if rat == nil {
				return nil, nil, errors.New("usage ownership split cost is not finite")
			}
			if acc.exactCost == nil {
				acc.exactCost = new(big.Rat)
			}
			acc.exactCost.Add(acc.exactCost, rat)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].StepID != keys[j].StepID {
			return keys[i].StepID < keys[j].StepID
		}
		return keys[i].TransitionID < keys[j].TransitionID
	})
	return byStamp, keys, nil
}

func allocateOwnershipSplitCosts(
	keys []stepusage.Stamp,
	byStamp map[stepusage.Stamp]*ownershipSplitStampAccumulator,
	total int64,
) (map[stepusage.Stamp]int64, error) {
	type allocation struct {
		key       stepusage.Stamp
		base      int64
		remainder *big.Rat
	}
	allocations := make([]allocation, 0, len(keys))
	scale := big.NewRat(10000, 1)
	var sum int64
	for _, key := range keys {
		acc := byStamp[key]
		scaled := new(big.Rat)
		if acc.exactCost != nil {
			scaled.Mul(acc.exactCost, scale)
		}
		floor := new(big.Int).Quo(scaled.Num(), scaled.Denom())
		if !floor.IsInt64() {
			return nil, errors.New("usage ownership split cost exceeds retained precision")
		}
		base := floor.Int64()
		remainder := new(big.Rat).Sub(scaled, new(big.Rat).SetInt(floor))
		allocations = append(allocations, allocation{key: key, base: base, remainder: remainder})
		sum += base
	}
	delta := total - sum
	sort.SliceStable(allocations, func(i, j int) bool {
		return allocations[i].remainder.Cmp(allocations[j].remainder) > 0
	})
	for i := int64(0); i < delta && len(allocations) > 0; i++ {
		allocations[i%int64(len(allocations))].base++
	}
	for i := int64(0); i < -delta && len(allocations) > 0; i++ {
		index := int64(len(allocations)-1) - i%int64(len(allocations))
		allocations[index].base--
	}
	allocated := make(map[stepusage.Stamp]int64, len(keys))
	for _, allocation := range allocations {
		allocated[allocation.key] = allocation.base
	}
	return allocated, nil
}

func ownershipSplitRowsForAggregate(
	group *ownershipUsageAggregate,
	itemID string,
	revision int64,
) ([]usageAggregateSplit, error) {
	byStamp, keys, err := accumulateOwnershipSplits(group, orderedOwnershipSplitContributions(group))
	if err != nil {
		return nil, err
	}
	observation := group.Observation
	tokensPresent := observation.Tokens != nil
	costPresent := observation.Cost != nil
	costAmountPresent := costPresent && observation.Cost.Amount != nil
	allocated := map[stepusage.Stamp]int64{}
	if costAmountPresent {
		allocated, err = allocateOwnershipSplitCosts(keys, byStamp, *observation.Cost.Amount)
		if err != nil {
			return nil, err
		}
	}
	rows := make([]usageAggregateSplit, 0, len(keys))
	for _, key := range keys {
		acc := byStamp[key]
		row := usageAggregateSplit{
			ItemID: itemID, Revision: revision, BindingID: group.BindingID, Stamp: key,
			TokensPresent: tokensPresent, CostPresent: costPresent, CostAmountPresent: costAmountPresent,
		}
		fieldPointers := [6]**int64{
			&row.InputTokens, &row.OutputTokens, &row.CacheReadTokens,
			&row.CacheWriteTokens, &row.ReasoningTokens, &row.TotalTokens,
		}
		for field := range fieldPointers {
			if acc.tokens.present[field] {
				value := acc.tokens.values[field]
				*fieldPointers[field] = &value
			}
		}
		if costPresent {
			if observation.Cost.Currency != nil {
				row.Currency = *observation.Cost.Currency
			}
			row.CostBasis = string(observation.Cost.Basis)
			if costAmountPresent {
				amount := allocated[key]
				row.CostSubcents = &amount
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type usageAggregateSplitRow struct {
	ItemID            string `db:"item_id"`
	Revision          int64  `db:"revision"`
	BindingID         string `db:"binding_id"`
	StepID            string `db:"step_id"`
	TransitionID      int64  `db:"transition_id"`
	TokensPresent     int    `db:"tokens_present"`
	InputTokens       *int64 `db:"input_tokens"`
	OutputTokens      *int64 `db:"output_tokens"`
	CacheReadTokens   *int64 `db:"cache_read_tokens"`
	CacheWriteTokens  *int64 `db:"cache_write_tokens"`
	ReasoningTokens   *int64 `db:"reasoning_tokens"`
	TotalTokens       *int64 `db:"total_tokens"`
	CostPresent       int    `db:"cost_present"`
	CostAmountPresent int    `db:"cost_amount_present"`
	CostSubcents      *int64 `db:"cost_subcents"`
	Currency          string `db:"currency"`
	CostBasis         string `db:"cost_basis"`
}

func loadUsageOwnershipSplitsTx(
	ctx context.Context,
	tx *sqlx.Tx,
	scope string,
	facts []models.UsageCanonicalFact,
) (map[string][]usageAggregateSplit, error) {
	ids := make([]string, 0, len(facts))
	seen := make(map[string]struct{}, len(facts))
	for _, fact := range facts {
		for _, source := range []*models.UsageMetricSource{fact.TokenSource, fact.CostSource} {
			if source == nil || source.ItemID == "" {
				continue
			}
			if _, ok := seen[source.ItemID]; ok {
				continue
			}
			seen[source.ItemID] = struct{}{}
			ids = append(ids, source.ItemID)
		}
	}
	result := make(map[string][]usageAggregateSplit)
	if len(ids) == 0 || scope == "" {
		return result, nil
	}
	query, args, err := sqlx.In(`SELECT item_id,revision,binding_id,step_id,transition_id,tokens_present,
		input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,total_tokens,
		cost_present,cost_amount_present,cost_subcents,currency,cost_basis
		FROM usage_ownership_aggregate_splits WHERE scope_id=? AND item_id IN (?)`, scope, ids)
	if err != nil {
		return nil, err
	}
	var rows []usageAggregateSplitRow
	if err := tx.SelectContext(ctx, &rows, tx.Rebind(query), args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[usageOwnershipFactSplitKey(row.ItemID, row.Revision)] = append(result[usageOwnershipFactSplitKey(row.ItemID, row.Revision)], usageAggregateSplit{
			ItemID: row.ItemID, Revision: row.Revision, BindingID: row.BindingID,
			Stamp:         stepusage.Stamp{StepID: row.StepID, TransitionID: row.TransitionID},
			TokensPresent: row.TokensPresent != 0, InputTokens: row.InputTokens, OutputTokens: row.OutputTokens,
			CacheReadTokens: row.CacheReadTokens, CacheWriteTokens: row.CacheWriteTokens,
			ReasoningTokens: row.ReasoningTokens, TotalTokens: row.TotalTokens,
			CostPresent: row.CostPresent != 0, CostAmountPresent: row.CostAmountPresent != 0,
			CostSubcents: row.CostSubcents, Currency: row.Currency, CostBasis: row.CostBasis,
		})
	}
	return result, nil
}

// ownershipSplitResolver matches winning claims to the step stamps recorded on
// their session's turns. A missing/ambiguous match stays Unattributed.
type ownershipSplitResolver struct {
	ctx      context.Context
	repo     *Repository
	tx       *sqlx.Tx
	bindings map[string]string
	turns    map[string]workflowTurnIndex
}

func newOwnershipSplitResolver(ctx context.Context, repo *Repository, tx *sqlx.Tx) *ownershipSplitResolver {
	return &ownershipSplitResolver{ctx: ctx, repo: repo, tx: tx, bindings: map[string]string{}, turns: map[string]workflowTurnIndex{}}
}

func (s *ownershipSplitResolver) stampForWinner(winner ownershipPublishWinner, claim pluginsdk.UsageOwnershipClaimV1) (stepusage.Stamp, error) {
	if s == nil || s.tx == nil {
		return stepusage.Stamp{}, nil
	}
	session, err := s.sessionForBinding(winner.BindingID)
	if err != nil || session == "" {
		return stepusage.Stamp{}, err
	}
	turns, err := s.turnsForSession(session)
	if err != nil {
		return stepusage.Stamp{}, err
	}
	return matchOwnershipClaimStamp(claim, turns[session]), nil
}

func (s *ownershipSplitResolver) sessionForBinding(binding string) (string, error) {
	if binding == "" {
		return "", nil
	}
	if session, ok := s.bindings[binding]; ok {
		return session, nil
	}
	var session string
	err := s.tx.GetContext(s.ctx, &session, s.repo.db.Rebind(`SELECT session_id FROM usage_collection_bindings WHERE binding_id = ? LIMIT 1`), binding)
	if err != nil && err.Error() != "sql: no rows in result set" {
		return "", err
	}
	s.bindings[binding] = session
	return session, nil
}

func (s *ownershipSplitResolver) turnsForSession(session string) (map[string]workflowTurnIndex, error) {
	if index, ok := s.turns[session]; ok {
		return map[string]workflowTurnIndex{session: index}, nil
	}
	var rows []struct {
		ID        string     `db:"id"`
		SessionID string     `db:"task_session_id"`
		StartedAt time.Time  `db:"started_at"`
		EndedAt   *time.Time `db:"completed_at"`
		Metadata  string     `db:"metadata"`
	}
	err := s.tx.SelectContext(s.ctx, &rows, s.repo.db.Rebind(`SELECT id,task_session_id,started_at,completed_at,COALESCE(metadata,'{}') AS metadata
		FROM task_session_turns WHERE task_session_id = ? ORDER BY started_at,id`), session)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") || strings.Contains(err.Error(), "does not exist") {
			s.turns[session] = workflowTurnIndex{}
			return map[string]workflowTurnIndex{session: workflowTurnIndex{}}, nil
		}
		return nil, err
	}
	turns := make([]stepusage.Turn, 0, len(rows))
	for _, row := range rows {
		var metadata map[string]any
		if err := json.Unmarshal([]byte(row.Metadata), &metadata); err != nil {
			metadata = nil
		}
		stamp := stepusage.Stamp{}
		if metadata != nil {
			stamp.StepID = taskmodels.StringFromAny(metadata[taskmodels.TurnMetaKeyWorkflowStepIDAtStart])
			if entry, ok := taskmodels.WorkflowEntryIDFromAny(metadata[taskmodels.TurnMetaKeyWorkflowStepTransitionIDAtStart]); ok && entry > 0 {
				stamp.TransitionID = entry
			}
		}
		turns = append(turns, stepusage.Turn{ID: row.ID, SessionID: row.SessionID, Stamp: stamp, StartedAt: row.StartedAt, EndedAt: row.EndedAt})
	}
	index := indexWorkflowTurns(turns)
	s.turns[session] = index
	return map[string]workflowTurnIndex{session: index}, nil
}

func parseOwnershipClaimTimes(claim pluginsdk.UsageOwnershipClaimV1) (time.Time, time.Time, bool) {
	if claim.FirstOccurrenceAt == nil || claim.LastOccurrenceAt == nil {
		return time.Time{}, time.Time{}, false
	}
	first, err := time.Parse(time.RFC3339Nano, *claim.FirstOccurrenceAt)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	last, err := time.Parse(time.RFC3339Nano, *claim.LastOccurrenceAt)
	if err != nil || last.Before(first) {
		return time.Time{}, time.Time{}, false
	}
	return first, last, true
}

func firstWorkflowTurnIndex(index workflowTurnIndex) []stepusage.Turn {
	for _, sessionTurns := range index {
		return sessionTurns
	}
	return nil
}

func turnContainsTime(turn stepusage.Turn, at time.Time) bool {
	if at.Before(turn.StartedAt) {
		return false
	}
	return turn.EndedAt == nil || !at.After(*turn.EndedAt)
}

func containedTurnStamp(turns []stepusage.Turn, first, last time.Time) stepusage.Stamp {
	for _, turn := range turns {
		if turnContainsTime(turn, first) && turnContainsTime(turn, last) && turn.Stamp.StepID != "" {
			return turn.Stamp
		}
	}
	return stepusage.Stamp{}
}

func overlappingTurns(turns []stepusage.Turn, first, last time.Time) []stepusage.Turn {
	matched := make([]stepusage.Turn, 0)
	for _, turn := range turns {
		if turn.StartedAt.After(last) || (turn.EndedAt != nil && turn.EndedAt.Before(first)) {
			continue
		}
		matched = append(matched, turn)
	}
	return matched
}

func rangeTurnStamp(turns []stepusage.Turn, stamp stepusage.Stamp) stepusage.Stamp {
	if stamp.StepID == "" {
		return stepusage.Stamp{}
	}
	for _, turn := range turns {
		if turn.Stamp.StepID != stamp.StepID {
			return stepusage.Stamp{}
		}
		if turn.Stamp.TransitionID != stamp.TransitionID {
			stamp.TransitionID = 0
		}
	}
	return stamp
}

func matchOwnershipClaimStamp(claim pluginsdk.UsageOwnershipClaimV1, index workflowTurnIndex) stepusage.Stamp {
	first, last, ok := parseOwnershipClaimTimes(claim)
	if !ok {
		return stepusage.Stamp{}
	}
	turns := firstWorkflowTurnIndex(index)
	if len(turns) == 0 {
		return stepusage.Stamp{}
	}
	// A merged range cannot prove messages stayed inside a turn. Attribute only
	// when the whole range lies inside one recorded turn.
	if claim.MessageCount > 1 || first.Equal(last) {
		return containedTurnStamp(turns, first, last)
	}
	matched := overlappingTurns(turns, first, last)
	if len(matched) == 0 {
		return stepusage.Stamp{}
	}
	return rangeTurnStamp(matched, matched[0].Stamp)
}
