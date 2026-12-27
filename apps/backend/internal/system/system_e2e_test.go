package system

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/system/updates"
)

func TestE2ENPMRegistryURLIsStrictlyTestGated(t *testing.T) {
	t.Setenv(e2eNPMRegistryURLEnv, " http://127.0.0.1:1234/kandev ")

	t.Setenv("KANDEV_E2E_MOCK", "false")
	if got := e2eNPMRegistryURL(); got != "" {
		t.Fatalf("e2eNPMRegistryURL() without test gate = %q, want empty", got)
	}

	t.Setenv("KANDEV_E2E_MOCK", "true")
	if got := e2eNPMRegistryURL(); got != "http://127.0.0.1:1234/kandev" {
		t.Fatalf("e2eNPMRegistryURL() = %q", got)
	}
}

func TestE2EUpdatesPollerIsStrictlyTestGated(t *testing.T) {
	t.Setenv("KANDEV_E2E_MOCK", "false")
	if e2eDisablesUpdatesPoller() {
		t.Fatal("e2eDisablesUpdatesPoller() without test gate = true, want false")
	}

	t.Setenv("KANDEV_E2E_MOCK", "true")
	if !e2eDisablesUpdatesPoller() {
		t.Fatal("e2eDisablesUpdatesPoller() with test gate = false, want true")
	}
}

func TestStartBackgroundSkipsUpdatesPollerInE2E(t *testing.T) {
	t.Setenv("KANDEV_E2E_MOCK", "true")
	called := make(chan struct{}, 1)
	updatesSvc := updates.NewService(nil, "0.0.0-e2e.test", nil, logger.Default())
	updatesSvc.SetFetcher(func(context.Context) (string, string, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return "", "", errors.New("poller must not run in e2e")
	})
	service := &Service{Updates: updatesSvc}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	service.StartBackground(ctx)

	select {
	case <-called:
		t.Fatal("StartBackground started the updates poller under KANDEV_E2E_MOCK=true")
	case <-time.After(150 * time.Millisecond):
	}
}
