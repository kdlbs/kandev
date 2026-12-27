package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type localSSHJournalHandler struct{}

func (h *localSSHJournalHandler) handle(command, _ string) sshExecResult {
	if !strings.Contains(command, "agentctl-journals") {
		return sshExecResult{Stderr: "unexpected ssh command", ExitCode: 127}
	}
	output, err := exec.Command("sh", "-c", command).CombinedOutput()
	if err != nil {
		return sshExecResult{Stderr: string(output), ExitCode: 1}
	}
	return sshExecResult{Stdout: string(output)}
}

func sshContinuityFileHashes(t *testing.T, taskDir string) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	for _, name := range []string{"tracked.txt", "new-file.txt"} {
		content, err := os.ReadFile(filepath.Join(taskDir, name))
		require.NoError(t, err)
		sum := sha256.Sum256(content)
		hashes[name] = hex.EncodeToString(sum[:])
	}
	return hashes
}

func writeSSHDirtyFixture(t *testing.T) (string, map[string]string) {
	t.Helper()
	taskDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(taskDir, "tracked.txt"), []byte("modified tracked ssh file\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(taskDir, "new-file.txt"), []byte("untracked ssh work\n"), 0o644))
	return taskDir, sshContinuityFileHashes(t, taskDir)
}

func testRemoteContinuityStorageSSHRecovery(t *testing.T) {
	const (
		sessionID     = "session-ssh-continuity"
		taskID        = "task-ssh-continuity"
		executionID   = "execution-ssh-continuity"
		owner         = "session-ssh-continuity"
		incarnationID = "incarnation-ssh-continuity"
		streamID      = "incarnation-ssh-continuity:g2"
	)
	ctx := context.Background()
	taskDir, before := writeSSHDirtyFixture(t)
	server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
	request := &ExecutorCreateRequest{
		InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
		TaskEnvironmentID: "environment-ssh-continuity", DurableJournalOwnerID: owner,
		Metadata: map[string]interface{}{MetadataKeySSHRemoteTaskDir: taskDir},
	}
	require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
	expected := joinRemotePath(taskDir, ".kandev", "agentctl-journals", owner, "delivery.bbolt")
	require.Equal(t, expected, getMetadataString(request.Metadata, MetadataKeyDurableJournalPath))
	require.Equal(t, owner, getMetadataString(request.Metadata, MetadataKeyDurableJournalOwnerID))
	require.Equal(t, DeliveryRetentionJournaled, getMetadataString(request.Metadata, MetadataKeyDeliveryRetention))
	marker, err := os.ReadFile(filepath.Join(filepath.Dir(expected), ".owner"))
	require.NoError(t, err)
	require.Equal(t, owner+"\n", string(marker))
	createRequest := buildSSHCreateInstanceRequest(request, taskDir, "/remote/agentctl")
	require.Equal(t, expected, createRequest.DurableJournalPath)
	require.Equal(t, before, sshContinuityFileHashes(t, taskDir))

	stream := journal.Stream{
		SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 2,
		StreamID: streamID, HighWater: 3, FirstRetained: 1,
	}
	events := continuityReplayEvents(t, stream, 3, false)
	retained, err := journal.Open(journal.Config{Path: expected})
	require.NoError(t, err)
	_, err = retained.AppendBatch(ctx, events)
	require.NoError(t, err)
	require.NoError(t, retained.Close())
	// Stop may clear the runtime row while preserving the same session workspace.
	stopped := &ExecutorCreateRequest{SessionID: sessionID, DurableJournalOwnerID: owner, Metadata: map[string]interface{}{}}
	require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, stopped, SSHRemotePlatform{}))
	require.Equal(t, boolPtr(false), stopped.DurableJournalInitialize)
	require.NoFileExists(t, filepath.Join(filepath.Dir(expected), journal.InitializeMarkerName))
	journalBefore, err := os.ReadFile(expected)
	require.NoError(t, err)

	// Simulate a helper restart and host reboot with the same SSH task directory.
	rebooted := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
	reconnect := *request
	reconnect.Metadata = cloneSSHMetadata(request.Metadata)
	require.NoError(t, prepareSSHJournalStorage(ctx, rebooted.dial(t), taskDir, &reconnect, SSHRemotePlatform{}))
	require.Equal(t, expected, getMetadataString(reconnect.Metadata, MetadataKeyDurableJournalPath))
	journalAfter, err := os.ReadFile(expected)
	require.NoError(t, err)
	require.Equal(t, journalBefore, journalAfter, "replacement must reopen the retained SSH journal in place")
	reopened, err := journal.Open(journal.Config{Path: expected})
	require.NoError(t, err)
	replayed, _, err := reopened.Replay(ctx, streamID, 0, 10)
	require.NoError(t, err)
	require.Len(t, replayed, 3)
	for index, event := range replayed {
		require.EqualValues(t, index+1, event.Sequence)
	}
	require.NoError(t, reopened.Close())
	require.Equal(t, before, sshContinuityFileHashes(t, taskDir), "dirty files must match after SSH replacement")

	// Recovery must verify the same retained journal identity before adoption.
	require.NoError(t, verifySSHJournalBinding(ctx, rebooted.dial(t), reconnect.Metadata, taskDir, SSHRemotePlatform{}))
}

