package orchestrator

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

const (
	nativeAsyncIncarnation = "incarnation"
	nativeAsyncStreamID    = "native-stream"
	nativeAsyncTrigger     = "async-review-handoff"
)

type nativeAsyncStepCompletionFixture struct {
	*profileSwitchFixture
	turnID   string
	entry    int64
	signal   models.PendingStepCompletionSignal
	terminal watcher.AgentEventData
}

func newNativeAsyncStepCompletionFixture(t *testing.T, reviewDestination bool) *nativeAsyncStepCompletionFixture {
	t.Helper()
	fixture := newNativeAsyncBaseFixture(t, reviewDestination)
	turnID, entry := projectNativeAsyncDeliveryTurn(t, fixture)
	signal := claimNativeAsyncCompletion(t, fixture, turnID, entry)
	return &nativeAsyncStepCompletionFixture{
		profileSwitchFixture: fixture,
		turnID:               turnID,
		entry:                entry,
		signal:               signal,
		terminal:             nativeAsyncTerminalData(fixture),
	}
}

func newNativeAsyncBaseFixture(t *testing.T, reviewDestination bool) *profileSwitchFixture {
	t.Helper()
	fixture := newProfileSwitchFixture(t,
		models.WorkflowProfileSessionStartPolicyReuse,
		models.WorkflowProfileSessionEndPolicyPark,
	)
	if reviewDestination {
		configureReviewDestination(t, fixture, "step-review", "Review the change.")
	} else {
		configureNativeAsyncPlainDestination(fixture)
	}
	fixture.svc.turnService = &repoTurnService{repo: fixture.repo}
	fixture.svc.initWorkflowEngine()
	settleNativeAsyncSessionIncarnation(t, fixture)
	return fixture
}

func nativeAsyncTerminalData(fixture *profileSwitchFixture) watcher.AgentEventData {
	return watcher.AgentEventData{
		TaskID:                    "t1",
		SessionID:                 fixture.current.ID,
		AgentExecutionID:          "execution-a",
		DeliveryStreamID:          nativeAsyncStreamID,
		DeliveryIncarnationID:     nativeAsyncIncarnation,
		DeliveryHarnessGeneration: 1,
		DeliverySequence:          2,
		DeliveryOutcome:           string(models.DeliverySubmissionCompleted),
		NativeAsyncCompletion:     true,
	}
}

func nativeAsyncCompleteStream(fixture *profileSwitchFixture) *lifecycle.AgentStreamEventPayload {
	return &lifecycle.AgentStreamEventPayload{
		TaskID:      "t1",
		SessionID:   fixture.current.ID,
		ExecutionID: "execution-a",
		Data: &lifecycle.AgentStreamEventData{
			Type:                      streams.EventTypeComplete,
			PromptGeneration:          0,
			DeliveryStreamID:          nativeAsyncStreamID,
			DeliveryIncarnationID:     nativeAsyncIncarnation,
			DeliveryHarnessGeneration: 1,
			DeliverySequence:          2,
			Data: map[string]interface{}{
				streams.AgentEventDataSynthetic:       true,
				streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
				"stop_reason":                         "end_turn",
			},
		},
	}
}

func configureNativeAsyncPlainDestination(fixture *profileSwitchFixture) {
	fixture.stepGetter.steps["step-a"] = &wfmodels.WorkflowStep{
		ID: "step-a", WorkflowID: "wf1", Name: "Implement", Position: 0,
		AutoAdvanceRequiresSignal: true,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
			Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step-b"},
		}}},
	}
	fixture.stepGetter.steps["step-b"] = &wfmodels.WorkflowStep{
		ID: "step-b", WorkflowID: "wf1", Name: "Done", Position: 1,
	}
	fixture.stepGetter.steps["step-ungated"] = &wfmodels.WorkflowStep{
		ID: "step-ungated", WorkflowID: "wf1", Name: "Ungated", Position: 1,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
			Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "step-final"},
		}}},
	}
	fixture.stepGetter.steps["step-final"] = &wfmodels.WorkflowStep{
		ID: "step-final", WorkflowID: "wf1", Name: "Final", Position: 2,
	}
}

