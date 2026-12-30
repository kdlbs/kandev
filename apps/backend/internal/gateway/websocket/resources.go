package websocket

import (
	"encoding/json"

	"github.com/kandev/kandev/internal/system/metrics"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const maxResourceSessions = 500

// ResourceInterestTracker owns the sampling leases behind resource frames.
type ResourceInterestTracker interface {
	Replace(clientID string, demand metrics.ResourceDemand)
	Release(clientID string)
}

// ResourceHistoryProvider exposes retained session windows for authorized
// subscribe replies.
type ResourceHistoryProvider interface {
	SessionHistories(sessionIDs []string) []metrics.ResourceHistory
}

// SystemMetricsHistoryProvider exposes the retained host window.
type SystemMetricsHistoryProvider interface {
	HostHistory() metrics.ResourceHistory
}

// SystemMetricsActiveTracker raises the host rate for viewed machine readings.
type SystemMetricsActiveTracker interface {
	MetricsSetActive(clientID string, active bool)
}

func (h *Hub) setSystemMetricsActive(clientID string, active bool) {
	h.mu.RLock()
	tracker := h.metricsInterestTracker
	h.mu.RUnlock()
	if setter, ok := tracker.(SystemMetricsActiveTracker); ok {
		setter.MetricsSetActive(clientID, active)
	}
}

func (h *Hub) hostMetricsHistory() (metrics.ResourceHistory, bool) {
	h.mu.RLock()
	tracker := h.metricsInterestTracker
	h.mu.RUnlock()
	provider, ok := tracker.(SystemMetricsHistoryProvider)
	if !ok {
		return metrics.ResourceHistory{}, false
	}
	return provider.HostHistory(), true
}

func (h *Hub) sessionHistories(sessionIDs []string) []metrics.ResourceHistory {
	h.mu.RLock()
	tracker := h.resourceTracker
	h.mu.RUnlock()
	provider, ok := tracker.(ResourceHistoryProvider)
	if !ok {
		return nil
	}
	return provider.SessionHistories(sessionIDs)
}

// SetResourceInterestTracker enables session resource subscriptions.
func (h *Hub) SetResourceInterestTracker(tracker ResourceInterestTracker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resourceTracker = tracker
}

// SetResourceSessionLister enables the authorized running-session page used by
// the Task Manager.
func (h *Hub) SetResourceSessionLister(lister metrics.ResourceSessionLister) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resourceLister = lister
}

func (c *Client) handleSystemResourcesList(msg *ws.Message) {
	var request metrics.ResourceListRequest
	if len(msg.Payload) > 0 {
		if err := json.Unmarshal(msg.Payload, &request); err != nil {
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid resource list request", nil)
			return
		}
	}
	if request.Limit <= 0 {
		request.Limit = metrics.MaxResourceListPageSize
	}
	if request.Limit > metrics.MaxResourceListPageSize {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid resource list request", nil)
		return
	}
	c.hub.mu.RLock()
	lister := c.hub.resourceLister
	c.hub.mu.RUnlock()
	if lister == nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeUnavailable, "resource list unavailable", nil)
		return
	}
	page, err := lister.ListResourceSessions(c.dispatchContext(), request.Cursor, request.Limit)
	if err != nil {
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeInternalError, "could not list resources", nil)
		return
	}
	if page.Sessions == nil {
		page.Sessions = []metrics.ResourceSessionRow{}
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, page)
	c.sendMessage(resp)
}

// DeliverResource sends one frame to a connection that still wants the session.
// Access is checked again when the frame is written.
func (h *Hub) DeliverResource(clientID, sessionID string, frame metrics.ResourceFrame) {
	msg, err := ws.NewNotification(ws.ActionSystemResourcesUpdated, frame)
	if err != nil {
		return
	}
	data, err := json.Marshal(msg)
	if err != nil {
		h.logger.Error("Failed to marshal resource frame", zap.Error(err))
		return
	}
	h.mu.RLock()
	var target *Client
	for client := range h.clients {
		if client.ID == clientID {
			for _, wanted := range client.resourceSessions {
				if wanted == sessionID {
					target = client
				}
			}
			break
		}
	}
	h.mu.RUnlock()
	if target != nil {
		target.sendBytesAuthorized(data, h.sessionAuthorizer(sessionID))
	}
}

