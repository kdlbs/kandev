package process

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
)

// A user cancellation must not commit between an attributed terminal's
// classification and that terminal's commit. The terminal then commits as the
// agent's own completion, the cancellation finds the submission settled, and the
// next submission still completes.
func TestCancelWaitsForClassifiedTerminalCommit(t *testing.T) {
	f := newLateTerminalFixture(t)
	held, release := make(chan struct{}), make(chan struct{})
	var holdOnce, releaseOnce sync.Once
	releaseTerminal := func() { releaseOnce.Do(func() { close(release) }) }
	// Registered after the fixture, so it runs first and unblocks the writer even
	// when an assertion below stops the test early.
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

	cancelled := make(chan error, 1)
	go func() { cancelled <- f.CancelDeliverySubmission(t.Context(), "stopped") }()
	require.Never(t, func() bool { return len(cancelled) != 0 }, 100*time.Millisecond, 10*time.Millisecond,
		"the cancellation committed while the terminal was classified")

	releaseTerminal()
	require.NoError(t, <-terminal)
	require.NoError(t, <-cancelled)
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
