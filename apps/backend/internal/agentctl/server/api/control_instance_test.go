package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/instance"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/pkg/agent"
)

func TestDeleteInstanceUnknownReturnsNotFound(t *testing.T) {
	mgr := instance.NewManager(&config.Config{
		Defaults: config.InstanceDefaults{Protocol: agent.ProtocolACP},
	}, logger.Default())
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	server := NewControlServer(&config.Config{}, mgr, logger.Default())
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/instances/missing", nil)
	resp := httptest.NewRecorder()

	server.Router().ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("DELETE unknown instance status = %d, want %d", resp.Code, http.StatusNotFound)
	}
}

func TestReclaimIdleInstanceForOwnerChecksExactTaskAndSession(t *testing.T) {
	log := logger.Default()
	mgr := instance.NewManager(&config.Config{
		Ports:    config.PortConfig{Base: 0, Max: 0},
		Defaults: config.InstanceDefaults{Protocol: agent.ProtocolACP},
	}, log)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	mgr.SetServerFactory(func(*config.InstanceConfig, *process.Manager, *logger.Logger) http.Handler {
		return http.NotFoundHandler()
	})
	created, err := mgr.CreateInstance(t.Context(), &instance.CreateRequest{
		ID: "owned-instance", WorkspacePath: t.TempDir(), SessionID: "session-9", TaskID: "task-9",
	})
	if err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	server := NewControlServer(&config.Config{}, mgr, log)

	reclaim := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/instances/"+created.ID+"/reclaim-owner", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.Router().ServeHTTP(resp, req)
		return resp
	}

	mismatch := reclaim(`{"session_id":"sibling","task_id":"task-9"}`)
	if mismatch.Code != http.StatusConflict {
		t.Fatalf("mismatched owner reclaim status = %d (%s), want %d", mismatch.Code, mismatch.Body.String(), http.StatusConflict)
	}
	if _, exists := mgr.GetInstance(created.ID); !exists {
		t.Fatal("mismatched owner reclaim stopped the retained instance")
	}

	accepted := reclaim(`{"session_id":"session-9","task_id":"task-9"}`)
	if accepted.Code != http.StatusNoContent {
		t.Fatalf("matching owner reclaim status = %d (%s), want %d", accepted.Code, accepted.Body.String(), http.StatusNoContent)
	}
	if _, exists := mgr.GetInstance(created.ID); exists {
		t.Fatal("matching idle owner reclaim left the old helper published")
	}
}

func TestCreateInstanceRejectsInstallContextWithoutControlAuth(t *testing.T) {
	mgr := instance.NewManager(&config.Config{
		Defaults: config.InstanceDefaults{Protocol: agent.ProtocolACP},
	}, logger.Default())
	t.Cleanup(func() { _ = mgr.Shutdown(t.Context()) })
	server := NewControlServer(&config.Config{}, mgr, logger.Default())
	body, err := json.Marshal(instance.CreateRequest{
		WorkspacePath: t.TempDir(),
		ManagedRuntimeInstallContext: &agentctltypes.ManagedRuntimeInstallContext{
			InstallerEnvDigest: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			OwnerScope:         "task:owner-a",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/instances", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Router().ServeHTTP(resp, req)
	if resp.Code != http.StatusForbidden {
		t.Fatalf("create with unauthenticated install context = %d (%s), want 403", resp.Code, resp.Body.String())
	}
}