func settleNativeAsyncSessionIncarnation(t *testing.T, fixture *profileSwitchFixture) {
	t.Helper()
	_, err := fixture.repo.DB().ExecContext(t.Context(),
		`UPDATE task_sessions SET queue_incarnation_id = ? WHERE id = ?`,
		nativeAsyncIncarnation, fixture.current.ID,
	)
	require.NoError(t, err)
}

func projectNativeAsyncDeliveryTurn(t *testing.T, fixture *profileSwitchFixture) (string, int64) {
	t.Helper()
	ctx := t.Context()
	predecessor := &models.Turn{
		ID:            "previous-approved-turn",
		TaskID:        "t1",
		TaskSessionID: fixture.current.ID,
	}
	stamped, err := fixture.repo.CreateTurnWithStepStamp(ctx, predecessor)
	require.NoError(t, err)
	require.True(t, stamped)
	require.NoError(t, fixture.repo.CompleteTurn(ctx, predecessor.ID))

	raw, err := json.Marshal(streams.AgentEvent{
		Type: streams.EventTypeMessageChunk, Text: "self wake", CanonicalMessageID: "native-message",
	})
	require.NoError(t, err)
	event := &models.AgentDeliveryEvent{
		SessionID: fixture.current.ID, IncarnationID: nativeAsyncIncarnation, HarnessGeneration: 1,
		StreamID: nativeAsyncStreamID, Sequence: 1, EventType: streams.EventTypeMessageChunk, Payload: raw,
	}
	_, err = fixture.repo.ReceiveAgentDeliveryEvent(ctx, event, 1)
	require.NoError(t, err)
	effect := &models.AgentDeliveryEffect{
		EffectKey: "native-wake", StreamID: nativeAsyncStreamID, Sequence: 1, EffectType: "agent_delivery.event",
	}
	_, err = fixture.repo.ProjectCanonicalAgentDeliveryEvent(ctx, event, effect)
	require.NoError(t, err)

	turn, err := fixture.repo.GetTurn(ctx, "agent-delivery-turn-"+nativeAsyncStreamID+"-1")
	require.NoError(t, err)
	entry, ok := models.WorkflowEntryIDFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepTransitionIDAtStart])
	require.True(t, ok)
	require.Equal(t, "step-a", models.StringFromAny(turn.Metadata[models.TurnMetaKeyWorkflowStepIDAtStart]))
	return turn.ID, entry
}

func claimNativeAsyncCompletion(t *testing.T, fixture *profileSwitchFixture, turnID string, entry int64) models.PendingStepCompletionSignal {
	t.Helper()
	signal, claimed, err := fixture.repo.ClaimStepCompletionSignal(t.Context(), "t1", fixture.current.ID, models.PendingStepCompletionSignal{
		SourceTurnID:             turnID,
		WorkflowStepTransitionID: &entry,
		StepID:                   "step-a",
		Source:                   models.StepCompletionSourceAgent,
		Summary:                  "implemented",
		Handoff:                  nativeAsyncTrigger,
		SignaledAt:               time.Now().UTC(),
	})
	require.NoError(t, err)
	require.True(t, claimed)
	return signal
}

func dispatchNativeAsyncTerminal(t *testing.T, fixture *nativeAsyncStepCompletionFixture, data watcher.AgentEventData) {
	t.Helper()
	fixture.svc.handleAgentReady(t.Context(), data)
}

