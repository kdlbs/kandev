package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	gateways "github.com/kandev/kandev/internal/gateway/websocket"
	"github.com/kandev/kandev/internal/remotemachines"
	"go.uber.org/zap"
)

// newRemoteMachines builds the enrollment service only when the feature flag
// is on, so a disabled installation registers no enrollment routes at all.
func newRemoteMachines(cfg *config.Config, repos *Repositories, eventBus bus.EventBus, log *logger.Logger) *remotemachines.Service {
	if !cfg.Features.RemoteMachines || repos.RemoteMachines == nil {
		return nil
	}
	workspaces := func(ctx context.Context, id string) (string, error) {
		workspace, err := repos.Task.GetWorkspace(ctx, id)
		if err != nil || workspace == nil {
			return "", remotemachines.ErrNotFound
		}
		return workspace.OrgID, nil
	}
	service := remotemachines.NewService(repos.RemoteMachines, workspaces, log)
	if eventBus != nil {
		if err := service.SetEventBus(eventBus); err != nil {
			log.Error("remote machine events unavailable; decisions apply on reconnect only", zap.Error(err))
		}
	}
	return service
}

func registerRemoteMachineRoutes(p routeParams) {
	if p.services.RemoteMachines == nil {
		return
	}
	p.services.RemoteMachines.SetHelperCatalog(remotemachines.NewHelperCatalog(agentctlHelperSource{newSSHAgentctlResolver(p)}))
	remotemachines.RegisterAdminRoutes(p.router, p.services.RemoteMachines)
	remotemachines.RegisterPairingRoutes(p.router, p.services.RemoteMachines)
	remotemachines.RegisterControlRoutes(p.router, p.services.RemoteMachines)
	if p.gateway != nil {
		gateways.RegisterRemoteMachineNotifications(p.ctx, p.eventBus, p.gateway.Hub, p.log)
	}
	go func() {
		<-p.ctx.Done()
		p.services.RemoteMachines.Hub().CloseAll()
	}()
	p.log.Debug("Registered remote machine handlers (HTTP)")
}
