package remotemachines

import (
	"context"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/remotemachines/wire"
)

// dropEvents makes every state event disappear, as when the bus loses one.
func (cs *controlServer) dropEvents() {
	cs.env.svc.publish = func(context.Context, string, any) {}
}

func (cs *controlServer) approvedMachine(t *testing.T) testMachine {
	t.Helper()
	m := cs.claim(t)
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionApprove); err != nil {
		t.Fatal(err)
	}
	return m
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.5
func TestRevokeClosesConnectionWithoutAnEvent(t *testing.T) {
	cs := newControlServer(t)
	cs.env.svc.Hub().reconcileEvery = 20 * time.Millisecond
	m := cs.approvedMachine(t)
	conn, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateOnline {
		t.Fatalf("first state = %+v", frame)
	}
	cs.dropEvents()
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionRevoke); err != nil {
		t.Fatal(err)
	}
	expectState(t, conn, wire.StateRevoked)
	expectClose(t, conn, wire.CloseRejected)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-004.5
func TestRevokedAndDismissedMachineIsDisconnected(t *testing.T) {
	cs := newControlServer(t)
	cs.env.svc.Hub().reconcileEvery = 20 * time.Millisecond
	m := cs.approvedMachine(t)
	conn, _, _ := cs.connectAs(t, m.id, m.private)
	cs.dropEvents()
	if _, err := cs.env.svc.Decide(adminCtx(), m.id, ActionRevoke); err != nil {
		t.Fatal(err)
	}
	if err := cs.env.svc.Dismiss(adminCtx(), m.id); err != nil {
		t.Fatal(err)
	}
	expectClose(t, conn, wire.CloseRejected)
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.3
func TestReplacedSessionCannotClearSuccessorPresence(t *testing.T) {
	cs := newControlServer(t)
	m := cs.approvedMachine(t)
	first, _, _ := cs.connectAs(t, m.id, m.private)
	stale := cs.env.svc.Hub().current(m.id).sessionID
	_, frame, _ := cs.connectAs(t, m.id, m.private)
	if frame.State != wire.StateOnline {
		t.Fatalf("successor state = %+v", frame)
	}
	expectClose(t, first, wire.CloseReplaced)
	cs.env.svc.disconnected(context.Background(), m.id, stale)
	cs.env.svc.ended(context.Background(), m.id, stale)
	if got := machineState(t, cs.env, m.id); got != StateOnline {
		t.Fatalf("successor state after the replaced session's teardown = %q", got)
	}
}

func TestHandshakeStoreFailureIsRetryable(t *testing.T) {
	cs := newControlServer(t)
	m := cs.approvedMachine(t)
	db := cs.env.store.db
	if _, err := db.Exec(`ALTER TABLE remote_machines RENAME TO remote_machines_hidden`); err != nil {
		t.Fatal(err)
	}
	conn, _, _ := cs.connectAs(t, m.id, m.private)
	expectClose(t, conn, websocket.CloseTryAgainLater)
	if _, err := db.Exec(`ALTER TABLE remote_machines_hidden RENAME TO remote_machines`); err != nil {
		t.Fatal(err)
	}
	if _, frame, _ := cs.connectAs(t, m.id, m.private); frame.State != wire.StateOnline {
		t.Fatalf("same key after recovery = %+v", frame)
	}
}

// @covers AC-EXECUTORS-MACHINE-ENROLL-006.2
func TestHeartbeatIsAcknowledged(t *testing.T) {
	cs := newControlServer(t)
	m := cs.approvedMachine(t)
	conn, _, _ := cs.connectAs(t, m.id, m.private)
	for range 2 {
		if err := conn.WriteJSON(wire.Frame{Type: wire.FrameHeartbeat}); err != nil {
			t.Fatal(err)
		}
		expectState(t, conn, wire.StateOnline)
	}
}
