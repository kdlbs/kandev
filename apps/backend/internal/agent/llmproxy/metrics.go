package llmproxy

import (
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

var metricProviders = []llmproxy.Provider{
	llmproxy.ProviderOpenAI,
	llmproxy.ProviderAnthropic,
	llmproxy.ProviderGemini,
	llmproxy.ProviderGateway,
	llmproxy.ProviderUnknown,
}

// Metrics-only provider labels for serialized credential refresh. They are
// deliberately absent from llmproxy.Provider.Valid and the wire delivery
// contract.
const (
	metricProviderGitHubApp = "github_app"
	metricProviderJiraOAuth = "jira_oauth"
	metricDeliveryRefresh   = "refresh"
)

var metricRefreshProviders = []string{metricProviderGitHubApp, metricProviderJiraOAuth}

var metricDeliveries = []string{
	string(llmproxy.ModeA1),
	string(llmproxy.ModeA1Static),
	string(llmproxy.ModeA2),
	metricDeliveryRefresh,
	"unknown",
}

const metricOutcomeUnavailable = "unavailable"

var metricOutcomes = []string{
	"ok",
	"denied",
	"auth_required",
	"limited",
	"unavailable",
	"upstream_error",
}

// Direction is the bounded byte-counter direction label.
type Direction string

const (
	DirectionRequest  Direction = "request"
	DirectionResponse Direction = "response"
)

type metricKey struct {
	provider string
	delivery string
	outcome  string
}

// Metrics tracks the bounded broker series.
type Metrics struct {
	mu       sync.Mutex
	requests map[metricKey]uint64
	active   map[llmproxy.Provider]int
	streams  map[llmproxy.Provider]map[Direction]uint64
}

// NewMetrics creates an empty broker metric store.
func NewMetrics() *Metrics {
	return &Metrics{
		requests: make(map[metricKey]uint64),
		active:   make(map[llmproxy.Provider]int),
		streams:  make(map[llmproxy.Provider]map[Direction]uint64),
	}
}

func normalizeProvider(provider llmproxy.Provider) llmproxy.Provider {
	if provider.Valid() {
		return provider
	}
	return llmproxy.ProviderUnknown
}

func normalizeRefreshProvider(provider string) string {
	switch provider {
	case "github":
		return metricProviderGitHubApp
	case "jira":
		return metricProviderJiraOAuth
	default:
		return string(llmproxy.ProviderUnknown)
	}
}

func normalizeDelivery(mode llmproxy.Mode) string {
	if mode.Valid() {
		return string(mode)
	}
	return "unknown"
}

func normalizeOutcome(outcome string) string {
	for _, candidate := range metricOutcomes {
		if candidate == outcome {
			return outcome
		}
	}
	return metricOutcomeUnavailable
}

// Request records one broker admission outcome.
func (m *Metrics) Request(provider llmproxy.Provider, mode llmproxy.Mode, outcome string) {
	key := metricKey{
		provider: string(normalizeProvider(provider)),
		delivery: normalizeDelivery(mode),
		outcome:  normalizeOutcome(outcome),
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[key]++
}

// Refresh records one leader outcome per attempted rotating credential
// exchange. It is the metrics-only delivery used by the serialized refresh
// coordinator and never appears on the wire.
func (m *Metrics) Refresh(provider, outcome string) {
	m.RecordRefresh(provider, outcome)
}

// RecordRefresh implements the credential refresh recorder contract.
func (m *Metrics) RecordRefresh(provider, outcome string) {
	key := metricKey{
		provider: normalizeRefreshProvider(provider),
		delivery: metricDeliveryRefresh,
		outcome:  normalizeOutcome(outcome),
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[key]++
}

// StreamOpened increments the active gauge for a provider.
func (m *Metrics) StreamOpened(provider llmproxy.Provider) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active[normalizeProvider(provider)]++
}

// StreamClosed decrements the active gauge for a provider.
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

// WritePrometheus writes the bounded broker exposition format.
func (m *Metrics) WritePrometheus(w io.Writer) {
	m.mu.Lock()
	snapshot := &Metrics{
		requests: make(map[metricKey]uint64, len(m.requests)),
		active:   make(map[llmproxy.Provider]int, len(m.active)),
		streams:  make(map[llmproxy.Provider]map[Direction]uint64, len(m.streams)),
	}
	for key, value := range m.requests {
		snapshot.requests[key] = value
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
	if !m.writeRequests(w) {
		return
	}
	if !m.writeActive(w) {
		return
	}
	m.writeBytes(w)
}

// writeRequests writes the bounded request counter.
func (m *Metrics) writeRequests(w io.Writer) bool {
	if !writeMetricHeader(w, "agent_auth_broker_requests_total",
		"Broker admission outcomes.", "counter") {
		return false
	}
	providers := metricProviderLabels()
	deliveries := append([]string(nil), metricDeliveries...)
	for _, provider := range providers {
		for _, delivery := range deliveries {
			for _, outcome := range metricOutcomes {
				value := m.requests[metricKey{provider: provider, delivery: delivery, outcome: outcome}]
				if _, err := fmt.Fprintf(
					w,
					"agent_auth_broker_requests_total{provider=%q,delivery=%q,outcome=%q} %d\n",
					provider, delivery, outcome, value,
				); err != nil {
					return false
				}
			}
		}
	}
	return true
}

func metricProviderLabels() []string {
	labels := make([]string, 0, len(metricProviders)+len(metricRefreshProviders))
	for _, provider := range metricProviders {
		labels = append(labels, string(provider))
	}
	return append(labels, metricRefreshProviders...)
}

func (m *Metrics) writeActive(w io.Writer) bool {
	if !writeMetricHeader(w, "agent_proxy_active_streams",
		"Active hairpin streams by provider.", "gauge") {
		return false
	}
	for _, provider := range metricProviders {
		if _, err := fmt.Fprintf(w, "agent_proxy_active_streams{provider=%q} %d\n", provider, m.active[provider]); err != nil {
			return false
		}
	}
	return true
}

func (m *Metrics) writeBytes(w io.Writer) {
	if !writeMetricHeader(w, "agent_proxy_stream_bytes_total",
		"Stream bytes by provider and direction.", "counter") {
		return
	}
	for _, provider := range metricProviders {
		series := m.streams[provider]
		for _, direction := range []Direction{DirectionRequest, DirectionResponse} {
			if _, err := fmt.Fprintf(
				w,
				"agent_proxy_stream_bytes_total{provider=%q,direction=%q} %d\n",
				provider, direction, series[direction],
			); err != nil {
				return
			}
		}
	}
}

func writeMetricHeader(w io.Writer, name, help, kind string) bool {
	if _, err := fmt.Fprintf(w, "# HELP %s %s\n", name, help); err != nil {
		return false
	}
	if _, err := fmt.Fprintf(w, "# TYPE %s %s\n", name, kind); err != nil {
		return false
	}
	return true
}

func metricsOutcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrAuthRequired):
		return "auth_required"
	case errors.Is(err, ErrDenied):
		return "denied"
	case errors.Is(err, ErrConflict):
		return "limited"
	default:
		return metricOutcomeUnavailable
	}
}
