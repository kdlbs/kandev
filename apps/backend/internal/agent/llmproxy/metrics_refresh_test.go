package llmproxy

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

func TestBrokerRefreshMetricsClosedLabels(t *testing.T) {
	metrics := NewMetrics()
	metrics.Refresh("github", "ok")
	metrics.Refresh("jira", "auth_required")
	metrics.Refresh("unexpected", "ok")
	var body bytes.Buffer
	metrics.WritePrometheus(&body)
	exposition := body.String()
	for _, expected := range []string{
		`agent_auth_broker_requests_total{provider="github_app",delivery="refresh",outcome="ok"} 1`,
		`agent_auth_broker_requests_total{provider="jira_oauth",delivery="refresh",outcome="auth_required"} 1`,
		`agent_auth_broker_requests_total{provider="unknown",delivery="refresh",outcome="ok"} 1`,
	} {
		if !strings.Contains(exposition, expected) {
			t.Fatalf("metrics missing %q:\n%s", expected, exposition)
		}
	}
	if strings.Contains(exposition, `provider="unexpected"`) {
		t.Fatalf("metrics exposed an unbounded provider label:\n%s", exposition)
	}
}

func TestRefreshLabelsStayOutOfWireContract(t *testing.T) {
	if llmproxy.Provider("github_app").Valid() {
		t.Fatal("github_app became a wire proxy provider")
	}
	if llmproxy.Provider("jira_oauth").Valid() {
		t.Fatal("jira_oauth became a wire proxy provider")
	}
	if llmproxy.Mode("refresh").Valid() {
		t.Fatal("refresh became a wire delivery mode")
	}
}
