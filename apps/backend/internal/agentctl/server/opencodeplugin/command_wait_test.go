package opencodeplugin

import (
	"context"
	"net/http"
	"testing"
)

func TestOpenCodeCommandWaitLease(t *testing.T) {
	c := &fakeCommitter{}
	h, b, _ := startTestHost(t, c, func(o *Options) { o.RuntimeVersion = "2.6.7" })
	hello := helloBody(b)
	hello.Runtime.Version = "2.6.7"
	hello.Behaviors[0].CommandWait = true
	status, _ := doJSON(t, h, b, http.MethodPost, "/v1/hello", hello, "")
	if status != http.StatusOK || !h.CommandWaitEnabled() {
		t.Fatal("command waits not negotiated")
	}
	activateHost(t, h, b)
	claim := testClaim()
	claim.WaitVersion = 1
	setShellClaims(h, []Claim{claim})
	ev := testEvent(claim, "running", nil)
	ev.Payload = []byte(`{"kind":"shell.live","shellId":"shell-1","wait":"live","startedAt":1}`)
	if code, retry := h.commitOne(context.Background(), testInstanceID, ShellOutcomesBehavior{}, ev); code != "" || retry {
		t.Fatalf("live rejected %q", code)
	}
	old := h.commandEpoch
	h.fence.Lock()
	h.markConfigRequestedLocked(1)
	h.fence.Unlock()
	h.expireCommandLease(old)
	if c.count() != 1 {
		t.Fatal("superseded lease fired")
	}
	h.admissionEpoch.Add(1)
	h.expireCommandLease(h.commandEpoch)
	if c.count() != 2 || c.admissions[1].Observation.CommandWait != "lost" {
		t.Fatal("lost lease did not withdraw evidence")
	}
	h.fence.Lock()
	h.markConfigRequestedLocked(2)
	h.fence.Unlock()
	if c.count() != 2 {
		t.Fatal("poll alone cannot prove a shell survived")
	}
	ev.EventID = "reconfirmed"
	ev.Payload = []byte(`{"kind":"shell.live","shellId":"shell-1","wait":"confirmed","startedAt":1,"confirmedAt":30001}`)
	if code, _ := h.commitOne(context.Background(), testInstanceID, ShellOutcomesBehavior{}, ev); code != "" || c.count() != 3 {
		t.Fatal("fresh coverage rejected", code)
	}
	if code, _ := h.commitOne(context.Background(), testInstanceID, ShellOutcomesBehavior{}, testEvent(claim, "exited", nil)); code != "" {
		t.Fatal("late exit lost its claim", code)
	}
}
