package scheduler

import (
	"expvar"
	"strconv"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
)

func readCounter(t *testing.T, m *expvar.Map, prefix string) int64 {
	t.Helper()
	var total int64
	m.Do(func(kv expvar.KeyValue) {
		if !strings.HasPrefix(kv.Key, prefix) {
			return
		}
		n, err := strconv.ParseInt(kv.Value.String(), 10, 64)
		if err != nil {
			t.Fatalf("counter %q value not int: %s", kv.Key, kv.Value.String())
		}
		total += n
	})
	return total
}

func readNamedCounter(t *testing.T, name, prefix string) int64 {
	t.Helper()
	raw := expvar.Get(name)
	if raw == nil {
		return 0
	}
	m, ok := raw.(*expvar.Map)
	if !ok {
		t.Fatalf("expvar %q is not a map", name)
	}
	return readCounter(t, m, prefix)
}

func TestMetricLabel(t *testing.T) {
	cases := []struct {
		name  string
		pairs []string
		want  string
	}{
		{"single_pair", []string{"workspace", "ws-1"}, "workspace=ws-1"},
		{"empty_workspace", []string{"workspace", "", "provider", "claude"},
			"workspace=;provider=claude"},
		{"odd_args_returns_empty", []string{"workspace"}, ""},
		{"three_pairs",
			[]string{"workspace", "w", "provider", "p", "outcome", "success"},
			"workspace=w;provider=p;outcome=success"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := metricLabel(tc.pairs...); got != tc.want {
				t.Errorf("metricLabel(%v) = %q, want %q", tc.pairs, got, tc.want)
			}
		})
	}
}

func TestSharedMetricIncrementersUseCompatibleExpvarNames(t *testing.T) {
	const ws = "ws-metrics-test"

	before := readNamedCounter(t, "routing_route_attempts_total", metricLabel(
		"workspace", ws, "provider", "claude-acp", "outcome", "success"))
	dynamic.RecordRouteAttempt(nil, ws, "claude-acp", "success", "")
	after := readNamedCounter(t, "routing_route_attempts_total", metricLabel(
		"workspace", ws, "provider", "claude-acp", "outcome", "success"))
	if after-before != 1 {
		t.Errorf("route_attempt counter delta = %d, want 1", after-before)
	}

	beforeFB := readNamedCounter(t, "routing_fallback_total", metricLabel(
		"workspace", ws, "from", "claude-acp", "to", "codex-acp", "code", ""))
	dynamic.RecordRouteFallback(nil, ws, "claude-acp", "codex-acp", "")
	afterFB := readNamedCounter(t, "routing_fallback_total", metricLabel(
		"workspace", ws, "from", "claude-acp", "to", "codex-acp", "code", ""))
	if afterFB-beforeFB != 1 {
		t.Errorf("route_fallback counter delta = %d, want 1", afterFB-beforeFB)
	}

	beforeWait := readNamedCounter(t, "routing_waiting_sessions_total", metricLabel(
		"workspace", ws, "status", "waiting_for_provider_capacity"))
	dynamic.RecordWaitingSession(nil, ws, "waiting_for_provider_capacity")
	afterWait := readNamedCounter(t, "routing_waiting_sessions_total", metricLabel(
		"workspace", ws, "status", "waiting_for_provider_capacity"))
	if afterWait-beforeWait != 1 {
		t.Errorf("waiting_sessions counter delta = %d, want 1", afterWait-beforeWait)
	}

	beforeOpen := readNamedCounter(t, "routing_resource_circuit_opened_total", "scope=provider;code=quota_exceeded")
	dynamic.RecordCircuitOpened(nil, "provider:claude-acp", "quota_exceeded")
	afterOpen := readNamedCounter(t, "routing_resource_circuit_opened_total", "scope=provider;code=quota_exceeded")
	if afterOpen-beforeOpen != 1 {
		t.Errorf("circuit_opened counter delta = %d, want 1", afterOpen-beforeOpen)
	}

	beforeClose := readNamedCounter(t, "routing_resource_circuit_closed_total", "scope=provider;reason=recovered")
	dynamic.RecordCircuitClosed(nil, "provider:claude-acp", "recovered")
	afterClose := readNamedCounter(t, "routing_resource_circuit_closed_total", "scope=provider;reason=recovered")
	if afterClose-beforeClose != 1 {
		t.Errorf("circuit_closed counter delta = %d, want 1", afterClose-beforeClose)
	}
}

func TestExpvarMapsPublishedAtKnownNames(t *testing.T) {
	expected := []string{
		"routing_fallback_total",
		"routing_route_attempts_total",
		"routing_resource_circuit_opened_total",
		"routing_resource_circuit_closed_total",
		"routing_waiting_sessions_total",
	}
	for _, name := range expected {
		if expvar.Get(name) == nil {
			t.Errorf("expvar %q not published — /debug/vars consumers will miss it", name)
		}
	}
	for _, retired := range []string{
		"routing_provider_degraded_total",
		"routing_provider_recovered_total",
		"routing_parked_runs_total",
	} {
		if expvar.Get(retired) != nil {
			t.Errorf("retired expvar %q is still published", retired)
		}
	}
}
