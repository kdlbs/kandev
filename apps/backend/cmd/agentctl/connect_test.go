package main

import (
	"bytes"
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/remotemachines"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

type enrollmentServer struct {
	svc    *remotemachines.Service
	http   *httptest.Server
	link   remotemachines.CreatedLink
	claims atomic.Int32
}

func adminContext() context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
}

func newEnrollmentServer(t *testing.T) *enrollmentServer {
	t.Helper()
	conn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "machines.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = sqlDB.Close() })
	store, err := remotemachines.NewStore(sqlDB, make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	es := &enrollmentServer{svc: remotemachines.NewService(store, func(context.Context, string) (string, error) { return "", nil }, nil)}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if c.Request.URL.Path == wire.ClaimPath {
			es.claims.Add(1)
		}
	})
	remotemachines.RegisterPairingRoutes(router, es.svc)
	remotemachines.RegisterControlRoutes(router, es.svc)
	es.http = httptest.NewServer(router)
	t.Cleanup(func() {
		es.svc.Hub().CloseAll()
		es.http.Close()
	})
	es.link, err = es.svc.CreateLink(adminContext(), remotemachines.CreateLinkRequest{
		RequestID: uuid.NewString(), WorkspaceID: "ws", Label: "test", ExpiresInSeconds: 3600, Address: es.http.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func (es *enrollmentServer) machines(t *testing.T) []remotemachines.Machine {
	t.Helper()
	overview, err := es.svc.List(adminContext())
	if err != nil {
		t.Fatal(err)
	}
	return overview.Machines
}

func (es *enrollmentServer) waitForMachine(t *testing.T, state string) remotemachines.Machine {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, m := range es.machines(t) {
			if m.State == state {
				return m
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no machine reached %q: %+v", state, es.machines(t))
	return remotemachines.Machine{}
}

// syncBuffer collects helper output across goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) waitFor(t *testing.T, text string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(b.String(), text) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("output never contained %q:\n%s", text, b.String())
}

type helperRun struct {
	out    *syncBuffer
	cancel context.CancelFunc
	done   chan int
}

func startHelper(t *testing.T, es *enrollmentServer, input string) helperRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	run := helperRun{out: &syncBuffer{}, cancel: cancel, done: make(chan int, 1)}
	opts := connectOptions{
		linkURL: es.link.Link.PairingURL + wire.BootstrapPathPrefix + es.link.Link.Code, in: strings.NewReader(input), out: run.out,
		minBackoff: 10 * time.Millisecond, maxBackoff: 50 * time.Millisecond,
	}
	go func() { run.done <- runConnect(ctx, opts) }()
	t.Cleanup(cancel)
	return run
}

func (r helperRun) exitCode(t *testing.T) int {
	t.Helper()
	select {
	case code := <-r.done:
		return code
	case <-time.After(10 * time.Second):
		t.Fatalf("helper did not exit:\n%s", r.out.String())
		return -1
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.4
func TestConnectDeclineMakesNoRequest(t *testing.T) {
	es := newEnrollmentServer(t)
	run := startHelper(t, es, es.link.Secret+"\nn\n")
	if code := run.exitCode(t); code != 0 {
		t.Fatalf("decline exit = %d", code)
	}
	out := run.out.String()
	for _, want := range []string{es.http.URL, "Local account:", "Project:", "Fingerprint:   SHA256:", "privileges"} {
		if !strings.Contains(out, want) {
			t.Errorf("confirmation output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, es.link.Secret) {
		t.Fatal("helper echoed the secret")
	}
	if es.claims.Load() != 0 || len(es.machines(t)) != 0 {
		t.Fatal("declining must not contact the claim endpoint")
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.1 AC-EXECUTORS-MACHINE-ENROLL-006.3 AC-EXECUTORS-MACHINE-ENROLL-006.4
func TestConnectEnrollsReconnectsAndEnds(t *testing.T) {
	es := newEnrollmentServer(t)
	run := startHelper(t, es, strings.ToLower(es.link.Secret)+"\ny\n")
	pending := es.waitForMachine(t, remotemachines.StatusPending)
	run.out.waitFor(t, "Waiting for approval")
	run.out.waitFor(t, pending.Fingerprint)
	if _, err := es.svc.Decide(adminContext(), pending.ID, remotemachines.ActionApprove); err != nil {
		t.Fatal(err)
	}
	run.out.waitFor(t, "Connected")
	es.waitForMachine(t, remotemachines.StateOnline)

	// Dropping every connection stands in for a backend restart.
	es.svc.Hub().CloseAll()
	run.out.waitFor(t, "Reconnecting")
	es.waitForMachine(t, remotemachines.StateOnline)
	if n := len(es.machines(t)); n != 1 {
		t.Fatalf("reconnect created %d machines", n)
	}

	run.cancel()
	if code := run.exitCode(t); code != 0 {
		t.Fatalf("exit after interrupt = %d", code)
	}
	es.waitForMachine(t, remotemachines.StatusEnded)
}

func TestConnectExitsOnRevoke(t *testing.T) {
	es := newEnrollmentServer(t)
	run := startHelper(t, es, es.link.Secret+"\nyes\n")
	pending := es.waitForMachine(t, remotemachines.StatusPending)
	if _, err := es.svc.Decide(adminContext(), pending.ID, remotemachines.ActionApprove); err != nil {
		t.Fatal(err)
	}
	run.out.waitFor(t, "Connected")
	if _, err := es.svc.Decide(adminContext(), pending.ID, remotemachines.ActionRevoke); err != nil {
		t.Fatal(err)
	}
	if code := run.exitCode(t); code != 2 {
		t.Fatalf("revoked exit = %d\n%s", code, run.out.String())
	}
	run.out.waitFor(t, "revoked")
}

func TestConnectRejectedSecret(t *testing.T) {
	es := newEnrollmentServer(t)
	run := startHelper(t, es, "0000-0000-0000-0000\ny\n")
	if code := run.exitCode(t); code != 1 {
		t.Fatalf("rejected exit = %d", code)
	}
	if !strings.Contains(run.out.String(), "rejected") || len(es.machines(t)) != 0 {
		t.Fatalf("rejected claim output:\n%s", run.out.String())
	}
}

func TestConnectRefusesPublicHTTP(t *testing.T) {
	var out bytes.Buffer
	code := runConnect(context.Background(), connectOptions{linkURL: "http://kandev.example.com/m/k7dm2x", in: strings.NewReader(""), out: &out})
	if code != 1 || !strings.Contains(out.String(), "HTTPS") {
		t.Fatalf("public http exit = %d: %s", code, out.String())
	}
}
