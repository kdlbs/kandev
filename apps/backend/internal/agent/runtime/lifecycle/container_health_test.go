package lifecycle

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/common/constants"
)

func TestContainerManagerWaitForHealthUsesLaunchTimeout(t *testing.T) {
	// Mutates package-level timeout values; do not call t.Parallel().
	previousSetupTimeout := constants.SetupScriptTimeout
	previousLaunchTimeout := constants.AgentLaunchTimeout
	constants.SetupScriptTimeout = 20 * time.Millisecond
	constants.AgentLaunchTimeout = 40 * time.Millisecond
	t.Cleanup(func() {
		constants.SetupScriptTimeout = previousSetupTimeout
		constants.AgentLaunchTimeout = previousLaunchTimeout
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	address := strings.TrimPrefix(server.URL, "http://")
	host, portString, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatalf("split server address: %v", err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatalf("parse server port: %v", err)
	}
	client := agentctl.NewControlClient(host, port, newTestLogger())
	manager := &ContainerManager{logger: newTestLogger()}

	startedAt := time.Now()
	waitCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	err = manager.waitForHealth(waitCtx, client)
	if err == nil {
		t.Fatal("waitForHealth() error = nil, want timeout error")
	}
	if !strings.Contains(err.Error(), "40ms") {
		t.Fatalf("waitForHealth() error = %v, want launch timeout", err)
	}
	if elapsed := time.Since(startedAt); elapsed >= 500*time.Millisecond {
		t.Fatalf("waitForHealth() took %s, want it to use the configured timeout", elapsed)
	}
}
