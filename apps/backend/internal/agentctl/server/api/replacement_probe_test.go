package api

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type replacementProbeAdapter struct {
	adapter.AgentAdapter
	sessionID     string
	turnStart     time.Time
	providerStart time.Time
}

func (a *replacementProbeAdapter) GetSessionID() string { return a.sessionID }

func (a *replacementProbeAdapter) RecordedTurnStart(string) (time.Time, bool) {
	return a.turnStart, !a.turnStart.IsZero()
}

func (a *replacementProbeAdapter) RecordedProviderSettlementStart(string) (time.Time, bool) {
	return a.providerStart, !a.providerStart.IsZero()
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestHandleAgentStreamRequestDispatchesReplacementProbe(t *testing.T) {
	server := newTestServer(t)
	request, err := ws.NewRequest("replacement-probe", "agent.replacement.probe", map[string]string{
		"session_id": "session-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	response := server.handleAgentStreamRequest(context.Background(), request)

	if response.Type != ws.MessageTypeError {
		t.Fatalf("response type = %q, want error without a running adapter", response.Type)
	}
	var payload ws.ErrorPayload
	if err := response.ParsePayload(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Code == ws.ErrorCodeUnknownAction {
		t.Fatalf("replacement probe was not dispatched: %#v", payload)
	}
	if payload.Message != "agent not running" {
		t.Fatalf("response message = %q, want the replacement probe handler result", payload.Message)
	}
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestReplacementProbeCoversEarlierTurns(t *testing.T) {
	server := newProviderReplacementServer(t)
	if !shared.ProviderWorkloadProbeSupported() {
		t.Skip("provider workload evidence is unavailable on this platform")
	}

	releasePath := filepath.Join(t.TempDir(), "release-workload")
	workload := exec.Command(os.Args[0], "-test.run=^TestReplacementProbeWorkloadPeer$")
	workload.Env = append(os.Environ(),
		"KANDEV_TEST_REPLACEMENT_PROBE_WAIT_FILE="+releasePath,
		"KANDEV_PROVIDER_WORKLOAD_ID="+server.procMgr.ProcessManagerID(),
		"KANDEV_SESSION_ID=session",
	)
	if err := workload.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if workload.Process != nil {
			_ = workload.Process.Kill()
			_ = workload.Wait()
		}
	})

	providerStart := time.Now().Add(-time.Second)
	currentTurnStart := time.Now().Add(time.Second)
	server.procMgr.SetAdapterForTest(&replacementProbeAdapter{
		AgentAdapter:  server.procMgr.GetAdapter(),
		sessionID:     "native-session",
		turnStart:     currentTurnStart,
		providerStart: providerStart,
	})
	server.cfg.SessionID = "session"

	oldProbe, _ := ws.NewRequest("old-probe", "agent.background.probe", map[string]string{"session_id": "session"})
	assertBackgroundProbeResult(t, server.handleWSBackgroundProbe(context.Background(), oldProbe), "settled")

	replacementProbe, _ := ws.NewRequest("replacement-probe", "agent.replacement.probe", map[string]string{"session_id": "session"})
	assertBackgroundProbeResult(t, server.handleWSReplacementProbe(context.Background(), replacementProbe), "live")

	if err := os.WriteFile(releasePath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := workload.Wait(); err != nil {
		t.Fatalf("workload exit: %v", err)
	}
	replacementProbe, _ = ws.NewRequest("settled-probe", "agent.replacement.probe", map[string]string{"session_id": "session"})
	assertBackgroundProbeResult(t, server.handleWSReplacementProbe(context.Background(), replacementProbe), "settled")
}

func TestReplacementProbeMissingBaselineIsUnknown(t *testing.T) {
	server := newProviderReplacementServer(t)
	server.cfg.SessionID = "session"
	server.procMgr.SetAdapterForTest(&replacementProbeAdapter{
		AgentAdapter: server.procMgr.GetAdapter(),
		sessionID:    "native-session",
	})
	request, _ := ws.NewRequest("missing-baseline", "agent.replacement.probe", map[string]string{"session_id": "session"})
	assertBackgroundProbeResult(t, server.handleWSReplacementProbe(context.Background(), request), "unknown")
}

func TestReplacementProbeErrorIsUnknown(t *testing.T) {
	server := newProviderReplacementServer(t)
	server.cfg.SessionID = "session"
	server.procMgr.SetAdapterForTest(&replacementProbeAdapter{
		AgentAdapter:  server.procMgr.GetAdapter(),
		sessionID:     "native-session",
		providerStart: time.Now().Add(-time.Second),
	})
	previousProbe := probeReplacementBackgroundWorkloads
	probeReplacementBackgroundWorkloads = func(*process.Manager, time.Time) (probe.Result, error) {
		return probe.ResultUnknown, errors.New("process evidence unavailable")
	}
	t.Cleanup(func() { probeReplacementBackgroundWorkloads = previousProbe })

	request, _ := ws.NewRequest("probe-error", "agent.replacement.probe", map[string]string{"session_id": "session"})
	assertBackgroundProbeResult(t, server.handleWSReplacementProbe(context.Background(), request), "unknown")
}

type pendingWorkReplacementAdapter struct {
	replacementProbeAdapter
	busyChecks int
}

func (a *pendingWorkReplacementAdapter) ProviderMCPReplacementSupported() bool { return true }

func (a *pendingWorkReplacementAdapter) ProviderMCPReplacementReady(context.Context) error {
	if a.busyChecks == 0 {
		return nil
	}
	a.busyChecks--
	return errors.New("provider work is active")
}

func TestReplacementProbeIncludesAdapterPendingWork(t *testing.T) {
	previousProbe := probeReplacementBackgroundWorkloads
	probeReplacementBackgroundWorkloads = func(*process.Manager, time.Time) (probe.Result, error) {
		return probe.ResultSettled, nil
	}
	t.Cleanup(func() { probeReplacementBackgroundWorkloads = previousProbe })
	for _, tc := range []struct {
		name       string
		busyChecks int
		want       string
	}{
		{name: "scheduled wakeup without a process", busyChecks: 1 << 20, want: "live"},
		{name: "prompt cleanup finishes", busyChecks: 1, want: "settled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newProviderReplacementServer(t)
			server.cfg.SessionID = "session"
			server.procMgr.SetAdapterForTest(&pendingWorkReplacementAdapter{
				replacementProbeAdapter: replacementProbeAdapter{
					AgentAdapter:  server.procMgr.GetAdapter(),
					sessionID:     "native-session",
					providerStart: time.Now().Add(-time.Second),
				},
				busyChecks: tc.busyChecks,
			})
			request, _ := ws.NewRequest("pending-work", "agent.replacement.probe", map[string]string{"session_id": "session"})
			assertBackgroundProbeResult(t, server.handleWSReplacementProbe(context.Background(), request), tc.want)
		})
	}
}

func TestReplacementProbeWorkloadPeer(t *testing.T) {
	releasePath := os.Getenv("KANDEV_TEST_REPLACEMENT_PROBE_WAIT_FILE")
	if releasePath == "" {
		return
	}
	for {
		if _, err := os.Stat(releasePath); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}
