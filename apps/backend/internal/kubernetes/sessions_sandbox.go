package kubernetes

import (
	"context"

	agentkubernetes "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/task/models"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

type sandboxStatusResult struct{ state, detail string }

func (c *sessionStatusCache) projectSandbox(ctx context.Context, run *models.ExecutorRunning, row *SessionRow) bool {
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
	return true
}

func (c *sessionStatusCache) readSandboxStatus(ctx context.Context, run *models.ExecutorRunning) sandboxStatusResult {
	identity, ok := recordedResourceIdentity(run.Metadata)
	if !ok {
		return sandboxStatusResult{kubernetesStateUnknown, "Sandbox inventory is incomplete"}
	}
	_, root, err := agentkubernetes.ReadSandboxRoot(ctx, c.sandboxes, run.Metadata, identity)
	if apierrors.IsNotFound(err) {
		return sandboxStatusResult{"missing", "Sandbox root not found"}
	}
	if err == nil {
		sandbox, bindErr := agentkubernetes.ReadBoundSandbox(ctx, c.sandboxes, root, run.Metadata)
		if bindErr == nil {
			return sandboxStatusResult{state: agentkubernetes.ObservedSandboxState(sandbox)}
		}
	}
	return sandboxStatusResult{kubernetesStateUnknown, "Sandbox status is unavailable"}
}
