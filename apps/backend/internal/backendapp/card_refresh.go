package backendapp

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/plugins"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type cardRefreshTaskSessions interface {
	GetTask(ctx context.Context, taskID string) (*taskmodels.Task, error)
	GetTaskSession(ctx context.Context, sessionID string) (*taskmodels.TaskSession, error)
}

type cardRefreshMessenger interface {
	SendMessage(ctx context.Context, taskID, sessionID, text, source string) (plugins.PluginMessageResult, error)
}

type cardRefreshPendingInputChecker interface {
	SessionHasPendingUserInput(ctx context.Context, sessionID string) bool
}

type pluginCardRefreshDeps struct {
	access        *plugins.AuthorAccess
	tasks         cardRefreshTaskSessions
	workspaces    workspaceReader
	pendingInput  cardRefreshPendingInputChecker
	officeEnabled bool
	messenger     cardRefreshMessenger
}

func syntheticCardRefreshContext(ctx context.Context) context.Context {
	return authn.WithIdentity(ctx, authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
}

//nolint:cyclop // Each guard maps one access, task, or session state to a distinct refresh decision.
func (d pluginCardRefreshDeps) Check(
	ctx context.Context, taskID, sessionID string,
) (plugins.Author, bool, error) {
	if d.access == nil || d.tasks == nil {
		return plugins.Author{}, false, plugins.ErrCardRefreshAccessDenied
	}
	internal := syntheticCardRefreshContext(ctx)
	session, err := d.tasks.GetTaskSession(internal, sessionID)
	if err != nil {
		if errors.Is(err, taskmodels.ErrTaskSessionNotFound) || errors.Is(err, taskrepo.ErrTaskNotFound) {
			return plugins.Author{}, false, plugins.ErrCardRefreshChatGone
		}
		return plugins.Author{}, false, err
	}
	if session == nil || session.TaskID != taskID {
		return plugins.Author{}, false, plugins.ErrCardRefreshChatGone
	}
	if session.State == taskmodels.TaskSessionStateCancelled {
		return plugins.Author{}, false, plugins.ErrCardRefreshChatGone
	}
	task, err := d.tasks.GetTask(internal, taskID)
	if err != nil {
		if errors.Is(err, taskrepo.ErrTaskNotFound) {
			return plugins.Author{}, false, plugins.ErrCardRefreshChatGone
		}
		return plugins.Author{}, false, err
	}
	if task == nil || task.ID != taskID || task.ArchivedAt != nil {
		return plugins.Author{}, false, plugins.ErrCardRefreshChatGone
	}
	author, err := d.access.Authorize(internal, taskID, sessionID)
	if err != nil {
		if errors.Is(err, plugins.ErrAuthoringCheckUnavailable) {
			return plugins.Author{}, false, err
		}
		if errors.Is(err, plugins.ErrAuthoringDenied) {
			return plugins.Author{}, false, plugins.ErrCardRefreshAccessDenied
		}
		return plugins.Author{}, false, err
	}
	if d.workspaces == nil {
		return plugins.Author{}, false, errors.New("card refresh workspace check is unavailable")
	}
	workspace, err := d.workspaces.GetWorkspace(internal, author.WorkspaceID)
	if err != nil {
		return plugins.Author{}, false, err
	}
	if workspace == nil {
		return plugins.Author{}, false, errors.New("card refresh workspace check is unavailable")
	}
	if !workspace.KanbanOff(d.officeEnabled) {
		return plugins.Author{}, false, plugins.ErrCardRefreshHomeHidden
	}
	busy := session.State == taskmodels.TaskSessionStateRunning || session.State == taskmodels.TaskSessionStateStarting
	if d.pendingInput != nil && d.pendingInput.SessionHasPendingUserInput(internal, sessionID) {
		busy = true
	}
	return author, busy, nil
}

func (d pluginCardRefreshDeps) Send(ctx context.Context, taskID, sessionID, text string) error {
	if d.messenger == nil {
		return errors.New("card refresh messenger is unavailable")
	}
	_, err := d.messenger.SendMessage(syntheticCardRefreshContext(ctx), taskID, sessionID, text, "card-refresh")
	return err
}

type pluginCardSendDeps struct {
	pluginCardRefreshDeps
}

func (d pluginCardSendDeps) Send(ctx context.Context, taskID, sessionID, text string) error {
	if d.messenger == nil {
		return errors.New("card send messenger is unavailable")
	}
	_, err := d.messenger.SendMessage(syntheticCardRefreshContext(ctx), taskID, sessionID, text, "card-send")
	return err
}

type pluginCardRefreshStarter interface {
	StartCardRefresh(context.Context, plugins.CardRefreshDeps) func() error
}

type pluginCardSendSetter interface {
	SetCardSendDeps(plugins.CardSendDeps)
}

func startPluginCardRefresh(
	ctx context.Context,
	cfg *config.Config,
	authSvc *auth.Service,
	tasks *taskservice.Service,
	pendingInput cardRefreshPendingInputChecker,
	messenger cardRefreshMessenger,
	starter pluginCardRefreshStarter,
	addCleanup func(func() error),
) {
	if cfg == nil || !cfg.Features.Workbench || starter == nil || messenger == nil || addCleanup == nil {
		return
	}
	access := newPluginAuthorAccess(cfg, authSvc, tasks)
	if access == nil {
		return
	}
	deps := pluginCardRefreshDeps{
		access: access, tasks: tasks, workspaces: tasks, pendingInput: pendingInput,
		officeEnabled: cfg.Features.Office, messenger: messenger,
	}
	if setter, ok := starter.(pluginCardSendSetter); ok {
		setter.SetCardSendDeps(pluginCardSendDeps{pluginCardRefreshDeps: deps})
	}
	stop := starter.StartCardRefresh(ctx, deps)
	addCleanup(stop)
}
