package websocket

import (
	"encoding/json"

	"github.com/kandev/kandev/internal/system/metrics"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

const maxResourceSessions = 50

// ResourceInterestTracker owns the sampling leases behind resource frames.
type ResourceInterestTracker interface {
	Replace(clientID string, demand metrics.ResourceDemand)
	Release(clientID string)
}

// SetResourceInterestTracker enables session resource subscriptions.
func (h *Hub) SetResourceInterestTracker(tracker ResourceInterestTracker) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resourceTracker = tracker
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
func (c *Client) applyResourceDemand(demand metrics.ResourceDemand) (enabled bool) {
	c.resourceMu.Lock()
	defer c.resourceMu.Unlock()
	c.hub.mu.RLock()
	_, connected := c.hub.clients[c]
	tracker := c.hub.resourceTracker
	c.hub.mu.RUnlock()
	if !connected || demand.Generation < c.resourceGeneration {
		return tracker != nil
	}
	c.resourceGeneration = demand.Generation
	if len(demand.SessionIDs) == 0 {
		c.hub.releaseResourcesLocked(c)
		return tracker != nil
	}
	c.hub.mu.Lock()
	c.resourceSessions = demand.SessionIDs
	c.hub.mu.Unlock()
	if tracker != nil {
		tracker.Replace(c.ID, demand)
	}
	return tracker != nil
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
		c.applyResourceDemand(refused)
		c.sendError(msg.ID, msg.Action, ws.ErrorCodeValidation, "invalid resource demand", nil)
		return
	}
	ctx := c.dispatchContext()
	authorize := c.hub.authPolicy.Subscriptions.Session
	for _, sessionID := range demand.SessionIDs {
		if authorize != nil && authorize(ctx, sessionID) != nil {
			c.applyResourceDemand(refused)
			c.sendError(msg.ID, msg.Action, ws.ErrorCodeNotFound, "not found", nil)
			return
		}
	}

	enabled := c.applyResourceDemand(demand)
	resp, _ := ws.NewResponse(msg.ID, msg.Action, map[string]interface{}{"success": enabled})
	c.sendMessage(resp)
}

func validResourceDemand(demand metrics.ResourceDemand) bool {
	if len(demand.SessionIDs) > maxResourceSessions || (demand.Detail && len(demand.SessionIDs) > 1) {
		return false
	}
	seen := make(map[string]bool, len(demand.SessionIDs))
	for _, sessionID := range demand.SessionIDs {
		if sessionID == "" || seen[sessionID] {
			return false
		}
		seen[sessionID] = true
	}
	return true
}
