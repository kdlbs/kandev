package kubernetes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

func TestSandboxProbeCleanupRecoversAcrossHandlerRestart(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		name := "owned probe"
		if foreign {
			name = "foreign replacement"
		}
		t.Run(name, func(t *testing.T) { testSandboxProbeRecovery(t, foreign) })
	}
}

func testSandboxProbeRecovery(t *testing.T, foreign bool) {
	t.Helper()
	var phase atomic.Int32
	probe := &sandboxProbeAPIFixture{deleted: make(chan metav1.DeleteOptions, 1)}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if phase.Load() == 0 {
			serveUnavailableProbe(t, probe, w, r, foreign)
			return
		}
		probe.serve(t, w, r)
	}))
	t.Cleanup(server.Close)
	client := &agentkubernetes.Client{RESTConfig: &rest.Config{Host: server.URL}}
	clients := func(agentkubernetes.ExecutorConfig) (*agentkubernetes.Client, error) { return client, nil }
	journalDir := t.TempDir()
	handler := NewHandler(nil, nil, clients)
	handler.probeCleanups = newSandboxProbeCleanupJournal(journalDir, clients, nil)
	config, err := agentkubernetes.ParseExecutorConfig(sandboxDiagnosticRequest().Config)
	require.NoError(t, err)
	profile, err := agentkubernetes.ParseProfileConfig(sandboxDiagnosticRequest().ProfileConfig)
	require.NoError(t, err)
	endpoint, err := client.SandboxClient()
	require.NoError(t, err)
	ctx := context.Background()
	source, err := agentkubernetes.ResolveSandboxSource(ctx, endpoint, config.Namespace, profile)
	require.NoError(t, err)
	require.ErrorContains(t, handler.runSandboxControllerProbe(ctx, client, endpoint, config, profile, source, &TestResult{}), "could not reconcile Sandbox probe")
	entries, err := os.ReadDir(journalDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	recovered := newSandboxProbeCleanupJournal(journalDir, clients, nil)
	retryAt := time.Now().Add(time.Hour)
	recovered.sweep(ctx, retryAt)
	entries, err = os.ReadDir(journalDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "unreadable probes must remain pending")
	phase.Store(1)
	recovered.sweep(ctx, retryAt)
	entries, err = os.ReadDir(journalDir)
	require.NoError(t, err)
	require.Empty(t, entries)
	if foreign {
		require.Empty(t, probe.deleted)
	} else {
		require.Len(t, probe.deleted, 1)
		require.EqualValues(t, "probe-uid", *(<-probe.deleted).Preconditions.UID)
	}
}

func serveUnavailableProbe(t *testing.T, probe *sandboxProbeAPIFixture, w http.ResponseWriter, r *http.Request, foreign bool) {
	t.Helper()
	status := metav1.Status{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"},
		Status:   metav1.StatusFailure, Reason: metav1.StatusReasonForbidden, Code: http.StatusForbidden,
	}
	if r.Method == http.MethodPost {
		probe.serve(t, httptest.NewRecorder(), r)
		if foreign {
			probe.mu.Lock()
			delete(probe.object["metadata"].(map[string]any), "annotations")
			probe.mu.Unlock()
		}
		status.Reason, status.Code = metav1.StatusReasonInternalError, http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(int(status.Code))
	if err := json.NewEncoder(w).Encode(status); err != nil {
		t.Error(err)
	}
}
