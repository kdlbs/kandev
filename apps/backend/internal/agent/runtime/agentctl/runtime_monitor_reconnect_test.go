package client

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/processidentity"
)

const (
	probeModeHealthy int32 = iota
	probeModeSilent
	probeModeForeign
	probeModeRejected
	probeModeChanged
	probeModeExited
)

var monitorTestIdentity = processidentity.Identity{PID: 41, GroupID: 41, SessionID: 41, BirthToken: "test:boot:41"}

type switchableProbe struct {
	mode  atomic.Int32
	calls atomic.Int32
}

func (probe *switchableProbe) transportError() error {
	if mode := probe.mode.Load(); mode == probeModeSilent || mode == probeModeExited {
		return errors.New("i/o timeout")
	}
	return nil
}

func (probe *switchableProbe) Health(context.Context) error {
	probe.calls.Add(1)
	return probe.transportError()
}

func (probe *switchableProbe) GetIdentity(context.Context) (*IdentityInfo, error) {
	identity := &IdentityInfo{ServerIdentity: "server-a"}
	if probe.mode.Load() == probeModeForeign {
		identity.ServerIdentity = "server-b"
	}
	return identity, probe.transportError()
}

func (probe *switchableProbe) GetServerDetails(context.Context) (*ServerDetails, error) {
	if probe.mode.Load() == probeModeRejected {
		return nil, ErrControlCredentialsRejected
	}
	reported := monitorTestIdentity
	if probe.mode.Load() == probeModeChanged {
		reported.BirthToken = "test:boot:99"
	}
	return &ServerDetails{ProcessIdentity: &reported}, probe.transportError()
}

func startSwitchableMonitor(t *testing.T, probe *switchableProbe) (*AdoptedRuntimeMonitor, chan RuntimeEvidence) {
	t.Helper()
	observed := make(chan RuntimeEvidence, 32)
	monitor := NewAdoptedRuntimeMonitor(probe, "server-a", monitorTestIdentity, time.Millisecond, time.Second, 2,
		func(processidentity.Identity) (processidentity.State, error) {
			if probe.mode.Load() == probeModeExited {
				return processidentity.StateExited, nil
			}
			return processidentity.StateAlive, nil
		},
		func(observation RuntimeObservation) { observed <- observation.Evidence })
	monitor.Start(context.Background())
	t.Cleanup(monitor.Stop)
	return monitor, observed
}

func expectEvidence(t *testing.T, observed <-chan RuntimeEvidence, want RuntimeEvidence) {
	t.Helper()
	select {
	case got := <-observed:
		if got != want {
			t.Fatalf("evidence = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("monitor never reported %q", want)
	}
}

func waitForProbes(t *testing.T, probe *switchableProbe, more int32) {
	t.Helper()
	target := probe.calls.Load() + more
	deadline := time.Now().Add(2 * time.Second)
	for probe.calls.Load() < target {
		if time.Now().After(deadline) {
			t.Fatalf("monitor stopped probing at %d calls, want %d", probe.calls.Load(), target)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestAdoptedRuntimeMonitorReportsRecoveryAfterLongOutage(t *testing.T) {
	probe := &switchableProbe{}
	probe.mode.Store(probeModeSilent)
	_, observed := startSwitchableMonitor(t, probe)

	expectEvidence(t, observed, RuntimeEvidenceTransportFailure)
	waitForProbes(t, probe, 9)
	probe.mode.Store(probeModeHealthy)
	expectEvidence(t, observed, RuntimeEvidenceHealthy)
}

func TestAdoptedRuntimeMonitorEndsOnTerminalEvidenceAfterOutage(t *testing.T) {
	for _, test := range []struct {
		name string
		mode int32
		want RuntimeEvidence
	}{
		{"foreign owner", probeModeForeign, RuntimeEvidenceForeignOwner},
		{"rejected credentials", probeModeRejected, RuntimeEvidenceCredentialsRejected},
		{"changed process identity", probeModeChanged, RuntimeEvidenceProcessChanged},
		{"proven exit", probeModeExited, RuntimeEvidenceProcessExited},
	} {
		t.Run(test.name, func(t *testing.T) {
			probe := &switchableProbe{}
			probe.mode.Store(probeModeSilent)
			monitor, observed := startSwitchableMonitor(t, probe)
			expectEvidence(t, observed, RuntimeEvidenceTransportFailure)

			probe.mode.Store(test.mode)
			expectEvidence(t, observed, test.want)
			monitor.wg.Wait()
			probe.mode.Store(probeModeHealthy)
			if len(observed) != 0 {
				t.Fatalf("monitor reported after terminal evidence: %q", <-observed)
			}
		})
	}
}

func TestAdoptedRuntimeMonitorStopsDuringOutage(t *testing.T) {
	probe := &switchableProbe{}
	probe.mode.Store(probeModeSilent)
	monitor, observed := startSwitchableMonitor(t, probe)
	expectEvidence(t, observed, RuntimeEvidenceTransportFailure)

	monitor.Stop()
	calls := probe.calls.Load()
	probe.mode.Store(probeModeHealthy)
	time.Sleep(20 * time.Millisecond)
	if got := probe.calls.Load(); got != calls {
		t.Fatalf("probes continued after Stop: %d -> %d", calls, got)
	}
	if len(observed) != 0 {
		t.Fatalf("shutdown emitted %q", <-observed)
	}
}
