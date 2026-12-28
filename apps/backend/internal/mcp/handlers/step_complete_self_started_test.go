package handlers

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const selfStartedPrompt = "prompted"

type selfStartedFixture struct {
	svc      *service.Service
	repo     *sqliterepo.Repository
	handlers *Handlers
	sequence int64
}

// newSelfStartedFixture leaves the routed owner idle after its prompted turn.
func newSelfStartedFixture(t *testing.T) *selfStartedFixture {
	t.Helper()
	svc, repo := newTestTaskService(t)
	seedStepCompleteTarget(t, repo, "task", "session", "step-a", models.TaskSessionStateRunning)
	_, err := repo.DB().Exec(`UPDATE task_sessions SET queue_incarnation_id='incarnation' WHERE id='session'`)
	require.NoError(t, err)
	f := &selfStartedFixture{svc: svc, repo: repo, handlers: newStepCompleteHandler(t, svc, repo, &mcpRecordingEventBus{})}
	f.commitRoute(t, 1)
	f.prompt(t, selfStartedPrompt)
	return f
}

func (f *selfStartedFixture) commitRoute(t *testing.T, epoch uint64) {
	t.Helper()
	_, step, entry, err := f.repo.GetTaskWorkflowStepEntry(t.Context(), "task")
	require.NoError(t, err)
	identity := fmt.Sprintf("entry:%020d", entry)
	require.NoError(t, f.repo.SetTaskMetadataKey(t.Context(), "task", models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID: "workflow-session:task:" + step + ":" + identity, EntryIdentity: identity,
		DestinationStepID: step, TargetKind: "profile", DestinationID: "session",
		OwnerEpoch: epoch, OwnerEntryID: entry, OwnerEntryIDSet: true, Phase: "committed",
	}))
}

func (f *selfStartedFixture) prompt(t *testing.T, id string) {
	t.Helper()
	createStepCompleteRecoveryTurn(t, f.repo, id, "task", "session")
	require.NoError(t, f.repo.CompleteTurn(t.Context(), id))
}

func (f *selfStartedFixture) wake(t *testing.T, kind string) string {
	t.Helper()
	if kind == "tool call" {
		turn, err := f.svc.StartTurn(models.WithTurnDeliveryOrigin(t.Context(),
			models.TurnDeliveryOrigin{StreamID: "stream", Sequence: 1}), "session")
		require.NoError(t, err)
		return turn.ID
	}
	f.sequence++
	agent := streams.AgentEvent{Type: streams.EventTypeMessageChunk, Text: "awake", CanonicalMessageID: fmt.Sprintf("message-%d", f.sequence)}
	if kind == "reasoning" {
		agent.Type, agent.ReasoningText = streams.EventTypeReasoning, "awake"
	}
	raw, err := json.Marshal(agent)
	require.NoError(t, err)
	event := &models.AgentDeliveryEvent{
		SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 1, StreamID: "stream",
		Sequence: f.sequence, EventType: agent.Type, Payload: raw,
	}
	_, err = f.repo.ReceiveAgentDeliveryEvent(t.Context(), event, f.sequence)
	require.NoError(t, err)
	_, err = f.repo.ProjectCanonicalAgentDeliveryEvent(t.Context(), event, &models.AgentDeliveryEffect{
		EffectKey: fmt.Sprintf("event-%d", f.sequence), StreamID: "stream", Sequence: f.sequence, EffectType: "agent_delivery.event",
	})
	require.NoError(t, err)
	return fmt.Sprintf("agent-delivery-turn-stream-%d", f.sequence)
}

func (f *selfStartedFixture) signal(t *testing.T, sessionID, invocation string) map[string]any {
	t.Helper()
	response, err := f.handlers.handleStepComplete(t.Context(), makeWSMessage(t, ws.ActionMCPStepComplete, map[string]any{
		"task_id": "task", "session_id": sessionID, "workflow_invocation_id": invocation, "summary": "done",
	}))
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	return payload
}

