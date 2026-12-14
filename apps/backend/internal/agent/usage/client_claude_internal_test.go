package usage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/credentials/hostusage"
)

var errFakeCredential = errors.New("fake credential failure")

type fakeClaudeResolver struct {
	credential hostusage.ClaudeCredential
	err        error
	calls      int
}

func (f *fakeClaudeResolver) ResolveClaude(context.Context) (hostusage.ClaudeCredential, error) {
	f.calls++
	return f.credential, f.err
}

func newTestClaudeClient(resolver hostusage.ClaudeResolver, endpoint string) *ClaudeUsageClient {
	return NewClaudeUsageClient(ClaudeUsageClientOptions{Credentials: resolver, Endpoint: endpoint})
}

// The live API returns float utilization values (e.g. 62.0) — the client must
// not parse them as int.
func TestClaudeFetchUsage_ParsesFloatsAndLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer live-token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("anthropic-beta"); got != claudeBetaHeader {
			t.Errorf("anthropic-beta = %q", got)
		}
		_, _ = w.Write([]byte(`{
			"five_hour": {"utilization": 62.0, "resets_at": "2026-07-14T22:09:59.781046+00:00"},
			"seven_day": {"utilization": 15.0, "resets_at": "2026-07-15T00:59:59.781070+00:00"},
			"limits": [
				{"kind": "session", "group": "session", "percent": 62, "resets_at": "2026-07-14T22:09:59.781046+00:00", "scope": null},
				{"kind": "weekly_all", "group": "weekly", "percent": 15, "resets_at": "2026-07-15T00:59:59+00:00", "scope": null},
				{"kind": "weekly_scoped", "group": "weekly", "percent": 20.5, "resets_at": "2026-07-15T00:59:59+00:00",
					"scope": {"model": {"id": null, "display_name": "Opus"}}},
				{"kind": "mystery_future_kind", "percent": 99, "resets_at": "2026-07-15T00:59:59+00:00"}
			]
		}`))
	}))
	defer srv.Close()

	resolver := &fakeClaudeResolver{credential: hostusage.ClaudeCredential{AccessToken: "live-token", Plan: "max"}}
	client := newTestClaudeClient(resolver, srv.URL)

	got, err := client.FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if resolver.calls != 1 {
		t.Fatalf("resolver calls = %d, want 1", resolver.calls)
	}
	if got.Provider != "anthropic" {
		t.Errorf("Provider = %q", got.Provider)
	}
	if got.Plan != "max" {
		t.Errorf("Plan = %q, want max", got.Plan)
	}
	wantLabels := []string{"5-hour", "7-day", "7-day (Opus)"}
	if len(got.Windows) != len(wantLabels) {
		t.Fatalf("Windows = %+v, want %d entries", got.Windows, len(wantLabels))
	}
	for i, label := range wantLabels {
		if got.Windows[i].Label != label {
			t.Errorf("Windows[%d].Label = %q, want %q", i, got.Windows[i].Label, label)
		}
	}
	if got.Windows[0].UtilizationPct != 62 {
		t.Errorf("session pct = %v", got.Windows[0].UtilizationPct)
	}
	if got.Windows[2].UtilizationPct != 20.5 {
		t.Errorf("scoped pct = %v", got.Windows[2].UtilizationPct)
	}
	// The live API emits sub-second fractional timestamps; time.Parse accepts
	// them with the RFC3339 layout even though the layout omits fractions.
	wantReset := time.Date(2026, 7, 14, 22, 9, 59, 781046000, time.UTC)
	if !got.Windows[0].ResetAt.Equal(wantReset) {
		t.Errorf("session ResetAt = %v, want %v", got.Windows[0].ResetAt, wantReset)
	}
}

func TestClaudeFetchUsage_FallbackWithoutLimits(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"five_hour": {"utilization": 33.3, "resets_at": "2026-07-14T22:09:59+00:00"},
			"seven_day": {"utilization": 7.0, "resets_at": "2026-07-15T00:59:59+00:00"}
		}`))
	}))
	defer srv.Close()

	resolver := &fakeClaudeResolver{credential: hostusage.ClaudeCredential{AccessToken: "live-token", Plan: "max"}}
	got, err := newTestClaudeClient(resolver, srv.URL).FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if len(got.Windows) != 2 {
		t.Fatalf("Windows = %+v, want 2", got.Windows)
	}
	if got.Windows[0].Label != "5-hour" || got.Windows[0].UtilizationPct != 33.3 {
		t.Errorf("window[0] = %+v", got.Windows[0])
	}
	if got.Windows[1].Label != "7-day" || got.Windows[1].UtilizationPct != 7 {
		t.Errorf("window[1] = %+v", got.Windows[1])
	}
}

func TestClaudeFetchUsageRequiresCredentialResolver(t *testing.T) {
	client := NewClaudeUsageClient(ClaudeUsageClientOptions{})
	if _, err := client.FetchUsage(context.Background()); err == nil {
		t.Fatal("FetchUsage succeeded without a credential resolver")
	}
}

func TestClaudeFetchUsagePropagatesResolverFailure(t *testing.T) {
	credentialErr := errFakeCredential
	client := newTestClaudeClient(&fakeClaudeResolver{err: credentialErr}, "http://127.0.0.1:1")
	if _, err := client.FetchUsage(context.Background()); !errors.Is(err, credentialErr) {
		t.Fatalf("FetchUsage error = %v, want credential cause", err)
	}
}
