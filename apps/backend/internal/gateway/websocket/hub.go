// Package websocket provides a unified WebSocket gateway for all API operations.
package websocket

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/system/metrics"
	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// SessionDataProvider is a function that retrieves initial data for a session subscription (e.g., git status)
type SessionDataProvider func(ctx context.Context, sessionID string) ([]*ws.Message, error)

// SessionGitDataProvider retrieves only the current git-status snapshot needed
// by a detail surface. It is separate from SessionDataProvider so a refresh
// does not replay unrelated session state, models, commands, or control data.
type SessionGitDataProvider func(ctx context.Context, sessionID string) ([]*ws.Message, error)

// SessionGitRefreshProvider returns the accepted status projection for a
// correlated foreground refresh. Snapshots contain the same notification
// messages broadcast to subscribed consumers.
type SessionGitRefreshProvider func(ctx context.Context, sessionID, mode string) (SessionGitRefreshResult, error)

type SessionGitRefreshResult struct {
	Success           bool          `json:"success"`
	SessionID         string        `json:"session_id"`
	TaskEnvironmentID string        `json:"task_environment_id,omitempty"`
	Mode              string        `json:"mode"`
	StatusState       string        `json:"status_state"`
	ErrorCode         string        `json:"error_code,omitempty"`
	Snapshots         []*ws.Message `json:"snapshots"`
}

// Hub manages all WebSocket client connections
type Hub struct {
	// All registered clients
	clients map[*Client]bool

	// Clients subscribed to specific tasks (for ACP notifications)
	taskSubscribers map[string]map[*Client]bool
	// Clients subscribed to specific sessions
	sessionSubscribers map[string]map[*Client]bool
	// Clients subscribed to specific users (for user settings notifications)
	userSubscribers map[string]map[*Client]bool
	// Clients subscribed to specific office run ids (for run.event.appended).
	runSubscribers map[string]map[*Client]bool
	// Clients subscribed to backend/resource metrics.
	systemMetricsSubscribers map[*Client]bool

	// done closes after Run has stopped so late connection teardown cannot
	// block trying to unregister from an unserviced hub channel.
	done chan struct{}

	// Channels for client management
	register   chan *Client
	unregister chan *Client

	// Channel for broadcasting notifications
	broadcast chan *ws.Message

	// Message dispatcher
	dispatcher *ws.Dispatcher

	// Optional provider for session data on subscription (e.g., git status)
	sessionDataProvider       SessionDataProvider
	sessionGitDataProvider    SessionGitDataProvider
	sessionGitRefreshProvider SessionGitRefreshProvider
	userSubscriptionListeners []func(userID string)
	pluginConversationService *plugins.Service
	conversationSourceReader  ConversationSourceReader
	conversationEpoch         string
	// sessionLaunchWarnings keeps the latest launch warning long enough for a
	// client that subscribes after the event was published to receive it.
	sessionLaunchWarnings map[string][]byte

	// clientDisconnectListener releases connection-bound resources after a
	// client is removed from the hub. It runs asynchronously so durable cleanup
	// cannot block the hub event loop.
	clientDisconnectListener func(connectionID string)

	// sessionMode tracks per-session focus state and fires listeners when
	// effective mode (paused/slow/fast) transitions. See hub_session_mode.go.
	sessionMode            *sessionModeTracker
	metricsInterestTracker SystemMetricsInterestTracker
	resourceTracker        ResourceInterestTracker
	resourceLister         metrics.ResourceSessionLister

	// dispatchCtx is the hub's lifetime context, set by Run. Dispatched
	// message handlers use it instead of the per-connection context so that
	// a client disconnecting mid-flight does not SIGKILL exec subprocesses
	// (gh, git, agentctl HTTP calls) or otherwise abort side-effecting work
	// like session.launch. It still cancels on server shutdown.
	dispatchCtx context.Context

	// authPolicy carries the per-user scoping hooks (opt-in auth). Zero
	// value = unscoped, today's behavior. See access.go.
	authPolicy AuthPolicy

	mu     sync.RWMutex
	logger *logger.Logger
}

// NewHub creates a new WebSocket hub
func NewHub(dispatcher *ws.Dispatcher, log *logger.Logger) *Hub {
	return &Hub{
		clients:                  make(map[*Client]bool),
		taskSubscribers:          make(map[string]map[*Client]bool),
		sessionSubscribers:       make(map[string]map[*Client]bool),
		userSubscribers:          make(map[string]map[*Client]bool),
		runSubscribers:           make(map[string]map[*Client]bool),
		systemMetricsSubscribers: make(map[*Client]bool),
		done:                     make(chan struct{}),
		register:                 make(chan *Client),
		unregister:               make(chan *Client),
		broadcast:                make(chan *ws.Message, 256),
		dispatcher:               dispatcher,
		sessionMode:              newSessionModeTracker(),
		sessionLaunchWarnings:    make(map[string][]byte),
		logger:                   log.WithFields(zap.String("component", "ws_hub")),
		conversationEpoch:        uuid.NewString(),
	}
}