func (f *selfStartedFixture) wait(t *testing.T, sessionID, invocation string) map[string]any {
	t.Helper()
	ctx := sendOperationTestContext("task", sessionID)
	task, err := f.repo.GetTask(ctx, "task")
	require.NoError(t, err)
	session, err := f.repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	now := time.Now().UTC()
	pr := TaskPRInfo{CandidateID: "candidate", Number: 42, State: "open", HeadSHA: "head", WorkflowWaitCI: models.WorkflowWaitCIObservation{Cursor: "ci2:pending", State: "pending"}}
	source, err := f.repo.UpsertWorkflowWaitSource(ctx, workflowWaitSourceForPR(task, session, pr, now), now)
	require.NoError(t, err)
	f.handlers.SetTaskPRLister(&fakeTaskPRLister{byTask: map[string][]TaskPRInfo{"task": {pr}}})
	response, err := f.handlers.handleWorkflowWait(ctx, makeWSMessage(t, ws.ActionMCPWaitForEvent, map[string]any{
		"task_id": "task", "session_id": sessionID, "workflow_invocation_id": invocation, "operation": "register",
		"operation_id": uuid.NewString(), "kind": "ci", "source_ref": source.SourceRef, "cursor": source.Cursor,
		"deadline": now.Add(time.Hour).Format(time.RFC3339Nano),
	}))
	require.NoError(t, err)
	var payload map[string]any
	require.NoError(t, json.Unmarshal(response.Payload, &payload))
	return payload
}

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedOwnerCompletion(t *testing.T) {
	for name, wakes := range map[string][]string{
		"text": {"text"}, "reasoning": {"reasoning"}, "tool call": {"tool call"},
		"consecutive": {"text", "tool call", "text"},
	} {
		open := func(t *testing.T) (*selfStartedFixture, string) {
			f := newSelfStartedFixture(t)
			current := ""
			for _, kind := range wakes {
				if current != "" {
					require.NoError(t, f.repo.CompleteTurn(t.Context(), current))
				}
				current = f.wake(t, kind)
			}
			return f, current
		}
		t.Run(name+"/signal", func(t *testing.T) {
			f, current := open(t)
			payload := f.signal(t, "session", selfStartedPrompt)
			require.Equal(t, true, payload["accepted"], "response: %v", payload)
			session, err := f.repo.GetTaskSession(t.Context(), "session")
			require.NoError(t, err)
			signal, ok := models.LoadPendingStepSignal(session.Metadata)
			require.True(t, ok)
			require.Equal(t, current, signal.SourceTurnID)
			require.EqualValues(t, 1, signal.WorkflowSessionOwnerEpoch)

			require.Equal(t, "already_signaled", f.signal(t, "session", selfStartedPrompt)["reason"])
		})
		t.Run(name+"/wait", func(t *testing.T) {
			f, current := open(t)
			payload := f.wait(t, "session", selfStartedPrompt)
			require.Equal(t, "registered", payload["status"], "response: %v", payload)
			wait, err := f.repo.GetWorkflowWait(t.Context(), "task", workflowWaitIDForSession(t, f.repo, "session"))
			require.NoError(t, err)
			require.Equal(t, current, wait.YieldTurnID)
			require.EqualValues(t, 1, wait.OwnerEpoch)
		})
	}
}

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedOwnerRefusals(t *testing.T) {
	for name, arrange := range map[string]func(*testing.T, *selfStartedFixture){
		"newer prompt": func(t *testing.T, f *selfStartedFixture) {
			f.prompt(t, "newer")
			f.wake(t, "text")
		},
		"revisited step": func(t *testing.T, f *selfStartedFixture) {
			task, err := f.repo.GetTask(t.Context(), "task")
			require.NoError(t, err)
			for _, step := range []string{"step-b", "step-a"} {
				task.WorkflowStepID = step
				require.NoError(t, f.repo.UpdateTask(t.Context(), task))
			}
			f.commitRoute(t, 2)
			f.wake(t, "text")
		},
		"replaced owner epoch": func(t *testing.T, f *selfStartedFixture) {
			f.commitRoute(t, 2)
			f.wake(t, "tool call")
		},
		"owner epoch replaced after wake": func(t *testing.T, f *selfStartedFixture) {
			f.wake(t, "text")
			f.commitRoute(t, 2)
		},
		"accepted unpublished prompt": func(t *testing.T, f *selfStartedFixture) {
			createStepCompleteRecoveryTurn(t, f.repo, "unpublished", "task", "session")
			_, err := f.repo.DB().Exec(`UPDATE task_session_turns SET metadata = json_set(metadata,
				'$.prompt_dispatch_pending', json('true'), '$.prompt_dispatch_attempted', json('true')) WHERE id = 'unpublished'`)
			require.NoError(t, err)
			require.NoError(t, f.repo.CompleteTurn(t.Context(), "unpublished"))
			f.wake(t, "text")
		},
		"unrecorded continuation": func(t *testing.T, f *selfStartedFixture) {
			id := f.wake(t, "text")
			_, err := f.repo.DB().Exec(`UPDATE task_session_turns SET metadata = json_remove(metadata, '$.workflow_invocation_turn_id') WHERE id = ?`, id)
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSelfStartedFixture(t)
			arrange(t, f)
			require.Equal(t, ws.ErrorCodeValidation, f.signal(t, "session", selfStartedPrompt)["code"])
			require.Equal(t, "stale", f.wait(t, "session", selfStartedPrompt)["status"])
			f.requireUntouched(t)
		})
	}
	t.Run("peer session", func(t *testing.T) {
		f := newSelfStartedFixture(t)
		now := time.Now().UTC()
		require.NoError(t, f.repo.CreateTaskSession(t.Context(), &models.TaskSession{
			ID: "peer", TaskID: "task", State: models.TaskSessionStateRunning, StartedAt: now, UpdatedAt: now,
			Metadata: map[string]any{models.SessionMetaKeyAdHoc: true},
		}))
		f.wake(t, "text")
		require.Equal(t, ws.ErrorCodeInternalError, f.signal(t, "peer", selfStartedPrompt)["code"])
		require.Equal(t, "stale", f.wait(t, "peer", selfStartedPrompt)["status"])

		createStepCompleteRecoveryTurn(t, f.repo, "peer-prompt", "task", "peer")
		require.NoError(t, f.repo.CompleteTurn(t.Context(), "peer-prompt"))
		woken, err := f.svc.StartTurn(models.WithTurnDeliveryOrigin(t.Context(),
			models.TurnDeliveryOrigin{StreamID: "peer-stream", Sequence: 1}), "peer")
		require.NoError(t, err)
		require.NotContains(t, woken.Metadata, models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart)
		require.Empty(t, woken.Metadata[models.TurnMetaKeyWorkflowInvocationTurnID])
		require.Equal(t, ws.ErrorCodeValidation, f.signal(t, "peer", "peer-prompt")["code"])
		require.Equal(t, "stale", f.wait(t, "peer", "peer-prompt")["status"])
		peer, err := f.repo.GetTaskSession(t.Context(), "peer")
		require.NoError(t, err)
		_, pending := models.LoadPendingStepSignal(peer.Metadata)
		require.False(t, pending)
		f.requireUntouched(t)
	})
}

