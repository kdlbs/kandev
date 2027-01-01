package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"sync"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

func (r *KubernetesExecutor) RecoverInstancesDetailed(
	ctx context.Context,
	records []*models.ExecutorRunning,
) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var instances []*ExecutorInstance
	outcomes := make(map[string]RecoveryCandidateOutcome)
	for _, record := range records {
		if record == nil || record.Runtime != agentruntime.RuntimeKubernetes || record.SessionID == "" {
			continue
		}
		instance, outcome := r.recoverKubernetesRecord(ctx, record)
		if instance == nil {
			outcomes[record.SessionID] = outcome
			continue
		}
		delete(outcomes, record.SessionID)
		instances = append(instances, instance)
	}
	return instances, outcomes, nil
}

func (r *KubernetesExecutor) recoverKubernetesRecord(
	parent context.Context,
	record *models.ExecutorRunning,
) (*ExecutorInstance, RecoveryCandidateOutcome) {
	req, ok := kubernetesRecoveryRequest(record)
	if !ok || r.clientFactory == nil {
		return nil, RecoveryOutcomeUnknown
	}
	attemptCtx, cancel := context.WithTimeout(parent, remoteRecoveryAttemptTimeout)
	defer cancel()

	target, outcome := r.prepareKubernetesRecoveryTarget(attemptCtx, req)
	if outcome != "" {
		return nil, outcome
	}
	controlForward, control, outcome := r.openKubernetesRecoveryControl(attemptCtx, req, target)
	applyRecoveredWorkspaceSlotInventory(req, record)
	if outcome != "" {
		return nil, outcome
	}
	defer func() {
		control.Close()
		_ = controlForward.Close()
	}()
	instanceInfo, token, outcome := r.recoverKubernetesControlInstance(
		attemptCtx, control, req, record, target.recorded,
	)
	if outcome != "" {
		return nil, outcome
	}
	if !validKubernetesRecoveredInstance(instanceInfo, record, target.recorded) {
		return nil, RecoveryOutcomeUnknown
	}

	instanceForward, client, token, outcome := r.verifyKubernetesRecoveredProcess(
		attemptCtx, target, control, req, record, token, instanceInfo.ScopedMCPRoutes,
	)
	if outcome != "" {
		return nil, outcome
	}
	keepInstanceForward := false
	defer func() {
		if !keepInstanceForward {
			client.Close()
			_ = instanceForward.Close()
		}
	}()
	instance := buildRecoveredKubernetesInstance(
		record, req, target.recorded, instanceInfo, target.pod, client, token,
	)
	req.AuthToken = token
	session := &kubernetesSession{
		runtime: target.runtime, forward: instanceForward, client: client,
		request:      cloneKubernetesCreateRequest(req),
		restartCount: kubernetesMainContainerRestartCount(target.pod, target.recorded.mainContainer),
	}
	if !r.trackRecoveredKubernetesSession(record.AgentExecutionID, session) {
		return nil, RecoveryOutcomeUnknown
	}
	instance.DiscardRecovery = discardRecoveredKubernetesSession(r, record.AgentExecutionID, session)
	keepInstanceForward = true
	return instance, ""
}

type kubernetesRecoveryTarget struct {
	runtime  *kubernetesRuntimeClient
	recorded kubernetesRecordedState
	pod      *corev1.Pod
}

