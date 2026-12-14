package llmproxy

import (
	"fmt"
	"io"
	"sort"
	"sync"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

// Direction is the bounded byte-counter direction label.
type Direction string

const (
	DirectionRequest  Direction = "request"
	DirectionResponse Direction = "response"
)

var metricProviders = []llmproxy.Provider{
	llmproxy.ProviderOpenAI,
	llmproxy.ProviderAnthropic,
	llmproxy.ProviderGemini,
	llmproxy.ProviderGateway,
	llmproxy.ProviderUnknown,
}

// Metrics tracks the bounded helper-side proxy series.
type Metrics struct {
	mu      sync.Mutex
	active  map[llmproxy.Provider]int
	streams map[llmproxy.Provider]map[Direction]uint64
}

// NewMetrics creates an empty metric store.
func NewMetrics() *Metrics {
	return &Metrics{
		active:  make(map[llmproxy.Provider]int),
		streams: make(map[llmproxy.Provider]map[Direction]uint64),
	}
}

func normalizeProvider(provider llmproxy.Provider) llmproxy.Provider {
	if provider.Valid() {
		return provider
	}
	return llmproxy.ProviderUnknown
}

// StreamOpened increments the active stream gauge for one provider.
func (m *Metrics) StreamOpened(provider llmproxy.Provider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active[normalizeProvider(provider)]++
}

// StreamClosed decrements the active stream gauge for one provider.
func (m *Metrics) StreamClosed(provider llmproxy.Provider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	provider = normalizeProvider(provider)
	if m.active[provider] > 0 {
		m.active[provider]--
	}
}

// AddBytes records payload bytes for one provider and direction.
func (m *Metrics) AddBytes(provider llmproxy.Provider, direction Direction, count int) {
	if count <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	provider = normalizeProvider(provider)
	series, ok := m.streams[provider]
	if !ok {
		series = make(map[Direction]uint64)
		m.streams[provider] = series
	}
	series[direction] += uint64(count)
}

// WritePrometheus writes the bounded Prometheus exposition format.
func (m *Metrics) WritePrometheus(w io.Writer) {
	m.mu.Lock()
	snapshot := &Metrics{
		active:  make(map[llmproxy.Provider]int, len(m.active)),
		streams: make(map[llmproxy.Provider]map[Direction]uint64, len(m.streams)),
	}
	for provider, value := range m.active {
		snapshot.active[provider] = value
	}
	for provider, series := range m.streams {
		copySeries := make(map[Direction]uint64, len(series))
		for direction, value := range series {
			copySeries[direction] = value
		}
		snapshot.streams[provider] = copySeries
	}
	m.mu.Unlock()
	snapshot.writePrometheus(w)
}

func (m *Metrics) writePrometheus(w io.Writer) {
	if _, err := io.WriteString(w, "# HELP agent_proxy_active_streams Active proxy streams by provider.\n"); err != nil {
		return
	}
	if _, err := io.WriteString(w, "# TYPE agent_proxy_active_streams gauge\n"); err != nil {
		return
	}
	for _, provider := range metricProviders {
		if _, err := fmt.Fprintf(w, "agent_proxy_active_streams{provider=%q} %d\n", provider, m.active[provider]); err != nil {
			return
		}
	}
	if _, err := io.WriteString(w, "# HELP agent_proxy_stream_bytes_total Stream bytes by provider and direction.\n"); err != nil {
		return
	}
	if _, err := io.WriteString(w, "# TYPE agent_proxy_stream_bytes_total counter\n"); err != nil {
		return
	}
	for _, provider := range metricProviders {
		series := m.streams[provider]
		for _, direction := range []Direction{DirectionRequest, DirectionResponse} {
			if _, err := fmt.Fprintf(
				w,
				"agent_proxy_stream_bytes_total{provider=%q,direction=%q} %d\n",
				provider,
				direction,
				series[direction],
			); err != nil {
				return
			}
		}
	}
}

// Snapshot returns sorted metric values for tests.
func (m *Metrics) Snapshot() (map[llmproxy.Provider]int, map[llmproxy.Provider]map[Direction]uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := make(map[llmproxy.Provider]int, len(m.active))
	for provider, count := range m.active {
		active[provider] = count
	}
	streams := make(map[llmproxy.Provider]map[Direction]uint64, len(m.streams))
	providers := make([]llmproxy.Provider, 0, len(m.streams))
	for provider := range m.streams {
		providers = append(providers, provider)
	}
	sort.Slice(providers, func(i, j int) bool { return providers[i] < providers[j] })
	for _, provider := range providers {
		series := make(map[Direction]uint64, len(m.streams[provider]))
		for direction, count := range m.streams[provider] {
			series[direction] = count
		}
		streams[provider] = series
	}
	return active, streams
}
