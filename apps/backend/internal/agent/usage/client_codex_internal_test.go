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

type fakeCodexResolver struct {
	credential   hostusage.CodexCredential
	refreshed    hostusage.CodexCredential
	resolveErr   error
	refreshErr   error
	resolveCalls int
	refreshCalls int
	rejected     string
}

func (f *fakeCodexResolver) ResolveCodex(context.Context) (hostusage.CodexCredential, error) {
	f.resolveCalls++
	return f.credential, f.resolveErr
}

func (f *fakeCodexResolver) RefreshCodex(
	_ context.Context,
	rejectedAccessToken string,
) (hostusage.CodexCredential, error) {
	f.refreshCalls++
	f.rejected = rejectedAccessToken
	return f.refreshed, f.refreshErr
}

func newTestCodexClient(resolver hostusage.CodexResolver, endpoint string) *CodexUsageClient {
	return NewCodexUsageClient(CodexUsageClientOptions{Credentials: resolver, Endpoint: endpoint})
}

const codexUsageBody = `{
	"plan_type": "plus",
	"rate_limit": {
		"allowed": true,
		"limit_reached": false,
		"primary_window": {"used_percent": 42.5, "limit_window_seconds": 18000, "reset_after_seconds": 9000, "reset_at": 1786644793},
		"secondary_window": {"used_percent": 7, "limit_window_seconds": 604800, "reset_after_seconds": 302400, "reset_at": 1786944793}
	},
	"credits": {"has_credits": false}
}`

func TestCodexFetchUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.Header.Get("chatgpt-account-id"); got != "acct-123" {
			t.Errorf("chatgpt-account-id = %q", got)
		}
		_, _ = w.Write([]byte(codexUsageBody))
	}))
	defer srv.Close()

	resolver := &fakeCodexResolver{credential: hostusage.CodexCredential{AccessToken: "access-token", AccountID: "acct-123"}}
	got, err := newTestCodexClient(resolver, srv.URL).FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if got.Provider != "openai" {
		t.Errorf("Provider = %q", got.Provider)
	}
	if got.Plan != "plus" {
		t.Errorf("Plan = %q, want plus", got.Plan)
	}
	if len(got.Windows) != 2 {
		t.Fatalf("Windows = %+v, want 2", got.Windows)
	}
	if got.Windows[0].Label != "5-hour" || got.Windows[0].UtilizationPct != 42.5 {
		t.Errorf("window[0] = %+v", got.Windows[0])
	}
	if !got.Windows[0].ResetAt.Equal(time.Unix(1786644793, 0)) {
		t.Errorf("window[0].ResetAt = %v", got.Windows[0].ResetAt)
	}
	if got.Windows[1].Label != "7-day" || got.Windows[1].UtilizationPct != 7 {
		t.Errorf("window[1] = %+v", got.Windows[1])
	}
}

func TestCodexFetchUsage_NullSecondaryWindow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{
			"plan_type": "free",
			"rate_limit": {
				"primary_window": {"used_percent": 5, "limit_window_seconds": 2592000, "reset_after_seconds": 2592000, "reset_at": 1786644793},
				"secondary_window": null
			}
		}`))
	}))
	defer srv.Close()

	resolver := &fakeCodexResolver{credential: hostusage.CodexCredential{AccessToken: "access-token"}}
	got, err := newTestCodexClient(resolver, srv.URL).FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if len(got.Windows) != 1 {
		t.Fatalf("Windows = %+v, want 1", got.Windows)
	}
	if got.Windows[0].Label != "30-day" {
		t.Errorf("label = %q, want 30-day", got.Windows[0].Label)
	}
}

// A rejected Codex access token triggers exactly one resolver rotation and one
// retried request.
func TestCodexFetchUsage_RetriesOnceWithRotatedCredential(t *testing.T) {
	var usageCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		usageCalls++
		if usageCalls == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer new-access" {
			t.Errorf("Authorization after refresh = %q", got)
		}
		if got := r.Header.Get("chatgpt-account-id"); got != "acct-123" {
			t.Errorf("chatgpt-account-id after refresh = %q", got)
		}
		_, _ = w.Write([]byte(codexUsageBody))
	}))
	defer srv.Close()

	resolver := &fakeCodexResolver{
		credential: hostusage.CodexCredential{AccessToken: "rejected-access", AccountID: "acct-123"},
		refreshed:  hostusage.CodexCredential{AccessToken: "new-access", AccountID: "acct-123"},
	}
	got, err := newTestCodexClient(resolver, srv.URL).FetchUsage(context.Background())
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if got.Plan != "plus" {
		t.Errorf("Plan = %q", got.Plan)
	}
	if usageCalls != 2 || resolver.refreshCalls != 1 || resolver.rejected != "rejected-access" {
		t.Fatalf("calls = %d refresh = %d rejected = %q", usageCalls, resolver.refreshCalls, resolver.rejected)
	}
}

// Without a refresh grant the original typed 401 status survives the failed
// rotation attempt, so cache status and pacing behavior is unchanged.
func TestCodexFetchUsage_NoRefreshGrantPreservesStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	resolver := &fakeCodexResolver{
		credential: hostusage.CodexCredential{AccessToken: "rejected-access"},
		refreshErr: hostusage.ErrNoRefreshGrant,
	}
	_, err := newTestCodexClient(resolver, srv.URL).FetchUsage(context.Background())
	var status statusCodeHint
	if !errors.As(err, &status) || status.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("FetchUsage error = %v, want typed 401", err)
	}
}

func TestCodexFetchUsageRequiresCredentialResolver(t *testing.T) {
	client := NewCodexUsageClient(CodexUsageClientOptions{})
	if _, err := client.FetchUsage(context.Background()); err == nil {
		t.Fatal("FetchUsage succeeded without a credential resolver")
	}
}

func TestCodexWindowLabel(t *testing.T) {
	cases := map[int64]string{
		0:       "current",
		18000:   "5-hour",
		86400:   "1-day",
		604800:  "7-day",
		2592000: "30-day",
	}
	for seconds, want := range cases {
		if got := codexWindowLabel(seconds); got != want {
			t.Errorf("codexWindowLabel(%d) = %q, want %q", seconds, got, want)
		}
	}
}
