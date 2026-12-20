package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/task/models"
)

// Repair-only turns use a separate cursor range after the raw ledger pages.
func (r *Repository) listRepairedUsageTurnCursors(ctx context.Context, sessionID string, afterID int64, limit int) ([]models.TaskUsageTurnCursor, error) {
	entries, err := r.activeCorrectionEntriesForSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	turnIDs := make(map[string]bool)
	for _, entry := range entries {
		if entry.SessionID == sessionID && entry.TurnID != "" && (entry.Kind == correctionKindAdd || entry.Kind == correctionKindMove) {
			turnIDs[entry.TurnID] = true
		}
	}
	sorted := make([]string, 0, len(turnIDs))
	for turnID := range turnIDs {
		sorted = append(sorted, turnID)
	}
	sort.Strings(sorted)
	var turns []models.TaskUsageTurnCursor
	for index, turnID := range sorted {
		cursor := -int64(index) - 1
		if afterID < 0 && cursor >= afterID {
			continue
		}
		var raw bool
		if err := r.ro.GetContext(ctx, &raw, r.ro.Rebind(`SELECT EXISTS(SELECT 1 FROM task_usage_events WHERE session_id = ? AND turn_id = ?)`),
			sessionID, turnID); err != nil {
			return nil, err
		}
		if raw {
			continue
		}
		turns = append(turns, models.TaskUsageTurnCursor{TurnID: turnID, Cursor: cursor})
		if len(turns) == limit {
			break
		}
	}
	return turns, nil
}

func (r *Repository) loadActiveUsageCorrectionEntries(ctx context.Context, query string, args ...interface{}) ([]usagecorrection.Entry, error) {
	rows, err := r.ro.QueryxContext(ctx, r.db.Rebind(`
		SELECT payload FROM task_usage_corrections
		 WHERE undone_at IS NULL AND `+query+`
		 ORDER BY applied_at ASC, correction_id ASC
	`), args...)
	if err != nil {
		if isMissingTableOrColumnError(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var entries []usagecorrection.Entry
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		var page []usagecorrection.Entry
		if err := json.Unmarshal([]byte(payload), &page); err != nil {
			continue
		}
		entries = append(entries, page...)
	}
	return entries, rows.Err()
}

func isMissingTableOrColumnError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	msg := err.Error()
	return containsFold(msg, "no such table") || containsFold(msg, "no such column") ||
		containsFold(msg, "does not exist")
}

