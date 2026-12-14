package backendapp

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/loginpty"
	agentsettingscontroller "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/quickterminal"
	quickterminalrepo "github.com/kdlbs/kandev/apps/backend/internal/quickterminal/repository"
)

func buildLoginPTYServices(
	log *logger.Logger,
	quickTerminalRepo *quickterminalrepo.Repository,
	taskAuthorizer quickterminal.WorkspaceAuthorizer,
	agentSettingsController *agentsettingscontroller.Controller,
	addCleanup func(func() error),
) (*loginpty.Manager, *quickterminal.Service) {
	loginMgr := loginpty.NewManager(log, func(_ string, _ int, _ error) {
		if agentSettingsController != nil {
			agentSettingsController.InvalidateDiscoveryCache()
		}
	})
	if addCleanup != nil {
		addCleanup(loginMgr.StopAll)
	}
	quickTerminalSvc := quickterminal.NewService(quickTerminalRepo, loginMgr, taskAuthorizer)
	loginMgr.SetSessionExitCallback(quickTerminalSvc.HandleSessionExit)
	return loginMgr, quickTerminalSvc
}