func TestNativeAsyncStepCompletionAdvancesOnce(t *testing.T) {
	fixture := newNativeAsyncStepCompletionFixture(t, true)
	done := armOnEnterWait(fixture.profileSwitchFixture)
	dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

	transitioned, err := fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, "step-review", transitioned.WorkflowStepID)
	waitForOnEnter(t, done)

	review, err := fixture.repo.GetTaskSession(t.Context(), "session-review")
	require.NoError(t, err)
	require.True(t, review.IsPrimary)

	fixture.agentMgr.mu.Lock()
	calls := append([]promptCall(nil), fixture.agentMgr.capturedPromptCalls...)
	fixture.agentMgr.mu.Unlock()
	require.Len(t, calls, 1, "asynchronous completion must dispatch the review prompt once")
	require.Equal(t, "execution-b", calls[0].ExecutionID)
	require.Contains(t, calls[0].Prompt, "Review the change.")
	require.Contains(t, calls[0].Prompt, nativeAsyncTrigger)

	receipt, ok, err := fixture.repo.GetStepCompletionReceipt(t.Context(), fixture.current.ID, fixture.signal.SignalID)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, models.StepCompletionOutcomeTransitionApplied, receipt.Outcome)
	require.Equal(t, "step-review", receipt.Transition.StepID)

	source, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	_, pending := models.LoadPendingStepSignal(source.Metadata)
	require.False(t, pending, "the accepted signal is consumed with the transition")

	dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)
	fixture.agentMgr.mu.Lock()
	require.Len(t, fixture.agentMgr.capturedPromptCalls, 1, "a duplicate terminal must not dispatch another prompt")
	fixture.agentMgr.mu.Unlock()
	_, _, afterEntry, err := fixture.repo.GetTaskWorkflowStepEntry(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, receipt.Transition.LedgerID, afterEntry)
}

func TestNativeAsyncStepCompletionPreservesSuccessor(t *testing.T) {
	t.Run("newer active turn", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		startedAt := time.Now().UTC().Add(time.Minute)
		successor := &models.Turn{
			ID:            "successor-turn",
			TaskID:        "t1",
			TaskSessionID: fixture.current.ID,
			StartedAt:     startedAt,
			CreatedAt:     startedAt,
			UpdatedAt:     startedAt,
		}
		stamped, err := fixture.repo.CreateTurnWithStepStamp(t.Context(), successor)
		require.NoError(t, err)
		require.True(t, stamped)

		dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)
		fixture.svc.handleAgentStreamEvent(t.Context(), nativeAsyncCompleteStream(fixture.profileSwitchFixture))

		stored, err := fixture.repo.GetTurn(t.Context(), successor.ID)
		require.NoError(t, err)
		require.Nil(t, stored.CompletedAt, "the earlier idle terminal and its stream frame must not close a successor turn")
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		pending, ok := models.LoadPendingStepSignal(session.Metadata)
		require.True(t, ok)
		require.Equal(t, fixture.signal.SignalID, pending.SignalID)
	})

	t.Run("delayed source terminal", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		terminal := fixture.terminal
		terminal.DeliverySequence = 1
		dispatchNativeAsyncTerminal(t, fixture, terminal)

		stored, err := fixture.repo.GetTurn(t.Context(), fixture.turnID)
		require.NoError(t, err)
		require.Nil(t, stored.CompletedAt, "the source terminal must follow the output turn's first sequence")
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
	})
}