func (h *Hub) SetPluginConversationService(service *plugins.Service) {
	h.mu.Lock()
	h.pluginConversationService = service
	h.mu.Unlock()
}

// SetConversationSourceReader wires the authorized task source used to
// establish the initial revision for Host-only conversation subscriptions.
func (h *Hub) SetConversationSourceReader(reader ConversationSourceReader) {
	h.mu.Lock()
	h.conversationSourceReader = reader
	h.mu.Unlock()
}

type ConversationSourceReader interface {
	GetTaskSession(context.Context, string) (*models.TaskSession, error)
	ReadConversationRevision(context.Context, string) (models.ConversationRevision, error)
}

type SystemMetricsInterestTracker interface {
	MetricsSubscribe(clientID string)
	MetricsUnsubscribe(clientID string)
}

// Run starts the hub's main processing loop
func (h *Hub) Run(ctx context.Context) {
	h.logger.Info("WebSocket hub started")
	defer func() {
		close(h.done)
		h.logger.Info("WebSocket hub stopped")
	}()

	h.mu.Lock()
	h.dispatchCtx = ctx
	h.mu.Unlock()
	checksDone := make(chan struct{})
	go func() { defer close(checksDone); h.runConversationChecks(ctx) }()
	defer func() { <-checksDone }()

	for {
		select {
		case <-ctx.Done():
			h.closeAllClients()
			return

		case client := <-h.register:
			h.mu.Lock()
			h.clients[client] = true
			h.mu.Unlock()
			h.logger.Debug("Client registered", zap.String("client_id", client.ID))

		case client := <-h.unregister:
			h.removeClient(client)

		case msg := <-h.broadcast:
			h.broadcastMessage(msg)
		}
	}
}

// closeAllClients closes all client connections.
// Cancels any pending debounced session-mode transitions so timers don't fire
// after shutdown and call into listeners with stale state.
func (h *Hub) closeAllClients() {
	h.mu.Lock()
	metricClientIDs := make([]string, 0, len(h.systemMetricsSubscribers))
	disconnectedIDs := make([]string, 0, len(h.clients))
	for client := range h.clients {
		disconnectedIDs = append(disconnectedIDs, client.ID)
		if client.systemMetricsSubscribed {
			metricClientIDs = append(metricClientIDs, client.ID)
			client.systemMetricsSubscribed = false
		}
		client.closeSend()
		delete(h.clients, client)
	}
	tracker := h.metricsInterestTracker
	resources := h.resourceTracker
	listener := h.clientDisconnectListener
	h.taskSubscribers = make(map[string]map[*Client]bool)
	h.sessionSubscribers = make(map[string]map[*Client]bool)
	h.sessionLaunchWarnings = make(map[string][]byte)
	h.runSubscribers = make(map[string]map[*Client]bool)
	h.systemMetricsSubscribers = make(map[*Client]bool)
	h.sessionMode.focusByClient = make(map[string]map[*Client]bool)
	h.mu.Unlock()

	if resources != nil {
		for _, clientID := range disconnectedIDs {
			resources.Release(clientID)
		}
	}

	for _, clientID := range metricClientIDs {
		if tracker != nil {
			tracker.MetricsUnsubscribe(clientID)
		}
	}

	if listener != nil {
		for _, clientID := range disconnectedIDs {
			go listener(clientID)
		}
	}

	h.stopAllPendingTransitions()
}

// removeClient removes a client from the hub
func (h *Hub) removeClient(client *Client) {
	h.mu.Lock()

	if _, ok := h.clients[client]; !ok {
		h.mu.Unlock()
		h.logger.Debug("Client unregistered", zap.String("client_id", client.ID))
		return
	}

	delete(h.clients, client)
	client.closeSend()

	// Remove from all task subscriptions
	for taskID := range client.subscriptions {
		removeClientFromSubscriberMap(h.taskSubscribers, taskID, client)
	}
	// Capture session IDs that need mode recomputation after we drop the lock.
	// Disconnect can change mode either way: removing the last subscriber drops
	// to paused, removing the last focuser drops fast → slow.
	affectedSessions := make([]string, 0, len(client.sessionSubscriptions)+len(client.sessionFocus))
	for sessionID := range client.sessionSubscriptions {
		removeClientFromSubscriberMap(h.sessionSubscribers, sessionID, client)
		affectedSessions = append(affectedSessions, sessionID)
	}
	for sessionID := range client.sessionFocus {
		removeClientFromSubscriberMap(h.sessionMode.focusByClient, sessionID, client)
		affectedSessions = append(affectedSessions, sessionID)
	}
	for userID := range client.userSubscriptions {
		removeClientFromSubscriberMap(h.userSubscribers, userID, client)
	}
	for runID := range client.runSubscriptions {
		removeClientFromSubscriberMap(h.runSubscribers, runID, client)
	}
	var metricClientID string
	var tracker SystemMetricsInterestTracker
	if client.systemMetricsSubscribed {
		delete(h.systemMetricsSubscribers, client)
		client.systemMetricsSubscribed = false
		metricClientID = client.ID
		tracker = h.metricsInterestTracker
	}
	listener := h.clientDisconnectListener
	resources := h.resourceTracker
	client.resourceSessions = nil
	h.mu.Unlock()

	if resources != nil {
		// A demand request still in flight must not take a lease after this.
		client.resourceMu.Lock()
		resources.Release(client.ID)
		client.resourceMu.Unlock()
	}
	if tracker != nil && metricClientID != "" {
		tracker.MetricsUnsubscribe(metricClientID)
	}

	if listener != nil {
		go listener(client.ID)
	}

	for _, sessionID := range dedupStrings(affectedSessions) {
		h.recomputeSessionMode(sessionID)
	}

	h.logger.Debug("Client unregistered", zap.String("client_id", client.ID))
}

