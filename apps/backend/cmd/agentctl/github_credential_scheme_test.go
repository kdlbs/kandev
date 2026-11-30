package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/githubauth"
)

func TestGitHubCredentialHelperForwardsHTTPProtocolFromScopes(t *testing.T) {
	var request githubBrokerResolveRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, `{"username":"oauth2","password":"token"}`)
	}))
	t.Cleanup(server.Close)
	env := githubCredentialTestEnv(server.URL + "/resolve")
	env[envGitHubCredentialScopes] = `[
		{"lease":"http-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"team","repo":"widgets","host":"forge.internal:3000","path":"/team/widgets.git","protocol":"http"}
	]`

	err := runGitHubCredentialHelper(
		context.Background(), []string{"get"},
		strings.NewReader("protocol=http\nhost=forge.internal:3000\npath=team/widgets.git\n\n"),
		io.Discard, lookupEnv(env), server.Client(),
	)
	if err != nil {
		t.Fatalf("runGitHubCredentialHelper() error = %v", err)
	}
	if request.Protocol != "http" {
		t.Fatalf("broker request protocol = %q, want http", request.Protocol)
	}
}

func TestGitHubCredentialHelperRejectsCrossSchemeScope(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	env := githubCredentialTestEnv(server.URL + "/resolve")
	env[envGitHubCredentialScopes] = `[
		{"lease":"http-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"team","repo":"widgets","host":"forge.internal:3000","path":"/team/widgets.git","protocol":"http"}
	]`

	err := runGitHubCredentialHelper(
		context.Background(), []string{"get"},
		strings.NewReader("protocol=https\nhost=forge.internal:3000\npath=team/widgets.git\n\n"),
		io.Discard, lookupEnv(env), server.Client(),
	)
	if err == nil {
		t.Fatal("runGitHubCredentialHelper() error = nil, want cross-scheme rejection")
	}
	if requests != 0 {
		t.Fatalf("broker requests = %d, want 0", requests)
	}
}

func TestGitHubCredentialHelperSingleScopeDefaultsProtocolToHTTPS(t *testing.T) {
	var request githubBrokerResolveRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = io.WriteString(w, `{"username":"x-access-token","password":"token"}`)
	}))
	t.Cleanup(server.Close)
	env := githubCredentialTestEnv(server.URL + "/resolve")
	env[githubauth.CredentialProtocolEnv] = ""

	err := runGitHubCredentialHelper(
		context.Background(), []string{"get"},
		strings.NewReader("protocol=https\nhost=github.com\npath=acme/widgets.git\n\n"),
		io.Discard, lookupEnv(env), server.Client(),
	)
	if err != nil {
		t.Fatalf("runGitHubCredentialHelper() error = %v", err)
	}
	if request.Protocol != "https" {
		t.Fatalf("broker request protocol = %q, want https", request.Protocol)
	}
}

func TestGitHubCredentialHelperHTTPFailsClosedAfterPolicyDisable(t *testing.T) {
	allowHTTP := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request githubBrokerResolveRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
		}
		if request.Protocol == "http" && !allowHTTP {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code":"github_credential_denied"}`)
			return
		}
		switch r.URL.Path {
		case "/resolve":
			_, _ = io.WriteString(w, `{"username":"oauth2","password":"token"}`)
		case "/reissue":
			if request.Protocol == "http" && !allowHTTP {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"code":"github_credential_denied"}`)
				return
			}
			_, _ = io.WriteString(w, `{"token":"replacement-lease"}`)
		default:
			t.Errorf("unexpected endpoint %q", r.URL.Path)
		}
	}))
	t.Cleanup(server.Close)
	env := githubCredentialTestEnv(server.URL + "/resolve")
	env[envGitHubCredentialScopes] = `[
		{"lease":"http-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"team","repo":"widgets","host":"forge.internal:3000","path":"/team/widgets.git","protocol":"http"},
		{"lease":"https-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"acme","repo":"widgets","host":"github.com","path":"/acme/widgets.git","protocol":"https"}
	]`
	run := func(body string) error {
		return runGitHubCredentialHelper(
			context.Background(), []string{"get"},
			strings.NewReader(body), io.Discard, lookupEnv(env), server.Client(),
		)
	}

	if err := run("protocol=http\nhost=forge.internal:3000\npath=team/widgets.git\n\n"); err != nil {
		t.Fatalf("helper failed while HTTP was enabled: %v", err)
	}
	allowHTTP = false
	if err := run("protocol=http\nhost=forge.internal:3000\npath=team/widgets.git\n\n"); err == nil {
		t.Fatal("helper succeeded after HTTP was disabled")
	}
	if err := run("protocol=https\nhost=github.com\npath=acme/widgets.git\n\n"); err != nil {
		t.Fatalf("HTTPS helper failed after HTTP was disabled: %v", err)
	}
}