func TestNativeAsyncStepCompletionPreservesOrdinaryReadiness(t *testing.T) {
	fixture := newNativeAsyncBaseFixture(t, false)
	fixture.agentMgr.isAgentRunning = true
	fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
	fixture.agentMgr.promptDone = make(chan struct{})
	fixture.svc.messageCreator = &mockMessageCreator{}

	tool := &lifecycle.AgentStreamEventPayload{
		TaskID: "t1", SessionID: fixture.current.ID, ExecutionID: "execution-a",
		Data: &lifecycle.AgentStreamEventData{
			Type: agentEventToolCall, ToolCallID: "tool-1", ToolName: "lookup", ToolStatus: "in_progress",
			DeliveryStreamID: nativeAsyncStreamID, DeliveryIncarnationID: nativeAsyncIncarnation,
			DeliveryHarnessGeneration: 1, DeliverySequence: 1,
		},
	}
	fixture.svc.handleAgentStreamEvent(t.Context(), tool)

	turnID, err := fixture.svc.peekActiveTurnID(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	require.NotEmpty(t, turnID)
	require.False(t, isCanonicalDeliveryTurn(turnID), "a tool-first turn must keep its ordinary identity")
	turn, err := fixture.repo.GetTurn(t.Context(), turnID)
	require.NoError(t, err)
	require.Equal(t, nativeAsyncStreamID, models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliveryStreamIDAtStart]))
	require.Equal(t, "1", models.StringFromAny(turn.Metadata[models.TurnMetaKeyDeliverySequenceAtStart]))

	_, _, entry, err := fixture.repo.GetTaskWorkflowStepEntry(t.Context(), "t1")
	require.NoError(t, err)
	_, claimed, err := fixture.repo.ClaimStepCompletionSignal(t.Context(), "t1", fixture.current.ID, models.PendingStepCompletionSignal{
		SourceTurnID: turnID, WorkflowStepTransitionID: &entry, StepID: "step-a",
		Source: models.StepCompletionSourceAgent, Summary: "ordinary turn done",
	})
	require.NoError(t, err)
	require.True(t, claimed)

	_, err = fixture.svc.messageQueue.QueueMessage(
		t.Context(), fixture.current.ID, "t1", "queued follow-up", "",
		messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
	require.NoError(t, fixture.svc.messageQueue.SetAutoRun(t.Context(), fixture.current.ID, true))
	status := fixture.svc.messageQueue.GetStatus(t.Context(), fixture.current.ID)
	require.True(t, status.AutoRun)
	require.Equal(t, 1, status.Count)

	dispatchNativeAsyncTerminal(t, &nativeAsyncStepCompletionFixture{
		profileSwitchFixture: fixture,
		turnID:               turnID,
		terminal:             nativeAsyncTerminalData(fixture),
	}, nativeAsyncTerminalData(fixture))

	status = fixture.svc.messageQueue.GetStatus(t.Context(), fixture.current.ID)
	require.Equal(t, 0, status.Count)
	select {
	case <-fixture.agentMgr.promptDone:
	case <-time.After(2 * time.Second):
		t.Fatal("ordinary readiness did not dispatch the auto-run queued prompt")
	}

	stored, err := fixture.repo.GetTurn(t.Context(), turnID)
	require.NoError(t, err)
	require.NotNil(t, stored.CompletedAt, "ordinary readiness must still settle the turn")
	fixture.agentMgr.mu.Lock()
	prompts := append([]string(nil), fixture.agentMgr.capturedPrompts...)
	fixture.agentMgr.mu.Unlock()
	require.Contains(t, prompts, "queued follow-up", "ordinary readiness must drain the auto-run queue")
	session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	_, pending := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, pending, "without canonical proof the signal stays for normal recovery")
}

func TestNativeAsyncStepCompletionSettlesStreamWithoutReadyMark(t *testing.T) {
	fixture := newNativeAsyncStepCompletionFixture(t, false)
	fixture.svc.handleAgentStreamEvent(t.Context(), nativeAsyncCompleteStream(fixture.profileSwitchFixture))

	stored, err := fixture.repo.GetTurn(t.Context(), fixture.turnID)
	require.NoError(t, err)
	require.NotNil(t, stored.CompletedAt,
		"a reordered stream frame must resolve the owned turn from stored state")
}

