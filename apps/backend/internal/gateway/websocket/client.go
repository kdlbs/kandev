package websocket

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/wskeepalive"
	"github.com/kandev/kandev/internal/user/store"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const maxConcurrentSessionGitRefreshes = 4

const (
	// Time allowed to write a message to the peer
	writeWait = wskeepalive.DefaultWriteWait

	// Time allowed to read the next pong message from the peer
	pongWait = wskeepalive.DefaultPongWait

	// Send pings to peer with this period (must be less than pongWait)
	pingPeriod = wskeepalive.DefaultPingPeriod

	// Maximum message size allowed from peer
	// Increased to support image attachments (base64 encoded images are ~33% larger)
	maxMessageSize = 32 * 1024 * 1024 // 32MB

	// Control frames (RPC responses and errors) use a separate bounded queue so
	// high-volume session notifications cannot fill the queue and make a user
	// action appear to time out.
	controlSendBufferSize   = 256
	responseErrorKey        = "error"
	sessionIDPayloadKey     = "session_id"
	eventTypePayloadKey     = "type"
	eventSequencePayloadKey = "sequence"
	taskIDPayloadKey        = "task_id"
)

// Client represents a single WebSocket connection
type Client struct {
	ID string
	// identity is the authenticated caller behind this connection. Zero for
	// anonymous connections (auth disabled and no synthetic identity set by
	// the HTTP middleware — e.g. direct hub tests); synthetic in disabled
	// mode; a real user when auth is enabled.
	identity                  authn.Identity
	conn                      *websocket.Conn
	hub                       *Hub
	send                      chan outboundNotification
	controlSend               chan outboundNotification
	subscriptions             map[string]bool // Task IDs this client is subscribed to
	sessionSubscriptions      map[string]bool // Session IDs this client is subscribed to
	sessionFocus              map[string]bool // Session IDs this client has focused (a strict subset of subscriptions, conceptually — see hub_session_mode.go)
	conversationSubscriptions map[string]conversationSubscription
	userSubscriptions         map[string]bool // User IDs this client is subscribed to
	runSubscriptions          map[string]bool // Office run IDs this client is subscribed to (for run.event.appended)
	systemMetricsSubscribed   bool
	resourceSessions          []string
	// resourceMu orders resource demand changes. Take it before hub.mu.
	resourceMu         sync.Mutex
	resourceGeneration uint64
	mu                 sync.RWMutex
	closed             bool
	// localClose holds why this side closed the connection. The first reason
	// wins, because the read pump only observes the closed socket.
	localClose        atomic.Pointer[string]
	logger            *logger.Logger
	gitRefreshMu      sync.Mutex
	gitRefreshCancels map[uint64]context.CancelFunc
	gitRefreshNextID  uint64
	gitRefreshClosed  bool

	// Replaceable session.message.updated traffic is scheduled separately from
	// semantic notifications so one noisy session cannot fill the shared FIFO.
	// Each session queue contains replaceable segments separated by semantic
	// barriers. This prevents an update published after a barrier from overtaking
	// that barrier while still allowing coalescing within the current segment.
	replaceableByKey           map[queuedReplaceableKey]outboundNotification
	replaceableBySession       map[string][]sessionNotificationQueueItem
	replaceableCurrentByKey    map[replaceableNotificationKey]queuedReplaceableKey
	replaceableSessionOrder    []string
	replaceableRoundRobin      int
	nextReplaceableSequence    uint64
	scheduledSemantic          int
	notificationWake           chan struct{}
	replaceableReplacements    uint64
	replaceableEvictions       uint64
	replaceableRejected        uint64
	droppedSemantic            uint64
	replaceablePerSessionLimit int
	replaceableGlobalLimit     int
}

// NewClient creates a new WebSocket client
func NewClient(id string, identity authn.Identity, conn *websocket.Conn, hub *Hub, log *logger.Logger) *Client {
	return &Client{
		ID:                        id,
		identity:                  identity,
		conn:                      conn,
		hub:                       hub,
		send:                      make(chan outboundNotification, 256),
		controlSend:               make(chan outboundNotification, controlSendBufferSize),
		subscriptions:             make(map[string]bool),
		sessionSubscriptions:      make(map[string]bool),
		sessionFocus:              make(map[string]bool),
		conversationSubscriptions: make(map[string]conversationSubscription),
		userSubscriptions:         make(map[string]bool),
		runSubscriptions:          make(map[string]bool),
		replaceableByKey:          make(map[queuedReplaceableKey]outboundNotification),
		replaceableBySession:      make(map[string][]sessionNotificationQueueItem),
		replaceableCurrentByKey:   make(map[replaceableNotificationKey]queuedReplaceableKey),
		notificationWake:          make(chan struct{}, 1),
		gitRefreshCancels:         make(map[uint64]context.CancelFunc),
		logger:                    log.WithFields(zap.String("client_id", id)),
	}
}

