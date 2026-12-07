package backendapp

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAutomationMCPCredentialTargetSessionSelections(t *testing.T) {
	f := newSharedMCPFixture(t)
	ctx := sharedMCPContext("owner")
	repo, closeRepo, err := settingsstore.Provide(f.h.db, f.h.db, f.log)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeRepo()) })
	require.NoError(t, f.h.taskRepo.CreateExecutor(ctx, &models.Executor{ID: "target-local", Name: "Local", Type: models.ExecutorTypeLocal}))
	require.NoError(t, f.h.taskRepo.CreateExecutorProfile(ctx, &models.ExecutorProfile{ID: "target-profile", Name: "Local", ExecutorID: "target-local"}))
	manager := &lifecycle.Manager{}
	manager.SetMCPResolver(f.resolver)
	manager.SetExecutorProfileReader(f.h.taskRepo)
	validator := lifecycleAutomationCredentialValidator{manager: manager, prepareCreator: func(ctx context.Context, _, _, _ string) (context.Context, error) { return ctx, nil }}
	a := &automation.Automation{ID: "automation", WorkspaceID: f.definition.WorkspaceID, ExecutorProfileID: "target-profile"}
	rc := f.resolutionContext()
	rc.ValidateOnly = true
	before, err := f.resolver.Resolve(ctx, rc, mcpconfig.Policy{AllowHTTP: true})
	require.NoError(t, err)
	require.NoError(t, repo.SaveAcceptedMCPSetup(ctx, rc.SessionID, 0, "target-accepted", before.Setup))
	ids, revision := []string{f.definition.ID}, int64(0)
	origin := mcpconfig.SelectionOrigin{Scope: mcpconfig.SelectionScopeTaskSession, WorkspaceID: rc.WorkspaceID, OwnerID: rc.SessionID}
	_, err = repo.ReplaceMCPSelectionsConditional(ctx, origin, nil, mcpconfig.SelectionCondition{ExpectedRevision: &revision, ExcludedDefinitionIDs: &ids, ExclusionContext: &rc})
	require.NoError(t, err)
	policy := secrets.UsePolicyOwner
	_, err = f.service.UpdateWorkspaceSecret(ctx, f.secretID, rc.WorkspaceID, &secrets.UpdateSecretRequest{UsePolicy: &policy})
	require.NoError(t, err)
	collaborator := sharedMCPContext("collaborator")
	target := automation.WithCredentialTarget(collaborator, rc.TaskID, rc.SessionID)
	require.NoError(t, validator.ValidateAutomationCredentials(target, a, nil), "session exclusion removes unavailable inherited input")
	require.ErrorIs(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, rc.TaskID, ""), a, nil), automation.ErrCredentialsUnavailable, "positive control: inherited input is unavailable without the exclusion")
	// The same unavailable definition selected only at another session must fail.
	require.NoError(t, repo.ReplaceMCPSelections(ctx, mcpconfig.SelectionScopeTask, rc.WorkspaceID, rc.TaskID, nil))
	require.NoError(t, repo.ReplaceMCPSelections(ctx, mcpconfig.SelectionScopeTaskSession, rc.WorkspaceID, "session-only", []string{f.definition.ID}))
	require.NoError(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, rc.TaskID, ""), a, nil))
	require.ErrorIs(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, rc.TaskID, "session-only"), a, nil), automation.ErrCredentialsUnavailable)
	a.TaskMode = automation.TaskModeNormalTask
	a.MCPSelection = &automation.MCPSelection{DefinitionIDs: []string{f.definition.ID}}
	require.NoError(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, rc.TaskID, ""), a, nil), "a creation template cannot add an unused credential to a continued normal task")
	require.ErrorIs(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, "", ""), a, nil), automation.ErrCredentialsUnavailable, "new tasks must validate the current template")
	require.ErrorIs(t, validator.ValidateAutomationCredentials(automation.WithCredentialTarget(collaborator, rc.TaskID, "session-only"), a, nil), automation.ErrCredentialsUnavailable, "actual target inputs remain required independently of the template")
	uses, err := f.store.(secrets.SharedSecretStore).ListSharedSecretUses(ctx, f.secretID, rc.WorkspaceID, 10)
	require.NoError(t, err)
	require.Empty(t, uses, "target preflight never records runtime use")
}
