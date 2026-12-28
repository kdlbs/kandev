package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/remotemachines"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

const wrongSecret = "wrong-wrong-wrong-wrong"

// startTerminalHelper answers each secret prompt with the next secret, and the
// confirmation once, as a person at a terminal would.
func startTerminalHelper(t *testing.T, linkURL string, secrets ...string) helperRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	run := helperRun{out: &syncBuffer{}, cancel: cancel, done: make(chan int, 1)}
	opts := connectOptions{
		linkURL: linkURL, in: strings.NewReader("y\n"), out: run.out,
		minBackoff: 10 * time.Millisecond, maxBackoff: 50 * time.Millisecond,
		readSecret: func() (string, error) {
			if len(secrets) == 0 {
				return "", io.EOF
			}
			next := secrets[0]
			secrets = secrets[1:]
			return next, nil
		},
	}
	go func() { run.done <- runConnect(ctx, opts) }()
	t.Cleanup(cancel)
	return run
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.7
func TestConnectAsksAgainAfterRejection(t *testing.T) {
	es := newEnrollmentServer(t)
	run := startTerminalHelper(t, es.link.Link.PairingURL+wire.BootstrapPathPrefix+es.link.Link.Code, wrongSecret, es.link.Secret)
	run.out.waitFor(t, "Waiting for approval")

	pending := es.waitForMachine(t, remotemachines.StatusPending)
	out := run.out.String()
	for text, want := range map[string]int{
		"enrollment was rejected":               1,
		"Enrollment secret:":                    2,
		"[y/N]":                                 1,
		"Fingerprint:   " + pending.Fingerprint: 1,
		"Fingerprint: " + pending.Fingerprint:   1,
	} {
		if got := strings.Count(out, text); got != want {
			t.Errorf("%q appears %d times, want %d:\n%s", text, got, want, out)
		}
	}
	if es.claims.Load() != 2 || len(es.machines(t)) != 1 {
		t.Fatalf("claims = %d, machines = %d", es.claims.Load(), len(es.machines(t)))
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-002.7
func TestConnectAsksAgainAfterRateLimit(t *testing.T) {
	claims := make(chan wire.ClaimRequest, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var claim wire.ClaimRequest
		_ = json.NewDecoder(r.Body).Decode(&claim)
		claims <- claim
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	run := startTerminalHelper(t, server.URL+"/m/lab-boxes", "first", "second")
	if code := run.exitCode(t); code != 1 {
		t.Fatalf("exit after input ended = %d", code)
	}
	if got := strings.Count(run.out.String(), "Wait a minute"); got != 2 {
		t.Fatalf("wait message appears %d times:\n%s", got, run.out.String())
	}
	first, second := <-claims, <-claims
	if first.Secret != "first" || second.Secret != "second" {
		t.Fatalf("submitted secrets %q and %q", first.Secret, second.Secret)
	}
	if first.ClaimID != second.ClaimID || first.PublicKey != second.PublicKey {
		t.Fatal("a retry must keep the claim ID and key")
	}
}