func (c *Client) identitySnapshot() authn.Identity {
	c.mu.RLock()
	identity := c.identity
	c.mu.RUnlock()
	return identity
}

// dispatchContext returns the hub's lifetime context carrying this client's
// identity and server-assigned connection ID. The latter is used by
// connection-bound queue edit leases and never comes from the request payload.
func (c *Client) dispatchContext() context.Context {
	return c.dispatchContextFor(c.identitySnapshot())
}

func (c *Client) dispatchContextFor(identity authn.Identity) context.Context {
	ctx := c.hub.DispatchContext()
	ctx = ws.WithConnectionID(ctx, c.ID)
	if identity.UserID != "" {
		ctx = authn.WithIdentity(ctx, identity)
	}
	return ctx
}

// revalidateIdentity refreshes the live credential and managed deadline for
// this connection before dispatch or delivery. A revoked or expired credential
// returns false and the caller closes the socket without writing the frame.
func (c *Client) revalidateIdentity() bool {
	if c.hub == nil || c.hub.authPolicy.Revalidate == nil {
		return true
	}
	identity := c.identitySnapshot()
	updated, ok := c.hub.authPolicy.Revalidate(c.dispatchContextFor(identity), identity)
	if !ok {
		return false
	}
	c.mu.Lock()
	c.identity = updated
	c.mu.Unlock()
	return true
}

// ReadPump pumps messages from the WebSocket connection to the hub.
//
// The ctx argument is retained for API stability but is not consulted by the
// pump itself — Gorilla's ReadMessage blocks on the conn only, so teardown
// happens via the conn close path (driven by client disconnect, server
// shutdown closing all conns, or pong timeout). Dispatched handlers use the
// hub's lifetime context instead; see handleMessage.
func (c *Client) ReadPump(_ context.Context) {
	defer func() {
		c.cancelSessionGitRefreshes()
		c.hub.Unregister(c)
		if err := c.conn.Close(); err != nil {
			c.logger.Debug("failed to close websocket connection", zap.Error(err))
		}
	}()

	c.conn.SetReadLimit(maxMessageSize)
	if err := c.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		c.logger.Debug("failed to set read deadline", zap.Error(err))
	}
	connectedAt := time.Now()
	lastReceived := connectedAt
	c.conn.SetPongHandler(func(string) error {
		lastReceived = time.Now()
		c.noteKeepalive(deliveryStagePong, "received", 0)
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			// CloseNormalClosure (1000): Normal browser close
			// CloseGoingAway (1001): Client navigating away
			// CloseNoStatusReceived (1005): Client closed without status (normal browser close)
			// CloseAbnormalClosure (1006): Abnormal close (network drop)
			outcome := classifyReadClose(err)
			c.logReadClose(outcome, err, connectedAt, lastReceived)
			c.noteKeepalive(deliveryStageClose, outcome, 0)
			break
		}
		lastReceived = time.Now()

		// Parse the message
		var msg ws.Message
		if err := json.Unmarshal(message, &msg); err != nil {
			c.logger.Error("Failed to parse message", zap.Error(err))
			c.sendError("", "", ws.ErrorCodeBadRequest, "Invalid message format", nil)
			continue
		}

		traceID, started := c.beginInboundTrace(len(message), msg.Action, msg.ID)
		if c.handleSessionMembershipMessage(&msg) {
			c.noteInboundResult(traceID, msg.Action, started, "done")
			continue
		}
		// Independent requests remain concurrent so long-running handlers
		// do not block other requests.
		go c.handleMessageWithTrace(&msg, traceID, started)
	}
}

// Reasons for closing the connection from this side.
const (
	localCloseSendClosed   = "send_closed"
	localCloseUnauthorized = "unauthorized"
	localCloseWriteFailed  = "write_failed"
	localClosePingFailed   = "ping_failed"
)

func (c *Client) noteLocalClose(reason string) {
	c.localClose.CompareAndSwap(nil, &reason)
}

// logReadClose reports a read that ended for any reason but a normal peer
// close. A socket this side closed is not a read failure, so it names the
// reason instead. A lost peer carries the timing that tells a sleeping device
// from a dropped transport.
func (c *Client) logReadClose(outcome string, err error, connectedAt, lastReceived time.Time) {
	fields := []zap.Field{
		zap.Int64("connection_age_ms", time.Since(connectedAt).Milliseconds()),
		zap.Int64("since_last_received_ms", time.Since(lastReceived).Milliseconds()),
	}
	switch outcome {
	case deliveryOutcomeNormal:
	case deliveryOutcomeLocal:
		reason := "unknown"
		if noted := c.localClose.Load(); noted != nil {
			reason = *noted
		}
		c.logger.Info("WebSocket closed by server", append(fields, zap.String("reason", reason))...)
	default:
		c.logger.Error("WebSocket read error", append(fields, zap.String("outcome", outcome), zap.Error(err))...)
	}
}