// SetClientDisconnectListener registers a callback for connection teardown.
// The callback runs once for each client that was present in the hub.
func (h *Hub) SetClientDisconnectListener(listener func(connectionID string)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clientDisconnectListener = listener
}

func (h *Hub) SetSystemMetricsInterestTracker(tracker SystemMetricsInterestTracker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.metricsInterestTracker = tracker
}

// dedupStrings returns the input with duplicates removed, preserving order.
// Used to call recomputeSessionMode at most once per affected session when a
// client is both subscribed and focused.
func dedupStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// removeClientFromSubscriberMap removes a client from a subscriber map entry,
// deleting the entry entirely when no subscribers remain.
func removeClientFromSubscriberMap(subscribers map[string]map[*Client]bool, key string, client *Client) {
	clients, ok := subscribers[key]
	if !ok {
		return
	}
	delete(clients, client)
	if len(clients) == 0 {
		delete(subscribers, key)
	}
}

// broadcastMessage sends a message to relevant clients
func (h *Hub) broadcastMessage(msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal broadcast message", zap.Error(err))
		return
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	frame := newOutboundNotification(data, msg.Action)

	// For now, broadcast to all clients
	// TODO: Add topic-based routing for task-specific notifications
	for client := range h.clients {
		client.sendNotificationFrame(frame)
	}
}

// Register adds a client to the hub
func (h *Hub) Register(client *Client) {
	select {
	case h.register <- client:
	case <-h.done:
		client.closeSend()
	}
}

// Unregister removes a client from the hub
func (h *Hub) Unregister(client *Client) {
	select {
	case h.unregister <- client:
	case <-h.done:
		client.closeSend()
	}
}

// Broadcast sends a notification to all connected clients
func (h *Hub) Broadcast(msg *ws.Message) {
	h.broadcast <- msg
}

// setAuthPolicy installs the scoping hooks (see Gateway.SetAuthPolicy).
func (h *Hub) setAuthPolicy(policy AuthPolicy) {
	h.authPolicy = policy
}

// BroadcastToWorkspace routes a notification to the clients allowed to see a
// workspace: its owner's connections, synthetic (auth-disabled) connections,
// and everyone when the workspace is unowned or the resolver is unavailable.
// The graceful fallbacks make this a strict narrowing of Broadcast — an
// event never disappears entirely because ownership could not be resolved;
// it only stops crossing user boundaries once ownership is known.
func (h *Hub) BroadcastToWorkspace(workspaceID string, msg *ws.Message) {
	// Prefer the reach set: with team access a workspace is readable by its
	// members and, when it is org-visible, by the whole organization. Routing
	// to the owner alone would deliver a shared board's updates to nobody but
	// the person who happened to create it.
	if readers := h.authPolicy.WorkspaceReaders; readers != nil && workspaceID != "" {
		recipients, err := readers(h.DispatchContext(), workspaceID)
		if err == nil {
			h.broadcastToUsers(recipients, msg, workspaceDeliveryScope{workspaceID: workspaceID})
			return
		}
	}
	resolver := h.authPolicy.WorkspaceOwner
	if resolver == nil || workspaceID == "" {
		h.Broadcast(msg)
		return
	}
	owner, err := resolver(h.DispatchContext(), workspaceID)
	if err != nil || owner == "" {
		h.Broadcast(msg)
		return
	}
	h.broadcastToOwner(owner, workspaceID, msg)
}

