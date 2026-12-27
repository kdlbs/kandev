package automation

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/secrets"
)

type slotPrincipalFixture struct {
	service         *Service
	automation      *Automation
	run             *AutomationRun
	grantedRevision int64
}

func newSlotPrincipalFixture(t *testing.T) *slotPrincipalFixture {
	t.Helper()
	svc, a := credentialChoiceService(t)
	secretStore := &credentialChoiceSecretStore{secret: &secrets.Secret{
		ID: "workspace-secret", OwnerUserID: "owner-1", Name: "Billing key",
		Scope: secrets.ScopeWorkspace, WorkspaceID: a.WorkspaceID,
	}, value: "secret-value"}
	repositories := credentialChoiceRepositoryReader{"repo-1": credentialChoiceRepository(a.WorkspaceID)}
	svc.SetWorkspaceCredentialGrantDependencies(testWorkspaceOwner, repositories, secretStore, testCredentialOwnerContext, testCredentialCreatorAccess)
	granted, err := svc.GrantWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, 0))
	require.NoError(t, err)
	require.Len(t, granted.CredentialChoices, 1)
	require.Equal(t, CredentialChoiceGranted, granted.CredentialChoices[0].State)

	run := &AutomationRun{
		AutomationID: a.ID, TriggerType: TriggerTypeManual, TaskID: "task-1", Status: RunStatusTriggered,
	}
	require.NoError(t, svc.store.CreateRun(withAutomationRunInitiator(credentialIdentity("creator-1")), run))
	storedRun, err := svc.store.GetRun(context.Background(), run.ID)
	require.NoError(t, err)
	require.Equal(t, "creator-1", storedRun.ProtectedCreatorUserID)
	require.NotEmpty(t, storedRun.CredentialChoicesSnapshot)
	return &slotPrincipalFixture{
		service: svc, automation: a, run: storedRun,
		grantedRevision: granted.CredentialChoices[0].Revision,
	}
}

func (f *slotPrincipalFixture) createNewerRun(t *testing.T, taskID string) *AutomationRun {
	t.Helper()
	other := &Automation{
		ID: "slot-principal-newer-automation", WorkspaceID: f.automation.WorkspaceID,
		Name: "newer automation", TaskMode: TaskModeAutomationRun,
		RepositoryMode: RepositoryModeNone, AgentProfileID: "agent-profile",
		ExecutorProfileID: "executor-profile", Enabled: false,
		ContinuationPolicy: ContinuationPolicyNewTask,
	}
	require.NoError(t, f.service.store.CreateAutomation(credentialIdentity("other-user"), other))
	storePersonalCredentialChoice(t, f.service.store, other)
	newer := &AutomationRun{
		AutomationID: other.ID, TriggerType: TriggerTypeManual, TaskID: taskID,
		Status: RunStatusTriggered,
	}
	require.NoError(t, f.service.store.CreateRun(context.Background(), newer))
	_, err := f.service.store.db.ExecContext(context.Background(),
		"UPDATE automation_runs SET created_at = ? WHERE id = ?", time.Now().UTC().Add(time.Hour), newer.ID)
	require.NoError(t, err)
	stored, err := f.service.store.GetRun(context.Background(), newer.ID)
	require.NoError(t, err)
	require.Equal(t, "other-user", stored.ProtectedCreatorUserID)
	require.NotEmpty(t, stored.CredentialChoicesSnapshot)
	return stored
}

func TestVerifyExecutionPrincipalBindsExactRunAndCurrentGrant(t *testing.T) {
	f := newSlotPrincipalFixture(t)
	ctx := context.Background()

	require.NoError(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", f.run.ID, "creator-1"))
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-other", f.run.ID, "creator-1"), ErrCredentialChoiceUnavailable)
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", f.run.ID, "other-user"), ErrCredentialChoiceUnavailable)
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", "missing-run", "creator-1"), ErrCredentialChoiceUnavailable)

	// A newer run on the same task must not replace the launch run during
	// verification; the exact launch run still verifies while the newer run
	// belongs to a different creator.
	newer := f.createNewerRun(t, "task-1")
	require.NotEqual(t, f.run.ID, newer.ID)
	require.NoError(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", f.run.ID, "creator-1"))
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", newer.ID, "creator-1"), ErrCredentialChoiceUnavailable)
	require.NoError(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", newer.ID, "other-user"))

	// Revoking the current grant makes the launch run unknown even though the
	// run row and its admitted snapshot remain.
	_, err := f.service.RevokeWorkspaceSecret(credentialIdentity("owner-1"), f.automation.ID,
		workspaceGrantRequest(f.automation, f.grantedRevision))
	require.NoError(t, err)
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", f.run.ID, "creator-1"), ErrCredentialChoiceUnavailable)
}

func TestVerifyExecutionPrincipalRemovedRunFailsClosed(t *testing.T) {
	f := newSlotPrincipalFixture(t)
	ctx := context.Background()
	newer := f.createNewerRun(t, "task-1")
	require.NoError(t, f.service.store.DeleteRun(ctx, f.run.ID))
	// Another run still exists for the task, but the removed launch run is
	// unknown.
	require.NoError(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", newer.ID, "other-user"))
	require.ErrorIs(t, f.service.VerifyExecutionPrincipal(ctx, "task-1", f.run.ID, "creator-1"), ErrCredentialChoiceUnavailable)
}
