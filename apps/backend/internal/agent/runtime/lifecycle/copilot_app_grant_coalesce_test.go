package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/credentialrefresh"
)

// coalescingCopilotGrantResolver stands in for the production GitHub resolver:
// it shares one coordinator across sandboxes and performs exactly one upstream
// exchange for concurrent callers holding the same grant.
type coalescingCopilotGrantResolver struct {
	coordinator *credentialrefresh.Coordinator
	entered     chan struct{}
	release     chan struct{}
	exchanges   atomic.Int32
}

func (r *coalescingCopilotGrantResolver) ResolveCopilotAppGrant(
	ctx context.Context,
	req CopilotAppGrantRequest,
) (CopilotAppGrantToken, error) {
	r.entered <- struct{}{}
	value, err := r.coordinator.Do(ctx, "copilot:"+req.GrantID, func(context.Context) (any, error) {
		r.exchanges.Add(1)
		<-r.release
		return CopilotAppGrantToken{AccessToken: "ghu_coalesced", Revision: 2}, nil
	})
	if err != nil {
		return CopilotAppGrantToken{}, err
	}
	token, _ := value.(CopilotAppGrantToken)
	return token, nil
}

func (r *coalescingCopilotGrantResolver) RejectCopilotAppGrant(
	context.Context,
	CopilotAppGrantRequest,
) error {
	return nil
}

func TestCopilotAppCredentialCoalescesAcrossSandboxes(t *testing.T) {
	resolver := &coalescingCopilotGrantResolver{
		coordinator: credentialrefresh.New(nil),
		entered:     make(chan struct{}, 2),
		release:     make(chan struct{}),
	}
	type sandbox struct {
		manager   *Manager
		execution *AgentExecution
		started   chan map[string]any
	}
	newSandbox := func(id, workspaceID, sessionID string) sandbox {
		manager := newTestManager(t)
		manager.profileResolver = &stubProfileResolver{profile: copilotGrantProfile(settingsmodels.ProfileEnvVar{
			Key: CopilotAppGrantEnvKey, Value: "cpg_shared",
		})}
		manager.copilotAppGrants = resolver
		started := make(chan map[string]any, 1)
		var mu sync.Mutex
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/identity":
				_, _ = w.Write([]byte(`{"capabilities":["copilot_app_credential_v1"]}`))
			case "/api/v1/agent/configure":
				_, _ = w.Write([]byte(`{"success":true}`))
			case "/api/v1/start":
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				mu.Lock()
				select {
				case started <- body:
				default:
				}
				mu.Unlock()
				_, _ = w.Write([]byte(`{"success":true,"command":"copilot acp"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(server.Close)
		execution := &AgentExecution{
			ID: id, TaskID: "task-" + id, SessionID: sessionID, WorkspaceID: workspaceID,
			AgentID: agents.CopilotACPAgentID, AgentCommand: "copilot",
			AgentArgs: []string{"copilot", "acp"}, AgentProfileID: "profile-copilot",
			LaunchActorUserID: "user-1", CopilotAppGrantID: "cpg_shared",
			RuntimeName: agentruntime.RuntimeStandalone, WorkspacePath: t.TempDir(),
			agentctl: newTestAgentctlClient(t, server.URL, manager.logger),
			metadata: map[string]interface{}{},
		}
		execution.setRuntimeEnvironment(map[string]string{"PATH": "/usr/bin"})
		if err := manager.executionStore.Add(execution); err != nil {
			t.Fatal(err)
		}
		return sandbox{manager: manager, execution: execution, started: started}
	}
	first := newSandbox("execution-sandbox-1", "ws-1", "session-1")
	second := newSandbox("execution-sandbox-2", "ws-2", "session-2")

	errs := make(chan error, 2)
	launch := func(box sandbox) {
		_, err := box.manager.configureAndStartAgent(context.Background(), box.execution)
		errs <- err
	}
	go launch(first)
	<-resolver.entered
	go launch(second)
	<-resolver.entered
	close(resolver.release)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("sandbox launch: %v", err)
		}
	}
	for _, box := range []sandbox{first, second} {
		select {
		case body := <-box.started:
			if body["copilot_app_token"] != "ghu_coalesced" {
				t.Fatalf("sandbox %s start token = %#v", box.execution.ID, body["copilot_app_token"])
			}
		default:
			t.Fatalf("sandbox %s did not start", box.execution.ID)
		}
	}
	if got := resolver.exchanges.Load(); got != 1 {
		t.Fatalf("upstream exchanges = %d, want exactly one", got)
	}
}
