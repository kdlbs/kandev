package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	acptransport "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	agentctlconfig "github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	"github.com/kandev/kandev/internal/agentctl/server/process/probe"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/common/logger"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	protocol "github.com/kandev/kandev/pkg/codexappserver"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.uber.org/zap"
)

// MCP server constants for kandev injection.
const (
	kandevMcpServerName              = "kandev"
	mcpTransportSSE                  = "sse"
	mcpTransportHTTP                 = "http"
	mcpPathSSE                       = "/sse"
	mcpPathHTTP                      = "/mcp"
	workflowEndpointHandshakeTimeout = 10 * time.Second
)

// InitializeRequest is a request to initialize the agent session.
type InitializeRequest struct {
	ClientName        string `json:"client_name"`
	ClientVersion     string `json:"client_version"`
	ProcessGeneration uint64 `json:"process_generation,omitempty"`
}

// AgentInfoResponse contains information about the connected agent.
type AgentInfoResponse struct {
	Name                  string `json:"name"`
	Version               string `json:"version"`
	SupportsSessionResume bool   `json:"supports_session_resume,omitempty"`
	SupportsSessionLoad   bool   `json:"supports_session_load,omitempty"`
}

// InitializeResponse is the response to an initialize call
type InitializeResponse struct {
	ACPProtocolVersion uint16               `json:"acp_protocol_version,omitempty"`
	ProcessGeneration  uint64               `json:"process_generation,omitempty"`
	Success            bool                 `json:"success"`
	AgentInfo          *AgentInfoResponse   `json:"agent_info,omitempty"`
	DurableDelivery    *DurableDeliveryInfo `json:"durable_delivery,omitempty"`
	Error              string               `json:"error,omitempty"`
}