func (r *KubernetesExecutor) prepareKubernetesRecoveryTarget(
	ctx context.Context,
	req *ExecutorCreateRequest,
) (*kubernetesRecoveryTarget, RecoveryCandidateOutcome) {
	executorConfig, err := kubernetesExecutorConfigFromMetadata(req.Metadata)
	if err != nil {
		return nil, RecoveryOutcomeUnknown
	}
	runtime, err := r.clientFactory(executorConfig)
	if err != nil || runtime == nil || runtime.resources == nil || runtime.streams == nil {
		return nil, RecoveryOutcomeUnknown
	}
	recorded, identity, err := kubernetesRecordedInventory(req, true)
	if err != nil {
		return nil, RecoveryOutcomeUnknown
	}
	pod, err := currentKubernetesControlPod(ctx, runtime, req.Metadata, recorded, identity)
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, RecoveryOutcomeNoMatchingInstance
		}
		return nil, RecoveryOutcomeUnknown
	}
	if err := verifyKubernetesRecordedPVC(ctx, runtime.resources, recorded, identity); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, RecoveryOutcomeNoMatchingInstance
		}
		return nil, RecoveryOutcomeUnknown
	}
	if ctx.Err() != nil {
		return nil, RecoveryOutcomeUnknown
	}
	return &kubernetesRecoveryTarget{runtime: runtime, recorded: recorded, pod: pod}, ""
}

func (r *KubernetesExecutor) openKubernetesRecoveryControl(
	ctx context.Context,
	req *ExecutorCreateRequest,
	target *kubernetesRecoveryTarget,
) (kubeexecutor.PortForwardSession, *agentctl.ControlClient, RecoveryCandidateOutcome) {
	restarted := kubernetesMainContainerRestartCount(target.pod, target.recorded.mainContainer) !=
		target.recorded.mainContainerRestartCount
	if !restarted {
		restarted = r.kubernetesWorkerWaitingForAuthVolume(ctx, target.runtime, target.pod, target.recorded.mainContainer)
	}
	if restarted {
		uploader := kubernetesPodFileUploader{streams: target.runtime.streams, pod: target.pod, container: target.recorded.mainContainer}
		_, fileErr := uploader.ReadFile(ctx, kubernetesAuthEnvPath)
		if fileErr != nil && !errors.Is(fileErr, fs.ErrNotExist) {
			return nil, nil, RecoveryOutcomeUnknown
		}
		if errors.Is(fileErr, fs.ErrNotExist) {
			if err := r.restoreKubernetesAuthVolume(
				ctx, target.runtime, req, target.pod, target.recorded.mainContainer,
			); err != nil {
				return nil, nil, RecoveryOutcomeUnknown
			}
		}
	}
	forward, control, err := r.connectHealthyKubernetesControl(ctx, target.runtime, target.pod)
	if err != nil {
		return nil, nil, RecoveryOutcomeUnknown
	}
	return forward, control, ""
}

func (r *KubernetesExecutor) verifyKubernetesRecoveredProcess(
	ctx context.Context,
	target *kubernetesRecoveryTarget,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	token string,
	scopedMCPRoutes bool,
) (kubeexecutor.PortForwardSession, *agentctl.Client, string, RecoveryCandidateOutcome) {
	forward, err := startKubernetesForward(
		ctx, target.runtime.streams, target.pod, uint16(target.recorded.remotePort),
	)
	if err != nil {
		return nil, nil, "", RecoveryOutcomeUnknown
	}
	client := newKubernetesAgentctlClient(
		r.logger, req, target.recorded.agentctlInstanceID, token, forward.LocalPort(), scopedMCPRoutes,
	)
	keep := false
	defer func() {
		if !keep {
			client.Close()
			_ = forward.Close()
		}
	}()
	var outcome RecoveryCandidateOutcome
	client, token, outcome = r.authenticateKubernetesRecoveredClient(
		ctx, target, control, req, record, forward.LocalPort(), client, token, scopedMCPRoutes,
	)
	if outcome != "" {
		return nil, nil, "", outcome
	}
	var status *agentctl.StatusResponse
	client, token, status, outcome = r.readKubernetesRecoveredStatus(
		ctx, target, control, req, record, forward.LocalPort(), client, token, scopedMCPRoutes,
	)
	if outcome != "" {
		return nil, nil, "", outcome
	}
	if status == nil {
		return nil, nil, "", RecoveryOutcomeUnknown
	}
	if !status.IsAgentRunning() {
		return nil, nil, "", RecoveryOutcomeNoMatchingInstance
	}
	if ctx.Err() != nil {
		return nil, nil, "", RecoveryOutcomeUnknown
	}
	keep = true
	return forward, client, token, ""
}

