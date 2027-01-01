package lifecycle

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
)

type continuityReplaySQLSession struct {
	cursor    models.AgentDeliveryCursor
	received  []*models.AgentDeliveryEvent
	projected []*models.AgentDeliveryEvent
}

// continuityReplayRepository is a per-stream SQL receipt store shared across
// controller restarts. It rejects sequence jumps and duplicates so a replay
// that leaps its cursor or projects an event twice fails the test.
type continuityReplayRepository struct {
	mu          sync.Mutex
	sessions    map[string]*continuityReplaySQLSession
	generations map[string]*models.HarnessSessionGeneration
}

func newContinuityReplayRepository() *continuityReplayRepository {
	return &continuityReplayRepository{
		sessions:    make(map[string]*continuityReplaySQLSession),
		generations: make(map[string]*models.HarnessSessionGeneration),
	}
}

func (r *continuityReplayRepository) addGeneration(sessionID, incarnationID string, generation uint64, nativeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.generations[sessionID+"|"+incarnationID] = &models.HarnessSessionGeneration{
		SessionID: sessionID, IncarnationID: incarnationID,
		Generation: int64(generation), NativeSessionID: nativeID,
	}
}

func (r *continuityReplayRepository) addStream(stream journal.Stream, generation uint64, nativeID string) {
	r.addGeneration(stream.SessionID, stream.IncarnationID, generation, nativeID)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[stream.StreamID] = &continuityReplaySQLSession{
		cursor: models.AgentDeliveryCursor{
			StreamID: stream.StreamID, SessionID: stream.SessionID,
			IncarnationID: stream.IncarnationID, HarnessGeneration: int64(stream.HarnessGeneration),
		},
	}
}

func (r *continuityReplayRepository) ReceiveAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ int64,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[event.StreamID]
	if session == nil {
		return false, fmt.Errorf("unknown delivery stream %q", event.StreamID)
	}
	for _, existing := range session.received {
		if existing.StreamID == event.StreamID && existing.Sequence == event.Sequence {
			return false, nil
		}
	}
	copyEvent := *event
	copyEvent.Payload = append([]byte(nil), event.Payload...)
	session.received = append(session.received, &copyEvent)
	return true, nil
}

func (r *continuityReplayRepository) GetAgentDeliveryCursor(
	_ context.Context,
	streamID string,
) (*models.AgentDeliveryCursor, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[streamID]
	if session == nil {
		return nil, sql.ErrNoRows
	}
	cursor := session.cursor
	return &cursor, nil
}

func (r *continuityReplayRepository) ProjectAgentDeliveryEvent(
	_ context.Context,
	event *models.AgentDeliveryEvent,
	_ *models.AgentDeliveryEffect,
) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[event.StreamID]
	if session == nil {
		return false, fmt.Errorf("unknown delivery stream %q", event.StreamID)
	}
	if event.Sequence != session.cursor.ProjectedSequence+1 {
		return false, fmt.Errorf("non-contiguous projection: have %d, got %d",
			session.cursor.ProjectedSequence, event.Sequence)
	}
	copyEvent := *event
	copyEvent.Payload = append([]byte(nil), event.Payload...)
	session.projected = append(session.projected, &copyEvent)
	session.cursor.ReceivedSequence = event.Sequence
	session.cursor.ProjectedSequence = event.Sequence
	return true, nil
}

func (r *continuityReplayRepository) GetCurrentHarnessSessionGeneration(
	_ context.Context,
	sessionID string,
	incarnationID string,
) (*models.HarnessSessionGeneration, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if generation := r.generations[sessionID+"|"+incarnationID]; generation != nil {
		copyGeneration := *generation
		return &copyGeneration, nil
	}
	return nil, models.ErrTaskSessionNotFound
}

func (r *continuityReplayRepository) ListAgentDeliverySubmissions(
	context.Context,
	string,
) ([]*models.AgentDeliverySubmission, error) {
	return nil, nil
}

func (r *continuityReplayRepository) projectedSequences(streamID string) []int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[streamID]
	if session == nil {
		return nil
	}
	sequences := make([]int64, len(session.projected))
	for index, event := range session.projected {
		sequences[index] = event.Sequence
	}
	return sequences
}

func (r *continuityReplayRepository) projectedCount(streamID string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if session := r.sessions[streamID]; session != nil {
		return session.cursor.ProjectedSequence
	}
	return 0
}

func (r *continuityReplayRepository) projectedEvent(streamID string, sequence uint64) *models.AgentDeliveryEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.sessions[streamID]
	if session == nil {
		return nil
	}
	for _, event := range session.projected {
		if event.Sequence == int64(sequence) {
			return event
		}
	}
	return nil
}

type continuityReplayPeer struct {
	association    agentctl.AgentSessionAssociation
	stream         journal.Stream
	events         []journal.Event
	pageSize       int
	firstRetained  uint64
	dropAtRequest  int
	rejectAck      bool
	statusMode     string
	replayRequests []uint64
	ackRequests    []uint64
	ackHighWater   uint64
	postSubmits    int
	projected      func(streamID string) int64
}

