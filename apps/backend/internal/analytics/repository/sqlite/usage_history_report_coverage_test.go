package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/analytics/models"
)

func TestUsageReportUnfilteredAllTimeFindsLifetimeImport(t *testing.T) {
	database := createUsageTestDB(t)
	seedUsageFixtures(t, database)
	repo, err := NewWithDB(database, database)
	if err != nil {
		t.Fatalf("NewWithDB failed: %v", err)
	}
	measurement := usageFixtureMeasurement(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))
	measurement.Source = "plugin:kandev-session-cost"
	measurement.SourceRecordID = "historical-import"
	measurement.UsageIdentity = "lifetime:transcript-1"
	measurement.Model = "fixture-import-model"
	measurement.Provider = "anthropic"
	measurement.InputTokens = models.Int64(1200)
	measurement.OutputTokens = models.Int64(340)
	measurement.CacheReadTokens = models.Int64(50)
	measurement.CacheWriteTokens = models.Int64(10)
	measurement.ReasoningTokens = models.Int64(20)
	measurement.TotalTokens = models.Int64(1620)
	measurement.CostSubcents = models.Int64(4200)
	measurement.Currency = "USD"
	measurement.CoverageStart = nil
	measurement.CoverageEnd = nil
	measurement.SourceDate = ""
	measurement.CoverageKey = ""
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{measurement}); err != nil {
		t.Fatalf("historical usage upsert failed: %v", err)
	}
	dayOne := measurement
	dayOne.UsageIdentity = "date:transcript-1:2026-01-03"
	dayOne.CoverageKey = "2026-01-03"
	dayOne.SourceDate = "2026-01-03"
	dayOne.PayloadDigest = "historical-date-one"
	dayOne.InputTokens = models.Int64(700)
	dayOne.OutputTokens = models.Int64(200)
	dayOne.CacheReadTokens = models.Int64(20)
	dayOne.CacheWriteTokens = models.Int64(4)
	dayOne.ReasoningTokens = models.Int64(10)
	dayOne.TotalTokens = models.Int64(934)
	dayOne.Turns = models.Int64(1)
	dayOne.CostSubcents = models.Int64(1600)
	dayTwo := measurement
	dayTwo.UsageIdentity = "date:transcript-1:2026-01-04"
	dayTwo.CoverageKey = "2026-01-04"
	dayTwo.SourceDate = "2026-01-04"
	dayTwo.ObservedAt = dayTwo.ObservedAt.AddDate(0, 0, 1)
	dayTwo.CollectedAt = dayTwo.ObservedAt
	dayTwo.PayloadDigest = "historical-date-two"
	dayTwo.InputTokens = models.Int64(500)
	dayTwo.OutputTokens = models.Int64(140)
	dayTwo.CacheReadTokens = models.Int64(30)
	dayTwo.CacheWriteTokens = models.Int64(6)
	dayTwo.ReasoningTokens = models.Int64(10)
	dayTwo.TotalTokens = models.Int64(686)
	dayTwo.Turns = models.Int64(1)
	dayTwo.CostSubcents = models.Int64(2600)
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{dayOne, dayTwo}); err != nil {
		t.Fatalf("dated historical usage upsert failed: %v", err)
	}

	filtered, err := preparedUsageReport(t, repo, context.Background(), models.SessionUsageFilter{
		WorkspaceID: "ws-1", GroupBy: "session", TaskIDs: []string{"task-1"}, SessionIDs: []string{"session-1"},
	})
	if err != nil {
		t.Fatalf("filtered session report failed: %v", err)
	}
	if filtered.Totals.TotalTokens == nil || *filtered.Totals.TotalTokens != 1620 ||
		filtered.Totals.CostSubcents == nil || *filtered.Totals.CostSubcents != 4200 {
		t.Fatalf("filtered session totals = tokens:%v cost:%v, want 1620 tokens and 4200 subcents", filtered.Totals.TotalTokens, filtered.Totals.CostSubcents)
	}

	allTime, err := preparedUsageReport(t, repo, context.Background(), models.SessionUsageFilter{
		WorkspaceID: "ws-1", GroupBy: "model", Timezone: "UTC", IncludeUndated: true,
	})
	if err != nil {
		t.Fatalf("unfiltered all-time report failed: %v", err)
	}
	if !allTime.HasHistory || !allTime.DatedCoverage || allTime.UndatedCoverage || allTime.HasRangeData {
		t.Fatalf("unfiltered metadata = history:%v range:%v dated:%v undated:%v, want proven dated coverage with lifetime totals outside the dated axis", allTime.HasHistory, allTime.HasRangeData, allTime.DatedCoverage, allTime.UndatedCoverage)
	}
	if len(allTime.Rows) != 1 || allTime.Rows[0].TotalTokens == nil || *allTime.Rows[0].TotalTokens != 1620 {
		t.Fatalf("unfiltered model rows = %#v, want the imported 1620-token lifetime row", allTime.Rows)
	}
	if allTime.Totals.TotalTokens == nil || *allTime.Totals.TotalTokens != 1620 ||
		allTime.Totals.CostSubcents == nil || *allTime.Totals.CostSubcents != 4200 {
		t.Fatalf("unfiltered all-time totals = tokens:%v cost:%v, want 1620 tokens and 4200 subcents", allTime.Totals.TotalTokens, allTime.Totals.CostSubcents)
	}
}

