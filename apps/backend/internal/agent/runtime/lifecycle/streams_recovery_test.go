package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	recoverySessionID   = "recovery-session"
	recoveryIncarnation = "recovery-incarnation"
	recoveryStreamID    = "recovery-stream"
)

type recoveryStreamRepository struct {
	mu        sync.Mutex
	cursor    models.AgentDeliveryCursor
	received  map[int64]*models.AgentDeliveryEvent
	attempts  map[int64]int
	projected map[int64]int
	fail      func(event *models.AgentDeliveryEvent, attempt int) error
}

func newRecoveryStreamRepository() *recoveryStreamRepository {
	return &recoveryStreamRepository{
		cursor: models.AgentDeliveryCursor{
			StreamID: recoveryStreamID, SessionID: recoverySessionID,
			IncarnationID: recoveryIncarnation, HarnessGeneration: 1,
		},
		received:  map[int64]*models.AgentDeliveryEvent{},
		attempts:  map[int64]int{},
		projected: map[int64]int{},
	}
}

func (r *recoveryStreamRepository) ReceiveAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ int64,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if event == nil {
		return false, errors.New("event is required")
	}
	if _, exists := r.received[event.Sequence]; exists {
		return false, nil
	}
	copyEvent := *event
	copyEvent.Payload = append([]byte(nil), event.Payload...)
	r.received[event.Sequence] = &copyEvent
	if event.Sequence > r.cursor.ReceivedSequence {
		r.cursor.ReceivedSequence = event.Sequence
	}
	return true, nil
}

func (r *recoveryStreamRepository) GetAgentDeliveryCursor(
	context.Context,
	string,
) (*models.AgentDeliveryCursor, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cursor := r.cursor
	return &cursor, nil
}

func (r *recoveryStreamRepository) ProjectAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return true, r.projectLocked(event)
}

func (r *recoveryStreamRepository) ProjectCanonicalAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (models.CanonicalAgentDeliveryProjectionResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.projectLocked(event); err != nil {
		return models.CanonicalAgentDeliveryProjectionResult{}, err
	}
	return models.CanonicalAgentDeliveryProjectionResult{
		CanonicalMessageID: fmt.Sprintf("recovery-message-%d", event.Sequence),
	}, nil
}

func (r *recoveryStreamRepository) projectLocked(event *models.AgentDeliveryEvent) error {
	if event == nil {
		return errors.New("event is required")
	}
	r.attempts[event.Sequence]++
	if r.fail != nil {
		if err := r.fail(event, r.attempts[event.Sequence]); err != nil {
			return err
		}
	}
	r.projected[event.Sequence]++
	if event.Sequence > r.cursor.ProjectedSequence {
		r.cursor.ProjectedSequence = event.Sequence
	}
	return nil
}

func (r *recoveryStreamRepository) snapshot() (attempts, projected map[int64]int, projectedCursor int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attemptsCopy := make(map[int64]int, len(r.attempts))
	for sequence, count := range r.attempts {
		attemptsCopy[sequence] = count
	}
	projectedCopy := make(map[int64]int, len(r.projected))
	for sequence, count := range r.projected {
		projectedCopy[sequence] = count
	}
	return attemptsCopy, projectedCopy, r.cursor.ProjectedSequence
}

type recoveryStreamPeer struct {
	server      *httptest.Server
	client      *agentctl.Client
	holdStatus  bool
	unreachable bool
	statusSeen  chan struct{}
	statusOnce  sync.Once
	release     chan struct{}
	releaseOnce sync.Once

	mu          sync.Mutex
	frames      []agentctl.AgentEvent
	connections []uint64
	acks        []uint64
	statusCalls int
	conns       []*websocket.Conn
}

