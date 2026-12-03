package usage

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeOpenCodeAuth(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenRouterUsageReadsTheFreeModelDailyCounter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer or-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"data":{"is_free_tier":true,"free_model_daily_requests":{"used":50,"limit":50,"remaining":0}}}`))
	}))
	defer server.Close()
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	client := NewOpenRouterUsageClient(writeOpenCodeAuth(t, `{"openrouter":{"type":"api","key":"or-key"}}`))
	client.keyURL, client.now = server.URL, func() time.Time { return now }

	sample, err := client.FetchUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sample.Plan != "free" || sample.FreeModelDailyRequests == nil || sample.FreeModelDailyRequests.Remaining != 0 {
		t.Fatalf("sample = %+v", sample)
	}
	if len(sample.Windows) != 1 {
		t.Fatalf("windows = %+v", sample.Windows)
	}
	window := sample.Windows[0]
	if !window.Exhausted() || window.Scope != WindowScopeFreeModels || !window.ResetAt.Equal(time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("window = %+v", window)
	}
}

func TestOpenRouterUsageWithoutCounterReportsNoWindow(t *testing.T) {
	sample := parseOpenRouterUsage(openRouterKeyResponse{}, time.Now())
	if len(sample.Windows) != 0 || sample.FreeModelDailyRequests != nil || sample.Plan != "credits" {
		t.Fatalf("sample = %+v", sample)
	}
}

func TestOpenCodeGoUsageReadsPaidModelWindows(t *testing.T) {
	reset := time.Now().Add(3 * time.Hour).UTC().Truncate(time.Second)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"usage":{"rolling":{"status":"ok","percent":40,"resetsAt":"` + reset.Format(time.RFC3339) + `"},"weekly":{"status":"limited","percent":100}}}`))
	}))
	defer server.Close()
	client := NewOpenCodeGoUsageClient(writeOpenCodeAuth(t, `{"opencode-go":{"type":"api","key":"go-key"}}`))
	client.usageURL = server.URL

	sample, err := client.FetchUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sample.Provider != openCodeGoProvider || len(sample.Windows) != 2 {
		t.Fatalf("sample = %+v", sample)
	}
	rolling, weekly := sample.Windows[0], sample.Windows[1]
	if rolling.Exhausted() || !rolling.ResetAt.Equal(reset) || !rolling.Observation.ResetAtObserved || rolling.DurationSeconds != 5*3600 {
		t.Fatalf("rolling = %+v", rolling)
	}
	if !weekly.Exhausted() || weekly.Observation.ResetAtObserved || weekly.Scope != WindowScopePaidModels {
		t.Fatalf("weekly = %+v", weekly)
	}
}

func TestLimitCounterClientsReportBoundedFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`secret provider body`))
	}))
	defer server.Close()
	client := NewOpenCodeGoUsageClient(writeOpenCodeAuth(t, `{"opencode":{"type":"api","key":"k"}}`))
	client.usageURL = server.URL
	_, err := client.FetchUsage(context.Background())
	if reason, status := UsageReadFailure(err); reason != "unauthorized" || status != http.StatusUnauthorized || strings.Contains(err.Error(), "secret") {
		t.Fatalf("failure = %v (%s, %d)", err, reason, status)
	}
	missing := NewOpenRouterUsageClient(filepath.Join(t.TempDir(), "missing.json"))
	if _, err := missing.FetchUsage(context.Background()); err == nil {
		t.Fatal("missing credentials must fail")
	} else if reason, _ := UsageReadFailure(err); reason != "credential_missing" {
		t.Fatalf("missing reason = %q", reason)
	}
}

func TestLimitCatalogLoadsAndClassifiesFreeModels(t *testing.T) {
	if _, err := loadLimitCatalog(); err != nil {
		t.Fatalf("embedded catalog: %v", err)
	}
	if free, known := CatalogFreeModel("opencode/nemotron-3-ultra-free"); !free || !known {
		t.Fatalf("catalog free model = %v %v", free, known)
	}
	if _, known := CatalogFreeModel("acme/unknown-model"); known {
		t.Fatal("an unlisted model must stay unknown")
	}
	defaults := DefaultTierLimits("openrouter", TierFree, "", false)
	if defaults.RequestsPerMinute == nil || *defaults.RequestsPerMinute != 20 || defaults.Provenance["requests_per_minute"] != ProvenancePublished {
		t.Fatalf("openrouter defaults = %+v", defaults)
	}
}

func TestLimitCatalogHasLLMGatewayTierDefaults(t *testing.T) {
	free := DefaultTierLimits("llmgateway", TierFree, "", false)
	if free.RequestsPerMinute == nil || *free.RequestsPerMinute != 20 || !free.RequestsPerModel || free.Provenance["requests_per_minute"] != ProvenanceMeasured {
		t.Fatalf("llmgateway free defaults = %+v", free)
	}
	sub := DefaultTierLimits("llmgateway", TierSubscription, "", false)
	if sub.RequestsPerMinute == nil || *sub.RequestsPerMinute != 120 || sub.MaxConcurrentTurns == nil || *sub.MaxConcurrentTurns != 50 {
		t.Fatalf("llmgateway subscription defaults = %+v", sub)
	}
	paid := DefaultTierLimits("llmgateway", TierPaid, "", false)
	if paid.RequestsPerMinute == nil || *paid.RequestsPerMinute != 600 || paid.MaxConcurrentTurns == nil || *paid.MaxConcurrentTurns != 100 || len(paid.Windows) != 2 {
		t.Fatalf("llmgateway paid defaults = %+v", paid)
	}
	if paid.Windows[0].Unit != "usd" || paid.Windows[0].Value == nil || *paid.Windows[0].Value != 25 || paid.Provenance["windows"] != ProvenancePublished {
		t.Fatalf("llmgateway paid windows = %+v", paid.Windows)
	}
}
