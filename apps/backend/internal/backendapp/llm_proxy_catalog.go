package backendapp

import (
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
)

const openAIProxySlotID = "/openai"

// llmProxyCatalogResponse is the allowlisted Settings discovery contract. It
// intentionally omits upstream URLs, pinned destinations, and credential data.
type llmProxyCatalogResponse struct {
	Routes   []llmProxyCatalogRoute   `json:"routes"`
	Adapters []llmProxyCatalogAdapter `json:"adapters"`
	Limits   llmProxyCatalogLimits    `json:"limits"`
}

type llmProxyCatalogRoute struct {
	RouteID          string   `json:"route_id"`
	AllowedAuthKinds []string `json:"allowed_auth_kinds"`
	DefaultAuthKind  string   `json:"default_auth_kind"`
}

type llmProxyCatalogAdapter struct {
	AgentID     string     `json:"agent_id"`
	DisplayName string     `json:"display_name"`
	Qualified   bool       `json:"qualified"`
	RouteGroups [][]string `json:"route_groups"`
}

type llmProxyCatalogLimits struct {
	MaxAgents         int `json:"max_agents"`
	MaxRoutesPerAgent int `json:"max_routes_per_agent"`
	MaxConfigBytes    int `json:"max_config_bytes"`
}

// registerLLMProxyCatalogRoutes mounts the read-only discovery endpoint beside
// the executor profile routes and under the same API authentication middleware.
func (p routeParams) registerLLMProxyCatalogRoutes(router *gin.Engine) {
	router.GET("/api/v1/llm-proxy/catalog", p.handleLLMProxyCatalog)
}

func (p routeParams) handleLLMProxyCatalog(c *gin.Context) {
	if p.llmProxyBroker == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "llm proxy catalog unavailable"})
		return
	}
	var enabled []agents.Agent
	if p.agentList != nil {
		enabled = p.agentList.ListEnabled()
	}
	c.JSON(http.StatusOK, buildLLMProxyCatalog(p.llmProxyBroker.Routes().Entries(), enabled))
}

// buildLLMProxyCatalog projects the live route registry and enabled concrete
// adapters into stable, detached DTOs.
func buildLLMProxyCatalog(
	entries []brokerllm.RegistryEntry,
	enabled []agents.Agent,
) llmProxyCatalogResponse {
	sortedEntries := append([]brokerllm.RegistryEntry(nil), entries...)
	sort.Slice(sortedEntries, func(i, j int) bool { return sortedEntries[i].ID < sortedEntries[j].ID })

	response := llmProxyCatalogResponse{
		Routes:   make([]llmProxyCatalogRoute, 0, len(sortedEntries)),
		Adapters: make([]llmProxyCatalogAdapter, 0, len(enabled)),
		Limits: llmProxyCatalogLimits{
			MaxAgents:         remoteauth.MaxProxyBindingAgents,
			MaxRoutesPerAgent: remoteauth.MaxProxyBindingCredentials,
			MaxConfigBytes:    remoteauth.MaxProxyBindingsBytes,
		},
	}
	for _, entry := range sortedEntries {
		response.Routes = append(response.Routes, catalogRoute(entry))
	}

	seen := make(map[string]struct{}, len(enabled))
	for _, agent := range enabled {
		if agent == nil {
			continue
		}
		agentID := strings.TrimSpace(agent.ID())
		// The catalog must offer only adapters the profile validator can
		// authorize, so project from the same concrete-ID registry.
		spec := agents.ProxyAdapterSpecForID(agentID)
		if agentID == "" || spec == nil {
			continue
		}
		if _, exists := seen[agentID]; exists {
			continue
		}
		seen[agentID] = struct{}{}
		response.Adapters = append(
			response.Adapters,
			buildLLMProxyCatalogAdapter(agentID, agent.DisplayName(), spec, sortedEntries),
		)
	}
	sort.Slice(response.Adapters, func(i, j int) bool {
		return response.Adapters[i].AgentID < response.Adapters[j].AgentID
	})
	return response
}

func catalogRoute(entry brokerllm.RegistryEntry) llmProxyCatalogRoute {
	kinds := make([]string, 0, len(entry.AllowedAuthKinds))
	for _, kind := range entry.AllowedAuthKinds {
		kinds = append(kinds, string(kind))
	}
	return llmProxyCatalogRoute{
		RouteID:          entry.ID,
		AllowedAuthKinds: kinds,
		DefaultAuthKind:  string(entry.DefaultAuthKind),
	}
}

// buildLLMProxyCatalogAdapter groups routes that share one selectable slot.
// The built-in OpenAI route and supported gateways share the OpenAI slot
// because agentctl rejects selecting two of them together.
func buildLLMProxyCatalogAdapter(
	agentID, displayName string,
	spec *agents.AgentProxyAdapterSpec,
	entries []brokerllm.RegistryEntry,
) llmProxyCatalogAdapter {
	groups := make(map[string][]string)
	for _, entry := range entries {
		if !agents.ProxyAdapterSupportsRoute(spec, entry.ID) {
			continue
		}
		slot := llmProxyRouteSlot(spec, entry.ID)
		groups[slot] = append(groups[slot], entry.ID)
	}

	slots := make([]string, 0, len(groups))
	for slot := range groups {
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool {
		left, right := llmProxySlotOrder(slots[i]), llmProxySlotOrder(slots[j])
		if left != right {
			return left < right
		}
		return slots[i] < slots[j]
	})

	routeGroups := make([][]string, 0, len(slots))
	for _, slot := range slots {
		routeIDs := groups[slot]
		sort.Slice(routeIDs, func(i, j int) bool {
			leftGateway := strings.HasPrefix(routeIDs[i], "/gateway/")
			rightGateway := strings.HasPrefix(routeIDs[j], "/gateway/")
			if leftGateway != rightGateway {
				return !leftGateway
			}
			return routeIDs[i] < routeIDs[j]
		})
		routeGroups = append(routeGroups, routeIDs)
	}

	return llmProxyCatalogAdapter{
		AgentID:     agentID,
		DisplayName: displayName,
		Qualified:   spec.Qualified,
		RouteGroups: routeGroups,
	}
}

func llmProxyRouteSlot(spec *agents.AgentProxyAdapterSpec, routeID string) string {
	if spec.AllowGateway &&
		(routeID == openAIProxySlotID || strings.HasPrefix(routeID, "/gateway/")) {
		return openAIProxySlotID
	}
	return routeID
}

func llmProxySlotOrder(slot string) int {
	if slot == openAIProxySlotID {
		return 0
	}
	if strings.HasPrefix(slot, "/gateway/") {
		return 1
	}
	return 2
}
