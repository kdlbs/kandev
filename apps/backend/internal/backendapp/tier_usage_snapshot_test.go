package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	agentusage "github.com/kdlbs/kandev/apps/backend/internal/agent/usage"
)

func tierUsageTestReading(at time.Time, utilization float64, reset time.Time) *agentusage.ProviderUsage {
	return &agentusage.ProviderUsage{
		Provider: "anthropic", FetchedAt: at,
		Windows: []agentusage.UtilizationWindow{
			{Label: "5-hour", UtilizationPct: 10},
			{Label: "7-day", UtilizationPct: utilization, ResetAt: reset},
		},
	}
}

func TestTierUsageSnapshotUsesTheConstrainingWindow(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	reset := now.Add(time.Hour)
	snapshot := newTierUsageSnapshot(nil)
	if got := snapshot.Lookup("profile-1"); got.Known {
		t.Fatalf("unobserved lookup = %#v, want unknown", got)
	}
	snapshot.Observe("profile-1", tierUsageTestReading(now, 40, reset))
	got := snapshot.Lookup("profile-1")
	if !got.Known || got.RemainingPct != 60 || got.Bucket.Window != "7-day" || got.Bucket.AccountRef != "profile-1" {
		t.Fatalf("lookup = %#v", got)
	}
	if !got.ResetAtKnown || !got.ResetAt.Equal(reset) {
		t.Fatalf("reset = %v known=%v", got.ResetAt, got.ResetAtKnown)
	}
	if got.ConsumptionRateKnown {
		t.Fatalf("one sample claimed a rate: %#v", got)
	}
}

func TestTierUsageSnapshotUsesOnlyCurrentWindows(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	reading := tierUsageTestReading(now, 100, now)
	snapshot := newTierUsageSnapshot(nil)
	snapshot.Observe("profile-1", reading)
	if got := snapshot.Lookup("profile-1"); !got.Known || got.Limited || got.RemainingPct != 90 || got.Bucket.Window != "5-hour" {
		t.Fatalf("snapshot = %#v, want the current 5-hour window", got)
	}
	reading.Windows = reading.Windows[1:]
	snapshot.Observe("profile-1", reading)
	if got := snapshot.Lookup("profile-1"); got.Known || got.Limited {
		t.Fatalf("snapshot = %#v, want unknown when every window ended", got)
	}
}

func TestTierUsageSnapshotRequiresTwoProvedResetsForRate(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	reset := now.Add(time.Hour)
	other := now.Add(2 * time.Hour)
	later := now.Add(5 * time.Minute)

	snapshot := newTierUsageSnapshot(nil)
	snapshot.Observe("profile-1", tierUsageTestReading(now, 30, reset))
	snapshot.Observe("profile-1", tierUsageTestReading(later, 40, reset))
	if got := snapshot.Lookup("profile-1"); !got.ConsumptionRateKnown || got.ConsumptionPctPerHour != 120 {
		t.Fatalf("rate = %v known=%v, want 120%%/h", got.ConsumptionPctPerHour, got.ConsumptionRateKnown)
	}
	// Re-reading the same cached sample keeps the derived rate.
	snapshot.Observe("profile-1", tierUsageTestReading(later, 40, reset))
	if got := snapshot.Lookup("profile-1"); !got.ConsumptionRateKnown || got.ConsumptionPctPerHour != 120 {
		t.Fatalf("repeated sample rate = %v known=%v, want 120%%/h", got.ConsumptionPctPerHour, got.ConsumptionRateKnown)
	}

	missingPrior := newTierUsageSnapshot(nil)
	missingPrior.Observe("profile-1", tierUsageTestReading(now, 30, time.Time{}))
	missingPrior.Observe("profile-1", tierUsageTestReading(later, 40, reset))
	if got := missingPrior.Lookup("profile-1"); got.ConsumptionRateKnown {
		t.Fatalf("rate from a prior without a proved reset: %#v", got)
	}

	changedReset := newTierUsageSnapshot(nil)
	changedReset.Observe("profile-1", tierUsageTestReading(now, 30, reset))
	changedReset.Observe("profile-1", tierUsageTestReading(later, 40, other))
	if got := changedReset.Lookup("profile-1"); got.ConsumptionRateKnown {
		t.Fatalf("rate across a changed reset: %#v", got)
	}
}

func TestTierUsageSnapshotKeepsUnavailableReadingsUnknown(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	reset := now.Add(time.Hour)
	cases := map[string]*agentusage.ProviderUsage{
		"missing":    nil,
		"stale":      func() *agentusage.ProviderUsage { v := tierUsageTestReading(now, 40, reset); v.Stale = true; return v }(),
		"no windows": func() *agentusage.ProviderUsage { v := tierUsageTestReading(now, 40, reset); v.Windows = nil; return v }(),
	}
	for name, reading := range cases {
		snapshot := newTierUsageSnapshot(nil)
		snapshot.Observe("profile-1", tierUsageTestReading(now, 40, reset))
		snapshot.Observe("profile-1", reading)
		if got := snapshot.Lookup("profile-1"); got.Known {
			t.Fatalf("%s observation = %#v, want unknown", name, got)
		}
	}
	if got, ok := candidateUsageFromProvider("profile-1", tierUsageTestReading(now, 100, reset)); !ok || !got.Limited {
		t.Fatalf("exhausted reading = %#v ok=%v, want limited", got, ok)
	}
	synthetic := tierUsageTestReading(now, 40, reset)
	synthetic.Windows[1].ResetAtSynthetic = true
	if got, ok := candidateUsageFromProvider("profile-1", synthetic); !ok || !got.Known || got.ResetAtKnown {
		t.Fatalf("synthetic reset reading = %#v ok=%v, want known without ResetAtKnown", got, ok)
	}
}

type fakeTierUsageSource struct {
	calls []string
	usage *agentusage.ProviderUsage
	err   error
}

func (f *fakeTierUsageSource) GetUsage(_ context.Context, profileID string) (*agentusage.ProviderUsage, error) {
	f.calls = append(f.calls, profileID)
	return f.usage, f.err
}

func TestTierUsageRefreshReadsOnlyRequestedProfiles(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	source := &fakeTierUsageSource{usage: tierUsageTestReading(now, 40, now.Add(time.Hour))}
	snapshot := newTierUsageSnapshot(source)
	snapshot.now = func() time.Time { return now }

	snapshot.refresh(context.Background(), nil)
	if len(source.calls) != 0 {
		t.Fatalf("refresh read %v before any lookup", source.calls)
	}
	snapshot.Lookup("profile-1")
	snapshot.refresh(context.Background(), nil)
	if len(source.calls) != 1 || source.calls[0] != "profile-1" {
		t.Fatalf("refresh calls = %v, want only profile-1", source.calls)
	}
	if got := snapshot.Lookup("profile-1"); !got.Known {
		t.Fatalf("refreshed lookup = %#v, want known", got)
	}

	source.usage, source.err = nil, errors.New("provider refused")
	snapshot.refresh(context.Background(), nil)
	if got := snapshot.Lookup("profile-1"); got.Known {
		t.Fatalf("failed refresh kept an old reading: %#v", got)
	}

	snapshot.now = func() time.Time { return now.Add(tierUsageRequestRetention + time.Minute) }
	source.calls = nil
	snapshot.refresh(context.Background(), nil)
	if len(source.calls) != 0 {
		t.Fatalf("refresh still reads an abandoned profile: %v", source.calls)
	}
}
