package websocket

import (
	"context"
	"sync"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	ws "github.com/kandev/kandev/pkg/websocket"
)

// secretChangeHub is the part of Hub that secret.changed routing uses.
type secretChangeHub interface {
	BroadcastToWorkspaceOrDrop(workspaceID string, msg *ws.Message)
	SendToIdentity(userID string, msg *ws.Message) int
	Broadcast(msg *ws.Message)
	workspaceScopeEnforced() bool
}

type secretChangedPayload struct {
	SecretID    string `json:"secret_id"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// SecretEventBroadcaster forwards events.SecretChanged to the clients that can
// list the secret: workspace readers for a Shared Workspace secret, the acting
// user (the owner) for a personal or Global secret, and every client in
// single-user mode.
type SecretEventBroadcaster struct {
	subscription bus.Subscription
	closeMu      sync.Mutex
	closed       bool
}

// RegisterSecretNotifications wires events.SecretChanged to the hub.
func RegisterSecretNotifications(ctx context.Context, eventBus bus.EventBus, hub *Hub, log *logger.Logger) *SecretEventBroadcaster {
	b := &SecretEventBroadcaster{}
	if eventBus == nil || hub == nil {
		return b
	}
	log = log.WithFields(zap.String("component", "ws-secret-broadcaster"))
	sub, err := eventBus.Subscribe(events.SecretChanged, func(_ context.Context, event *bus.Event) error {
		routeSecretChanged(hub, event.Data, log)
		return nil
	})
	if err != nil {
		log.Error("failed to subscribe to secret events", zap.Error(err))
		return b
	}
	b.subscription = sub
	go func() {
		<-ctx.Done()
		b.Close()
	}()
	return b
}

// Close releases the event-bus subscription. It is safe to call more than once.
func (b *SecretEventBroadcaster) Close() {
	b.closeMu.Lock()
	if b.closed {
		b.closeMu.Unlock()
		return
	}
	b.closed = true
	sub := b.subscription
	b.subscription = nil
	b.closeMu.Unlock()
	if sub != nil && sub.IsValid() {
		_ = sub.Unsubscribe()
	}
}

// routeSecretChanged sends only the secret and workspace IDs. A personal
// secret's change goes only to its owner, even when it is a Workspace secret.
// Under auth, an event with no audience is dropped.
func routeSecretChanged(hub secretChangeHub, data interface{}, log *logger.Logger) {
	payload := secretChangedPayload{
		SecretID:    extractStringField(data, "secret_id"),
		WorkspaceID: extractStringField(data, "workspace_id"),
	}
	if payload.SecretID == "" {
		return
	}
	msg, err := ws.NewNotification(ws.ActionSecretChanged, payload)
	if err != nil {
		log.Error("failed to build secret websocket notification", zap.Error(err))
		return
	}
	actor := extractStringField(data, "actor_user_id")
	personal := extractBoolField(data, "personal")
	switch {
	case payload.WorkspaceID != "" && !personal:
		hub.BroadcastToWorkspaceOrDrop(payload.WorkspaceID, msg)
	case actor != "":
		hub.SendToIdentity(actor, msg)
	case !hub.workspaceScopeEnforced():
		hub.Broadcast(msg)
	}
}

func extractBoolField(data interface{}, key string) bool {
	m, ok := data.(map[string]interface{})
	if !ok {
		return false
	}
	value, _ := m[key].(bool)
	return value
}
