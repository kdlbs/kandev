package lifecycle

import (
	"context"
	"errors"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

// A suspended runtime can resume, so a lease refused while it is suspended
// must not be reported as a changed owner until the binding is retired.
func TestSuspendedLeaseIsTransportOutageUntilRetired(t *testing.T) {
	owner := agentctl.NewRuntimeOwner(nil, newTestLogger(), "boot-one")
	t.Cleanup(owner.Stop)
	candidate, err := owner.PrepareBinding()
	if err != nil {
		t.Fatal(err)
	}
	if err := candidate.Configure("127.0.0.1", 1, "secret", 11, nil); err != nil {
		t.Fatal(err)
	}
	if err := candidate.Commit(); err != nil {
		t.Fatal(err)
	}
	lease, err := owner.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	identity := DeliveryReconciliationIdentity{ExecutionID: "execution-1"}

	if !candidate.Suspend() {
		t.Fatal("suspend")
	}
	suspended := leaseFailureResult(identity, lease.CheckCurrent())
	if suspended.Outcome != DeliveryReconciliationTransportUnavailable || suspended.Reason != "runtime_unavailable" {
		t.Fatalf("suspended lease = %q/%q, want transport unavailable", suspended.Outcome, suspended.Reason)
	}

	if !candidate.MarkUnexpectedExitWithReason(agentctl.AvailabilityReasonAgentctlExited) {
		t.Fatal("a suspended binding must still retire")
	}
	retired := leaseFailureResult(identity, lease.CheckCurrent())
	if retired.Outcome != DeliveryReconciliationOwnerMismatch || retired.Reason != "runtime_owner_changed" ||
		!errors.Is(retired.Err, agentctl.ErrRuntimeLeaseRetired) {
		t.Fatalf("retired lease = %q/%q, %v; want owner mismatch", retired.Outcome, retired.Reason, retired.Err)
	}
}
