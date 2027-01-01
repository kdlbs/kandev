package plugins

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const authorTestUUID = "c30965fd-95ee-4322-8fbb-780eb3151bc1"

type fakeAuthorTasks struct {
	task        *models.Task
	session     *models.TaskSession
	taskErr     error
	sessionErr  error
	decisionErr error
	decisions   map[string]authz.Decision
}

func (f *fakeAuthorTasks) GetTask(_ context.Context, id string) (*models.Task, error) {
	if f.taskErr != nil {
		return nil, f.taskErr
	}
	if f.task == nil || f.task.ID != id {
		return nil, taskrepo.ErrTaskNotFound
	}
	return f.task, nil
}

func (f *fakeAuthorTasks) GetTaskSession(_ context.Context, id string) (*models.TaskSession, error) {
	if f.sessionErr != nil {
		return nil, f.sessionErr
	}
	if f.session == nil || f.session.ID != id {
		return nil, models.ErrTaskSessionNotFound
	}
	return f.session, nil
}

func (f *fakeAuthorTasks) WorkspaceDecisionByID(ctx context.Context, workspaceID string) (authz.Decision, error) {
	if f.decisionErr != nil {
		return authz.Decision{}, f.decisionErr
	}
	identity, _ := authn.IdentityFromContext(ctx)
	if decision, ok := f.decisions[identity.UserID+"|"+workspaceID]; ok {
		return decision, nil
	}
	return authz.Denied(), nil
}

type fakeAuthorAccounts struct {
	signIn     bool
	users      []*usermodels.User
	identities map[string]authn.Identity
	listErr    error
}

func (f *fakeAuthorAccounts) SignInEnabled() bool { return f.signIn }

func (f *fakeAuthorAccounts) ListUsers(context.Context) ([]*usermodels.User, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.users, nil
}

func (f *fakeAuthorAccounts) IdentityForUser(_ context.Context, userID string) (authn.Identity, bool) {
	identity, ok := f.identities[userID]
	return identity, ok
}

func authorTestTask(workspaceID, creator string) *models.Task {
	externalID, err := taskservice.NewQuickChatCreationExternalID(creator, authorTestUUID)
	if err != nil {
		panic(err)
	}
	return &models.Task{
		ID: "task-1", WorkspaceID: workspaceID, IsEphemeral: true, ExternalID: externalID,
	}
}

func authorTestSession(taskID string) *models.TaskSession {
	return &models.TaskSession{ID: "session-1", TaskID: taskID}
}

func authorTestDecision(scopes ...authz.Scope) authz.Decision {
	return authz.Decision{Role: authz.WorkspaceRoleCollaborator, Scopes: authz.NewSet(scopes...)}
}

func newLocalAuthorAccess(task *models.Task, session *models.TaskSession, loopback bool) *AuthorAccess {
	return &AuthorAccess{
		Tasks:        &fakeAuthorTasks{task: task, session: session},
		Accounts:     &fakeAuthorAccounts{},
		Local:        authn.Identity{UserID: "local-admin", Role: authn.RoleAdmin},
		LoopbackOnly: loopback,
	}
}

func TestAuthorToolsAccessLocalMode(t *testing.T) {
	localAdmin := "local-admin"
	cases := []struct {
		name     string
		task     func() *models.Task
		session  func() *models.TaskSession
		loopback bool
		allowed  bool
	}{
		{
			name:     "loopback own chat allowed",
			task:     func() *models.Task { return authorTestTask("ws-1", localAdmin) },
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: true,
		},
		{
			name: "loopback chat without creator hash denied",
			task: func() *models.Task {
				task := authorTestTask("ws-1", localAdmin)
				task.ExternalID = ""
				return task
			},
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name:     "non loopback denied",
			task:     func() *models.Task { return authorTestTask("ws-1", localAdmin) },
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: false, allowed: false,
		},
		{
			name:     "chat created by someone else denied",
			task:     func() *models.Task { return authorTestTask("ws-1", "someone-else") },
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name: "non quick chat denied",
			task: func() *models.Task {
				task := authorTestTask("ws-1", localAdmin)
				task.IsEphemeral = false
				return task
			},
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name: "config chat denied",
			task: func() *models.Task {
				task := authorTestTask("ws-1", localAdmin)
				task.Metadata = map[string]interface{}{"config_mode": true}
				return task
			},
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name: "plugin managed chat denied",
			task: func() *models.Task {
				task := authorTestTask("ws-1", localAdmin)
				task.Metadata = map[string]interface{}{"kandev.plugin_id": "kandev-plugin-x"}
				return task
			},
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name: "archived chat denied",
			task: func() *models.Task {
				task := authorTestTask("ws-1", localAdmin)
				archived := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
				task.ArchivedAt = &archived
				return task
			},
			session:  func() *models.TaskSession { return authorTestSession("task-1") },
			loopback: true, allowed: false,
		},
		{
			name:     "session of another task denied",
			task:     func() *models.Task { return authorTestTask("ws-1", localAdmin) },
			session:  func() *models.TaskSession { return authorTestSession("task-other") },
			loopback: true, allowed: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access := newLocalAuthorAccess(tc.task(), tc.session(), tc.loopback)
			author, err := access.Authorize(context.Background(), "task-1", "session-1")
			if !tc.allowed {
				require.ErrorIs(t, err, ErrAuthoringDenied)
				return
			}
			require.NoError(t, err)
			require.Equal(t, Author{
				UserID: localAdmin, Synthetic: true, WorkspaceID: "ws-1",
				TaskID: "task-1", SessionID: "session-1",
			}, author)
		})
	}
}

