package sqlite

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *Repository) activeCorrectionEntriesForTask(ctx context.Context, taskID string) ([]usagecorrection.Entry, error) {
	return r.loadActiveUsageCorrectionEntries(ctx, `task_id = ?`, taskID)
}

func (r *Repository) activeCorrectionEntriesForTasks(ctx context.Context, taskIDs []string) ([]usagecorrection.Entry, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(taskIDs)), ",")
	args := make([]interface{}, 0, len(taskIDs))
	for _, id := range taskIDs {
		args = append(args, id)
	}
	return r.loadActiveUsageCorrectionEntries(ctx, `task_id IN (`+placeholders+`)`, args...)
}

func (r *Repository) activeCorrectionEntriesForSession(ctx context.Context, sessionID string) ([]usagecorrection.Entry, error) {
	return r.loadActiveUsageCorrectionEntries(ctx, `task_id = (SELECT task_id FROM task_sessions WHERE id = ?)`, sessionID)
}

const correctionKindAdd = "add"

func correctionDelta(entry usagecorrection.Entry) usagecorrection.Values {
	if entry.Kind == correctionKindAdd {
		return entry.After
	}
	return entry.Delta()
}

func overlayTaskUsageSum(sum models.UsageSum, entries []usagecorrection.Entry, from, to time.Time) models.UsageSum {
	for _, entry := range entries {
		if entry.OccurredAt.Before(from) || !entry.OccurredAt.Before(to) {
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
		if entry.SessionID != sessionID || entry.TurnID != turnID || entry.OccurredAt.After(notAfter) {
			continue
		}
		if entry.CostSource == costSourceUnpriced {
			continue
		}
		sum += correctionDelta(entry).CostSubcents
	}
	return sum
}

func overlayUsageTotals(totals *models.TaskUsageTotals, entries []usagecorrection.Entry, sessionID string) {
	if totals == nil {
		return
	}
	for _, entry := range entries {
		if sessionID != "" && entry.SessionID != sessionID {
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