func testRemoteContinuityStorageSSHFailure(t *testing.T) {
	ctx := context.Background()
	t.Run("foreign-directory-owner", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-foreign", TaskID: "task-ssh-foreign", SessionID: "session-ssh-foreign",
			DurableJournalOwnerID: "session-ssh-foreign", Metadata: map[string]interface{}{},
		}
		require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
		expected := getMetadataString(request.Metadata, MetadataKeyDurableJournalPath)
		require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(expected), ".owner"), []byte("foreign-owner\n"), 0o600))
		require.NoError(t, os.WriteFile(expected, []byte("legacy data"), 0o600))
		metadataBefore := cloneSSHMetadata(request.Metadata)
		replacement := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		err := verifySSHJournalBinding(ctx, replacement.dial(t), metadataBefore, taskDir, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		err = prepareSSHJournalStorage(ctx, replacement.dial(t), taskDir, request, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		require.Equal(t, metadataBefore, request.Metadata, "foreign rejection must retain the original binding")
		content, readErr := os.ReadFile(expected)
		require.NoError(t, readErr)
		require.Equal(t, []byte("legacy data"), content, "foreign owner data must not be cleaned or modified")
	})
	t.Run("missing-expected-state", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-missing", TaskID: "task-ssh-missing", SessionID: "session-ssh-missing",
			DurableJournalOwnerID: "session-ssh-missing", Metadata: map[string]interface{}{},
		}
		require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
		expected := getMetadataString(request.Metadata, MetadataKeyDurableJournalPath)
		require.NoError(t, os.RemoveAll(filepath.Dir(expected)))
		replacement := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		err := prepareSSHJournalStorage(ctx, replacement.dial(t), taskDir, request, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		_, statErr := os.Stat(expected)
		require.ErrorIs(t, statErr, os.ErrNotExist, "missing expected state must not be initialized over")
		require.Equal(t, expected, getMetadataString(request.Metadata, MetadataKeyDurableJournalPath))
	})
	t.Run("truncated-retained-journal", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-truncated", TaskID: "task-ssh-truncated", SessionID: "session-ssh-truncated",
			DurableJournalOwnerID: "session-ssh-truncated", Metadata: map[string]interface{}{},
		}
		require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
		expected := getMetadataString(request.Metadata, MetadataKeyDurableJournalPath)
		retained, err := journal.Open(journal.Config{Path: expected})
		require.NoError(t, err)
		require.NoError(t, retained.Close())
		require.NoError(t, os.Truncate(expected, 0))
		replacement := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		err = prepareSSHJournalStorage(ctx, replacement.dial(t), taskDir, request, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		info, statErr := os.Stat(expected)
		require.NoError(t, statErr)
		require.Zero(t, info.Size(), "reconnect must not initialize over a truncated retained journal")
		require.Equal(t, expected, getMetadataString(request.Metadata, MetadataKeyDurableJournalPath))
	})
	t.Run("retained-journal-removed-after-preflight", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-disappeared", TaskID: "task-ssh-disappeared", SessionID: "session-ssh-disappeared",
			DurableJournalOwnerID: "session-ssh-disappeared", Metadata: map[string]interface{}{},
		}
		require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
		expected := getMetadataString(request.Metadata, MetadataKeyDurableJournalPath)
		retained, err := journal.Open(journal.Config{Path: expected})
		require.NoError(t, err)
		require.NoError(t, retained.Close())
		replacement := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		require.NoError(t, prepareSSHJournalStorage(ctx, replacement.dial(t), taskDir, request, SSHRemotePlatform{}))
		require.NoError(t, os.Remove(expected))

		opened, openErr := journal.Open(journal.Config{Path: expected})
		require.ErrorIs(t, openErr, journal.ErrJournalCorrupt)
		require.Nil(t, opened)
		_, statErr := os.Stat(expected)
		require.ErrorIs(t, statErr, os.ErrNotExist, "disappeared retained SSH journal must not be reinitialized")
	})
	t.Run("retained-journal-directory-removed-after-preflight", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-directory-gone", TaskID: "task-ssh-directory-gone", SessionID: "session-ssh-directory-gone",
			DurableJournalOwnerID: "session-ssh-directory-gone", Metadata: map[string]interface{}{},
		}
		require.NoError(t, prepareSSHJournalStorage(ctx, server.dial(t), taskDir, request, SSHRemotePlatform{}))
		expected := getMetadataString(request.Metadata, MetadataKeyDurableJournalPath)
		retained, err := journal.Open(journal.Config{Path: expected})
		require.NoError(t, err)
		require.NoError(t, retained.Close())
		replacement := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		require.NoError(t, prepareSSHJournalStorage(ctx, replacement.dial(t), taskDir, request, SSHRemotePlatform{}))
		require.NoError(t, os.RemoveAll(filepath.Dir(expected)))

		opened, openErr := journal.Open(journal.Config{Path: expected})
		require.ErrorIs(t, openErr, journal.ErrJournalCorrupt)
		require.Nil(t, opened)
		_, statErr := os.Stat(expected)
		require.ErrorIs(t, statErr, os.ErrNotExist, "disappeared retained SSH directory must not be reinitialized")
	})
	t.Run("unsafe-owner-path", func(t *testing.T) {
		request := &ExecutorCreateRequest{DurableJournalOwnerID: "../foreign"}
		_, err := sshJournalPath("/remote/task", request.DurableJournalOwnerID, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		require.Empty(t, buildSSHCreateInstanceRequest(request, "/remote/task", "/bin/agentctl").DurableJournalPath)
	})
}

