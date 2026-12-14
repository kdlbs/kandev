//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	llmproxyserver "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	llmproxytypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	commonopencode "github.com/kdlbs/kandev/apps/backend/internal/common/opencode"
	"github.com/kdlbs/kandev/apps/backend/pkg/agent"
)

const (
	proxyQualifyOptInEnv = "KANDEV_PROXY_QUALIFY"
	qualifyEvidenceEnv   = "KANDEV_QUALIFY_EVIDENCE"
	qualifyRootEnv       = "KANDEV_QUALIFY_ROOT"
	qualifyCodexACPCmd   = "KANDEV_QUALIFY_CODEX_ACP_COMMAND"
	qualifyAppServerCmd  = "KANDEV_QUALIFY_CODEX_APP_SERVER_COMMAND"
	qualifyClaudeCmd     = "KANDEV_QUALIFY_CLAUDE_ACP_COMMAND"
	qualifyOpenCodeV1Cmd = "KANDEV_QUALIFY_OPENCODE_V1_COMMAND"
	qualifyOpenCodeV2Cmd = "KANDEV_QUALIFY_OPENCODE_V2_COMMAND"
	qualifyOMPCmd        = "KANDEV_QUALIFY_OMP_COMMAND"

	qualifyCaseVersionEnv = "KANDEV_QUALIFY_CASE_VERSION"
	qualifyTurnTimeout    = 4 * time.Minute
)

func qualificationHTTPClient() *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
}

