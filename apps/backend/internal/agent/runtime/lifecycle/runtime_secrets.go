package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	runtimeSecretIDPrefix = "kandev-runtime:"
	runtimeAuthKind       = "agentctl-auth"
	runtimeBootstrapKind  = "agentctl-bootstrap"
	runtimeControlKind    = "agentctl-container-control"
)

var errRuntimeSecretOwner = errors.New("runtime credential does not match its inventory owner")

// IsRuntimeSecretMetadataKey identifies keys reserved for lifecycle inventory.
func IsRuntimeSecretMetadataKey(key string) bool {
	return runtimeSecretKind(key) != ""
}

func runtimeSecretKind(key string) string {
	switch key {
	case MetadataKeyAuthTokenSecret:
		return runtimeAuthKind
	case MetadataKeyBootstrapNonceSecret:
		return runtimeBootstrapKind
	case MetadataKeyContainerControlAuthSecret:
		return runtimeControlKind
	default:
		return ""
	}
}

type runtimeSecretRef struct {
	id       string
	internal bool
}

func ownedRuntimeSecret(id, ownerID, kind string) (runtimeSecretRef, error) {
	if id == "" {
		return runtimeSecretRef{}, nil
	}
	if strings.TrimSpace(ownerID) == "" || kind == "" || isControlServerCredentialSecretID(id) ||
		id != kubernetesRuntimeSecretID(ownerID, kind) {
		return runtimeSecretRef{}, errRuntimeSecretOwner
	}
	return runtimeSecretRef{id: id, internal: true}, nil
}

func recordedRuntimeSecret(id, ownerID, kind string) (runtimeSecretRef, error) {
	if legacy, err := uuid.Parse(id); err == nil && legacy.String() == id && ownerID != "" && kind != "" {
		return runtimeSecretRef{id: id}, nil
	}
	return ownedRuntimeSecret(id, ownerID, kind)
}

func (ref runtimeSecretRef) context(ctx context.Context) context.Context {
	if ref.internal {
		return runtimeSecretContext(ctx)
	}
	return ctx
}

func (ref runtimeSecretRef) reveal(ctx context.Context, store secrets.SecretStore) (string, error) {
	if ref.id == "" {
		return "", nil
	}
	return revealGlobalSecret(ref.context(ctx), store, ref.id)
}

func (ref runtimeSecretRef) recovery() runtimeSecretRef {
	if !ref.internal || !strings.HasSuffix(ref.id, ":"+runtimeAuthKind) {
		return runtimeSecretRef{}
	}
	return runtimeSecretRef{id: kubernetesControlRecoverySecretID(ref.id), internal: true}
}

func (ref runtimeSecretRef) erase(ctx context.Context, store secrets.SecretStore) error {
	if !ref.internal {
		return nil
	}
	if store == nil {
		return errors.New("runtime secret store is unavailable")
	}
	if err := store.Delete(ref.context(ctx), ref.id); err != nil && !errors.Is(err, secrets.ErrNotFound) {
		return err
	}
	return nil
}

func storeRuntimeSecret(ctx context.Context, store secrets.SecretStore, ref runtimeSecretRef, name, value string, replace bool) (bool, error) {
	if !ref.internal {
		return false, errRuntimeSecretOwner
	}
	ctx = ref.context(ctx)
	_, err := store.Get(ctx, ref.id)
	switch {
	case errors.Is(err, secrets.ErrNotFound):
		return true, store.Create(ctx, &secrets.SecretWithValue{
			Secret: secrets.Secret{ID: ref.id, Name: name}, Value: value,
		})
	case err != nil:
		return false, err
	case replace:
		return false, store.Update(ctx, ref.id, &secrets.UpdateSecretRequest{Value: &value})
	default:
		return false, nil
	}
}

func sessionRuntimeSecretOwner(runtime agentruntime.Runtime, instanceID string, metadata map[string]interface{}) string {
	if runtime == agentruntime.RuntimeKubernetes {
		if resourceID := getMetadataString(metadata, MetadataKeyKubernetesResourceInstanceID); resourceID != "" {
			return resourceID
		}
	}
	return instanceID
}

func sessionRuntimeSecret(record *models.ExecutorRunning, key string) (runtimeSecretRef, error) {
	if record == nil {
		return runtimeSecretRef{}, nil
	}
	owner := sessionRuntimeSecretOwner(record.Runtime, record.AgentExecutionID, record.Metadata)
	return recordedRuntimeSecret(getMetadataString(record.Metadata, key), owner, runtimeSecretKind(key))
}

func isDockerRuntime(runtime agentruntime.Runtime) bool {
	return runtime == agentruntime.RuntimeDocker || runtime == agentruntime.RuntimeRemoteDocker
}

type kubernetesRuntimeSecretInventory interface {
	GetKubernetesEnvironment(context.Context, string) (*models.KubernetesEnvironment, error)
}

func kubernetesEnvironmentForRuntime(
	ctx context.Context,
	inventory kubernetesRuntimeSecretInventory,
	taskID, environmentID string,
	metadata map[string]interface{},
) (*models.KubernetesEnvironment, error) {
	record, err := loadKubernetesCredentialEnvironment(ctx, inventory, taskID, environmentID)
	if err != nil || record == nil {
		return nil, err
	}
	if !matchesKubernetesCredentialPod(record, metadata) {
		return nil, nil
	}
	return record, nil
}