func TestNativeAsyncStepCompletionQueuesCanonicalFollowUpBeforeReview(t *testing.T) {
	fixture := newNativeAsyncStepCompletionFixture(t, true)
	fixture.agentMgr.isAgentRunning = true
	fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
	fixture.agentMgr.promptDone = make(chan struct{})

	_, err := fixture.svc.messageQueue.QueueMessage(
		t.Context(), fixture.current.ID, "t1", "queued follow-up", "",
		messagequeue.QueuedByUser, false, nil,
	)
	require.NoError(t, err)
	require.NoError(t, fixture.svc.messageQueue.SetAutoRun(t.Context(), fixture.current.ID, true))

	dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)
	select {
	case <-fixture.agentMgr.promptDone:
	case <-time.After(2 * time.Second):
		t.Fatal("canonical completion did not dispatch the auto-run queued prompt")
	}

	task, err := fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, "step-a", task.WorkflowStepID,
		"a queued follow-up must run before the review transition")
	fixture.agentMgr.mu.Lock()
	prompts := append([]string(nil), fixture.agentMgr.capturedPrompts...)
	fixture.agentMgr.mu.Unlock()
	require.Equal(t, []string{"queued follow-up"}, prompts)
	session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	pending, ok := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, fixture.signal.SignalID, pending.SignalID)
}

func TestNativeAsyncStepCompletionRejectsSourceMoveBetweenQualificationAndEvaluation(t *testing.T) {
	fixture := newNativeAsyncStepCompletionFixture(t, false)
	fixture.svc.beforeNativeAsyncStepCompletionEvaluation = func() {
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		task.WorkflowStepID = "step-ungated"
		require.NoError(t, fixture.repo.UpdateTask(t.Context(), task))
	}

	dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

	task, err := fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, "step-ungated", task.WorkflowStepID,
		"a source move to an ungated step must win without evaluating its transition")
	session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	pending, ok := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, fixture.signal.SignalID, pending.SignalID)
}

func TestNativeAsyncStepCompletionDefersOfficeTask(t *testing.T) {
	fixture := newNativeAsyncStepCompletionFixture(t, false)
	task, err := fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	task.ProjectID = "office-project"
	require.NoError(t, fixture.repo.UpdateTask(t.Context(), task))
	task, err = fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.True(t, task.IsFromOffice)

	before := officeStrandedCount(stuckSignalGateDeferredCompletion)
	dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

	task, err = fixture.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, "step-a", task.WorkflowStepID)
	session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
	require.NoError(t, err)
	pending, ok := models.LoadPendingStepSignal(session.Metadata)
	require.True(t, ok)
	require.Equal(t, fixture.signal.SignalID, pending.SignalID)
	require.Equal(t, int64(1), officeStrandedCount(stuckSignalGateDeferredCompletion)-before,
		"Office completion must follow the existing deferred-completion report")
}

func isCanonicalDeliveryTurn(turnID string) bool {
	_, _, ok := parseCanonicalDeliveryTurnID(turnID)
	return ok
}

func TestNativeAsyncStepCompletionRespectsBarriers(t *testing.T) {
	t.Run("pending clarification", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		seedPendingClarificationMessage(t, fixture.repo, "t1", fixture.current.ID)
		dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		pending, ok := models.LoadPendingStepSignal(session.Metadata)
		require.True(t, ok)
		require.Equal(t, fixture.signal.SignalID, pending.SignalID)
	})

	t.Run("changed workflow entry", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		for _, stepID := range []string{"step-b", "step-a"} {
			task.WorkflowStepID = stepID
			require.NoError(t, fixture.repo.UpdateTask(t.Context(), task))
		}
		dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

		task, err = fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		pending, ok := models.LoadPendingStepSignal(session.Metadata)
		require.True(t, ok)
		require.Equal(t, fixture.signal.SignalID, pending.SignalID)
	})

	t.Run("missing ownership evidence", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		terminal := fixture.terminal
		terminal.DeliveryStreamID = "other-stream"
		dispatchNativeAsyncTerminal(t, fixture, terminal)

		stored, err := fixture.repo.GetTurn(t.Context(), fixture.turnID)
		require.NoError(t, err)
		require.Nil(t, stored.CompletedAt)
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
	})
}