type continuityReplayServer struct {
	t        *testing.T
	host     string
	port     int
	server   *httptest.Server
	upgrader websocket.Upgrader

	mu    sync.Mutex
	peers map[string]*continuityReplayPeer
	conns []*websocket.Conn
}

func newContinuityReplayServer(t *testing.T) *continuityReplayServer {
	t.Helper()
	s := &continuityReplayServer{
		t:        t,
		peers:    make(map[string]*continuityReplayPeer),
		upgrader: websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }},
	}
	s.server = httptest.NewServer(http.HandlerFunc(s.serveHTTP))
	t.Cleanup(func() {
		s.mu.Lock()
		for _, conn := range s.conns {
			_ = conn.Close()
		}
		s.conns = nil
		s.mu.Unlock()
		s.server.Close()
	})
	host, portText, err := net.SplitHostPort(s.server.Listener.Addr().String())
	if err != nil {
		t.Fatalf("split httptest address: %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse httptest port: %v", err)
	}
	s.host, s.port = host, port
	return s
}

func (s *continuityReplayServer) addPeer(executionID string, peer *continuityReplayPeer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if peer.pageSize == 0 {
		peer.pageSize = 50
	}
	if peer.firstRetained == 0 {
		peer.firstRetained = 1
	}
	peer.stream.HighWater = uint64(len(peer.events))
	s.peers[executionID] = peer
}

func (s *continuityReplayServer) client(executionID, sessionID string) *agentctl.Client {
	return agentctl.NewClient(s.host, s.port, newTestLogger(),
		agentctl.WithExecutionID(executionID),
		agentctl.WithSessionID(sessionID))
}

func (s *continuityReplayServer) peerSnapshot(executionID string) continuityReplayPeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	peer := s.peers[executionID]
	if peer == nil {
		return continuityReplayPeer{}
	}
	copyPeer := *peer
	copyPeer.events = nil
	return copyPeer
}

func (s *continuityReplayServer) setPeer(executionID string, mutate func(*continuityReplayPeer)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if peer := s.peers[executionID]; peer != nil {
		mutate(peer)
	}
}

func (s *continuityReplayServer) serveHTTP(w http.ResponseWriter, r *http.Request) {
	executionID := r.Header.Get("X-Instance-ID")
	switch r.URL.Path {
	case "/api/v1/agent/stream":
		s.serveUpdatesStream(w, r)
	case "/api/v1/agent/session":
		s.serveAssociation(w, r, executionID)
	case "/api/v1/agent/delivery":
		s.serveDeliveryStatus(w, executionID)
	case "/api/v1/agent/delivery/stream":
		s.serveReplayPage(w, r, executionID)
	case "/api/v1/agent/delivery/stream/ack":
		s.serveAcknowledgment(w, r, executionID)
	case "/api/v1/agent/submissions":
		s.serveSubmissions(w, r, executionID)
	default:
		http.NotFound(w, r)
	}
}

func (s *continuityReplayServer) serveUpdatesStream(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.conns = append(s.conns, conn)
	s.mu.Unlock()
	for {
		if _, _, readErr := conn.ReadMessage(); readErr != nil {
			_ = conn.Close()
			return
		}
	}
}