// handleMessageWithTrace keeps the diagnostic handoff out of the request
// execution path and records the handler return when it completes.
func (c *Client) handleMessageWithTrace(msg *ws.Message, traceID uint64, started time.Time) {
	c.handleMessage(msg)
	c.noteInboundResult(traceID, msg.Action, started, "done")
}

// Session membership changes follow socket order. Snapshot loading does not
// hold up subsequent membership changes or independent requests.
func (c *Client) handleSessionMembershipMessage(msg *ws.Message) bool {
	if !c.revalidateIdentity() {
		c.closeSend()
		return true
	}
	switch msg.Action {
	case ws.ActionSessionSubscribe:
		if sessionID, joined := c.registerSessionSubscription(msg); joined {
			go c.sendSessionData(sessionID)
		}
	case ws.ActionSessionUnsubscribe:
		c.handleSessionUnsubscribe(msg)
	default:
		return false
	}
	return true
}

// handleMessage processes an incoming message.
//
// Intentionally does NOT take the connection context. Dispatched handlers run
// under the hub's lifetime context so a mid-flight client disconnect doesn't
// abort in-progress side effects (see the comment on Dispatch below).
func (c *Client) handleMessage(msg *ws.Message) {
	c.logger.Debug("Received message",
		zap.String("action", msg.Action),
		zap.String("id", msg.ID))
	if !c.revalidateIdentity() {
		c.closeSend()
		return
	}

	if strings.HasPrefix(msg.Action, "mcp.") {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden,
			"MCP actions are not available over the raw WebSocket", nil)
		return
	}

	// Handle subscription actions specially (they need access to the client)
	switch msg.Action {
	case ws.ActionTaskSubscribe:
		c.handleSubscribe(msg)
		return
	case ws.ActionTaskUnsubscribe:
		c.handleUnsubscribe(msg)
		return
	case ws.ActionSessionSubscribe:
		c.handleSessionSubscribe(msg)
		return
	case ws.ActionSessionUnsubscribe:
		c.handleSessionUnsubscribe(msg)
		return
	case ws.ActionSessionConversationSubscribe:
		c.handleConversationSubscribe(msg)
		return
	case ws.ActionSessionConversationUnsubscribe:
		c.handleConversationUnsubscribe(msg)
		return
	case ws.ActionSessionFocus:
		c.handleSessionFocus(msg)
		return
	case ws.ActionSessionGitRefresh:
		c.handleSessionGitRefresh(msg)
		return
	case ws.ActionSessionDataRefresh:
		c.handleSessionDataRefresh(msg)
		return
	case ws.ActionSessionUnfocus:
		c.handleSessionUnfocus(msg)
		return
	case ws.ActionUserSubscribe:
		c.handleUserSubscribe(msg)
		return
	case ws.ActionUserUnsubscribe:
		c.handleUserUnsubscribe(msg)
		return
	case ws.ActionRunSubscribe:
		c.handleRunSubscribe(msg)
		return
	case ws.ActionRunUnsubscribe:
		c.handleRunUnsubscribe(msg)
		return
	case ws.ActionSystemMetricsSubscribe:
		c.handleSystemMetricsSubscribe(msg)
		return
	case ws.ActionSystemMetricsUnsubscribe:
		c.handleSystemMetricsUnsubscribe(msg)
		return
	case ws.ActionSystemResourcesReplace:
		c.handleSystemResourcesReplace(msg)
		return
	case ws.ActionSystemResourcesList:
		c.handleSystemResourcesList(msg)
		return
	}

	// Dispatch to handler using the hub's lifetime context, not the per-
	// connection one. The connection ctx is cancelled when the client
	// disconnects (page reload, nav, network drop). Using it here would
	// SIGKILL any exec.CommandContext subprocesses the handler spawned
	// (e.g. `gh pr`, `git`, agentctl HTTP requests) and abort
	// side-effecting work like session.launch mid-flight. We can't deliver
	// the response either way once the connection is gone, but the
	// handler's work should run to completion so it doesn't leave partial
	// state behind. The dispatch ctx still cancels on server shutdown.
	dispatchCtx := c.dispatchContext()

	// Per-user scoping backstop: refuse before the handler runs if the payload
	// names a task or session this client may not touch. See dispatch_scope.go
	// for why this lives here and not only in each handler.
	if err := c.authorizeAction(dispatchCtx, msg.Action, msg.Payload); err != nil {
		c.logger.Debug("denied out-of-scope action",
			zap.String("action", msg.Action),
			zap.String("user_id", c.identitySnapshot().UserID),
			zap.Error(err))
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "not found", nil)
		return
	}

	response, err := c.hub.dispatcher.Dispatch(dispatchCtx, msg)
	if err != nil {
		c.logger.Error("Handler error",
			zap.String("action", msg.Action),
			zap.Error(err))
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeInternalError, err.Error(), nil)
		return
	}

	if response != nil {
		c.sendMessage(response)
	}
}

