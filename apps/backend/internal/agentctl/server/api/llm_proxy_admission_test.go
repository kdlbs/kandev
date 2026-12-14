package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/process"
	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func newLLMProxyTestServer(t *testing.T, token string) (*Server, *llmproxy.Server, *httptest.Server) {
	t.Helper()
	log := logger.Default()
	cfg := &config.InstanceConfig{
		Port: 0, WorkDir: t.TempDir(), AuthToken: token,
		LLMProxy: &llmproxytypes.Intent{
			Mode:        llmproxytypes.ModeA1Static,
			Owner:       llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2},
			Routes:      []llmproxytypes.Route{{ID: "/openai", Provider: llmproxytypes.ProviderOpenAI}},
			Credentials: []llmproxytypes.CredentialRef{{RouteID: "/openai", SecretID: "secret-1"}},
		},
	}
	procMgr := process.NewManager(cfg, log)
	srv := NewServer(cfg, procMgr, nil, nil, log)
	proxy := llmproxy.New(llmproxy.Config{Logger: log})
	srv.SetLLMProxy(proxy)
	httpServer := httptest.NewServer(srv.Router())
	t.Cleanup(func() {
		httpServer.Close()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	return srv, proxy, httpServer
}

func llmProxyOwnerHeaders(owner llmproxytypes.Owner, generation uint64) http.Header {
	header := http.Header{}
	header.Set(llmproxytypes.HeaderSessionID, owner.SessionID)
	header.Set(llmproxytypes.HeaderExecutionID, owner.ExecutionID)
	header.Set(llmproxytypes.HeaderHarnessGeneration, strconv.FormatUint(owner.HarnessGeneration, 10))
	if generation > 0 {
		header.Set(llmproxytypes.HeaderCredentialGeneration, strconv.FormatUint(generation, 10))
	}
	return header
}

func TestLLMProxyControlAdmission(t *testing.T) {
	owner := llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2}
	binding := llmproxytypes.Binding{
		Mode:       llmproxytypes.ModeA1Static,
		Owner:      owner,
		Generation: 1,
		Routes: []llmproxytypes.Route{{
			ID:          "/openai",
			Provider:    llmproxytypes.ProviderOpenAI,
			AuthKind:    llmproxytypes.AuthBearer,
			UpstreamURL: "https://api.openai.com",
		}},
		Credentials: []llmproxytypes.RouteCredential{{
			Route: llmproxytypes.Route{
				ID:          "/openai",
				Provider:    llmproxytypes.ProviderOpenAI,
				AuthKind:    llmproxytypes.AuthBearer,
				UpstreamURL: "https://api.openai.com",
			},
			Credential: llmproxytypes.Credential{Value: "secret"},
		}},
	}
	installBody, _ := json.Marshal(llmproxytypes.InstallRequest{Binding: binding})

	for _, tc := range []struct {
		name    string
		token   string
		headers http.Header
		want    int
	}{
		{name: "missing auth", token: "control", headers: http.Header{}, want: http.StatusUnauthorized},
		{name: "wrong auth", token: "control", headers: http.Header{"Authorization": []string{"Bearer wrong"}}, want: http.StatusUnauthorized},
		{name: "tokenless helper", token: "", headers: http.Header{}, want: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, server := newLLMProxyTestServer(t, tc.token)
			req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/llm-proxy/binding", bytes.NewReader(installBody))
			for key, values := range tc.headers {
				for _, value := range values {
					req.Header.Add(key, value)
				}
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}

	_, _, server := newLLMProxyTestServer(t, "control")

	identityReq, _ := http.NewRequest(http.MethodGet, server.URL+"/identity", nil)
	identityReq.Header.Set("Authorization", "Bearer control")
	identityResp, err := http.DefaultClient.Do(identityReq)
	if err != nil {
		t.Fatal(err)
	}
	var identity struct {
		Capabilities []string `json:"capabilities"`
	}
	_ = json.NewDecoder(identityResp.Body).Decode(&identity)
	_ = identityResp.Body.Close()
	if !contains(identity.Capabilities, llmproxytypes.Capability) {
		t.Fatalf("capabilities = %v", identity.Capabilities)
	}

	installReq, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/llm-proxy/binding", bytes.NewReader(installBody))
	installReq.Header.Set("Authorization", "Bearer control")
	installReq.Header.Set("Content-Type", "application/json")
	for key, values := range llmProxyOwnerHeaders(owner, 1) {
		for _, value := range values {
			installReq.Header.Add(key, value)
		}
	}
	installResp, err := http.DefaultClient.Do(installReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = installResp.Body.Close()
	if installResp.StatusCode != http.StatusOK {
		t.Fatalf("install status = %d", installResp.StatusCode)
	}

	probeReq, _ := http.NewRequest(http.MethodGet, server.URL+"/api/v1/llm-proxy/binding", nil)
	probeReq.Header.Set("Authorization", "Bearer control")
	for key, values := range llmProxyOwnerHeaders(owner, 1) {
		for _, value := range values {
			probeReq.Header.Add(key, value)
		}
	}
	probeResp, err := http.DefaultClient.Do(probeReq)
	if err != nil {
		t.Fatal(err)
	}
	var status llmproxytypes.BindingStatus
	_ = json.NewDecoder(probeResp.Body).Decode(&status)
	_ = probeResp.Body.Close()
	if !status.Installed || status.Generation != 1 || status.Owner != owner {
		t.Fatalf("probe status = %+v", status)
	}

	wrongOwner := owner
	wrongOwner.ExecutionID = "other"
	wrongProbe, _ := http.NewRequest(http.MethodGet, server.URL+"/api/v1/llm-proxy/binding", nil)
	wrongProbe.Header.Set("Authorization", "Bearer control")
	for key, values := range llmProxyOwnerHeaders(wrongOwner, 0) {
		for _, value := range values {
			wrongProbe.Header.Add(key, value)
		}
	}
	wrongResp, err := http.DefaultClient.Do(wrongProbe)
	if err != nil {
		t.Fatal(err)
	}
	_ = wrongResp.Body.Close()
	if wrongResp.StatusCode != http.StatusForbidden {
		t.Fatalf("wrong owner probe status = %d, want 403", wrongResp.StatusCode)
	}

	revokeBody, _ := json.Marshal(llmproxytypes.RevokeRequest{Owner: owner, Generation: 2})
	revokeReq, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/llm-proxy/revoke", bytes.NewReader(revokeBody))
	revokeReq.Header.Set("Authorization", "Bearer control")
	revokeReq.Header.Set("Content-Type", "application/json")
	revokeResp, err := http.DefaultClient.Do(revokeReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = revokeResp.Body.Close()
	if revokeResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke status = %d", revokeResp.StatusCode)
	}

	// The installed binding is gone, so expected_generation 0 matches. Only
	// the revocation floor rejects a stale generation 1 reinstall.
	staleBody, _ := json.Marshal(llmproxytypes.InstallRequest{ExpectedGeneration: 0, Binding: func() llmproxytypes.Binding {
		stale := binding
		stale.Generation = 1
		return stale
	}()})
	staleReq, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/llm-proxy/binding", bytes.NewReader(staleBody))
	staleReq.Header.Set("Authorization", "Bearer control")
	staleReq.Header.Set("Content-Type", "application/json")
	for key, values := range llmProxyOwnerHeaders(owner, 1) {
		for _, value := range values {
			staleReq.Header.Add(key, value)
		}
	}
	staleResp, err := http.DefaultClient.Do(staleReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = staleResp.Body.Close()
	if staleResp.StatusCode != http.StatusConflict {
		t.Fatalf("stale install status = %d, want 409", staleResp.StatusCode)
	}
	if probe := proxyProbe(t, server.URL, owner); probe.Installed {
		t.Fatalf("revoked binding still installed: %+v", probe)
	}
}

func proxyProbe(t *testing.T, baseURL string, owner llmproxytypes.Owner) llmproxytypes.BindingStatus {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, baseURL+"/api/v1/llm-proxy/binding", nil)
	req.Header.Set("Authorization", "Bearer control")
	for key, values := range llmProxyOwnerHeaders(owner, 0) {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var status llmproxytypes.BindingStatus
	_ = json.NewDecoder(resp.Body).Decode(&status)
	return status
}

func TestLLMProxyTunnelAdmission(t *testing.T) {
	owner := llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2}
	binding := llmproxytypes.Binding{
		Mode:       llmproxytypes.ModeA2,
		Owner:      owner,
		Generation: 1,
		Routes: []llmproxytypes.Route{{
			ID:       "/openai",
			Provider: llmproxytypes.ProviderOpenAI,
			AuthKind: llmproxytypes.AuthBearer,
		}},
	}
	body, _ := json.Marshal(llmproxytypes.InstallRequest{Binding: binding})
	_, _, server := newLLMProxyTestServer(t, "control")
	req, _ := http.NewRequest(http.MethodPut, server.URL+"/api/v1/llm-proxy/binding", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer control")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("install status = %d", resp.StatusCode)
	}

	dialer := websocket.Dialer{
		Subprotocols: []string{llmproxytypes.TunnelSubprotocol},
		Proxy:        http.ProxyFromEnvironment,
	}
	header := llmProxyOwnerHeaders(owner, 1)
	header.Set("Authorization", "Bearer control")
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/llm-proxy/tunnel"
	conn, resp, err := dialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("dial tunnel: %v (status %v)", err, respStatus(resp))
	}
	if conn.Subprotocol() != llmproxytypes.TunnelSubprotocol {
		t.Fatalf("subprotocol = %q", conn.Subprotocol())
	}
	_ = conn.Close()
}

func respStatus(resp *http.Response) int {
	if resp == nil {
		return 0
	}
	return resp.StatusCode
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestLLMProxyCreateInstanceAdmission(t *testing.T) {
	owner := llmproxytypes.Owner{SessionID: "session-1", ExecutionID: "exec-1", HarnessGeneration: 2}
	intent := llmproxytypes.Intent{
		Mode:   llmproxytypes.ModeA1Static,
		Owner:  owner,
		Routes: []llmproxytypes.Route{{ID: "/openai", Provider: llmproxytypes.ProviderOpenAI}},
	}
	body, _ := json.Marshal(map[string]any{
		"workspace_path": t.TempDir(),
		"llm_proxy":      intent,
	})

	for _, tc := range []struct {
		name  string
		token string
		want  int
	}{
		{name: "tokenless", token: "", want: http.StatusForbidden},
		{name: "invalid intent", token: "control", want: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			control := NewControlServer(&config.Config{AuthToken: tc.token}, nil, logger.Default())
			server := httptest.NewServer(control.Router())
			defer server.Close()
			req, _ := http.NewRequest(http.MethodPost, server.URL+"/api/v1/instances", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}
