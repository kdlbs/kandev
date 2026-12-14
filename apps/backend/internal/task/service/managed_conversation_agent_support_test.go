package service

import (
	"context"
	"testing"

	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/pluginsdk"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func countManagedAdmissionRows(t *testing.T, repo *sqliterepo.Repository) (tasks, sessions int) {
	t.Helper()
	require.NoError(t, repo.DB().QueryRow(`SELECT count(*) FROM tasks`).Scan(&tasks))
	require.NoError(t, repo.DB().QueryRow(`SELECT count(*) FROM task_sessions`).Scan(&sessions))
	return tasks, sessions
}

// @covers AC-AGENTS-MANAGED-TOOL-POLICY-002.4
func TestEnsureManagedRejectsUnsupportedAgent(t *testing.T) {
	services, repos, _ := managedAdmissionPair(t)
	profiles := newACFakeProfileRepo()
	profiles.markUnsupported("unsupported-profile")
	services[0].profile = profiles
	eventer := &acFakeEventBus{}
	services[0].eventer = eventer

	spec := managedAdmissionSpec()
	spec.AgentProfileID = "unsupported-profile"

	descriptor, outcome, err := services[0].EnsureManaged(
		context.Background(), "plugin", "installation", spec, "operation", "payload-digest",
	)
	require.ErrorIs(t, err, ErrManagedAgentUnsupported)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Empty(t, descriptor)
	require.Empty(t, outcome)
	require.Empty(t, eventer.getPublished())

	tasks, sessions := countManagedAdmissionRows(t, repos[0])
	require.Zero(t, tasks)
	require.Zero(t, sessions)
}

// @covers AC-AGENTS-MANAGED-TOOL-POLICY-002.4
func TestManagedInputRejectsUnsupportedAgent(t *testing.T) {
	profiles := newACFakeProfileRepo()
	target := newManagedInputTestTargetWithProfile(t, profiles)
	profiles.markUnsupported("profile-1")
	ctx := context.Background()
	digest := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

	_, _, err := target.service.EnqueueManagedInput(ctx, "install-1", "input-unsupported",
		managedInputEnqueueRequest("must not be stored", "unsupported-occurrence"), "enqueue-op", "enqueue-digest")
	require.ErrorIs(t, err, ErrManagedAgentUnsupported)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	_, err = target.queueRepo.ResolveSessionIdentity(ctx, target.descriptor.TaskID, target.descriptor.SessionID)
	require.NoError(t, err)
	stored, err := target.storage.ListManagedInputs(ctx, target.identity)
	require.NoError(t, err)
	require.Empty(t, stored)

	dispatch := pluginsdk.ManagedAgentConversationDispatch{
		RequestID: "dispatch-request", IdempotencyKey: "dispatch-idem",
		WorkspaceID: "ws-1", InstanceKey: "coordinator", ExpectedConversationRevision: target.descriptor.Revision,
		ApprovalRevision: 3, ManifestDigest: digest, OccurrenceKey: "immediate-unsupported",
		Origin: pluginsdk.ManagedAgentInputAutomation, Payload: "Run now",
	}
	dispatchStatus, _, err := target.service.DispatchManagedInput(
		ctx, "install-1", dispatch, "dispatch-op", "dispatch-digest",
	)
	require.ErrorIs(t, err, ErrManagedAgentUnsupported)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Empty(t, dispatchStatus)
	require.Zero(t, target.deps.dispatcher.callCount(), "unsupported dispatch must not reach delivery")

	stored, err = target.storage.ListManagedInputs(ctx, target.identity)
	require.NoError(t, err)
	require.Empty(t, stored)
}

// @covers AC-AGENTS-MANAGED-TOOL-POLICY-002.4
func TestManagedAgentSupportAllowsSupportedProfile(t *testing.T) {
	profiles := newACFakeProfileRepo()
	target := newManagedInputTestTargetWithProfile(t, profiles)
	ctx := context.Background()

	receipt, replayed, err := target.service.EnqueueManagedInput(ctx, "install-1", "input-supported",
		managedInputEnqueueRequest("supported input", "supported-occurrence"), "enqueue-op", "enqueue-digest")
	require.NoError(t, err)
	require.False(t, replayed)
	require.Equal(t, pluginsdk.ManagedAgentInputAccepted, receipt.State)
	require.Equal(t, "supported input", receipt.Payload)
	awaitManagedInputNotifications(t, target.notifies, 1)
}
