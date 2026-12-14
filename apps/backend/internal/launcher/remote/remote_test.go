package remote

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/externalagent/apiv1"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestRemoteCLIOpenAPIWorksOffline(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"openapi"}, &stdout, &stderr, env(nil))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !bytes.Equal(stdout.Bytes(), apiv1.OpenAPISpec()) {
		t.Fatal("openapi output does not match the embedded canonical YAML")
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestRemoteCLIOpenAPIReportsWriteFailure(t *testing.T) {
	var stderr bytes.Buffer
	code := Run([]string{"openapi"}, failingWriter{}, &stderr, env(nil))
	if code != 1 || !strings.Contains(stderr.String(), "failed to write") {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
}

func TestRemoteCLIHelpWithoutCredentials(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--help"}, &stdout, &stderr, env(nil))
	if code != 0 || !strings.Contains(stdout.String(), "KANDEV_REMOTE_URL") {
		t.Fatalf("exit = %d, stdout = %s", code, stdout.String())
	}
}

func TestRemoteCLIUsageFailureExitsTwo(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "get"}, &stdout, &stderr, env(nil))
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

func TestRemoteCLINormalizesOrigin(t *testing.T) {
	cases := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"https://kandev.example.com/", "https://kandev.example.com", false},
		{"https://kandev.example.com/base", "", true},
		{"https://kandev.example.com/base/", "", true},
		{"http://127.0.0.1:38429", "http://127.0.0.1:38429", false},
		{"http://[::1]:38429", "http://[::1]:38429", false},
		{"http://localhost:38429", "", true},
		{"http://192.0.2.10:38429", "", true},
		{"ftp://kandev.example.com", "", true},
		{"https://user:pass@kandev.example.com", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeOrigin(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%q: expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.raw, got, err, tc.want)
		}
	}
}

func TestRemoteCLIHTTPHeadersAndOutput(t *testing.T) {
	var seen http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		if r.URL.Path != "/api/v1/external/workspaces" || r.Method != http.MethodGet {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workspaces":[{"id":"ws-1","name":"Homelab","mode":"kanban"}]}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"workspaces", "list"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":       server.URL,
		"KANDEV_AGENT_TOKEN":      "kandev_agent_secret",
		"CF_ACCESS_CLIENT_ID":     "cf-id",
		"CF_ACCESS_CLIENT_SECRET": "cf-secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if seen.Get("Authorization") != "Bearer kandev_agent_secret" {
		t.Fatalf("authorization = %q", seen.Get("Authorization"))
	}
	if seen.Get("CF-Access-Client-Id") != "cf-id" || seen.Get("CF-Access-Client-Secret") != "cf-secret" {
		t.Fatalf("cloudflare headers = %#v", seen)
	}
	if !strings.Contains(stdout.String(), `"ws-1"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRemoteCLIAgentsListReturnsOnlyAgents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workflows":[{"id":"wf","name":"Board"}],"repositories":[],"agents":[{"id":"agent-1","name":"Claude","profiles":[{"id":"p1","name":"Sonnet"}]}],"projects":[],"capabilities":{"create_task":false,"start_agent":false}}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"agents", "list", "--workspace", "ws-1"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"agent-1"`) || strings.Contains(stdout.String(), `"workflows"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRemoteCLIReportsBoundedHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"task submission requires create access; bearer kandev_agent_secret cf-secret"}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"task-options", "--workspace", "ws-1"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":       server.URL,
		"KANDEV_AGENT_TOKEN":      "kandev_agent_secret",
		"CF_ACCESS_CLIENT_ID":     "cf-id",
		"CF_ACCESS_CLIENT_SECRET": "cf-secret",
	}))
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "HTTP 403") || !strings.Contains(stderr.String(), "create access") {
		t.Fatalf("stderr = %s", stderr.String())
	}
	if strings.Contains(stderr.String(), "kandev_agent_secret") || strings.Contains(stderr.String(), "cf-secret") {
		t.Fatalf("stderr leaked a credential: %s", stderr.String())
	}
}

func TestRemoteCLIRejectsInvalidSuccessJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workspaces":`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"workspaces", "list"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "not valid JSON") {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

func TestRemoteCLITreatsRedirectAsFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.test/elsewhere", http.StatusFound)
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"workspaces", "list"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 1 || !strings.Contains(stderr.String(), "HTTP 302") {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
}

func TestRemoteCLICreateReadsDescriptionFile(t *testing.T) {
	descriptionPath := filepath.Join(t.TempDir(), "prompt.md")
	if err := os.WriteFile(descriptionPath, []byte("do the thing"), 0o600); err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/workspaces/ws-1/tasks" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"task":{"id":"task-1","title":"Do","state":"todo","priority":"","workflow_id":"wf-1","workflow_step_id":"step-1","updated_at":"2026-12-05T00:00:00Z"},"external_id":"ext-1","deduplicated":false,"creation_complete":true}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"tasks", "create", "--workspace", "ws-1", "--title", "Do", "--external-id", "ext-1",
		"--workflow", "wf-1", "--description-file", descriptionPath, "--repository", "repo-1",
	}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if body["description"] != "do the thing" || body["external_id"] != "ext-1" {
		t.Fatalf("body = %#v", body)
	}
	repositories, ok := body["repository_ids"].([]any)
	if !ok || len(repositories) != 1 || repositories[0] != "repo-1" {
		t.Fatalf("repository_ids = %#v", body["repository_ids"])
	}
}

func TestRemoteCLIRejectsNonPositivePagination(t *testing.T) {
	for _, args := range [][]string{
		{"tasks", "list", "--workspace", "ws-1", "--page", "0"},
		{"tasks", "list", "--workspace", "ws-1", "--page-size", "0"},
		{"tasks", "list", "--workspace", "ws-1", "--page", "-1"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(args, &stdout, &stderr, env(nil))
		if code != 2 || !strings.Contains(stderr.String(), "at least 1") {
			t.Fatalf("%v: exit = %d, stderr = %s", args, code, stderr.String())
		}
	}
}

func TestRemoteCLIDescriptionFileErrorIncludesCause(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.md")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"tasks", "create", "--workspace", "ws-1", "--title", "Do", "--external-id", "ext-1",
		"--workflow", "wf-1", "--description-file", missing,
	}, &stdout, &stderr, env(nil))
	if code != 2 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "could not read --description-file") ||
		!strings.Contains(stderr.String(), "no such file") {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

func TestRemoteCLITasksListForwardsPagination(t *testing.T) {
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/workspaces/ws-1/tasks" || r.Method != http.MethodGet {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		query = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[],"total":0}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"tasks", "list", "--workspace", "ws-1", "--page", "2", "--page-size", "25",
	}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if query != "page=2&page_size=25" {
		t.Fatalf("query = %q", query)
	}
	if !strings.Contains(stdout.String(), `"total":0`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRemoteCLITasksGetHTTPPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/workspaces/ws-1/tasks/task-1" || r.Method != http.MethodGet {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"task-1","title":"Do","state":"todo","updated_at":"2026-12-05T00:00:00Z"}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "get", "--workspace", "ws-1", "--id", "task-1"},
		&stdout, &stderr, env(map[string]string{
			"KANDEV_REMOTE_URL":  server.URL,
			"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
		}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"id":"task-1"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}
