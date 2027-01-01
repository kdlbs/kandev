package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/system/metrics"
)

// @covers AC-PLATFORM-RESOURCES-001.4
func TestResourceCountersSeparatesMissingAgentFromFailure(t *testing.T) {
	for name, test := range map[string]struct {
		status     int
		body       string
		notRunning bool
	}{
		"no live agent":   {http.StatusNotFound, `{"code":"agent_not_running"}`, true},
		"route missing":   {http.StatusNotFound, "404 page not found", false},
		"counters failed": {http.StatusServiceUnavailable, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			t.Cleanup(server.Close)
			client := &Client{baseURL: server.URL, httpClient: server.Client(), logger: newTestLogger()}
			_, err := client.ResourceCounters(context.Background(), streams.ResourceCountersRequest{})
			if err == nil {
				t.Fatal("ResourceCounters returned no error")
			}
			if got := errors.Is(err, metrics.ErrResourceSessionNotRunning); got != test.notRunning {
				t.Fatalf("not running = %v, want %v (error %v)", got, test.notRunning, err)
			}
		})
	}
}
