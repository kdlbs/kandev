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

func TestRemoteCLIManagementCapabilities(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/external/capabilities" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access":"manage","management_grants":["tasks","sessions"],"operations":{"read":["tasks.read"],"write":["tasks.update"]}}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"capabilities"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"management_grants":["tasks","sessions"]`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestRemoteCLIManagementWorkspacePageArguments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/workspaces" || r.URL.Query().Get("limit") != "25" || r.URL.Query().Get("cursor") != "next-page" {
			t.Errorf("request = %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"workspaces":[],"next_cursor":""}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"workspaces", "list", "--limit", "25", "--cursor", "next-page"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIManagementArchivedTaskListFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/external/workspaces/ws-1/tasks" ||
			r.URL.Query().Get("archive") != "archived" ||
			r.URL.Query().Get("page") != "2" ||
			r.URL.Query().Get("page_size") != "20" {
			t.Errorf("request = %s %s", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tasks":[],"total":0}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "list", "--workspace", "ws-1", "--archive", "archived", "--page", "2", "--page-size", "20"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 0 {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIManagementTaskDeletePreviewAndCommit(t *testing.T) {
	optionsFile := filepath.Join(t.TempDir(), "delete-options.json")
	if err := os.WriteFile(optionsFile, []byte(`{"cascade":true,"workspace_cleanup":"retain"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var previewBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantPath := "/api/v1/external/workspaces/ws-1/tasks/task-1/delete-preflight"
		if r.Method == http.MethodDelete {
			wantPath = "/api/v1/external/workspaces/ws-1/tasks/task-1"
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read preflight body: %v", err)
			}
			previewBody = string(body)
			_, _ = w.Write([]byte(`{"confirmation_id":"confirm-1","requires_discard_consent":false,"workspace_cleanup":"retain","workspace_inspection":"clean"}`))
		case http.MethodDelete:
			if r.Header.Get("X-Kandev-Task-Delete-Confirmation") != "confirm-1" {
				t.Errorf("confirmation header = %q", r.Header.Get("X-Kandev-Task-Delete-Confirmation"))
			}
			if r.URL.Query().Get("cascade") != "true" || r.URL.Query().Get("workspace_cleanup") != "retain" {
				t.Errorf("delete query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"success":true,"deleted_task_ids":["task-1"],"pending":false}`))
		default:
			t.Errorf("method = %s", r.Method)
		}
	}))
	defer server.Close()

	configuration := env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	})
	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "delete-preflight", "--workspace", "ws-1", "--id", "task-1", "--body-file", optionsFile}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"confirmation_id":"confirm-1"`) {
		t.Fatalf("preflight exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if previewBody != `{"cascade":true,"workspace_cleanup":"retain"}` {
		t.Fatalf("preflight body = %s", previewBody)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"tasks", "delete", "--workspace", "ws-1", "--id", "task-1", "--confirmation", "confirm-1", "--cascade", "--workspace-cleanup", "retain"}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"deleted_task_ids":["task-1"]`) {
		t.Fatalf("delete exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIManagementSessionReceiptAfterUncertainMessage(t *testing.T) {
	var messageBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions/session-1/messages":
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read message body: %v", err)
			}
			messageBody = string(body)
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"connection ended after admission"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions/session-1/messages/00000000-0000-0000-0000-000000000001":
			if r.URL.Query().Get("session_incarnation_id") != "incarnation-1" {
				t.Errorf("query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"client_message_id":"00000000-0000-0000-0000-000000000001","session_id":"session-1","status":"admitted","task_id":"task-1"}`))
		default:
			t.Errorf("request = %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	bodyFile := filepath.Join(t.TempDir(), "message.json")
	body := `{"client_message_id":"00000000-0000-0000-0000-000000000001","content":"continue","session_incarnation_id":"incarnation-1"}`
	if err := os.WriteFile(bodyFile, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	configuration := env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	})
	var stdout, stderr bytes.Buffer
	code := Run([]string{"sessions", "message", "--workspace", "ws-1", "--task", "task-1", "--session", "session-1", "--body-file", bodyFile}, &stdout, &stderr, configuration)
	if code != 1 || stdout.Len() != 0 {
		t.Fatalf("message exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if messageBody != body {
		t.Fatalf("message body = %s", messageBody)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"sessions", "receipt", "--workspace", "ws-1", "--task", "task-1", "--session", "session-1", "--client-message-id", "00000000-0000-0000-0000-000000000001", "--session-incarnation-id", "incarnation-1"}, &stdout, &stderr, configuration)
	if code != 0 || !strings.Contains(stdout.String(), `"status":"admitted"`) {
		t.Fatalf("receipt exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIManagementRejectsInvalidJSONFile(t *testing.T) {
	bodyFile := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(bodyFile, []byte(`{"title":`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "update", "--workspace", "ws-1", "--id", "task-1", "--body-file", bodyFile}, &stdout, &stderr, env(nil))
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "valid JSON") {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
}

func TestRemoteCLIManagementDeleteDeniedWithoutOptIn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/external/workspaces/ws-1/tasks/task-1" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"delete requires an explicit opt-in"}`))
	}))
	defer server.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"tasks", "delete", "--workspace", "ws-1", "--id", "task-1", "--confirmation", "confirm-1"}, &stdout, &stderr, env(map[string]string{
		"KANDEV_REMOTE_URL":  server.URL,
		"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
	}))
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "explicit opt-in") {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), "kandev_agent_secret") {
		t.Fatalf("stderr leaked the bearer token: %s", stderr.String())
	}
}