func newRecoveryStreamPeer(t *testing.T, frames []agentctl.AgentEvent) *recoveryStreamPeer {
	t.Helper()
	peer := &recoveryStreamPeer{
		frames:     append([]agentctl.AgentEvent(nil), frames...),
		statusSeen: make(chan struct{}),
		release:    make(chan struct{}),
	}
	highWater := uint64(0)
	for _, frame := range peer.frames {
		if frame.DeliverySequence > highWater {
			highWater = frame.DeliverySequence
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		peer.mu.Lock()
		peer.statusCalls++
		hold := peer.holdStatus
		unreachable := peer.unreachable
		peer.mu.Unlock()
		if unreachable {
			http.Error(w, "agentctl unavailable", http.StatusServiceUnavailable)
			return
		}
		if hold {
			peer.statusOnce.Do(func() { close(peer.statusSeen) })
			select {
			case <-peer.release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"agent_status":"running"}`))
	})
	mux.HandleFunc("/api/v1/agent/delivery", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(journal.RecoveryDescriptor{
			StorageCapability: journal.StorageCapability{Version: journal.CurrentProtocolVersion, Durable: true},
			ProcessManagerID:  "recovery-process-manager",
			SessionID:         recoverySessionID,
			IncarnationID:     recoveryIncarnation,
			HarnessGeneration: 1,
			StreamID:          recoveryStreamID,
			Stream: &journal.Stream{
				SessionID: recoverySessionID, IncarnationID: recoveryIncarnation,
				HarnessGeneration: 1, StreamID: recoveryStreamID,
				HighWater: highWater, FirstRetained: 1,
			},
		})
	})
	mux.HandleFunc("/api/v1/agent/delivery/stream/ack", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var ack struct {
			StreamID string `json:"stream_id"`
			Sequence uint64 `json:"sequence"`
		}
		if err := json.NewDecoder(r.Body).Decode(&ack); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		peer.mu.Lock()
		peer.acks = append(peer.acks, ack.Sequence)
		peer.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/v1/mcp/refresh-catalog", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux.HandleFunc("/api/v1/agent/stream", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		peer.mu.Lock()
		peer.conns = append(peer.conns, conn)
		frames := append([]agentctl.AgentEvent(nil), peer.frames...)
		peer.mu.Unlock()
		defer func() { _ = conn.Close() }()
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		peer.mu.Lock()
		peer.connections = append(peer.connections, after)
		peer.mu.Unlock()
		for _, frame := range frames {
			if frame.DeliverySequence <= after {
				continue
			}
			data, err := json.Marshal(frame)
			if err != nil {
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
				return
			}
		}
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	})
	peer.server = httptest.NewServer(mux)
	address, err := url.Parse(peer.server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	peer.client = agentctl.NewClient(address.Hostname(), port, newTestLogger())
	t.Cleanup(func() {
		peer.releaseOnce.Do(func() { close(peer.release) })
		peer.client.Close()
		peer.mu.Lock()
		for _, conn := range peer.conns {
			_ = conn.Close()
		}
		peer.mu.Unlock()
		peer.server.Close()
	})
	return peer
}

func (p *recoveryStreamPeer) connectionCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.connections)
}

func (p *recoveryStreamPeer) statusCallCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.statusCalls
}

func (p *recoveryStreamPeer) setUnreachable(unreachable bool) {
	p.mu.Lock()
	p.unreachable = unreachable
	p.mu.Unlock()
}

func (p *recoveryStreamPeer) connectionAfters() []uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]uint64(nil), p.connections...)
}

func (p *recoveryStreamPeer) ackMax() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	maxAck := uint64(0)
	for _, sequence := range p.acks {
		if sequence > maxAck {
			maxAck = sequence
		}
	}
	return maxAck
}

func recoveryFrame(sequence uint64, text string) agentctl.AgentEvent {
	return agentctl.AgentEvent{
		Type:                      streams.EventTypeMessageChunk,
		SessionID:                 recoverySessionID,
		Text:                      text,
		DeliveryStreamID:          recoveryStreamID,
		DeliveryIncarnationID:     recoveryIncarnation,
		DeliveryHarnessGeneration: 1,
		DeliverySequence:          sequence,
	}
}

func newRecoveryTestExecution(peer *recoveryStreamPeer) *AgentExecution {
	execution := &AgentExecution{
		ID: "recovery-execution", TaskID: "recovery-task", SessionID: recoverySessionID,
		Status: v1.AgentStatusReady, StartedAt: time.Now().UTC(),
		DeliveryMode:              DurableDeliveryV1,
		DeliveryStreamID:          recoveryStreamID,
		DeliveryIncarnationID:     recoveryIncarnation,
		DeliveryHarnessGeneration: 1,
		promptDoneCh:              make(chan PromptCompletionSignal, 4),
		agentctl:                  peer.client,
	}
	execution.MarkSessionInitializedForTesting()
	return execution
}

func TestIdleStreamRecoversAfterProcessingFailure(t *testing.T) {
	peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{
		recoveryFrame(1, "first recovered chunk"),
		recoveryFrame(2, "second recovered chunk"),
	})
	repository := newRecoveryStreamRepository()
	repository.fail = func(event *models.AgentDeliveryEvent, attempt int) error {
		if event.Sequence == 1 && attempt == 1 {
			return errors.New("transient projection failure")
		}
		return nil
	}
	streamsManager := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
	streamsManager.setAgentDeliveryRepository(repository)
	streamsManager.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(streamsManager.Wait)
	execution := newRecoveryTestExecution(peer)

	require.NoError(t, streamsManager.dialUpdatesStream(execution, nil, updatesStreamDialOptions{}))
	require.Eventually(t, func() bool {
		attempts, projected, cursor := repository.snapshot()
		return peer.connectionCount() == 2 &&
			cursor == 2 &&
			projected[1] == 1 && projected[2] == 1 &&
			attempts[1] == 2 && attempts[2] == 1
	}, 3*time.Second, 5*time.Millisecond,
		"a processing failure must re-attach from the projected cursor without resending a prompt")

	_, projected, cursor := repository.snapshot()
	require.Equal(t, int64(2), cursor)
	require.Equal(t, map[int64]int{1: 1, 2: 1}, projected)
	require.Equal(t, 2, peer.connectionCount())
	require.Zero(t, execution.promptGenerationSnapshot(), "recovery must not send a prompt")
}

func TestStreamRecoveryStopsAfterRepeatedEventFailure(t *testing.T) {
	t.Run("third failure at one cursor blocks and reports once", func(t *testing.T) {
		peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{recoveryFrame(1, "poison event")})
		repository := newRecoveryStreamRepository()
		repository.fail = func(event *models.AgentDeliveryEvent, _ int) error {
			if event.Sequence == 1 {
				return errors.New("permanent projection failure")
			}
			return nil
		}
		manager, eventBus := createTestManagerWithTracking()
		t.Cleanup(func() {
			manager.closeStopCh()
			manager.streamManager.Wait()
		})
		manager.streamManager.setAgentDeliveryRepository(repository)
		manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
		execution := newRecoveryTestExecution(peer)
		execution.promptGeneration = 5
		execution.promptCompletionGeneration = 5
		require.NoError(t, manager.executionStore.Add(execution))

		require.NoError(t, manager.streamManager.dialUpdatesStream(execution, nil, updatesStreamDialOptions{}))
		require.Eventually(t, func() bool {
			_, projected, cursor := repository.snapshot()
			return peer.connectionCount() == 3 &&
				cursor == 0 && len(projected) == 0 &&
				publishedSubjectCount(eventBus, events.AgentctlError) == 1 &&
				executionStatus(manager, execution.ID) == v1.AgentStatusFailed
		}, 3*time.Second, 5*time.Millisecond,
			"three failures at one cursor must stop recovery and publish the recovery error once")

		time.Sleep(50 * time.Millisecond)
		_, projected, cursor := repository.snapshot()
		require.Equal(t, 3, peer.connectionCount(), "blocked recovery must not dial again")
		require.Equal(t, int64(0), cursor, "the failing event cursor must not advance")
		require.Empty(t, projected, "the failing event must not be projected")
		require.Equal(t, 1, publishedSubjectCount(eventBus, events.AgentctlError))
		require.LessOrEqual(t, peer.ackMax(), uint64(0), "the failing event must not be acknowledged")
	})

	t.Run("cursor progress resets the failure count", func(t *testing.T) {
		peer := newRecoveryStreamPeer(t, []agentctl.AgentEvent{
			recoveryFrame(1, "first event"),
			recoveryFrame(2, "poison second event"),
		})
		repository := newRecoveryStreamRepository()
		repository.fail = func(event *models.AgentDeliveryEvent, attempt int) error {
			switch event.Sequence {
			case 1:
				if attempt <= 2 {
					return errors.New("first event fails twice")
				}
				return nil
			case 2:
				return errors.New("second event always fails")
			default:
				return nil
			}
		}
		manager, eventBus := createTestManagerWithTracking()
		t.Cleanup(func() {
			manager.closeStopCh()
			manager.streamManager.Wait()
		})
		manager.streamManager.setAgentDeliveryRepository(repository)
		manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
		execution := newRecoveryTestExecution(peer)
		execution.promptGeneration = 5
		execution.promptCompletionGeneration = 5
		require.NoError(t, manager.executionStore.Add(execution))

		require.NoError(t, manager.streamManager.dialUpdatesStream(execution, nil, updatesStreamDialOptions{}))
		require.Eventually(t, func() bool {
			_, projected, cursor := repository.snapshot()
			return peer.connectionCount() == 5 &&
				cursor == 1 && projected[1] == 1 && projected[2] == 0 &&
				publishedSubjectCount(eventBus, events.AgentctlError) == 1 &&
				executionStatus(manager, execution.ID) == v1.AgentStatusFailed
		}, 3*time.Second, 5*time.Millisecond,
			"cursor progress must reset the failure count before the new cursor reaches its own limit")

		time.Sleep(50 * time.Millisecond)
		_, projected, cursor := repository.snapshot()
		require.Equal(t, 5, peer.connectionCount(), "the new cursor's third failure must block")
		require.Equal(t, int64(1), cursor, "the second event cursor must stay unchanged")
		require.Equal(t, 1, projected[1])
		require.Zero(t, projected[2])
		require.Equal(t, 1, publishedSubjectCount(eventBus, events.AgentctlError))
		require.LessOrEqual(t, peer.ackMax(), uint64(1), "the failing second event must not be acknowledged")
	})
}

func TestStreamRecoverySkipsIneligibleExecutions(t *testing.T) {
	releaseStatus := func(peer *recoveryStreamPeer) {
		peer.releaseOnce.Do(func() { close(peer.release) })
	}

	t.Run("one live execution admits one worker and one socket", func(t *testing.T) {
		peer := newRecoveryStreamPeer(t, nil)
		peer.holdStatus = true
		t.Cleanup(func() { releaseStatus(peer) })
		streamsManager := newReattachTestManager(t)
		execution := newRecoveryTestExecution(peer)

		require.True(t, streamsManager.scheduleStreamReattach(execution, errStreamDrop, 0, streamRecoveryStarterDrop))
		select {
		case <-peer.statusSeen:
		case <-time.After(2 * time.Second):
			t.Fatal("first recovery worker did not reach the status probe")
		}
		require.False(t, streamsManager.scheduleStreamReattach(execution, errStreamDrop, 0, streamRecoveryStarterDrop),
			"a second recovery must not start a second worker for the same execution")
		releaseStatus(peer)

		require.Eventually(t, func() bool {
			return peer.connectionCount() == 1 && peer.client.HasAgentStream()
		}, 3*time.Second, 5*time.Millisecond, "the live execution must attach one stream")
		require.Equal(t, 1, peer.connectionCount())
	})

	t.Run("ineligible executions are not dialed", func(t *testing.T) {
		cases := []struct {
			name  string
			build func(t *testing.T, peer *recoveryStreamPeer, streamsManager *StreamManager) (*AgentExecution, uint64)
		}{
			{
				name: "stopped",
				build: func(t *testing.T, peer *recoveryStreamPeer, _ *StreamManager) (*AgentExecution, uint64) {
					execution := newRecoveryTestExecution(peer)
					execution.Status = v1.AgentStatusStopped
					return execution, 0
				},
			},
			{
				name: "retired runtime",
				build: func(t *testing.T, peer *recoveryStreamPeer, streamsManager *StreamManager) (*AgentExecution, uint64) {
					execution := newRecoveryTestExecution(peer)
					execution.ID = "retired-execution"
					streamsManager.isExecutionCurrent = func(current *AgentExecution) bool {
						return current.ID != execution.ID
					}
					return execution, 0
				},
			},
			{
				name: "superseded startup",
				build: func(t *testing.T, peer *recoveryStreamPeer, _ *StreamManager) (*AgentExecution, uint64) {
					execution := newRecoveryTestExecution(peer)
					execution.startupAttemptGeneration = 2
					return execution, 1
				},
			},
			{
				name: "legacy delivery",
				build: func(t *testing.T, peer *recoveryStreamPeer, _ *StreamManager) (*AgentExecution, uint64) {
					execution := newRecoveryTestExecution(peer)
					execution.DeliveryMode = DurableDeliveryLegacy
					return execution, 0
				},
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				peer := newRecoveryStreamPeer(t, nil)
				streamsManager := newReattachTestManager(t)
				execution, generation := tc.build(t, peer, streamsManager)
				require.False(t, streamsManager.scheduleStreamReattach(execution, errStreamDrop, generation, streamRecoveryStarterDrop))
				require.Never(t, func() bool {
					return peer.statusCallCount() != 0 || peer.connectionCount() != 0
				}, 100*time.Millisecond, 5*time.Millisecond, "ineligible execution must not be probed or dialed")
			})
		}
	})
}

func TestExhaustedTransportRetriesInIdleDoNotPublishError(t *testing.T) {
	manager, eventBus := createTestManagerWithTracking()
	execution := createTestExecution("idle-exhausted-execution", "idle-exhausted-task", "idle-exhausted-session")
	execution.Status = v1.AgentStatusReady
	execution.promptGeneration = 5
	execution.promptCompletionGeneration = 5
	execution.MarkSessionInitializedForTesting()
	require.NoError(t, manager.executionStore.Add(execution))

	manager.handleStreamDisconnectWithAttempt(
		execution,
		fmt.Errorf("%w: %w", errStreamTransportRetriesExhausted, errStreamDrop),
		5,
		"",
		nil,
	)

	require.Equal(t, v1.AgentStatusReady, executionStatus(manager, execution.ID))
	require.Zero(t, publishedSubjectCount(eventBus, events.AgentctlError),
		"exhausted transport retries in an idle session must not publish a recovery error")
}

func publishedSubjectCount(eventBus *MockEventBusWithTracking, subject string) int {
	eventBus.mu.Lock()
	defer eventBus.mu.Unlock()
	count := 0
	for _, published := range eventBus.PublishedEvents {
		if published.Subject == subject {
			count++
		}
	}
	return count
}

func executionStatus(manager *Manager, executionID string) v1.AgentStatus {
	var status v1.AgentStatus
	_ = manager.executionStore.WithRLock(executionID, func(execution *AgentExecution) {
		status = execution.Status
	})
	return status
}

func failedRecoveryProcessor(manager *Manager, execution *AgentExecution, err error) *streamEventProcessor {
	processor := newStreamEventProcessor(
		manager.streamManager, context.Background(), execution, execution.agentctl,
		manager.streamManager.deliveryRepository(), execution.startupAttemptSnapshot(), nil,
	)
	processor.fail(err)
	return processor
}

func waitStreamReattachReleased(t *testing.T, execution *AgentExecution) {
	t.Helper()
	require.Eventually(t, func() bool {
		execution.streamReattachMu.Lock()
		defer execution.streamReattachMu.Unlock()
		return !execution.streamReattachActive
	}, 3*time.Second, time.Millisecond, "re-attach worker must release its execution")
}

func TestStreamRecoveryBlockedDuringActiveRetryReportsOnce(t *testing.T) {
	peer := newRecoveryStreamPeer(t, nil)
	peer.holdStatus = true
	manager, eventBus := createTestManagerWithTracking()
	t.Cleanup(func() {
		peer.releaseOnce.Do(func() { close(peer.release) })
	})
	t.Cleanup(func() {
		manager.closeStopCh()
		manager.streamManager.Wait()
	})
	manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond, 20 * time.Millisecond}
	execution := newRecoveryTestExecution(peer)
	execution.promptGeneration = 5
	execution.promptCompletionGeneration = 5
	require.NoError(t, manager.executionStore.Add(execution))

	manager.streamManager.handleUpdatesStreamDrop(
		context.Background(), execution, failedRecoveryProcessor(manager, execution, errors.New("poison")), 0, nil,
	)
	select {
	case <-peer.statusSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("re-attach worker did not reach the status probe")
	}
	for range 2 {
		manager.streamManager.handleUpdatesStreamDrop(
			context.Background(), execution, failedRecoveryProcessor(manager, execution, errors.New("poison")), 0, nil,
		)
	}
	require.Equal(t, 1, publishedSubjectCount(eventBus, events.AgentctlError))
	require.Equal(t, v1.AgentStatusFailed, executionStatus(manager, execution.ID))

	peer.server.CloseClientConnections()
	waitStreamReattachReleased(t, execution)
	require.Equal(t, 1, publishedSubjectCount(eventBus, events.AgentctlError),
		"a blocked startup generation must report its recovery error exactly once")
}

func TestStreamRetryExhaustionOnProcessingFailureStaysSilentWhenIdle(t *testing.T) {
	for _, generation := range []uint64{0, 5} {
		t.Run(fmt.Sprintf("generation_%d", generation), func(t *testing.T) {
			peer := newRecoveryStreamPeer(t, nil)
			peer.server.Close()
			manager, eventBus := createTestManagerWithTracking()
			t.Cleanup(func() {
				manager.closeStopCh()
				manager.streamManager.Wait()
			})
			manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
			execution := newRecoveryTestExecution(peer)
			execution.promptGeneration = generation
			if generation != 0 {
				execution.promptCompletionGeneration = generation
			}
			require.NoError(t, manager.executionStore.Add(execution))

			manager.streamManager.handleUpdatesStreamDrop(
				context.Background(), execution, failedRecoveryProcessor(manager, execution, errors.New("transient")), 0, nil,
			)
			waitStreamReattachReleased(t, execution)
			require.Equal(t, v1.AgentStatusReady, executionStatus(manager, execution.ID),
				"exhausted retries must leave an idle session ready for the stream check")
			require.Zero(t, publishedSubjectCount(eventBus, events.AgentctlError),
				"exhausted retries in an idle session must not publish an error")
		})
	}

	t.Run("active_prompt_still_reports", func(t *testing.T) {
		peer := newRecoveryStreamPeer(t, nil)
		peer.server.Close()
		manager, eventBus := createTestManagerWithTracking()
		t.Cleanup(func() {
			manager.closeStopCh()
			manager.streamManager.Wait()
		})
		manager.streamManager.reattachBackoff = []time.Duration{time.Millisecond, time.Millisecond}
		execution := newRecoveryTestExecution(peer)
		execution.promptGeneration = 5
		require.NoError(t, manager.executionStore.Add(execution))

		manager.streamManager.handleUpdatesStreamDrop(
			context.Background(), execution, failedRecoveryProcessor(manager, execution, errors.New("transient")), 0, nil,
		)
		waitStreamReattachReleased(t, execution)
		require.Equal(t, v1.AgentStatusFailed, executionStatus(manager, execution.ID))
		require.Equal(t, 1, publishedSubjectCount(eventBus, events.AgentctlError))
	})
}
