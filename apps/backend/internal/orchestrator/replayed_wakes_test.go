package orchestrator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	eventbus "github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestReplayKeepsAgentStartedTurnsSeparate(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const (
		taskID      = "replay-wakes-task"
		sessionID   = "replay-wakes-session"
		executionID = "replay-wakes-execution"
		incarnation = "replay-wakes-incarnation"
		streamID    = "replay-wakes-stream"
	)
	seedSession(t, repo, taskID, sessionID, "step1", incarnation)
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	session.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, repo.UpdateTaskSession(ctx, session))
	now := time.Now().UTC()
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: sessionID, IncarnationID: incarnation, Generation: 1,
		NativeSessionID: "native-replay", CreationReason: "test",
		CreatedAt: now, CommittedAt: now,
	}))
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)

	events := replayWakeEvents(t, sessionID, incarnation, streamID, now)
	stream := journal.Stream{
		SessionID: sessionID, IncarnationID: incarnation, HarnessGeneration: 1,
		StreamID: streamID, HighWater: uint64(len(events)), FirstRetained: 1,
	}
	client := newReplayWakeServer(t, events, stream)

	log := testLogger()
	memoryBus := eventbus.NewMemoryEventBus(log)
	t.Cleanup(memoryBus.Close)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentMgr := &mockAgentManager{
		repoForExecutionLookup: repo,
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) {
			return executionID, nil
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentMgr)
	svc.turnService = &repoTurnService{repo: repo}
	svc.messageCreator = newServiceBackedMessageCreator(repo)
	svc.eventBus = memoryBus

	w := watcher.NewWatcher(memoryBus, watcher.EventHandlers{
		OnAgentReady:       svc.handleAgentReady,
		OnAgentStreamEvent: svc.handleAgentStreamEvent,
	}, "replayed-wakes-test", log)
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { require.NoError(t, w.Stop()) })

	manager := lifecycle.NewManager(nil, memoryBus, nil, nil, nil, nil,
		lifecycle.ExecutorFallbackWarn, t.TempDir(), log)
	t.Cleanup(func() { _ = manager.Stop() })
	manager.SetAgentDeliveryRepository(repo)
	manager.SetExecutorRunningWriter(repo)

	execution := &lifecycle.AgentExecution{
		ID: executionID, TaskID: taskID, SessionID: sessionID,
		Status: v1.AgentStatusReady, StartedAt: now,
		DeliveryMode:              lifecycle.DurableDeliveryV1,
		DeliveryStreamID:          streamID,
		DeliveryIncarnationID:     incarnation,
		DeliveryHarnessGeneration: 1,
		DeliveryDescriptor: &agentctl.DeliveryStatus{
			SessionID: sessionID, IncarnationID: incarnation,
			HarnessGeneration: 1, StreamID: streamID, Stream: &stream,
		},
	}
	execution.SetAgentCtlClientForTesting(client)
	execution.MarkSessionInitializedForTesting()
	execution.SetACPSessionIDForTesting("native-replay")
	require.NoError(t, manager.ExecutionStoreForTesting().Add(execution))

	require.NoError(t, manager.ReplayRecoveredDeliveryForTesting(ctx, execution))

	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, turns, 2, "two delayed wakes must remain two separate turns")
	for _, turn := range turns {
		require.NotNil(t, turn.CompletedAt, "each delayed wake turn must be completed")
	}
	messages, err := repo.ListMessages(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 4, "each wake must persist its text and tool call once")

	byTurn := map[string][]*models.Message{}
	for _, message := range messages {
		require.NotEmpty(t, message.TurnID, "each wake row must belong to a turn")
		byTurn[message.TurnID] = append(byTurn[message.TurnID], message)
	}
	require.Len(t, byTurn, 2, "each turn must own only its own rows")
	want := []map[string]bool{
		{"first wake": true, "First command": true},
		{"second wake": true, "Second command": true},
	}
	for _, turn := range turns {
		owned := byTurn[turn.ID]
		require.Len(t, owned, 2, "turn %s must own exactly its text and tool rows", turn.ID)
		got := map[string]bool{}
		for _, message := range owned {
			got[message.Content] = true
		}
		require.Contains(t, want, got, "turn %s owns rows from another wake: %v", turn.ID, got)
	}
}

func replayWakeEvents(
	t *testing.T,
	sessionID, incarnation, streamID string,
	createdAt time.Time,
) []journal.Event {
	t.Helper()
	type wake struct {
		text    string
		command string
		toolID  string
	}
	wakes := []wake{
		{text: "first wake", command: "First command", toolID: "wake-tool-1"},
		{text: "second wake", command: "Second command", toolID: "wake-tool-2"},
	}
	events := make([]journal.Event, 0, len(wakes)*3)
	sequence := uint64(0)
	appendEvent := func(agent streams.AgentEvent, terminal bool) {
		sequence++
		payload, err := json.Marshal(agent)
		require.NoError(t, err)
		events = append(events, journal.Event{
			SessionID: sessionID, IncarnationID: incarnation, HarnessGeneration: 1,
			StreamID: streamID, Sequence: sequence, Type: agent.Type, Payload: payload,
			Terminal: terminal, CreatedAt: createdAt.Add(time.Duration(sequence) * time.Second),
		})
	}
	for index, wake := range wakes {
		appendEvent(streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, SessionID: "native-replay",
			Text: wake.text, ProtocolMessageID: "wake-message-" + strconv.Itoa(index+1),
		}, false)
		shell := streams.NewShellExec("echo "+wake.text, "/tmp", wake.command, 0, false)
		appendEvent(streams.AgentEvent{
			Type: streams.EventTypeToolCall, SessionID: "native-replay",
			ToolCallID: wake.toolID, ToolTitle: wake.command, ToolStatus: "in_progress",
			NormalizedPayload: shell,
		}, false)
		appendEvent(streams.AgentEvent{
			Type: streams.EventTypeComplete, SessionID: "native-replay",
			Data: map[string]any{
				streams.AgentEventDataSynthetic:       true,
				streams.AgentEventDataSyntheticReason: streams.SyntheticReasonAsyncTurnIdle,
			},
		}, true)
	}
	return events
}

func newReplayWakeServer(t *testing.T, events []journal.Event, stream journal.Stream) *agentctl.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/delivery/stream/ack":
			if r.Method != http.MethodPost {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case "/api/v1/agent/delivery/stream":
			after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
			if err != nil {
				http.Error(w, "invalid cursor", http.StatusBadRequest)
				return
			}
			limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
			if err != nil || limit <= 0 {
				http.Error(w, "invalid limit", http.StatusBadRequest)
				return
			}
			start := int(after)
			if start > len(events) {
				start = len(events)
			}
			end := start + limit
			if end > len(events) {
				end = len(events)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(struct {
				Events []journal.Event `json:"events"`
				Stream journal.Stream  `json:"stream"`
			}{events[start:end], stream})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	return agentctl.NewClient(address.Hostname(), port, testLogger())
}
