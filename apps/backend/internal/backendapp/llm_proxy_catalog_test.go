package backendapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

type catalogAgentLister struct {
	agents []agents.Agent
}

func (l catalogAgentLister) ListEnabled() []agents.Agent { return l.agents }

func newCatalogRegistry(t *testing.T) *brokerllm.Registry {
	t.Helper()
	registry, err := brokerllm.NewBuiltinRegistry(nil)
	require.NoError(t, err)
	require.NoError(t, registry.RegisterGateway(brokerllm.RegistryEntry{
		ID:                      "/gateway/team",
		Provider:                llmproxy.ProviderGateway,
		UpstreamURL:             "https://gateway.example.test",
		AllowedAuthKinds:        []llmproxy.AuthKind{llmproxy.AuthBearer, llmproxy.AuthXAPIKey},
		DefaultAuthKind:         llmproxy.AuthBearer,
		AllowPrivateDestination: true,
		PinnedAddresses:         []string{"10.0.0.5"},
	}))
	return registry
}

func newCatalogRouter(t *testing.T, broker *brokerllm.Broker, lister catalogAgentLister) *gin.Engine {
	t.Helper()
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Header("X-Catalog-Middleware", "applied")
		c.Next()
	})
	routeParams{
		llmProxyBroker: broker,
		agentList:      lister,
	}.registerLLMProxyCatalogRoutes(router)
	return router
}

func TestLLMProxyCatalogHTTP(t *testing.T) {
	t.Parallel()

	broker := brokerllm.NewBroker(brokerllm.BrokerConfig{Routes: newCatalogRegistry(t)})
	lister := catalogAgentLister{agents: []agents.Agent{
		agents.NewCodexACP(),
		agents.NewClaudeACP(),
		agents.NewOpenCodeACP(),
		agents.NewOmpACP(),
		agents.NewGemini(),
		agents.NewMockAgent(),
	}}
	router := newCatalogRouter(t, broker, lister)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/llm-proxy/catalog", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, "applied", recorder.Header().Get("X-Catalog-Middleware"))
	body := recorder.Body.String()
	for _, forbidden := range []string{
		"upstream_url", "gateway.example.test", "10.0.0.5",
		"allow_private_destination", "pinned_addresses", "version_prefix",
	} {
		require.NotContains(t, body, forbidden)
	}

	var documented map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &documented))
	require.ElementsMatch(t, []string{"routes", "adapters", "limits"}, mapKeys(documented))
	routes := documented["routes"].([]any)
	require.ElementsMatch(t,
		[]string{"route_id", "allowed_auth_kinds", "default_auth_kind"},
		mapKeys(routes[0].(map[string]any)),
	)
	adapters := documented["adapters"].([]any)
	require.ElementsMatch(t,
		[]string{"agent_id", "display_name", "qualified", "route_groups"},
		mapKeys(adapters[0].(map[string]any)),
	)
	require.ElementsMatch(t,
		[]string{"max_agents", "max_routes_per_agent", "max_config_bytes"},
		mapKeys(documented["limits"].(map[string]any)),
	)

	var response llmProxyCatalogResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))

	require.Equal(t, []llmProxyCatalogLimits{{
		MaxAgents:         16,
		MaxRoutesPerAgent: 16,
		MaxConfigBytes:    8192,
	}}, []llmProxyCatalogLimits{response.Limits})

	routeIDs := make([]string, 0, len(response.Routes))
	for _, route := range response.Routes {
		routeIDs = append(routeIDs, route.RouteID)
	}
	require.Equal(t, []string{
		"/anthropic", "/gateway/team", "/gemini", "/openai",
		"/opencode/anthropic", "/opencode/openai",
	}, routeIDs)

	gateway := findCatalogRoute(t, response.Routes, "/gateway/team")
	require.Equal(t, []string{"authorization_bearer", "x_api_key"}, gateway.AllowedAuthKinds)
	require.Equal(t, "authorization_bearer", gateway.DefaultAuthKind)

	require.Len(t, response.Adapters, 4)
	codex := findCatalogAdapter(t, response.Adapters, "codex-acp")
	require.Equal(t, []string{"/openai", "/gateway/team"}, codex.RouteGroups[0])
	require.Len(t, codex.RouteGroups, 1)
	require.Equal(t, agents.ProxyAdapterSpecForID("codex-acp").Qualified, codex.Qualified)

	claude := findCatalogAdapter(t, response.Adapters, "claude-acp")
	require.Equal(t, [][]string{{"/anthropic"}}, claude.RouteGroups)
	require.Equal(t, agents.ProxyAdapterSpecForID("claude-acp").Qualified, claude.Qualified)

	openCode := findCatalogAdapter(t, response.Adapters, "opencode-acp")
	require.Equal(t, [][]string{{"/opencode/anthropic"}, {"/opencode/openai"}}, openCode.RouteGroups)
	omp := findCatalogAdapter(t, response.Adapters, "omp-acp")
	require.Equal(t, [][]string{{"/openai", "/gateway/team"}, {"/anthropic"}}, omp.RouteGroups)

	for _, adapter := range response.Adapters {
		spec := agents.ProxyAdapterSpecForID(adapter.AgentID)
		require.NotNil(t, spec, adapter.AgentID)
		require.Equal(t, spec.Qualified, adapter.Qualified, adapter.AgentID)
	}
}

func TestLLMProxyCatalogUnqualifiedAdapterMetadata(t *testing.T) {
	t.Parallel()

	entries := newCatalogRegistry(t).Entries()
	spec := &agents.AgentProxyAdapterSpec{
		ID:           llmproxy.AdapterCodexACP,
		RouteIDs:     []string{"/openai"},
		AllowGateway: true,
		Qualified:    false,
	}
	adapter := buildLLMProxyCatalogAdapter("fixture-agent", "Fixture Agent", spec, entries)
	require.Equal(t, [][]string{{"/openai", "/gateway/team"}}, adapter.RouteGroups)
	require.False(t, adapter.Qualified)

	encoded, err := json.Marshal(adapter)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"agent_id": "fixture-agent",
		"display_name": "Fixture Agent",
		"qualified": false,
		"route_groups": [["/openai", "/gateway/team"]]
	}`, string(encoded))
}

func TestLLMProxyCatalogUnavailable(t *testing.T) {
	t.Parallel()

	router := newCatalogRouter(t, nil, catalogAgentLister{})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/llm-proxy/catalog", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.JSONEq(t, `{"error":"llm proxy catalog unavailable"}`, recorder.Body.String())
}

func mapKeys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	return keys
}

func findCatalogRoute(t *testing.T, routes []llmProxyCatalogRoute, id string) llmProxyCatalogRoute {
	t.Helper()
	for _, route := range routes {
		if route.RouteID == id {
			return route
		}
	}
	t.Fatalf("route %q not found", id)
	return llmProxyCatalogRoute{}
}

func findCatalogAdapter(
	t *testing.T,
	adapters []llmProxyCatalogAdapter,
	id string,
) llmProxyCatalogAdapter {
	t.Helper()
	for _, adapter := range adapters {
		if adapter.AgentID == id {
			return adapter
		}
	}
	t.Fatalf("adapter %q not found", id)
	return llmProxyCatalogAdapter{}
}
