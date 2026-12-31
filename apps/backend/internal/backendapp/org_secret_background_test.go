package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

type backgroundOrgSecretTask struct {
	id, sessionID, environmentID string
}

type orgSecretBackgroundFixture struct {
	shared         *sharedMCPFixture
	admin          context.Context
	identities     map[string]authn.Identity
	orgSecretID    string
	adminSecretID  string
	messageCreator *messageCreatorAdapter
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.6
func TestOrgSecretBackgroundAdmissionUsesRecordedActor(t *testing.T) {
	f := newOrgSecretBackgroundFixture(t)
	f.testSessionActorWins(t)
	f.testTaskCreatorFallback(t)
	f.testUnavailableActorsDenied(t)
}

func newOrgSecretBackgroundFixture(t *testing.T) *orgSecretBackgroundFixture {
	t.Helper()
	shared := newSharedMCPFixture(t)
	admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin})
	identities := map[string]authn.Identity{
		"owner":        {UserID: "owner", Role: authn.RoleAdmin},
		"collaborator": {UserID: "collaborator", Role: authn.RoleMember},
		"inactive":     {UserID: "inactive", Role: authn.RoleMember},
	}
	shared.h.taskSvc.SetExecutorIdentityResolver(func(_ context.Context, userID string) (authn.Identity, bool) {
		identity, ok := identities[userID]
		return identity, ok && userID != "inactive"
	})
	shared.h.taskSvc.SetOrgSecretAuthority(shared.service)
	shared.h.taskSvc.SetTaskSecretUseChecker(shared.service.AuthorizeTaskSecretUse)
	orgSecret, err := shared.service.Create(admin, &secrets.CreateSecretRequest{
		Name: "background org policy", Value: "synthetic-background-org",
		OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg,
	})
	require.NoError(t, err)
	adminSecret, err := shared.service.Create(admin, &secrets.CreateSecretRequest{
		Name: "background admin policy", Value: "synthetic-background-admin",
		OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyAdminsOnly,
	})
	require.NoError(t, err)
	return &orgSecretBackgroundFixture{
		shared: shared, admin: admin, identities: identities,
		orgSecretID: orgSecret.ID, adminSecretID: adminSecret.ID,
		messageCreator: &messageCreatorAdapter{svc: shared.h.taskSvc, logger: shared.log},
	}
}

func (f *orgSecretBackgroundFixture) createTask(t *testing.T, taskID, creatorID, sessionActorID string) backgroundOrgSecretTask {
	t.Helper()
	creatorRole := authn.RoleMember
	if identity, ok := f.identities[creatorID]; ok {
		creatorRole = identity.Role
	}
	creator := authn.WithIdentity(t.Context(), authn.Identity{UserID: creatorID, Role: creatorRole})
	require.NoError(t, f.shared.h.taskRepo.CreateTask(creator, &models.Task{
		ID: taskID, WorkspaceID: "shared-mcp-workspace", Title: taskID,
		State: "created", Priority: "medium",
	}))
	sessionContext := t.Context()
	if sessionActorID != "" {
		actorRole := f.identities[sessionActorID].Role
		sessionContext = authn.WithIdentity(sessionContext, authn.Identity{UserID: sessionActorID, Role: actorRole})
	}
	sessionID := taskID + "-session"
	require.NoError(t, f.shared.h.taskRepo.CreateTaskSession(sessionContext, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateCreated,
	}))
	environmentID := taskID + "-environment"
	require.NoError(t, f.shared.h.taskRepo.CreateTaskEnvironment(t.Context(), &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID,
	}))
	return backgroundOrgSecretTask{id: taskID, sessionID: sessionID, environmentID: environmentID}
}

func (f *orgSecretBackgroundFixture) recordExposure(t *testing.T, secretID string, task backgroundOrgSecretTask) {
	t.Helper()
	_, err := f.shared.service.ResolveWorkspaceValue(f.admin, secrets.WorkspaceSecretUse{
		TaskID: task.id, SessionID: task.sessionID, ActorUserID: "owner", EnvKey: "TEAM_TOKEN",
	}, secretID, "shared-mcp-workspace")
	require.NoError(t, err)
}

