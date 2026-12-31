package backendapp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/loginpty"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"go.uber.org/goleak"
	"go.uber.org/zap"
)

func TestBuildHTTPServerAbortsWhenInterlockTokenGenerationFails(t *testing.T) {
	wantErr := errors.New("entropy unavailable")
	original := newInterimSettingsInterlockToken
	newInterimSettingsInterlockToken = func() (string, error) { return "", wantErr }
	t.Cleanup(func() { newInterimSettingsInterlockToken = original })

	server, err := buildHTTPServer(
		context.Background(), &config.Config{}, testLogger(t),
		nil, // gateway
		nil, // repositories
		nil, // services
		nil, // agent settings controller
		nil, // lifecycle manager
		nil, // event bus
		nil, // orchestrator
		nil, // notification controller
		nil, // runtime update notifier
		nil, // message creator
		nil, // agent registry
		nil, // host utility manager
		nil, // add cleanup
		nil, // add restore cleanup
		nil, // repository cloner
		nil, // system service
		nil, // workspace restorer
		nil, // temporary artifacts
		nil, // database pool
		nil, // runtime availability
		nil, // runtime update hooks
		nil, // SSH reachability poller
		nil, // startup reporter
	)
	if !errors.Is(err, wantErr) {
		t.Fatalf("buildHTTPServer error = %v, want %v", err, wantErr)
	}
	if server != nil {
		t.Fatal("buildHTTPServer returned a server after token generation failed")
	}
}

func TestBuildHTTPServerRejectsMalformedPreviewOrigin(t *testing.T) {
	t.Setenv(previewPublicOriginEnv, "http://preview.example")

	server, err := buildHTTPServer(
		context.Background(), &config.Config{}, testLogger(t),
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	if err == nil {
		t.Fatal("buildHTTPServer() error = nil, want invalid preview origin")
	}
	if !strings.Contains(err.Error(), previewPublicOriginEnv) {
		t.Fatalf("buildHTTPServer() error = %v, want %s context", err, previewPublicOriginEnv)
	}
	if server != nil {
		t.Fatal("buildHTTPServer() returned a server for a malformed preview origin")
	}
}

func TestBuildLoginPTYServicesRegistersStopAllCleanup(t *testing.T) {
	var cleanups []func() error
	loginMgr, _ := buildLoginPTYServices(testLogger(t), nil, nil, nil, func(fn func() error) {
		cleanups = append(cleanups, fn)
	})
	if len(cleanups) != 1 {
		t.Fatalf("cleanup count = %d, want 1", len(cleanups))
	}

	sess, err := loginMgr.StartWithKey("_host_shell:tab-a", loginpty.HostShellAgentID, []string{"sh", "-c", "sleep 1"}, 80, 24)
	if err != nil {
		t.Fatalf("StartWithKey: %v", err)
	}
	t.Cleanup(func() { _ = loginMgr.StopAll() })
	if err := cleanups[0](); err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if loginMgr.GetByID(sess.ID) != nil {
		t.Fatal("cleanup returned before login session stopped")
	}
	if err := cleanups[0](); err != nil {
		t.Fatalf("second cleanup: %v", err)
	}
}

type loginExitRecorder struct{ refreshed chan string }

func (r *loginExitRecorder) InvalidateDiscoveryCache() {}

func (r *loginExitRecorder) RefreshAgentStatusAfterLogin(agentID string) { r.refreshed <- agentID }

func TestBuildLoginPTYServicesRefreshesStatusOnExit(t *testing.T) {
	recorder := &loginExitRecorder{refreshed: make(chan string, 1)}
	loginMgr, _ := buildLoginPTYServices(testLogger(t), nil, nil, recorder, nil)
	t.Cleanup(func() { _ = loginMgr.StopAll() })

	// Dismissing the dialog stops a still-running session.
	sess, err := loginMgr.Start("grok-acp", []string{"sh", "-c", "sleep 30"}, 80, 24)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := loginMgr.StopSession(sess.ID); err != nil {
		t.Fatalf("StopSession: %v", err)
	}

	select {
	case got := <-recorder.refreshed:
		if got != "grok-acp" {
			t.Fatalf("refreshed %q, want grok-acp", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login exit did not refresh agent status")
	}
}

func TestBuildLoginPTYServicesToleratesNilController(t *testing.T) {
	var controller *agentsettingscontroller.Controller
	loginMgr, _ := buildLoginPTYServices(testLogger(t), nil, nil, controller, nil)

	sess, err := loginMgr.Start("grok-acp", []string{"sh", "-c", "sleep 30"}, 80, 24)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := loginMgr.StopSession(sess.ID); err != nil {
		t.Fatalf("StopSession: %v", err)
	}
	// Waits for session cleanup, which runs the exit callback.
	if err := loginMgr.StopAll(); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
}

func testLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	return log
}

// freePort grabs a currently-free TCP port on loopback and releases it. There
// is an inherent race between release and re-bind, but it is acceptable for
// tests and keeps the shared-port multi-listener scenarios simple.
func freePort(t *testing.T) int {
	t.Helper()
	ln := listenOnFreePort(t)
	port := listenerPort(t, ln)
	if err := ln.Close(); err != nil {
		t.Fatalf("close temp listener: %v", err)
	}
	return port
}

// requireLoopbackAlias skips the test when host cannot be bound. Linux treats
// all of 127.0.0.0/8 as loopback, but macOS only configures 127.0.0.1 by
// default, so multi-loopback binding tests are unrunnable there without an
// explicit lo0 alias.
func requireLoopbackAlias(t *testing.T, host string) {
	t.Helper()
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Skipf("loopback alias %s not available on this host: %v", host, err)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("close loopback probe listener: %v", err)
	}
}

func noContentServer() *http.Server {
	return &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	}
}

