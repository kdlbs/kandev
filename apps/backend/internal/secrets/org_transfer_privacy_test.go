package secrets

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// @covers AC-WORKSPACES-ORG-SECRETS-003.3 AC-WORKSPACES-ORG-SECRETS-005.4 AC-WORKSPACES-ORG-SECRETS-006.4
func TestOrgSecretTransferredTaskUsagePrivacyAndWorkspaceCleanup(t *testing.T) {
	store := newTestSQLiteStore(t)
	repo, err := tasksqlite.NewWithDB(store.db, store.ro, nil)
	require.NoError(t, err)
	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "tenant"})
	for _, wid := range []string{"source", "destination"} {
		require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wid, Name: wid, OwnerID: "owner", OrgID: "tenant"}))
		require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: wid + "-workflow", WorkspaceID: wid, Name: wid}))
		_, err = store.db.Exec(`INSERT INTO workflow_steps (id,workflow_id,name,position) VALUES (?,?,'Work',0)`, wid+"-step", wid+"-workflow")
		require.NoError(t, err)
	}
	task := &models.Task{ID: "surviving-task", WorkspaceID: "source", WorkflowID: "source-workflow", WorkflowStepID: "source-step", Title: "Private destination task", State: v1.TaskStateInProgress}
	require.NoError(t, repo.CreateTask(ctx, task))
	svc := NewService(NewUserVisibleStore(store), nil)
	svc.SetAuthEnabled(func() bool { return true })
	destinationVisible := false
	svc.SetSharedSecretAuthority(func(ctx context.Context, wid, uid string) (authz.Decision, error) {
		if _, err := repo.GetWorkspace(ctx, wid); err != nil {
			return authz.Denied(), err
		}
		if uid == "" {
			identity, _ := authn.IdentityFromContext(ctx)
			uid = identity.UserID
		}
		role := authz.WorkspaceRoleNone
		if uid == "owner" {
			role = authz.WorkspaceRoleOwner
		} else if wid == "source" || destinationVisible {
			role = authz.WorkspaceRoleCollaborator
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	svc.SetOrgSecretTaskMetadataResolver(func(ctx context.Context, id string) (string, string, error) {
		task, err := repo.GetTask(ctx, id)
		if err != nil {
			return "", "", err
		}
		return task.WorkspaceID, task.Title, nil
	})
	svc.SetSharedSecretUsageEnrichers(nil, func(ctx context.Context, id string) (string, error) {
		v, e := repo.GetTask(ctx, id)
		if e != nil {
			return "", e
		}
		return v.Title, nil
	})
	item, err := svc.Create(ctx, &CreateSecretRequest{Name: "central", Value: "synthetic", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg})
	require.NoError(t, err)
	_, err = svc.ResolveOrgValue(ctx, WorkspaceSecretUse{TaskID: task.ID, SessionID: "session", EnvKey: "TOKEN"}, item.ID, "source")
	require.NoError(t, err)
	stored, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	_, err = repo.TransferTask(ctx, models.TaskTransferCommand{TaskID: task.ID, ExpectedSourceWorkspaceID: "source", ExpectedSourceWorkflowID: "source-workflow", ExpectedSourceStepID: "source-step", ExpectedTaskUpdatedAt: stored.UpdatedAt, DestinationWorkspaceID: "destination", DestinationWorkflowID: "destination-workflow", DestinationStepID: "destination-step", IdempotencyKey: "org-audit-transfer", PreservationPolicy: models.TaskTransferPreservationPolicyV1, OwnerPredicateSet: true, AuthorizedOwnerID: "owner", Actor: models.TaskTransferActor{Kind: models.TaskTransferActorHuman, ID: "owner"}})
	require.NoError(t, err)
	moved, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	moved.Title = "Private title written after transfer"
	require.NoError(t, repo.UpdateTask(ctx, moved))
	auditor := authn.WithIdentity(t.Context(), authn.Identity{UserID: "auditor", Role: authn.RoleAdmin, OrgID: "tenant"})
	uses, err := svc.ListOrgSecretUses(auditor, item.ID, 50)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	assert.Empty(t, uses[0].TaskTitle, "historical source reach cannot authorize current destination title")
	assert.Empty(t, uses[0].TaskID)
	assert.Empty(t, uses[0].SessionID)
	destinationVisible = true
	uses, err = svc.ListOrgSecretUses(auditor, item.ID, 50)
	require.NoError(t, err)
	require.Equal(t, moved.Title, uses[0].TaskTitle)
	shared, err := svc.Create(ctx, &CreateSecretRequest{Name: "shared", Value: "synthetic-shared", OwnerKind: OwnerKindWorkspace, Scope: ScopeWorkspace, WorkspaceID: "source"})
	require.NoError(t, err)
	_, err = svc.ResolveWorkspaceValue(ctx, WorkspaceSecretUse{TaskID: "old-shared-task", EnvKey: "SHARED"}, shared.ID, "source")
	require.NoError(t, err)
	require.NoError(t, store.DeleteWorkspaceSecrets(ctx, "source"))
	retained, err := store.SharedSecretUsesForTask(ctx, task.ID)
	require.NoError(t, err)
	assert.Len(t, retained, 1)
	if len(retained) > 0 {
		require.Equal(t, OwnerKindOrg, retained[0].OwnerKind)
	}
	oldShared, err := store.SharedSecretUsesForTask(ctx, "old-shared-task")
	require.NoError(t, err)
	require.Empty(t, oldShared)
	surviving, err := repo.GetTask(ctx, task.ID)
	require.NoError(t, err)
	require.Equal(t, "destination", surviving.WorkspaceID)
	require.NoError(t, repo.DeleteWorkspace(ctx, "source"))
	uses, err = svc.ListOrgSecretUses(auditor, item.ID, 50)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Empty(t, uses[0].WorkspaceID)
	require.Empty(t, uses[0].TaskID)
	require.Empty(t, uses[0].TaskTitle)
	require.NoError(t, svc.DeleteOrgSecret(ctx, item.ID, true))
	require.ErrorIs(t, svc.AuthorizeOrgSecretTaskUse(ctx, task.ID, "owner", "destination"), ErrOrgSecretNotPermitted)

}