func TestRemoteContinuityStorageSSHRequiresRecordedJournalForPreviousExecution(t *testing.T) {
	t.Run("missing promised binding fails closed", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-missing-binding", TaskID: "task-ssh-missing-binding",
			SessionID: "session-ssh-missing-binding", PreviousExecutionID: "previous-execution",
			DurableJournalOwnerID: "session-ssh-missing-binding",
			Metadata: map[string]interface{}{
				MetadataKeySSHRemoteTaskDir:  taskDir,
				MetadataKeyDeliveryRetention: DeliveryRetentionJournaled,
			},
		}

		err := prepareSSHJournalStorage(context.Background(), server.dial(t), taskDir, request, SSHRemotePlatform{})
		require.ErrorIs(t, err, errSSHJournalUnavailable)
		require.ErrorIs(t, verifySSHJournalBinding(
			context.Background(), nil, request.Metadata, taskDir, SSHRemotePlatform{},
		), errSSHJournalUnavailable)
		require.Empty(t, getMetadataString(request.Metadata, MetadataKeyDurableJournalPath))
		require.Empty(t, buildSSHCreateInstanceRequest(request, taskDir, "/remote/agentctl").DurableJournalPath)
		_, statErr := os.Stat(filepath.Join(taskDir, ".kandev", "agentctl-journals", request.DurableJournalOwnerID))
		require.ErrorIs(t, statErr, os.ErrNotExist, "missing binding must not create a fresh journal owner")
	})

	t.Run("legacy owner without journal promise stays limited", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-legacy-owner", PreviousExecutionID: "previous-execution",
			DurableJournalOwnerID: "session-ssh-legacy-owner",
			Metadata:              map[string]interface{}{MetadataKeySSHRemoteTaskDir: taskDir},
		}
		err := prepareSSHJournalStorage(context.Background(), server.dial(t), taskDir, request, SSHRemotePlatform{})
		require.NoError(t, err)
		require.Equal(t, DeliveryRetentionLimited, getMetadataString(request.Metadata, MetadataKeyDeliveryRetention))
		require.Empty(t, getMetadataString(request.Metadata, MetadataKeyDurableJournalPath))
		require.Empty(t, buildSSHCreateInstanceRequest(request, taskDir, "/remote/agentctl").DurableJournalPath)
		_, statErr := os.Stat(filepath.Join(taskDir, ".kandev", "agentctl-journals", request.DurableJournalOwnerID))
		require.ErrorIs(t, statErr, os.ErrNotExist, "legacy metadata must not create a fresh journal owner")
	})

	t.Run("fresh owner remains journaled", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		server := newFakeSSHServer(t, (&localSSHJournalHandler{}).handle)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-fresh-binding", TaskID: "task-ssh-fresh-binding",
			SessionID: "session-ssh-fresh-binding", DurableJournalOwnerID: "session-ssh-fresh-binding",
			Metadata: map[string]interface{}{MetadataKeySSHRemoteTaskDir: taskDir},
		}

		err := prepareSSHJournalStorage(context.Background(), server.dial(t), taskDir, request, SSHRemotePlatform{})
		require.NoError(t, err)
		createRequest := buildSSHCreateInstanceRequest(request, taskDir, "/remote/agentctl")
		require.NotEmpty(t, createRequest.DurableJournalPath)
		require.NotNil(t, createRequest.DurableJournalInitialize)
		require.True(t, *createRequest.DurableJournalInitialize)
	})

	t.Run("legacy ownerless execution stays limited", func(t *testing.T) {
		taskDir, _ := writeSSHDirtyFixture(t)
		request := &ExecutorCreateRequest{
			InstanceID: "execution-ssh-legacy", PreviousExecutionID: "previous-execution",
			Metadata: map[string]interface{}{MetadataKeySSHRemoteTaskDir: taskDir},
		}
		err := prepareSSHJournalStorage(context.Background(), nil, taskDir, request, SSHRemotePlatform{})
		require.NoError(t, err)
		require.Equal(t, DeliveryRetentionLimited, getMetadataString(request.Metadata, MetadataKeyDeliveryRetention))
		require.Empty(t, buildSSHCreateInstanceRequest(request, taskDir, "/remote/agentctl").DurableJournalPath)
	})
}

