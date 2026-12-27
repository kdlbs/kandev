package websocket

import (
	"context"
	"strings"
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
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// SecretEventBroadcaster forwards events.SecretChanged to the clients that can
// list the secret: workspace readers for a workspace change, the acting owner
// for a personal or Global change, and every client in single-user mode.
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

type secretAudience struct {
	workspaceID string
	actor       string
	personal    bool
}

func parseSecretAudience(data interface{}) (secretAudience, bool) {
	fields, ok := data.(map[string]interface{})
	if !ok {
		return secretAudience{}, false
	}
	var audience secretAudience
	if raw, exists := fields["workspace_id"]; exists && raw != nil {
		value, isString := raw.(string)
		if !isString || strings.TrimSpace(value) == "" {
			return secretAudience{}, false
		}
		audience.workspaceID = value
	}
	if raw, exists := fields["actor_user_id"]; exists && raw != nil {
		value, isString := raw.(string)
		if !isString {
			return secretAudience{}, false
		}
		audience.actor = value
	}
	if raw, exists := fields["personal"]; exists && raw != nil {
		value, isBool := raw.(bool)
		if !isBool {
			return secretAudience{}, false
		}
		audience.personal = value
	}
	return audience, true
}

// routeSecretChanged sends only the workspace ID on the wire. A personal
// change goes only to its owner, even when it is a Workspace secret. Under
// auth, an event with no authorized audience is dropped; single-user mode
// keeps its broadcast fallback. Internal actor and personal routing fields
// never cross the wire.
func routeSecretChanged(hub secretChangeHub, data interface{}, log *logger.Logger) {
	audience, valid := parseSecretAudience(data)
	if !valid {
		return
	}
	msg, err := ws.NewNotification(ws.ActionSecretChanged, secretChangedPayload{WorkspaceID: audience.workspaceID})
	if err != nil {
		log.Error("failed to build secret websocket notification", zap.Error(err))
		return
	}
	enforced := hub.workspaceScopeEnforced()
	switch {
	case !audience.personal && audience.workspaceID != "":
		hub.BroadcastToWorkspaceOrDrop(audience.workspaceID, msg)
	case audience.actor != "":
		hub.SendToIdentity(audience.actor, msg)
	case !enforced:
		hub.Broadcast(msg)
	}
}
