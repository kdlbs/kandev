package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

const (
	settledPromptSubmission = "submission-a"
	runningPromptSubmission = "submission-b"
)

// submissionLedgerPeer answers for the requested submission, as agentctl does.
// Recovery of the wrong prompt therefore finds the settled one.
type submissionLedgerPeer struct {
	*fakeDeliveryReconciliationPeer
	submissions map[string]*journal.Submission
}

func (p *submissionLedgerPeer) GetDeliverySubmission(_ context.Context, id string) (*journal.Submission, error) {
	submission, ok := p.submissions[id]
	if !ok {
		return nil, errors.New("unknown submission " + id)
	}
	return submission, nil
}

func ledgerSubmission(id string, state journal.SubmissionState, terminalSequence uint64) *journal.Submission {
	return &journal.Submission{
		ID: id, StreamID: "stream-1", SessionID: "session-1", IncarnationID: "incarnation-1", HarnessGeneration: 3,
		State: state, TerminalSequence: terminalSequence, TerminalEventRetained: terminalSequence > 0,
	}
}

func backgroundReport(eventType, submissionID string) agentctl.AgentEvent {
	return agentctl.AgentEvent{Type: eventType, SessionID: "session-1", DeliverySubmissionID: submissionID}
}

func durableReport(execution *AgentExecution, event agentctl.AgentEvent, sequence uint64) agentctl.AgentEvent {
	event.DeliveryStreamID = execution.DeliveryStreamID
	event.DeliverySequence = sequence
	event.DeliveryIncarnationID = execution.DeliveryIncarnationID
	event.DeliveryHarnessGeneration = execution.DeliveryHarnessGeneration
	return event
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.11
func TestBackgroundReportOfEarlierPromptKeepsDurableRecoveryOnRunningPrompt(t *testing.T) {
	ctx := context.Background()
	execution := newDeliveryReconciliationTestExecution()
	execution.setDeliverySubmissionID(runningPromptSubmission)
	repository := &retentionBootstrapRepository{firstRead: make(chan struct{})}
	repository.generation.Store(&models.HarnessSessionGeneration{
		SessionID: execution.SessionID, IncarnationID: execution.DeliveryIncarnationID,
		Generation: int64(execution.DeliveryHarnessGeneration), NativeSessionID: "native", CreationReason: "initial",
	})
	sm := newDeliveryReconciliationTestManager(newReconciliationTestClock())
	t.Cleanup(sm.Wait)
	var settled []string
	sm.deliverySubmissionSettler = func(
		_ context.Context, _ *AgentExecution, _ DeliveryReconciliationIdentity, submission *journal.Submission,
	) (bool, error) {
		settled = append(settled, submission.ID)
		return true, nil
	}

	for sequence, eventType := range []string{
		streams.EventTypeBackgroundWorkUpdated, streams.EventTypeBackgroundWorkOutput,
	} {
		prepared, err := sm.prepareAgentEvent(ctx, execution, nil, repository, durableReport(
			execution, backgroundReport(eventType, settledPromptSubmission), uint64(sequence+1),
		))
		require.NoError(t, err)
		require.Equal(t, settledPromptSubmission, prepared.durableEvent.SubmissionID,
			"the receipt must keep the prompt that launched the work")
	}
	require.EqualValues(t, 2, repository.receipts.Load(), "both reports must still be received")

	peer := &submissionLedgerPeer{
		fakeDeliveryReconciliationPeer: newDeliveryReconciliationTestPeer(),
		submissions: map[string]*journal.Submission{
			settledPromptSubmission: ledgerSubmission(settledPromptSubmission, journal.SubmissionCompleted, 7),
			runningPromptSubmission: ledgerSubmission(runningPromptSubmission, journal.SubmissionDispatching, 0),
		},
	}
	result := sm.reconcileDeliveryWithPeer(ctx, execution, peer)
	require.Equal(t, DeliveryReconciliationRunningAttached, result.Outcome,
		"a connection loss must reattach the running prompt")
	require.Empty(t, settled, "the running prompt must not settle as the earlier one")

	peer.submissions[runningPromptSubmission] = ledgerSubmission(runningPromptSubmission, journal.SubmissionCompleted, 9)
	result = sm.reconcileDeliveryWithPeer(ctx, execution, peer)
	require.Equal(t, DeliveryReconciliationTerminalSettled, result.Outcome)
	require.Equal(t, []string{runningPromptSubmission}, settled)
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.11
func TestBackgroundReportOfEarlierPromptKeepsLegacyDisconnectOnRunningPrompt(t *testing.T) {
	execution := newDeliveryReconciliationTestExecution()
	execution.DeliveryMode = ""
	execution.setDeliverySubmissionID(runningPromptSubmission)
	sm := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	t.Cleanup(sm.Wait)

	for _, eventType := range []string{
		streams.EventTypeBackgroundWorkUpdated, streams.EventTypeBackgroundWorkOutput,
	} {
		report := backgroundReport(eventType, settledPromptSubmission)
		prepared, err := sm.prepareAgentEvent(context.Background(), execution, nil, nil, report)
		require.NoError(t, err)
		require.Equal(t, settledPromptSubmission, prepared.event.DeliverySubmissionID)
	}

	sm.handleUpdatesDisconnect(execution, errors.New("connection reset"))
	select {
	case signal := <-execution.promptDoneCh:
		require.True(t, signal.Uncertain)
		require.Contains(t, signal.Error, runningPromptSubmission,
			"the disconnect must name the running prompt")
	case <-time.After(time.Second):
		t.Fatal("disconnect did not signal prompt completion")
	}
}
