package dynamic

import (
	"testing"
	"time"
)

func usageCandidateAt(now time.Time, id string, value CandidateUsage) Candidate {
	value.FetchedAt = now
	if value.Bucket.Provider == "" {
		value.Bucket = UsageBucket{Provider: "anthropic", AccountRef: "account-" + id, Window: "7-day"}
	}
	return Candidate{ID: id, Enabled: true, BindingKey: id, Usage: value}
}

func rankedUsage(now time.Time, mode string, candidates ...Candidate) []rankedTierRow {
	return rankTierRows(orderedTier{mode: mode, rows: candidates}, 1, nil, "", nil, nil, now)
}

func usageIDs(rows []rankedTierRow) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.candidate.ID)
	}
	return ids
}

// A measured burn that would exhaust the allowance before a distant reset must
// not outrank a lower allowance whose reset arrives first.
func TestPaceRanksByTheResetDeadline(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	soon := usageCandidateAt(now, "soon", CandidateUsage{
		Known: true, RemainingPct: 20,
		ConsumptionRateKnown: true, ConsumptionPctPerHour: 1,
		ResetAtKnown: true, ResetAt: now.Add(time.Hour),
	})
	late := usageCandidateAt(now, "late", CandidateUsage{
		Known: true, RemainingPct: 30,
		ConsumptionRateKnown: true, ConsumptionPctPerHour: 10,
		ResetAtKnown: true, ResetAt: now.Add(10 * time.Hour),
	})

	rows := rankedUsage(now, tierModePace, late, soon)
	if got := usageIDs(rows); len(got) != 2 || got[0] != "soon" {
		t.Fatalf("pace order = %v, want the imminent reset first", got)
	}
}

func TestPaceWithoutARateFallsBackToRemaining(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	low := usageCandidateAt(now, "low", CandidateUsage{
		Known: true, RemainingPct: 20, ResetAtKnown: true, ResetAt: now.Add(time.Hour),
	})
	high := usageCandidateAt(now, "high", CandidateUsage{
		Known: true, RemainingPct: 30, ResetAtKnown: true, ResetAt: now.Add(10 * time.Hour),
	})

	rows := rankedUsage(now, tierModePace, low, high)
	if got := usageIDs(rows); len(got) != 2 || got[0] != "high" {
		t.Fatalf("pace order without a rate = %v, want remaining order", got)
	}
}

func TestUsageRankingGroupsKnownUnknownAndExhausted(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	exhausted := usageCandidateAt(now, "exhausted", CandidateUsage{Known: true, RemainingPct: 0})
	unknown := usageCandidateAt(now, "unknown", CandidateUsage{})
	available := usageCandidateAt(now, "available", CandidateUsage{Known: true, RemainingPct: 50})

	rows := rankedUsage(now, tierModePace, exhausted, unknown, available)
	got := usageIDs(rows)
	want := []string{"available", "unknown", "exhausted"}
	if len(got) != len(want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}

func TestUnknownUsagePreservesSavedOrder(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	rows := []rankedTierRow{
		{entry: tierRankEntry{CandidateID: "first", Mode: tierModePace}},
		{entry: tierRankEntry{CandidateID: "second", Mode: tierModePace}},
		{entry: tierRankEntry{CandidateID: "third", Mode: tierModePace}},
	}
	ranked := rankUsageRows(rows, tierModePace, now)
	got := make([]string, 0, len(ranked))
	for _, row := range ranked {
		got = append(got, row.entry.CandidateID)
	}
	want := []string{"first", "second", "third"}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("unknown order = %v, want %v", got, want)
		}
	}
}

func TestPaceMixedRatedAndUnratedCandidatesCompareInSameUnits(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	rated := usageCandidateAt(now, "rated", CandidateUsage{
		Known: true, RemainingPct: 80,
		ConsumptionRateKnown: true, ConsumptionPctPerHour: 2,
		ResetAtKnown: true, ResetAt: now.Add(4 * time.Hour),
	})
	unrated := usageCandidateAt(now, "unrated", CandidateUsage{
		Known: true, RemainingPct: 30,
		ResetAtKnown: true, ResetAt: now.Add(4 * time.Hour),
	})
	rows := rankedUsage(now, tierModePace, unrated, rated)
	if got := usageIDs(rows); len(got) != 2 || got[0] != "rated" {
		t.Fatalf("mixed pace order = %v, want rated (80%% remaining) ahead of unrated (30%% remaining)", got)
	}
}

func TestPaceIgnoresUnratedCandidatesIneligibleForFallback(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	unrated := usageCandidateAt(now, "tried", CandidateUsage{Known: true, RemainingPct: 90})
	fast := usageCandidateAt(now, "fast", CandidateUsage{
		Known: true, RemainingPct: 80, ConsumptionRateKnown: true, ConsumptionPctPerHour: 100,
		ResetAtKnown: true, ResetAt: now.Add(time.Hour),
	})
	slow := usageCandidateAt(now, "slow", CandidateUsage{
		Known: true, RemainingPct: 20, ConsumptionRateKnown: true, ConsumptionPctPerHour: 1,
		ResetAtKnown: true, ResetAt: now.Add(time.Hour),
	})
	tier := orderedTier{mode: tierModePace, rows: []Candidate{fast, unrated, slow}}
	rows := rankTierRows(tier, 1, map[string]bool{"tried": true}, "", nil, nil, now)
	for _, row := range rows {
		if row.entry.Eligible {
			if row.candidate.ID != "slow" {
				t.Errorf("eligible order = %v, want slow before fast", usageIDs(rows))
			}
			return
		}
	}
	t.Fatal("no eligible candidates")
}