// BroadcastToWorkspaceExcludingWorkspaceReaders delivers a source-only
// notification to readers that cannot read the destination workspace.
func (h *Hub) BroadcastToWorkspaceExcludingWorkspaceReaders(sourceWorkspaceID, destinationWorkspaceID string, msg *ws.Message) {
	readers := h.authPolicy.WorkspaceReaders
	if readers == nil || sourceWorkspaceID == "" || destinationWorkspaceID == "" {
		return
	}
	sourceReaders, err := readers(h.DispatchContext(), sourceWorkspaceID)
	if err != nil {
		return
	}
	destinationReaders, err := readers(h.DispatchContext(), destinationWorkspaceID)
	if err != nil {
		return
	}
	destination := make(map[string]struct{}, len(destinationReaders))
	for _, userID := range destinationReaders {
		destination[userID] = struct{}{}
	}
	sourceOnly := make([]string, 0, len(sourceReaders))
	for _, userID := range sourceReaders {
		if _, ok := destination[userID]; !ok {
			sourceOnly = append(sourceOnly, userID)
		}
	}
	h.broadcastToUsers(sourceOnly, msg, workspaceDeliveryScope{
		workspaceID:         sourceWorkspaceID,
		excludedWorkspaceID: destinationWorkspaceID,
	})
}

// broadcastToUsers delivers to exactly the given user IDs. An empty set
// delivers to nobody: "no one may read this workspace" is a real answer, and
// falling back to a global broadcast would invert it. The frame carries the
// workspace scope so the actual send rechecks current workspace rights.
func (h *Hub) broadcastToUsers(userIDs []string, msg *ws.Message, scope workspaceDeliveryScope) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal workspace broadcast", zap.Error(err))
		return
	}
	allowed := make(map[string]struct{}, len(userIDs))
	for _, id := range userIDs {
		allowed[id] = struct{}{}
	}
	h.mu.RLock()
	recipients := make([]*Client, 0, len(h.clients))
	for client := range h.clients {
		if clientMayReceiveAny(client, allowed) {
			recipients = append(recipients, client)
		}
	}
	h.mu.RUnlock()
	h.sendFrameToClients(newOutboundNotification(data, msg.Action).withWorkspaceScope(scope), recipients)
}

// BroadcastToWorkspaceOrDrop is the fail-closed sibling of
// BroadcastToWorkspace: when per-user auth is enforced it DROPS the message
// unless the workspace is non-empty and its readers or owner resolve — it never
// falls back to a global broadcast. Every notification using this path is
// workspace-scoped, so a payload whose workspace could not be resolved must
// never cross user boundaries. With auth disabled (single
// user) it degrades to a plain global broadcast, preserving today's
// behavior.
func (h *Hub) BroadcastToWorkspaceOrDrop(workspaceID string, msg *ws.Message) {
	if !h.workspaceScopeEnforced() {
		h.BroadcastToWorkspace(workspaceID, msg)
		return
	}
	if workspaceID == "" {
		return // fail closed: no unattributed workspace fan-out under auth
	}
	if readers := h.authPolicy.WorkspaceReaders; readers != nil {
		recipients, err := readers(h.DispatchContext(), workspaceID)
		if err == nil {
			h.broadcastToUsers(recipients, msg, workspaceDeliveryScope{workspaceID: workspaceID})
		}
		return
	}
	resolver := h.authPolicy.WorkspaceOwner
	if resolver == nil {
		return // fail closed: cannot scope without an owner resolver
	}
	owner, err := resolver(h.DispatchContext(), workspaceID)
	if err != nil || owner == "" {
		return // fail closed: unresolvable workspace must not go global
	}
	h.broadcastToOwner(owner, workspaceID, msg)
}

// broadcastToOwner fans a message out to the clients allowed to see the
// workspace owner. Shared by the workspace-scoped broadcast paths.
func (h *Hub) broadcastToOwner(owner, workspaceID string, msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal workspace broadcast", zap.Error(err))
		return
	}
	h.mu.RLock()
	recipients := make([]*Client, 0, len(h.clients))
	for client := range h.clients {
		if clientMayReceive(client, owner) {
			recipients = append(recipients, client)
		}
	}
	h.mu.RUnlock()
	h.sendFrameToClients(newOutboundNotification(data, msg.Action).withWorkspaceScope(
		workspaceDeliveryScope{workspaceID: workspaceID, ownerOnly: true}), recipients)
}

// workspaceScopeEnforced reports whether per-user auth is currently on.
func (h *Hub) workspaceScopeEnforced() bool {
	enforced := h.authPolicy.Enforced
	return enforced != nil && enforced()
}