func TestRemoteCLIManagementHelpListsAvailableFamilies(t *testing.T) {
	help := Help()
	for _, command := range []string{
		"remote capabilities",
		"remote tasks delete-preflight",
		"remote profiles",
		"remote sessions",
		"remote questions",
		"remote openapi",
	} {
		if !strings.Contains(help, command) {
			t.Errorf("remote help does not contain %q", command)
		}
	}
}

func TestRemoteCLIManagementOperationFamiliesUseGeneratedRoutes(t *testing.T) {
	cases := []struct {
		name          string
		args          []string
		method        string
		path          string
		query         map[string]string
		body          string
		bodyFragments []string
	}{
		{
			name:   "task update",
			args:   []string{"tasks", "update", "--workspace", "ws-1", "--id", "task-1"},
			method: http.MethodPatch, path: "/api/v1/external/workspaces/ws-1/tasks/task-1",
			body: `{"title":"Updated"}`, bodyFragments: []string{`"title":"Updated"`},
		},
		{
			name:   "task move",
			args:   []string{"tasks", "move", "--workspace", "ws-1", "--id", "task-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/move",
			body:          `{"workflow_id":"wf-1","workflow_step_id":"step-1"}`,
			bodyFragments: []string{`"workflow_id":"wf-1"`, `"workflow_step_id":"step-1"`},
		},
		{
			name:   "task transfer",
			args:   []string{"tasks", "transfer", "--workspace", "ws-1", "--id", "task-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/transfer",
			body:          `{"destination_workspace_id":"ws-2","destination_workflow_id":"wf-2","destination_workflow_step_id":"step-2","expected_source_workspace_id":"ws-1","expected_source_workflow_id":"wf-1","expected_source_workflow_step_id":"step-1","expected_task_updated_at":"2026-12-06T00:00:00Z","idempotency_key":"move-1"}`,
			bodyFragments: []string{`"destination_workspace_id":"ws-2"`, `"idempotency_key":"move-1"`},
		},
		{
			name:   "task archive",
			args:   []string{"tasks", "archive", "--workspace", "ws-1", "--id", "task-1", "--cascade"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/archive",
			query: map[string]string{"cascade": "true"},
		},
		{
			name:   "task restore",
			args:   []string{"tasks", "unarchive", "--workspace", "ws-1", "--id", "task-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/unarchive",
		},
		{
			name:   "sessions list",
			args:   []string{"sessions", "list", "--workspace", "ws-1", "--task", "task-1"},
			method: http.MethodGet, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions",
		},
		{
			name:   "sessions start",
			args:   []string{"sessions", "start", "--workspace", "ws-1", "--task", "task-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions",
			bodyFragments: []string{"{}"},
		},
		{
			name:   "sessions resume",
			args:   []string{"sessions", "resume", "--workspace", "ws-1", "--task", "task-1", "--session", "session-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions/session-1/resume",
			body:          `{"session_incarnation_id":"incarnation-1"}`,
			bodyFragments: []string{`"session_incarnation_id":"incarnation-1"`},
		},
		{
			name:   "sessions stop",
			args:   []string{"sessions", "stop", "--workspace", "ws-1", "--task", "task-1", "--session", "session-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/tasks/task-1/sessions/session-1/stop",
			body:          `{"expected_turn_id":"turn-1","session_incarnation_id":"incarnation-1"}`,
			bodyFragments: []string{`"expected_turn_id":"turn-1"`, `"session_incarnation_id":"incarnation-1"`},
		},
		{
			name:   "question list",
			args:   []string{"questions", "list", "--workspace", "ws-1", "--limit", "20", "--cursor", "next"},
			method: http.MethodGet, path: "/api/v1/external/questions",
			query: map[string]string{"workspace_id": "ws-1", "limit": "20", "cursor": "next"},
		},
		{
			name:   "question respond",
			args:   []string{"questions", "respond", "--workspace", "ws-1", "--id", "pending-1"},
			method: http.MethodPost, path: "/api/v1/external/workspaces/ws-1/questions/pending-1/respond",
			body:          `{"rejected":true,"reject_reason":"not needed"}`,
			bodyFragments: []string{`"rejected":true`, `"reject_reason":"not needed"`},
		},
	}
	for index := range cases {
		if cases[index].body == "" {
			continue
		}
		bodyFile := filepath.Join(t.TempDir(), cases[index].name+".json")
		if err := os.WriteFile(bodyFile, []byte(cases[index].body), 0o600); err != nil {
			t.Fatal(err)
		}
		cases[index].args = append(cases[index].args, "--body-file", bodyFile)
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != testCase.method || r.URL.Path != testCase.path {
					t.Errorf("request = %s %s", r.Method, r.URL.String())
				}
				for key, value := range testCase.query {
					if r.URL.Query().Get(key) != value {
						t.Errorf("query %s = %q, want %q", key, r.URL.Query().Get(key), value)
					}
				}
				if testCase.body != "" || testCase.name == "sessions start" {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("read body: %v", err)
					}
					for _, fragment := range testCase.bodyFragments {
						if !bytes.Contains(body, []byte(fragment)) {
							t.Errorf("body %s does not contain %s", body, fragment)
						}
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer server.Close()

			var stdout, stderr bytes.Buffer
			code := Run(testCase.args, &stdout, &stderr, env(map[string]string{
				"KANDEV_REMOTE_URL":  server.URL,
				"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
			}))
			if code != 0 || !strings.Contains(stdout.String(), `"ok":true`) {
				t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestRemoteCLIManagementWorkspaceWorkflowCommands(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		method string
		path   string
		body   string
	}{
		{"workspace create", []string{"workspaces", "create"}, http.MethodPost, "/api/v1/external/workspaces", `{"name":"Target"}`},
		{"workspace get", []string{"workspaces", "get", "--id", "ws-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1", ""},
		{"workspace update", []string{"workspaces", "update", "--id", "ws-1"}, http.MethodPatch, "/api/v1/external/workspaces/ws-1", `{"name":"Changed"}`},
		{"workspace delete", []string{"workspaces", "delete", "--id", "ws-1"}, http.MethodDelete, "/api/v1/external/workspaces/ws-1", `{"confirm_name":"Target"}`},
		{"workflow list", []string{"workflows", "list", "--workspace", "ws-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1/workflows", ""},
		{"workflow create", []string{"workflows", "create", "--workspace", "ws-1"}, http.MethodPost, "/api/v1/external/workspaces/ws-1/workflows", `{"name":"Build"}`},
		{"workflow get", []string{"workflows", "get", "--workspace", "ws-1", "--id", "wf-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1/workflows/wf-1", ""},
		{"workflow update", []string{"workflows", "update", "--workspace", "ws-1", "--id", "wf-1"}, http.MethodPatch, "/api/v1/external/workspaces/ws-1/workflows/wf-1", `{"name":"Changed"}`},
		{"workflow delete", []string{"workflows", "delete", "--workspace", "ws-1", "--id", "wf-1"}, http.MethodDelete, "/api/v1/external/workspaces/ws-1/workflows/wf-1", ""},
		{"workflow steps list", []string{"workflows", "steps", "list", "--workspace", "ws-1", "--workflow", "wf-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps", ""},
		{"workflow steps create", []string{"workflows", "steps", "create", "--workspace", "ws-1", "--workflow", "wf-1"}, http.MethodPost, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps", `{"name":"Build","color":"#fff"}`},
		{"workflow steps reorder", []string{"workflows", "steps", "reorder", "--workspace", "ws-1", "--workflow", "wf-1"}, http.MethodPut, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps/reorder", `{"step_ids":["step-1","step-2"]}`},
		{"workflow step get", []string{"workflows", "steps", "get", "--workspace", "ws-1", "--workflow", "wf-1", "--id", "step-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps/step-1", ""},
		{"workflow step update", []string{"workflows", "steps", "update", "--workspace", "ws-1", "--workflow", "wf-1", "--id", "step-1"}, http.MethodPatch, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps/step-1", `{"name":"Build"}`},
		{"workflow step clear session target", []string{"workflows", "steps", "update", "--workspace", "ws-1", "--workflow", "wf-1", "--id", "step-1"}, http.MethodPatch, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps/step-1", "{\n  \"session_target\": null\n}\n"},
		{"workflow step delete", []string{"workflows", "steps", "delete", "--workspace", "ws-1", "--workflow", "wf-1", "--id", "step-1"}, http.MethodDelete, "/api/v1/external/workspaces/ws-1/workflows/wf-1/steps/step-1", ""},
		{"global agents list", []string{"agents", "list"}, http.MethodGet, "/api/v1/external/agents", ""},
		{"global profile list", []string{"profiles", "list", "--agent", "claude"}, http.MethodGet, "/api/v1/external/agents/claude/profiles", ""},
		{"global profile create", []string{"profiles", "create", "--agent", "claude"}, http.MethodPost, "/api/v1/external/agents/claude/profiles", `{"name":"Fast","model":"sonnet"}`},
		{"global profile update", []string{"profiles", "update", "--agent", "claude", "--id", "profile-1"}, http.MethodPatch, "/api/v1/external/agents/claude/profiles/profile-1", `{"enabled":false}`},
		{"global profile delete", []string{"profiles", "delete", "--agent", "claude", "--id", "profile-1"}, http.MethodDelete, "/api/v1/external/agents/claude/profiles/profile-1", ""},
		{"Office profile list", []string{"profiles", "office", "list", "--workspace", "ws-1"}, http.MethodGet, "/api/v1/external/workspaces/ws-1/agents", ""},
		{"Office profile create", []string{"profiles", "office", "create", "--workspace", "ws-1"}, http.MethodPost, "/api/v1/external/workspaces/ws-1/agents", `{"name":"Release manager","role":"ceo","icon":"spark","agent_profile_id":"base-1"}`},
		{"Office profile update", []string{"profiles", "office", "update", "--workspace", "ws-1", "--agent", "office-1", "--id", "profile-1"}, http.MethodPatch, "/api/v1/external/workspaces/ws-1/agents/office-1/profiles/profile-1", `{"name":"Changed"}`},
		{"Office profile delete", []string{"profiles", "office", "delete", "--workspace", "ws-1", "--agent", "office-1", "--id", "profile-1"}, http.MethodDelete, "/api/v1/external/workspaces/ws-1/agents/office-1/profiles/profile-1", ""},
	}
	for index := range cases {
		if cases[index].body == "" {
			continue
		}
		bodyFile := filepath.Join(t.TempDir(), cases[index].name+".json")
		if err := os.WriteFile(bodyFile, []byte(cases[index].body), 0o600); err != nil {
			t.Fatal(err)
		}
		cases[index].args = append(cases[index].args, "--body-file", bodyFile)
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != testCase.method || r.URL.Path != testCase.path {
					t.Errorf("request = %s %s", r.Method, r.URL.String())
				}
				if testCase.body != "" {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Errorf("read body: %v", err)
					}
					if string(body) != testCase.body {
						t.Errorf("request body = %q, want original JSON %q", body, testCase.body)
					}
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer server.Close()

			var stdout, stderr bytes.Buffer
			code := Run(testCase.args, &stdout, &stderr, env(map[string]string{
				"KANDEV_REMOTE_URL":  server.URL,
				"KANDEV_AGENT_TOKEN": "kandev_agent_secret",
			}))
			if code != 0 || !strings.Contains(stdout.String(), `"ok":true`) {
				t.Fatalf("exit = %d, stdout = %s, stderr = %s", code, stdout.String(), stderr.String())
			}
		})
	}
}
