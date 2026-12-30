package process

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
)

// holdNextTerminalCommit parks the first terminal batch in the writer after its
// classification. The returned release closes once and is also registered for
// cleanup, so a failing assertion cannot leave the writer parked.
func holdNextTerminalCommit(t *testing.T, f lateTerminalFixture) (<-chan struct{}, func()) {
	t.Helper()
	held, release := make(chan struct{}), make(chan struct{})
	var holdOnce, releaseOnce sync.Once
	releaseTerminal := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseTerminal)
	f.deliveryCommitHook = func(updates []adapter.AgentEvent) {
		if len(updates) != 1 || !isTerminalDeliveryEvent(updates[0]) {
			return
		}
		holdOnce.Do(func() {
			close(held)
			<-release
		})
	}
	return held, releaseTerminal
}

// A user cancellation must not commit between an attributed terminal's
// classification and that terminal's commit. A cancel that waits for the
// terminal ends with its request context and commits nothing. The terminal then
// commits as the agent's own completion, and the next submission still completes.
func TestCancelWaitsForClassifiedTerminalCommit(t *testing.T) {
	f := newLateTerminalFixture(t)
	held, releaseTerminal := holdNextTerminalCommit(t, f)

	terminal := make(chan error, 1)
	go func() {
		_, err := f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 1})
		terminal <- err
	}()
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal was not held after classification")
	}

	cancelCtx, cancelRequest := context.WithCancel(t.Context())
	cancelled := make(chan error, 1)
	go func() { cancelled <- f.CancelDeliverySubmission(cancelCtx, "stopped") }()
	require.Never(t, func() bool { return len(cancelled) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the cancellation returned while the terminal was classified")

	cancelRequest()
	select {
	case err := <-cancelled:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("the cancellation kept waiting after its request context ended")
	}

	releaseTerminal()
	require.NoError(t, <-terminal)
	require.Equal(t, journal.SubmissionCompleted, f.submission(t, "stopped").State)
	events := f.events(t)
	require.Len(t, events, 1)
	require.Equal(t, "stopped", events[0].SubmissionID)
	require.Nil(t, f.DeliveryHealth().Failure)

	f.dispatch(t, "successor", 2)
	_, err := f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 2})
	require.NoError(t, err)
	require.Equal(t, journal.SubmissionCompleted, f.submission(t, "successor").State)
	require.Nil(t, f.DeliveryHealth().Failure)
}

// A terminal that waits behind a held terminal ends with its own context and
// never reaches the journal.
func TestWaitingTerminalEndsWithItsContext(t *testing.T) {
	f := newLateTerminalFixture(t)
	held, releaseTerminal := holdNextTerminalCommit(t, f)

	terminal := make(chan error, 1)
	go func() {
		_, err := f.forward(adapter.AgentEvent{Type: adapter.EventTypeComplete, PromptGeneration: 1})
		terminal <- err
	}()
	select {
	case <-held:
	case <-time.After(5 * time.Second):
		t.Fatal("the terminal was not held after classification")
	}

	waitCtx, cancelWait := context.WithCancel(t.Context())
	waiting := make(chan error, 1)
	go func() {
		_, err := f.persistDeliveryEventContext(waitCtx, adapter.AgentEvent{
			Type: adapter.EventTypeComplete, PromptGeneration: 1,
		})
		waiting <- err
	}()
	require.Never(t, func() bool { return len(waiting) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the waiting terminal returned while the held terminal owned the lock")

	cancelWait()
	select {
	case err := <-waiting:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("the waiting terminal kept waiting after its context ended")
	}

	releaseTerminal()
	require.NoError(t, <-terminal)
	require.Len(t, f.events(t), 1)
}