// DurableDeliveryInfo is separate from ACP capabilities. It describes the
// authenticated agentctl-to-backend delivery journal only.
type DurableDeliveryInfo struct {
	Version    uint32 `json:"version"`
	Durable    bool   `json:"durable"`
	Unresolved bool   `json:"unresolved,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// NewSessionRequest is a request to create a new ACP session
type NewSessionRequest struct {
	MCPResolution                    []streams.MCPResolutionEntry `json:"mcp_resolution,omitempty"`
	Cwd                              string                       `json:"cwd"` // Working directory for the session
	McpServers                       []types.McpServer            `json:"mcp_servers,omitempty"`
	WorkflowInvocationID             string                       `json:"workflow_invocation_id,omitempty"`
	RequireWorkflowEndpointConnected bool                         `json:"require_workflow_endpoint_connected,omitempty"`
	AdditionalDirectories            []string                     `json:"additional_directories,omitempty"`
}

// NewSessionResponse is the response to a new session call
type NewSessionResponse struct {
	Success             bool                       `json:"success"`
	SessionID           string                     `json:"session_id,omitempty"`
	ModelState          *streams.SessionModelState `json:"model_state,omitempty"`
	AttachmentAttemptID string                     `json:"attachment_attempt_id,omitempty"`
	Error               string                     `json:"error,omitempty"`
	// WorkflowEndpointConnected is set only when the request required proof.
	WorkflowEndpointConnected bool `json:"workflow_endpoint_connected,omitempty"`
}

// LoadSessionRequest is a request to load an existing ACP session
type LoadSessionRequest struct {
	MCPResolution                    []streams.MCPResolutionEntry  `json:"mcp_resolution,omitempty"`
	SessionID                        string                        `json:"session_id"`
	McpServers                       []types.McpServer             `json:"mcp_servers,omitempty"`
	WorkflowInvocationID             string                        `json:"workflow_invocation_id,omitempty"`
	RequireWorkflowEndpointConnected bool                          `json:"require_workflow_endpoint_connected,omitempty"`
	AdditionalDirectories            []string                      `json:"additional_directories,omitempty"`
	SessionSettingsPolicy            streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
}

// LoadSessionResponse is the response to a load session call
type LoadSessionResponse struct {
	Success                   bool                       `json:"success"`
	SessionID                 string                     `json:"session_id,omitempty"`
	ModelState                *streams.SessionModelState `json:"model_state,omitempty"`
	AttachmentAttemptID       string                     `json:"attachment_attempt_id,omitempty"`
	WorkflowEndpointConnected bool                       `json:"workflow_endpoint_connected,omitempty"`
	Error                     string                     `json:"error,omitempty"`
}

// ResumeSessionRequest is a request to reconnect an existing ACP session
// without replaying its transcript.
type ResumeSessionRequest struct {
	MCPResolution        []streams.MCPResolutionEntry `json:"mcp_resolution,omitempty"`
	SessionID            string                       `json:"session_id"`
	Cwd                  string                       `json:"cwd,omitempty"`
	McpServers           []types.McpServer            `json:"mcp_servers,omitempty"`
	WorkflowInvocationID string                       `json:"workflow_invocation_id,omitempty"`
}

// ResumeSessionResponse is the response to a session resume call.
type ResumeSessionResponse struct {
	Success             bool                       `json:"success"`
	SessionID           string                     `json:"session_id,omitempty"`
	ModelState          *streams.SessionModelState `json:"model_state,omitempty"`
	AttachmentAttemptID string                     `json:"attachment_attempt_id,omitempty"`
	Error               string                     `json:"error,omitempty"`
}

type ForkSessionRequest struct {
	SessionID       string `json:"session_id"`
	CompletedTurnID string `json:"completed_turn_id"`
}

type ForkSessionResponse struct {
	Success   bool   `json:"success"`
	SessionID string `json:"session_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

// PromptRequest is a request to send a prompt to the agent
type PromptRequest struct {
	WorkflowPrefix   string                 `json:"workflow_prefix,omitempty"`
	Text             string                 `json:"text"`                  // Simple text prompt
	Attachments      []v1.MessageAttachment `json:"attachments,omitempty"` // Optional image attachments
	PromptGeneration uint64                 `json:"prompt_generation,omitempty"`
	// DeliverySubmissionID lets a backend-owned queue claim preserve its
	// immutable submission identity across the transport boundary. It is not
	// part of the payload hash and is ignored by legacy peers.
	DeliverySubmissionID string `json:"delivery_submission_id,omitempty"`
	// Steer asks for delivery into a turn that is still generating rather than
	// waiting for it to end. Honored only when the adapter implements
	// SteerablePrompter and the connected agent advertised the capability;
	// otherwise it degrades silently to an ordinary prompt, which is the
	// specified behavior for an agent that cannot steer.
	Steer bool `json:"steer,omitempty"`
}

// PromptResponse is the response to a prompt call
type PromptResponse struct {
	Success      bool   `json:"success"`
	StopReason   string `json:"stop_reason,omitempty"`
	SubmissionID string `json:"submission_id,omitempty"`
	Error        string `json:"error,omitempty"`
}

// PermissionRespondRequest is a request to respond to a permission request
type PermissionRespondRequest struct {
	PendingID string `json:"pending_id"`
	OptionID  string `json:"option_id,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

// PermissionRespondResponse is the response to a permission respond call
type PermissionRespondResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// AgentStderrResponse contains recent stderr lines from the agent process.
type AgentStderrResponse struct {
	Lines []string `json:"lines"`
}

// BackgroundProbeRequest is a request to sample the agent process's
// transitive descendant set for background-workload liveness (spec
// docs/specs/disambiguate-waiting/spec.md, AC-45). It carries no timestamp:
// the turn start it compares against was already recorded by the adapter.
type BackgroundProbeRequest struct {
	SessionID string `json:"session_id"`
}

// BackgroundProbeResponse carries the probe's three-way outcome — always
// exactly one of "live", "settled", or "unknown" (AC-45).
type BackgroundProbeResponse struct {
	Result string `json:"result"`
}

// CancelResponse is the response from a cancel request.
type CancelResponse struct {
	Success                          bool   `json:"success"`
	Error                            string `json:"error,omitempty"`
	NotAcknowledged                  bool   `json:"not_acknowledged,omitempty"`
	NativeInterruptionConfirmed      bool   `json:"native_interruption_confirmed,omitempty"`
	ProviderTurnEndEvidenceSupported bool   `json:"provider_turn_end_evidence_supported,omitempty"`
}

// handleAgentStreamWS streams agent session notifications via WebSocket.
// This is a bidirectional stream:
// - agentctl -> backend: agent events, MCP requests
// - backend -> agentctl: MCP responses, agent operation requests
func (s *Server) handleAgentStreamWS(c *gin.Context) {
	conn, err := s.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		s.logger.Error("WebSocket upgrade failed", zap.Error(err))
		return
	}

	s.logger.Info("agent stream WebSocket connected")
	streamID := uuid.NewString()
	after, err := parseDeliveryUint(c.Query("after"))
	if err != nil {
		s.logger.Warn("invalid agent stream delivery cursor", zap.Error(err))
		_ = conn.Close()
		return
	}
	if s.procMgr == nil {
		_ = conn.Close()
		return
	}
	ownedCtx, release, err := s.procMgr.BeginAgentStream(c.Request.Context())
	if err != nil {
		s.logger.Debug("agent stream rejected during instance teardown", zap.Error(err))
		_ = conn.Close()
		return
	}
	defer release()

	// This is the agentctl-local "instance is attached" signal
	// (AC-EXECUTORS-SURVIVAL-001.5/.6): the permission-request notification
	// site reads it to decide whether to auto-cancel on a five-second
	// timeout (attached) or park (detached) when its channel is full.
	s.procMgr.AttachStream(streamID)
	defer s.procMgr.DetachStream(streamID)

	ctx, cancel := context.WithCancel(ownedCtx)
	defer cancel()
	stopOwnerCancel := context.AfterFunc(ownedCtx, cancel)
	defer stopOwnerCancel()
	stopConnClose := context.AfterFunc(ctx, func() {
		if closeErr := conn.Close(); closeErr != nil {
			s.logger.Debug("failed to close agent stream during shutdown", zap.Error(closeErr))
		}
	})
	defer stopConnClose()
	// AC-EXECUTORS-CONTROL-OWNERSHIP-002.2: terminate this stream if the
	// control server's credential rotates while it is open, so a prior
	// holder cannot keep consuming an instance's events past the moment its
	// credential is superseded. The channel comes from instanceAuth's
	// context value, captured atomically with the request's own accept
	// check -- not a fresh Invalidated() call here, which would be a second,
	// independent lock acquisition racing a concurrent rotation.
	if invalidated := credentialInvalidatedFromContext(c); invalidated != nil {
		go func() {
			select {
			case <-invalidated:
				cancel()
			case <-ctx.Done():
			}
		}()
	}

	if c.GetHeader(types.ProviderMCPReplacementHeader) != "1" {
		go func() {
			select {
			case <-s.procMgr.ProviderMCPProtocolActivation():
				cancel()
			case <-ctx.Done():
			}
		}()
	}

	// Use a mutex for writing to the WebSocket
	var writeMu sync.Mutex
	writeMessage := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteMessage(websocket.TextMessage, data)
	}

	// Get the session updates channel
	updatesCh := s.procMgr.GetUpdates()

	// Get MCP request channel (if MCP is enabled)
	var mcpRequestCh <-chan *ws.Message
	if s.mcpBackendClient != nil {
		mcpRequestCh = s.mcpBackendClient.GetRequestChannel()
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go s.runAgentStreamReader(ctx, conn, writeMessage, cancel, &wg)
	wg.Add(1)
	go s.runAgentStreamWriterWithJournalReplay(ctx, conn, streamID, after, s.procMgr.DeliveryStreamID(), updatesCh, mcpRequestCh, writeMessage, &wg, c.Query("stage") == "1")
	wg.Wait()
	if s.mcpBackendClient != nil {
		s.mcpBackendClient.FailStreamRequests(streamID, mcpserver.ErrKandevCallOutcomeUnknown)
	}
}

// runAgentStreamReader reads MCP responses and agent operation requests from the backend connection.
func (s *Server) runAgentStreamReader(ctx context.Context, conn *websocket.Conn, writeMessage func([]byte) error, cancel context.CancelFunc, wg *sync.WaitGroup) {
	var requestWG sync.WaitGroup
	defer func() {
		cancel()
		requestWG.Wait()
		wg.Done()
	}()
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				s.logger.Info("agent stream closed normally")
			} else {
				s.logger.Debug("agent stream read error", zap.Error(err))
			}
			return
		}
		var msg ws.Message
		if err := json.Unmarshal(message, &msg); err != nil {
			s.logger.Warn("failed to parse message", zap.Error(err))
			continue
		}
		if msg.Type == ws.MessageTypeRequest {
			requestWG.Add(1)
			go func(reqMsg ws.Message) {
				defer requestWG.Done()
				resp := s.handleAdmittedAgentStreamRequest(ctx, &reqMsg)
				if resp == nil {
					return
				}
				data, err := json.Marshal(resp)
				if err != nil {
					s.logger.Error("failed to marshal WS response", zap.Error(err))
					return
				}
				if err := writeMessage(data); err != nil {
					s.logger.Debug("failed to write WS response", zap.Error(err))
				}
			}(msg)
			continue
		}
		if s.mcpBackendClient != nil && (msg.Type == ws.MessageTypeResponse || msg.Type == ws.MessageTypeError) {
			s.mcpBackendClient.HandleResponse(&msg)
		}
	}
}

func (s *Server) handleAdmittedAgentStreamRequest(ctx context.Context, msg *ws.Message) *ws.Message {
	_, release, err := s.procMgr.BeginOwnedOperation(ctx)
	if err != nil {
		return nil
	}
	defer release()
	return s.handleAgentStreamRequest(ctx, msg)
}

// runAgentStreamWriter sends agent events and MCP requests to the backend connection.
func (s *Server) runAgentStreamWriter(ctx context.Context, conn *websocket.Conn, streamID string, updatesCh <-chan adapter.AgentEvent, mcpRequestCh <-chan *ws.Message, writeMessage func([]byte) error, wg *sync.WaitGroup) {
	s.runAgentStreamWriterWithReplay(ctx, conn, streamID, nil, 0, "", updatesCh, mcpRequestCh, writeMessage, wg)
}

// runAgentStreamWriterWithJournalReplay sends every committed replay page
// before selecting the live channel. The replay helper keeps only one journal
// page in memory and performs a final high-water check so the live channel is
// not the sole bridge for events committed during reconnect.
func (s *Server) runAgentStreamWriterWithJournalReplay(ctx context.Context, conn *websocket.Conn, streamID string, after uint64, deliveryStreamID string, updatesCh <-chan adapter.AgentEvent, mcpRequestCh <-chan *ws.Message, writeMessage func([]byte) error, wg *sync.WaitGroup, stageEnabled bool) {
	defer wg.Done()
	stage := s.newStreamStageWriter(writeMessage, stageEnabled)
	defer stage.stop()
	defer func() {
		if err := conn.Close(); err != nil {
			s.logger.Debug("failed to close agent stream websocket", zap.Error(err))
		}
	}()
	if s.procMgr != nil {
		if wakeups := s.procMgr.DeliveryWakeups(); wakeups != nil && deliveryStreamID != "" {
			writer := durableAgentStreamWriter{
				server: s, streamID: streamID, deliveryStreamID: deliveryStreamID,
				updatesCh: updatesCh, mcpRequestCh: mcpRequestCh,
				wakeups: wakeups, writeMessage: writeMessage, stage: stage,
			}
			writer.run(ctx, after, true)
			return
		}
	}

	after, err := s.replayAgentStream(ctx, after, func(notification adapter.AgentEvent) error {
		if !s.writeAgentStreamNotification(notification, stage.writeEvent, true) {
			return errAgentStreamReplayStopped
		}
		return nil
	})
	if err != nil {
		if !errors.Is(err, errAgentStreamReplayStopped) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			s.logger.Error("failed to stream agent delivery replay",
				zap.String("delivery_stream_id", deliveryStreamID),
				zap.Uint64("replay_cursor", after),
				zap.Error(err))
		}
		return
	}
	s.runAgentStreamWriterLoop(ctx, conn, streamID, after, deliveryStreamID, updatesCh, mcpRequestCh, writeMessage, stage)
}

// runAgentStreamWriterWithReplay sends committed replay events before it
// selects the live channel. The public wrapper above keeps isolated tests and
// embedders on the original writer contract.
func (s *Server) runAgentStreamWriterWithReplay(ctx context.Context, conn *websocket.Conn, streamID string, replay []adapter.AgentEvent, after uint64, deliveryStreamID string, updatesCh <-chan adapter.AgentEvent, mcpRequestCh <-chan *ws.Message, writeMessage func([]byte) error, wg *sync.WaitGroup) {
	defer wg.Done()
	stage := s.newStreamStageWriter(writeMessage, false)
	defer stage.stop()
	defer func() {
		if err := conn.Close(); err != nil {
			s.logger.Debug("failed to close agent stream websocket", zap.Error(err))
		}
	}()
	for _, notification := range replay {
		if !s.writeAgentStreamNotification(notification, stage.writeEvent, true) {
			return
		}
	}
	for _, notification := range replay {
		if notification.DeliverySequence > after {
			after = notification.DeliverySequence
		}
	}
	s.runAgentStreamWriterLoop(ctx, conn, streamID, after, deliveryStreamID, updatesCh, mcpRequestCh, writeMessage, stage)
}

func (s *Server) runAgentStreamWriterLoop(ctx context.Context, conn *websocket.Conn, streamID string, after uint64, deliveryStreamID string, updatesCh <-chan adapter.AgentEvent, mcpRequestCh <-chan *ws.Message, writeMessage func([]byte) error, stages ...*streamStageWriter) {
	s.markStreamWriterReady(streamID)
	stage, heartbeat, eventWrite := streamStageInputs(writeMessage, stages)
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat:
			if !stage.heartbeat() {
				return
			}
		case notification, ok := <-updatesCh:
			if !ok {
				return
			}
			if deliveryStreamID != "" && notification.DeliveryStreamID == deliveryStreamID && notification.DeliverySequence > 0 {
				var stop bool
				after, stop = s.writeDurableAgentStreamEvent(ctx, after, deliveryStreamID, notification, eventWrite)
				if stop {
					return
				}
				continue
			}
			if !s.writeAgentStreamNotification(notification, eventWrite, false) {
				return
			}
		case mcpReq, ok := <-mcpRequestCh:
			if !ok {
				mcpRequestCh = nil
				continue
			}
			if !s.writeAgentStreamMCPRequest(ctx, mcpReq, streamID, writeMessage) {
				return
			}
		}
	}
}

type durableAgentStreamWriter struct {
	server           *Server
	streamID         string
	deliveryStreamID string
	updatesCh        <-chan adapter.AgentEvent
	mcpRequestCh     <-chan *ws.Message
	wakeups          <-chan struct{}
	writeMessage     func([]byte) error
	stage            *streamStageWriter
	ready            bool
}

func (w *durableAgentStreamWriter) writeEvent(data []byte) error {
	if w.stage != nil {
		return w.stage.writeEvent(data)
	}
	return w.writeMessage(data)
}

func (w *durableAgentStreamWriter) serviceHeartbeat() bool {
	if w.stage == nil {
		return true
	}
	select {
	case <-w.stage.ticks():
		return w.stage.heartbeat()
	default:
		return true
	}
}

// run treats the journal as truth. The bounded wake remains buffered while a
// page is written, so a racing commit cannot be lost between drain and wait.
func (w *durableAgentStreamWriter) run(ctx context.Context, after uint64, draining bool) {
	deliveryJournal, err := w.server.procMgr.DeliveryJournal()
	if err != nil {
		w.server.logAgentStreamReplayFailure(err, w.deliveryStreamID, after, after)
		return
	}
	for ctx.Err() == nil {
		if !w.serviceHeartbeat() {
			return
		}
		if !draining {
			if !w.ready {
				w.ready = true
				w.server.markStreamWriterReady(w.streamID)
			}
			if !w.waitForInput(ctx, &draining) {
				return
			}
			continue
		}
		if !w.serviceMCP(ctx) || !w.serviceUpdate() {
			return
		}
		next, caughtUp, err := w.drainPage(ctx, deliveryJournal, after)
		if err != nil {
			if !errors.Is(err, errAgentStreamReplayStopped) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				w.server.logAgentStreamReplayFailure(err, w.deliveryStreamID, after, next)
			}
			return
		}
		after = next
		draining = !caughtUp
	}
}

func (w *durableAgentStreamWriter) waitForInput(ctx context.Context, draining *bool) bool {
	var heartbeat <-chan time.Time
	if w.stage != nil {
		heartbeat = w.stage.ticks()
	}
	select {
	case <-ctx.Done():
		return false
	case <-heartbeat:
		return w.stage.heartbeat()
	case _, ok := <-w.wakeups:
		if !ok {
			return false
		}
		*draining = true
	case notification, ok := <-w.updatesCh:
		if !ok {
			return false
		}
		if notification.DeliveryStreamID == w.deliveryStreamID && notification.DeliverySequence > 0 {
			*draining = true
			return true
		}
		return w.server.writeAgentStreamNotification(notification, w.writeEvent, false)
	case mcpReq, ok := <-w.mcpRequestCh:
		if !ok {
			w.mcpRequestCh = nil
			return true
		}
		return w.server.writeAgentStreamMCPRequest(ctx, mcpReq, w.streamID, w.writeMessage)
	}
	return true
}

func (w *durableAgentStreamWriter) serviceMCP(ctx context.Context) bool {
	if w.mcpRequestCh == nil || !w.ready {
		return true
	}
	select {
	case mcpReq, ok := <-w.mcpRequestCh:
		if !ok {
			w.mcpRequestCh = nil
			return true
		}
		return w.server.writeAgentStreamMCPRequest(ctx, mcpReq, w.streamID, w.writeMessage)
	default:
		return true
	}
}

func (w *durableAgentStreamWriter) serviceUpdate() bool {
	if w.updatesCh == nil {
		return true
	}
	select {
	case notification, ok := <-w.updatesCh:
		if !ok {
			return false
		}
		if notification.DeliveryStreamID == w.deliveryStreamID && notification.DeliverySequence > 0 {
			return true
		}
		return w.server.writeAgentStreamNotification(notification, w.writeEvent, false)
	default:
		return true
	}
}

func (w *durableAgentStreamWriter) drainPage(
	ctx context.Context,
	deliveryJournal *journal.Journal,
	after uint64,
) (uint64, bool, error) {
	next, highWater, eventCount, err := w.server.replayAgentStreamPage(
		ctx, deliveryJournal, w.deliveryStreamID, after,
		func(notification adapter.AgentEvent) error {
			if !w.server.writeAgentStreamNotification(notification, w.writeEvent, true) {
				return errAgentStreamReplayStopped
			}
			return nil
		},
	)
	if err != nil {
		if after == 0 && errors.Is(err, journal.ErrStreamNotFound) {
			return after, true, nil
		}
		return after, false, err
	}
	if eventCount == 0 && next < highWater {
		return next, false, journal.ErrSequenceConflict
	}
	if next < highWater {
		return next, false, nil
	}
	refreshed, err := w.server.refreshAgentStreamHighWater(ctx, deliveryJournal, w.deliveryStreamID, next)
	if err != nil {
		if next == 0 && errors.Is(err, journal.ErrStreamNotFound) {
			return next, true, nil
		}
		return next, false, err
	}
	return next, refreshed.HighWater <= next, nil
}

func (s *Server) writeDurableAgentStreamEvent(
	ctx context.Context,
	after uint64,
	deliveryStreamID string,
	notification adapter.AgentEvent,
	writeMessage func([]byte) error,
) (uint64, bool) {
	if notification.DeliverySequence <= after {
		return after, false
	}
	if notification.DeliverySequence-after > 1 {
		return s.replayAgentStreamGap(ctx, after, deliveryStreamID, notification, writeMessage)
	}
	if !s.writeAgentStreamNotification(notification, writeMessage, false) {
		return after, true
	}
	return notification.DeliverySequence, false
}

func (s *Server) replayAgentStreamGap(
	ctx context.Context,
	after uint64,
	deliveryStreamID string,
	notification adapter.AgentEvent,
	writeMessage func([]byte) error,
) (uint64, bool) {
	replayedAfter, err := s.replayAgentStream(ctx, after, func(replayed adapter.AgentEvent) error {
		if !s.writeAgentStreamNotification(replayed, writeMessage, true) {
			return errAgentStreamReplayStopped
		}
		return nil
	})
	if err != nil {
		s.logAgentStreamReplayFailure(err, deliveryStreamID, after, notification.DeliverySequence)
		return after, true
	}
	if replayedAfter < notification.DeliverySequence {
		s.logger.Error("durable replay did not reach live agent event",
			zap.String("delivery_stream_id", deliveryStreamID),
			zap.Uint64("replay_cursor", replayedAfter),
			zap.Uint64("live_sequence", notification.DeliverySequence))
		return after, true
	}
	return replayedAfter, false
}

func (s *Server) logAgentStreamReplayFailure(err error, deliveryStreamID string, after, liveSequence uint64) {
	if errors.Is(err, errAgentStreamReplayStopped) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return
	}
	s.logger.Error("failed to repair live agent delivery gap",
		zap.String("delivery_stream_id", deliveryStreamID),
		zap.Uint64("replay_cursor", after),
		zap.Uint64("live_sequence", liveSequence),
		zap.Error(err))
}

func (s *Server) writeAgentStreamNotification(notification adapter.AgentEvent, writeMessage func([]byte) error, replay bool) bool {
	data, err := json.Marshal(notification)
	if err != nil {
		s.logger.Error("failed to marshal agent notification", zap.Bool("replay", replay), zap.Error(err))
		return true
	}
	if err := writeMessage(data); err != nil {
		s.logger.Debug("failed to write agent notification", zap.Bool("replay", replay), zap.Error(err))
		return false
	}
	return true
}

func (s *Server) markStreamWriterReady(streamID string) {
	if s.procMgr != nil {
		s.procMgr.MarkWriterReady(streamID)
	}
}

// writeAgentStreamMCPRequest binds a Kandev call to this stream and writes it.
// It returns false when the writer must stop. A call that cannot be written
// because the stream already ended is returned to waiting; a bound call whose
// write fails is failed with an unknown outcome together with every other
// call bound to this stream.
func (s *Server) writeAgentStreamMCPRequest(ctx context.Context, mcpReq *ws.Message, streamID string, writeMessage func([]byte) error) bool {
	client := s.mcpBackendClient
	if ctx.Err() != nil {
		if client != nil {
			client.FailRequestNotSent(mcpReq.ID)
		}
		return false
	}
	data, err := json.Marshal(mcpReq)
	if err != nil {
		s.logger.Error("failed to marshal MCP request", zap.Error(err))
		if client != nil {
			client.FailRequest(mcpReq.ID, fmt.Errorf("failed to encode MCP request: %w", err))
		}
		return true
	}
	if client != nil {
		if err := client.BindRequestToStream(mcpReq.ID, streamID); err != nil {
			return true
		}
	}
	if err := writeMessage(data); err != nil {
		s.logger.Warn("failed to write MCP request",
			zap.String("request_id", mcpReq.ID),
			zap.String("action", mcpReq.Action),
			zap.String("reason", "outcome_unknown"),
			zap.Error(err))
		if client != nil {
			client.FailStreamRequests(streamID, mcpserver.ErrKandevCallOutcomeUnknown)
		}
		return false
	}
	return true
}

// handleAgentStreamRequest dispatches agent operation requests received on the WebSocket stream.
func (s *Server) handleAgentStreamRequest(ctx context.Context, msg *ws.Message) *ws.Message {
	if providerActionNeedsAdmission(msg.Action) {
		release, err := s.procMgr.BeginProviderOperation("")
		if err != nil {
			return s.providerAdmissionError(msg)
		}
		defer release()
	}
	// Extract remote trace context from WS message metadata for cross-process span linking
	if len(msg.Metadata) > 0 {
		ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(msg.Metadata))
	}

	switch msg.Action {
	case "agent.initialize":
		return s.handleWSInitialize(ctx, msg)
	case "agent.session.new":
		return s.handleWSNewSession(ctx, msg)
	case "agent.session.load":
		return s.handleWSLoadSession(ctx, msg)
	case "agent.session.fork":
		return s.handleWSForkSession(ctx, msg)
	case "agent.session.resume":
		return s.handleWSResumeSession(ctx, msg)
	case "agent.prompt":
		return s.handleWSPrompt(ctx, msg)
	case "agent.cancel":
		return s.handleWSCancel(ctx, msg)
	case "agent.permissions.respond":
		return s.handleWSPermissionRespond(ctx, msg)
	case "agent.permissions.list":
		return s.handleWSPermissionList(msg)
	case "agent.permissions.resolve":
		return s.handleWSPermissionResolve(msg)
	case "agent.permissions.cancel":
		return s.handleWSPermissionCancel(msg)
	case agentActionStderr:
		return s.handleWSStderr(ctx, msg)
	case "agent.background.probe":
		return s.handleWSBackgroundProbe(ctx, msg)
	case agentActionReplacementProbe:
		return s.handleWSReplacementProbe(ctx, msg)
	case agentActionBackgroundBlock:
		return s.handleWSBlockBackgroundRequests(msg)
	case "agent.session.set_mode":
		return s.handleWSSetMode(ctx, msg)
	case "agent.session.set_model":
		return s.handleWSSetModel(ctx, msg)
	case "agent.session.set_config_option":
		return s.handleWSSetConfigOption(ctx, msg)
	case "agent.session.set_title":
		return s.handleWSSetSessionTitle(ctx, msg)
	case "agent.session.authenticate":
		return s.handleWSAuthenticate(ctx, msg)
	case "agent.auth.status":
		return s.handleWSAuthStatus(msg)
	case "agent.session.reset":
		return s.handleWSResetSession(ctx, msg)
	default:
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnknownAction, fmt.Sprintf("unknown action: %s", msg.Action), nil)
		return resp
	}
}

func (s *Server) handleWSForkSession(ctx context.Context, msg *ws.Message) *ws.Message {
	var req ForkSessionRequest
	if err := msg.ParsePayload(&req); err != nil || req.SessionID == "" || req.CompletedTurnID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "session_id and completed_turn_id are required", nil)
		return resp
	}
	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}
	forkable, ok := agentAdapter.(adapter.ForkableSession)
	if !ok {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent does not support conversation forks", nil)
		return resp
	}
	forkCtx, cancel := context.WithTimeout(ctx, constants.SessionLoadTimeout)
	defer cancel()
	sessionID, err := forkable.ForkSession(forkCtx, req.SessionID, req.CompletedTurnID)
	if err != nil {
		s.logger.Error(msg.Action+" failed", zap.Error(err))
		code := ws.ErrorCodeInternalError
		if errors.Is(err, protocol.ErrForkPrecondition) {
			code = ws.ErrorCodeConflict
		}
		resp, _ := ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
		return resp
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, ForkSessionResponse{Success: true, SessionID: sessionID})
	return resp
}

func (s *Server) handleWSPermissionCancel(msg *ws.Message) *ws.Message {
	var req streams.PermissionCancelRequest
	if err := msg.ParsePayload(&req); err != nil || req.RequestID == "" || req.PendingID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "request_id and pending_id are required", nil)
		return resp
	}
	result, err := s.procMgr.CancelPermission(req.RequestID, req.PendingID)
	if err == nil {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, result)
		return resp
	}
	var operationErr *process.PermissionOperationError
	if !errors.As(err, &operationErr) {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "permission cancellation failed", nil)
		return resp
	}
	code := ws.ErrorCodeConflict
	switch operationErr.Code {
	case streams.PermissionErrorNotFound:
		code = ws.ErrorCodeNotFound
	case streams.PermissionErrorDeliveryFailed:
		code = ws.ErrorCodeInternalError
	}
	resp, _ := ws.NewError(msg.ID, msg.Action, code, operationErr.Code, map[string]any{"permission_code": operationErr.Code})
	return resp
}

func (s *Server) handleWSPermissionList(msg *ws.Message) *ws.Message {
	permissions := s.procMgr.ListPendingPermissions()
	resp, _ := ws.NewResponse(msg.ID, msg.Action, streams.PermissionListResponse{
		Permissions: permissions,
		Total:       len(permissions),
	})
	return resp
}

func (s *Server) handleWSPermissionResolve(msg *ws.Message) *ws.Message {
	var req streams.PermissionResolveRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request", nil)
		return resp
	}
	if req.RequestID == "" || req.PendingID == "" || req.OptionID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "request_id, pending_id, and option_id are required", nil)
		return resp
	}

	result, err := s.procMgr.ResolvePermission(req.RequestID, req.PendingID, req.OptionID)
	if err == nil {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, result)
		return resp
	}

	var operationErr *process.PermissionOperationError
	if !errors.As(err, &operationErr) {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "permission resolution failed", nil)
		return resp
	}
	code := ws.ErrorCodeConflict
	switch operationErr.Code {
	case streams.PermissionErrorNotFound:
		code = ws.ErrorCodeNotFound
	case streams.PermissionErrorOptionNotOffered:
		code = ws.ErrorCodeValidation
	case streams.PermissionErrorDeliveryFailed:
		code = ws.ErrorCodeInternalError
	}
	resp, _ := ws.NewError(msg.ID, msg.Action, code, operationErr.Code, map[string]any{
		"permission_code": operationErr.Code,
	})
	return resp
}

func (s *Server) handleWSInitialize(ctx context.Context, msg *ws.Message) *ws.Message {
	var req InitializeRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	agentAdapter, generationCurrent := s.procMgr.GetAdapterForGeneration(req.ProcessGeneration)
	if !generationCurrent {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent process generation changed before initialization", nil)
		return resp
	}
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}
	deliveryCapability := s.procMgr.DeliveryCapability()
	if s.cfg.DurableJournalPath != "" && !deliveryCapability.Durable {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "durable delivery storage is unavailable", map[string]interface{}{
			"kind":   "durable_delivery_blocked",
			"reason": deliveryCapability.Reason,
		})
		return resp
	}

	agentAdapter, generation, err := s.procMgr.InitializeAdapter(ctx, agentAdapter, req.ProcessGeneration)
	if err != nil {
		s.logger.Error("initialize failed", zap.Error(err))
		var details map[string]any
		if evidence := s.procMgr.ManagedStartupEvidence(ctx, generation); evidence != nil {
			details = map[string]any{"startup_evidence": evidence}
		}
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), details)
		return resp
	}

	s.procMgr.ManagedRuntimeInitialized(ctx, generation)

	// Get agent info after successful initialization
	var agentInfoResp *AgentInfoResponse
	if info := agentAdapter.GetAgentInfo(); info != nil {
		agentInfoResp = &AgentInfoResponse{
			Name:    info.Name,
			Version: info.Version,
		}
	}
	if capabilities, ok := agentAdapter.(adapter.SessionCapabilityProvider); ok {
		if agentInfoResp == nil {
			agentInfoResp = &AgentInfoResponse{}
		}
		agentInfoResp.SupportsSessionResume = capabilities.SupportsSessionResume()
		agentInfoResp.SupportsSessionLoad = capabilities.SupportsSessionLoad()
	}

	resp, _ := ws.NewResponse(msg.ID, msg.Action, InitializeResponse{
		Success:            true,
		AgentInfo:          agentInfoResp,
		ACPProtocolVersion: adapter.ACPProtocolVersion(agentAdapter),
		ProcessGeneration:  generation,
		DurableDelivery: &DurableDeliveryInfo{
			Version:    deliveryCapability.Version,
			Durable:    deliveryCapability.Durable,
			Unresolved: deliveryCapability.Unresolved,
			Reason:     deliveryCapability.Reason,
		},
	})
	return resp
}

// injectKandevMcpServers prepends the local kandev MCP server to the list of MCP servers.
// Both HTTP and SSE variants are injected - the agent's capability filtering will select
// the appropriate one based on what the agent supports. HTTP is listed first so that
// when an agent advertises both transports the "first surviving entry wins" dedup keeps
// the HTTP entry (modern streamable MCP); SSE remains as a fallback for SSE-only agents.
// Any existing kandev server in the list is filtered out to avoid duplicates.
func (s *Server) injectKandevMcpServers(mcpServers []types.McpServer, workflowInvocationToken string) ([]types.McpServer, error) {
	sseURL, err := agentctlconfig.MCPServerURLForInstance(s.cfg.MCPHost, s.cfg.Port, s.cfg.InstanceID, s.cfg.ScopedMCPRoutes, mcpPathSSE)
	if err != nil {
		return nil, err
	}
	httpURL, err := agentctlconfig.MCPServerURLForInstance(s.cfg.MCPHost, s.cfg.Port, s.cfg.InstanceID, s.cfg.ScopedMCPRoutes, mcpPathHTTP)
	if err != nil {
		return nil, err
	}
	if workflowInvocationToken != "" {
		sseURL = withWorkflowInvocationToken(sseURL, workflowInvocationToken)
		httpURL = withWorkflowInvocationToken(httpURL, workflowInvocationToken)
	}
	kandevMcpSse := types.McpServer{
		Name: kandevMcpServerName,
		Type: mcpTransportSSE,
		URL:  sseURL,
	}
	kandevMcpHttp := types.McpServer{
		Name: kandevMcpServerName,
		Type: mcpTransportHTTP,
		URL:  httpURL,
	}
	filtered := make([]types.McpServer, 0, len(mcpServers)+2)
	filtered = append(filtered, kandevMcpHttp, kandevMcpSse)
	for _, srv := range mcpServers {
		if srv.Name != kandevMcpServerName {
			filtered = append(filtered, srv)
		}
	}
	s.logger.Debug("injected local kandev MCP servers (http+sse)", zap.Int("total_servers", len(filtered)))
	return filtered, nil
}

// sessionMCPServers applies the same managed-conversation admission to every
// session request family before any provider receives external configuration.
func (s *Server) sessionMCPServers(requested []types.McpServer, workflowInvocationID string) ([]types.McpServer, error) {
	servers, err := s.procMgr.MCPServersForSession(requested)
	if err != nil {
		return nil, err
	}
	workflowInvocationToken := ""
	if workflowInvocationID != "" {
		if s.mcpServer == nil {
			return nil, errors.New("workflow invocation MCP endpoint is unavailable")
		}
		workflowInvocationToken, err = s.mcpServer.RegisterWorkflowInvocation(workflowInvocationID)
		if err != nil {
			return nil, fmt.Errorf("register workflow invocation endpoint: %w", err)
		}
	}
	if s.cfg.McpProfile != nil && s.cfg.McpProfile.BuiltinPackages != nil {
		return s.builtinSessionMCPServers(servers, workflowInvocationToken)
	}
	if s.mcpServer == nil && s.procMgr.RequiresManagedToolPolicy() {
		return nil, errors.New("managed conversation MCP broker is unavailable")
	}
	if s.mcpServer != nil {
		servers, err = s.injectKandevMcpServers(servers, workflowInvocationToken)
		if err != nil {
			return nil, err
		}
	}
	return servers, nil
}

// startMCPAttachmentAttempt records backend-owned identity before an adapter
// receives MCP configuration. The context is passed only to the adapter call;
// agents cannot choose the task, session, execution, or attempt identities.
func (s *Server) startMCPAttachmentAttempt(ctx context.Context, servers []types.McpServer, resolution ...[]streams.MCPResolutionEntry) context.Context {
	attempt := streams.MCPAttachmentAttempt{
		AttemptID:   uuid.NewString(),
		TaskID:      s.cfg.TaskID,
		SessionID:   s.cfg.SessionID,
		ExecutionID: s.cfg.InstanceID,
		AgentID:     s.cfg.AgentType,
		StartedAt:   time.Now().UTC(),
	}
	if s.cfg.McpProfile != nil {
		attempt.BuiltinPackages = s.cfg.McpProfile.BuiltinPackages.Clone()
	}
	if s.mcpServer != nil {
		s.mcpServer.BeginAttachmentAttempt(attempt)
	}
	var initialEvidence []streams.MCPAttachmentEvidence
	var entries []streams.MCPResolutionEntry
	if len(resolution) > 0 {
		entries = streams.NormalizeMCPResolution(resolution[0])
	}
	byName := make(map[string]streams.MCPResolutionEntry, len(entries))
	for _, entry := range entries {
		byName[entry.RuntimeName] = entry
	}
	delivered := make(map[string]bool, len(servers))
	for _, server := range servers {
		delivered[server.Name] = true
		evidence := mcpAttachmentEvidence(attempt.AttemptID, server, streams.MCPAttachmentEvidenceConfigured, "", "")
		if entry, ok := byName[server.Name]; ok && entry.ReasonCode == "" {
			evidence.DefinitionID = entry.DefinitionID
			evidence.DefinitionRevision = entry.DefinitionRevision
			evidence.Origins = entry.Origins
		}
		initialEvidence = append(initialEvidence, evidence)
	}
	for index := range entries {
		if entries[index].ReasonCode == "" && !delivered[entries[index].RuntimeName] {
			entries[index].ReasonCode = streams.MCPReasonProviderPolicy
		}
	}
	for _, evidence := range streams.MCPResolutionEvidence(attempt.AttemptID, entries, attempt.StartedAt) {
		if !delivered[evidence.ServerName] {
			initialEvidence = append(initialEvidence, evidence)
		}
	}
	return streams.WithMCPAttachmentContextAndEvidence(ctx, attempt, initialEvidence)
}

func (s *Server) publishMCPAttachmentStart(ctx context.Context) {
	attachmentContext, ok := streams.MCPAttachmentContextFromContext(ctx)
	if !ok {
		return
	}
	s.procMgr.PublishMCPAttachmentAttempt(attachmentContext.Attempt)
	for _, evidence := range attachmentContext.InitialEvidence {
		s.procMgr.PublishMCPAttachment(evidence)
	}
}

func (s *Server) finishMCPAttachmentAttempt(
	ctx context.Context,
	adapter adapter.AgentAdapter,
	attemptID string,
	servers []types.McpServer,
	err error,
) {
	if err == nil {
		s.resetCanvasGuidance(attemptID, servers)
	}
	authenticationFailure := acptransport.ProjectSessionOperationFailure(err, nil) != nil
	if !authenticationFailure && !adapterPublishesMCPAttachmentResults(adapter) {
		s.publishMCPAttachmentStart(ctx)
		s.publishMCPAttachmentResult(attemptID, servers, err)
	}
	if s.mcpServer != nil {
		s.mcpServer.CompleteAttachmentAttempt(attemptID, !authenticationFailure)
	}
}

func (s *Server) publishMCPAttachmentResult(attemptID string, servers []types.McpServer, err error) {
	if adapterPublishesMCPAttachmentResults(s.procMgr.GetAdapter()) {
		return
	}
	kind := streams.MCPAttachmentEvidenceSessionAccepted
	reasonCode := ""
	summary := ""
	if err != nil {
		kind = streams.MCPAttachmentEvidenceExplicitError
		reasonCode = "session_request_failed"
		summary = err.Error()
	}
	for _, mcpServer := range servers {
		s.procMgr.PublishMCPAttachment(mcpAttachmentEvidence(attemptID, mcpServer, kind, reasonCode, summary))
	}
}

func adapterPublishesMCPAttachmentResults(agentAdapter adapter.AgentAdapter) bool {
	publisher, ok := agentAdapter.(mcpAttachmentResultPublisher)
	return ok && publisher.PublishesMCPAttachmentResults()
}

// mcpAttachmentResultPublisher identifies adapters that emit per-server
// delivery and session-result evidence after their own MCP capability filter.
// Generic adapters still receive result evidence from this API boundary.
type mcpAttachmentResultPublisher interface {
	PublishesMCPAttachmentResults() bool
}

func mcpAttachmentEvidence(
	attemptID string,
	mcpServer types.McpServer,
	kind streams.MCPAttachmentEvidenceKind,
	reasonCode string,
	summary string,
) streams.MCPAttachmentEvidence {
	target := streams.SanitizeMCPStdioTarget(mcpServer.Command)
	if mcpServer.Type == mcpTransportHTTP || mcpServer.Type == mcpTransportSSE || mcpServer.Type == "streamable_http" {
		target = streams.SanitizeMCPNetworkTarget(mcpServer.URL)
	}
	source := streams.MCPServerSourceProfile
	if mcpServer.Name == kandevMcpServerName || mcpServer.IsInjectedBuiltin() {
		source = streams.MCPServerSourceKandev
	}
	return streams.MCPAttachmentEvidence{
		BuiltinPackage: mcpServer.BuiltinPackage,
		AttemptID:      attemptID,
		ServerName:     mcpServer.Name,
		Kind:           kind,
		OccurredAt:     time.Now().UTC(),
		Source:         source,
		Transport:      mcpServer.Type,
		Target:         target,
		ReasonCode:     reasonCode,
		Summary:        streams.SanitizeMCPErrorSummary(summary),
	}
}

// awaitWorkflowEndpoint reports, within a bounded wait, whether the provider
// connected to the turn's completion endpoint.
func (s *Server) awaitWorkflowEndpoint(ctx context.Context, turnID string) bool {
	if s.mcpServer == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, workflowEndpointHandshakeTimeout)
	defer cancel()
	return s.mcpServer.WaitForWorkflowInvocationConnected(ctx, turnID)
}

func (s *Server) handleWSNewSession(ctx context.Context, msg *ws.Message) *ws.Message {
	var req NewSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	if req.RequireWorkflowEndpointConnected && req.WorkflowInvocationID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "workflow_invocation_id is required for endpoint verification", nil)
		return resp
	}

	ctx, cancel := context.WithTimeout(ctx, constants.SessionNewTimeout)
	defer cancel()

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	// Reset MCP backend client state to clear any pending requests from previous session.
	// This prevents stale MCP requests from interfering with the new session.
	if s.mcpBackendClient != nil {
		s.mcpBackendClient.Reset()
		s.logger.Debug("reset MCP backend client for new session")
	}

	mcpServers, err := s.sessionMCPServers(req.McpServers, req.WorkflowInvocationID)
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, err.Error(), nil)
		return resp
	}

	ctx = s.startMCPAttachmentAttempt(ctx, mcpServers, req.MCPResolution)
	attachmentContext, _ := streams.MCPAttachmentContextFromContext(ctx)
	var sessionID string
	if len(req.AdditionalDirectories) > 0 {
		workspaceAdapter, ok := agentAdapter.(adapter.ProjectWorkspaceAdapter)
		if !ok {
			err = fmt.Errorf("agent does not support project workspace directories")
		} else {
			sessionID, err = workspaceAdapter.NewSessionWithAdditionalDirectories(ctx, mcpServers, req.AdditionalDirectories)
		}
	} else {
		sessionID, err = agentAdapter.NewSession(ctx, mcpServers)
	}
	s.finishMCPAttachmentAttempt(ctx, agentAdapter, attachmentContext.Attempt.AttemptID, mcpServers, err)
	if err != nil {
		logSessionOperationFailure(s.logger, "new session failed", "new", agentAdapter, err)
		details := sessionOperationErrorDetails(agentAdapter, err, nil)
		resp, _ := ws.NewError(
			msg.ID,
			msg.Action,
			ws.ErrorCodeInternalError,
			sessionOperationErrorMessage(agentAdapter, err, err.Error()),
			details,
		)
		return resp
	}

	workflowEndpointConnected := req.RequireWorkflowEndpointConnected &&
		s.awaitWorkflowEndpoint(ctx, req.WorkflowInvocationID)

	s.procMgr.SyncOpenCodePluginSession(agentAdapter)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, NewSessionResponse{
		Success:             true,
		SessionID:           sessionID,
		ModelState:          sessionModelState(agentAdapter),
		AttachmentAttemptID: attachmentContext.Attempt.AttemptID,

		WorkflowEndpointConnected: workflowEndpointConnected,
	})
	return resp
}

func (s *Server) handleWSLoadSession(ctx context.Context, msg *ws.Message) *ws.Message {
	var req LoadSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}
	if req.SessionID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "session_id is required", nil)
		return resp
	}
	if req.RequireWorkflowEndpointConnected && req.WorkflowInvocationID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "workflow_invocation_id is required for endpoint verification", nil)
		return resp
	}
	if req.SessionSettingsPolicy != "" && req.SessionSettingsPolicy != streams.SessionSettingsPolicyProviderRestored {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "unsupported session settings policy", nil)
		return resp
	}

	ctx, cancel := context.WithTimeout(ctx, constants.SessionLoadTimeout)
	defer cancel()

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	// Reset MCP backend client state to clear any pending requests from previous session.
	// This prevents stale MCP requests from interfering with the loaded session.
	if s.mcpBackendClient != nil {
		s.mcpBackendClient.Reset()
		s.logger.Debug("reset MCP backend client for loaded session")
	}

	mcpServers, err := s.sessionMCPServers(req.McpServers, req.WorkflowInvocationID)
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, err.Error(), nil)
		return resp
	}

	ctx = s.startMCPAttachmentAttempt(ctx, mcpServers, req.MCPResolution)
	attachmentContext, _ := streams.MCPAttachmentContextFromContext(ctx)
	ctx = streams.WithSessionSettingsPolicy(ctx, req.SessionSettingsPolicy)
	var loadErr error
	if len(req.AdditionalDirectories) > 0 {
		workspaceAdapter, ok := agentAdapter.(adapter.ProjectWorkspaceAdapter)
		if !ok {
			loadErr = fmt.Errorf("agent does not support project workspace directories")
		} else {
			loadErr = workspaceAdapter.LoadSessionWithAdditionalDirectories(ctx, req.SessionID, mcpServers, req.AdditionalDirectories)
		}
	} else {
		loadErr = agentAdapter.LoadSession(ctx, req.SessionID, mcpServers)
	}
	if err := loadErr; err != nil {
		s.finishMCPAttachmentAttempt(ctx, agentAdapter, attachmentContext.Attempt.AttemptID, mcpServers, err)
		logSessionOperationFailure(s.logger, "load session failed", "load", agentAdapter, err)
		code := ws.ErrorCodeInternalError
		details := map[string]interface{}(nil)
		var restoreErr *acptransport.SessionRestoreError
		if errors.As(err, &restoreErr) {
			details = map[string]interface{}{
				"kind":       "session_restore_blocked",
				"reason":     restoreErr.Reason,
				"session_id": req.SessionID,
			}
			switch restoreErr.Reason {
			case acptransport.SessionRestoreReasonNativeStateMissing,
				acptransport.SessionRestoreReasonNativeResumeUnsupported:
				code = "SESSION_RESTORE_REQUIRED"
				details["kind"] = "session_restore_required"
				details["recovery_action"] = "continue_from_history"
			}
			if code == ws.ErrorCodeInternalError {
				details = sessionOperationErrorDetails(agentAdapter, err, details)
			}
		} else {
			details = sessionOperationErrorDetails(agentAdapter, err, details)
		}
		resp, _ := ws.NewError(
			msg.ID,
			msg.Action,
			code,
			sessionOperationErrorMessage(agentAdapter, err, err.Error()),
			details,
		)
		return resp
	}
	s.finishMCPAttachmentAttempt(ctx, agentAdapter, attachmentContext.Attempt.AttemptID, mcpServers, nil)
	workflowEndpointConnected := req.RequireWorkflowEndpointConnected &&
		s.awaitWorkflowEndpoint(ctx, req.WorkflowInvocationID)

	s.procMgr.SyncOpenCodePluginSession(agentAdapter)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, LoadSessionResponse{
		Success:                   true,
		SessionID:                 req.SessionID,
		ModelState:                sessionModelState(agentAdapter),
		AttachmentAttemptID:       attachmentContext.Attempt.AttemptID,
		WorkflowEndpointConnected: workflowEndpointConnected,
	})
	return resp
}

func (s *Server) handleWSResumeSession(ctx context.Context, msg *ws.Message) *ws.Message {
	var req ResumeSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}
	if req.SessionID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "session_id is required", nil)
		return resp
	}

	ctx, cancel := context.WithTimeout(ctx, constants.SessionLoadTimeout)
	defer cancel()
	adapter := s.procMgr.GetAdapter()
	if adapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}
	capabilities, ok := adapter.(interface {
		SupportsSessionResume() bool
		SupportsSessionLoad() bool
	})
	if !ok || !capabilities.SupportsSessionResume() {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "agent does not support session resume", nil)
		return resp
	}
	if s.mcpBackendClient != nil {
		s.mcpBackendClient.Reset()
	}
	mcpServers, err := s.sessionMCPServers(req.McpServers, req.WorkflowInvocationID)
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, err.Error(), nil)
		return resp
	}
	ctx = s.startMCPAttachmentAttempt(ctx, mcpServers, req.MCPResolution)
	attachmentContext, _ := streams.MCPAttachmentContextFromContext(ctx)
	resumer, ok := adapter.(interface {
		ResumeSession(context.Context, string, []types.McpServer) error
	})
	if !ok {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "agent adapter does not support session resume", nil)
		return resp
	}
	err = resumer.ResumeSession(ctx, req.SessionID, mcpServers)
	s.finishMCPAttachmentAttempt(ctx, adapter, attachmentContext.Attempt.AttemptID, mcpServers, err)
	if err != nil {
		logSessionOperationFailure(s.logger, "resume session failed", "resume", adapter, err)
		details := sessionOperationErrorDetails(adapter, err, nil)
		resp, _ := ws.NewError(
			msg.ID,
			msg.Action,
			ws.ErrorCodeInternalError,
			sessionOperationErrorMessage(adapter, err, "session resume failed"),
			details,
		)
		return resp
	}
	s.procMgr.SyncOpenCodePluginSession(adapter)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, ResumeSessionResponse{
		Success: true, SessionID: req.SessionID, ModelState: sessionModelState(adapter),
		AttachmentAttemptID: attachmentContext.Attempt.AttemptID,
	})
	return resp
}

func (s *Server) handleWSPrompt(ctx context.Context, msg *ws.Message) *ws.Message {
	var req PromptRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	adapter := s.procMgr.GetAdapter()
	if adapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	sessionID := s.procMgr.GetSessionID()
	if sessionID == "" {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "no active session - call new_session first", nil)
		return resp
	}
	var releasePromptAdmission func()
	if reserver, ok := adapter.(interface{ ReserveOpenCodePluginPrompt() (func(), bool) }); ok {
		release, reserved := reserver.ReserveOpenCodePluginPrompt()
		if !reserved {
			resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
				"scheduled turn in progress", map[string]interface{}{"kind": "scheduled_turn_active"})
			return resp
		}
		releasePromptAdmission = release
	}
	promptAdmissionTransferred := false
	if releasePromptAdmission != nil {
		defer func() {
			if !promptAdmissionTransferred {
				releasePromptAdmission()
			}
		}()
	}

	deliveryCapability := s.procMgr.DeliveryCapability()
	if s.cfg.DurableJournalPath != "" && !deliveryCapability.Durable {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "durable delivery storage is unavailable", map[string]interface{}{
			"kind":   "durable_delivery_blocked",
			"reason": deliveryCapability.Reason,
		})
		return resp
	}
	// A steer is part of the already-admitted foreground generation. It is
	// deliberately allowed to overlap that generation, so the predecessor's
	// in-flight submission must not block the concurrent ACP prompt. The
	// predecessor remains the durable owner of the shared turn and its terminal
	// event settles the journal entry. Independent prompts still fail closed
	// until unresolved delivery has been reconciled.
	if resp := unresolvedDeliveryResponse(msg, deliveryCapability, req.Steer); resp != nil {
		return resp
	}

	preparation := s.prepareWSPromptAdmission(ctx, msg, adapter, req, deliveryCapability.Durable, req.Steer && promptSteerSupported(adapter))
	if preparation.response != nil {
		return preparation.response
	}

	// The retained slot belongs to the previous terminal turn. Clear it before
	// accepting this prompt so recovery cannot replay an old completion as the
	// result of the new turn.
	s.procMgr.ClearTurnOutcome(req.PromptGeneration)

	// Cancel any pending foreground permissions so the agent isn't blocked
	// waiting for the user to approve a previous tool call while processing the
	// new prompt. Background subagents keep waiting for their own answer.
	// This runs only after admission accepts the prompt so a deferred wake
	// follow-up cannot withdraw an active interaction.
	s.procMgr.CancelForegroundPermissions()

	submissionID := ""
	if deliveryCapability.Durable && !req.Steer {
		var resp *ws.Message
		submissionID, resp = s.admitDurablePrompt(ctx, msg, req)
		if resp != nil {
			if preparation.abort != nil {
				preparation.abort()
			}
			return resp
		}
	}
	// A steer shares the foreground generation and its predecessor's durable
	// submission. It must enter the ACP prompt path directly; attempting to
	// dispatch an empty replacement submission would either trip the journal's
	// ownership checks or silently skip the steer.
	durableDelivery := deliveryCapability.Durable && !req.Steer

	// Start prompt processing asynchronously.
	// Completion is signaled via the WebSocket complete event, not this response.
	// Use context.Background() so the prompt is NOT tied to the WebSocket connection
	// lifetime. For remote executors, a temporary network glitch would otherwise kill
	// the in-flight prompt even though the agent subprocess keeps running fine.
	// The prompt completes naturally when the agent process exits (stdin/stdout close),
	// the user cancels, or agentctl shuts down.
	promptAdmissionTransferred = true
	// An admitted run already owns its turn, and a steer joins a started one.
	var start *promptStart
	if preparation.run == nil && !req.Steer {
		start = newPromptStart()
		s.promptStart.Store(start)
	}
	go func() {
		defer start.finish()
		if releasePromptAdmission != nil {
			defer releasePromptAdmission()
		}
		ranPrompt := false
		prompt := func(promptCtx context.Context) error {
			ranPrompt = true
			if durableDelivery {
				s.procMgr.TrackDeliverySubmission(submissionID, req.PromptGeneration)
			}
			if preparation.run != nil {
				err := preparation.run(promptCtx)
				if err == nil && preparation.canvasGuided {
					s.pendingCanvasGuidance.CompareAndSwap(preparation.pendingCanvas, nil)
				}
				return err
			}
			defer start.finish()
			return s.promptWithCanvasGuidance(
				streams.WithPromptStarted(promptCtx, start.finish), adapter, req, preparation.pendingCanvas,
			)
		}
		var err error
		if durableDelivery {
			_, err = s.procMgr.DispatchDeliverySubmission(context.Background(), submissionID, prompt)
		} else {
			err = prompt(context.Background())
		}
		if !ranPrompt && preparation.abort != nil {
			preparation.abort()
		}
		if err != nil {
			var reported *streams.ReportedPromptFailure
			if errors.As(err, &reported) {
				return
			}
			if acptransport.IsPromptAbandonedAfterCancel(err) {
				s.logger.Info("async prompt abandoned after cancel; suppressing stale error event",
					zap.Error(err))
				return
			}
			providerID, modelID := providerErrorContext(adapter)
			providerError := acptransport.ProviderErrorFromError(err, providerID, modelID)
			var promptUsage *streams.PromptUsage
			var usageCarrier interface{ PromptUsage() *streams.PromptUsage }
			if errors.As(err, &usageCarrier) {
				promptUsage = usageCarrier.PromptUsage()
			}
			// The raw error string is only safe for the correlated stderr
			// diagnostic (its Error() is the sanitized message). A structured
			// ACP RequestError serializes its Data — including action_url and
			// any other raw provider fields — into Error(), so when a safe
			// provider diagnostic exists it must win for both the event and
			// the log; never let the raw error cross the boundary.
			message := err.Error()
			if providerError != nil {
				message = providerError.Message
			}
			s.logger.Error("async prompt failed", zap.String("error_message", message))
			s.procMgr.SendErrorEventWithUsage(
				message,
				req.PromptGeneration,
				providerError,
				promptUsage,
				streams.DeliveryStorageDiagnosticFromError(err),
			)
		}
	}()

	s.logger.Info("prompt accepted (async)", zap.Int("attachments", len(req.Attachments)))

	// Return immediately — completion comes via WebSocket complete event
	resp, _ := ws.NewResponse(msg.ID, msg.Action, PromptResponse{Success: true, SubmissionID: submissionID})
	return resp
}

func unresolvedDeliveryResponse(msg *ws.Message, capability journal.StorageCapability, steer bool) *ws.Message {
	if steer || !capability.Durable || !capability.Unresolved {
		return nil
	}
	resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "durable delivery requires reconciliation before a new prompt", map[string]interface{}{
		"kind":   "durable_delivery_reconciliation_required",
		"reason": "unresolved_durable_work",
	})
	return resp
}

func promptSubmissionID(req PromptRequest, messageID string) string {
	submissionID := req.DeliverySubmissionID
	if submissionID == "" {
		submissionID = messageID
	}
	if submissionID == "" {
		submissionID = uuid.NewString()
	}
	if !strings.HasPrefix(submissionID, "prompt:") {
		submissionID = "prompt:" + submissionID
	}
	return submissionID
}

func (s *Server) admitDurablePrompt(
	ctx context.Context,
	msg *ws.Message,
	req PromptRequest,
) (string, *ws.Message) {
	payload, err := promptSubmissionPayload(req)
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "prompt submission could not be recorded", nil)
		return "", resp
	}
	submissionID := promptSubmissionID(req, msg.ID)
	sessionID, incarnationID, generation := s.procMgr.DeliverySubmissionIdentity()
	submission, err := s.procMgr.AdmitDeliverySubmission(ctx, journal.Submission{
		ID:                submissionID,
		SessionID:         sessionID,
		IncarnationID:     incarnationID,
		HarnessGeneration: generation,
		Hash:              journal.SubmissionHash(payload),
		Payload:           payload,
	})
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
			"prompt submission could not be admitted", promptAdmissionErrorDetails(err))
		return "", resp
	}
	if resp := durableSubmissionResponse(msg, submission); resp != nil {
		return "", resp
	}
	return submission.ID, nil
}

func durableSubmissionResponse(msg *ws.Message, submission journal.Submission) *ws.Message {
	switch submission.State {
	case journal.SubmissionDispatching, journal.SubmissionInterruptedUnknown:
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "prompt outcome is uncertain; reconcile before retrying", map[string]interface{}{
			"submission_id": submission.ID,
			"state":         submission.State,
		})
		return resp
	case journal.SubmissionCompleted:
		resp, _ := ws.NewResponse(msg.ID, msg.Action, PromptResponse{Success: true, SubmissionID: submission.ID})
		return resp
	case journal.SubmissionFailed, journal.SubmissionCancelled:
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "prompt submission is already settled", map[string]interface{}{
			"submission_id": submission.ID,
			"state":         submission.State,
		})
		return resp
	default:
		return nil
	}
}

// promptSubmissionPayload excludes transport correlation fields from the
// immutable submission hash. A reconnect can allocate a new prompt generation
// while preserving the same prompt, attachments, and steering intent.
func promptSubmissionPayload(req PromptRequest) ([]byte, error) {
	return json.Marshal(struct {
		Text        string                 `json:"text"`
		Attachments []v1.MessageAttachment `json:"attachments,omitempty"`
		Steer       bool                   `json:"steer,omitempty"`
	}{
		Text: strings.TrimPrefix(req.Text, req.WorkflowPrefix), Attachments: req.Attachments, Steer: req.Steer,
	})
}

// handleWSBlockBackgroundRequests succeeds without effect for adapters that do
// not track background subagents.
func (s *Server) handleWSBlockBackgroundRequests(msg *ws.Message) *ws.Message {
	if blocker, ok := s.procMgr.GetAdapter().(adapter.BackgroundRequestBlocker); ok {
		blocker.BlockBackgroundRequests()
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, CancelResponse{Success: true})
	return resp
}

func (s *Server) handleWSCancel(ctx context.Context, msg *ws.Message) *ws.Message {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	response := CancelResponse{}
	if reporter, ok := agentAdapter.(adapter.ProviderTurnEndEvidenceReporter); ok {
		response.ProviderTurnEndEvidenceSupported = reporter.SupportsProviderTurnEndEvidence()
	}
	nativeConfirmed, cancelErr := s.cancelAcceptedTurn(ctx, agentAdapter)
	response.NativeInterruptionConfirmed = nativeConfirmed
	if cancelErr != nil {
		notAck := errors.Is(cancelErr, acptransport.ErrTurnCancelNotAcknowledged)
		if notAck {
			s.logger.Warn("cancel not acknowledged by in-flight prompt", zap.Error(cancelErr))
		} else {
			s.logger.Error("cancel failed", zap.Error(cancelErr))
		}
		response.Success = false
		response.Error = cancelErr.Error()
		response.NotAcknowledged = notAck
		resp, _ := ws.NewResponse(msg.ID, msg.Action, response)
		return resp
	}

	s.logger.Info("cancel acknowledged")
	response.Success = true
	resp, _ := ws.NewResponse(msg.ID, msg.Action, response)
	return resp
}

func (s *Server) handleWSPermissionRespond(_ context.Context, msg *ws.Message) *ws.Message {
	var req PermissionRespondRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	s.logger.Info("received permission response",
		zap.String("pending_id", req.PendingID),
		zap.String("option_id", req.OptionID),
		zap.Bool("cancelled", req.Cancelled))

	if err := s.procMgr.RespondToPermission(req.PendingID, req.OptionID, req.Cancelled); err != nil {
		s.logger.Error("failed to respond to permission", zap.Error(err))
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeNotFound, err.Error(), nil)
		return resp
	}

	resp, _ := ws.NewResponse(msg.ID, msg.Action, PermissionRespondResponse{Success: true})
	return resp
}

func (s *Server) handleWSStderr(_ context.Context, msg *ws.Message) *ws.Message {
	lines := s.procMgr.GetRecentStderr()
	resp, _ := ws.NewResponse(msg.ID, msg.Action, AgentStderrResponse{Lines: lines})
	return resp
}

// probeBackgroundWorkloads is a seam over probe.ProbeBackgroundWorkloads so
// tests can assert handleWSBackgroundProbe forwards req.SessionID without
// exercising a real process table.
var probeBackgroundWorkloads = probe.ProbeWithMatch

// handleWSBackgroundProbe implements agent.background.probe (spec
// docs/specs/disambiguate-waiting/spec.md, §"Probe transport"). It samples
// the running agent process's transitive descendant set for a member
// started at-or-after the active provider session's recorded turn start
// (D3/D5). Anything short of a clean sample — no adapter, an adapter that
// doesn't record turn starts, a request for another Kandev session, or no
// recorded turn start for the active provider session — reports
// ResultUnknown rather than an error, since "unknown" is itself one of the
// three valid response literals (AC-45); only a fully unavailable agent
// process is a transport-level error, consistent with the other handlers
// in this file.
func (s *Server) handleWSBackgroundProbe(_ context.Context, msg *ws.Message) *ws.Message {
	var req BackgroundProbeRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	recorder, ok := agentAdapter.(adapter.TurnStartRecorder)
	if !ok {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(probe.ResultUnknown)})
		return resp
	}

	if req.SessionID == "" || req.SessionID != s.cfg.SessionID {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(probe.ResultUnknown)})
		return resp
	}

	providerSessionID := agentAdapter.GetSessionID()
	turnStart, ok := recorder.RecordedTurnStart(providerSessionID)
	if !ok {
		resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(probe.ResultUnknown)})
		return resp
	}

	var match probe.Match
	result, err := probeBackgroundWorkloads(s.procMgr.AgentPID(), turnStart, req.SessionID, &match)
	s.probeMu.Lock()
	changed := s.lastProbeMatch != match
	s.lastProbeMatch = match
	s.probeMu.Unlock()
	if changed && match.PID != 0 {
		s.logger.Debug("background process detected", zap.String("session_id", req.SessionID), zap.Int("pid", match.PID), zap.String("executable", match.Executable), zap.Time("started_at", match.Started), zap.String("method", match.Method))
	}
	if err != nil {
		s.logger.Warn("background probe failed", zap.String("session_id", req.SessionID), zap.Error(err))
	}

	resp, _ := ws.NewResponse(msg.ID, msg.Action, BackgroundProbeResponse{Result: string(result)})
	return resp
}

func (s *Server) handleWSSetMode(ctx context.Context, msg *ws.Message) *ws.Message {
	var req struct {
		SessionID string `json:"session_id"`
		ModeID    string `json:"mode_id"`
	}
	var result streams.ModeResult
	resp := s.adapterAction(ctx, msg, &req, func(a adapter.AgentAdapter) error {
		ms, ok := a.(adapter.ModeSettableAdapter)
		if !ok {
			return fmt.Errorf("agent does not support mode switching")
		}
		var err error
		result, err = ms.SetMode(ctx, req.ModeID)
		return err
	})
	if resp.Type == ws.MessageTypeError {
		return resp
	}
	// The caller needs the mode the agent ended up in, not the one it asked
	// for: a clamped mode is otherwise reported as a clean apply.
	settled, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{
		"success":   true,
		"requested": result.Requested,
		"effective": result.Effective,
		"confirmed": result.Confirmed,
	})
	return settled
}

// adapterAction extracts common boilerplate for WS handlers that operate on the agent adapter:
// parse payload, get adapter, assert interface, call action.
func (s *Server) adapterAction(
	ctx context.Context,
	msg *ws.Message,
	payload any,
	action func(agentAdapter adapter.AgentAdapter) error,
) *ws.Message {
	if err := msg.ParsePayload(payload); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	if err := action(agentAdapter); err != nil {
		s.logger.Error(msg.Action+" failed", zap.Error(err))
		code := ws.ErrorCodeInternalError
		var rejected *streams.SessionConfigurationRejectedError
		if errors.As(err, &rejected) {
			code = ws.ErrorCodeValidation
		}
		resp, _ := ws.NewError(msg.ID, msg.Action, code, err.Error(), nil)
		return resp
	}

	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true})
	return resp
}

func (s *Server) handleWSSetModel(ctx context.Context, msg *ws.Message) *ws.Message {
	var req struct {
		ModelID string `json:"model_id"`
	}
	var result streams.ConfigurationResult
	resultSupported := false
	resp := s.adapterAction(ctx, msg, &req, func(a adapter.AgentAdapter) error {
		ms, ok := a.(adapter.ModelSettableAdapter)
		if !ok {
			return fmt.Errorf("agent does not support model switching")
		}
		if resultSetter, ok := a.(adapter.ModelConfigurationResultAdapter); ok {
			resultSupported = true
			var err error
			result, err = resultSetter.SetModelWithResult(ctx, req.ModelID)
			return err
		}
		return ms.SetModel(ctx, req.ModelID)
	})
	if resp.Type == ws.MessageTypeError || !resultSupported {
		return resp
	}
	settled, _ := ws.NewResponse(msg.ID, msg.Action, result)
	return settled
}

func (s *Server) handleWSSetConfigOption(ctx context.Context, msg *ws.Message) *ws.Message {
	var req struct {
		ConfigID                   string                        `json:"config_id"`
		Value                      string                        `json:"value"`
		SessionSettingsPolicy      streams.SessionSettingsPolicy `json:"session_settings_policy,omitempty"`
		IncludeConfigurationResult bool                          `json:"include_configuration_result,omitempty"`
	}
	var result streams.ConfigurationResult
	resultSupported := false
	resp := s.adapterAction(ctx, msg, &req, func(a adapter.AgentAdapter) error {
		policy := req.SessionSettingsPolicy
		if policy == "" {
			policy = streams.SessionSettingsPolicyStrict
		}
		if policy != streams.SessionSettingsPolicyStrict && policy != streams.SessionSettingsPolicyProviderRestored {
			return fmt.Errorf("unsupported session settings policy %q", policy)
		}
		cs, ok := a.(adapter.ConfigOptionSettableAdapter)
		if !ok {
			return fmt.Errorf("agent does not support set_config_option")
		}
		if req.IncludeConfigurationResult {
			if resultSetter, ok := a.(adapter.ConfigOptionResultAdapter); ok {
				resultSupported = true
				var err error
				result, err = resultSetter.SetConfigOptionWithResult(streams.WithSessionSettingsPolicy(ctx, policy), req.ConfigID, req.Value)
				return err
			}
		}
		return cs.SetConfigOption(streams.WithSessionSettingsPolicy(ctx, policy), req.ConfigID, req.Value)
	})
	if resp.Type == ws.MessageTypeError || !resultSupported {
		return resp
	}
	settled, _ := ws.NewResponse(msg.ID, msg.Action, result)
	return settled
}

func (s *Server) handleWSSetSessionTitle(ctx context.Context, msg *ws.Message) *ws.Message {
	var req struct {
		SessionID string `json:"session_id"`
		Title     string `json:"title"`
	}
	var title string
	resp := s.adapterAction(ctx, msg, &req, func(a adapter.AgentAdapter) error {
		setter, ok := a.(adapter.SessionTitleSetter)
		if !ok {
			return fmt.Errorf("agent does not support session titles")
		}
		normalized, err := setter.SetSessionTitle(ctx, req.SessionID, req.Title)
		if err != nil {
			return err
		}
		title = normalized
		return nil
	})
	if resp.Type == ws.MessageTypeError {
		return resp
	}
	settled, _ := ws.NewResponse(msg.ID, msg.Action, map[string]any{"success": true, "title": title})
	return settled
}

func (s *Server) handleWSAuthenticate(ctx context.Context, msg *ws.Message) *ws.Message {
	var req struct {
		MethodID string `json:"method_id"`
	}
	return s.adapterAction(ctx, msg, &req, func(a adapter.AgentAdapter) error {
		aa, ok := a.(adapter.AuthenticatableAdapter)
		if !ok {
			return fmt.Errorf("agent does not support authenticate")
		}
		return aa.Authenticate(ctx, req.MethodID)
	})
}

func (s *Server) handleWSAuthStatus(msg *ws.Message) *ws.Message {
	var req struct {
		AttemptID string `json:"attempt_id,omitempty"`
	}
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}
	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}
	provider, ok := agentAdapter.(adapter.AuthStatusProvider)
	if !ok {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeUnavailable, "agentctl does not support auth status; upgrade required", nil)
		return resp
	}
	status := provider.AuthStatus()
	if req.AttemptID != "" && status.AttemptID != req.AttemptID {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "auth attempt is no longer active", nil)
		return resp
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, status)
	return resp
}

func (s *Server) handleWSResetSession(ctx context.Context, msg *ws.Message) *ws.Message {
	var req NewSessionRequest
	if err := msg.ParsePayload(&req); err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "invalid request: "+err.Error(), nil)
		return resp
	}

	agentAdapter := s.procMgr.GetAdapter()
	if agentAdapter == nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent not running", nil)
		return resp
	}

	sr, ok := agentAdapter.(adapter.SessionResettableAdapter)
	if !ok {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "agent does not support session reset", nil)
		return resp
	}

	mcpServers, err := s.sessionMCPServers(req.McpServers, req.WorkflowInvocationID)
	if err != nil {
		resp, _ := ws.NewError(msg.ID, msg.Action, ws.ErrorCodeForbidden, err.Error(), nil)
		return resp
	}

	ctx = s.startMCPAttachmentAttempt(ctx, mcpServers, req.MCPResolution)
	attachmentContext, _ := streams.MCPAttachmentContextFromContext(ctx)
	var sessionID string
	if len(req.AdditionalDirectories) > 0 {
		workspaceAdapter, ok := agentAdapter.(adapter.ProjectWorkspaceAdapter)
		if !ok {
			err = fmt.Errorf("agent does not support project workspace directories")
		} else {
			sessionID, err = workspaceAdapter.ResetSessionWithAdditionalDirectories(ctx, mcpServers, req.AdditionalDirectories)
		}
	} else {
		sessionID, err = sr.ResetSession(ctx, mcpServers)
	}
	s.finishMCPAttachmentAttempt(ctx, agentAdapter, attachmentContext.Attempt.AttemptID, mcpServers, err)
	if err != nil {
		logSessionOperationFailure(s.logger, "session reset failed", "reset", agentAdapter, err)
		details := sessionOperationErrorDetails(agentAdapter, err, nil)
		resp, _ := ws.NewError(
			msg.ID,
			msg.Action,
			ws.ErrorCodeInternalError,
			sessionOperationErrorMessage(agentAdapter, err, err.Error()),
			details,
		)
		return resp
	}

	s.procMgr.SyncOpenCodePluginSession(agentAdapter)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, NewSessionResponse{
		Success:             true,
		SessionID:           sessionID,
		ModelState:          sessionModelState(agentAdapter),
		AttachmentAttemptID: attachmentContext.Attempt.AttemptID,
	})
	return resp
}

func sessionOperationErrorDetails(
	agentAdapter adapter.AgentAdapter,
	err error,
	details map[string]interface{},
) map[string]interface{} {
	failure := acptransport.ProjectSessionOperationFailure(err, sessionOperationAuthMethods(agentAdapter))
	if failure == nil {
		return details
	}
	if details == nil {
		details = make(map[string]interface{})
	}
	details["session_failure"] = failure
	return details
}

func sessionOperationAuthMethods(agentAdapter adapter.AgentAdapter) []streams.AuthMethodInfo {
	provider, ok := agentAdapter.(adapter.SessionOperationAuthMethodsProvider)
	if !ok {
		return nil
	}
	return provider.GetSessionOperationAuthMethods()
}

func sessionOperationAuthenticationFailure(agentAdapter adapter.AgentAdapter, err error) bool {
	return acptransport.ProjectSessionOperationFailure(err, sessionOperationAuthMethods(agentAdapter)) != nil
}

func sessionOperationErrorMessage(agentAdapter adapter.AgentAdapter, err error, fallback string) string {
	if sessionOperationAuthenticationFailure(agentAdapter, err) {
		return "authentication required"
	}
	if fallback != "" {
		return fallback
	}
	return err.Error()
}

func logSessionOperationFailure(
	log *logger.Logger,
	message string,
	operation string,
	agentAdapter adapter.AgentAdapter,
	err error,
) {
	if sessionOperationAuthenticationFailure(agentAdapter, err) {
		log.Error(message,
			zap.String("operation", operation),
			zap.String("error_class", "authentication_required"),
		)
		return
	}
	log.Error(message, zap.Error(err))
}

func sessionModelState(agentAdapter adapter.AgentAdapter) *streams.SessionModelState {
	provider, ok := agentAdapter.(adapter.SessionModelStateProvider)
	if !ok {
		return nil
	}
	return provider.GetSessionModelState()
}

// providerErrorContext reads the adapter state a generic ACP prompt-error
// projection needs but cannot derive from the error itself: the negotiated
// provider identity and the session's settled model identity. An adapter that
// does not implement the optional interface yields no context, and the
// projection omits both fields.
func providerErrorContext(agentAdapter adapter.AgentAdapter) (providerID, modelID string) {
	provider, ok := agentAdapter.(adapter.ProviderErrorContextProvider)
	if !ok {
		return "", ""
	}
	return provider.ProviderErrorContext()
}

// promptOrSteer routes a prompt to the steering path when the caller asked for it
// and the adapter can actually do it. An adapter that does not implement
// SteerablePrompter, or a connected agent that never advertised the capability,
// falls back to the ordinary prompt — the message still reaches the agent, just
// at the next turn boundary, which is exactly today's behavior.
type promptAdmissionPreparation struct {
	run           func(context.Context) error
	abort         func()
	pendingCanvas *string
	canvasGuided  bool
	response      *ws.Message
}

func (s *Server) prepareWSPromptAdmission(
	ctx context.Context,
	msg *ws.Message,
	adpt adapter.AgentAdapter,
	req PromptRequest,
	durable bool,
	steerSupported bool,
) promptAdmissionPreparation {
	pendingCanvas := s.pendingCanvasGuidance.Load()
	prepared, guided := preparePromptRequest(req, pendingCanvas)
	preparation := promptAdmissionPreparation{pendingCanvas: pendingCanvas, canvasGuided: guided}
	admitter, ok := promptAdmitterFor(adpt)
	if !ok || steerSupported {
		return preparation
	}
	admissionCtx := ctx
	if durable && !req.Steer {
		admissionCtx = streams.WithPromptSubmissionID(admissionCtx, promptSubmissionID(req, msg.ID))
	}
	run, abort, err := admitter.AdmitPrompt(
		admissionCtx, prepared.Text, prepared.Attachments, prepared.PromptGeneration,
	)
	if err == nil {
		preparation.run, preparation.abort = run, abort
		return preparation
	}
	if errors.Is(err, streams.ErrPromptAdmissionDeferred) {
		s.logger.Info("prompt admission deferred while an interaction is active",
			zap.Uint64("prompt_generation", req.PromptGeneration))
		preparation.response, _ = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict,
			"prompt admission deferred while an interaction is pending",
			map[string]interface{}{"kind": streams.PromptRefusalAdmissionDeferred})
		return preparation
	}
	s.logger.Warn("prompt admission failed",
		zap.Uint64("prompt_generation", req.PromptGeneration), zap.Error(err))
	preparation.response, _ = ws.NewError(msg.ID, msg.Action, ws.ErrorCodeConflict, "prompt admission failed", nil)
	return preparation
}

func promptAdmitterFor(adpt adapter.AgentAdapter) (adapter.PromptAdmitter, bool) {
	admitter, ok := adpt.(adapter.PromptAdmitter)
	return admitter, ok
}

func promptSteerSupported(adpt adapter.AgentAdapter) bool {
	steerable, ok := adpt.(adapter.SteerablePrompter)
	return ok && steerable.SupportsSteering()
}

func promptOrSteer(
	ctx context.Context,
	adpt adapter.AgentAdapter,
	req PromptRequest,
) error {
	if req.Steer && promptSteerSupported(adpt) {
		return adpt.(adapter.SteerablePrompter).PromptSteer(
			ctx, req.Text, req.Attachments, req.PromptGeneration,
		)
	}
	return adpt.Prompt(ctx, req.Text, req.Attachments, req.PromptGeneration)
}