// releaseResources ends the connection's interest whatever its generation.
func (h *Hub) releaseResources(client *Client) {
	client.resourceMu.Lock()
	defer client.resourceMu.Unlock()
	h.releaseResourcesLocked(client)
}

// releaseResourcesLocked requires client.resourceMu.
func (h *Hub) releaseResourcesLocked(client *Client) {
	h.mu.Lock()
	client.resourceSessions = nil
	tracker := h.resourceTracker
	h.mu.Unlock()
	if tracker != nil {
		tracker.Release(client.ID)
	}
}

// applyResourceDemand sets the connection's interest, or ends it when demand
// names no session. Requests run concurrently, so an older one that finishes
// late must not undo a newer one.
func (c *Client) applyResourceDemand(demand metrics.ResourceDemand) (enabled bool, added []string) {
	c.resourceMu.Lock()
	defer c.resourceMu.Unlock()
	c.hub.mu.RLock()
	_, connected := c.hub.clients[c]
	tracker := c.hub.resourceTracker
	c.hub.mu.RUnlock()
	if !connected || demand.Generation < c.resourceGeneration {
		return tracker != nil, nil
	}
	c.resourceGeneration = demand.Generation
	if len(demand.SessionIDs) == 0 {
		c.hub.releaseResourcesLocked(c)
		return tracker != nil, nil
	}
	c.hub.mu.Lock()
	previous := make(map[string]bool, len(c.resourceSessions))
	for _, sessionID := range c.resourceSessions {
		previous[sessionID] = true
	}
	for _, sessionID := range demand.SessionIDs {
		if !previous[sessionID] {
			added = append(added, sessionID)
		}
	}
	c.resourceSessions = demand.SessionIDs
	c.hub.mu.Unlock()
	if tracker != nil {
		tracker.Replace(c.ID, demand)
	}
	return tracker != nil, added
}

// handleSystemResourcesReplace authorizes every named session before any read.
// One refused ID rejects the whole batch without saying which one.
func (c *Client) handleSystemResourcesReplace(msg *ws.Message) {
	var demand metrics.ResourceDemand
	if err := json.Unmarshal(msg.Payload, &demand); err != nil {
		c.hub.releaseResources(c)
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid resource demand", nil)
		return
	}
	refused := metrics.ResourceDemand{Generation: demand.Generation}
	if !validResourceDemand(demand) {
		_, _ = c.applyResourceDemand(refused)
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid resource demand", nil)
		return
	}
	ctx := c.dispatchContext()
	authorize := c.hub.authPolicy.Subscriptions.Session
	for _, sessionID := range demand.SessionIDs {
		if authorize != nil && authorize(ctx, sessionID) != nil {
			_, _ = c.applyResourceDemand(refused)
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "not found", nil)
			return
		}
	}

	enabled, added := c.applyResourceDemand(demand)
	payload := map[string]interface{}{"success": enabled}
	if len(added) > 0 {
		if histories := c.hub.sessionHistories(added); len(histories) > 0 {
			payload["histories"] = histories
		}
	}
	resp, _ := ws.NewResponse(msg.ID, msg.Action, payload)
	c.sendMessage(resp)
}

func validResourceDemand(demand metrics.ResourceDemand) bool {
	if len(demand.SessionIDs) > maxResourceSessions {
		return false
	}
	seen := make(map[string]bool, len(demand.SessionIDs))
	for _, sessionID := range demand.SessionIDs {
		if sessionID == "" || seen[sessionID] {
			return false
		}
		seen[sessionID] = true
	}
	details := make(map[string]bool, len(demand.DetailSessionIDs))
	for _, sessionID := range demand.DetailSessionIDs {
		if sessionID == "" || !seen[sessionID] || details[sessionID] {
			return false
		}
		details[sessionID] = true
	}
	return true
}