func TestAuthorAccessKeepsTransientReadErrorsDistinctFromRefusal(t *testing.T) {
	transient := errors.New("database timed out")
	access := newLocalAuthorAccess(authorTestTask("ws-1", "local-admin"), authorTestSession("task-1"), true)
	access.Tasks = &fakeAuthorTasks{sessionErr: transient}
	_, err := access.Authorize(context.Background(), "task-1", "session-1")
	require.ErrorIs(t, err, ErrAuthoringDenied)
	require.ErrorIs(t, err, ErrAuthoringCheckUnavailable)

	access.Tasks = &fakeAuthorTasks{}
	_, err = access.Authorize(context.Background(), "task-1", "missing-session")
	require.ErrorIs(t, err, ErrAuthoringDenied)
	require.NotErrorIs(t, err, ErrAuthoringCheckUnavailable)
}

func signedInAuthorAccess(task *models.Task, session *models.TaskSession) (*AuthorAccess, *fakeAuthorAccounts, *fakeAuthorTasks) {
	accounts := &fakeAuthorAccounts{
		signIn: true,
		users: []*usermodels.User{
			{ID: "admin-1", Role: "admin"},
			{ID: "other-1", Role: "member"},
		},
		identities: map[string]authn.Identity{
			"admin-1": {UserID: "admin-1", Role: authn.RoleAdmin},
			"other-1": {UserID: "other-1", Role: authn.RoleMember},
		},
	}
	tasks := &fakeAuthorTasks{
		task: task, session: session,
		decisions: map[string]authz.Decision{
			"admin-1|ws-1": authorTestDecision(authz.ScopeWorkspaceRead, authz.ScopeWorkspaceManage),
			"other-1|ws-1": authz.Denied(),
		},
	}
	return &AuthorAccess{Tasks: tasks, Accounts: accounts, LoopbackOnly: true}, accounts, tasks
}

func TestAuthorToolsAccessSignedInMode(t *testing.T) {
	task := authorTestTask("ws-1", "admin-1")
	session := authorTestSession("task-1")

	t.Run("admin author and sole reader allowed", func(t *testing.T) {
		access, _, _ := signedInAuthorAccess(task, session)
		author, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.NoError(t, err)
		require.Equal(t, Author{
			UserID: "admin-1", Synthetic: false, WorkspaceID: "ws-1",
			TaskID: "task-1", SessionID: "session-1",
		}, author)
	})

	t.Run("non admin author denied", func(t *testing.T) {
		memberTask := authorTestTask("ws-1", "other-1")
		access, accounts, tasks := signedInAuthorAccess(memberTask, session)
		accounts.identities["other-1"] = authn.Identity{UserID: "other-1", Role: authn.RoleMember}
		tasks.decisions["other-1|ws-1"] = authorTestDecision(authz.ScopeWorkspaceRead, authz.ScopeWorkspaceManage)
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})

	t.Run("admin without workspace manage denied", func(t *testing.T) {
		access, _, tasks := signedInAuthorAccess(task, session)
		tasks.decisions["admin-1|ws-1"] = authorTestDecision(authz.ScopeWorkspaceRead)
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})

	t.Run("second account that can read workspace denied", func(t *testing.T) {
		access, _, tasks := signedInAuthorAccess(task, session)
		tasks.decisions["other-1|ws-1"] = authorTestDecision(authz.ScopeWorkspaceRead)
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})

	t.Run("list users error denied", func(t *testing.T) {
		access, accounts, _ := signedInAuthorAccess(task, session)
		accounts.listErr = errors.New("account store unavailable")
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})

	t.Run("author decision error denied", func(t *testing.T) {
		access, _, tasks := signedInAuthorAccess(task, session)
		tasks.decisionErr = errors.New("authz unavailable")
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})

	t.Run("other account decision error denied", func(t *testing.T) {
		access, accounts, tasks := signedInAuthorAccess(task, session)
		accounts.users = []*usermodels.User{{ID: "admin-1"}, {ID: "other-1"}}
		tasks.decisions["other-1|ws-1"] = authz.Decision{}
		tasks.decisionErr = nil
		access.Tasks = &decisionErrorForUserTasks{inner: tasks, userID: "other-1"}
		_, err := access.Authorize(context.Background(), "task-1", "session-1")
		require.ErrorIs(t, err, ErrAuthoringDenied)
	})
}

type decisionErrorForUserTasks struct {
	inner  *fakeAuthorTasks
	userID string
}

func (d *decisionErrorForUserTasks) GetTask(ctx context.Context, id string) (*models.Task, error) {
	return d.inner.GetTask(ctx, id)
}

func (d *decisionErrorForUserTasks) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	return d.inner.GetTaskSession(ctx, id)
}

func (d *decisionErrorForUserTasks) WorkspaceDecisionByID(ctx context.Context, workspaceID string) (authz.Decision, error) {
	identity, _ := authn.IdentityFromContext(ctx)
	if identity.UserID == d.userID {
		return authz.Decision{}, errors.New("authz unavailable")
	}
	return d.inner.WorkspaceDecisionByID(ctx, workspaceID)
}
