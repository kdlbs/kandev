package jira

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testCloudID = "11111111-2222-3333-4444-555555555555"

func newTestHTTPServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

func scopedClientTo(siteURL, gatewayURL, email, secret string) *CloudClient {
	cfg := &JiraConfig{
		SiteURL:      siteURL,
		Email:        email,
		AuthMethod:   AuthMethodAPIToken,
		InstanceType: InstanceTypeCloud,
	}
	c := NewCloudClient(cfg, secret)
	c.gatewayBaseURL = gatewayURL
	return c
}

func TestCloudClient_ScopedAPIToken_RoutesViaGateway(t *testing.T) {
	email := "svc-bot@serviceaccount.atlassian.com"
	token := "ATSTT3xFtestscopedtoken"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))
	gwPrefix := "/ex/jira/" + testCloudID

	site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_edge/tenant_info" {
			t.Errorf("unexpected site path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("tenant_info request must not carry Authorization, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
	})

	gateway := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("gateway auth header = %q, want %q", got, wantAuth)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case gwPrefix + "/rest/api/3/myself":
			_, _ = w.Write([]byte(`{"accountId":"acct-1","displayName":"Bot","emailAddress":"` + email + `"}`))
		case gwPrefix + "/rest/api/3/issue/PROJ-1/transitions":
			_, _ = w.Write([]byte(`{"transitions":[{"id":"11","name":"Start","to":{"id":"3","name":"In Progress"}}]}`))
		case gwPrefix + "/rest/api/3/issue/PROJ-1":
			_, _ = w.Write([]byte(`{"key":"PROJ-1","fields":{"summary":"Scoped token issue","status":{"id":"3","name":"In Progress"},"project":{"key":"PROJ"},"issuetype":{"name":"Bug"}}}`))
		default:
			t.Errorf("unexpected gateway path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	// Secret carries trailing spaces, which must be trimmed before auth.
	c := scopedClientTo(site.URL, gateway.URL, email, "  "+token+"  ")

	res, err := c.TestAuth(context.Background())
	if err != nil {
		t.Fatalf("test auth: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected OK=true, got %+v", res)
	}
	if res.AccountID != "acct-1" || res.Email != email {
		t.Errorf("test auth result = %+v, want accountId acct-1 email %s", res, email)
	}

	ticket, err := c.GetTicket(context.Background(), "PROJ-1")
	if err != nil {
		t.Fatalf("get ticket: %v", err)
	}
	wantURL := site.URL + "/browse/PROJ-1"
	if ticket.URL != wantURL {
		t.Errorf("ticket URL = %q, want site URL %q", ticket.URL, wantURL)
	}
}

func TestCloudClient_ScopedAPIToken_CachesCloudID(t *testing.T) {
	var tenantHits atomic.Int32
	email := "svc-bot@serviceaccount.atlassian.com"
	token := "ATSTT3xFtestscopedtoken"
	gwPrefix := "/ex/jira/" + testCloudID

	site := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
		tenantHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
	})
	gateway := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != gwPrefix+"/rest/api/3/myself" {
			t.Errorf("unexpected gateway path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"acct-1","displayName":"Bot","emailAddress":"` + email + `"}`))
	})

	c := scopedClientTo(site.URL, gateway.URL, email, token)
	for i := range 2 {
		res, err := c.TestAuth(context.Background())
		if err != nil {
			t.Fatalf("test auth call %d: %v", i, err)
		}
		if !res.OK {
			t.Fatalf("test auth call %d: expected OK=true, got %+v", i, res)
		}
	}
	if got := tenantHits.Load(); got != 1 {
		t.Errorf("tenant_info hits = %d, want 1", got)
	}
}

func TestCloudClient_ScopedAPIToken_RejectsSiteURLCredentials(t *testing.T) {
	var tenantHits atomic.Int32
	site := newTestHTTPServer(t, func(w http.ResponseWriter, _ *http.Request) {
		tenantHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
	})

	siteURL := strings.Replace(site.URL, "http://", "http://jira-user:site-password@", 1)
	c := scopedClientTo(siteURL, "http://127.0.0.1:1", "user@example.com", "ATSTTtest")
	result, err := c.TestAuth(context.Background())
	if err != nil {
		t.Fatalf("test auth: %v", err)
	}
	if result.OK {
		t.Fatalf("expected test auth to reject site URL credentials, got %+v", result)
	}
	if !strings.Contains(result.Error, "site URL must not contain credentials") {
		t.Errorf("error = %q, want credential rejection diagnostic", result.Error)
	}
	if strings.Contains(result.Error, "site-password") || strings.Contains(result.Error, "jira-user") {
		t.Errorf("error exposes site URL credentials: %q", result.Error)
	}
	if got := tenantHits.Load(); got != 0 {
		t.Errorf("tenant_info requests = %d, want 0", got)
	}
}

