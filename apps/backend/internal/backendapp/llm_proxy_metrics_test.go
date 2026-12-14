package backendapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
)

func TestLLMProxyMetricsHandler(t *testing.T) {
	broker := brokerllm.NewBroker(brokerllm.BrokerConfig{})
	broker.Metrics().Request(llmproxy.ProviderOpenAI, llmproxy.ModeA1, "ok")
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/debug/llm-proxy/metrics", routeParams{llmProxyBroker: broker}.handleLLMProxyMetrics)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/debug/llm-proxy/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, expected := range []string{
		`agent_auth_broker_requests_total{provider="openai",delivery="a1",outcome="ok"} 1`,
		"agent_proxy_active_streams",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("metrics missing %q:\n%s", expected, body)
		}
	}
}

func TestRegisterLLMProxyGateways(t *testing.T) {
	registry, err := brokerllm.NewBuiltinRegistry(nil)
	if err != nil {
		t.Fatal(err)
	}
	registerLLMProxyGateways(registry, config.LLMProxyConfig{
		Gateways: []config.LLMProxyGatewayConfig{{
			ID:               "/gateway/acme",
			UpstreamURL:      "https://gateway.example/base",
			AllowedAuthKinds: []string{"authorization_bearer"},
			DefaultAuthKind:  "authorization_bearer",
		}},
	}, logger.Default())
	route, kind, err := registry.Lookup("/gateway/acme", "")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if route.Entry.UpstreamURL != "https://gateway.example/base" || kind != llmproxy.AuthBearer {
		t.Fatalf("route = %+v kind=%s", route.Entry, kind)
	}
}
