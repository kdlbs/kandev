package websocket

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/events/bus"
)

func TestRemoteMachineNotificationsSubscribe(t *testing.T) {
	log := testLogger()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hub := NewHub(nil, log)
	go hub.Run(ctx)
	if sub := RegisterRemoteMachineNotifications(ctx, nil, hub, log); sub != nil {
		t.Fatal("nil event bus must not subscribe")
	}
	sub := RegisterRemoteMachineNotifications(ctx, bus.NewMemoryEventBus(log), hub, log)
	if sub == nil || !sub.IsValid() {
		t.Fatal("expected a valid subscription")
	}
}
