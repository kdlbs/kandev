package kubernetes

import (
	"context"

	agentkubernetes "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type sandboxStatusResult struct {
	state, detail string
	owner         *unstructured.Unstructured
}

func (c *sessionStatusCache) projectSandbox(ctx context.Context, run *models.ExecutorRunning, row *SessionRow, sessionState models.TaskSessionState) bool {
	if metadataString(run.Metadata, agentkubernetes.MetadataKeySandboxRootKind) == "" {
		return false
	}
	row.WorkloadType = "sandbox"
	key := metadataString(run.Metadata, metadataResourceEnv)
	result, ok := c.sandboxStatus[key]
	if !ok {
		result = c.readSandboxStatus(ctx, run)
		c.sandboxStatus[key] = result
	}
	row.SandboxState = result.state
	row.FailureReason = result.detail
	if result.state == kubernetesStateRunning {
		c.projectSandboxPod(ctx, run, row, sessionState, result.owner)
	}
	return true
}

func (c *sessionStatusCache) projectSandboxPod(ctx context.Context, run *models.ExecutorRunning, row *SessionRow, sessionState models.TaskSessionState, owner *unstructured.Unstructured) {
	pod, err := c.pod(ctx, owner.GetNamespace(), owner.GetName())
	if err != nil {
		row.FailureReason = podLookupFailure(err)
		return
	}
	if pod == nil || pod.Name != row.PodName || pod.Name != owner.GetName() || pod.Namespace != owner.GetNamespace() ||
		string(pod.UID) != metadataString(run.Metadata, metadataPodUID) || !hasExactControllerOwner(pod, owner) {
		row.FailureReason = podIdentityMismatch
		return
	}
	populatePodStatus(row, pod, metadataString(run.Metadata, metadataMainContainer), sessionState)
}

func (c *sessionStatusCache) readSandboxStatus(ctx context.Context, run *models.ExecutorRunning) sandboxStatusResult {
	identity, ok := recordedResourceIdentity(run.Metadata)
	if !ok {
		return sandboxStatusResult{state: kubernetesStateUnknown, detail: "Sandbox inventory is incomplete"}
	}
	_, root, err := agentkubernetes.ReadSandboxRoot(ctx, c.sandboxes, run.Metadata, identity)
	if apierrors.IsNotFound(err) {
		return sandboxStatusResult{state: "missing", detail: "Sandbox root not found"}
	}
	if err == nil {
		sandbox, bindErr := agentkubernetes.ReadBoundSandbox(ctx, c.sandboxes, root, run.Metadata)
		if bindErr == nil {
			return sandboxStatusResult{state: agentkubernetes.ObservedSandboxState(sandbox), owner: sandbox}
		}
	}
	return sandboxStatusResult{state: kubernetesStateUnknown, detail: "Sandbox status is unavailable"}
}