// SubscribeRequest is the payload for task.subscribe
type SubscribeRequest struct {
	TaskID string `json:"task_id"`
}

// handleSubscribe handles task.subscribe action
func (c *Client) handleSubscribe(msg *ws.Message) {
	var req SubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}

	if req.TaskID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
		return
	}

	// Per-user scoping: a client may only observe tasks in its own workspaces.
	if check := c.hub.authPolicy.Subscriptions.Task; check != nil {
		if err := check(c.dispatchContext(), req.TaskID); err != nil {
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "cannot subscribe to this task", nil)
			return
		}
	}

	c.hub.SubscribeToTask(c, req.TaskID)

	// Send success response
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"task_id": req.TaskID,
	})
	c.sendMessage(resp)
}

type UserSubscribeRequest struct {
	UserID string `json:"user_id,omitempty"`
}

type SessionSubscribeRequest struct {
	SessionID        string  `json:"session_id"`
	Mode             string  `json:"mode,omitempty"`
	ConsumerKind     string  `json:"consumer_kind,omitempty"`
	PluginID         string  `json:"plugin_id,omitempty"`
	Generation       int64   `json:"generation,omitempty"`
	BindingToken     string  `json:"binding_token,omitempty"`
	LastSeenSequence *uint64 `json:"last_seen_sequence,omitempty"`
	ResumeToken      string  `json:"resume_token,omitempty"`
	ReplaceCursor    bool    `json:"replace_cursor,omitempty"`
	ConsumerID       string  `json:"consumer_id,omitempty"`
	WireID           string  `json:"wire_id,omitempty"`
}

// ownUserTopic resolves the user-topic this client may subscribe to: its own
// authenticated user, or the pre-auth default user for anonymous/synthetic
// connections (today's single-user behavior).
func (c *Client) ownUserTopic() string {
	identity := c.identitySnapshot()
	if identity.UserID != "" && !identity.Synthetic {
		return identity.UserID
	}
	return store.DefaultUserID
}

func (c *Client) handleUserSubscribe(msg *ws.Message) {
	var req UserSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}

	userID := req.UserID
	if userID == "" {
		userID = c.ownUserTopic()
	}
	if userID != c.ownUserTopic() {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "cannot subscribe to another user", nil)
		return
	}

	c.hub.SubscribeToUser(c, userID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"user_id": userID,
	})
	c.sendMessage(resp)
}

func (c *Client) handleSessionSubscribe(msg *ws.Message) {
	if sessionID, joined := c.registerSessionSubscription(msg); joined {
		c.sendSessionData(sessionID)
	}
}

func (c *Client) registerSessionSubscription(msg *ws.Message) (string, bool) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return "", false
	}

	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return "", false
	}
	if req.ConsumerKind != "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "legacy session stream subscriptions are no longer supported", nil)
		return "", false
	}

	if !c.maySubscribeSession(msg, req.SessionID) {
		return "", false
	}

	newMembership := c.hub.SubscribeToSession(c, req.SessionID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"session_id": req.SessionID,
	})
	c.sendMessage(resp)

	// Send initial session data only when this client newly joins. Duplicate
	// subscribe requests are acknowledgements, not snapshot replay commands.
	return req.SessionID, newMembership
}

// maySubscribeSession applies the per-user session scoping check, emitting the
// forbidden error itself. Returns true when the subscription may proceed.
func (c *Client) maySubscribeSession(msg *ws.Message, sessionID string) bool {
	check := c.hub.authPolicy.Subscriptions.Session
	if check == nil {
		return true
	}
	if err := check(c.dispatchContext(), sessionID); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "cannot subscribe to this session", nil)
		return false
	}
	return true
}

func (c *Client) handleUserUnsubscribe(msg *ws.Message) {
	var req UserSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	userID := req.UserID
	if userID == "" {
		userID = c.ownUserTopic()
	}
	if userID != c.ownUserTopic() {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "cannot unsubscribe from another user", nil)
		return
	}
	c.hub.UnsubscribeFromUser(c, userID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"user_id": userID,
	})
	c.sendMessage(resp)
}

