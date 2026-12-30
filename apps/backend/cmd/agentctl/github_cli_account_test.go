package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const accountTestScopes = `[
	{"lease":"repo-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"acme","repo":"widgets","host":"github.com","path":"/acme/widgets.git"},
	{"account_scope":true,"lease":"account-lease","task_id":"task-1","session_id":"session-1","host":"github.com","protocol":"https"}
]`

func accountBroker(t *testing.T, requests *[]githubBrokerResolveRequest, failRepository bool) (map[string]string, *http.Client) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request githubBrokerResolveRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		*requests = append(*requests, request)
		if failRepository && !request.AccountScope {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = io.WriteString(w, `{"username":"x-access-token","password":"token"}`)
	}))
	t.Cleanup(server.Close)
	env := githubCredentialTestEnv(server.URL)
	env["PATH"] = "/shim:/usr/bin"
	env[envGitHubCredentialScopes] = accountTestScopes
	return env, server.Client()
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
func TestGitHubCLIShimAccountScope(t *testing.T) {
	const other = "https://github.com/other/sdk/pull/11"
	for _, tc := range []struct {
		name    string
		args    []string
		ghRepo  string
		account bool
		wantErr bool
	}{
		{name: "outside URL", args: []string{"pr", "view", other}, ghRepo: "acme/widgets", account: true},
		{name: "outside repo flag", args: []string{"pr", "list", "--repo", "other/sdk"}, account: true},
		{name: "outside GH_REPO", args: []string{"pr", "list"}, ghRepo: "other/sdk", account: true},
		{name: "outside API path", args: []string{"api", "repos/other/sdk/pulls"}, ghRepo: "acme/widgets", account: true},
		{name: "attached repo", args: []string{"pr", "list", "--repo", "acme/widgets"}},
		{name: "other host URL", args: []string{"pr", "view", "https://example.com/other/sdk/pull/1"}, ghRepo: "acme/widgets", wantErr: true},
		{name: "other host repo", args: []string{"pr", "list", "--repo", "example.com/other/sdk"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []githubBrokerResolveRequest
			env, client := accountBroker(t, &requests, false)
			env["GH_REPO"] = tc.ghRepo
			err := runGitHubCLIShim(
				t.Context(), tc.args, strings.NewReader(""), io.Discard, io.Discard,
				lookupEnv(env), func() []string { return envMap(env) }, client, "/shim",
				func(string, string) (string, error) { return "/usr/bin/gh", nil },
				func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error { return nil },
			)
			if tc.wantErr {
				if err == nil || len(requests) != 0 {
					t.Fatalf("error = %v, requests = %+v; want rejection before redemption", err, requests)
				}
				return
			}
			if err != nil {
				t.Fatalf("runGitHubCLIShim() error = %v", err)
			}
			if len(requests) != 1 || requests[0].AccountScope != tc.account {
				t.Fatalf("requests = %+v, want one with account_scope=%t", requests, tc.account)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
func TestGitHubCredentialHelperAccountScope(t *testing.T) {
	for _, tc := range []struct {
		name           string
		input          string
		failRepository bool
		wantLease      string
		wantErr        bool
	}{
		{name: "unattached", input: "protocol=https\nhost=github.com\npath=other/sdk.git", wantLease: "account-lease"},
		{name: "attached", input: "protocol=https\nhost=github.com\npath=acme/widgets.git", wantLease: "repo-lease"},
		{name: "failing attached", input: "protocol=https\nhost=github.com\npath=acme/widgets.git", failRepository: true, wantLease: "repo-lease", wantErr: true},
		{name: "attached with other case", input: "protocol=https\nhost=github.com\npath=Acme/Widgets", wantErr: true},
		{name: "other host", input: "protocol=https\nhost=example.com\npath=other/sdk", wantErr: true},
		{name: "plain http", input: "protocol=http\nhost=github.com\npath=other/sdk", wantErr: true},
		{name: "not a repository", input: "protocol=https\nhost=github.com\npath=other", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []githubBrokerResolveRequest
			env, client := accountBroker(t, &requests, tc.failRepository)
			err := runGitHubCredentialHelper(
				t.Context(), []string{"get"}, strings.NewReader(tc.input+"\n\n"), io.Discard, lookupEnv(env), client,
			)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %t", err, tc.wantErr)
			}
			if tc.wantLease == "" {
				if len(requests) != 0 {
					t.Fatalf("requests = %+v, want none", requests)
				}
				return
			}
			if len(requests) != 1 || requests[0].Lease != tc.wantLease {
				t.Fatalf("requests = %+v, want one %s", requests, tc.wantLease)
			}
			if requests[0].AccountScope && (requests[0].Path != "" || requests[0].RepositoryID != "") {
				t.Fatalf("account redemption carried a repository: %+v", requests[0])
			}
		})
	}
}

const twoRepositoryAccountScopes = `[
	{"lease":"widgets-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"acme","repo":"widgets","host":"github.com","path":"/acme/widgets.git"},
	{"lease":"gadgets-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-2","owner":"acme","repo":"gadgets","host":"github.com","path":"/acme/gadgets.git"},
	{"account_scope":true,"lease":"account-lease","task_id":"task-1","session_id":"session-1","host":"github.com","protocol":"https"}
]`

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
func TestGitHubCLIShimKeepsAttachedTargetsOffAccountScope(t *testing.T) {
	const pull = "https://github.com/acme/gadgets/pull/1"
	for _, tc := range []struct {
		name   string
		args   []string
		denied bool
	}{
		{name: "URL", args: []string{"pr", "view", pull}},
		{name: "API path", args: []string{"api", "repos/acme/gadgets/pulls"}},
		{name: "other case flag", args: []string{"pr", "list", "-R", "Acme/Gadgets"}},
		{name: "denied URL", args: []string{"pr", "view", pull}, denied: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []githubBrokerResolveRequest
			env, client := accountBroker(t, &requests, tc.denied)
			env[envGitHubCredentialScopes] = twoRepositoryAccountScopes
			env["GH_REPO"] = "acme/widgets"
			err := runGitHubCLIShim(
				t.Context(), tc.args, strings.NewReader(""), io.Discard, io.Discard,
				lookupEnv(env), func() []string { return envMap(env) }, client, "/shim",
				func(string, string) (string, error) { return "/usr/bin/gh", nil },
				func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error { return nil },
			)
			if (err != nil) != tc.denied {
				t.Fatalf("error = %v, denied %t", err, tc.denied)
			}
			if len(requests) != 1 || requests[0].Lease != "gadgets-lease" {
				t.Fatalf("requests = %+v, want only gadgets-lease", requests)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
func TestGitHubCredentialHelperAccountScopeComparesHosts(t *testing.T) {
	var requests []githubBrokerResolveRequest
	env, client := accountBroker(t, &requests, false)
	env[envGitHubCredentialScopes] = strings.Replace(accountTestScopes,
		`"host":"github.com","path"`, `"host":"github.enterprise.example","path"`, 1)

	err := runGitHubCredentialHelper(
		t.Context(), []string{"get"}, strings.NewReader("protocol=https\nhost=github.com\npath=acme/widgets.git\n\n"),
		io.Discard, lookupEnv(env), client,
	)
	if err != nil {
		t.Fatalf("runGitHubCredentialHelper() error = %v", err)
	}
	if len(requests) != 1 || requests[0].Lease != "account-lease" {
		t.Fatalf("requests = %+v, want account-lease", requests)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
func TestGitHubCLIShimResolvesAPIHostBeforeMatchingAttached(t *testing.T) {
	const scopes = `[
		{"lease":"enterprise-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"acme","repo":"widgets","host":"github.enterprise.example","path":"/acme/widgets.git"},
		{"lease":"public-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-2","owner":"acme","repo":"widgets","host":"github.com","path":"/acme/widgets.git"},
		{"account_scope":true,"lease":"account-lease","task_id":"task-1","session_id":"session-1","host":"github.com","protocol":"https"}
	]`
	const path = "repos/acme/widgets/pulls"
	for _, tc := range []struct {
		name   string
		args   []string
		ghRepo string
		want   string
	}{
		{name: "selector host", args: []string{"api", path}, ghRepo: "github.com/acme/widgets", want: "public-lease"},
		{name: "hostname flag", args: []string{"api", "--hostname", "github.com", path}, want: "public-lease"},
		{name: "primary host", args: []string{"api", path}, ghRepo: "acme/widgets", want: "enterprise-lease"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []githubBrokerResolveRequest
			env, client := accountBroker(t, &requests, false)
			env[envGitHubCredentialScopes] = scopes
			env[envGitHubCredentialHost] = "github.enterprise.example"
			env["GH_REPO"] = tc.ghRepo
			err := runGitHubCLIShim(
				t.Context(), tc.args, strings.NewReader(""), io.Discard, io.Discard,
				lookupEnv(env), func() []string { return envMap(env) }, client, "/shim",
				func(string, string) (string, error) { return "/usr/bin/gh", nil },
				func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error { return nil },
			)
			if err != nil {
				t.Fatalf("runGitHubCLIShim() error = %v", err)
			}
			if len(requests) != 1 || requests[0].Lease != tc.want {
				t.Fatalf("requests = %+v, want %s", requests, tc.want)
			}
		})
	}
}
