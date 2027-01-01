package hostutility

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

func TestHostUtilityInstanceSurvivesRuntimeSuspension(t *testing.T) {
	for _, test := range []struct {
		name      string
		suspendOn string
		resume    bool
	}{
		{"suspended while the create request is in flight", "/api/v1/instances", true},
		{"suspended as the instance turns healthy", "/health", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			log := newTestLogger(t)
			var candidate *agentctlclient.RuntimeBindingCandidate
			var port int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == test.suspendOn && candidate.Suspend() && test.resume {
					time.AfterFunc(200*time.Millisecond, func() { candidate.Resume() })
				}
				if r.URL.Path == "/api/v1/instances" {
					w.WriteHeader(http.StatusCreated)
					_ = json.NewEncoder(w).Encode(agentctlclient.CreateInstanceResponse{ID: "utility", Port: port})
				}
			}))
			t.Cleanup(server.Close)
			var host string
			host, port = serverHostPort(t, server)
			owner := agentctlclient.NewRuntimeOwner(nil, log, "boot-one")
			t.Cleanup(owner.Stop)
			var err error
			if candidate, err = owner.PrepareBinding(); err != nil {
				t.Fatal(err)
			}
			if err := candidate.Configure(host, port, "secret", 1, nil); err != nil {
				t.Fatal(err)
			}
			if err := candidate.Commit(); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			manager := &Manager{runtimeOwner: owner, log: log, parentTmpDir: dir}

			inst, err := manager.createInstanceWithRequest(
				context.Background(), "codex-acp", filepath.Join(dir, "work"), nil)
			if err != nil {
				t.Fatalf("createInstanceWithRequest() = %v, want the created instance", err)
			}
			defer inst.client.Close()
			if inst.instanceID != "utility" || inst.runtimeEpoch != candidate.Epoch() {
				t.Fatalf("instance = %q at epoch %d", inst.instanceID, inst.runtimeEpoch)
			}
		})
	}
}