func kubernetesContinuityRequest(mode kubeexecutor.WorkspaceMode, layout kubeexecutor.StorageLayout, owner string) *ExecutorCreateRequest {
	request := validKubernetesCreateRequest()
	request.DurableJournalOwnerID = owner
	request.Metadata[MetadataKeyKubernetesStorageLayout] = string(layout)
	switch mode {
	case kubeexecutor.WorkspaceModeManagedPVC:
		setManagedKubernetesWorkspace(request)
	case kubeexecutor.WorkspaceModeExistingClaim:
		request.Metadata[MetadataKeyKubernetesWorkspaceMode] = string(kubeexecutor.WorkspaceModeExistingClaim)
		request.Metadata[MetadataKeyKubernetesWorkspaceClaimName] = "existing-work-claim"
	case kubeexecutor.WorkspaceModeEmptyDir:
		request.Metadata[MetadataKeyKubernetesWorkspaceMode] = string(kubeexecutor.WorkspaceModeEmptyDir)
	}
	return request
}

func testRemoteContinuityStorageKubernetesRecovery(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   kubeexecutor.WorkspaceMode
		layout kubeexecutor.StorageLayout
		path   string
	}{
		{
			name: "managed PVC split layout", mode: kubeexecutor.WorkspaceModeManagedPVC,
			layout: kubeexecutor.StorageLayoutSplitV1,
			path:   "/var/lib/kandev/agentctl-journals/session-k8s-owner/delivery.bbolt",
		},
		{
			name: "managed PVC legacy layout", mode: kubeexecutor.WorkspaceModeManagedPVC,
			layout: kubeexecutor.StorageLayoutLegacy,
			path:   "/workspace/.kandev/agentctl-journals/session-k8s-owner/delivery.bbolt",
		},
		{
			name: "existing claim legacy layout", mode: kubeexecutor.WorkspaceModeExistingClaim,
			layout: kubeexecutor.StorageLayoutLegacy,
			path:   "/workspace/.kandev/agentctl-journals/session-k8s-owner/delivery.bbolt",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := "session-k8s-owner"
			var fixture *kubernetesRecoveryFixture
			if tc.mode == kubeexecutor.WorkspaceModeManagedPVC {
				fixture = newKubernetesRecoveryFixture(t, true, func(req *ExecutorCreateRequest) {
					req.DurableJournalOwnerID = owner
					req.Metadata[MetadataKeyKubernetesStorageLayout] = string(tc.layout)
				})
			} else {
				fixture = newKubernetesExistingClaimFixture(t, tc.layout, owner)
			}
			created := fixture.created
			require.Equal(t, tc.path, getMetadataString(created.Metadata, MetadataKeyDurableJournalPath))
			require.Equal(t, owner, getMetadataString(created.Metadata, MetadataKeyDurableJournalOwnerID))
			require.Equal(t, DeliveryRetentionJournaled, getMetadataString(created.Metadata, MetadataKeyDeliveryRetention))
			require.NotEmpty(t, getMetadataString(created.Metadata, MetadataKeyKubernetesPVCUID))
			require.Equal(t, tc.layout, kubeexecutor.StorageLayout(getMetadataString(created.Metadata, MetadataKeyKubernetesStorageLayout)))
			applyPath := buildReconnectCreateInstanceRequest(
				&ExecutorCreateRequest{
					InstanceID: created.InstanceID, TaskID: created.TaskID, SessionID: created.SessionID,
					DurableJournalOwnerID: owner,
					Metadata:              cloneKubernetesMetadata(created.Metadata),
				}, created.InstanceID,
			)
			applyKubernetesDurableJournalPath(applyPath, &ExecutorCreateRequest{
				DurableJournalOwnerID: owner, Metadata: cloneKubernetesMetadata(created.Metadata),
			})
			require.Equal(t, tc.path, applyPath.DurableJournalPath)

			instances, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			require.Len(t, instances, 1)
			require.Empty(t, outcomes)
			got := instances[0]
			require.Equal(t, tc.path, getMetadataString(got.Metadata, MetadataKeyDurableJournalPath))
			require.Equal(t, owner, getMetadataString(got.Metadata, MetadataKeyDurableJournalOwnerID))
			require.Equal(t, DeliveryRetentionJournaled, getMetadataString(got.Metadata, MetadataKeyDeliveryRetention))
			require.Equal(t, created.Metadata[MetadataKeyKubernetesPVCUID], got.Metadata[MetadataKeyKubernetesPVCUID])
			require.Equal(t, 1, fixture.resources.createdPodsCount())
			if tc.mode == kubeexecutor.WorkspaceModeManagedPVC {
				require.Equal(t, 1, fixture.resources.createdPVCsCount())
			} else {
				require.Zero(t, fixture.resources.createdPVCsCount(), "existing claim must be reused, not created")
			}
			require.Empty(t, fixture.resources.deletedPods)
			require.Empty(t, fixture.resources.deletedPVCs)
			got.DiscardRecovery()
		})
	}
}

