package process

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
)

type fakeBudgetTimer struct {
	clock  *fakeBudgetClock
	due    time.Time
	fn     func()
	active bool
}

func (t *fakeBudgetTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	wasActive := t.active
	t.active = false
	return wasActive
}

type fakeBudgetClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeBudgetTimer
}

func newFakeBudgetClock() *fakeBudgetClock {
	return &fakeBudgetClock{now: time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeBudgetClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeBudgetClock) AfterFunc(d time.Duration, f func()) budgetTimer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &fakeBudgetTimer{clock: c, due: c.now.Add(d), fn: f, active: true}
	c.timers = append(c.timers, timer)
	return timer
}

func (c *fakeBudgetClock) Advance(d time.Duration) {
	c.mu.Lock()
	target := c.now.Add(d)
	c.mu.Unlock()
	for {
		c.mu.Lock()
		var next *fakeBudgetTimer
		for _, timer := range c.timers {
			if !timer.active || timer.due.After(target) {
				continue
			}
			if next == nil || timer.due.Before(next.due) {
				next = timer
			}
		}
		if next == nil {
			c.now = target
			c.mu.Unlock()
			return
		}
		c.now = next.due
		next.active = false
		fn := next.fn
		c.mu.Unlock()
		fn()
	}
}

func TestRemoteContinuityBudget(t *testing.T) {
	t.Run("offline-policy-recovery", func(t *testing.T) {
		t.Run("flapping stream does not extend budget and expired turn cancels once", func(t *testing.T) {
			clock := newFakeBudgetClock()
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter()}
			m := &Manager{adapter: a, logger: newTestLogger(t), offlineClock: clock, pendingPermissions: map[string]*PendingPermission{}}
			respCh := make(chan *adapter.PermissionResponse, 1)
			m.pendingPermissions["p1"] = &PendingPermission{ID: "p1", RequestID: "r1", ResponseCh: respCh, State: "pending"}
			m.setBudgetInFlight("turn-1")
			m.StartOfflineBudget(time.Minute)
			m.AttachStream("s1")
			clock.Advance(10 * time.Second) // flapped before the 30-second stable window
			m.DetachStream("s1")
			clock.Advance(49 * time.Second)
			if exhausted(m) || a.calls.Load() != 0 {
				t.Fatal("budget expired before the original one-minute deadline")
			}
			clock.Advance(2 * time.Second)
			if !exhausted(m) || a.calls.Load() != 1 || recordState(m) != budgetCancelIssued {
				t.Fatalf("expired turn state: exhausted=%v calls=%d record=%q", exhausted(m), a.calls.Load(), recordState(m))
			}
			select {
			case response := <-respCh:
				if response == nil || !response.Cancelled {
					t.Fatalf("pending permission response = %+v, want cancelled", response)
				}
			case <-time.After(time.Second):
				t.Fatal("sent tool permission was not interrupted at expiry")
			}
			clock.Advance(24 * time.Second) // 85-second turn reaches completion after the budget cancel
			update := m.applyTerminalStamp(adapter.AgentEvent{Type: adapter.EventTypeComplete, DeliverySubmissionID: "turn-1"})
			if update.Data["stop_reason"] != stopReasonCancelled || update.CancelCause != cancelCauseOfflineBudget {
				t.Fatalf("terminal stamp = %+v, want cancelled by offline budget", update)
			}
			if !update.DetachedAtCommit {
				t.Fatal("terminal completed while detached was not stamped detached")
			}
			clock.Advance(2 * time.Minute)
			if a.calls.Load() != 1 {
				t.Fatalf("cancel calls = %d, want exactly one", a.calls.Load())
			}
			if stamp := m.stampTerminal("turn-1"); stamp.budgetCancel {
				t.Fatal("consumed budget decision stamped a later terminal")
			}
		})

		t.Run("stable attachment resets the offline clock", func(t *testing.T) {
			clock := newFakeBudgetClock()
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter()}
			m := &Manager{adapter: a, logger: newTestLogger(t), offlineClock: clock}
			m.setBudgetInFlight("turn-2")
			m.StartOfflineBudget(time.Minute)
			m.AttachStream("s1")
			clock.Advance(30 * time.Second) // stable attachment restarted the clock
			m.DetachStream("s1")            // deltas from now: deadline at t=90s
			clock.Advance(35 * time.Second) // t=65s
			if exhausted(m) || a.calls.Load() != 0 {
				t.Fatal("stable recovery did not reset the offline clock")
			}
			clock.Advance(25 * time.Second) // t=90s
			if !exhausted(m) || a.calls.Load() != 1 || recordState(m) != budgetCancelIssued {
				t.Fatalf("stable budget expiry: exhausted=%v calls=%d record=%q", exhausted(m), a.calls.Load(), recordState(m))
			}
		})

		t.Run("limited mode bounds tool waits without promising turn cancellation", func(t *testing.T) {
			clock := newFakeBudgetClock()
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter()}
			m := &Manager{adapter: a, logger: newTestLogger(t), offlineClock: clock}
			m.StartOfflineBudget(time.Minute)
			clock.Advance(61 * time.Second)
			if !exhausted(m) {
				t.Fatal("limited instance did not bound detached tool waits")
			}
			if a.calls.Load() != 0 || recordState(m) != "" {
				t.Fatalf("limited instance attempted turn cancellation: calls=%d record=%q", a.calls.Load(), recordState(m))
			}
		})
	})

	t.Run("offline-policy-failure", func(t *testing.T) {
		t.Run("completion racing expiry is not paused", func(t *testing.T) {
			clock := newFakeBudgetClock()
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter()}
			m := &Manager{adapter: a, logger: newTestLogger(t), offlineClock: clock}
			m.setBudgetInFlight("turn-race")
			m.StartOfflineBudget(time.Minute)
			clock.Advance(59 * time.Second)
			if stamp := m.stampTerminal("turn-race"); stamp.budgetCancel {
				t.Fatal("completion before expiry was stamped as a budget cancel")
			}
			clock.Advance(2 * time.Second)
			if a.calls.Load() != 0 {
				t.Fatalf("cancel calls = %d, completed turn must not be cancelled", a.calls.Load())
			}
			if !exhausted(m) {
				t.Fatal("budget state was not recorded after completion")
			}
		})

		t.Run("cancel failure keeps actual outcome and never retries", func(t *testing.T) {
			clock := newFakeBudgetClock()
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter(), err: errors.New("cancel rejected")}
			m := &Manager{adapter: a, logger: newTestLogger(t), offlineClock: clock}
			m.setBudgetInFlight("turn-fail")
			m.StartOfflineBudget(time.Minute)
			clock.Advance(61 * time.Second)
			if a.calls.Load() != 1 || recordState(m) != budgetCancelFailed {
				t.Fatalf("failed cancel: calls=%d state=%q", a.calls.Load(), recordState(m))
			}
			clock.Advance(time.Minute)
			if a.calls.Load() != 1 {
				t.Fatalf("cancel retried after failure: calls=%d", a.calls.Load())
			}
			errorEvent := m.applyTerminalStamp(adapter.AgentEvent{Type: adapter.EventTypeError, DeliverySubmissionID: "turn-fail"})
			if errorEvent.CancelCause != "" || errorEvent.Data["stop_reason"] == stopReasonCancelled {
				t.Fatalf("failed cancel rewrote the terminal outcome: %+v", errorEvent)
			}
		})

		t.Run("successor turn is never cancelled by an earlier decision", func(t *testing.T) {
			a := &cancelRecordingAdapter{stubAdapter: newStubAdapter()}
			m := &Manager{adapter: a, logger: newTestLogger(t)}
			m.attach.budget.record = &budgetCancelRecord{submissionID: "turn-old", state: budgetCancelPending}
			m.setBudgetInFlight("turn-new")
			m.cancelForBudget("turn-old")
			if a.calls.Load() != 0 || recordState(m) != budgetCancelSkipped {
				t.Fatalf("successor cancel: calls=%d state=%q", a.calls.Load(), recordState(m))
			}
		})
	})
}