func containsFold(value, needle string) bool {
	if len(needle) == 0 || len(value) < len(needle) {
		return false
	}
	lower := func(b byte) byte {
		if b >= 'A' && b <= 'Z' {
			return b + ('a' - 'A')
		}
		return b
	}
	for i := 0; i+len(needle) <= len(value); i++ {
		match := true
		for j := 0; j < len(needle); j++ {
			if lower(value[i+j]) != lower(needle[j]) {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// applyUsageCorrectionOverlay applies active correction deltas to raw rows
// and synthesizes proved missing or moved contributions without mutating
// stored rows.
//
//nolint:gocognit,cyclop // Overlay reads synthesize moved and added contributions without mutating rows.
func applyUsageCorrectionOverlay(events []*models.TaskUsageEvent, entries []usagecorrection.Entry, scopeTaskID, scopeSessionID string) []*models.TaskUsageEvent {
	if len(entries) == 0 {
		return events
	}
	byTarget := make(map[string][]usagecorrection.Entry)
	for _, entry := range entries {
		if entry.TargetEventID == "" {
			continue
		}
		byTarget[entry.TargetEventID] = append(byTarget[entry.TargetEventID], entry)
	}
	seen := make(map[string]bool)
	effective := make([]*models.TaskUsageEvent, 0, len(events))
	for _, event := range events {
		if event == nil {
			continue
		}
		moved := false
		for _, entry := range byTarget[event.UsageEventID] {
			if entry.Kind == "move" {
				moved = true
				break
			}
		}
		if moved {
			// The moved contribution is re-synthesized only in its destination
			// scope below; the immutable raw row stays hidden from the source.
			continue
		}
		seen[event.UsageEventID] = true
		applyEntryListToEvent(event, byTarget[event.UsageEventID])
		effective = append(effective, event)
	}
	for target, list := range byTarget {
		if seen[target] {
			continue
		}
		var moved *usagecorrection.Entry
		var addPresent bool
		for i := range list {
			if list[i].Kind == "move" {
				moved = &list[i]
			}
			if list[i].Kind == "add" {
				addPresent = true
			}
		}
		if moved != nil {
			if (scopeTaskID != "" && moved.TaskID != scopeTaskID) ||
				(scopeSessionID != "" && moved.SessionID != scopeSessionID) {
				continue
			}
			synthetic := synthesizeMovedUsageEvent(*moved)
			if synthetic != nil {
				applyEntryListToEvent(synthetic, list)
				effective = append(effective, synthetic)
			}
			continue
		}
		if !addPresent {
			continue
		}
		synthetic := synthesizeUsageEvent(target, list)
		if synthetic != nil {
			effective = append(effective, synthetic)
		}
	}
	return effective
}

func synthesizeMovedUsageEvent(entry usagecorrection.Entry) *models.TaskUsageEvent {
	cachedRead, cachedWrite := entry.After.TokensCachedRead, entry.After.TokensCachedWrite
	out := entry.After.TokensOut
	event := &models.TaskUsageEvent{
		UsageEventID: entry.TargetEventID, TaskID: entry.TaskID, SessionID: entry.SessionID,
		TurnID: entry.TurnID, AgentProfileID: entry.AgentProfileID, AgentType: entry.AgentType,
		Model: entry.Model, Provider: entry.Provider,
		ProviderThreadID: entry.ProviderThreadID, ProviderTurnID: entry.ProviderTurnID,
		ProviderResponseID: entry.ProviderResponseID, NativeScope: entry.NativeScope,
		MeasurementSource: entry.MeasurementSource, UsageCompleteness: entry.UsageCompleteness,
		UsageSchemaVersion: 1, TokensIn: entry.After.TokensIn, TokensCachedRead: &cachedRead,
		TokensCachedWrite: &cachedWrite, TokensOut: &out, TokensTotal: entry.After.TokensTotal,
		CostSubcents: entry.After.CostSubcents, CostSource: entry.CostSource,
		PricingCatalogVersion: entry.PricingCatalogVersion, ContractVersion: 1,
		OccurredAt: entry.OccurredAt, CreatedAt: entry.OccurredAt,
	}
	return event
}

func applyEntryListToEvent(event *models.TaskUsageEvent, list []usagecorrection.Entry) {
	if event == nil || len(list) == 0 {
		return
	}
	var delta usagecorrection.Values
	for _, entry := range list {
		if entry.Kind != "adjust" {
			continue
		}
		d := entry.Delta()
		delta.TokensIn += d.TokensIn
		delta.TokensCachedRead += d.TokensCachedRead
		delta.TokensCachedWrite += d.TokensCachedWrite
		delta.TokensOut += d.TokensOut
		delta.TokensTotal += d.TokensTotal
		delta.CostSubcents += d.CostSubcents
	}
	if delta == (usagecorrection.Values{}) {
		return
	}
	event.TokensIn += delta.TokensIn
	if event.TokensCachedRead == nil && delta.TokensCachedRead != 0 {
		zero := int64(0)
		event.TokensCachedRead = &zero
	}
	if event.TokensCachedRead != nil {
		*event.TokensCachedRead += delta.TokensCachedRead
	}
	if event.TokensCachedWrite == nil && delta.TokensCachedWrite != 0 {
		zero := int64(0)
		event.TokensCachedWrite = &zero
	}
	if event.TokensCachedWrite != nil {
		*event.TokensCachedWrite += delta.TokensCachedWrite
	}
	if event.TokensOut == nil && delta.TokensOut != 0 {
		zero := int64(0)
		event.TokensOut = &zero
	}
	if event.TokensOut != nil {
		*event.TokensOut += delta.TokensOut
	}
	event.TokensTotal += delta.TokensTotal
	event.CostSubcents += delta.CostSubcents
}

func synthesizeUsageEvent(target string, list []usagecorrection.Entry) *models.TaskUsageEvent {
	var values usagecorrection.Values
	var latest usagecorrection.Entry
	for _, entry := range list {
		if entry.Kind != "add" {
			continue
		}
		d := entry.Delta()
		values.TokensIn += d.TokensIn
		values.TokensCachedRead += d.TokensCachedRead
		values.TokensCachedWrite += d.TokensCachedWrite
		values.TokensOut += d.TokensOut
		values.TokensTotal += d.TokensTotal
		values.CostSubcents += d.CostSubcents
		latest = entry
	}
	if latest.TargetEventID == "" {
		return nil
	}
	cachedRead := values.TokensCachedRead
	cachedWrite := values.TokensCachedWrite
	out := values.TokensOut
	event := &models.TaskUsageEvent{
		UsageEventID: target, TaskID: latest.TaskID, SessionID: latest.SessionID,
		TurnID: latest.TurnID, AgentProfileID: latest.AgentProfileID, AgentType: latest.AgentType,
		Model: latest.Model, Provider: latest.Provider,
		ProviderThreadID: latest.ProviderThreadID, ProviderTurnID: latest.ProviderTurnID,
		ProviderResponseID: latest.ProviderResponseID, NativeScope: latest.NativeScope,
		MeasurementSource: latest.MeasurementSource, UsageCompleteness: latest.UsageCompleteness,
		UsageSchemaVersion: 1, TokensIn: values.TokensIn, TokensCachedRead: &cachedRead,
		TokensCachedWrite: &cachedWrite, TokensOut: &out, TokensTotal: values.TokensTotal,
		CostSubcents: values.CostSubcents, CostSource: latest.CostSource,
		PricingCatalogVersion: latest.PricingCatalogVersion,
		ContractVersion:       1, OccurredAt: latest.OccurredAt, CreatedAt: latest.OccurredAt,
	}
	return event
}