// getSubscribersLocked reads subscribers for an ID from a subscriber map under the read lock.
func (h *Hub) getSubscribersLocked(m map[string]map[*Client]bool, id string) []*Client {
	h.mu.RLock()
	subscriberMap := m[id]
	clients := make([]*Client, 0, len(subscriberMap))
	for client := range subscriberMap {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	return clients
}

// sendToClients delivers a pre-marshalled message to a list of clients.
func (h *Hub) sendToClients(data []byte, clients []*Client, action string) int {
	return h.sendToClientsAuthorized(data, clients, action, nil)
}

func (h *Hub) sendToClientsAuthorized(
	data []byte, clients []*Client, action string, authorize func(context.Context) error,
) int {
	return h.sendFrameToClients(newOutboundNotification(data, action).withAuthorizer(authorize), clients)
}

func (h *Hub) sendFrameToClients(frame outboundNotification, clients []*Client) int {
	queued := 0
	for _, client := range clients {
		if client.sendNotificationFrame(frame) {
			queued++
			h.logger.Debug("Sent message to client",
				zap.String("client_id", client.ID),
				zap.String("action", frame.action))
		} else {
			// The scheduler owns drop and close warnings; this path also covers
			// closed clients that have not been unregistered yet.
			h.logger.Debug("Notification not queued for client",
				zap.String("client_id", client.ID),
				zap.String("action", frame.action))
		}
	}
	return queued
}

// BroadcastToTask sends a notification to clients subscribed to a specific task
func (h *Hub) BroadcastToTask(taskID string, msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal message", zap.Error(err))
		return
	}
	clients := h.authorizedTaskRecipients(taskID)
	h.logger.Debug("BroadcastToTask",
		zap.String("task_id", taskID),
		zap.String("action", msg.Action),
		zap.Int("subscriber_count", len(clients)))
	h.sendToClientsAuthorized(data, clients, msg.Action, h.taskAuthorizer(taskID))
}

// getSessionRecipientsLocked returns the deduped set of clients that should
// receive a session-scoped broadcast: those subscribed to the session OR
// focused on it.
//
// Focus is the stable "actively viewing this session" signal — it's held for
// the whole time the task page is open. The ref-counted session.subscribe, by
// contrast, churns to 0 during task-switch/resume (the sidebar hands the
// active session off to the task-page hooks, and the resume state transitions
// re-run the subscription effects). If a client is focused but its subscribe
// ref-count was transiently dropped, it must still receive session events
// (e.g. the session.message.updated that marks an agent_boot script_execution
// completed) — otherwise the UI is stuck until a manual refetch.
func (h *Hub) getSessionRecipientsLocked(sessionID string) []*Client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	subs := h.sessionSubscribers[sessionID]
	focus := h.sessionMode.focusByClient[sessionID]
	clients := make([]*Client, 0, len(subs)+len(focus))
	seen := make(map[*Client]struct{}, len(subs)+len(focus))
	for client := range subs {
		seen[client] = struct{}{}
		clients = append(clients, client)
	}
	for client := range focus {
		if _, ok := seen[client]; ok {
			continue
		}
		clients = append(clients, client)
	}
	return clients
}

// BroadcastToSession sends a notification to clients subscribed to OR focused on
// a specific session. See getSessionRecipientsLocked for why focus is included.
func (h *Hub) BroadcastToSession(sessionID string, msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal message", zap.Error(err))
		return
	}
	clients := h.authorizedSessionRecipients(sessionID)
	h.logger.Debug("BroadcastToSession",
		zap.String("session_id", sessionID),
		zap.String("action", msg.Action),
		zap.Int("recipient_count", len(clients)))
	h.sendToClientsAuthorized(data, clients, msg.Action, h.sessionAuthorizer(sessionID))
}

func (h *Hub) authorizedTaskRecipients(taskID string) []*Client {
	clients := h.getSubscribersLocked(h.taskSubscribers, taskID)
	allowed, denied := h.partitionAuthorized(clients, taskID, h.authPolicy.Subscriptions.Task)
	if len(denied) == 0 {
		return allowed
	}
	h.mu.Lock()
	for _, client := range denied {
		removeClientFromSubscriberMap(h.taskSubscribers, taskID, client)
		delete(client.subscriptions, taskID)
	}
	h.mu.Unlock()
	return allowed
}

func (h *Hub) authorizedSessionRecipients(sessionID string) []*Client {
	clients := h.getSessionRecipientsLocked(sessionID)
	allowed, denied := h.partitionAuthorized(clients, sessionID, h.authPolicy.Subscriptions.Session)
	if len(denied) == 0 {
		return allowed
	}
	h.mu.Lock()
	for _, client := range denied {
		removeClientFromSubscriberMap(h.sessionSubscribers, sessionID, client)
		removeClientFromSubscriberMap(h.sessionMode.focusByClient, sessionID, client)
		delete(client.sessionSubscriptions, sessionID)
		delete(client.sessionFocus, sessionID)
	}
	h.mu.Unlock()
	h.recomputeSessionMode(sessionID)
	return allowed
}

func (h *Hub) authorizedRunRecipients(runID string) []*Client {
	clients := h.getSubscribersLocked(h.runSubscribers, runID)
	allowed, denied := h.partitionAuthorized(clients, runID, h.authPolicy.Subscriptions.Run)
	if len(denied) == 0 {
		return allowed
	}
	h.mu.Lock()
	for _, client := range denied {
		removeClientFromSubscriberMap(h.runSubscribers, runID, client)
		delete(client.runSubscriptions, runID)
	}
	h.mu.Unlock()
	return allowed
}

