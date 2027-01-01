package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

func newIdentityBoundProcessServer(t *testing.T, instanceID string) *Server {
	t.Helper()
	log := newTestLogger()
	cfg := &config.InstanceConfig{Port: 0, WorkDir: t.TempDir(), InstanceID: instanceID}
	procMgr := process.NewManager(cfg, log)
	return NewServer(cfg, procMgr, nil, nil, log)
}

func workflowProcessRequest(
	t *testing.T,
	srv *Server,
	method, path, instanceID string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	switch value := body.(type) {
	case nil:
	case string:
		payload = []byte(value)
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		payload = encoded
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if instanceID != "" {
		req.Header.Set(InstanceIDHeader, instanceID)
	}
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	return rec
}

func TestWorkflowProcess(t *testing.T) {
	t.Run("process-1/reads_require_exact_instance_identity_and_reject_recycled_port", func(t *testing.T) {
		srv := newIdentityBoundProcessServer(t, "instance-a")
		start := processRequest(t, srv, http.MethodPost, "/api/v1/processes/start", process.StartProcessRequest{
			SessionID: "session-a", Kind: agentctltypes.ProcessKindCustom, Command: "sleep 120",
		})
		if start.Code != http.StatusOK {
			t.Fatalf("start status = %d (body %s)", start.Code, start.Body.String())
		}
		var started startProcessResponse
		if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil || started.Process == nil {
			t.Fatalf("decode start: %v (%s)", err, start.Body.String())
		}
		t.Cleanup(func() {
			_ = workflowProcessRequest(t, srv, http.MethodPost, "/api/v1/processes/stop", "instance-a",
				map[string]string{"process_id": started.Process.ID})
		})

		missing := workflowProcessRequest(t, srv, http.MethodGet, "/api/v1/processes/"+started.Process.ID, "", nil)
		if missing.Code != http.StatusForbidden {
			t.Fatalf("missing identity status = %d, want 403 (body %s)", missing.Code, missing.Body.String())
		}
		wrong := workflowProcessRequest(t, srv, http.MethodGet, "/api/v1/processes/"+started.Process.ID, "instance-b", nil)
		if wrong.Code != http.StatusNotFound || !strings.Contains(wrong.Body.String(), "recycled_port") {
			t.Fatalf("recycled instance status = %d (body %s), want 404 recycled_port", wrong.Code, wrong.Body.String())
		}

		recycledServer := newIdentityBoundProcessServer(t, "instance-b")
		recycled := workflowProcessRequest(t, recycledServer, http.MethodGet, "/api/v1/processes/"+started.Process.ID,
			"instance-a", nil)
		if recycled.Code != http.StatusNotFound {
			t.Fatalf("stale client on recycled port status = %d, want 404 (body %s)", recycled.Code, recycled.Body.String())
		}

		ok := workflowProcessRequest(t, srv, http.MethodGet, "/api/v1/processes/"+started.Process.ID, "instance-a", nil)
		if ok.Code != http.StatusOK {
			t.Fatalf("exact identity status = %d, want 200 (body %s)", ok.Code, ok.Body.String())
		}
		var info process.ProcessInfo
		if err := json.Unmarshal(ok.Body.Bytes(), &info); err != nil {
			t.Fatalf("decode process: %v", err)
		}
		if info.InstanceID != "instance-a" || info.LogRef == "" {
			t.Fatalf("observed process identity/log_ref = %q/%q", info.InstanceID, info.LogRef)
		}
	})

	t.Run("process-1/terminal_result_and_log_reference_survive_exit", func(t *testing.T) {
		srv := newIdentityBoundProcessServer(t, "instance-a")
		start := processRequest(t, srv, http.MethodPost, "/api/v1/processes/start", process.StartProcessRequest{
			SessionID: "session-a", Kind: agentctltypes.ProcessKindCustom, ScriptName: "harmless-test",
			Command: "printf 'exit-marker\\n'; exit 0",
		})
		var started startProcessResponse
		if err := json.Unmarshal(start.Body.Bytes(), &started); err != nil || started.Process == nil {
			t.Fatalf("decode start: %v (%s)", err, start.Body.String())
		}
		deadline := time.Now().Add(10 * time.Second)
		var info process.ProcessInfo
		for time.Now().Before(deadline) {
			rec := workflowProcessRequest(t, srv, http.MethodGet, "/api/v1/processes/"+started.Process.ID, "instance-a", nil)
			if rec.Code == http.StatusOK {
				if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
					t.Fatalf("decode process: %v", err)
				}
				if info.Status == agentctltypes.ProcessStatusExited {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		if info.Status != agentctltypes.ProcessStatusExited || info.ExitCode == nil || *info.ExitCode != 0 {
			t.Fatalf("terminal process = %+v, want exited 0", info)
		}
		if info.InstanceID != "instance-a" || info.LogRef == "" {
			t.Fatalf("terminal identity/log_ref = %q/%q", info.InstanceID, info.LogRef)
		}
		withOutput := workflowProcessRequest(t, srv, http.MethodGet,
			"/api/v1/processes/"+started.Process.ID+"?include_output=true", "instance-a", nil)
		var observed process.ProcessInfo
		if err := json.Unmarshal(withOutput.Body.Bytes(), &observed); err != nil {
			t.Fatalf("decode output: %v", err)
		}
		if !strings.Contains(processOutputText(observed), "exit-marker") {
			t.Fatalf("retained output = %q, want exit-marker", processOutputText(observed))
		}
	})

	t.Run("process-1/identity_advertises_process_observation_capability", func(t *testing.T) {
		srv := newIdentityBoundProcessServer(t, "instance-a")
		rec := processRequest(t, srv, http.MethodGet, "/identity", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("identity status = %d (body %s)", rec.Code, rec.Body.String())
		}
		var identity struct {
			Capabilities []string `json:"capabilities"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &identity); err != nil {
			t.Fatalf("decode identity: %v", err)
		}
		found := false
		for _, capability := range identity.Capabilities {
			if capability == agentctltypes.ProcessObservationCapability {
				found = true
			}
		}
		if !found {
			t.Fatalf("capabilities = %v, want %s", identity.Capabilities, agentctltypes.ProcessObservationCapability)
		}
	})
}
