package hostutility

import (
	"sort"
	"sync"
)

// cache is a thread-safe in-memory map of agent capabilities keyed by agent type.
type cache struct {
	mu     sync.RWMutex
	byType map[string]AgentCapabilities
}

func newCache() *cache {
	return &cache{byType: make(map[string]AgentCapabilities)}
}

func (c *cache) set(caps AgentCapabilities) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if caps.Status == StatusProbing && caps.HostSetup == nil {
		caps.HostSetup = c.byType[caps.AgentType].HostSetup
	}
	c.byType[caps.AgentType] = caps
}

func (c *cache) get(agentType string) (AgentCapabilities, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	caps, ok := c.byType[agentType]
	return caps, ok
}

func (c *cache) delete(agentType string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.byType, agentType)
}

func (c *cache) all() []AgentCapabilities {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]AgentCapabilities, 0, len(c.byType))
	for _, v := range c.byType {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AgentType < out[j].AgentType })
	return out
}

func (c *cache) clear() {
	c.mu.Lock()
	c.byType = make(map[string]AgentCapabilities)
	c.mu.Unlock()
}