func (s *continuityReplayServer) serveAssociation(w http.ResponseWriter, r *http.Request, executionID string) {
	s.mu.Lock()
	peer := s.peers[executionID]
	var association agentctl.AgentSessionAssociation
	if peer != nil {
		association = peer.association
		if peer.statusMode == continuityStatusForeignOwner {
			association.InstanceID = "foreign-instance"
		}
	}
	s.mu.Unlock()
	if peer == nil {
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(association)
}

const (
	continuityStatusMissingRoute = "missing-route"
	continuityStatusNotDurable   = "not-durable"
	continuityStatusUnavailable  = "unavailable"
	continuityStatusForeignOwner = "foreign-owner"
)

func (s *continuityReplayServer) serveDeliveryStatus(w http.ResponseWriter, executionID string) {
	s.mu.Lock()
	peer := s.peers[executionID]
	if peer == nil {
		s.mu.Unlock()
		http.NotFound(w, nil)
		return
	}
	status := agentctl.DeliveryStatus{
		StorageCapability: journal.StorageCapability{Version: journal.CurrentVersion, Durable: true, ReplayBytes: 1},
		SessionID:         peer.stream.SessionID, IncarnationID: peer.stream.IncarnationID,
		HarnessGeneration: peer.stream.HarnessGeneration, StreamID: peer.stream.StreamID,
	}
	stream := peer.stream
	stream.HighWater = uint64(len(peer.events))
	stream.FirstRetained = peer.firstRetained
	stream.Acknowledged = peer.ackHighWater
	status.Stream = &stream
	switch peer.statusMode {
	case continuityStatusMissingRoute:
		s.mu.Unlock()
		http.NotFound(w, nil)
		return
	case continuityStatusNotDurable:
		status.Durable = false
		status.Stream = nil
		status.Reason = durableDeliveryStorageNotDurable
	case continuityStatusUnavailable:
		status.Durable = false
		status.Stream = nil
		status.Reason = "storage_unavailable"
	case continuityStatusForeignOwner:
		status.SessionID = "foreign-session"
	}
	s.mu.Unlock()
	_ = json.NewEncoder(w).Encode(status)
}

func (s *continuityReplayServer) serveReplayPage(w http.ResponseWriter, r *http.Request, executionID string) {
	after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		http.Error(w, "invalid after", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	peer := s.peers[executionID]
	if peer == nil {
		s.mu.Unlock()
		http.NotFound(w, nil)
		return
	}
	peer.replayRequests = append(peer.replayRequests, after)
	if peer.dropAtRequest > 0 && len(peer.replayRequests) == peer.dropAtRequest {
		peer.dropAtRequest = 0
		s.mu.Unlock()
		http.Error(w, "simulated catch-up drop", http.StatusServiceUnavailable)
		return
	}
	page := make([]journal.Event, 0, peer.pageSize)
	for _, event := range peer.events {
		if event.Sequence <= after || event.Sequence < peer.firstRetained {
			continue
		}
		if len(page) >= peer.pageSize {
			break
		}
		page = append(page, event)
	}
	stream := peer.stream
	stream.HighWater = uint64(len(peer.events))
	stream.FirstRetained = peer.firstRetained
	stream.Acknowledged = peer.ackHighWater
	streamID := r.URL.Query().Get("stream_id")
	projected := peer.projected
	s.mu.Unlock()
	if streamID != stream.StreamID {
		http.Error(w, "wrong stream", http.StatusBadRequest)
		return
	}
	if projected != nil && after > uint64(projected(streamID)) {
		http.Error(w, "replay cursor ahead of committed projection", http.StatusConflict)
		return
	}
	_ = json.NewEncoder(w).Encode(struct {
		Events []journal.Event `json:"events"`
		Stream journal.Stream  `json:"stream"`
	}{Events: page, Stream: stream})
}

func (s *continuityReplayServer) serveAcknowledgment(w http.ResponseWriter, r *http.Request, executionID string) {
	var request struct {
		StreamID string `json:"stream_id"`
		Sequence uint64 `json:"sequence"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid acknowledgement", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	peer := s.peers[executionID]
	if peer == nil {
		s.mu.Unlock()
		http.NotFound(w, nil)
		return
	}
	if peer.rejectAck {
		s.mu.Unlock()
		http.Error(w, "simulated acknowledgement outage", http.StatusServiceUnavailable)
		return
	}
	projected := peer.projected
	s.mu.Unlock()
	if request.StreamID == "" || projected == nil || int64(request.Sequence) > projected(request.StreamID) {
		http.Error(w, "acknowledgement exceeds committed projection", http.StatusConflict)
		return
	}
	s.mu.Lock()
	if current := s.peers[executionID]; current != nil && current.stream.StreamID == request.StreamID {
		current.ackRequests = append(current.ackRequests, request.Sequence)
		if request.Sequence > current.ackHighWater {
			current.ackHighWater = request.Sequence
		}
	}
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *continuityReplayServer) serveSubmissions(w http.ResponseWriter, r *http.Request, executionID string) {
	s.mu.Lock()
	peer := s.peers[executionID]
	if peer == nil {
		s.mu.Unlock()
		http.NotFound(w, nil)
		return
	}
	if r.Method == http.MethodPost {
		peer.postSubmits++
	}
	s.mu.Unlock()
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode([]journal.Submission{})
		return
	}
	http.Error(w, "unexpected prompt resend", http.StatusConflict)
}

func continuityReplayStream(
	sessionID, incarnationID, streamID, nativeID string,
	generation uint64,
	messageCount int,
	terminal bool,
) journal.Stream {
	return journal.Stream{
		SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: generation, StreamID: streamID,
		HighWater: uint64(messageCount), FirstRetained: 1,
	}
}

func continuityReplayEvents(
	t *testing.T,
	stream journal.Stream,
	messageCount int,
	terminal bool,
) []journal.Event {
	t.Helper()
	events := make([]journal.Event, 0, messageCount)
	for sequence := 1; sequence <= messageCount; sequence++ {
		eventType := "plan"
		text := fmt.Sprintf("continuity-message-%04d", sequence)
		isTerminal := terminal && sequence == messageCount
		if isTerminal {
			eventType = "complete"
			text = "continuity-turn-complete"
		}
		payload, err := json.Marshal(agentctl.AgentEvent{Type: eventType, Text: text})
		if err != nil {
			t.Fatalf("marshal continuity event %d: %v", sequence, err)
		}
		events = append(events, journal.Event{
			SessionID: stream.SessionID, IncarnationID: stream.IncarnationID,
			HarnessGeneration: stream.HarnessGeneration, StreamID: stream.StreamID,
			Sequence: uint64(sequence), Type: eventType, Payload: payload,
			Terminal: isTerminal,
		})
	}
	return events
}
