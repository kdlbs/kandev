package remote

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func remoteMCPEnv(serverURL string) func(string) string {
	return env(map[string]string{
		"KANDEV_REMOTE_URL":  serverURL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	})
}

func TestRemoteCLIMCPCatalogCommandsAndJSONParity(t *testing.T) {
	var createBody, updateBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/external/workspaces/ws-1/mcp-servers":
			_, _ = w.Write([]byte(`{"servers":[{"id":"server-1","workspace_id":"ws-1","runtime_name":"tools","display_name":"Tools","enabled":true,"execution_mode":"existing_executable","transport":"stdio","connection":{"command":"npx"},"revision":1}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/external/workspaces/ws-1/mcp-servers/server-1":
			_, _ = w.Write([]byte(`{"id":"server-1","workspace_id":"ws-1","runtime_name":"tools","display_name":"Tools","enabled":true,"execution_mode":"existing_executable","transport":"stdio","connection":{"command":"npx"},"revision":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/external/workspaces/ws-1/mcp-servers":
			body, _ := io.ReadAll(r.Body)
			createBody = string(body)
			_, _ = w.Write([]byte(`{"id":"created-server","workspace_id":"ws-1","runtime_name":"created","display_name":"Created","enabled":true,"execution_mode":"existing_executable","transport":"stdio","connection":{"command":"npx"},"revision":1}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/external/workspaces/ws-1/mcp-servers/server-1":
			body, _ := io.ReadAll(r.Body)
			updateBody = string(body)
			_, _ = w.Write([]byte(`{"id":"server-1","workspace_id":"ws-1","runtime_name":"tools","display_name":"Renamed","enabled":true,"execution_mode":"existing_executable","transport":"stdio","connection":{"command":"npx"},"revision":2}`))
		default:
			t.Errorf("request = %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	configuration := remoteMCPEnv(server.URL)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"mcp", "list", "--workspace", "ws-1"}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"servers":[`) {
		t.Fatalf("list exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mcp", "get", "--workspace", "ws-1", "--id", "server-1"}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"id":"server-1"`) {
		t.Fatalf("get exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}

	createFile := filepath.Join(t.TempDir(), "create.json")
	create := `{"runtime_name":"created","display_name":"Created","execution_mode":"existing_executable","transport":"stdio","connection":{"command":"npx"}}`
	if err := os.WriteFile(createFile, []byte(create), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mcp", "create", "--workspace", "ws-1", "--body-file", createFile}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"id":"created-server"`) {
		t.Fatalf("create exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if createBody != create {
		t.Fatalf("create body = %s", createBody)
	}

	updateFile := filepath.Join(t.TempDir(), "update.json")
	update := `{"expected_revision":1,"display_name":"Renamed"}`
	if err := os.WriteFile(updateFile, []byte(update), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mcp", "update", "--workspace", "ws-1", "--id", "server-1", "--body-file", updateFile}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"revision":2`) {
		t.Fatalf("update exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if updateBody != update {
		t.Fatalf("update body = %s", updateBody)
	}
}

func TestRemoteCLIMCPSelectionCommands(t *testing.T) {
	var replaceBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/external/workspaces/ws-1/agent-profiles/profile-1/mcp-selections":
			_, _ = w.Write([]byte(`{"workspace_id":"ws-1","profile_id":"profile-1","definition_ids":[]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/external/workspaces/ws-1/agent-profiles/profile-1/mcp-selections":
			body, _ := io.ReadAll(r.Body)
			replaceBody = string(body)
			_, _ = w.Write([]byte(`{"workspace_id":"ws-1","profile_id":"profile-1","definition_ids":["server-1"]}`))
		default:
			t.Errorf("request = %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	configuration := remoteMCPEnv(server.URL)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"mcp", "selections", "get", "--workspace", "ws-1", "--profile", "profile-1"}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"definition_ids":[]`) {
		t.Fatalf("get exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}

	bodyFile := filepath.Join(t.TempDir(), "selection.json")
	body := `{"expected_definition_ids":[],"definition_ids":["server-1"]}`
	if err := os.WriteFile(bodyFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"mcp", "selections", "replace", "--workspace", "ws-1", "--profile", "profile-1", "--body-file", bodyFile}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"definition_ids":["server-1"]`) {
		t.Fatalf("replace exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if replaceBody != body {
		t.Fatalf("replace body = %s", replaceBody)
	}
}

func TestRemoteCLIProfilesIncludeExecutionQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/agents/agent-1/profiles" ||
			r.URL.Query().Get("include_execution") != "true" {
			t.Errorf("request = %s", r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"profiles":[]}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"profiles", "list", "--agent", "agent-1", "--include-execution"},
		&stdout, &stderr, remoteMCPEnv(server.URL))
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIHelpListsMCPCommands(t *testing.T) {
	help := Help()
	for _, expected := range []string{"remote mcp list", "remote mcp selections", "--include-execution"} {
		if !strings.Contains(help, expected) {
			t.Fatalf("help missing %q", expected)
		}
	}
}