// @covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.11
func TestMaintenanceOnlyCompletion(t *testing.T) {
	t.Run("marked completion drains the queue without advancing workflow", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		fixture.agentMgr.isAgentRunning = true
		fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
		fixture.agentMgr.promptDone = make(chan struct{})
		fixture.svc.messageCreator = &mockMessageCreator{}
		_, err := fixture.svc.messageQueue.QueueMessage(
			t.Context(), fixture.current.ID, "t1", "queued follow-up", "",
			messagequeue.QueuedByUser, false, nil,
		)
		require.NoError(t, err)
		require.NoError(t, fixture.svc.messageQueue.SetAutoRun(t.Context(), fixture.current.ID, true))

		terminal := fixture.terminal
		terminal.MaintenanceOnlyCompletion = true
		dispatchNativeAsyncTerminal(t, fixture, terminal)
		select {
		case <-fixture.agentMgr.promptDone:
		case <-time.After(2 * time.Second):
			t.Fatal("maintenance completion did not dispatch the queued auto-run prompt")
		}

		status := fixture.svc.messageQueue.GetStatus(t.Context(), fixture.current.ID)
		require.Zero(t, status.Count)
		fixture.agentMgr.mu.Lock()
		prompts := append([]string(nil), fixture.agentMgr.capturedPrompts...)
		fixture.agentMgr.mu.Unlock()
		require.Equal(t, []string{"queued follow-up"}, prompts)

		stored, err := fixture.repo.GetTurn(t.Context(), fixture.turnID)
		require.NoError(t, err)
		require.NotNil(t, stored.CompletedAt)
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateRunning, session.State,
			"the queued follow-up starts the next turn")
	})

	t.Run("marked completion without queue becomes ready", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
		fixture.agentMgr.promptDone = make(chan struct{})
		fixture.svc.messageCreator = &mockMessageCreator{}
		log, logs := observingTestLogger(t)
		fixture.svc.logger = log

		terminal := fixture.terminal
		terminal.MaintenanceOnlyCompletion = true
		dispatchNativeAsyncTerminal(t, fixture, terminal)
		require.Zero(t, logs.FilterMessage("failed to record non-workflow completion outcome").Len())
		require.Zero(t, logs.FilterMessage("leaving delivery terminal pending because workflow identity is incomplete").Len())

		stored, err := fixture.repo.GetTurn(t.Context(), fixture.turnID)
		require.NoError(t, err)
		require.NotNil(t, stored.CompletedAt)
		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-a", task.WorkflowStepID)
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
		fixture.agentMgr.mu.Lock()
		require.Empty(t, fixture.agentMgr.capturedPrompts)
		fixture.agentMgr.mu.Unlock()
	})

	t.Run("unmarked completion still advances workflow", func(t *testing.T) {
		fixture := newNativeAsyncStepCompletionFixture(t, false)
		dispatchNativeAsyncTerminal(t, fixture, fixture.terminal)

		task, err := fixture.repo.GetTask(t.Context(), "t1")
		require.NoError(t, err)
		require.Equal(t, "step-b", task.WorkflowStepID)
	})

	t.Run("stop releases an open compaction turn and delivers the next message", func(t *testing.T) {
		fixture := newNativeAsyncBaseFixture(t, false)
		fixture.agentMgr.isAgentRunning = true
		fixture.agentMgr.isAgentReadyFn = func(context.Context, string) bool { return true }
		fixture.agentMgr.promptDone = make(chan struct{})
		fixture.svc.messageCreator = &mockMessageCreator{}
		turn, err := fixture.svc.turnService.StartTurn(t.Context(), fixture.current.ID)
		require.NoError(t, err)

		require.NoError(t, fixture.svc.CancelAgent(t.Context(), fixture.current.ID))
		require.Equal(t, int32(1), fixture.agentMgr.cancelAgentCalls.Load())
		stored, err := fixture.repo.GetTurn(t.Context(), turn.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.CompletedAt, "Stop must close the open compaction turn")
		session, err := fixture.repo.GetTaskSession(t.Context(), fixture.current.ID)
		require.NoError(t, err)
		require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)

		_, err = fixture.svc.PromptTask(
			t.Context(), "t1", fixture.current.ID, "next message", "", false, nil, false,
		)
		require.NoError(t, err)
		select {
		case <-fixture.agentMgr.promptDone:
		case <-time.After(2 * time.Second):
			t.Fatal("message after Stop was not delivered")
		}
		fixture.agentMgr.mu.Lock()
		prompts := append([]string(nil), fixture.agentMgr.capturedPrompts...)
		fixture.agentMgr.mu.Unlock()
		require.Equal(t, []string{"next message"}, prompts)
	})
}

