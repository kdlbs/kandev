package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	eventbus "github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	sqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type scheduledLifecycleFixture struct {
	svc             *Service
	repo            *sqlite.Repository
	watcher         *watcher.Watcher
	manager         *lifecycle.Manager
	execution       *lifecycle.AgentExecution
	sessionID       string
	taskID          string
	messages        *mockMessageCreator
	agentMgr        *mockAgentManager
	eventBus        *eventbus.MemoryEventBus
	queuedSent      chan string
	queuedSnapshots chan []mockSessionMessage
}

func scheduledEventData() map[string]any {
	return map[string]any{
		streams.AgentEventDataSynthetic:       true,
		streams.AgentEventDataSyntheticReason: streams.SyntheticReasonOpencodeScheduledTurn,
		streams.AgentEventDataScheduledTurn:   true,
		"automation_id":                       "aut_1",
		"automation_run":                      1,
	}
}

func newScheduledLifecycleFixture(t *testing.T, suffix string) *scheduledLifecycleFixture {
	t.Helper()
	ctx := context.Background()
	repo := setupTestRepo(t)
	taskID, sessionID := "scheduled-task-"+suffix, "scheduled-session-"+suffix
	seedSession(t, repo, taskID, sessionID, "")
	execID := "scheduled-exec-" + suffix
	setSessionExecID(t, repo, sessionID, execID)
	_, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)

	log := testLogger()
	bus := eventbus.NewMemoryEventBus(log)
	queuedSent := make(chan string, 4)
	queuedSnapshots := make(chan []mockSessionMessage, 4)
	messages := &mockMessageCreator{}
	agentMgr := &mockAgentManager{
		isAgentRunning:         true,
		repoForExecutionLookup: repo,
	}
	agentMgr.promptAgentFunc = func(_ context.Context, _ string, prompt string, _ []v1.MessageAttachment, _ bool) (*executor.PromptResult, error) {
		messages.mu.Lock()
		snapshot := append([]mockSessionMessage(nil), messages.sessionMessages...)
		messages.mu.Unlock()
		queuedSnapshots <- snapshot
		queuedSent <- prompt
		return &executor.PromptResult{}, nil
	}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agentMgr)
	svc.executor = withTestCapabilities(executor.NewExecutor(agentMgr, repo, log, executor.ExecutorConfig{}))
	svc.eventBus = bus
	svc.messageCreator = messages

	w := watcher.NewWatcher(bus, watcher.EventHandlers{
		OnAgentReady:       svc.handleAgentReady,
		OnAgentStreamEvent: svc.handleAgentStreamEvent,
	}, "scheduled-lifecycle-test", log)
	require.NoError(t, w.Start(ctx))
	t.Cleanup(func() { require.NoError(t, w.Stop()) })

	manager := lifecycle.NewManager(nil, bus, nil, nil, nil, nil, lifecycle.ExecutorFallbackWarn, t.TempDir(), log)
	execution := &lifecycle.AgentExecution{
		ID: execID, TaskID: taskID, SessionID: sessionID,
		Status: v1.AgentStatusRunning, StartedAt: time.Now().UTC(),
	}
	execution.MarkSessionInitializedForTesting()
	require.NoError(t, manager.ExecutionStoreForTesting().Add(execution))
	return &scheduledLifecycleFixture{
		svc: svc, repo: repo, watcher: w, manager: manager, execution: execution,
		sessionID: sessionID, taskID: taskID, messages: messages, agentMgr: agentMgr,
		eventBus: bus, queuedSent: queuedSent, queuedSnapshots: queuedSnapshots,
	}
}

func (f *scheduledLifecycleFixture) injectScheduledStart(t *testing.T) {
	t.Helper()
	f.manager.HandleAgentEventForTesting(f.execution, streams.AgentEvent{
		Type: streams.EventTypeTurnStarted, SessionID: "ses-root",
		OperationID: "opencode-scheduled:aut_1:1", Data: scheduledEventData(),
	})
}

func (f *scheduledLifecycleFixture) injectScheduledUncertain(t *testing.T, reason string) {
	t.Helper()
	eventData := scheduledEventData()
	eventData[streams.AgentEventDataScheduledTurnReason] = reason
	f.manager.HandleAgentEventForTesting(f.execution, streams.AgentEvent{
		Type: streams.EventTypeScheduledTurnUncertain, SessionID: "ses-root",
		OperationID: "opencode-scheduled:aut_1:1", Data: eventData,
	})
}

func (f *scheduledLifecycleFixture) injectScheduledTerminal(t *testing.T, data map[string]any) {
	t.Helper()
	eventData := scheduledEventData()
	for k, v := range data {
		eventData[k] = v
	}
	f.manager.HandleAgentEventForTesting(f.execution, streams.AgentEvent{
		Type: streams.EventTypeComplete, SessionID: "ses-root",
		OperationID: "opencode-scheduled:aut_1:1", Data: eventData,
	})
}

