package plugins

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

// Who may author a plugin draft from chat. Plugin code is trusted and runs with
// the viewer's access, so authoring needs a trusted install administrator who
// manages the workspace, talking in their own quick chat that no other account
// can read or drive. Every tool call is checked again; the launch profile only
// decides whether the tools are listed.

// ErrAuthoringDenied wraps every refusal. The message says what the person can
// act on and never names another account or object.
var ErrAuthoringDenied = errors.New("plugin authoring is not available in this chat")

// ErrAuthoringCheckUnavailable marks a transient failure while checking an
// author. Callers may retry without treating the chat as permanently refused.
var ErrAuthoringCheckUnavailable = errors.New("plugin authoring check is unavailable")

func authoringDenied(reason string) error {
	return fmt.Errorf("%w: %s", ErrAuthoringDenied, reason)
}

func authoringCheckUnavailable(reason string) error {
	return fmt.Errorf("%w: %s: %w", ErrAuthoringDenied, reason, ErrAuthoringCheckUnavailable)
}

// Author is the verified principal of one authoring call. Drafts belong to the
// (UserID, Synthetic) pair, so drafts made with sign-in off stay hidden once
// sign-in is on.
type Author struct {
	UserID      string
	Synthetic   bool
	WorkspaceID string
	TaskID      string
	SessionID   string
}

// AuthorTasks is the task service surface the check reads.
type AuthorTasks interface {
	GetTask(ctx context.Context, id string) (*models.Task, error)
	GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error)
	WorkspaceDecisionByID(ctx context.Context, workspaceID string) (authz.Decision, error)
}

// AuthorAccounts is the account surface the check reads.
type AuthorAccounts interface {
	// SignInEnabled reports whether accounts must authenticate.
	SignInEnabled() bool
	ListUsers(ctx context.Context) ([]*usermodels.User, error)
	// IdentityForUser resolves an active account, and false for any other.
	IdentityForUser(ctx context.Context, userID string) (authn.Identity, bool)
}

// AuthorAccess decides whether a running chat session may author plugins.
type AuthorAccess struct {
	Tasks    AuthorTasks
	Accounts AuthorAccounts
	// Local is the identity every request has while sign-in is off.
	Local authn.Identity
	// LoopbackOnly reports that the server listens on loopback addresses only.
	LoopbackOnly bool
}

// Authorize verifies the execution-stream task and session. Both come from the
// trusted stream binding, never from tool arguments.
func (a *AuthorAccess) Authorize(ctx context.Context, taskID, sessionID string) (Author, error) {
	if a == nil || a.Tasks == nil || a.Accounts == nil || taskID == "" || sessionID == "" {
		return Author{}, authoringDenied("authoring is not set up")
	}
	task, err := a.homeChat(ctx, taskID, sessionID)
	if err != nil {
		return Author{}, err
	}
	var identity authn.Identity
	if a.Accounts.SignInEnabled() {
		identity, err = a.signedInAuthor(ctx, task)
	} else {
		identity, err = a.localAuthor(task)
	}
	if err != nil {
		return Author{}, err
	}
	return Author{
		UserID: identity.UserID, Synthetic: identity.Synthetic,
		WorkspaceID: task.WorkspaceID, TaskID: taskID, SessionID: sessionID,
	}, nil
}

// homeChat requires an ordinary quick chat that owns the session.
func (a *AuthorAccess) homeChat(ctx context.Context, taskID, sessionID string) (*models.Task, error) {
	// Internal lookup: the person is established from the chat row below.
	internal := authn.WithIdentity(ctx, authn.Identity{Synthetic: true, Role: authn.RoleAdmin})
	session, err := a.Tasks.GetTaskSession(internal, sessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) || errors.Is(err, taskrepo.ErrTaskNotFound) {
			return nil, authoringDenied("the chat could not be verified")
		}
		return nil, authoringCheckUnavailable("the chat could not be verified")
	}
	if session == nil || session.TaskID != taskID {
		return nil, authoringDenied("the chat could not be verified")
	}
	task, err := a.Tasks.GetTask(internal, taskID)
	if err != nil {
		if errors.Is(err, taskrepo.ErrTaskNotFound) {
			return nil, authoringDenied("the chat could not be verified")
		}
		return nil, authoringCheckUnavailable("the chat could not be verified")
	}
	if task == nil || task.WorkspaceID == "" {
		return nil, authoringDenied("the chat could not be verified")
	}
	configMode, _ := task.Metadata["config_mode"].(bool)
	if !taskservice.IsRestorableQuickChatTask(task) || task.ArchivedAt != nil || configMode {
		return nil, authoringDenied("start a new chat from Home to build a plugin")
	}
	return task, nil
}

func (a *AuthorAccess) localAuthor(task *models.Task) (authn.Identity, error) {
	if !a.LoopbackOnly || a.Local.UserID == "" {
		return authn.Identity{}, authoringDenied("turn on sign-in, or run Kandev on this computer only")
	}
	if _, mine := taskservice.QuickChatCreationIDForPrincipal(a.Local.UserID, task.ExternalID); !mine {
		return authn.Identity{}, authoringDenied("start a new chat from Home to build a plugin")
	}
	local := a.Local
	local.Synthetic = true
	return local, nil
}

// signedInAuthor finds the account that created the chat, then requires that it
// is an install administrator managing the workspace and that no other active
// account can read that workspace, and therefore the chat.
func (a *AuthorAccess) signedInAuthor(ctx context.Context, task *models.Task) (authn.Identity, error) {
	users, err := a.Accounts.ListUsers(ctx)
	if err != nil {
		return authn.Identity{}, authoringCheckUnavailable("accounts could not be checked")
	}
	var author authn.Identity
	others := make([]authn.Identity, 0, len(users))
	for _, user := range users {
		if user == nil {
			continue
		}
		identity, active := a.Accounts.IdentityForUser(ctx, user.ID)
		if !active {
			continue
		}
		if _, mine := taskservice.QuickChatCreationIDForPrincipal(identity.UserID, task.ExternalID); mine {
			author = identity
			continue
		}
		others = append(others, identity)
	}
	if author.UserID == "" || !author.IsAdmin() {
		return authn.Identity{}, authoringDenied("only an administrator can build plugins, in a chat they started")
	}
	decision, err := a.Tasks.WorkspaceDecisionByID(authn.WithIdentity(ctx, author), task.WorkspaceID)
	if err != nil {
		return authn.Identity{}, authoringCheckUnavailable("workspace access could not be checked")
	}
	if !decision.CanRead() || !decision.Has(authz.ScopeWorkspaceManage) {
		return authn.Identity{}, authoringDenied("you need to manage this workspace")
	}
	for _, other := range others {
		decision, err := a.Tasks.WorkspaceDecisionByID(authn.WithIdentity(ctx, other), task.WorkspaceID)
		if err != nil {
			return authn.Identity{}, authoringCheckUnavailable("workspace access could not be checked")
		}
		if decision.CanRead() {
			return authn.Identity{}, authoringDenied("other accounts can read this workspace's chats")
		}
	}
	return author, nil
}