func (h *Hub) partitionAuthorized(
	clients []*Client,
	topicID string,
	authorize func(context.Context, string) error,
) (allowed, denied []*Client) {
	if authorize == nil {
		return clients, nil
	}
	allowed = make([]*Client, 0, len(clients))
	for _, client := range clients {
		if err := authorize(client.dispatchContext(), topicID); err != nil {
			denied = append(denied, client)
			continue
		}
		allowed = append(allowed, client)
	}
	return allowed, denied
}

// RevalidateUser rechecks every live connection owned by userID after an
// authority change or delayed revocation notification. Connections whose
// refreshed authority remains current stay open; lost topic subscriptions are
// removed so queued and future frames cannot outlive managed authority.
func (h *Hub) RevalidateUser(userID string) {
	if userID == "" || h.authPolicy.Revalidate == nil {
		return
	}
	h.mu.RLock()
	clients := make([]*Client, 0)
	for client := range h.clients {
		if client.identitySnapshot().UserID == userID {
			clients = append(clients, client)
		}
	}
	h.mu.RUnlock()
	for _, client := range clients {
		if !client.revalidateIdentity() {
			client.closeSend()
			continue
		}
		h.pruneUnauthorizedSubscriptions(client)
	}
}

func (h *Hub) pruneUnauthorizedSubscriptions(client *Client) {
	if client == nil {
		return
	}
	identity := client.identitySnapshot()
	ctx := client.dispatchContextFor(identity)
	h.mu.RLock()
	tasks := mapKeys(client.subscriptions)
	sessions := mapKeys(client.sessionSubscriptions)
	for sessionID := range client.sessionFocus {
		if !client.sessionSubscriptions[sessionID] {
			sessions = append(sessions, sessionID)
		}
	}
	runs := mapKeys(client.runSubscriptions)
	resourceSessions := append([]string(nil), client.resourceSessions...)
	h.mu.RUnlock()

	if len(deniedSubscriptionKeys(ctx, resourceSessions, h.authPolicy.Subscriptions.Session)) > 0 {
		h.releaseResources(client)
	}

	deniedTasks := deniedSubscriptionKeys(ctx, tasks, h.authPolicy.Subscriptions.Task)
	deniedSessions := deniedSubscriptionKeys(ctx, sessions, h.authPolicy.Subscriptions.Session)
	deniedRuns := deniedSubscriptionKeys(ctx, runs, h.authPolicy.Subscriptions.Run)
	if len(deniedTasks)+len(deniedSessions)+len(deniedRuns) == 0 {
		return
	}
	h.mu.Lock()
	h.removeDeniedSubscriptionsLocked(client, deniedTasks, deniedSessions, deniedRuns)
	h.mu.Unlock()
	for _, sessionID := range deniedSessions {
		h.recomputeSessionMode(sessionID)
	}
}

func deniedSubscriptionKeys(
	ctx context.Context, keys []string, check func(context.Context, string) error,
) []string {
	if check == nil {
		return nil
	}
	var denied []string
	for _, key := range keys {
		if check(ctx, key) != nil {
			denied = append(denied, key)
		}
	}
	return denied
}

func (h *Hub) removeDeniedSubscriptionsLocked(
	client *Client, deniedTasks, deniedSessions, deniedRuns []string,
) {
	for _, taskID := range deniedTasks {
		if client.subscriptions[taskID] {
			removeClientFromSubscriberMap(h.taskSubscribers, taskID, client)
			delete(client.subscriptions, taskID)
		}
	}
	for _, sessionID := range deniedSessions {
		if client.sessionSubscriptions[sessionID] || client.sessionFocus[sessionID] {
			removeClientFromSubscriberMap(h.sessionSubscribers, sessionID, client)
			removeClientFromSubscriberMap(h.sessionMode.focusByClient, sessionID, client)
			delete(client.sessionSubscriptions, sessionID)
			delete(client.sessionFocus, sessionID)
		}
	}
	for _, runID := range deniedRuns {
		if client.runSubscriptions[runID] {
			removeClientFromSubscriberMap(h.runSubscribers, runID, client)
			delete(client.runSubscriptions, runID)
		}
	}
}

func mapKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}

// BroadcastToUser sends a notification to clients subscribed to a specific user
func (h *Hub) BroadcastToUser(userID string, msg *ws.Message) bool {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal message", zap.Error(err))
		return false
	}
	clients := h.getSubscribersLocked(h.userSubscribers, userID)
	h.logger.Debug("BroadcastToUser",
		zap.String("user_id", userID),
		zap.String("action", msg.Action),
		zap.Int("subscriber_count", len(clients)))
	return h.sendToClientsAuthorized(data, clients, msg.Action, h.identityAuthorizer(userID)) > 0
}