// @covers AC-TASKS-STEP-AUTHORITY-001.3
func TestSelfStartedOwnerReceiptAfterNewerPrompt(t *testing.T) {
	f := newSelfStartedFixture(t)
	current := f.wake(t, "text")
	accepted := f.signal(t, "session", selfStartedPrompt)
	require.Equal(t, true, accepted["accepted"], "response: %v", accepted)
	require.NoError(t, f.repo.CompleteTurn(t.Context(), current))
	f.prompt(t, "newer")

	retry := f.signal(t, "session", selfStartedPrompt)
	require.Equal(t, "already_signaled", retry["reason"], "response: %v", retry)
	require.Equal(t, accepted["signal_id"], retry["signal_id"])
	require.Equal(t, "stale", f.wait(t, "session", selfStartedPrompt)["status"])
	require.NotEqual(t, "already_signaled", f.signal(t, "session", "newer")["reason"])
}

func (f *selfStartedFixture) requireUntouched(t *testing.T) {
	t.Helper()
	session, err := f.repo.GetTaskSession(t.Context(), "session")
	require.NoError(t, err)
	_, pending := models.LoadPendingStepSignal(session.Metadata)
	require.False(t, pending)
	_, receipt := models.LoadStepCompletionReceipt(session.Metadata)
	require.False(t, receipt)
	var waits int
	require.NoError(t, f.repo.DB().QueryRow(`SELECT COUNT(*) FROM workflow_waits`).Scan(&waits))
	require.Zero(t, waits)
}