// TestLLMProxyQualificationHarness proves the fixture, trusted binding, nonce
// lifecycle, route containment, and scanner without any vendor runtime.
func TestLLMProxyQualificationHarness(t *testing.T) {
	harnessEvidence := proxyQualificationEvidence{
		RunID: os.Getenv("KANDEV_QUALIFY_RUN_ID"), Case: "harness", Route: "controls",
		Outcome: "passed", Checks: map[string]bool{},
		StartedAt: time.Now().UTC(),
	}
	defer func() {
		harnessEvidence.CompletedAt = time.Now().UTC()
		if t.Failed() {
			harnessEvidence.Outcome = "failed"
		}
		writeQualificationEvidence(
			qualificationEvidencePath(os.Getenv(qualifyEvidenceEnv), "harness", "controls"),
			harnessEvidence,
		)
	}()
	fixture := newQualificationFixture(t)
	fixture.disableTerminalGates()
	keyOne := qualificationUpstreamKey(t, 1)
	proxy, _ := installQualificationProxy(t, fixture, 1, "/openai", keyOne, qualificationOwner(), 1)
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatalf("start qualification proxy: %v", err)
	}
	nonce := env[llmproxyserver.EnvToken]

	request := func(endpoint, path, nonceValue string) (int, string) {
		req, err := http.NewRequest(http.MethodPost, endpoint+path, strings.NewReader(`{"model":"gpt-4o-mini","stream":true,"input":[]}`))
		if err != nil {
			t.Fatalf("build proxy request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+nonceValue)
		resp, err := qualificationHTTPClient().Do(req)
		if err != nil {
			t.Fatalf("call proxy: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}

	status, body := request(proxy.Endpoint(), "/openai/responses", nonce)
	if status != http.StatusOK {
		t.Fatalf("trusted proxy request status = %d, body = %q", status, body)
	}
	if !strings.Contains(body, qualificationTurnOneMarker) {
		t.Fatalf("streamed proxy response omitted the fixture text: %q", body)
	}
	requests := fixture.generationRequests(1)
	if len(requests) != 1 || requests[0].Path != "/v1/responses" {
		t.Fatalf("fixture request count = %d, want exactly one /v1/responses request", len(requests))
	}
	if requests[0].AuthHeader != "Bearer "+keyOne {
		t.Fatal("fixture did not receive the exact upstream credential")
	}
	if strings.Contains(requests[0].AuthHeader, nonce) || bytes.Contains(requests[0].Body, []byte(nonce)) {
		t.Fatal("Hop 1 nonce reached the upstream fixture")
	}

	status, _ = request(proxy.Endpoint(), "/openai/responses", "stale-qualification-nonce")
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong nonce status = %d, want 401", status)
	}
	status, _ = request(proxy.Endpoint(), "/unknown/route", nonce)
	if status != http.StatusNotFound {
		t.Fatalf("unbound route status = %d, want 404", status)
	}
	if got := len(fixture.generationRequests(1)); got != 1 {
		t.Fatalf("rejected requests reached the fixture: %d", got)
	}

	// Minting a replacement process nonce fences the previous nonce before
	// upstream egress on the same proxy server.
	env2, err := proxy.BeginProcess()
	if err != nil {
		t.Fatalf("start replacement qualification proxy generation: %v", err)
	}
	nonce2 := env2[llmproxyserver.EnvToken]
	before := len(fixture.generationRequests(1))
	status, _ = request(proxy.Endpoint(), "/openai/responses", nonce)
	if status != http.StatusUnauthorized {
		t.Fatalf("superseded nonce status = %d, want 401", status)
	}
	if got := len(fixture.generationRequests(1)); got != before {
		t.Fatal("a superseded nonce reached the upstream fixture")
	}
	status, _ = request(proxy.Endpoint(), "/openai/responses", nonce2)
	if status != http.StatusOK {
		t.Fatalf("replacement nonce status = %d, want 200", status)
	}

	assertQualificationRouteContracts(t)
	harnessEvidence.Checks["route_contracts"] = true

	report, err := newQualificationScanner([]qualificationScanRoot{{Kind: "fixture", Path: t.TempDir()}}, []string{keyOne}).scan("harness")
	if err != nil {
		t.Fatalf("run harness scanner control: %v", err)
	}
	requireCleanQualificationScan(t, report)
	assertQualificationScannerLeakControl(t, nonce)
	harnessEvidence.Checks["scanner_controls"] = true
}

// TestLLMProxyCodexACPQualification runs the managed bridge and its bundled
// Codex against the production typed gateway adapter.
func TestLLMProxyCodexACPQualification(t *testing.T) {
	requireProxyQualificationOptIn(t)
	spec := proxyQualificationCase{
		CaseID:         "codex-acp",
		AgentID:        "codex-acp",
		Protocol:       agent.ProtocolACP,
		Adapter:        llmproxytypes.AdapterCodexACP,
		CommandEnv:     qualifyCodexACPCmd,
		NonceEnvVar:    "",
		StateEnvVar:    "CODEX_HOME",
		StateSubdir:    "codex",
		RuntimePackage: "@agentclientprotocol/codex-acp",
	}
	for _, routeID := range []string{"/openai", "/gateway/qualification"} {
		routeID := routeID
		t.Run(strings.TrimPrefix(routeID, "/"), func(t *testing.T) {
			runLLMProxyQualification(t, spec, routeID)
		})
	}
}

// TestLLMProxyCodexAppServerQualification exercises the native app-server
// runtime through the same OpenAI route shapes.
func TestLLMProxyCodexAppServerQualification(t *testing.T) {
	requireProxyQualificationOptIn(t)
	spec := proxyQualificationCase{
		CaseID:         "codex-app-server",
		AgentID:        "codex-app-server",
		Protocol:       agent.ProtocolCodexAppServer,
		Adapter:        llmproxytypes.AdapterCodexAppServe,
		CommandEnv:     qualifyAppServerCmd,
		NonceEnvVar:    "OPENAI_API_KEY",
		StateEnvVar:    "CODEX_HOME",
		StateSubdir:    "codex",
		RuntimePackage: "@openai/codex",
	}
	for _, routeID := range []string{"/openai", "/gateway/qualification"} {
		routeID := routeID
		t.Run(strings.TrimPrefix(routeID, "/"), func(t *testing.T) {
			runLLMProxyQualification(t, spec, routeID)
		})
	}
}

// TestLLMProxyClaudeQualification runs the published Claude bridge and its
// bundled SDK through the Anthropic route.
func TestLLMProxyClaudeQualification(t *testing.T) {
	requireProxyQualificationOptIn(t)
	runLLMProxyQualification(t, proxyQualificationCase{
		CaseID:         "claude-acp",
		AgentID:        "claude-acp",
		Protocol:       agent.ProtocolACP,
		Adapter:        llmproxytypes.AdapterClaude,
		CommandEnv:     qualifyClaudeCmd,
		NonceEnvVar:    "ANTHROPIC_AUTH_TOKEN",
		StateEnvVar:    "CLAUDE_CONFIG_DIR",
		StateSubdir:    "claude",
		RuntimePackage: "@agentclientprotocol/claude-agent-acp",
	}, "/anthropic")
}

// TestLLMProxyOpenCodeQualification qualifies both runtime families
// independently. One family's result cannot qualify the other.
func TestLLMProxyOpenCodeQualification(t *testing.T) {
	requireProxyQualificationOptIn(t)
	cases := []proxyQualificationCase{
		{
			CaseID: "opencode-v1", AgentID: "opencode-acp", Protocol: agent.ProtocolACP,
			Adapter: llmproxytypes.AdapterOpenCode, CommandEnv: qualifyOpenCodeV1Cmd,
			NonceEnvVar: "KANDEV_LLM_PROXY_NONCE", RuntimePackage: "opencode-ai", RuntimeFamily: "v1",
			OpenCodeRuntime: &commonopencode.Runtime{
				Family: commonopencode.FamilyV1, Source: commonopencode.SourceManaged, Version: "1.19.6",
			},
		},
		{
			CaseID: "opencode-v2", AgentID: "opencode-acp", Protocol: agent.ProtocolACP,
			Adapter: llmproxytypes.AdapterOpenCode, CommandEnv: qualifyOpenCodeV2Cmd,
			NonceEnvVar: "KANDEV_LLM_PROXY_NONCE", RuntimePackage: "@opencode/cli", RuntimeFamily: "v2",
			OpenCodeRuntime: &commonopencode.Runtime{
				Family: commonopencode.FamilyV2, Source: commonopencode.SourceManaged, Version: "2.4.2",
			},
			OpenCodePlugin:      &agentctltypes.OpenCodePluginRuntime{Family: "v2", Source: "managed", Version: "2.4.2"},
			OpenCodePluginOn:    true,
			AgentBackgroundWork: true,
		},
	}
	for _, spec := range cases {
		spec := spec
		t.Run(spec.CaseID, func(t *testing.T) {
			for _, routeID := range []string{"/opencode/openai", "/opencode/anthropic"} {
				routeID := routeID
				t.Run(strings.TrimPrefix(routeID, "/opencode/"), func(t *testing.T) {
					runLLMProxyQualification(t, spec, routeID)
				})
			}
		})
	}
}

// TestLLMProxyOMPQualification attempts the native OMP runtime. A missing
// binary or a failed proof leaves the adapter unqualified.
func TestLLMProxyOMPQualification(t *testing.T) {
	requireProxyQualificationOptIn(t)
	spec := proxyQualificationCase{
		CaseID: "omp-acp", AgentID: "omp-acp", Protocol: agent.ProtocolACP,
		Adapter: llmproxytypes.AdapterOMP, CommandEnv: qualifyOMPCmd,
		NonceEnvVar: "KANDEV_LLM_PROXY_NONCE",
		StateEnvVar: "PI_CODING_AGENT_DIR", StateSubdir: "omp",
	}
	for _, routeID := range []string{"/openai", "/anthropic", "/gateway/qualification"} {
		routeID := routeID
		t.Run(strings.TrimPrefix(routeID, "/"), func(t *testing.T) {
			runLLMProxyQualification(t, spec, routeID)
		})
	}
}

type proxyQualificationCase struct {
	CaseID              string
	AgentID             string
	Protocol            agent.Protocol
	Adapter             llmproxytypes.AdapterID
	CommandEnv          string
	NonceEnvVar         string
	StateEnvVar         string
	StateSubdir         string
	RuntimePackage      string
	RuntimeFamily       string
	OpenCodeRuntime     *commonopencode.Runtime
	OpenCodePlugin      *agentctltypes.OpenCodePluginRuntime
	OpenCodePluginOn    bool
	AgentBackgroundWork bool
}

type proxyQualificationEvidence struct {
	RunID          string          `json:"run_id"`
	Case           string          `json:"case"`
	Route          string          `json:"route"`
	Agent          string          `json:"agent"`
	Adapter        string          `json:"adapter"`
	Outcome        string          `json:"outcome"`
	Failure        string          `json:"failure,omitempty"`
	Command        string          `json:"command"`
	RuntimeVersion string          `json:"runtime_version,omitempty"`
	RuntimePackage string          `json:"runtime_package,omitempty"`
	RuntimeFamily  string          `json:"runtime_family,omitempty"`
	OS             string          `json:"os"`
	Architecture   string          `json:"architecture"`
	SessionID      string          `json:"session_id,omitempty"`
	Generations    int             `json:"generations"`
	Routes         []string        `json:"routes"`
	Checks         map[string]bool `json:"checks"`
	Audits         []string        `json:"audits"`
	UpstreamPaths  []string        `json:"upstream_paths"`
	StartedAt      time.Time       `json:"started_at"`
	CompletedAt    time.Time       `json:"completed_at"`
}

func requireProxyQualificationOptIn(t *testing.T) {
	t.Helper()
	if os.Getenv(proxyQualifyOptInEnv) != "1" {
		t.Skipf("set %s=1 and stage the real CLI runtime to run the proxy qualification matrix", proxyQualifyOptInEnv)
	}
}

func qualificationUpstreamKey(t *testing.T, generation int) string {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("generate synthetic upstream key: %v", err)
	}
	return fmt.Sprintf("sk-qualification-%d-%s", generation, base64.RawURLEncoding.EncodeToString(key))
}

func qualificationOwner() llmproxytypes.Owner {
	return llmproxytypes.Owner{
		SessionID: "qualification-session", ExecutionID: "qualification-execution", HarnessGeneration: 1,
	}
}

// qualificationRouteContract mirrors the server-owned route metadata. Only
// the TLS host is substituted for the fixture; provider, auth kind, version
// prefix, and a gateway base path stay exactly as production renders them.
type qualificationRouteContract struct {
	ID            string
	Provider      llmproxytypes.Provider
	AuthKind      llmproxytypes.AuthKind
	VersionPrefix string
	BasePath      string
}

func qualificationRouteSpec(routeID string) (qualificationRouteContract, bool) {
	switch {
	case routeID == "/openai":
		return qualificationRouteContract{
			ID: routeID, Provider: llmproxytypes.ProviderOpenAI,
			AuthKind: llmproxytypes.AuthBearer, VersionPrefix: "/v1",
		}, true
	case strings.HasPrefix(routeID, "/gateway/"):
		// Production gateway registration maps operator config only; it does
		// not set a version prefix, so the agent's versioned path is forwarded
		// unchanged below the configured upstream path.
		return qualificationRouteContract{
			ID: routeID, Provider: llmproxytypes.ProviderGateway,
			AuthKind: llmproxytypes.AuthBearer,
			BasePath: "/qualification-gateway",
		}, true
	case routeID == "/anthropic":
		return qualificationRouteContract{
			ID: routeID, Provider: llmproxytypes.ProviderAnthropic,
			AuthKind: llmproxytypes.AuthXAPIKey,
		}, true
	case routeID == "/opencode/openai":
		return qualificationRouteContract{
			ID: routeID, Provider: llmproxytypes.ProviderOpenAI,
			AuthKind: llmproxytypes.AuthBearer, VersionPrefix: "/v1",
		}, true
	case routeID == "/opencode/anthropic":
		return qualificationRouteContract{
			ID: routeID, Provider: llmproxytypes.ProviderAnthropic,
			AuthKind: llmproxytypes.AuthXAPIKey, VersionPrefix: "/v1",
		}, true
	default:
		return qualificationRouteContract{Provider: llmproxytypes.ProviderUnknown}, false
	}
}

func installQualificationProxy(
	t *testing.T,
	fixture *qualificationFixture,
	generation int,
	routeID, upstreamKey string,
	owner llmproxytypes.Owner,
	bindingGeneration uint64,
) (*llmproxyserver.Server, llmproxytypes.Owner) {
	t.Helper()
	contract, ok := qualificationRouteSpec(routeID)
	if !ok {
		t.Fatalf("unsupported qualification route %q", routeID)
	}
	assertQualificationRouteContract(t, contract)
	fixture.startGeneration(generation, upstreamKey, contract.AuthKind)
	roots := x509.NewCertPool()
	roots.AddCert(fixture.server.Certificate())
	proxy := llmproxyserver.New(llmproxyserver.Config{
		Limits:    llmproxyserver.DefaultLimits(),
		TLSConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	})
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = proxy.Close(ctx)
	})
	route := llmproxytypes.Route{
		ID:                      contract.ID,
		Provider:                contract.Provider,
		AuthKind:                contract.AuthKind,
		UpstreamURL:             fixture.server.URL + contract.BasePath,
		VersionPrefix:           contract.VersionPrefix,
		AllowPrivateDestination: true,
		PinnedAddresses:         []string{"127.0.0.1"},
	}
	binding := llmproxytypes.Binding{
		Mode:       llmproxytypes.ModeA1Static,
		Owner:      owner,
		Generation: bindingGeneration,
		Routes:     []llmproxytypes.Route{route},
		Credentials: []llmproxytypes.RouteCredential{{
			Route:      route,
			Credential: llmproxytypes.Credential{Value: upstreamKey},
		}},
	}
	if _, err := proxy.Install(llmproxytypes.InstallRequest{ExpectedGeneration: 0, Binding: binding}); err != nil {
		t.Fatalf("install qualification binding generation %d: %v", generation, err)
	}
	return proxy, owner
}