// getStatus dials host:port over HTTP and returns the status code. Keep-alives
// are disabled so no idle client connection lingers for goleak to flag.
func getStatus(host string, port int) (int, error) {
	url := fmt.Sprintf("http://%s/", net.JoinHostPort(host, fmt.Sprint(port)))
	client := &http.Client{
		Timeout:   500 * time.Millisecond,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Get(url)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode, nil
}

// waitForStatus polls host:port until it returns wantStatus or the deadline
// expires.
func waitForStatus(t *testing.T, host string, port, wantStatus int, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		if got, err := getStatus(host, port); err == nil && got == wantStatus {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("address %s:%d never returned %d within %s", host, port, wantStatus, within)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// shutdown stops the retry loop and the shared server, then verifies no
// goroutines leaked. Registered first via t.Cleanup so it runs last.
func shutdown(t *testing.T, listeners *serverListeners, server *http.Server) {
	t.Helper()
	if listeners != nil {
		listeners.Stop()
	}
	if server != nil {
		if err := server.Shutdown(context.Background()); err != nil {
			t.Errorf("server.Shutdown: %v", err)
		}
	}
	goleak.VerifyNone(t)
}

const freePortBindAttempts = 10

// startAllHTTPServersOnFreePort allocates an ephemeral port and starts one
// listener per host, retrying if another process claims the port between
// allocation and bind. Tests run on shared hosts, so a single probe port can
// be taken in that window without indicating a product failure.
func startAllHTTPServersOnFreePort(
	t *testing.T, hosts []string, log *logger.Logger,
) (*serverListeners, *http.Server, int) {
	t.Helper()
	for attempt := 0; attempt < freePortBindAttempts; attempt++ {
		port := freePort(t)
		server := noContentServer()
		listeners, ok := startHTTPServers(server, hosts, port, log)
		if ok && len(listeners.boundAddrs()) == len(hosts) {
			return listeners, server, port
		}
		if listeners != nil {
			listeners.Stop()
		}
		_ = server.Shutdown(context.Background())
	}
	t.Fatalf("could not bind %v on a free port after %d attempts", hosts, freePortBindAttempts)
	return nil, nil, 0
}

func TestStartHTTPServersMultipleLoopbackAddresses(t *testing.T) {
	requireLoopbackAlias(t, "127.0.0.2")
	log := testLogger(t)
	listeners, server, port := startAllHTTPServersOnFreePort(
		t, []string{"127.0.0.1", "127.0.0.2"}, log,
	)
	defer shutdown(t, listeners, server)

	for _, host := range []string{"127.0.0.1", "127.0.0.2"} {
		got, err := getStatus(host, port)
		if err != nil {
			t.Fatalf("GET %s:%d: %v", host, port, err)
		}
		if got != http.StatusNoContent {
			t.Fatalf("GET %s:%d status = %d, want %d", host, port, got, http.StatusNoContent)
		}
	}
}

func TestStartHTTPServersAllFailIsFatal(t *testing.T) {
	defer goleak.VerifyNone(t)
	log := testLogger(t)

	// Occupy the port on 127.0.0.1 so the only requested bind fails.
	blocker := listenOnFreePort(t)
	t.Cleanup(func() { _ = blocker.Close() })
	port := listenerPort(t, blocker)

	server := noContentServer()
	listeners, ok := startHTTPServers(server, []string{"127.0.0.1"}, port, log)
	if ok {
		listeners.Stop()
		_ = server.Shutdown(context.Background())
		t.Fatal("startHTTPServers returned ok when every bind failed; want fatal")
	}
	if listeners != nil {
		t.Fatalf("startHTTPServers returned non-nil manager on all-fail: %v", listeners)
	}
}

func listenerAttemptsFailed(listeners *serverListeners, blocker net.Listener) bool {
	return listeners == nil || blocker == nil
}

func TestStartHTTPServersPartialFailSelfHeals(t *testing.T) {
	requireLoopbackAlias(t, "127.0.0.2")
	defer goleak.VerifyNone(t)

	// Shorten the retry cadence for the test and restore it after.
	prev := serverBindRetryInterval
	serverBindRetryInterval = 15 * time.Millisecond
	t.Cleanup(func() { serverBindRetryInterval = prev })

	log := testLogger(t)

	// Block 127.0.0.2:port so its initial bind fails; 127.0.0.1 succeeds.
	var blocker net.Listener
	var server *http.Server
	var listeners *serverListeners
	var port int
	for attempt := 0; attempt < freePortBindAttempts; attempt++ {
		port = freePort(t)
		bound, err := net.Listen("tcp", net.JoinHostPort("127.0.0.2", fmt.Sprint(port)))
		if err != nil {
			continue
		}
		blocker = bound
		server = noContentServer()
		var ok bool
		listeners, ok = startHTTPServers(server, []string{"127.0.0.1", "127.0.0.2"}, port, log)
		if ok && len(listeners.boundAddrs()) == 1 &&
			strings.HasPrefix(listeners.boundAddrs()[0], "127.0.0.1:") {
			break
		}
		if listeners != nil {
			listeners.Stop()
		}
		_ = server.Shutdown(context.Background())
		listeners = nil
		server = nil
		blocker = nil
		_ = bound.Close()
	}
	if listenerAttemptsFailed(listeners, blocker) {
		t.Fatalf("could not prepare partial loopback bind after %d attempts", freePortBindAttempts)
	}
	t.Cleanup(func() { _ = blocker.Close() })
	defer shutdown(t, listeners, server)

	// The bound address serves immediately.
	if got, err := getStatus("127.0.0.1", port); err != nil || got != http.StatusNoContent {
		t.Fatalf("GET 127.0.0.1:%d = %d (err %v), want %d", port, got, err, http.StatusNoContent)
	}

	// Release the blocked address; the background retry should bind it.
	if err := blocker.Close(); err != nil {
		t.Fatalf("release blocker: %v", err)
	}
	waitForStatus(t, "127.0.0.2", port, http.StatusNoContent, 2*time.Second)
}

func TestServerListenersStopClosesListenersAndDrains(t *testing.T) {
	defer goleak.VerifyNone(t)

	log := testLogger(t)
	listeners, server, port := startAllHTTPServersOnFreePort(
		t, []string{"127.0.0.1", "127.0.0.2"}, log,
	)
	waitForStatus(t, "127.0.0.1", port, http.StatusNoContent, time.Second)

	listeners.Stop()
	// Stop is idempotent.
	listeners.Stop()
	if err := server.Shutdown(context.Background()); err != nil {
		t.Fatalf("server.Shutdown: %v", err)
	}

	// After shutdown, both listeners are closed.
	if _, err := getStatus("127.0.0.1", port); err == nil {
		t.Fatal("expected connection failure on 127.0.0.1 after shutdown")
	}
	if _, err := getStatus("127.0.0.2", port); err == nil {
		t.Fatal("expected connection failure on 127.0.0.2 after shutdown")
	}
}
