package lifecycle

import (
	"context"
	"errors"
	"fmt"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

func (r *KubernetesExecutor) handshakeAndPersistKubernetesControlToken(
	ctx context.Context,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
) (string, error) {
	if req.BootstrapNonce == "" {
		return "", errors.New("kubernetes lifecycle: bootstrap nonce is unavailable")
	}
	ref, err := r.kubernetesControlSecret(ctx, req)
	if err != nil {
		return "", err
	}
	token, err := control.Handshake(ctx, req.BootstrapNonce)
	if err != nil {
		return "", err
	}
	control.SetAuthToken(token)
	if r.secretStore != nil && ref.internal {
		if err := r.persistSharedKubernetesControlToken(ctx, ref, token); err != nil {
			return "", fmt.Errorf("persist Kubernetes control token: %w", err)
		}
	}
	return token, nil
}

// kube callers reach this boundary after validating the recorded Pod identity.
func (r *KubernetesExecutor) kubernetesControlSecret(ctx context.Context, req *ExecutorCreateRequest) (runtimeSecretRef, error) {
	record, err := kubernetesEnvironmentForRuntime(ctx, r.environmentStore, req.TaskID, req.TaskEnvironmentID, req.Metadata)
	if err != nil {
		return runtimeSecretRef{}, err
	}
	if record != nil {
		return kubernetesEnvironmentSecret(record, MetadataKeyAuthTokenSecret)
	}
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) {
		return runtimeSecretRef{}, errRuntimeSecretOwner
	}
	owner := getMetadataString(req.Metadata, MetadataKeyKubernetesResourceInstanceID)
	return ownedRuntimeSecret(getMetadataString(req.Metadata, MetadataKeyAuthTokenSecret), owner, runtimeAuthKind)
}

// Keep the single-use handshake result until storage acknowledges it. All callers
// hold the environment's control lock, so a sibling retries the same credential.
func (r *KubernetesExecutor) persistSharedKubernetesControlToken(ctx context.Context, ref runtimeSecretRef, token string) error {
	if !ref.internal {
		return errRuntimeSecretOwner
	}
	r.mu.Lock()
	if r.pendingControlTokens == nil {
		r.pendingControlTokens = make(map[string]string)
	}
	r.pendingControlTokens[ref.id] = token
	r.mu.Unlock()
	persistCtx, cancel := kubernetesDurableContext(ctx)
	defer cancel()
	recovery := ref.recovery()
	if err := r.secretStore.Update(ref.context(persistCtx), ref.id, &secrets.UpdateSecretRequest{Value: &token}); err != nil {
		_, saveErr := storeRuntimeSecret(persistCtx, r.secretStore, recovery, recovery.id, token, true)
		return errors.Join(err, saveErr)
	}
	if err := recovery.erase(persistCtx, r.secretStore); err != nil {
		return err
	}
	r.mu.Lock()
	delete(r.pendingControlTokens, ref.id)
	r.mu.Unlock()
	return nil
}

func kubernetesControlRecoverySecretID(id string) string {
	if id == "" {
		return ""
	}
	return id + ":recovery"
}