// SendToIdentity sends a notification to every connected client belonging to
// the authenticated identity, without requiring a topic subscription.
func (h *Hub) SendToIdentity(userID string, msg *ws.Message) int {
	if userID == "" {
		return 0
	}
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal identity message", zap.Error(err))
		return 0
	}
	h.mu.RLock()
	clients := make([]*Client, 0)
	for client := range h.clients {
		if client.identitySnapshot().UserID == userID {
			clients = append(clients, client)
		}
	}
	h.mu.RUnlock()
	h.logger.Debug("SendToIdentity",
		zap.String("user_id", userID),
		zap.String("action", msg.Action),
		zap.Int("recipient_count", len(clients)))
	return h.sendToClientsAuthorized(data, clients, msg.Action, h.identityAuthorizer(userID))
}

// SubscribeToTask subscribes a client to task notifications
func (h *Hub) SubscribeToTask(client *Client, taskID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.taskSubscribers[taskID]; !ok {
		h.taskSubscribers[taskID] = make(map[*Client]bool)
	}
	h.taskSubscribers[taskID][client] = true
	client.subscriptions[taskID] = true

	h.logger.Debug("Client subscribed to task",
		zap.String("client_id", client.ID),
		zap.String("task_id", taskID))
}

// SubscribeToSession subscribes a client to session notifications and reports
// whether this call created new membership. Callers use the transition to
// decide whether an initial detail snapshot is needed.
func (h *Hub) SubscribeToSession(client *Client, sessionID string) bool {
	h.mu.Lock()
	wasSubscribed := client.sessionSubscriptions[sessionID]
	if _, ok := h.sessionSubscribers[sessionID]; !ok {
		h.sessionSubscribers[sessionID] = make(map[*Client]bool)
	}
	h.sessionSubscribers[sessionID][client] = true
	client.sessionSubscriptions[sessionID] = true
	h.mu.Unlock()

	h.logger.Debug("Client subscribed to session",
		zap.String("client_id", client.ID),
		zap.String("session_id", sessionID))

	h.recomputeSessionMode(sessionID)
	if !wasSubscribed {
		h.replaySessionLaunchWarning(client, sessionID)
	}
	return !wasSubscribed
}

// UnsubscribeFromSession unsubscribes a client from session notifications
func (h *Hub) UnsubscribeFromSession(client *Client, sessionID string) {
	h.mu.Lock()
	delete(client.sessionSubscriptions, sessionID)
	if clients, ok := h.sessionSubscribers[sessionID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.sessionSubscribers, sessionID)
		}
	}
	h.mu.Unlock()

	h.recomputeSessionMode(sessionID)
}

// SubscribeToUser subscribes a client to user notifications
func (h *Hub) SubscribeToUser(client *Client, userID string) {
	h.mu.Lock()
	if _, ok := h.userSubscribers[userID]; !ok {
		h.userSubscribers[userID] = make(map[*Client]bool)
	}
	h.userSubscribers[userID][client] = true
	client.userSubscriptions[userID] = true
	listeners := append([]func(string){}, h.userSubscriptionListeners...)
	h.mu.Unlock()

	h.logger.Debug("Client subscribed to user",
		zap.String("client_id", client.ID),
		zap.String("user_id", userID))
	for _, listener := range listeners {
		listener(userID)
	}
}

// AddUserSubscriptionListener registers a callback invoked after a user has
// been registered as a subscriber. Callbacks run without the hub lock held so
// they can safely send messages through the hub.
func (h *Hub) AddUserSubscriptionListener(listener func(userID string)) {
	if listener == nil {
		return
	}
	h.mu.Lock()
	h.userSubscriptionListeners = append(h.userSubscriptionListeners, listener)
	h.mu.Unlock()
}

// UnsubscribeFromUser unsubscribes a client from user notifications
func (h *Hub) UnsubscribeFromUser(client *Client, userID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(client.userSubscriptions, userID)
	if clients, ok := h.userSubscribers[userID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.userSubscribers, userID)
		}
	}
}

// BroadcastToRun sends a notification to clients subscribed to a specific office run id.
func (h *Hub) BroadcastToRun(runID string, msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal message", zap.Error(err))
		return
	}
	clients := h.authorizedRunRecipients(runID)
	h.logger.Debug("BroadcastToRun",
		zap.String("run_id", runID),
		zap.String("action", msg.Action),
		zap.Int("subscriber_count", len(clients)))
	h.sendToClientsAuthorized(data, clients, msg.Action, h.runAuthorizer(runID))
}

func (h *Hub) BroadcastToSystemMetrics(msg *ws.Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal message", zap.Error(err))
		return
	}
	h.mu.RLock()
	clients := make([]*Client, 0, len(h.systemMetricsSubscribers))
	for client := range h.systemMetricsSubscribers {
		clients = append(clients, client)
	}
	h.mu.RUnlock()
	h.sendToClients(data, clients, msg.Action)
}

// SubscribeToRun subscribes a client to office run-event notifications.
func (h *Hub) SubscribeToRun(client *Client, runID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.runSubscribers[runID]; !ok {
		h.runSubscribers[runID] = make(map[*Client]bool)
	}
	h.runSubscribers[runID][client] = true
	client.runSubscriptions[runID] = true

	h.logger.Debug("Client subscribed to run",
		zap.String("client_id", client.ID),
		zap.String("run_id", runID))
}

