package automation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

type sharedChoiceSecretStore struct {
	*credentialChoiceSecretStore
	shared *secrets.Secret
}

func (s *sharedChoiceSecretStore) GetShared(context.Context, string, string) (*secrets.Secret, error) {
	return s.shared, nil
}

func (s *sharedChoiceSecretStore) RevealShared(context.Context, string, string) (string, error) {
	return s.value, nil
}

func sharedAutomationFixture(t *testing.T) (*Service, *Automation, *sharedChoiceSecretStore) {
	t.Helper()
	svc, a := credentialChoiceService(t)
	shared := &secrets.Secret{
		ID: "workspace-secret", Name: "Team key", Scope: secrets.ScopeWorkspace,
		OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators,
		WorkspaceID: a.WorkspaceID, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	store := &sharedChoiceSecretStore{
		credentialChoiceSecretStore: &credentialChoiceSecretStore{value: "shared-value"},
		shared:                      shared,
	}
	svc.SetWorkspaceCredentialGrantDependencies(testWorkspaceOwner, credentialChoiceRepositoryReader{
		"repo-1": credentialChoiceRepository(a.WorkspaceID),
	}, store, testCredentialOwnerContext, testCredentialCreatorAccess)
	return svc, a, store
}

func TestSharedAvailableProjection(t *testing.T) {
	svc, a, store := sharedAutomationFixture(t)
	svc.SetSharedSecretEligibility(func(_ context.Context, _ *secrets.Secret, userID string) (bool, error) {
		return userID == "creator-1", nil
	})

	view, err := svc.GetAutomation(credentialIdentity("creator-1"), a.ID)
	require.NoError(t, err)
	require.Len(t, view.CredentialChoices, 1)
	require.Equal(t, CredentialChoiceSharedAvailable, view.CredentialChoices[0].State)
	require.False(t, view.CredentialChoices[0].CanGrant)

	store.shared.UsePolicy = secrets.UsePolicyOwner
	svc.SetSharedSecretEligibility(func(context.Context, *secrets.Secret, string) (bool, error) {
		return false, nil
	})
	ownerView, err := svc.GetAutomation(credentialIdentity("owner-1"), a.ID)
	require.NoError(t, err)
	require.Len(t, ownerView.CredentialChoices, 1)
	require.Equal(t, CredentialChoiceApproval, ownerView.CredentialChoices[0].State)
}

func TestGrantedSharedSecretRecordsUse(t *testing.T) {
	svc, a, store := sharedAutomationFixture(t)
	store.shared.UsePolicy = secrets.UsePolicyOwner
	svc.SetSharedSecretEligibility(func(context.Context, *secrets.Secret, string) (bool, error) {
		return false, nil
	})
	granted, err := svc.GrantWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, 0))
	require.NoError(t, err)
	require.Equal(t, CredentialChoiceGranted, granted.CredentialChoices[0].State)

	run := &AutomationRun{
		AutomationID: a.ID, TriggerType: TriggerTypeManual, TaskID: "task-grant",
		ProtectedCreatorUserID: "creator-1", Status: RunStatusTriggered,
	}
	require.NoError(t, svc.store.CreateRun(context.Background(), run))

	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	sharedStore, cleanup, err := secrets.Provide(svc.store.db, svc.store.db, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	require.NoError(t, sharedStore.CreateShared(context.Background(), &secrets.SecretWithValue{
		Secret: secrets.Secret{
			ID: "workspace-secret", Name: "Team key", Scope: secrets.ScopeWorkspace, WorkspaceID: a.WorkspaceID,
		},
		Value: "shared-value",
	}))
	recorder := secrets.NewService(sharedStore, nil)
	svc.SetSharedSecretUseRecorder(recorder.RecordGrantedSharedSecretUse)

	value, err := svc.ResolveAutomationCredentialBindingValue(
		credentialIdentity("creator-1"), "task-grant", a.ID, run.ID, "repo-1", "SERVICE_KEY",
	)
	require.NoError(t, err)
	require.Equal(t, "shared-value", value)
	uses, err := sharedStore.ListSharedSecretUses(context.Background(), "workspace-secret", a.WorkspaceID, 10)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "task-grant", uses[0].TaskID)
	require.Equal(t, run.ID, uses[0].AutomationRunID)
	require.Equal(t, "SERVICE_KEY", uses[0].EnvKey)
	require.Equal(t, "creator-1", uses[0].ActorUserID)
	require.True(t, uses[0].GrantAuthorized)

	svc.SetSharedSecretUseRecorder(func(context.Context, secrets.WorkspaceSecretUse, string, string) error {
		return errors.New("usage store unavailable")
	})
	_, err = svc.ResolveAutomationCredentialBindingValue(
		credentialIdentity("creator-1"), "task-grant", a.ID, run.ID, "repo-1", "SERVICE_KEY",
	)
	require.ErrorIs(t, err, ErrCredentialStorageUnavailable)
}

func TestSharedAvailableOverridesSavedGrantState(t *testing.T) {
	svc, a, store := sharedAutomationFixture(t)
	store.shared.UsePolicy = secrets.UsePolicyOwner
	svc.SetSharedSecretEligibility(func(context.Context, *secrets.Secret, string) (bool, error) {
		return false, nil
	})
	granted, err := svc.GrantWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, 0))
	require.NoError(t, err)
	_, err = svc.RevokeWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, granted.CredentialChoices[0].Revision))
	require.NoError(t, err)

	store.shared.UsePolicy = secrets.UsePolicyCollaborators
	svc.SetSharedSecretEligibility(func(context.Context, *secrets.Secret, string) (bool, error) {
		return true, nil
	})
	view, err := svc.GetAutomation(credentialIdentity("creator-1"), a.ID)
	require.NoError(t, err)
	require.Len(t, view.CredentialChoices, 1)
	require.Equal(t, CredentialChoiceSharedAvailable, view.CredentialChoices[0].State)
}

func TestSharedAvailableDoesNotBlockNormalTaskManualRun(t *testing.T) {
	a := &Automation{
		ID: "automation-normal", WorkspaceID: "workspace-1", CreatedByUserID: "creator-1",
		TaskMode: TaskModeNormalTask, Enabled: true,
		CredentialChoices: []CredentialChoiceProjection{{
			Kind: CredentialChoiceWorkspace, RepositoryID: "repo-1", Key: "SERVICE_KEY",
			State: CredentialChoiceSharedAvailable,
		}},
	}
	require.True(t, automationCanTriggerNow(credentialIdentity("creator-1"), a))
}

func TestGrantOnWorkspaceOwnedSecret(t *testing.T) {
	svc, a, store := sharedAutomationFixture(t)
	store.shared.UsePolicy = secrets.UsePolicyOwner
	svc.SetSharedSecretEligibility(func(context.Context, *secrets.Secret, string) (bool, error) {
		return false, nil
	})

	granted, err := svc.GrantWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, 0))
	require.NoError(t, err)
	require.Equal(t, CredentialChoiceGranted, granted.CredentialChoices[0].State)

	_, value, err := svc.ResolveAutomationCredentialChoice(credentialIdentity("creator-1"), a, "repo-1", "SERVICE_KEY")
	require.NoError(t, err)
	require.Equal(t, "shared-value", value)

	_, err = svc.RevokeWorkspaceSecret(credentialIdentity("owner-1"), a.ID, workspaceGrantRequest(a, granted.CredentialChoices[0].Revision))
	require.NoError(t, err)
	_, _, err = svc.ResolveAutomationCredentialChoice(credentialIdentity("creator-1"), a, "repo-1", "SERVICE_KEY")
	require.Error(t, err)
}
