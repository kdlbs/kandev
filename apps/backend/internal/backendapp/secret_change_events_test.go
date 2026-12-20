package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/secrets"
)

type recordingSecretEventBus struct {
	published []*bus.Event
	failErr   error
}

func (b *recordingSecretEventBus) Publish(_ context.Context, subject string, event *bus.Event) error {
	if b.failErr != nil {
		return b.failErr
	}
	event.Subject = subject
	b.published = append(b.published, event)
	return nil
}

func (b *recordingSecretEventBus) Subscribe(string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}

func (b *recordingSecretEventBus) QueueSubscribe(string, string, bus.EventHandler) (bus.Subscription, error) {
	return nil, nil
}

func (b *recordingSecretEventBus) Request(context.Context, string, *bus.Event, time.Duration) (*bus.Event, error) {
	return nil, nil
}

func (b *recordingSecretEventBus) Close() {}
func (b *recordingSecretEventBus) IsConnected() bool {
	return true
}

func TestSecretChangePublisherPublishesOnlyRedactedAudience(t *testing.T) {
	eventBus := &recordingSecretEventBus{}
	publisher := secretChangePublisher(eventBus, nil)
	publisher(context.Background(), secrets.ChangeEvent{WorkspaceID: "ws-1"})
	publisher(context.Background(), secrets.ChangeEvent{ActorUserID: "owner", Personal: true})
	require.Len(t, eventBus.published, 2)
	require.Equal(t, events.SecretChanged, eventBus.published[0].Type)
	require.Equal(t, map[string]interface{}{"workspace_id": "ws-1"}, eventBus.published[0].Data)
	require.Equal(t, map[string]interface{}{"actor_user_id": "owner", "personal": true}, eventBus.published[1].Data)
	encoded, err := json.Marshal(eventBus.published)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "secret_id")
}

func TestSecretChangePublisherLogsOnlySafeFailureCategory(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	eventBus := &recordingSecretEventBus{failErr: errors.New("RAW_PUBLISH_TARGET_SENTINEL")}
	publisher := secretChangePublisher(eventBus, log)
	publisher(context.Background(), secrets.ChangeEvent{WorkspaceID: "ws-1", ActorUserID: "target-owner"})
	entries := logs.All()
	require.Len(t, entries, 1)
	fields := entries[0].ContextMap()
	require.Equal(t, "publish", fields["operation"])
	require.Equal(t, "publish_failed", fields["failure"])
	encoded, err := json.Marshal(fields)
	require.NoError(t, err)
	for _, forbidden := range []string{"RAW_PUBLISH_TARGET_SENTINEL", "target-owner", "ws-1"} {
		require.False(t, strings.Contains(string(encoded), forbidden), "log contains %q: %s", forbidden, encoded)
	}
}