func TestNativeAsyncStepCompletionNoAction(t *testing.T) {
	f := newNativeAsyncBaseFixture(t, false)
	f.stepGetter.steps["step-a"].Events.OnTurnComplete = nil
	turnID, _ := projectNativeAsyncDeliveryTurn(t, f)
	log, logs := observingTestLogger(t)
	f.svc.logger = log
	terminal := nativeAsyncTerminalData(f)
	terminal.BackgroundActivity = "empty"
	f.svc.setObservedDetachedLaunch(f.current.ID)
	f.svc.handleAgentReady(t.Context(), terminal)
	f.svc.handleAgentReady(t.Context(), terminal)
	turn, err := f.svc.turnService.GetTurn(t.Context(), turnID)
	require.NoError(t, err)
	require.NotNil(t, turn.CompletedAt)
	session, err := f.repo.GetTaskSession(t.Context(), f.current.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	task, err := f.repo.GetTask(t.Context(), "t1")
	require.NoError(t, err)
	require.Equal(t, "step-a", task.WorkflowStepID)
	require.Zero(t, logs.FilterMessage("deferring workflow completion with incomplete delivery identity").Len())
}

func TestNativeAsyncStepCompletionUngatedStep(t *testing.T) {
	for _, tc := range []struct {
		name    string
		actions bool
		want    int
	}{{"without completion actions", false, 0}, {"with completion actions", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newNativeAsyncBaseFixture(t, false)
			f.stepGetter.steps["step-a"].AutoAdvanceRequiresSignal = false
			if !tc.actions {
				f.stepGetter.steps["step-a"].Events.OnTurnComplete = nil
			}
			turnID, _ := projectNativeAsyncDeliveryTurn(t, f)
			log, logs := observingTestLogger(t)
			f.svc.logger = log
			f.svc.handleAgentReady(t.Context(), nativeAsyncTerminalData(f))
			turn, err := f.svc.turnService.GetTurn(t.Context(), turnID)
			require.NoError(t, err)
			require.NotNil(t, turn.CompletedAt)
			task, err := f.repo.GetTask(t.Context(), "t1")
			require.NoError(t, err)
			require.Equal(t, "step-a", task.WorkflowStepID)
			require.Equal(t, tc.want, logs.FilterMessage("deferring workflow completion with incomplete delivery identity").Len())
		})
	}
}

func TestNativeAsyncStepCompletionIncompleteIdentityWarns(t *testing.T) {
	f := newNativeAsyncBaseFixture(t, false)
	f.stepGetter.steps["step-a"].Events.OnTurnComplete = nil
	projectNativeAsyncDeliveryTurn(t, f)
	log, logs := observingTestLogger(t)
	f.svc.logger = log
	terminal := nativeAsyncTerminalData(f)
	terminal.DeliveryHarnessGeneration = 0
	f.svc.handleAgentReady(t.Context(), terminal)
	require.Equal(t, 1, logs.FilterMessage("deferring workflow completion with incomplete delivery identity").Len())
}