func (f *orgSecretBackgroundFixture) testSessionActorWins(t *testing.T) {
	t.Helper()
	task := f.createTask(t, "background-session-actor-wins", "owner", "collaborator")
	f.recordExposure(t, f.adminSecretID, task)
	background := context.Background()
	taskSvc := f.shared.h.taskSvc
	require.NoError(t, taskSvc.AuthorizeTaskScope(background, task.id, authz.ScopeSessionExec))
	require.NoError(t, taskSvc.AuthorizeEnvironmentScope(background, task.environmentID, authz.ScopeSessionExec))
	require.ErrorIs(t, taskSvc.AuthorizeSessionScope(background, task.sessionID, authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted,
		"the ineligible session actor takes precedence over the admin task actor")
	require.ErrorIs(t, taskSvc.AuthorizeTaskSessionPromptAccess(background, task.id, task.sessionID), taskservice.ErrSharedSecretNotPermitted)
	require.ErrorIs(t, f.messageCreator.CreateUserMessage(background, task.id, "denied automatic prompt", task.sessionID, "", nil), taskservice.ErrSharedSecretNotPermitted)
	messages, err := taskSvc.ListMessages(background, task.sessionID)
	require.NoError(t, err)
	require.Empty(t, messages, "a denied background prompt must not be stored")
}

func (f *orgSecretBackgroundFixture) testTaskCreatorFallback(t *testing.T) {
	t.Helper()
	task := f.createTask(t, "background-task-actor-fallback", "collaborator", "")
	f.recordExposure(t, f.orgSecretID, task)
	background := context.Background()
	taskSvc := f.shared.h.taskSvc
	require.NoError(t, taskSvc.AuthorizeTaskScope(background, task.id, authz.ScopeSessionExec))
	require.NoError(t, taskSvc.AuthorizeSessionScope(background, task.sessionID, authz.ScopeSessionExec))
	require.NoError(t, taskSvc.AuthorizeTaskSessionPromptAccess(background, task.id, task.sessionID))
	require.NoError(t, taskSvc.AuthorizeEnvironmentScope(background, task.environmentID, authz.ScopeSessionExec))
	require.NoError(t, f.messageCreator.CreateUserMessage(background, task.id, "recorded automatic prompt", task.sessionID, "", nil))
	messages, err := taskSvc.ListMessages(background, task.sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Equal(t, "recorded automatic prompt", messages[0].Content)
}

func (f *orgSecretBackgroundFixture) testUnavailableActorsDenied(t *testing.T) {
	t.Helper()
	for _, actorID := range []string{"inactive", "unknown"} {
		t.Run(actorID, func(t *testing.T) {
			task := f.createTask(t, "background-"+actorID, actorID, "")
			f.recordExposure(t, f.orgSecretID, task)
			background := context.Background()
			taskSvc := f.shared.h.taskSvc
			require.ErrorIs(t, taskSvc.AuthorizeTaskScope(background, task.id, authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
			require.ErrorIs(t, taskSvc.AuthorizeSessionScope(background, task.sessionID, authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
			require.ErrorIs(t, taskSvc.AuthorizeEnvironmentScope(background, task.environmentID, authz.ScopeSessionExec), taskservice.ErrSharedSecretNotPermitted)
		})
	}
}

// @covers AC-WORKSPACES-ORG-SECRETS-003.6
func TestOrgSecretBackgroundLaunchUsesSessionActor(t *testing.T) {
	f := newOrgSecretBackgroundFixture(t)
	background := context.Background()
	taskSvc := f.shared.h.taskSvc

	admitted := f.createTask(t, "background-admin-session", "collaborator", "owner")
	f.recordExposure(t, f.adminSecretID, admitted)
	require.NoError(t, taskSvc.AuthorizeTaskSessionPromptStart(background, admitted.id, admitted.sessionID),
		"the eligible session actor permits a launch the task creator could not")
	require.NoError(t, f.messageCreator.CreateUserMessage(background, admitted.id, "admin automatic prompt", admitted.sessionID, "", nil))
	messages, err := taskSvc.ListMessages(background, admitted.sessionID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.ErrorIs(t, taskSvc.AuthorizeTaskSessionPromptStart(background, admitted.id, ""), taskservice.ErrSharedSecretNotPermitted,
		"a launch without a session uses the ineligible task creator")

	member := authn.WithIdentity(t.Context(), f.identities["collaborator"])
	require.ErrorIs(t, taskSvc.AuthorizeTaskSessionPromptStart(member, admitted.id, admitted.sessionID), taskservice.ErrSharedSecretNotPermitted,
		"an identified caller must not borrow the session actor's eligibility")
	synthetic := authn.WithIdentity(t.Context(), authn.Identity{UserID: "local", Synthetic: true, Role: authn.RoleAdmin})
	require.ErrorIs(t, taskSvc.AuthorizeTaskSessionPromptStart(synthetic, admitted.id, admitted.sessionID), taskservice.ErrSharedSecretNotPermitted)

	denied := f.createTask(t, "background-member-session", "owner", "collaborator")
	f.recordExposure(t, f.adminSecretID, denied)
	require.ErrorIs(t, taskSvc.AuthorizeTaskSessionPromptStart(background, denied.id, denied.sessionID), taskservice.ErrSharedSecretNotPermitted,
		"an eligible task creator must not cover for an ineligible session actor")
	require.NoError(t, taskSvc.AuthorizeTaskSessionPromptStart(background, denied.id, admitted.sessionID),
		"another task's session must not supply the actor")
}