func TestCloudClient_ScopedAPIToken_CloudIDResolutionFailure(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "upstream error", status: http.StatusInternalServerError, body: `{"error":"boom"}`},
		{name: "invalid json", status: http.StatusOK, body: `not-json`},
		{name: "missing cloud id", status: http.StatusOK, body: `{"cloudId":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			email := "svc-bot@serviceaccount.atlassian.com"
			token := "ATSTT3xFtestscopedtoken"
			gwPrefix := "/ex/jira/" + testCloudID
			var fail atomic.Bool
			fail.Store(true)
			var tenantHits atomic.Int32
			var sawAuth atomic.Bool
			var gatewayCalls atomic.Int32

			site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/_edge/tenant_info" {
					t.Errorf("unexpected site path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				tenantHits.Add(1)
				if r.Header.Get("Authorization") != "" {
					sawAuth.Store(true)
				}
				w.Header().Set("Content-Type", "application/json")
				if fail.Load() {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
			})
			gateway := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
				gatewayCalls.Add(1)
				if r.URL.Path != gwPrefix+"/rest/api/3/myself" {
					t.Errorf("unexpected gateway path: %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"accountId":"acct-1","displayName":"Bot","emailAddress":"` + email + `"}`))
			})

			c := scopedClientTo(site.URL, gateway.URL, email, token)
			res, err := c.TestAuth(context.Background())
			if err != nil {
				t.Fatalf("test auth should return result, got error: %v", err)
			}
			if res.OK {
				t.Fatalf("expected OK=false, got %+v", res)
			}
			if !strings.Contains(strings.ToLower(res.Error), "cloud id") {
				t.Errorf("error = %q, want mention of cloud id", res.Error)
			}
			if gatewayCalls.Load() != 0 {
				t.Errorf("gateway calls = %d, want 0 after resolution failure", gatewayCalls.Load())
			}
			if sawAuth.Load() {
				t.Error("tenant_info request must not carry Authorization")
			}

			// A failed resolution must not be cached: the next call retries.
			fail.Store(false)
			res, err = c.TestAuth(context.Background())
			if err != nil {
				t.Fatalf("retry test auth: %v", err)
			}
			if !res.OK {
				t.Fatalf("retry test auth: expected OK=true, got %+v", res)
			}
			if tenantHits.Load() != 2 {
				t.Errorf("tenant_info hits = %d, want 2 (initial failure + retry)", tenantHits.Load())
			}
			if gatewayCalls.Load() != 1 {
				t.Errorf("gateway calls = %d, want 1 after successful retry", gatewayCalls.Load())
			}
		})
	}
}

func TestCloudClient_ScopedAPIToken_WaiterHonorsContext(t *testing.T) {
	email := "svc-bot@serviceaccount.atlassian.com"
	token := "ATSTT3xFtestscopedtoken"
	gwPrefix := "/ex/jira/" + testCloudID
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var tenantHits atomic.Int32

	site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_edge/tenant_info" {
			t.Errorf("unexpected site path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		tenantHits.Add(1)
		enteredOnce.Do(func() { close(entered) })
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
	})
	gateway := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != gwPrefix+"/rest/api/3/myself" {
			t.Errorf("unexpected gateway path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"acct-1","displayName":"Bot","emailAddress":"` + email + `"}`))
	})

	c := scopedClientTo(site.URL, gateway.URL, email, token)
	leaderDone := make(chan struct {
		res *TestConnectionResult
		err error
	}, 1)
	go func() {
		res, err := c.TestAuth(context.Background())
		leaderDone <- struct {
			res *TestConnectionResult
			err error
		}{res, err}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("leader did not start tenant_info lookup")
	}

	waitCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	res, err := c.TestAuth(waitCtx)
	if err != nil {
		t.Fatalf("waiter test auth returned error: %v", err)
	}
	if res.OK {
		t.Fatalf("waiter expected canceled result, got %+v", res)
	}
	if !strings.Contains(strings.ToLower(res.Error), "deadline exceeded") {
		t.Errorf("waiter error = %q, want context deadline exceeded", res.Error)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("waiter blocked for %s, want prompt return on context end", elapsed)
	}

	unblock()
	select {
	case out := <-leaderDone:
		if out.err != nil {
			t.Fatalf("leader test auth: %v", out.err)
		}
		if !out.res.OK {
			t.Fatalf("leader expected OK=true, got %+v", out.res)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("leader did not finish after release")
	}

	res, err = c.TestAuth(context.Background())
	if err != nil {
		t.Fatalf("cached test auth: %v", err)
	}
	if !res.OK {
		t.Fatalf("cached expected OK=true, got %+v", res)
	}
	if got := tenantHits.Load(); got != 1 {
		t.Errorf("tenant_info hits = %d, want 1", got)
	}
}

