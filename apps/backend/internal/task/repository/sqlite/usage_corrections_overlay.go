package sqlite

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) allActiveCorrectionEntries(ctx context.Context) ([]usagecorrection.Entry, error) {
	return r.loadActiveUsageCorrectionEntries(ctx, `1 = 1`)
}

func filterEntriesForTasks(entries []usagecorrection.Entry, taskIDs map[string]bool) []usagecorrection.Entry {
	out := make([]usagecorrection.Entry, 0, len(entries))
	for _, entry := range entries {
		if taskIDs[entry.TaskID] || (entry.Kind == correctionKindMove && taskIDs[entry.SourceTaskID]) {
			out = append(out, entry)
		}
	}
	return out
}

func (r *Repository) activeCorrectionEntriesForTask(ctx context.Context, taskID string) ([]usagecorrection.Entry, error) {
	entries, err := r.allActiveCorrectionEntries(ctx)
	if err != nil {
		return nil, err
	}
	return filterEntriesForTasks(entries, map[string]bool{taskID: true}), nil
}

func (r *Repository) activeCorrectionEntriesForTasks(ctx context.Context, taskIDs []string) ([]usagecorrection.Entry, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	entries, err := r.allActiveCorrectionEntries(ctx)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(taskIDs))
	for _, id := range taskIDs {
		wanted[id] = true
	}
	return filterEntriesForTasks(entries, wanted), nil
}

func (r *Repository) activeCorrectionEntriesForSession(ctx context.Context, sessionID string) ([]usagecorrection.Entry, error) {
	entries, err := r.allActiveCorrectionEntries(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]usagecorrection.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.SessionID == sessionID || (entry.Kind == correctionKindMove && entry.SourceSessionID == sessionID) {
			out = append(out, entry)
		}
	}
	return out, nil
}

const (
	correctionKindAdd    = "add"
	correctionKindAdjust = "adjust"
	correctionKindMove   = "move"
)

func correctionDelta(entry usagecorrection.Entry) usagecorrection.Values {
	if entry.Kind == correctionKindAdd {
		return entry.After
	}
	return entry.Delta()
}

func applyValuesDelta(totals *models.TaskUsageTotals, values usagecorrection.Values, sign int64) {
	totals.TokensIn += sign * values.TokensIn
	totals.TokensCachedRead += sign * values.TokensCachedRead
	totals.TokensCachedWrite += sign * values.TokensCachedWrite
	totals.TokensOut += sign * values.TokensOut
	totals.TokensTotal += sign * values.TokensTotal
	totals.CostSubcents += sign * values.CostSubcents
}

//nolint:nestif // Task sum overlay applies moves and deltas under explicit scope filters.
func overlayTaskUsageSum(sum models.UsageSum, entries []usagecorrection.Entry, taskIDs []string, from, to time.Time) models.UsageSum {
	wanted := make(map[string]bool, len(taskIDs))
	for _, id := range taskIDs {
		wanted[id] = true
	}
	for _, entry := range entries {
		if entry.OccurredAt.Before(from) || !entry.OccurredAt.Before(to) {
			continue
		}
		if entry.Kind == correctionKindMove {
			if entry.CostSource != costSourceUnpriced {
				if wanted[entry.SourceTaskID] {
					sum.CostSubcents -= entry.Before.CostSubcents
				}
				if wanted[entry.TaskID] {
					sum.CostSubcents += entry.After.CostSubcents
				}
			}
			continue
		}
		if !wanted[entry.TaskID] {
			continue
		}
		if entry.CostSource == costSourceUnpriced {
			if entry.Kind == correctionKindAdd {
				sum.HasUnpriced = true
			}
			continue
		}
		delta := correctionDelta(entry)
		sum.CostSubcents += delta.CostSubcents
	}
	return sum
}