func TestRemoteContinuityStorageKubernetesFreshJournalInitialization(t *testing.T) {
	for _, tc := range []struct {
		name           string
		retained       bool
		wantInitialize bool
	}{
		{name: "fresh PVC owner", wantInitialize: true},
		{name: "retained PVC owner", retained: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := kubernetesContinuityRequest(
				kubeexecutor.WorkspaceModeExistingClaim,
				kubeexecutor.StorageLayoutLegacy,
				"session-k8s-initialize",
			)
			if tc.retained {
				request.Metadata[MetadataKeyDurableJournalPath] =
					"/workspace/.kandev/agentctl-journals/session-k8s-initialize/delivery.bbolt"
				request.Metadata[MetadataKeyDurableJournalOwnerID] = request.DurableJournalOwnerID
				request.Metadata[MetadataKeyDeliveryRetention] = DeliveryRetentionJournaled
			}
			executorConfig, err := kubernetesExecutorConfigFromMetadata(request.Metadata)
			require.NoError(t, err)
			profile, err := kubernetesProfileConfigFromMetadata(request.Metadata)
			require.NoError(t, err)
			launch, err := newKubernetesFreshLaunch(nil, nil, request, executorConfig, profile)
			require.NoError(t, err)
			var checkpointMetadata map[string]interface{}
			request.CheckpointRuntimeInventory = func(_ context.Context, metadata map[string]interface{}) error {
				checkpointMetadata = cloneKubernetesMetadata(metadata)
				return nil
			}
			require.NoError(t, launch.checkpoint(
				context.Background(), KubernetesInventoryStatePVCAdmitted, nil, nil, true, 0,
			))
			expectedPath := "/workspace/.kandev/agentctl-journals/session-k8s-initialize/delivery.bbolt"
			require.Equal(t, expectedPath, getMetadataString(checkpointMetadata, MetadataKeyDurableJournalPath))
			createRequest := buildReconnectCreateInstanceRequest(request, request.InstanceID)
			applyKubernetesDurableJournalPathWithInitialize(
				createRequest, request, launch.durableJournalInitialize,
			)
			require.Equal(t, expectedPath, createRequest.DurableJournalPath)
			require.NotNil(t, createRequest.DurableJournalInitialize)
			require.Equal(t, tc.wantInitialize, *createRequest.DurableJournalInitialize)
		})
	}
}