// UnsubscribeFromRun unsubscribes a client from office run-event notifications.
func (h *Hub) UnsubscribeFromRun(client *Client, runID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(client.runSubscriptions, runID)
	if clients, ok := h.runSubscribers[runID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.runSubscribers, runID)
		}
	}
}

func (h *Hub) SubscribeToSystemMetrics(client *Client) bool {
	h.mu.Lock()
	if _, ok := h.clients[client]; !ok {
		h.mu.Unlock()
		return false
	}
	if client.systemMetricsSubscribed {
		h.mu.Unlock()
		return false
	}
	h.systemMetricsSubscribers[client] = true
	client.systemMetricsSubscribed = true
	tracker := h.metricsInterestTracker
	h.mu.Unlock()

	if tracker != nil {
		tracker.MetricsSubscribe(client.ID)
	}
	return true
}

func (h *Hub) UnsubscribeFromSystemMetrics(client *Client) {
	h.mu.Lock()
	if !client.systemMetricsSubscribed {
		h.mu.Unlock()
		return
	}
	delete(h.systemMetricsSubscribers, client)
	client.systemMetricsSubscribed = false
	tracker := h.metricsInterestTracker
	h.mu.Unlock()

	if tracker != nil {
		tracker.MetricsUnsubscribe(client.ID)
	}
}

// UnsubscribeFromTask unsubscribes a client from task notifications
func (h *Hub) UnsubscribeFromTask(client *Client, taskID string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(client.subscriptions, taskID)
	if clients, ok := h.taskSubscribers[taskID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.taskSubscribers, taskID)
		}
	}
}

// GetClientCount returns the number of connected clients
func (h *Hub) GetClientCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// GetDispatcher returns the message dispatcher
func (h *Hub) GetDispatcher() *ws.Dispatcher {
	return h.dispatcher
}

// DispatchContext returns a context whose lifetime is tied to the hub (and
// therefore the server) rather than any single client connection. Dispatched
// handlers should use this so that a client disconnecting mid-flight does not
// cancel in-progress writes, exec subprocesses, or downstream HTTP calls.
// Falls back to context.Background when Run has not been called (test setups).
func (h *Hub) DispatchContext() context.Context {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.dispatchCtx == nil {
		return context.Background()
	}
	return h.dispatchCtx
}

// SetSessionDataProvider sets the provider for session data on subscription
func (h *Hub) SetSessionDataProvider(provider SessionDataProvider) {
	h.sessionDataProvider = provider
}

// SetSessionGitDataProvider sets the narrow provider used by explicit git
// refresh requests. Subscription hydration continues to use the full provider.
func (h *Hub) SetSessionGitDataProvider(provider SessionGitDataProvider) {
	h.sessionGitDataProvider = provider
}

// SetSessionGitRefreshProvider installs the mode-aware foreground status
// provider used by session.git.refresh.
func (h *Hub) SetSessionGitRefreshProvider(provider SessionGitRefreshProvider) {
	h.sessionGitRefreshProvider = provider
}

// GetSessionData retrieves session data (e.g., git status) if a provider is set
func (h *Hub) GetSessionData(ctx context.Context, sessionID string) ([]*ws.Message, error) {
	if h.sessionDataProvider == nil {
		return nil, nil
	}
	return h.sessionDataProvider(ctx, sessionID)
}

// GetSessionGitData retrieves only git data for an explicit detail refresh.
// Fall back to the full provider for compatibility with lightweight/test
// configurations that have not installed the dedicated provider yet.
func (h *Hub) GetSessionGitData(ctx context.Context, sessionID string) ([]*ws.Message, error) {
	if h.sessionGitDataProvider != nil {
		return h.sessionGitDataProvider(ctx, sessionID)
	}
	return h.GetSessionData(ctx, sessionID)
}

// GetSessionGitRefreshData retrieves one correlated foreground result. Older
// providers remain usable by wrapping their git notifications in a response.
func (h *Hub) GetSessionGitRefreshData(ctx context.Context, sessionID, mode string) (SessionGitRefreshResult, error) {
	if h.sessionGitRefreshProvider != nil {
		return h.sessionGitRefreshProvider(ctx, sessionID, mode)
	}
	data, err := h.GetSessionGitData(ctx, sessionID)
	if err != nil {
		return SessionGitRefreshResult{}, err
	}
	snapshots := make([]*ws.Message, 0, len(data))
	for _, message := range data {
		if message != nil && message.Action == ws.ActionSessionGitEvent {
			snapshots = append(snapshots, message)
		}
	}
	state := "unavailable"
	if len(snapshots) > 0 {
		state = "ready"
	}
	return SessionGitRefreshResult{
		Success:     len(snapshots) > 0,
		SessionID:   sessionID,
		Mode:        mode,
		StatusState: state,
		Snapshots:   snapshots,
	}, nil
}
