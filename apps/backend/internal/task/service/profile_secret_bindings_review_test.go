package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type committedBindingRefreshFailure struct {
	*sqliterepo.Repository
	committed bool
}

func (r *committedBindingRefreshFailure) ListProfileSecretBindings(ctx context.Context, workspace string) ([]models.ProfileSecretBinding, error) {
	if r.committed {
		return nil, errors.New("catalog read failed after commit")
	}
	return r.Repository.ListProfileSecretBindings(ctx, workspace)
}

func (r *committedBindingRefreshFailure) PatchProfileSecretBindingsAuthorized(ctx context.Context, workspace string, patches []models.ProfileSecretBindingPatch, authorize func(context.Context) error) ([]models.ProfileSecretBinding, error) {
	rows, err := r.Repository.PatchProfileSecretBindingsAuthorized(ctx, workspace, patches, authorize)
	if err == nil {
		r.committed = true
	}
	return rows, err
}

func TestWorkspaceProfileBindingsCommittedAcknowledgement(t *testing.T) {
	f := newProfileBindingFixture(t)
	id := f.shared(t, "committed")
	f.service.workspaces = &committedBindingRefreshFailure{Repository: f.repository}
	ack, err := f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 0)})
	require.NoError(t, err, "a fallible view refresh must not reject an already committed write")
	require.Len(t, ack, 1, "acknowledgement covers only changed inputs")
	require.Equal(t, f.patch(0, "", 0).SlotID, ack[0].SlotID)
	require.Equal(t, id, ack[0].SecretID)
	require.Equal(t, int64(1), ack[0].Revision)
	stored, err := f.repository.GetProfileSecretBinding(f.owner, "slot-workspace", ack[0].SlotID)
	require.NoError(t, err)
	require.Equal(t, ack[0].Revision, stored.Revision)
	ack, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 1)})
	require.NoError(t, err)
	require.Equal(t, int64(1), ack[0].Revision, "unchanged retry does not mutate the binding")
}

func TestWorkspaceProfileBindingsCollaboratorAvailability(t *testing.T) {
	f := newProfileBindingFixture(t)
	id := f.shared(t, "availability")
	_, err := f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 0)})
	require.NoError(t, err)
	views, err := f.service.ListWorkspaceProfileSecretSlots(f.member, "slot-workspace")
	require.NoError(t, err)
	require.Equal(t, "bound", views[0].State)
	require.Empty(t, views[0].SecretID)
	require.NoError(t, f.secrets.DeleteWorkspaceSecret(f.owner, id, "slot-workspace", true))
	for _, ctx := range []context.Context{f.owner, f.member} {
		views, err = f.service.ListWorkspaceProfileSecretSlots(ctx, "slot-workspace")
		require.NoError(t, err)
		require.Equal(t, "unavailable", views[0].State)
		require.Empty(t, views[0].SecretID)
	}
}

func TestWorkspaceProfileBindingsUnavailableInputIsAtomicAndSafe(t *testing.T) {
	f := newProfileBindingFixture(t)
	id := f.shared(t, "available")
	_, err := f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 0), f.patch(1, "unavailable-private-id", 0)})
	require.ErrorIs(t, err, models.ErrInvalidProfileSecretBinding)
	var field *models.ProfileSecretBindingError
	require.ErrorAs(t, err, &field)
	require.Equal(t, f.patch(1, "", 0).SlotID, field.SlotID)
	require.NotContains(t, err.Error(), "unavailable-private-id")
	require.NotContains(t, err.Error(), id)
	rows, readErr := f.repository.ListProfileSecretBindings(f.owner, "slot-workspace")
	require.NoError(t, readErr)
	require.Empty(t, rows)
}

type bindingSecretReadFailure struct{ secrets.SecretStore }

func (bindingSecretReadFailure) GetBindableForWorkspace(context.Context, string, string) (*secrets.Secret, error) {
	return nil, errors.New("private credential storage diagnostic")
}

func TestWorkspaceProfileBindingsEligibilityStorageFailure(t *testing.T) {
	f := newProfileBindingFixture(t)
	id := f.shared(t, "storage")
	_, err := f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 0)})
	require.NoError(t, err)
	f.service.secretStore = bindingSecretReadFailure{SecretStore: f.service.secretStore}
	_, err = f.service.PatchWorkspaceProfileSecretBindings(f.owner, "slot-workspace", []models.ProfileSecretBindingPatch{f.patch(0, id, 1)})
	require.Error(t, err)
	require.NotErrorIs(t, err, models.ErrInvalidProfileSecretBinding, "storage faults must not be reported as rejected selections")
	_, err = f.service.ListWorkspaceProfileSecretSlots(f.member, "slot-workspace")
	require.Error(t, err, "a failed eligibility read cannot establish that a credential is unavailable")
}
