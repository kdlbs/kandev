package backendapp

import (
	"context"
	"net"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

type pluginAuthorAccounts struct{ auth *auth.Service }

func (a pluginAuthorAccounts) SignInEnabled() bool { return a.auth.Mode() != auth.ModeDisabled }

func (a pluginAuthorAccounts) ListUsers(ctx context.Context) ([]*usermodels.User, error) {
	return a.auth.ListUsers(ctx)
}

func (a pluginAuthorAccounts) IdentityForUser(ctx context.Context, userID string) (authn.Identity, bool) {
	return a.auth.IdentityForUser(ctx, userID)
}

// newPluginAuthorAccess returns nil, which denies authoring, when the feature
// is off or a dependency is missing.
func newPluginAuthorAccess(cfg *config.Config, authSvc *auth.Service, tasks *taskservice.Service) *plugins.AuthorAccess {
	if cfg == nil || !cfg.Features.Workbench || authSvc == nil || tasks == nil {
		return nil
	}
	return &plugins.AuthorAccess{
		Tasks:        tasks,
		Accounts:     pluginAuthorAccounts{auth: authSvc},
		Local:        authhttpmw.SyntheticIdentity(),
		LoopbackOnly: listensOnLoopbackOnly(cfg),
	}
}

// wirePluginAuthoringAdmission decides which chats list the draft tools.
func wirePluginAuthoringAdmission(
	cfg *config.Config,
	services *Services,
	install func(func(ctx context.Context, taskID, sessionID string) bool),
) {
	if services == nil || services.Plugins == nil {
		return
	}
	access := newPluginAuthorAccess(cfg, services.Auth, services.Task)
	if access == nil {
		return
	}
	install(func(ctx context.Context, taskID, sessionID string) bool {
		author, err := access.Authorize(ctx, taskID, sessionID)
		return err == nil && homeShowsCards(ctx, services.Task, author.WorkspaceID, cfg.Features.Office)
	})
}

type workspaceReader interface {
	GetWorkspace(ctx context.Context, id string) (*models.Workspace, error)
}

// homeShowsCards reports whether the workspace opens on the Home page that
// displays cards. With its Kanban or Office app on it opens on that app, so a
// chat there must not be told to build cards nobody would see.
func homeShowsCards(ctx context.Context, workspaces workspaceReader, workspaceID string, officeEnabled bool) bool {
	internal := authn.WithIdentity(ctx, authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	workspace, err := workspaces.GetWorkspace(internal, workspaceID)
	return err == nil && workspace != nil && workspace.KanbanOff(officeEnabled)
}

const loopbackHostname = "localhost"

// pluginSoloCheck reports whether this install has one human: a loopback-only
// server with sign-in off, or exactly one account.
func pluginSoloCheck(authSvc *auth.Service, loopbackOnly bool) plugins.SoloCheck {
	return func(ctx context.Context) (bool, bool, error) {
		if authSvc.Mode() == auth.ModeDisabled {
			return loopbackOnly, false, nil
		}
		count, err := authSvc.AccountCount(ctx)
		if err != nil {
			return false, false, err
		}
		return count == 1, count > 1, nil
	}
}

func listensOnLoopbackOnly(cfg *config.Config) bool {
	hosts, err := cfg.Server.ResolvedBinds()
	if err != nil || len(hosts) == 0 {
		return false
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); host != loopbackHostname && (ip == nil || !ip.IsLoopback()) {
			return false
		}
	}
	return true
}