func TestUsageReportCoverageExcludesProvenLifetimeAlternative(t *testing.T) {
	database := createUsageTestDB(t)
	seedUsageFixtures(t, database)
	repo, err := NewWithDB(database, database)
	if err != nil {
		t.Fatalf("NewWithDB failed: %v", err)
	}

	lifetime := usageFixtureMeasurement(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{lifetime}); err != nil {
		t.Fatalf("lifetime upsert failed: %v", err)
	}
	dayOne := lifetime
	dayOne.UsageIdentity = "date:transcript-1:2026-01-03"
	dayOne.CoverageKey = "2026-01-03"
	dayOne.SourceDate = "2026-01-03"
	dayOne.PayloadDigest = "dated-alternative-one"
	dayOne.InputTokens = models.Int64(10)
	dayOne.OutputTokens = models.Int64(2)
	dayOne.CacheReadTokens = models.Int64(1)
	dayOne.CacheWriteTokens = models.Int64(0)
	dayOne.ReasoningTokens = models.Int64(1)
	dayOne.TotalTokens = models.Int64(14)
	dayOne.Turns = models.Int64(1)
	dayOne.CostSubcents = models.Int64(500)
	dayTwo := lifetime
	dayTwo.UsageIdentity = "date:transcript-1:2026-01-04"
	dayTwo.CoverageKey = "2026-01-04"
	dayTwo.SourceDate = "2026-01-04"
	dayTwo.ObservedAt = dayTwo.ObservedAt.AddDate(0, 0, 1)
	dayTwo.CollectedAt = dayTwo.ObservedAt
	dayTwo.PayloadDigest = "dated-alternative-two"
	dayTwo.InputTokens = models.Int64(10)
	dayTwo.OutputTokens = models.Int64(3)
	dayTwo.CacheReadTokens = models.Int64(1)
	dayTwo.CacheWriteTokens = models.Int64(1)
	dayTwo.ReasoningTokens = models.Int64(2)
	dayTwo.TotalTokens = models.Int64(17)
	dayTwo.Turns = models.Int64(1)
	dayTwo.CostSubcents = models.Int64(750)
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{dayOne, dayTwo}); err != nil {
		t.Fatalf("dated upsert failed: %v", err)
	}

	report, err := preparedUsageReport(t, repo, context.Background(), models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "model"})
	if err != nil {
		t.Fatalf("usage report failed: %v", err)
	}
	if !report.DatedCoverage || report.UndatedCoverage {
		t.Fatalf("coverage = dated:%v undated:%v, want proven overlap without an undated warning", report.DatedCoverage, report.UndatedCoverage)
	}
}

func TestUsageReportCoverageKeepsUnmatchedLifetimeProvider(t *testing.T) {
	database := createUsageTestDB(t)
	seedUsageFixtures(t, database)
	repo, err := NewWithDB(database, database)
	if err != nil {
		t.Fatalf("NewWithDB failed: %v", err)
	}

	lifetime := usageFixtureMeasurement(time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC))
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{lifetime}); err != nil {
		t.Fatalf("lifetime upsert failed: %v", err)
	}
	day := lifetime
	day.UsageIdentity = "date:transcript-1:2026-01-03:provider-b"
	day.CoverageKey = "2026-01-03:provider-b"
	day.SourceDate = "2026-01-03"
	day.Provider = "provider-b"
	day.PayloadDigest = "different-provider"
	differentModel := lifetime
	differentModel.UsageIdentity = "date:transcript-1:2026-01-03:model-b"
	differentModel.CoverageKey = "2026-01-03:model-b"
	differentModel.SourceDate = "2026-01-03"
	differentModel.SourceRecordID = "dated-model-b"
	differentModel.Model = "model-b"
	differentModel.PayloadDigest = "different-model"
	differentSource := lifetime
	differentSource.UsageIdentity = "date:transcript-1:2026-01-03:source-b"
	differentSource.CoverageKey = "2026-01-03:source-b"
	differentSource.SourceDate = "2026-01-03"
	differentSource.SourceRecordID = "dated-source-b"
	differentSource.Source = "plugin:other"
	differentSource.PayloadDigest = "different-source"
	if _, err := repo.upsertSessionUsageFixture(context.Background(), []models.SessionUsageMeasurement{day, differentModel, differentSource}); err != nil {
		t.Fatalf("dated upsert failed: %v", err)
	}

	allTime, err := preparedUsageReport(t, repo, context.Background(), models.SessionUsageFilter{WorkspaceID: "ws-1", GroupBy: "model"})
	if err != nil {
		t.Fatalf("usage report preparation failed: %v", err)
	}
	if !allTime.DatedCoverage || !allTime.UndatedCoverage {
		t.Fatalf("equal-amount alternatives with mismatched dimensions cleared the warning: dated:%v undated:%v", allTime.DatedCoverage, allTime.UndatedCoverage)
	}
	for _, test := range []struct {
		name        string
		filter      models.SessionUsageFilter
		wantUndated bool
	}{
		{name: "provider mismatch remains unknown", filter: models.SessionUsageFilter{Provider: "provider-a"}, wantUndated: true},
		{name: "model mismatch remains unknown", filter: models.SessionUsageFilter{Model: "model-a"}, wantUndated: true},
		{name: "source mismatch remains unknown", filter: models.SessionUsageFilter{Source: "plugin:test"}, wantUndated: true},
	} {
		filter := test.filter
		filter.WorkspaceID = "ws-1"
		filter.GroupBy = "model"
		report, err := repo.ListSessionUsage(context.Background(), filter)
		if err != nil {
			t.Fatalf("usage report for %s failed: %v", test.name, err)
		}
		if report.UndatedCoverage != test.wantUndated {
			t.Errorf("%s undated coverage = %v, want %v", test.name, report.UndatedCoverage, test.wantUndated)
		}
	}
}