func (r *KubernetesExecutor) authenticateKubernetesRecoveredClient(
	ctx context.Context,
	target *kubernetesRecoveryTarget,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	localPort uint16,
	client *agentctl.Client,
	token string,
	scopedMCPRoutes bool,
) (*agentctl.Client, string, RecoveryCandidateOutcome) {
	if err := client.Health(ctx); err == nil {
		return client, token, ""
	} else if !isAgentctlAuthError(err) {
		return client, token, RecoveryOutcomeUnknown
	}
	client, token, refreshed := r.refreshKubernetesRecoveredClient(
		ctx, target, control, req, record, localPort, client, token, scopedMCPRoutes,
	)
	if !refreshed {
		return client, token, RecoveryOutcomeUnknown
	}
	return client, token, ""
}

func (r *KubernetesExecutor) readKubernetesRecoveredStatus(
	ctx context.Context,
	target *kubernetesRecoveryTarget,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	localPort uint16,
	client *agentctl.Client,
	token string,
	scopedMCPRoutes bool,
) (*agentctl.Client, string, *agentctl.StatusResponse, RecoveryCandidateOutcome) {
	status, err := client.GetStatus(ctx)
	if err != nil && isAgentctlAuthError(err) {
		var refreshed bool
		client, token, refreshed = r.refreshKubernetesRecoveredClient(
			ctx, target, control, req, record, localPort, client, token, scopedMCPRoutes,
		)
		if refreshed {
			status, err = client.GetStatus(ctx)
		}
	}
	if err != nil || status == nil {
		return client, token, nil, RecoveryOutcomeUnknown
	}
	return client, token, status, ""
}

func (r *KubernetesExecutor) refreshKubernetesRecoveredClient(
	ctx context.Context,
	target *kubernetesRecoveryTarget,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	localPort uint16,
	client *agentctl.Client,
	token string,
	scopedMCPRoutes bool,
) (*agentctl.Client, string, bool) {
	if req.BootstrapNonce == "" || token != req.AuthToken {
		return client, token, false
	}
	if _, err := r.refreshKubernetesRecoveryToken(ctx, control, req, record, target.recorded); err != nil {
		return client, token, false
	}
	token = control.AuthToken()
	client.Close()
	client = newKubernetesAgentctlClient(
		r.logger, req, target.recorded.agentctlInstanceID, token, localPort, scopedMCPRoutes,
	)
	return client, token, true
}

func kubernetesRecoveryRequest(record *models.ExecutorRunning) (*ExecutorCreateRequest, bool) {
	if record == nil || strings.TrimSpace(record.AgentExecutionID) == "" ||
		strings.TrimSpace(record.SessionID) == "" || strings.TrimSpace(record.TaskID) == "" {
		return nil, false
	}
	metadata := cloneKubernetesMetadata(record.Metadata)
	metadata[models.MetaKeyExecutorID] = record.ExecutorID
	mode, _ := authmode.Parse(getMetadataString(metadata, MetadataKeyAgentAuthMode))
	explicit, _ := metadata[MetadataKeyAgentAuthModeExplicit].(bool)
	intent := restoreLLMProxyIntent(metadata)
	providerKeys := []string(nil)
	if intent != nil || mode == authmode.Executor {
		providerKeys = remoteauth.DefaultProviderEnvKeys()
	}
	return &ExecutorCreateRequest{
		workspaceSlotInventoryVersion: record.UpdatedAt,
		InstanceID:                    record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
		TaskEnvironmentID:     getMetadataString(metadata, MetadataKeyKubernetesResourceEnvironmentID),
		DurableJournalOwnerID: getMetadataString(metadata, MetadataKeyDurableJournalOwnerID),
		AuthToken:             record.TransientAuthToken, BootstrapNonce: record.TransientBootstrapNonce,
		AgentAuthMode: mode, AgentAuthModeExplicit: explicit,
		AgentProviderEnvKeys: providerKeys,
		LLMProxy:             intent,
		Metadata:             metadata, Env: make(map[string]string),
	}, true
}