func TestPaceEqualScoresPreserveSavedOrder(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	first := usageCandidateAt(now, "first", CandidateUsage{
		Known: true, RemainingPct: 50,
		ConsumptionRateKnown: true, ConsumptionPctPerHour: 5,
		ResetAtKnown: true, ResetAt: now.Add(2 * time.Hour),
	})
	second := usageCandidateAt(now, "second", CandidateUsage{
		Known: true, RemainingPct: 50,
		ConsumptionRateKnown: true, ConsumptionPctPerHour: 5,
		ResetAtKnown: true, ResetAt: now.Add(2 * time.Hour),
	})
	rows := rankedUsage(now, tierModePace, first, second)
	if got := usageIDs(rows); len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("tied pace order = %v, want saved order [first second]", got)
	}
}

func TestSharedBucketWithConflictingResetsKeepsTheRemainingReading(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	bucket := UsageBucket{Provider: "anthropic", AccountRef: "shared", Window: "7-day"}
	first := usageCandidateAt(now, "first", CandidateUsage{
		Bucket: bucket, Known: true, RemainingPct: 40,
		ResetAtKnown: true, ResetAt: now.Add(time.Hour),
	})
	second := usageCandidateAt(now, "second", CandidateUsage{
		Bucket: bucket, Known: true, RemainingPct: 40,
		ResetAtKnown: true, ResetAt: now.Add(3 * time.Hour),
	})
	rows := []rankedTierRow{{candidate: first}, {candidate: second}}
	applyTierUsage(rows, now)
	for _, row := range rows {
		if !row.entry.UsageKnown || row.entry.RemainingPct == nil || *row.entry.RemainingPct != 40 {
			t.Fatalf("%s lost its agreed remaining reading: %#v", row.candidate.ID, row.entry)
		}
		if row.entry.resetAtKnown {
			t.Fatalf("%s claimed one of the conflicting resets", row.candidate.ID)
		}
	}
}

func TestNormalizedUsageRejectsStaleOrAbsentReset(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	base := CandidateUsage{
		Bucket:    UsageBucket{Provider: "anthropic", AccountRef: "account", Window: "7-day"},
		FetchedAt: now, Known: true, RemainingPct: 50,
	}
	stale := base
	stale.Limited = true
	stale.ResetAtKnown, stale.ResetAt = true, now.Add(-time.Minute)
	if got := normalizedCandidateUsage(stale, now); got.ResetAtKnown || got.Known || got.Limited {
		t.Fatalf("stale reset = %#v, want ended window treated as unknown and not limited", got)
	}
	absent := base
	absent.ResetAtKnown = true
	if got := normalizedCandidateUsage(absent, now); got.ResetAtKnown {
		t.Fatalf("absent reset = %#v, want the reset dropped", got)
	}
	future := base
	future.ResetAtKnown, future.ResetAt = true, now.Add(time.Hour)
	if got := normalizedCandidateUsage(future, now); !got.ResetAtKnown || !got.ResetAt.Equal(future.ResetAt) {
		t.Fatalf("future reset = %#v, want it kept", got)
	}
}

func TestTierModesAcceptOrderRoundRobinAndPaceOnly(t *testing.T) {
	for _, mode := range []string{orderedTierMode, tierModeRoundRobin, tierModePace} {
		candidates := []Candidate{{ID: "a", Enabled: true, SelectionJSON: usageTierSelectionJSON(t, mode)}}
		if _, err := deriveOrderedTiers(candidates); err != nil {
			t.Fatalf("mode %q rejected: %v", mode, err)
		}
	}
	for _, mode := range []string{"cost", "random", "headroom", "consumption_rate"} {
		candidates := []Candidate{{ID: "a", Enabled: true, SelectionJSON: usageTierSelectionJSON(t, mode)}}
		if _, err := deriveOrderedTiers(candidates); err == nil {
			t.Fatalf("unsupported mode %q was accepted", mode)
		}
	}
}

func TestRanksByUsageOnlyForAPaceTier(t *testing.T) {
	pace := []Candidate{
		{ID: "a", Enabled: true, SelectionJSON: usageTierSelectionJSON(t, orderedTierMode)},
		{ID: "b", Enabled: true, SelectionJSON: usageTierSelectionJSON(t, tierModePace)},
	}
	if !RanksByUsage(pace) {
		t.Fatal("a profile with a pace tier did not rank by usage")
	}
	if RanksByUsage(pace[:1]) {
		t.Fatal("an order-only profile ranks by usage")
	}
}
