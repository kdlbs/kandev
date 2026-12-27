package shared

import "testing"

func TestDeriveUsageIdentityStableAndScoped(t *testing.T) {
	env := []string{"HOME=/tmp/acct-a", "OPENAI_API_KEY=secret-a", "PATH=/usr/bin", "KANDEV_UNRELATED=value"}
	acct, epoch := DeriveUsageIdentity("/tmp/kandev-home", "ws-1", "opencode-acp", env)
	if acct == "" || epoch == "" {
		t.Fatalf("identity = %q/%q, want nonempty", acct, epoch)
	}
	sameAcct, sameEpoch := DeriveUsageIdentity("/tmp/kandev-home", "ws-1", "opencode-acp", append([]string(nil), env...))
	if sameAcct != acct || sameEpoch != epoch {
		t.Fatalf("identity unstable: %q/%q vs %q/%q", acct, epoch, sameAcct, sameEpoch)
	}
	otherWorkspace, _ := DeriveUsageIdentity("/tmp/kandev-home", "ws-2", "opencode-acp", env)
	if otherWorkspace == acct {
		t.Fatal("distinct workspace owners shared account identity")
	}
	otherCredential, otherEpoch := DeriveUsageIdentity("/tmp/kandev-home", "ws-1", "opencode-acp",
		[]string{"HOME=/tmp/acct-b", "OPENAI_API_KEY=secret-b"})
	if otherCredential == acct || otherEpoch == epoch {
		t.Fatalf("distinct provider accounts shared identity: %q/%q vs %q/%q", otherCredential, otherEpoch, acct, epoch)
	}
	if acct == "secret-a" || epoch == "secret-a" || acct == "/tmp/acct-a" {
		t.Fatal("identity leaked raw credential or path material")
	}
	// Installation/workspace scope alone still yields a stable opaque identity.
	installOnly, installEpoch := DeriveUsageIdentity("/tmp/kandev-home", "ws-1", "codex-app-server", nil)
	if installOnly == "" || installEpoch == "" {
		t.Fatalf("install-only identity = %q/%q, want nonempty", installOnly, installEpoch)
	}
	if emptyAcct, emptyEpoch := DeriveUsageIdentity("", "", "codex-app-server", nil); emptyAcct != "" || emptyEpoch != "" {
		t.Fatalf("unverified identity = %q/%q, want empty", emptyAcct, emptyEpoch)
	}
}