func overlayTurnCost(sum int64, entries []usagecorrection.Entry, sessionID, turnID string, notAfter time.Time) int64 {
	for _, entry := range entries {
		if entry.OccurredAt.After(notAfter) {
			continue
		}
		switch entry.Kind {
		case correctionKindMove:
			if entry.SourceSessionID == sessionID && (entry.SourceTurnID == "" || entry.SourceTurnID == turnID) {
				sum -= entry.Before.CostSubcents
			}
			if entry.SessionID == sessionID && entry.TurnID == turnID {
				sum += entry.After.CostSubcents
			}
		case correctionKindAdd, correctionKindAdjust:
			if entry.SessionID != sessionID || entry.TurnID != turnID || entry.CostSource == costSourceUnpriced {
				continue
			}
			sum += correctionDelta(entry).CostSubcents
		}
	}
	return sum
}

//nolint:gocognit,cyclop // Overlay totals apply moves, adds and adjustments including time bounds.
func overlayUsageTotals(totals *models.TaskUsageTotals, entries []usagecorrection.Entry, sessionID, taskID string) {
	if totals == nil {
		return
	}
	for _, entry := range entries {
		switch entry.Kind {
		case correctionKindMove:
			matchesSource := (sessionID != "" && entry.SourceSessionID == sessionID) ||
				(sessionID == "" && taskID != "" && entry.SourceTaskID == taskID)
			matchesDest := (sessionID != "" && entry.SessionID == sessionID) ||
				(sessionID == "" && taskID != "" && entry.TaskID == taskID)
			if matchesSource {
				applyValuesDelta(totals, entry.Before, -1)
				if totals.EventCount > 0 {
					totals.EventCount--
				}
			}
			if matchesDest {
				applyValuesDelta(totals, entry.After, 1)
				totals.EventCount++
				if strings.EqualFold(entry.UsageCompleteness, "estimated") {
					totals.EstimatedEventCount++
				}
				if entry.CostSource == costSourceUnpriced {
					totals.UnpricedEventCount++
				}
				occurred := entry.OccurredAt.UTC()
				if totals.FirstEventAt == nil || occurred.Before(*totals.FirstEventAt) {
					totals.FirstEventAt = &occurred
				}
				if totals.LastEventAt == nil || occurred.After(*totals.LastEventAt) {
					totals.LastEventAt = &occurred
				}
			}
		case correctionKindAdd, correctionKindAdjust:
			if sessionID != "" && entry.SessionID != sessionID {
				continue
			}
			if sessionID == "" && taskID != "" && entry.TaskID != taskID {
				continue
			}
			delta := correctionDelta(entry)
			totals.TokensIn += delta.TokensIn
			totals.TokensCachedRead += delta.TokensCachedRead
			totals.TokensCachedWrite += delta.TokensCachedWrite
			totals.TokensOut += delta.TokensOut
			totals.TokensTotal += delta.TokensTotal
			totals.CostSubcents += delta.CostSubcents
			if entry.Kind == correctionKindAdd {
				totals.EventCount++
				if strings.EqualFold(entry.UsageCompleteness, "estimated") {
					totals.EstimatedEventCount++
				}
				if entry.CostSource == costSourceUnpriced {
					totals.UnpricedEventCount++
				}
				occurred := entry.OccurredAt.UTC()
				if totals.FirstEventAt == nil || occurred.Before(*totals.FirstEventAt) {
					totals.FirstEventAt = &occurred
				}
				if totals.LastEventAt == nil || occurred.After(*totals.LastEventAt) {
					totals.LastEventAt = &occurred
				}
			}
		}
	}
}

func sortOverlayUsageEvents(events []*models.TaskUsageEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].OccurredAt.Equal(events[j].OccurredAt) {
			return events[i].OccurredAt.Before(events[j].OccurredAt)
		}
		if events[i].ID != events[j].ID {
			return events[i].ID < events[j].ID
		}
		return events[i].UsageEventID < events[j].UsageEventID
	})
}