// sendSessionData sends initial session data (e.g., git status) to the client
func (c *Client) sendSessionData(sessionID string) {
	ctx := context.Background()
	data, err := c.hub.GetSessionData(ctx, sessionID)
	if err != nil {
		c.logger.Error("Failed to get session data",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}

	if len(data) == 0 {
		return
	}

	c.logger.Debug("Sending session data",
		zap.String("session_id", sessionID),
		zap.Int("count", len(data)))

	// Send each piece of session data as a notification. Snapshots are data
	// traffic, not control traffic, so they must not consume the response queue.
	for _, msg := range data {
		payload, err := json.Marshal(msg)
		if err != nil {
			c.logger.Error("Failed to marshal session data", zap.Error(err))
			continue
		}
		c.sendBytesAuthorized(payload, c.hub.sessionAuthorizer(sessionID))
	}
}

// sendSessionGitData sends the bounded git snapshot used by the diff detail
// surface. The compatibility fallback may return the full legacy provider;
// filter it at the transport boundary so this action remains git-only.
func (c *Client) sendSessionGitData(sessionID string) {
	ctx := context.Background()
	data, err := c.hub.GetSessionGitData(ctx, sessionID)
	if err != nil {
		c.logger.Error("Failed to get session git data",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return
	}
	for _, msg := range data {
		if msg == nil || msg.Action != ws.ActionSessionGitEvent {
			continue
		}
		payload, err := json.Marshal(msg)
		if err != nil {
			c.logger.Error("Failed to marshal session git data", zap.Error(err))
			continue
		}
		c.sendBytesAuthorized(payload, c.hub.sessionAuthorizer(sessionID))
	}
}

// handleUnsubscribe handles task.unsubscribe action
func (c *Client) handleUnsubscribe(msg *ws.Message) {
	var req SubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}

	if req.TaskID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "task_id is required", nil)
		return
	}

	c.hub.UnsubscribeFromTask(c, req.TaskID)

	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"task_id": req.TaskID,
	})
	c.sendMessage(resp)
}

// RunSubscribeRequest is the payload for run.subscribe / run.unsubscribe.
type RunSubscribeRequest struct {
	RunID string `json:"run_id"`
}

// handleRunSubscribe handles run.subscribe action — registers this
// client on the per-run topic so it receives run.event.appended
// notifications. Clients fetch the snapshot via REST and only need
// the diff stream from this point forward; we deliberately replay no
// state on subscribe.
func (c *Client) handleRunSubscribe(msg *ws.Message) {
	var req RunSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.RunID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "run_id is required", nil)
		return
	}

	// Per-user scoping: a client may only observe runs in its own
	// workspaces. Every hook error maps to the same fixed (code, message)
	// pair below so an unknown run id and a foreign run id are
	// indistinguishable on the wire (no existence leak).
	if check := c.hub.authPolicy.Subscriptions.Run; check != nil {
		if err := check(c.dispatchContext(), req.RunID); err != nil {
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeForbidden, "cannot subscribe to this run", nil)
			return
		}
	}

	c.hub.SubscribeToRun(c, req.RunID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"run_id":  req.RunID,
	})
	c.sendMessage(resp)
}

// handleRunUnsubscribe handles run.unsubscribe action.
func (c *Client) handleRunUnsubscribe(msg *ws.Message) {
	var req RunSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.RunID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "run_id is required", nil)
		return
	}
	c.hub.UnsubscribeFromRun(c, req.RunID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
		"run_id":  req.RunID,
	})
	c.sendMessage(resp)
}

func (c *Client) handleSystemMetricsSubscribe(msg *ws.Message) {
	newlySubscribed := c.hub.SubscribeToSystemMetrics(c)
	active := false
	if len(msg.Payload) > 0 {
		var demand struct {
			Active bool `json:"active"`
		}
		if err := json.Unmarshal(msg.Payload, &demand); err == nil {
			active = demand.Active
		}
	}
	c.hub.setSystemMetricsActive(c.ID, active)
	payload := map[string]interface{}{"success": true}
	if newlySubscribed {
		if history, ok := c.hub.hostMetricsHistory(); ok {
			payload["history"] = history
		}
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, payload)
	c.sendMessage(resp)
}
func (c *Client) handleSystemMetricsUnsubscribe(msg *ws.Message) {
	c.hub.setSystemMetricsActive(c.ID, false)
	c.hub.UnsubscribeFromSystemMetrics(c)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success": true,
	})
	c.sendMessage(resp)
}

// handleSessionUnsubscribe handles session.unsubscribe action
func (c *Client) handleSessionUnsubscribe(msg *ws.Message) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return
	}
	if req.ConsumerKind != "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "legacy session stream subscriptions are no longer supported", nil)
		return
	}
	c.hub.UnsubscribeFromSession(c, req.SessionID)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"session_id": req.SessionID,
	})
	c.sendMessage(resp)
}