func loadKubernetesCredentialEnvironment(
	ctx context.Context,
	inventory kubernetesRuntimeSecretInventory,
	taskID, environmentID string,
) (*models.KubernetesEnvironment, error) {
	if inventory == nil || environmentID == "" {
		return nil, nil
	}
	record, err := inventory.GetKubernetesEnvironment(ctx, environmentID)
	if errors.Is(err, models.ErrKubernetesEnvironmentNotFound) {
		return nil, nil
	}
	if err != nil || record == nil {
		return nil, err
	}
	if record.EnvironmentID != environmentID || record.TaskID != taskID {
		return nil, errRuntimeSecretOwner
	}
	return record, nil
}

func matchesKubernetesCredentialPod(record *models.KubernetesEnvironment, metadata map[string]interface{}) bool {
	podUID := getMetadataString(metadata, MetadataKeyKubernetesPodUID)
	return podUID != "" && podUID == getMetadataString(record.Metadata, MetadataKeyKubernetesPodUID)
}

func kubernetesEnvironmentSecret(record *models.KubernetesEnvironment, key string) (runtimeSecretRef, error) {
	id := record.ControlSecretID
	if key == MetadataKeyBootstrapNonceSecret {
		id = record.BootstrapSecretID
	}
	kind := runtimeSecretKind(key)
	ref, err := ownedRuntimeSecret(id, record.EnvironmentID, kind)
	if err == nil {
		return ref, nil
	}
	// Adopted session pods retain their original verified resource identity.
	return ownedRuntimeSecret(id, getMetadataString(record.Metadata, MetadataKeyKubernetesResourceInstanceID), kind)
}

func (m *Manager) kubernetesRuntimeEnvironment(ctx context.Context, record *models.ExecutorRunning) (*models.KubernetesEnvironment, error) {
	reader, _ := m.runningWriter.(kubernetesRuntimeSecretInventory)
	return kubernetesEnvironmentForRuntime(ctx, reader, record.TaskID, kubernetesCredentialEnvironmentID(record), record.Metadata)
}

func kubernetesCredentialEnvironmentID(record *models.ExecutorRunning) string {
	if id := getMetadataString(record.Metadata, MetadataKeyTaskEnvironmentID); id != "" {
		return id
	}
	return getMetadataString(record.Metadata, MetadataKeyKubernetesResourceEnvironmentID)
}

func (m *Manager) runtimeInventorySecret(ctx context.Context, record *models.ExecutorRunning, key string) (runtimeSecretRef, error) {
	if record != nil && isDockerRuntime(record.Runtime) {
		return m.dockerInventorySecret(ctx, record, key)
	}
	if record != nil && record.Runtime == agentruntime.RuntimeKubernetes {
		environment, err := m.kubernetesRuntimeEnvironment(ctx, record)
		if err != nil {
			return runtimeSecretRef{}, err
		}
		if environment != nil {
			return kubernetesEnvironmentSecret(environment, key)
		}
		if getMetadataBool(record.Metadata, metadataKubernetesTaskOwned) {
			return runtimeSecretRef{}, errRuntimeSecretOwner
		}
	}
	return sessionRuntimeSecret(record, key)
}

func (m *Manager) revealRuntimeSecret(ctx context.Context, record *models.ExecutorRunning, key string) string {
	ref, err := m.runtimeInventorySecret(ctx, record, key)
	if err == nil {
		value, revealErr := ref.reveal(ctx, m.secretStore)
		if revealErr == nil {
			return value
		}
		err = revealErr
	}
	m.logger.Warn("failed to reveal runtime secret", zap.String("metadata_key", key), zap.Error(err))
	return ""
}

func (m *Manager) deleteKubernetesRuntimeSecrets(ctx context.Context, record *models.ExecutorRunning) error {
	if getMetadataBool(record.Metadata, metadataKubernetesTaskOwned) {
		return nil
	}
	reader, _ := m.runningWriter.(kubernetesRuntimeSecretInventory)
	environment, err := loadKubernetesCredentialEnvironment(ctx, reader, record.TaskID, kubernetesCredentialEnvironmentID(record))
	if err != nil || (environment != nil && matchesKubernetesCredentialPod(environment, record.Metadata)) {
		return err
	}
	owner := sessionRuntimeSecretOwner(record.Runtime, record.AgentExecutionID, record.Metadata)
	var deleteErrs []error
	for _, key := range []string{MetadataKeyAuthTokenSecret, MetadataKeyBootstrapNonceSecret} {
		id := getMetadataString(record.Metadata, key)
		kind := runtimeSecretKind(key)
		if id == "" && isProvisionalKubernetesInventory(record.Metadata) && owner != "" {
			id = kubernetesRuntimeSecretID(owner, kind)
		}
		// A replacement Pod can retain the adopted environment's credential IDs.
		if environment != nil && (id == environment.ControlSecretID || id == environment.BootstrapSecretID) {
			continue
		}
		ref, err := ownedRuntimeSecret(id, owner, kind)
		if err != nil {
			deleteErrs = append(deleteErrs, fmt.Errorf("verify %s for deletion: %w", key, err))
			continue
		}
		err = ref.erase(ctx, m.secretStore)
		if key == MetadataKeyAuthTokenSecret {
			err = errors.Join(err, ref.recovery().erase(ctx, m.secretStore))
		}
		if err != nil {
			deleteErrs = append(deleteErrs, fmt.Errorf("delete %s: %w", key, err))
		}
	}
	return errors.Join(deleteErrs...)
}
