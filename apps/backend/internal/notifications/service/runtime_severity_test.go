package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/common/logger"
	gatewayws "github.com/kandev/kandev/internal/gateway/websocket"
	"github.com/kandev/kandev/internal/notifications/models"
	"github.com/kandev/kandev/internal/notifications/providers"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type runtimeSeverityProvider struct{ err error }

func (*runtimeSeverityProvider) Available() bool                       { return true }
func (*runtimeSeverityProvider) Validate(map[string]interface{}) error { return nil }
func (p *runtimeSeverityProvider) Send(context.Context, providers.Message) error {
	return p.err
}

func TestRuntimeSeverityAbsentSubscriberAndFailingProvider(t *testing.T) {
	t.Setenv(desktopNativeNotificationsEnv, "true")
	core, observed := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	repo := &notificationTestRepository{
		providers: []*models.Provider{{ID: "local", UserID: "user-1", Type: models.ProviderTypeLocal, Enabled: true}},
		subscriptions: map[string][]*models.Subscription{
			"local": {{ProviderID: "local", UserID: "user-1", EventType: EventSystemUpdateAvailable, Enabled: true}},
		},
	}
	service := NewService(repo, nil, gatewayws.NewHub(nil, log), log, nil, false)
	notice := agents.RuntimeUpdateNotice{
		AgentID: "cursor", RuntimeID: "npm:cursor-agent", Version: "2.0.0",
		Status: "available", OccurrenceID: "cursor-2",
	}

	service.HandleAgentRuntimeUpdates(context.Background(), []agents.RuntimeUpdateNotice{notice})
	noSubscriber := observed.FilterMessage("runtime update notification has no eligible subscriber").All()
	require.Len(t, noSubscriber, 1)
	require.Equal(t, zapcore.DebugLevel, noSubscriber[0].Level)
	require.Empty(t, repo.deliveries, "an absent subscriber must release the delivery claim for retry")

	service.providers[models.ProviderTypeLocal] = &runtimeSeverityProvider{err: errors.New("provider unavailable")}
	service.HandleAgentRuntimeUpdates(context.Background(), []agents.RuntimeUpdateNotice{notice})
	failures := observed.FilterMessage("runtime update notification delivery failed").All()
	require.Len(t, failures, 1)
	require.GreaterOrEqual(t, int(failures[0].Level), int(zapcore.WarnLevel))
	require.Empty(t, repo.deliveries, "a failed provider must keep the existing retry behavior")
}