// handleSessionFocus handles session.focus — marks the session as actively
// viewed by this client, lifting backend polling to fast mode for the workspace.
// It intentionally sends only the control acknowledgement. Snapshot/data
// refreshes belong to explicit detail-surface requests and must not be replayed
// on every focus transition.
func (c *Client) handleSessionFocus(msg *ws.Message) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return
	}
	if !c.maySubscribeSession(msg, req.SessionID) {
		return
	}
	c.hub.FocusSession(c, req.SessionID)

	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"session_id": req.SessionID,
	})
	c.sendMessage(resp)
}

// handleSessionDataRefresh explicitly requests a fresh detail snapshot without
// changing subscription or focus state. Keeping this separate from focus
// makes repeated tab activation cheap and keeps focus acknowledgements small.
func (c *Client) handleSessionDataRefresh(msg *ws.Message) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return
	}
	if !c.maySubscribeSession(msg, req.SessionID) {
		return
	}

	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"session_id": req.SessionID,
	})
	c.sendMessage(resp)
	c.sendSessionData(req.SessionID)
}

// handleSessionGitRefresh explicitly requests only a fresh git-status
// snapshot for an already-focused session. Unlike the legacy generic data
// refresh, this does not replay session state, models, commands, or other
// detail-independent data.
func (c *Client) handleSessionGitRefresh(msg *ws.Message) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return
	}
	if !c.maySubscribeSession(msg, req.SessionID) {
		return
	}
	mode := req.Mode
	if mode == "" {
		mode = "fresh"
	}
	if mode != "fresh" && mode != "recover" && mode != "replay" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "mode must be fresh, recover, or replay", nil)
		return
	}
	ctx, finish, ok, atCapacity := c.beginSessionGitRefresh()
	if !ok {
		if atCapacity {
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeUnavailable, "Git status refresh capacity reached", nil)
		}
		return
	}
	defer finish()
	result, err := c.hub.GetSessionGitRefreshData(ctx, req.SessionID, mode)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		result = SessionGitRefreshResult{
			SessionID:   req.SessionID,
			Mode:        mode,
			StatusState: "unavailable",
			ErrorCode:   "status_unavailable",
		}
	}
	result.SessionID = req.SessionID
	result.Mode = mode
	resp, responseErr := ws.NewResponse(msg.ID, msg.Action, result)
	if responseErr != nil {
		c.logger.Error("failed to encode session git refresh response", zap.Error(responseErr))
		return
	}
	c.sendMessage(resp)
	for _, snapshot := range result.Snapshots {
		if snapshot == nil || snapshot.Action != ws.ActionSessionGitEvent {
			continue
		}
		payload, marshalErr := json.Marshal(snapshot)
		if marshalErr != nil {
			c.logger.Error("failed to marshal session git snapshot", zap.Error(marshalErr))
			continue
		}
		c.sendBytesAuthorized(payload, c.hub.sessionAuthorizer(req.SessionID))
	}
}

func (c *Client) beginSessionGitRefresh() (context.Context, func(), bool, bool) {
	ctx, cancel := context.WithCancel(c.dispatchContext())
	c.gitRefreshMu.Lock()
	if c.gitRefreshClosed {
		c.gitRefreshMu.Unlock()
		cancel()
		return ctx, func() {}, false, false
	}
	if c.gitRefreshCancels == nil {
		c.gitRefreshCancels = make(map[uint64]context.CancelFunc)
	}
	if len(c.gitRefreshCancels) >= maxConcurrentSessionGitRefreshes {
		c.gitRefreshMu.Unlock()
		cancel()
		return ctx, func() {}, false, true
	}
	c.gitRefreshNextID++
	refreshID := c.gitRefreshNextID
	c.gitRefreshCancels[refreshID] = cancel
	c.gitRefreshMu.Unlock()
	finish := func() {
		c.gitRefreshMu.Lock()
		delete(c.gitRefreshCancels, refreshID)
		c.gitRefreshMu.Unlock()
		cancel()
	}
	return ctx, finish, true, false
}

func (c *Client) cancelSessionGitRefreshes() {
	c.gitRefreshMu.Lock()
	c.gitRefreshClosed = true
	cancels := make([]context.CancelFunc, 0, len(c.gitRefreshCancels))
	for id, cancel := range c.gitRefreshCancels {
		cancels = append(cancels, cancel)
		delete(c.gitRefreshCancels, id)
	}
	c.gitRefreshMu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// handleSessionUnfocus handles session.unfocus — releases the focus mark for
// this client. The session falls back to slow mode (still subscribed) or
// paused (no subscribers), with a debounce to absorb tab churn.
func (c *Client) handleSessionUnfocus(msg *ws.Message) {
	var req SessionSubscribeRequest
	if err := msg.ParsePayload(&req); err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeBadRequest, "Invalid payload: "+err.Error(), nil)
		return
	}
	if req.SessionID == "" {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "session_id is required", nil)
		return
	}
	c.hub.UnfocusSession(c, req.SessionID)

	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{
		"success":    true,
		"session_id": req.SessionID,
	})
	c.sendMessage(resp)
}

