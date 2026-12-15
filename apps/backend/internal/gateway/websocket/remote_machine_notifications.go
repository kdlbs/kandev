package websocket

import (
	"context"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	ws "github.com/kandev/kandev/pkg/websocket"
	"go.uber.org/zap"
)

// RegisterRemoteMachineNotifications forwards the content-free
// events.RemoteMachinesChanged signal to every client. The payload carries no
// data, and clients refetch through the scope-guarded list API, so a broadcast
// discloses nothing. Callers must only invoke it when features.remoteMachines
// is enabled.
func RegisterRemoteMachineNotifications(ctx context.Context, eventBus bus.EventBus, hub *Hub, log *logger.Logger) bus.Subscription {
	if eventBus == nil || hub == nil {
		return nil
	}
	log = log.WithFields(zap.String("component", "ws-remote-machines-broadcaster"))
	sub, err := eventBus.Subscribe(events.RemoteMachinesChanged, func(context.Context, *bus.Event) error {
		msg, err := ws.NewNotification(ws.ActionRemoteMachinesChanged, map[string]any{})
		if err != nil {
			log.Error("failed to build remote machine notification", zap.Error(err))
			return nil
		}
		hub.Broadcast(msg)
		return nil
	})
	if err != nil {
		log.Error("failed to subscribe to remote machine events", zap.Error(err))
		return nil
	}
	go func() {
		<-ctx.Done()
		if sub.IsValid() {
			_ = sub.Unsubscribe()
		}
	}()
	return sub
}