func (r *KubernetesExecutor) restoreKubernetesRecoveryEnvironment(
	ctx context.Context,
	req *ExecutorCreateRequest,
) error {
	// Shared task controllers receive only control credentials. Session inputs
	// belong to per-instance creation and must not be resolved for this file.
	if getMetadataBool(req.Metadata, metadataKubernetesTaskOwned) {
		return nil
	}
	var slotKeys map[string]bool
	if r.restoreWorkspaceSlots != nil {
		var err error
		slotKeys, err = r.restoreWorkspaceSlots(ctx, req)
		if err != nil {
			return err
		}
	}
	preparedAgent := false
	for metadataKey, rawID := range req.Metadata {
		if !strings.HasPrefix(metadataKey, "env_secret_id_") || IsRuntimeSecretMetadataKey(metadataKey) {
			continue
		}
		envKey := strings.TrimPrefix(metadataKey, "env_secret_id_")
		if slotKeys[envKey] {
			continue
		}
		secretID, ok := rawID.(string)
		if !ok || strings.TrimSpace(secretID) == "" || secrets.IsInternalID(secretID) || !kubernetesEnvironmentKey.MatchString(envKey) ||
			isKubernetesOwnedControlEnvironmentKey(envKey) {
			continue
		}
		if secrets.IsOrgSecretID(secretID) && suppressDirectProviderCredentials(req) {
			if !preparedAgent && r.recoveryAgent != nil {
				var err error
				req.AgentConfig, err = r.recoveryAgent(ctx, req.SessionID)
				if err != nil {
					return err
				}
				req.AgentProviderEnvKeys = mergeEnvironmentKeys(req.AgentProviderEnvKeys, remoteauth.ProviderEnvKeys(req.AgentConfig))
				preparedAgent = true
			}
			providerKeys := providerKeySet(agentProviderEnvKeysForChild(req))
			if _, provider := providerKeys[envKey]; provider || matchesPrefix(envKey, agentProviderEnvKeyPrefixesForChild(req)) {
				continue
			}
		}
		value, err := r.revealKubernetesRecoverySecret(ctx, req, envKey, secretID)
		if errors.Is(err, secrets.ErrNotFound) && !secrets.IsOrgSecretID(secretID) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reveal Kubernetes recovery environment variable %q: %w", envKey, err)
		}
		req.Env[envKey] = value
	}
	return nil
}

func (r *KubernetesExecutor) recoverKubernetesControlInstance(
	ctx context.Context,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	recorded kubernetesRecordedState,
) (*agentctl.InstanceInfo, string, RecoveryCandidateOutcome) {
	token := req.AuthToken
	if token == "" {
		if req.BootstrapNonce == "" {
			return nil, "", RecoveryOutcomeUnknown
		}
		var err error
		token, err = r.handshakeAndPersistKubernetesControlToken(ctx, control, req)
		if err != nil {
			return nil, "", RecoveryOutcomeUnknown
		}
	}
	control.SetAuthToken(token)
	info, err := control.GetInstanceExact(ctx, recorded.agentctlInstanceID)
	if err != nil && isAgentctlAuthError(err) && req.BootstrapNonce != "" && token == req.AuthToken {
		if info, err = r.refreshKubernetesRecoveryToken(ctx, control, req, record, recorded); err == nil {
			token = control.AuthToken()
		}
	}
	if errors.Is(err, agentctl.ErrInstanceNotFound) {
		return nil, "", RecoveryOutcomeAgentStopped
	}
	if err != nil {
		return nil, "", RecoveryOutcomeUnknown
	}
	if !validKubernetesRecoveredInstance(info, record, recorded) {
		return nil, "", RecoveryOutcomeUnknown
	}
	return info, token, ""
}