// sendMessage sends a message to the client
func (c *Client) sendMessage(msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		c.logger.Error("Failed to marshal message", zap.Error(err))
		return
	}
	c.sendControlAction(data, msg.Action, msg.ID)
}

func (c *Client) sendBytes(data []byte) bool {
	return c.enqueueNotification(newOutboundNotification(data, ""))
}

func (c *Client) sendBytesAuthorized(data []byte, authorize func(context.Context) error) bool {
	return c.enqueueNotification(newOutboundNotification(data, "").withAuthorizer(authorize))
}

// sendNotification queues a pre-marshalled notification with its typed action
// so the client scheduler can classify it once without reparsing the envelope.
func (c *Client) sendNotification(data []byte, action string) bool {
	return c.sendNotificationFrame(newOutboundNotification(data, action))
}

func (c *Client) sendNotificationFrame(frame outboundNotification) bool {
	return c.enqueueNotification(frame)
}

// sendControlBytes queues a response/error separately from notifications.
// Keeping this queue independent is enough to prevent a burst of stream
// frames from dropping the ACK for a user action. It remains bounded so a
// stalled peer cannot grow memory without limit.
func (c *Client) sendControlBytes(data []byte) bool {
	return c.sendControlAction(data, "", "")
}

func (c *Client) sendControlAction(data []byte, action, requestID string) bool {
	frame := outboundNotification{data: data, action: action, lane: deliveryLaneControl}

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		c.recordDelivery(
			deliveryStageEnqueue, frame.lane, action, len(data), 0, 0, "closed", 0,
		)
		return false
	}
	frame.trace = c.beginFrameTraceForRequest(requestID)
	var accepted bool
	if c.controlSend == nil {
		// Keep zero-value/in-package test clients safe while all production
		// clients use the dedicated control queue.
		depth := len(c.send) + 1
		select {
		case c.send <- frame:
			accepted = true
			c.recordFrameEnqueue(frame, depth, "queued")
		default:
			if c.logger != nil {
				c.logger.Warn("Client control send buffer full; closing connection")
			}
			c.closeSendLocked()
			c.recordFrameEnqueue(frame, depth, "rejected")
		}
		c.mu.Unlock()
		return accepted
	}
	depth := len(c.controlSend) + 1
	select {
	case c.controlSend <- frame:
		accepted = true
		c.recordFrameEnqueue(frame, depth, "queued")
	default:
		if c.logger != nil {
			c.logger.Warn("Client control send buffer full; closing connection")
		}
		c.closeSendLocked()
		c.recordFrameEnqueue(frame, depth, "rejected")
	}
	c.mu.Unlock()
	return accepted
}

// sendError sends an error message to the client
func (c *Client) sendError(id, action, code, message string, details map[string]interface{}) {
	msg, err := ws.NewError(id, action, code, message, details)
	if err != nil {
		c.logger.Error("Failed to create error message", zap.Error(err))
		return
	}
	c.sendMessage(msg)
}

func (c *Client) closeSend() {
	c.mu.Lock()
	c.closeSendLocked()
	c.mu.Unlock()
	c.cancelSessionGitRefreshes()
}

func (c *Client) closeSendLocked() {
	if c.closed {
		return
	}
	c.closed = true
	if c.send != nil {
		close(c.send)
	}
	if c.controlSend != nil {
		close(c.controlSend)
	}
	if c.notificationWake != nil {
		// The wake channel is deliberately left open: enqueueNotification checks
		// closed while holding c.mu, so closing it here would create a
		// send-on-closed race with a concurrent producer.
		select {
		case c.notificationWake <- struct{}{}:
		default:
		}
	}
}