func assertQualificationRouteContract(t *testing.T, contract qualificationRouteContract) {
	t.Helper()
	registry, err := brokerllm.NewBuiltinRegistry(nil)
	if err != nil {
		t.Fatalf("build production route registry: %v", err)
	}
	if strings.HasPrefix(contract.ID, "/gateway/") {
		// Model the operator-owned gateway entry produced by production
		// wiring: the config supplies the upstream, auth kinds, and default,
		// and never a version prefix.
		entry := brokerllm.RegistryEntry{
			ID:               contract.ID,
			Provider:         llmproxytypes.ProviderGateway,
			UpstreamURL:      "https://gateway.qualification.invalid" + contract.BasePath,
			AllowedAuthKinds: []llmproxytypes.AuthKind{contract.AuthKind},
			DefaultAuthKind:  contract.AuthKind,
		}
		if err := registry.RegisterGateway(entry); err != nil {
			t.Fatalf("register qualification gateway route: %v", err)
		}
	}
	route, auth, err := registry.Lookup(contract.ID, contract.AuthKind)
	if err != nil {
		t.Fatalf("resolve production route %s: %v", contract.ID, err)
	}
	_, defaultAuth, err := registry.Lookup(contract.ID, "")
	if err != nil {
		t.Fatalf("resolve production default auth for %s: %v", contract.ID, err)
	}
	if route.Entry.Provider != contract.Provider ||
		route.Entry.VersionPrefix != contract.VersionPrefix ||
		auth != contract.AuthKind ||
		defaultAuth != contract.AuthKind {
		t.Fatalf("fixture contract %s/%s/%s/%s does not match production %s/%s/%s/%s",
			contract.Provider, contract.AuthKind, contract.VersionPrefix, contract.AuthKind,
			route.Entry.Provider, auth, route.Entry.VersionPrefix, defaultAuth)
	}
}

func TestLLMProxyQualificationRouteContractsMatchProduction(t *testing.T) {
	assertQualificationRouteContracts(t)
}

func assertQualificationRouteContracts(t *testing.T) {
	t.Helper()
	for _, routeID := range []string{"/openai", "/anthropic", "/opencode/openai", "/opencode/anthropic", "/gateway/qualification"} {
		contract, ok := qualificationRouteSpec(routeID)
		if !ok {
			t.Fatalf("missing qualification contract for %s", routeID)
		}
		assertQualificationRouteContract(t, contract)
	}
}
