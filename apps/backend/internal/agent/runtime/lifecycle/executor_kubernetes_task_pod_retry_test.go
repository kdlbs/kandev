package lifecycle

import (
	"context"
	"errors"
	"testing"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestKubernetesTaskPodRetryAfterConfirmedFirstLaunchRollback(t *testing.T) {
	f := newTaskPodFixture(t)
	resolveBinary := f.runtime.resolveBinary
	f.runtime.resolveBinary = func(context.Context, *ExecutorCreateRequest, kubeexecutor.Platform) ([]byte, error) {
		return nil, errors.New("injected bootstrap preparation failure")
	}
	_, err := f.runtime.CreateInstance(context.Background(), taskPodRequest(1))
	require.ErrorContains(t, err, "injected bootstrap preparation failure")
	require.Len(t, f.resources.deletedPods, 1)
	require.Len(t, f.resources.deletedPVCs, 1)
	record, err := f.repo.GetKubernetesEnvironment(context.Background(), "environment-1")
	require.NoError(t, err)
	require.Empty(t, record.Metadata)

	f.runtime.resolveBinary = resolveBinary
	_, err = f.runtime.CreateInstance(context.Background(), taskPodRequest(1))
	require.NoError(t, err, "confirmed rollback must leave no retained inventory that blocks a fresh retry")
}

func TestKubernetesTaskPodFailedRollbackKeepsProvisionalInventory(t *testing.T) {
	f := newTaskPodFixture(t)
	f.resources.deletePodErr = errors.New("injected Pod delete denial")
	f.runtime.resolveBinary = func(context.Context, *ExecutorCreateRequest, kubeexecutor.Platform) ([]byte, error) {
		return nil, errors.New("injected bootstrap preparation failure")
	}
	_, err := f.runtime.CreateInstance(context.Background(), taskPodRequest(1))
	require.ErrorContains(t, err, "injected Pod delete denial")

	record, err := f.repo.GetKubernetesEnvironment(context.Background(), "environment-1")
	require.NoError(t, err)
	require.NotEmpty(t, record.Metadata, "unconfirmed cleanup must keep its exact resource inventory")
	_, err = f.runtime.CreateInstance(context.Background(), taskPodRequest(1))
	require.ErrorContains(t, err, "retained Kubernetes control credentials are missing")
}

func TestKubernetesTaskPodResetDeletesRecordedResourcesWithoutControlSecrets(t *testing.T) {
	f := newTaskPodFixture(t)
	f.resources.deletePodErr = errors.New("injected Pod delete denial")
	f.runtime.resolveBinary = func(context.Context, *ExecutorCreateRequest, kubeexecutor.Platform) ([]byte, error) {
		return nil, errors.New("injected bootstrap preparation failure")
	}
	_, err := f.runtime.CreateInstance(context.Background(), taskPodRequest(1))
	require.ErrorContains(t, err, "injected Pod delete denial")
	f.resources.deletePodErr = nil

	env, err := f.repo.GetTaskEnvironment(context.Background(), "environment-1")
	require.NoError(t, err)
	require.NoError(t, f.manager.DestroyKubernetesEnvironment(context.Background(), env))
	require.Len(t, f.resources.deletedPods, 1)
	require.Len(t, f.resources.deletedPVCs, 1)
	_, err = f.repo.GetKubernetesEnvironment(context.Background(), env.ID)
	require.ErrorIs(t, err, models.ErrKubernetesEnvironmentNotFound)
}

func TestKubernetesTaskPodInventoryReleaseSkipsRetainedWorkspace(t *testing.T) {
	f := newTaskPodFixture(t)
	req := taskPodRequest(1)
	req.Metadata[MetadataKeyKubernetesWorkspaceMode] = string(kubeexecutor.WorkspaceModeExistingClaim)
	record := &models.KubernetesEnvironment{EnvironmentID: "environment-1", TaskID: "task-1", OwnershipGeneration: 1}
	f.runtime.installProvisionalEnvironmentInventoryRelease(req, record)
	require.Nil(t, req.ReleaseKubernetesEnvironmentInventory, "an existing PVC remains after rollback")

	retained := &models.KubernetesEnvironment{
		EnvironmentID: "environment-1", TaskID: "task-1", OwnershipGeneration: 1,
		Metadata: map[string]interface{}{MetadataKeyKubernetesPodUID: "retained-pod"},
	}
	req = taskPodRequest(1)
	f.runtime.installProvisionalEnvironmentInventoryRelease(req, retained)
	require.Nil(t, req.ReleaseKubernetesEnvironmentInventory, "pre-existing inventory must never be cleared")
}