// WritePump pumps messages from the hub to the WebSocket connection
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	var managedTimer *time.Timer
	defer func() {
		ticker.Stop()
		if managedTimer != nil {
			managedTimer.Stop()
		}
		if err := c.conn.Close(); err != nil {
			c.logger.Debug("failed to close websocket connection", zap.Error(err))
		}
	}()

	controlCh := c.controlSend
	semanticCh := c.send
	semanticSinceReplaceable := 0
	authValid := func() bool {
		return c.revalidateIdentity()
	}
	deadlineCh := func() (<-chan time.Time, *time.Timer) {
		until := c.identitySnapshot().ManagedUntil
		if until.IsZero() {
			return nil, nil
		}
		delay := time.Until(until)
		if delay < 0 {
			delay = 0
		}
		timer := time.NewTimer(delay)
		return timer.C, timer
	}
	managedCh, managedTimer := deadlineCh()
	stopManaged := func() {
		if managedTimer != nil {
			managedTimer.Stop()
		}
	}

	writeMessage := func(frame outboundNotification) bool {
		if !authValid() {
			c.noteLocalClose(localCloseUnauthorized)
			return false
		}
		if frame.authorize != nil {
			identity := c.identitySnapshot()
			if err := frame.authorize(c.dispatchContextFor(identity)); err != nil {
				c.logger.Debug("dropped unauthorized queued frame",
					zap.String("action", frame.action),
					zap.String("user_id", identity.UserID),
					zap.Error(err))
				return true
			}
		}
		if frame.workspaceScope != nil {
			identity := c.identitySnapshot()
			if err := c.hub.authorizeWorkspaceDelivery(c.dispatchContextFor(identity), *frame.workspaceScope); err != nil {
				c.logger.Debug("dropped unauthorized workspace frame",
					zap.String("action", frame.action),
					zap.String("user_id", identity.UserID),
					zap.Error(err))
				return true
			}
		}
		c.noteFrameDequeue(frame)
		if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
			c.logger.Debug("failed to set write deadline", zap.Error(err))
		}
		started := time.Now()
		err := c.conn.WriteMessage(websocket.TextMessage, frame.data)
		outcome := "ok"
		if err != nil {
			outcome = responseErrorKey
		}
		c.noteFrameWrite(frame, started, outcome)
		if err != nil {
			c.noteLocalClose(localCloseWriteFailed)
			c.logger.Debug("failed to write websocket message", zap.Error(err))
			return false
		}
		return true
	}
	writeClose := func() {
		c.noteLocalClose(localCloseSendClosed)
		if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
			c.logger.Debug("failed to set write deadline", zap.Error(err))
		}
		outcome := "ok"
		if err := c.conn.WriteMessage(websocket.CloseMessage, []byte{}); err != nil {
			outcome = responseErrorKey
			c.logger.Debug("failed to write close message", zap.Error(err))
		}
		c.noteKeepalive(deliveryStageClose, outcome, 0)
	}
	writePing := func() bool {
		if err := c.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
			c.logger.Debug("failed to set write deadline", zap.Error(err))
		}
		started := time.Now()
		if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
			c.noteKeepalive(deliveryStagePing, responseErrorKey, time.Since(started))
			c.noteLocalClose(localClosePingFailed)
			c.logger.Debug("failed to write websocket ping", zap.Error(err))
			return false
		}
		c.noteKeepalive(deliveryStagePing, "ok", time.Since(started))
		return true
	}

	for {
		// Correlated responses/errors always run first. A bounded semantic burst
		// then gives each active session's replaceable queue a turn.
		select {
		case <-ticker.C:
			if !writePing() {
				return
			}
		default:
		}
		if controlCh != nil {
			select {
			case message, ok := <-controlCh:
				if !ok {
					controlCh = nil
					continue
				}
				if !writeMessage(message) {
					return
				}
				continue
			default:
			}
		}

		if semanticSinceReplaceable >= semanticPriorityBurst {
			if frame, ok := c.popNextReplaceable(); ok {
				semanticSinceReplaceable = 0
				if !writeMessage(frame) {
					return
				}
				continue
			}
		}

		if semanticCh != nil {
			select {
			case message, ok := <-semanticCh:
				if !ok {
					semanticCh = nil
					continue
				}
				semanticSinceReplaceable++
				if !writeMessage(message) {
					return
				}
				continue
			default:
			}
		}

		if frame, ok := c.popNextReplaceable(); ok {
			semanticSinceReplaceable = 0
			if !writeMessage(frame) {
				return
			}
			continue
		}

		if controlCh == nil && semanticCh == nil && !c.hasReplaceable() {
			writeClose()
			return
		}

		c.mu.RLock()
		wakeCh := c.notificationWake
		c.mu.RUnlock()
		select {
		case message, ok := <-controlCh:
			if !ok {
				controlCh = nil
				continue
			}
			if !writeMessage(message) {
				return
			}
		case message, ok := <-semanticCh:
			if !ok {
				semanticCh = nil
				continue
			}
			semanticSinceReplaceable++
			if !writeMessage(message) {
				return
			}
		case <-wakeCh:
		case <-managedCh:
			if !authValid() {
				c.noteLocalClose(localCloseUnauthorized)
				return
			}
			if c.hub != nil {
				c.hub.pruneUnauthorizedSubscriptions(c)
			}
			stopManaged()
			managedCh, managedTimer = deadlineCh()
		case <-ticker.C:
			if !writePing() {
				return
			}
		}
	}
}
