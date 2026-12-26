//go:build !windows

package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	agentctlclient "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/agentctl/launcher"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/ownershipproof"
	"github.com/kandev/kandev/internal/common/processidentity"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	serverHealthy int32 = iota
	serverSilent
	serverForeign
	serverRejecting
	serverOtherProcess
	// serverImpostor repeats every value the real server reports but does
	// not hold the credential.
	serverImpostor
	// serverUnproving answers everything except ownership challenges.
	serverUnproving
)

// reconnectControlServer is a control server whose answers can be switched to
// silence or to another owner while it keeps counting ownership claims. It
// still answers ownership challenges while silent.
type reconnectControlServer struct {
	*httptest.Server
	mode          atomic.Int32
	claims        atomic.Int64
	probes        atomic.Int64
	proofRequests atomic.Int64
	// rotated and confirmed track which credentials the server can prove.
	rotated   atomic.Bool
	confirmed atomic.Bool
	identity  processidentity.Identity
	other     processidentity.Identity
}

func (s *reconnectControlServer) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api/v1/ownership/claim" {
		s.claims.Add(1)
	}
	if r.URL.Path == "/identity" {
		s.probes.Add(1)
	}
	mode := s.mode.Load()
	if mode == serverSilent && r.URL.Path != "/ownership/prove" {
		// Claims fail at once so the renewer can show that it keeps trying.
		if r.URL.Path == "/api/v1/ownership/claim" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		<-r.Context().Done()
		return
	}
	switch r.URL.Path {
	case "/health":
		w.WriteHeader(http.StatusOK)
	case "/identity":
		serverIdentity := "reconnect-identity"
		if mode == serverForeign {
			serverIdentity = "another-identity"
		}
		_ = json.NewEncoder(w).Encode(agentctlclient.IdentityInfo{
			ServerIdentity: serverIdentity, Capabilities: lifecycle.RequiredSurvivalCapabilities, UnownedPeriodMS: 200,
		})
	case "/ownership/prove":
		s.proofRequests.Add(1)
		if mode == serverUnproving {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var req struct {
			Challenge string `json:"challenge"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		_ = json.NewEncoder(w).Encode(map[string][]string{"proofs": s.proofs(mode, req.Challenge)})
	case "/api/v1/ownership/details":
		if mode == serverRejecting {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		identity := s.identity
		if mode == serverOtherProcess {
			identity = s.other
		}
		_ = json.NewEncoder(w).Encode(agentctlclient.ServerDetails{
			HomeDir: lifetimeTestHomeDir, ProcessIdentity: &identity,
		})
	case "/api/v1/ownership/rotate":
		s.rotated.Store(true)
		_ = json.NewEncoder(w).Encode(agentctlclient.CredentialRotationResult{RotationID: 1, Credential: "rotated-credential"})
	case "/api/v1/ownership/confirm":
		s.confirmed.Store(true)
		w.WriteHeader(http.StatusOK)
	case "/api/v1/ownership/claim":
		if mode == serverRejecting {
			w.WriteHeader(http.StatusUnauthorized)
		}
	default:
		http.NotFound(w, r)
	}
}

func (s *reconnectControlServer) proofs(mode int32, challenge string) []string {
	var credentials []string
	switch {
	case mode == serverImpostor:
		credentials = []string{"guessed-credential"}
	case s.confirmed.Load():
		credentials = []string{"rotated-credential"}
	case s.rotated.Load():
		credentials = []string{"rotated-credential", "bootstrap-credential"}
	default:
		credentials = []string{"bootstrap-credential"}
	}
	proofs := make([]string, len(credentials))
	for i, credential := range credentials {
		proofs[i] = ownershipproof.Derive(credential, challenge, lifetimeTestHomeDir)
	}
	return proofs
}

// startOwnedSleeper starts a session leader that stands in for agentctl.
func startOwnedSleeper(t *testing.T) (processidentity.Identity, func()) {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start process: %v", err)
	}
	var reaped atomic.Bool
	stop := func() {
		if reaped.CompareAndSwap(false, true) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}
	t.Cleanup(stop)
	identity, err := processidentity.Capture(cmd.Process.Pid)
	if err != nil {
		t.Skipf("process identity unavailable: %v", err)
	}
	return identity, stop
}

type runtimeLoss struct {
	reason        string
	safeToReplace bool
}

type adoptedRuntime struct {
	server       *reconnectControlServer
	availability *agentctlclient.Availability
	losses       chan runtimeLoss
	stopServer   func()
	cleanup      func() error
}

// reconnectFixture is an adoptable control server with the records a restarted
// backend would hold for it.
type reconnectFixture struct {
	server     *reconnectControlServer
	stopServer func()
	store      *fakeControlServerStore
	secrets    secrets.SecretStore
	cfg        *config.Config
}

func newReconnectFixture(t *testing.T) *reconnectFixture {
	t.Helper()
	shortenLoopIntervals(t)
	// A missed adoption must not fall through to launching a real agentctl.
	previousStart := startManagedAgentctl
	startManagedAgentctl = func(context.Context, launcher.Config, *logger.Logger) (managedAgentctl, func() error, error) {
		return nil, nil, errors.New("adoption test must not launch agentctl")
	}
	t.Cleanup(func() { startManagedAgentctl = previousStart })
	identity, stopServer := startOwnedSleeper(t)
	other, _ := startOwnedSleeper(t)
	server := &reconnectControlServer{identity: identity, other: other}
	server.Server = httptest.NewServer(http.HandlerFunc(server.serve))
	t.Cleanup(server.Close)

	secretStore := newIDGeneratingSecretStore()
	seed := secrets.SecretWithValue{Value: "bootstrap-credential"}
	seed.Name = "seed"
	if err := secretStore.Create(context.Background(), &seed); err != nil {
		t.Fatalf("seed secret: %v", err)
	}
	store := &fakeControlServerStore{record: &models.ControlServerRecord{
		Endpoint: server.Listener.Addr().String(), ServerIdentity: "reconnect-identity",
		CredentialSecretID: seed.ID, ProcessIdentity: identity,
	}}
	cfg := &config.Config{}
	cfg.HomeDir = lifetimeTestHomeDir
	cfg.Features.AgentSurvival = true
	cfg.Agentctl.RecoveryReadTimeout = 250 * time.Millisecond
	cfg.Agentctl.RecoveryReadRetries = 1

	return &reconnectFixture{
		server: server, stopServer: stopServer, store: store, secrets: secretStore, cfg: cfg,
	}
}

func adoptReconnectRuntime(t *testing.T) *adoptedRuntime {
	t.Helper()
	fixture := newReconnectFixture(t)
	server := fixture.server
	log := newSurvivalTestLogger(t)
	runtime := &adoptedRuntime{
		server: server, availability: agentctlclient.NewAvailability(nil, log),
		losses: make(chan runtimeLoss, 4), stopServer: fixture.stopServer,
	}
	t.Cleanup(runtime.availability.Stop)
	result, err := provideAgentctlLauncher(context.Background(), fixture.cfg, log, runtime.availability,
		fixture.store, fixture.secrets, agentctlProvisionOptions{
			onRuntimeLoss: func(_ uint64, reason string, safe bool) { runtime.losses <- runtimeLoss{reason, safe} },
		})
	if result != nil && result.cleanup != nil {
		t.Cleanup(func() { _ = result.cleanup() })
	}
	if err != nil || result == nil || !result.adopted {
		t.Fatalf("provideAgentctlLauncher = %+v, %v; want an adopted result", result, err)
	}
	runtime.cleanup = result.cleanup
	return runtime
}

func (r *adoptedRuntime) waitForStatus(t *testing.T, status string) agentctlclient.AvailabilitySnapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		snapshot, _ := r.availability.Snapshot()
		if snapshot.Status == status {
			return snapshot
		}
		if time.Now().After(deadline) {
			t.Fatalf("runtime status = %q, want %q", snapshot.Status, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (r *adoptedRuntime) silence(t *testing.T) {
	t.Helper()
	r.server.mode.Store(serverSilent)
	r.waitForStatus(t, agentctlclient.AvailabilityStatusUnavailable)
}

func (r *adoptedRuntime) expectNoLoss(t *testing.T) {
	t.Helper()
	select {
	case loss := <-r.losses:
		t.Fatalf("live server reported as lost: %+v", loss)
	default:
	}
}

func TestAdoptedRuntimeReconnectsAfterOutageLongerThanRetryWindow(t *testing.T) {
	runtime := adoptReconnectRuntime(t)
	before, _ := runtime.availability.Snapshot()
	lease, err := runtime.availability.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	control := lease.NewControlClient(newSurvivalTestLogger(t))

	runtime.silence(t)
	waitForCount(t, &runtime.server.claims, runtime.server.claims.Load()+4, "ownership claims during the outage")
	if snapshot, _ := runtime.availability.Snapshot(); snapshot.Reason != agentctlclient.AvailabilityReasonOwnershipUnverified {
		t.Fatalf("outage snapshot = %+v", snapshot)
	}
	runtime.expectNoLoss(t)

	runtime.server.mode.Store(serverHealthy)
	after := runtime.waitForStatus(t, agentctlclient.AvailabilityStatusAvailable)
	if after.RuntimeEpoch != before.RuntimeEpoch {
		t.Fatalf("epoch = %d, want the original %d", after.RuntimeEpoch, before.RuntimeEpoch)
	}
	if err := lease.CheckCurrent(); err != nil {
		t.Fatalf("lease taken before the outage: %v", err)
	}
	if err := control.Health(context.Background()); err != nil {
		t.Fatalf("client built before the outage: %v", err)
	}
	runtime.expectNoLoss(t)
}

func TestAdoptedRuntimeNeverReconnectsAfterRefusal(t *testing.T) {
	for _, test := range []struct {
		name string
		mode int32
	}{
		{"foreign owner", serverForeign},
		{"rejected credentials", serverRejecting},
		{"changed process identity", serverOtherProcess},
		{"echoing peer without the credential", serverImpostor},
	} {
		t.Run(test.name, func(t *testing.T) {
			runtime := adoptReconnectRuntime(t)
			runtime.silence(t)
			runtime.expectNoLoss(t)

			runtime.server.mode.Store(test.mode)
			select {
			case loss := <-runtime.losses:
				if loss != (runtimeLoss{reason: agentctlclient.AvailabilityReasonOwnershipUnverified}) {
					t.Fatalf("loss = %+v, want a blocked ownership loss", loss)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("refusal was never reported")
			}
			runtime.server.mode.Store(serverHealthy)
			expectCountStops(t, &runtime.server.claims, "ownership claims")
			if snapshot, _ := runtime.availability.Snapshot(); snapshot.Status != agentctlclient.AvailabilityStatusUnavailable {
				t.Fatalf("refused runtime became %q", snapshot.Status)
			}
			for _, identity := range []processidentity.Identity{runtime.server.identity, runtime.server.other} {
				if state, err := processidentity.Inspect(identity); err != nil || state != processidentity.StateAlive {
					t.Fatalf("process %d state = %v, %v; want alive", identity.PID, state, err)
				}
			}
		})
	}
}

func TestAdoptedRuntimeProvenExitAfterOutageIsReplaceable(t *testing.T) {
	runtime := adoptReconnectRuntime(t)
	runtime.silence(t)
	runtime.expectNoLoss(t)

	runtime.stopServer()
	select {
	case loss := <-runtime.losses:
		if loss != (runtimeLoss{reason: agentctlclient.AvailabilityReasonAgentctlExited, safeToReplace: true}) {
			t.Fatalf("loss = %+v, want a safely replaceable exit", loss)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("exit was never reported")
	}
	expectCountStops(t, &runtime.server.claims, "ownership claims")
}

func TestAdoptedRuntimeExitIsNotMaskedByAnsweringEndpoint(t *testing.T) {
	runtime := adoptReconnectRuntime(t)
	// The endpoint keeps repeating the dead process's answers.
	runtime.stopServer()
	select {
	case loss := <-runtime.losses:
		if loss != (runtimeLoss{reason: agentctlclient.AvailabilityReasonAgentctlExited, safeToReplace: true}) {
			t.Fatalf("loss = %+v, want a safely replaceable exit", loss)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("exit was never reported")
	}
}

func TestAdoptedRuntimeShutdownDuringOutageStopsLoops(t *testing.T) {
	runtime := adoptReconnectRuntime(t)
	runtime.silence(t)

	if err := runtime.cleanup(); err != nil {
		t.Fatalf("cleanup() = %v", err)
	}
	// A silent server never sees an identity probe, so let a leaked monitor
	// reach one.
	runtime.server.mode.Store(serverHealthy)
	expectCountStops(t, &runtime.server.claims, "ownership claims")
	expectCountStops(t, &runtime.server.probes, "monitor probes")
	runtime.expectNoLoss(t)
}

// Renewal is driven without the monitor, so nothing but the renewer's own
// challenge can keep the credential away from the peer.
func TestAdoptedOwnershipRenewalProvesTheServerBeforeEveryClaim(t *testing.T) {
	fixture := newReconnectFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result, _ := adoptSurvivingAgentctl(ctx, ctx, fixture.cfg, newSurvivalTestLogger(t),
		fixture.store, fixture.secrets)
	if result == nil || result.stopRenewal == nil {
		t.Fatalf("adoptSurvivingAgentctl() = %+v, want a renewing result", result)
	}
	defer result.stopRenewal()
	server := fixture.server
	waitForCount(t, &server.claims, 2, "ownership claims")

	server.mode.Store(serverImpostor)
	// The second challenge after the switch follows any claim already in flight.
	waitForCount(t, &server.proofRequests, server.proofRequests.Load()+2, "ownership challenges")
	settled := server.claims.Load()
	waitForCount(t, &server.proofRequests, server.proofRequests.Load()+4, "ownership challenges")
	if got := server.claims.Load(); got != settled {
		t.Fatalf("claims to an unproven peer: %d -> %d", settled, got)
	}
}

func TestAdoptedRuntimeUnansweredChallengeIsNotARefusal(t *testing.T) {
	runtime := adoptReconnectRuntime(t)
	before, _ := runtime.availability.Snapshot()

	runtime.server.mode.Store(serverUnproving)
	runtime.waitForStatus(t, agentctlclient.AvailabilityStatusUnavailable)
	waitForCount(t, &runtime.server.proofRequests, runtime.server.proofRequests.Load()+6, "ownership challenges")
	runtime.expectNoLoss(t)

	runtime.server.mode.Store(serverHealthy)
	after := runtime.waitForStatus(t, agentctlclient.AvailabilityStatusAvailable)
	if after.RuntimeEpoch != before.RuntimeEpoch {
		t.Fatalf("epoch = %d, want the original %d", after.RuntimeEpoch, before.RuntimeEpoch)
	}
	runtime.expectNoLoss(t)
}
