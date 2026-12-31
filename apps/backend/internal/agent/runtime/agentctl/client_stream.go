package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/agentctl/tracing"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.uber.org/zap"
)

// ErrAgentStreamNotConnected identifies requests that cannot be delivered
// because the agent updates stream has already disconnected. Callers use this
// to distinguish an already-stopped agent from a live transport failure.
var ErrAgentStreamNotConnected = errors.New("agent stream not connected")

// registerPendingRequest only registers requests on the active agent stream.
func (c *Client) registerPendingRequest(reqID string, respCh chan *ws.Message, conn *websocket.Conn) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if conn == nil || c.agentStreamConn != conn {
		return false
	}

	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	if c.pendingRequests == nil {
		c.pendingRequests = make(map[string]chan *ws.Message)
	}
	if c.pendingRequestConns == nil {
		c.pendingRequestConns = make(map[string]*websocket.Conn)
	}
	c.pendingRequests[reqID] = respCh
	c.pendingRequestConns[reqID] = conn
	return true
}

// sendStreamRequest sends a request over the agent WebSocket stream and waits for a response.
// It creates a ws.Message with a UUID, registers a pending response channel,
// writes the message to the stream, and blocks until a response arrives or context is cancelled.
func (c *Client) sendStreamRequest(ctx context.Context, action string, payload interface{}) (*ws.Message, error) {
	c.mu.RLock()
	conn := c.agentStreamConn
	c.mu.RUnlock()

	if conn == nil {
		return nil, &RequestNotSentError{Err: ErrAgentStreamNotConnected}
	}

	reqID := uuid.New().String()

	// Start tracing span for the request/response round-trip
	ctx, span := tracing.TraceWSRequest(ctx, action, reqID, c.executionID, c.sessionID)
	defer span.End()

	msg, err := ws.NewRequest(reqID, action, payload)
	if err != nil {
		tracing.TraceWSResponse(span, "", err)
		return nil, &RequestNotSentError{Err: fmt.Errorf("failed to create request message: %w", err)}
	}

	// Inject trace context (traceparent) into WS message metadata for cross-process propagation
	otel.GetTextMapPropagator().Inject(ctx, propagation.MapCarrier(msg.EnsureMetadata()))

	// Register pending request
	respCh := make(chan *ws.Message, 1)
	if !c.registerPendingRequest(reqID, respCh, conn) {
		tracing.TraceWSResponse(span, "", ErrAgentStreamNotConnected)
		return nil, &RequestNotSentError{Err: ErrAgentStreamNotConnected}
	}

	// Clean up on exit
	defer func() {
		c.pendingMu.Lock()
		delete(c.pendingRequests, reqID)
		delete(c.pendingRequestConns, reqID)
		c.pendingMu.Unlock()
	}()

	// Serialize write to stream
	data, err := json.Marshal(msg)
	if err != nil {
		tracing.TraceWSResponse(span, "", err)
		return nil, &RequestNotSentError{Err: fmt.Errorf("failed to marshal request: %w", err)}
	}

	c.streamWriteMu.Lock()
	if err := ctx.Err(); err != nil {
		c.streamWriteMu.Unlock()
		tracing.TraceWSResponse(span, "", err)
		return nil, &RequestNotSentError{Err: err}
	}
	// Honor a caller deadline for the write itself, not just the response wait:
	// a stalled conn.WriteMessage (full send buffer to a half-open peer) would
	// otherwise block uninterruptibly and, for a steer, pin the lifecycle lock the
	// caller holds across this RPC. streamWriteMu serializes writers, so setting
	// and clearing the shared deadline here cannot race a concurrent write.
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetWriteDeadline(deadline)
	}
	writeErr := conn.WriteMessage(websocket.TextMessage, data)
	_ = conn.SetWriteDeadline(time.Time{}) // clear so later writers are unbounded
	c.streamWriteMu.Unlock()
	if writeErr != nil {
		tracing.TraceWSResponse(span, "", writeErr)
		return nil, fmt.Errorf("failed to write request to stream: %w", writeErr)
	}

	// Wait for response or context cancellation
	select {
	case resp := <-respCh:
		if resp == nil {
			disconnErr := fmt.Errorf("%w while waiting for response", ErrAgentStreamNotConnected)
			tracing.TraceWSResponse(span, "", disconnErr)
			return nil, disconnErr
		}
		tracing.TraceWSResponse(span, string(resp.Type), nil)
		return resp, nil
	case <-ctx.Done():
		tracing.TraceWSResponse(span, "", ctx.Err())
		return nil, ctx.Err()
	}
}

// handleStreamReplyFrame classifies reply frames before agent-event decoding.
// A response, or an error carrying a request ID, is a reply even when its
// pending request already ended; it resolves the request or is discarded as a
// late reply. An agent error event has no top-level request ID and is left for
// event decoding.
func (c *Client) handleStreamReplyFrame(msg *ws.Message) bool {
	isReply := msg.Type == ws.MessageTypeResponse ||
		(msg.Type == ws.MessageTypeError && msg.ID != "")
	if !isReply {
		return false
	}
	if c.resolvePendingRequest(msg) {
		return true
	}
	c.logger.Debug("discarding late agent stream reply",
		zap.String("type", string(msg.Type)),
		zap.String("id", msg.ID),
		zap.String("action", msg.Action),
	)
	return true
}

// resolvePendingRequest matches a response message to a pending request by ID.
// Returns true if the message was matched to a pending request.
func (c *Client) resolvePendingRequest(msg *ws.Message) bool {
	if msg.ID == "" {
		return false
	}

	c.pendingMu.Lock()
	ch, ok := c.pendingRequests[msg.ID]
	if ok {
		// Resolve while holding pendingMu so a stream cleanup cannot close the
		// channel between the lookup and this send.
		select {
		case ch <- msg:
		default:
		}
	}
	c.pendingMu.Unlock()

	if !ok {
		return false
	}
	return true
}

// cleanupPendingRequests unblocks pending requests owned by conn with nil
// (signaling disconnect). A nil connection retains the all-stream cleanup
// behavior used by tests and shutdown paths.
func (c *Client) cleanupPendingRequests(conn *websocket.Conn) {
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()

	for id, ch := range c.pendingRequests {
		if conn != nil && c.pendingRequestConns[id] != conn {
			continue
		}
		close(ch)
		delete(c.pendingRequests, id)
		delete(c.pendingRequestConns, id)
	}
}