func TestCloudClient_ScopedAPIToken_WaiterSharesResolution(t *testing.T) {
	email := "svc-bot@serviceaccount.atlassian.com"
	token := "ATSTT3xFtestscopedtoken"
	gwPrefix := "/ex/jira/" + testCloudID
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce, releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var tenantHits atomic.Int32

	site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_edge/tenant_info" {
			t.Errorf("unexpected site path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		tenantHits.Add(1)
		enteredOnce.Do(func() { close(entered) })
		<-release
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cloudId":"` + testCloudID + `"}`))
	})
	gateway := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != gwPrefix+"/rest/api/3/myself" {
			t.Errorf("unexpected gateway path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"acct-1","displayName":"Bot","emailAddress":"` + email + `"}`))
	})

	c := scopedClientTo(site.URL, gateway.URL, email, token)
	results := make(chan struct {
		res *TestConnectionResult
		err error
	}, 2)
	call := func() {
		res, err := c.TestAuth(context.Background())
		results <- struct {
			res *TestConnectionResult
			err error
		}{res, err}
	}
	go call()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("leader did not start tenant_info lookup")
	}
	waiting := newDoneSignalContext(context.Background())
	go func() {
		res, err := c.TestAuth(waiting)
		results <- struct {
			res *TestConnectionResult
			err error
		}{res: res, err: err}
	}()
	select {
	case <-waiting.observed:
	case <-time.After(2 * time.Second):
		t.Fatal("waiter did not enter the in-flight lookup wait")
	}
	unblock()

	for i := range 2 {
		select {
		case out := <-results:
			if out.err != nil {
				t.Fatalf("call %d test auth: %v", i, out.err)
			}
			if !out.res.OK {
				t.Fatalf("call %d expected OK=true, got %+v", i, out.res)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("call %d did not complete", i)
		}
	}
	if got := tenantHits.Load(); got != 1 {
		t.Errorf("tenant_info hits = %d, want 1", got)
	}
}

type doneSignalContext struct {
	context.Context
	once     sync.Once
	observed chan struct{}
}

func newDoneSignalContext(ctx context.Context) *doneSignalContext {
	return &doneSignalContext{Context: ctx, observed: make(chan struct{})}
}

func (c *doneSignalContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Done()
}

func TestCloudClient_ClassicAPIToken_DoesNotResolveCloudID(t *testing.T) {
	email := "user@example.com"
	token := "ATATTclassictoken"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))

	site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_edge/tenant_info" {
			t.Error("classic api_token must not request tenant_info")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/rest/api/3/myself" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("auth header = %q, want %q", got, wantAuth)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"acct-2","displayName":"User","emailAddress":"` + email + `"}`))
	})

	c := scopedClientTo(site.URL, "http://127.0.0.1:1", email, token)
	res, err := c.TestAuth(context.Background())
	if err != nil {
		t.Fatalf("test auth: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected OK=true, got %+v", res)
	}
}

func TestCloudClient_APIToken_TrimsSecretWhitespace(t *testing.T) {
	email := "user@example.com"
	token := "ATATTclassictoken"
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(email+":"+token))

	site := newTestHTTPServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("auth header = %q, want %q", got, wantAuth)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"acct-2","displayName":"User","emailAddress":"` + email + `"}`))
	})

	c := scopedClientTo(site.URL, "http://127.0.0.1:1", email, "  "+token+" \n")
	res, err := c.TestAuth(context.Background())
	if err != nil {
		t.Fatalf("test auth: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected OK=true, got %+v", res)
	}
}