func (f *scheduledLifecycleFixture) queueFollowUp(t *testing.T, content string) {
	t.Helper()
	ctx := context.Background()
	_, err := f.svc.messageQueue.QueueMessage(ctx, f.sessionID, f.taskID, content, "", "user", false, nil)
	require.NoError(t, err)
}

func (f *scheduledLifecycleFixture) sessionMessages() []mockSessionMessage {
	f.messages.mu.Lock()
	defer f.messages.mu.Unlock()
	return append([]mockSessionMessage(nil), f.messages.sessionMessages...)
}

func TestScheduledTurnFailurePersistsErrorBeforeQueuedDispatchThroughLifecycle(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "failure-queued")
	f.queueFollowUp(t, "queued after failure")
	f.injectScheduledStart(t)
	f.injectScheduledTerminal(t, map[string]any{
		"stop_reason": "error",
		"error":       "provider failed",
	})

	select {
	case prompt := <-f.queuedSent:
		require.Equal(t, "queued after failure", prompt)
		snapshot := <-f.queuedSnapshots
		require.Len(t, snapshot, 1, "terminal failure must persist before queued dispatch")
		require.Equal(t, "provider failed", snapshot[0].content)
		require.Equal(t, string(v1.MessageTypeError), snapshot[0].messageType)
	case <-time.After(5 * time.Second):
		t.Fatal("queued follow-up was not dispatched after scheduled failure")
	}

	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.content == "provider failed" {
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	// A replayed terminal has no scheduled ownership and cannot persist the
	// result a second time or dispatch another successor.
	f.injectScheduledTerminal(t, map[string]any{
		"stop_reason": "error",
		"error":       "provider failed",
	})
	require.Eventually(t, func() bool {
		count := 0
		for _, message := range f.sessionMessages() {
			if message.content == "provider failed" {
				count++
			}
		}
		return count == 1
	}, 5*time.Second, 10*time.Millisecond)
	select {
	case prompt := <-f.queuedSent:
		t.Fatalf("replayed terminal dispatched another prompt: %q", prompt)
	default:
	}
}

func TestScheduledTurnInterruptionPersistsReasonThroughLifecycle(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "interruption")
	f.injectScheduledStart(t)
	f.injectScheduledTerminal(t, map[string]any{
		"stop_reason": "cancelled",
		"reason":      "user",
	})
	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.content == "Scheduled turn interrupted: user" {
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, string(v1.MessageTypeError), f.sessionMessages()[0].messageType)
	session, err := f.repo.GetTaskSession(context.Background(), f.sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

func TestScheduledTurnProactiveUncertaintyWithoutTerminalPreservesQueuedInput(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "uncertain-no-terminal")
	f.queueFollowUp(t, "keep queued without terminal")
	f.injectScheduledStart(t)
	f.injectScheduledUncertain(t, "scheduled turn ownership was lost before replay")
	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.messageType == string(v1.MessageTypeStatus) &&
				message.metadata["scheduled_turn_uncertain"] == true {
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	select {
	case prompt := <-f.queuedSent:
		t.Fatalf("proactive uncertainty drained queued input without a provider terminal: %q", prompt)
	case <-time.After(150 * time.Millisecond):
	}
	status := f.svc.messageQueue.GetStatus(context.Background(), f.sessionID)
	require.Equal(t, 1, status.Count)
	require.Equal(t, "keep queued without terminal", status.Entries[0].Content)
}

func TestScheduledTurnUncertaintyPreservesQueuedInputThroughLifecycle(t *testing.T) {
	f := newScheduledLifecycleFixture(t, "uncertain")
	f.queueFollowUp(t, "keep queued while uncertain")
	f.injectScheduledStart(t)
	f.injectScheduledUncertain(t, "text offset gap")
	require.Eventually(t, func() bool {
		for _, message := range f.sessionMessages() {
			if message.messageType == string(v1.MessageTypeStatus) &&
				message.metadata["scheduled_turn_uncertain"] == true {
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	f.injectScheduledTerminal(t, map[string]any{
		"stop_reason": "end_turn",
	})
	require.Eventually(t, func() bool {
		status := f.svc.messageQueue.GetStatus(context.Background(), f.sessionID)
		session, err := f.repo.GetTaskSession(context.Background(), f.sessionID)
		return err == nil && status.Count == 1 &&
			session.State == models.TaskSessionStateWaitingForInput
	}, 5*time.Second, 10*time.Millisecond)
	select {
	case prompt := <-f.queuedSent:
		t.Fatalf("uncertain scheduled turn drained queued input: %q", prompt)
	case <-time.After(150 * time.Millisecond):
	}
	status := f.svc.messageQueue.GetStatus(context.Background(), f.sessionID)
	require.Equal(t, 1, status.Count)
	require.Equal(t, "keep queued while uncertain", status.Entries[0].Content)
	noticeCount := 0
	for _, message := range f.sessionMessages() {
		if message.messageType == string(v1.MessageTypeStatus) &&
			message.metadata["scheduled_turn_uncertain"] == true {
			noticeCount++
		}
	}
	require.Equal(t, 1, noticeCount, "uncertainty must be disclosed once for the run")
}