func newKubernetesExistingClaimFixture(
	t *testing.T,
	layout kubeexecutor.StorageLayout,
	owner string,
) *kubernetesRecoveryFixture {
	t.Helper()
	fixture := &kubernetesRecoveryFixture{
		servers:   newKubernetesRecoveryAgentctlServers(t),
		resources: &fakeKubernetesResources{},
	}
	existing := &corev1.PersistentVolumeClaim{}
	existing.Name = "existing-work-claim"
	existing.Namespace = "kandev-agents"
	existing.UID = "existing-claim-uid"
	existing.Labels = map[string]string{}
	fixture.resources.pvc = existing
	initialExecs := &recordingKubernetesExec{}
	initial := newFakeKubernetesExecutor(t, fixture.resources, initialExecs, map[uint16]uint16{
		uint16(kubeexecutor.DefaultAgentctlPort): fixture.servers.controlPort(t),
		41001:                                    fixture.servers.instancePort(t),
	})
	request := kubernetesContinuityRequest(kubeexecutor.WorkspaceModeExistingClaim, layout, owner)
	created, err := initial.CreateInstance(context.Background(), request)
	require.NoError(t, err)
	fixture.created = created
	persistedMetadata := cloneKubernetesMetadata(request.Metadata)
	for key, value := range created.Metadata {
		persistedMetadata[key] = value
	}
	fixture.secretStore = newInMemorySecretStore()
	controlSecretID := kubernetesRuntimeSecretID(
		getMetadataString(persistedMetadata, MetadataKeyKubernetesResourceInstanceID), runtimeAuthKind,
	)
	require.NoError(t, fixture.secretStore.Create(context.Background(), &secrets.SecretWithValue{
		Secret: secrets.Secret{ID: controlSecretID, Name: controlSecretID}, Value: created.AuthToken,
	}))
	if created.Metadata == nil {
		created.Metadata = make(map[string]interface{})
	}
	created.Metadata[MetadataKeyAuthTokenSecret] = controlSecretID
	persistedMetadata[MetadataKeyAuthTokenSecret] = controlSecretID
	fixture.servers.reset()
	fixture.row = &models.ExecutorRunning{
		ID: "inventory-existing", AgentExecutionID: created.InstanceID,
		ExecutorID: getMetadataString(persistedMetadata, MetadataKeyKubernetesResourceExecutorID),
		SessionID:  created.SessionID, TaskID: created.TaskID,
		Runtime: agentruntime.RuntimeKubernetes, TransientAuthToken: created.AuthToken,
		TransientBootstrapNonce: created.BootstrapNonce, Metadata: persistedMetadata,
	}
	fixture.recoveryExecs = &recordingKubernetesExec{}
	fixture.forwards = &recordingKubernetesForwarder{localPorts: map[uint16]uint16{
		uint16(kubeexecutor.DefaultAgentctlPort): fixture.servers.controlPort(t),
		41001:                                    fixture.servers.instancePort(t),
	}}
	fixture.executor = newFakeKubernetesExecutorWithForwarder(fixture.resources, fixture.recoveryExecs, fixture.forwards)
	fixture.executor.secretStore = fixture.secretStore
	t.Cleanup(func() { _ = fixture.executor.Close() })
	return fixture
}

func testRemoteContinuityStorageKubernetesFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   kubeexecutor.WorkspaceMode
		layout kubeexecutor.StorageLayout
	}{
		{name: "managed PVC UID substitution", mode: kubeexecutor.WorkspaceModeManagedPVC, layout: kubeexecutor.StorageLayoutSplitV1},
		{name: "existing claim UID substitution", mode: kubeexecutor.WorkspaceModeExistingClaim, layout: kubeexecutor.StorageLayoutLegacy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner := "session-k8s-failure"
			var fixture *kubernetesRecoveryFixture
			if tc.mode == kubeexecutor.WorkspaceModeManagedPVC {
				fixture = newKubernetesRecoveryFixture(t, true, func(req *ExecutorCreateRequest) {
					req.DurableJournalOwnerID = owner
					req.Metadata[MetadataKeyKubernetesStorageLayout] = string(tc.layout)
				})
			} else {
				fixture = newKubernetesExistingClaimFixture(t, tc.layout, owner)
			}
			originalBinding := cloneKubernetesMetadata(fixture.row.Metadata)
			fixture.resources.mu.Lock()
			fixture.resources.pvc.UID = "substituted-claim-uid"
			fixture.resources.pvc.Labels["kandev.ai/session-id"] = "foreign-session"
			fixture.resources.mu.Unlock()
			instances, outcomes := recoverKubernetesCandidates(t, fixture.executor, context.Background(), fixture.row)
			require.Empty(t, instances)
			require.Equal(t, RecoveryOutcomeUnknown, outcomes[fixture.row.SessionID])
			require.Equal(t, originalBinding, fixture.row.Metadata, "failed adoption must retain the original binding")
			require.Empty(t, fixture.resources.deletedPods)
			require.Empty(t, fixture.resources.deletedPVCs)
			require.Equal(t, 1, fixture.resources.createdPodsCount())
			require.Zero(t, fixture.servers.instanceCreateCalls())
		})
	}
}

