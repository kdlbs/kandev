package remotemachines

import (
	"context"
	"errors"
	"testing"
	"time"
)

// expireWhileLinkLocked holds the database writer while op starts, moves the
// clock past every link's expiry, and only then lets op take the lock.
func expireWhileLinkLocked(t *testing.T, env testEnv, op func() error) error {
	t.Helper()
	tx, err := env.store.db.BeginTxx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { result <- op() }()
	time.Sleep(100 * time.Millisecond)
	env.clock.Advance(2 * time.Hour)
	_ = tx.Rollback()
	return <-result
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-001.3
func TestClaimJudgesExpiryAfterTakingTheLinkLock(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	claim, _ := newClaim(t, mustCreateLink(t, env))
	err := expireWhileLinkLocked(t, env, func() error {
		_, err := env.svc.Claim(context.Background(), testSource, claim)
		return err
	})
	if !errors.Is(err, ErrClaimRejected) {
		t.Fatalf("claim on a link that expired while waiting = %v, want ErrClaimRejected", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.4
func TestApprovalJudgesExpiryAfterTakingTheLinkLock(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	machineID := seedMachine(t, env, mustCreateLink(t, env).Link.ID)
	err := expireWhileLinkLocked(t, env, func() error {
		_, err := env.svc.Decide(adminCtx(), machineID, ActionApprove)
		return err
	})
	if conflict, ok := IsStateConflict(err); !ok || conflict.State != StatusExpired {
		t.Fatalf("approval after the link expired while waiting = %v, want expired conflict", err)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-003.2
func TestClaimRetryReturnsTheReceiptNotTheDecision(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	claim, _ := newClaim(t, mustCreateLink(t, env))
	first, err := env.svc.Claim(context.Background(), testSource, claim)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = env.svc.Decide(adminCtx(), first.MachineID, ActionApprove); err != nil {
		t.Fatal(err)
	}
	retry, err := env.svc.Claim(context.Background(), testSource, claim)
	if err != nil || retry != first {
		t.Fatalf("retry = %+v, %v; want the original receipt %+v", retry, err, first)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.6
func TestDismissedMachineKeyCannotEnrollAgain(t *testing.T) {
	env := newTestEnv(t, openSQLiteStore(t))
	claim, _ := newClaim(t, mustCreateLink(t, env))
	resp, err := env.svc.Claim(context.Background(), testSource, claim)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{ActionApprove, ActionRevoke} {
		if _, err = env.svc.Decide(adminCtx(), resp.MachineID, action); err != nil {
			t.Fatal(err)
		}
	}
	if err = env.svc.Dismiss(adminCtx(), resp.MachineID); err != nil {
		t.Fatal(err)
	}
	again, _ := newClaim(t, mustCreateLink(t, env))
	again.PublicKey = claim.PublicKey
	if _, err = env.svc.Claim(context.Background(), testSource, again); !errors.Is(err, ErrClaimConflict) {
		t.Fatalf("re-claim with a revoked and dismissed key = %v, want ErrClaimConflict", err)
	}
}
