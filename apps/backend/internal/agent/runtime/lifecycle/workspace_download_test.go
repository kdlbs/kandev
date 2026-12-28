package lifecycle

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func TestActiveWorkspaceDownloadRejectsIdleSuspension(t *testing.T) {
	mgr, execution, backend, identity := newIdleActivitySuspensionFixture(t)
	endFirst, err := execution.beginWorkspaceDownload()
	require.NoError(t, err)
	endSecond, err := execution.beginWorkspaceDownload()
	require.NoError(t, err)

	require.ErrorIs(t, mgr.SuspendIdle(t.Context(), identity), ErrIdleSuspensionRejected)
	endFirst()
	endFirst()
	require.ErrorIs(t, mgr.SuspendIdle(t.Context(), identity), ErrIdleSuspensionRejected, "the second download is still active")
	require.Empty(t, backend.stoppedID)

	endSecond()
	require.NoError(t, mgr.SuspendIdle(t.Context(), identity))
	require.Equal(t, execution.ID, backend.stoppedID)

	_, err = execution.beginWorkspaceDownload()
	require.ErrorIs(t, err, ErrIdleSuspensionInProgress, "a suspended execution must never serve a download")
}

// pausedSuspensionInventory holds a suspension after its active-download check.
type pausedSuspensionInventory struct {
	*tasksqlite.Repository
	reached, resume chan struct{}
	pause           sync.Once
	claimable       bool
}

func (p *pausedSuspensionInventory) GetExecutorRunningBySessionID(
	ctx context.Context, sessionID string,
) (*models.ExecutorRunning, error) {
	p.pause.Do(func() {
		close(p.reached)
		<-p.resume
	})
	running, err := p.Repository.GetExecutorRunningBySessionID(ctx, sessionID)
	if running != nil && !p.claimable {
		running.ResumeToken = ""
	}
	return running, err
}

// downloadLookup returns the live execution, or a replacement once it is gone.
type downloadLookup struct {
	mgr         *Manager
	replacement *AgentExecution
	resolved    chan struct{}
}

func (l *downloadLookup) GetOrEnsureExecution(_ context.Context, sessionID string) (*AgentExecution, error) {
	defer func() { l.resolved <- struct{}{} }()
	if execution, ok := l.mgr.GetExecutionBySessionID(sessionID); ok {
		return execution, nil
	}
	return l.replacement, nil
}

func TestWorkspaceDownloadDuringIdleSuspensionWaitsForTheOutcome(t *testing.T) {
	for _, tc := range []struct {
		name      string
		claimable bool
	}{
		{"suspended runtime is replaced", true},
		{"rejected suspension keeps the runtime", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr, execution, backend, identity := newIdleActivitySuspensionFixture(t)
			inventory := &pausedSuspensionInventory{
				Repository: mgr.runningWriter.(*tasksqlite.Repository),
				reached:    make(chan struct{}), resume: make(chan struct{}), claimable: tc.claimable,
			}
			resume := sync.OnceFunc(func() { close(inventory.resume) })
			t.Cleanup(resume)
			mgr.runningWriter = inventory
			suspended := make(chan error, 1)
			go func() { suspended <- mgr.SuspendIdle(t.Context(), identity) }()
			<-inventory.reached

			lookup := &downloadLookup{
				mgr: mgr, replacement: createTestExecution("replacement", "task", "session"),
				resolved: make(chan struct{}, 2),
			}
			type admission struct {
				execution *AgentExecution
				end       func()
				err       error
			}
			admitted := make(chan admission, 1)
			go func() {
				served, end, err := BeginWorkspaceDownload(t.Context(), lookup, "session")
				admitted <- admission{served, end, err}
			}()
			<-lookup.resolved
			select {
			case <-admitted:
				t.Fatal("a download was admitted to a runtime that is being suspended")
			case <-time.After(50 * time.Millisecond):
			}

			resume()
			suspendErr := <-suspended
			download := <-admitted
			require.NoError(t, download.err)
			defer download.end()
			if tc.claimable {
				require.NoError(t, suspendErr)
				require.Equal(t, execution.ID, backend.stoppedID)
				require.Same(t, lookup.replacement, download.execution)
				return
			}
			require.ErrorIs(t, suspendErr, ErrIdleSuspensionRejected)
			require.Empty(t, backend.stoppedID)
			require.Same(t, execution, download.execution)
			require.ErrorIs(t, mgr.SuspendIdle(t.Context(), identity), ErrIdleSuspensionRejected, "the admitted download is active")
		})
	}
}