func testRemoteContinuityStorageKubernetesEphemeral(t *testing.T) {
	request := validKubernetesCreateRequest()
	request.Metadata[MetadataKeyKubernetesStorageLayout] = string(kubeexecutor.StorageLayoutLegacy)
	require.Error(t, validateKubernetesJournalRequest(&ExecutorCreateRequest{
		DurableJournalOwnerID: "owner-1",
		Metadata: map[string]interface{}{
			MetadataKeyKubernetesWorkspaceMode: string(kubeexecutor.WorkspaceModeEmptyDir),
			MetadataKeyKubernetesStorageLayout: string(kubeexecutor.StorageLayoutLegacy),
			MetadataKeyDeliveryRetention:       DeliveryRetentionJournaled,
			MetadataKeyDurableJournalPath:      "/workspace/.kandev/agentctl-journals/owner-1/delivery.bbolt",
		},
	}), "ephemeral Kubernetes storage cannot advertise a durable journal")
	resources := &fakeKubernetesResources{}
	controlPort := startKubernetesAgentctlServerWithToken(t, true, 41001, "initial-token")
	instancePort := startKubernetesAgentctlServer(t, false, 0)
	executor := newFakeKubernetesExecutor(t, resources, &recordingKubernetesExec{}, map[uint16]uint16{
		uint16(kubeexecutor.DefaultAgentctlPort): controlPort,
		41001:                                    instancePort,
	})
	created, err := executor.CreateInstance(context.Background(), request)
	require.NoError(t, err)
	require.Equal(t, DeliveryRetentionLimited, getMetadataString(created.Metadata, MetadataKeyDeliveryRetention))
	require.Empty(t, getMetadataString(created.Metadata, MetadataKeyDurableJournalPath))
	require.Empty(t, getMetadataString(created.Metadata, MetadataKeyDurableJournalOwnerID))
	createRequest := buildReconnectCreateInstanceRequest(request, created.InstanceID)
	applyKubernetesDurableJournalPath(createRequest, request)
	require.Empty(t, createRequest.DurableJournalPath)
	// A missing ephemeral pod cannot be replaced with a recovered workspace.
	resources.mu.Lock()
	resources.pod = nil
	resources.mu.Unlock()
	resume := kubernetesReconnectRequest(created)
	resume.DurableJournalOwnerID = "owner-1"
	_, err = executor.CreateInstance(context.Background(), resume)
	require.Error(t, err)
	require.Empty(t, resources.deletedPVCs)
	require.Empty(t, resources.deletedPods)
}

func TestRemoteContinuityStorageKubernetesInventoryDoesNotShareJournal(t *testing.T) {
	metadata := map[string]interface{}{MetadataKeyKubernetesPodName: "shared", MetadataKeyDurableJournalPath: "private", MetadataKeyDurableJournalOwnerID: "session", MetadataKeyDeliveryRetention: DeliveryRetentionJournaled}
	require.Equal(t, map[string]interface{}{MetadataKeyKubernetesPodName: "shared"}, kubernetesEnvironmentInventoryMetadata(metadata))
	require.Equal(t, "private", metadata[MetadataKeyDurableJournalPath])
}

func TestRemoteContinuityStorageKubernetesSharedJournalAfterSuspension(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	pod := &corev1.Pod{}
	pod.Name = "sandbox"
	pod.Namespace = "tasks"
	streams := &recordingKubernetesExec{execFunc: func(ctx context.Context, r kubeexecutor.ExecRequest) error {
		require.Equal(t, pod.Name, r.Pod)
		require.Equal(t, "worker", r.Container)
		args := append([]string(nil), r.Command...)
		args[len(args)-1] = filepath.Join(root, args[len(args)-1])
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdout = r.Stdout
		return cmd.Run()
	}}
	attach := func(owner string) string {
		req := kubernetesContinuityRequest(kubeexecutor.WorkspaceModeManagedPVC, kubeexecutor.StorageLayoutLegacy, owner)
		req.SessionID = owner
		ctl := &sharedKubernetesControlStub{}
		_, _, err := getOrCreateSharedKubernetesInstance(ctx, ctl, req, "helper", func() error {
			return prepareSharedKubernetesJournal(ctx, streams, req, pod, "worker")
		})
		require.NoError(t, err)
		create := ctl.createRequest
		require.NotNil(t, create.DurableJournalInitialize)
		local := filepath.Join(root, create.DurableJournalPath)
		if *create.DurableJournalInitialize {
			require.NoError(t, journal.PrepareFreshOwner(local))
		}
		db, err := journal.Open(journal.Config{Path: local, ExistingOnly: !*create.DurableJournalInitialize})
		require.NoError(t, err)
		require.NoError(t, db.Close())
		return local
	}
	pendingPath := filepath.Join(root, "/workspace/.kandev/agentctl-journals/pending/delivery.bbolt")
	require.NoError(t, journal.PrepareFreshOwner(pendingPath))
	require.Equal(t, pendingPath, attach("pending"), "resume fresh initialization after controller loss")
	first := attach("first")
	sibling := attach("sibling")
	require.NotEqual(t, first, sibling)
	require.Equal(t, sibling, attach("sibling"))
	require.Equal(t, first, attach("first"))
}
