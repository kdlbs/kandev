package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-RESOURCES-001.1
func TestResourceCountersReadsTheRunningAgentTree(t *testing.T) {
	cfg := &config.InstanceConfig{
		InstanceID: "execution", AuthToken: "control", WorkDir: t.TempDir(), Protocol: "acp",
		AgentArgs: []string{os.Args[0], "-test.run=^TestAttachmentRescanPeerProcess$"},
		AgentEnv:  []string{"KANDEV_TEST_ATTACHMENT_CAPTURE=unused"},
	}
	log := newTestLogger()
	manager := process.NewManager(cfg, log)
	t.Cleanup(func() { require.NoError(t, manager.Stop(context.Background())) })
	server := NewServer(cfg, manager, nil, nil, log)

	read := func(token, instanceID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/system/resource-counters", strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+token)
		if instanceID != "" {
			req.Header.Set(InstanceIDHeader, instanceID)
		}
		response := httptest.NewRecorder()
		server.Router().ServeHTTP(response, req)
		return response
	}

	assert.Equal(t, http.StatusUnauthorized, read("wrong", "execution").Code)
	assert.Equal(t, http.StatusForbidden, read("control", "").Code, "the instance must be named")

	idle := read("control", "execution")
	assert.Equal(t, http.StatusNotFound, idle.Code, "the agent has not started")
	assert.JSONEq(t, `{"code":"agent_not_running"}`, idle.Body.String())

	require.NoError(t, manager.Start(context.Background()))
	response := read("control", "execution")
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var counters metrics.ResourceTreeCounters
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &counters))
	require.NotEmpty(t, counters.Processes)
	require.NotNil(t, counters.CPUCores)
	for _, entry := range counters.Processes {
		assert.True(t, entry.Overhead, "an idle agent has no workload: %+v", entry)
		require.NotNil(t, entry.ResidentBytes)
	}
}
