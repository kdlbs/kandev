package backendapp

import (
	"github.com/kandev/kandev/internal/agent/loginpty"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/quickterminal"
	quickterminalrepo "github.com/kandev/kandev/internal/quickterminal/repository"
)

// loginExitHandler reacts to a finished agent login session.
type loginExitHandler interface {
	InvalidateDiscoveryCache()
	RefreshAgentStatusAfterLogin(agentID string)
}

func buildLoginPTYServices(
	log *logger.Logger,
	quickTerminalRepo *quickterminalrepo.Repository,
	taskAuthorizer quickterminal.WorkspaceAuthorizer,
	agentSettings loginExitHandler,
	addCleanup func(func() error),
) (*loginpty.Manager, *quickterminal.Service) {
	loginMgr := loginpty.NewManager(log, func(agentID string, _ int, _ error) {
		if agentSettings != nil {
			agentSettings.InvalidateDiscoveryCache()
			agentSettings.RefreshAgentStatusAfterLogin(agentID)
		}
	})
	if addCleanup != nil {
		addCleanup(loginMgr.StopAll)
	}
	quickTerminalSvc := quickterminal.NewService(quickTerminalRepo, loginMgr, taskAuthorizer)
	loginMgr.SetSessionExitCallback(quickTerminalSvc.HandleSessionExit)
	return loginMgr, quickTerminalSvc
}
