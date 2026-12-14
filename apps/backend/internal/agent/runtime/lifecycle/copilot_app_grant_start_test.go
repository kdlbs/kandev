package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

func TestCopilotAppCredentialStart(t *testing.T) {
	mgr := newTestManager(t)
	profile := copilotGrantProfile(settingsmodels.ProfileEnvVar{
		Key: CopilotAppGrantEnvKey, Value: "cpg_selector",
	})
	mgr.profileResolver = &stubProfileResolver{profile: profile}
	grant := &recordingCopilotGrantResolver{
		token: CopilotAppGrantToken{AccessToken: "ghu_start_sentinel", Revision: 3},
	}
	mgr.copilotAppGrants = grant

	var configuredEnv map[string]string
	var startBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			_, _ = w.Write([]byte(`{"capabilities":["copilot_app_credential_v1","agent-auth-policy-v1"]}`))
		case "/api/v1/agent/configure":
			var req struct {
				Env map[string]string `json:"env"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			configuredEnv = req.Env
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/start":
			_ = json.NewDecoder(r.Body).Decode(&startBody)
			_, _ = w.Write([]byte(`{"success":true,"command":"copilot acp"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	execution := &AgentExecution{
		ID: "execution-copilot", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID:       "ws-1",
		AgentID:           agents.CopilotACPAgentID,
		AgentCommand:      "copilot",
		AgentArgs:         []string{"copilot", "acp"},
		AgentProfileID:    "profile-copilot",
		LaunchActorUserID: "user-1",
		CopilotAppGrantID: "cpg_selector",
		RuntimeName:       agentruntime.RuntimeStandalone,
		WorkspacePath:     t.TempDir(),
		agentctl:          newTestAgentctlClient(t, server.URL, mgr.logger),
		metadata:          map[string]interface{}{},
	}
	execution.setRuntimeEnvironment(map[string]string{"PATH": "/usr/bin"})
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.configureAndStartAgent(context.Background(), execution); err != nil {
		t.Fatalf("configureAndStartAgent: %v", err)
	}
	if startBody["copilot_app_token"] != "ghu_start_sentinel" {
		t.Fatalf("start body = %#v", startBody)
	}
	if configuredEnv["COPILOT_GITHUB_TOKEN"] != "" {
		t.Fatal("configure request carried the managed Copilot token")
	}
	if _, ok := configuredEnv[CopilotAppGrantEnvKey]; ok {
		t.Fatal("configure request carried the grant selector")
	}
	if _, revision, _, _ := execution.copilotGrantBinding(); revision != 3 {
		t.Fatalf("execution revision = %d, want 3", revision)
	}
}

func TestCopilotAppCredentialExecutorModeStartsWithoutToken(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &stubProfileResolver{profile: copilotGrantProfile()}
	grant := &recordingCopilotGrantResolver{}
	mgr.copilotAppGrants = grant
	var startBody map[string]any
	var configuredEnv map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			_, _ = w.Write([]byte(`{"capabilities":["agent-auth-policy-v1"]}`))
		case "/api/v1/agent/configure":
			var req struct {
				Env map[string]string `json:"env"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			configuredEnv = req.Env
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/start":
			_ = json.NewDecoder(r.Body).Decode(&startBody)
			_, _ = w.Write([]byte(`{"success":true,"command":"copilot acp"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	execution := &AgentExecution{
		ID: "execution-copilot-executor", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID: "ws-1", AgentID: agents.CopilotACPAgentID,
		AgentCommand: "copilot", AgentArgs: []string{"copilot", "acp"},
		AgentProfileID: "profile-copilot", LaunchActorUserID: "user-1",
		AgentAuthMode: authmode.Executor, RuntimeName: agentruntime.RuntimeStandalone,
		WorkspacePath: t.TempDir(),
		agentctl:      newTestAgentctlClient(t, server.URL, mgr.logger),
		metadata:      map[string]interface{}{},
	}
	execution.setRuntimeEnvironment(map[string]string{
		"PATH": "/usr/bin", "COPILOT_GITHUB_TOKEN": "legacy-destination-token",
		CopilotAppGrantEnvKey: "cpg_selector",
	})
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.configureAndStartAgent(context.Background(), execution); err != nil {
		t.Fatalf("configureAndStartAgent: %v", err)
	}
	if grant.calls != 0 {
		t.Fatalf("executor mode resolved the grant %d times", grant.calls)
	}
	if startBody["copilot_app_token"] != nil {
		t.Fatalf("executor mode sent a managed token: %#v", startBody)
	}
	if _, ok := configuredEnv[CopilotAppGrantEnvKey]; ok {
		t.Fatal("executor configure request retained the selector")
	}
}

func TestCopilotAppGrantLaunchRejectsSupersededAttempt(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &stubProfileResolver{profile: copilotGrantProfile()}
	resolver := &recordingCopilotGrantResolver{
		token: CopilotAppGrantToken{AccessToken: "ghu_token", Revision: 1},
	}
	mgr.copilotAppGrants = resolver
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			_, _ = w.Write([]byte(`{"capabilities":["copilot_app_credential_v1"]}`))
		case "/api/v1/agent/configure":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/start":
			t.Error("superseded attempt reached start")
			_, _ = w.Write([]byte(`{"success":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	execution := &AgentExecution{
		ID: "execution-copilot-superseded", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID: "ws-1", AgentID: agents.CopilotACPAgentID,
		AgentCommand: "copilot", AgentArgs: []string{"copilot", "acp"},
		AgentProfileID: "profile-copilot", LaunchActorUserID: "user-1",
		CopilotAppGrantID: "cpg_selector", RuntimeName: agentruntime.RuntimeStandalone,
		WorkspacePath: t.TempDir(),
		agentctl:      newTestAgentctlClient(t, server.URL, mgr.logger),
		metadata:      map[string]interface{}{},
	}
	execution.startupAttemptGeneration = 1
	execution.setRuntimeEnvironment(map[string]string{"PATH": "/usr/bin"})
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	resolver.during = func() {
		// A successor attempt supersedes the launch while the grant resolves.
		execution.startupAttemptGeneration = 2
	}
	if _, err := mgr.configureAndStartAgent(context.Background(), execution); err == nil {
		t.Fatal("superseded grant launch was accepted")
	}
}

func TestCopilotAppGrantBackgroundLaunchWithoutActorFailsClosed(t *testing.T) {
	mgr := newTestManager(t)
	mgr.profileResolver = &stubProfileResolver{profile: copilotGrantProfile()}
	resolver := &recordingCopilotGrantResolver{
		token: CopilotAppGrantToken{AccessToken: "ghu_token", Revision: 1},
	}
	mgr.copilotAppGrants = resolver
	started := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/identity":
			_, _ = w.Write([]byte(`{"capabilities":["copilot_app_credential_v1"]}`))
		case "/api/v1/agent/configure":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "/api/v1/start":
			started = true
			_, _ = w.Write([]byte(`{"success":true}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	execution := &AgentExecution{
		ID: "execution-copilot-background", TaskID: "task-1", SessionID: "session-1",
		WorkspaceID: "ws-1", AgentID: agents.CopilotACPAgentID,
		AgentCommand: "copilot", AgentArgs: []string{"copilot", "acp"},
		AgentProfileID: "profile-copilot", CopilotAppGrantID: "cpg_selector",
		RuntimeName:   agentruntime.RuntimeStandalone,
		WorkspacePath: t.TempDir(),
		agentctl:      newTestAgentctlClient(t, server.URL, mgr.logger),
		metadata:      map[string]interface{}{},
	}
	execution.setRuntimeEnvironment(map[string]string{"PATH": "/usr/bin"})
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.configureAndStartAgent(context.Background(), execution); err == nil {
		t.Fatal("background launch without an actor resolved a grant")
	}
	if resolver.calls != 0 || started {
		t.Fatalf("resolver calls=%d started=%v", resolver.calls, started)
	}
}
