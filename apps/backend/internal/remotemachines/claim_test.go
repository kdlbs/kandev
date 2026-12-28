package remotemachines

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/remotemachines/wire"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

const testSource = "203.0.113.7"

func newClaim(t *testing.T, link CreatedLink) (wire.ClaimRequest, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return wire.ClaimRequest{
		Code: link.Link.Code, Secret: link.Secret, ClaimID: uuid.NewString(),
		PublicKey: wire.EncodePublicKey(public), Hostname: "build-01", OS: "linux", Arch: "arm64",
		LocalUser: "alice", ProjectDir: "/home/alice/app", HelperVersion: "test",
	}, private
}

func machineCount(t *testing.T, env testEnv) int {
	t.Helper()
	overview, err := env.svc.List(adminCtx())
	if err != nil {
		t.Fatal(err)
	}
	return len(overview.Machines)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.3 AC-EXECUTORS-MACHINE-ENROLL-003.1 AC-EXECUTORS-MACHINE-ENROLL-003.4
func TestConcurrentClaimsSameHostname(t *testing.T) {
	testConcurrentClaims(t, openSQLiteStore(t))
}

func testConcurrentClaims(t *testing.T, store *Store) {
	env := newTestEnv(t, store)
	link := mustCreateLink(t, env)
	const machines = 20
	results := make([]wire.ClaimResponse, machines)
	errs := make([]error, machines)
	var wg sync.WaitGroup
	for i := range machines {
		claim, _ := newClaim(t, link)
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = env.svc.Claim(context.Background(), testSource, claim)
		}()
	}
	wg.Wait()
	fingerprints := map[string]bool{}
	for i := range machines {
		if errs[i] != nil {
			t.Fatalf("claim %d: %v", i, errs[i])
		}
		if results[i].State != StatusPending || results[i].ControlURL != link.Link.ControlURL {
			t.Fatalf("claim %d response = %+v", i, results[i])
		}
		fingerprints[results[i].Fingerprint] = true
	}
	if len(fingerprints) != machines || machineCount(t, env) != machines {
		t.Fatalf("got %d fingerprints and %d machines, want %d", len(fingerprints), machineCount(t, env), machines)
	}
	// One pending claim does not block deciding another.
	if _, err := env.svc.Decide(adminCtx(), results[3].MachineID, ActionApprove); err != nil {
		t.Fatal(err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-003.2
func TestClaimRetryIsIdempotent(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	claim, _ := newClaim(t, link)
	first, err := env.svc.Claim(context.Background(), testSource, claim)
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.svc.Claim(context.Background(), testSource, claim)
	if err != nil || second.MachineID != first.MachineID {
		t.Fatalf("retry = %+v, %v; want machine %s", second, err, first.MachineID)
	}
	if machineCount(t, env) != 1 {
		t.Fatal("retry duplicated the machine")
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-003.2
func TestClaimIDReuseWithOtherKeyConflicts(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	claim, _ := newClaim(t, link)
	if _, err := env.svc.Claim(context.Background(), testSource, claim); err != nil {
		t.Fatal(err)
	}
	other, _ := newClaim(t, link)
	other.ClaimID = claim.ClaimID
	if _, err := env.svc.Claim(context.Background(), testSource, other); !errors.Is(err, ErrClaimConflict) {
		t.Fatalf("claim id reuse = %v, want ErrClaimConflict", err)
	}
	sameKey, _ := newClaim(t, link)
	sameKey.PublicKey = claim.PublicKey
	if _, err := env.svc.Claim(context.Background(), testSource, sameKey); !errors.Is(err, ErrClaimConflict) {
		t.Fatalf("public key reuse = %v, want ErrClaimConflict", err)
	}
	if machineCount(t, env) != 1 {
		t.Fatal("conflicting claims created machines")
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.5 AC-EXECUTORS-MACHINE-ENROLL-005.1
func TestRejectedClaimsAreIndistinguishableAndSilent(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	closed := mustCreateLink(t, env)
	if _, err := env.svc.CloseLink(adminCtx(), closed.Link.ID); err != nil {
		t.Fatal(err)
	}
	expiring := mustCreateLink(t, env)
	published := env.pub.count()
	mutations := map[string]func(*wire.ClaimRequest){
		"wrong secret":   func(c *wire.ClaimRequest) { c.Secret = "acid-acid-acid-acid-acid" },
		"missing secret": func(c *wire.ClaimRequest) { c.Secret = "" },
		"unknown code":   func(c *wire.ClaimRequest) { c.Code = "zzzzzz" },
		"closed link":    func(c *wire.ClaimRequest) { c.Code, c.Secret = closed.Link.Code, closed.Secret },
	}
	for name, mutate := range mutations {
		claim, _ := newClaim(t, link)
		mutate(&claim)
		if _, err := env.svc.Claim(context.Background(), fmt.Sprintf("198.51.100.%d", len(name)), claim); !errors.Is(err, ErrClaimRejected) {
			t.Errorf("%s = %v, want ErrClaimRejected", name, err)
		}
	}
	env.clock.Advance(2 * time.Hour)
	claim, _ := newClaim(t, expiring)
	if _, err := env.svc.Claim(context.Background(), "198.51.100.99", claim); !errors.Is(err, ErrClaimRejected) {
		t.Errorf("expired link = %v, want ErrClaimRejected", err)
	}
	if machineCount(t, env) != 0 || env.pub.count() != published {
		t.Fatalf("rejected claims left %d machines and %d events", machineCount(t, env), env.pub.count()-published)
	}
}

func TestInvalidClaimShapeIsRejected(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	mutations := map[string]func(*wire.ClaimRequest){
		"bad claim id":  func(c *wire.ClaimRequest) { c.ClaimID = "x" },
		"bad key":       func(c *wire.ClaimRequest) { c.PublicKey = "abc" },
		"windows":       func(c *wire.ClaimRequest) { c.OS = "windows" },
		"long hostname": func(c *wire.ClaimRequest) { c.Hostname = strings.Repeat("h", 256) },
	}
	for name, mutate := range mutations {
		claim, _ := newClaim(t, link)
		mutate(&claim)
		if _, err := env.svc.Claim(context.Background(), testSource, claim); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", name, err)
		}
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.2
func TestClaimRateLimitIgnoresValidClaims(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	for range maxRejectsPerAddress + 5 {
		claim, _ := newClaim(t, link)
		if _, err := env.svc.Claim(context.Background(), testSource, claim); err != nil {
			t.Fatalf("valid claim: %v", err)
		}
	}
	for range maxRejectsPerAddress {
		claim, _ := newClaim(t, link)
		claim.Secret = "wrong"
		_, _ = env.svc.Claim(context.Background(), testSource, claim)
	}
	claim, _ := newClaim(t, link)
	if _, err := env.svc.Claim(context.Background(), testSource, claim); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("claim after limit = %v, want ErrRateLimited", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.2
func TestClaimRateLimitPerLinkIgnoresCodeSpelling(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	link := mustCreateLink(t, env)
	spellings := []string{
		" " + link.Link.Code,
		strings.ToUpper(link.Link.Code),
		link.Link.Code + "\t",
	}
	for i := range maxRejectsPerCode {
		claim, _ := newClaim(t, link)
		claim.Code = spellings[i%len(spellings)]
		claim.Secret = "wrong"
		_, _ = env.svc.Claim(context.Background(), fmt.Sprintf("198.51.100.%d", i), claim)
	}
	claim, _ := newClaim(t, link)
	claim.Code = " " + strings.ToUpper(link.Link.Code)
	if _, err := env.svc.Claim(context.Background(), "192.0.2.200", claim); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("claim after per-link limit = %v, want ErrRateLimited", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-005.3
func TestSecretNeverLogged(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatal(err)
	}
	env := newTestEnv(t, openSQLiteStore(t))
	env.svc.log = log
	link := mustCreateLink(t, env)
	good, _ := newClaim(t, link)
	if _, err := env.svc.Claim(context.Background(), testSource, good); err != nil {
		t.Fatal(err)
	}
	bad, _ := newClaim(t, link)
	bad.Secret = "wrong-words-typed-here"
	_, _ = env.svc.Claim(context.Background(), testSource, bad)
	if _, err := env.svc.LinkSecret(adminCtx(), link.Link.ID); err != nil {
		t.Fatal(err)
	}
	for _, entry := range logs.All() {
		text := fmt.Sprint(entry.Message, entry.ContextMap())
		if strings.Contains(text, link.Secret) || strings.Contains(text, bad.Secret) {
			t.Fatalf("log entry leaks a secret: %s", text)
		}
	}
	if logs.Len() == 0 {
		t.Fatal("expected claim outcome logs")
	}
}