func (r *KubernetesExecutor) refreshKubernetesRecoveryToken(
	ctx context.Context,
	control *agentctl.ControlClient,
	req *ExecutorCreateRequest,
	record *models.ExecutorRunning,
	recorded kubernetesRecordedState,
) (*agentctl.InstanceInfo, error) {
	_, err := r.handshakeAndPersistKubernetesControlToken(ctx, control, req)
	if err != nil {
		return nil, err
	}
	info, err := control.GetInstanceExact(ctx, recorded.agentctlInstanceID)
	if err != nil {
		return nil, err
	}
	if !validKubernetesRecoveredInstance(info, record, recorded) {
		return nil, errors.New("kubernetes lifecycle: recorded agentctl identity changed during auth refresh")
	}
	return info, nil
}

func validKubernetesRecoveredInstance(
	info *agentctl.InstanceInfo,
	record *models.ExecutorRunning,
	recorded kubernetesRecordedState,
) bool {
	return info != nil && info.ID == recorded.agentctlInstanceID &&
		info.SessionID == record.SessionID && info.TaskID == record.TaskID &&
		info.ScopedInstanceAuth == kubernetesUsesScopedInstanceAuth(record.Metadata) &&
		info.WorkspacePath == kubernetesWorkspacePath && info.Port == recorded.remotePort
}

func buildRecoveredKubernetesInstance(
	record *models.ExecutorRunning,
	req *ExecutorCreateRequest,
	recorded kubernetesRecordedState,
	info *agentctl.InstanceInfo,
	pod *corev1.Pod,
	client *agentctl.Client,
	token string,
) *ExecutorInstance {
	metadata := cloneKubernetesMetadata(record.Metadata)
	metadata[MetadataKeyKubernetesAgentctlRemotePort] = strconv.Itoa(recorded.remotePort)
	metadata[MetadataKeyKubernetesAgentctlInstanceID] = recorded.agentctlInstanceID
	metadata[MetadataKeyKubernetesContainerRestartCount] = strconv.FormatInt(
		int64(kubernetesMainContainerRestartCount(pod, recorded.mainContainer)), 10,
	)
	metadata[MetadataKeyKubernetesResourceInstanceID] = getMetadataString(req.Metadata, MetadataKeyKubernetesResourceInstanceID)
	metadata[MetadataKeyIsRemote] = true
	return &ExecutorInstance{
		InstanceID: record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
		RuntimeName: agentruntime.RuntimeKubernetes, Client: client, WorkspacePath: info.WorkspacePath,
		ReusedWorkspace: true,
		Metadata:        metadata, Env: cloneStringMap(info.Env),
		WorkspaceSourceRoots: append([]string(nil), info.WorkspaceSourceRoots...),
		ProviderSessionID:    info.ProviderSessionID, AuthToken: token, BootstrapNonce: req.BootstrapNonce,
		CopilotNativeSessionEvents: info.CopilotNativeSessionEvents,
	}
}

func (r *KubernetesExecutor) trackRecoveredKubernetesSession(instanceID string, session *kubernetesSession) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions[instanceID] != nil {
		return false
	}
	r.sessions[instanceID] = session
	return true
}

func discardRecoveredKubernetesSession(
	r *KubernetesExecutor,
	instanceID string,
	session *kubernetesSession,
) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			r.mu.Lock()
			if r.sessions[instanceID] == session {
				delete(r.sessions, instanceID)
			}
			r.mu.Unlock()
			_ = closeKubernetesSessionResources(session)
		})
	}
}

var _ DetailedRecoveryBackend = (*KubernetesExecutor)(nil)
