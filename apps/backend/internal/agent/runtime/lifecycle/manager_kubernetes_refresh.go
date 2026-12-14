package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"

	kubeexecutor "github.com/kdlbs/kandev/apps/backend/internal/agent/kubernetes"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	agentctlclient "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (m *Manager) refreshTrackedRemoteInstance(
	ctx context.Context,
	execution *AgentExecution,
	refresher RemoteInstanceRefresher,
) error {
	_, err, _ := m.remoteRefreshGroup.Do(execution.ID, func() (interface{}, error) {
		return nil, m.refreshTrackedRemoteInstanceOnce(ctx, execution, refresher)
	})
	return err
}

func (m *Manager) refreshTrackedRemoteInstanceOnce(
	ctx context.Context,
	execution *AgentExecution,
	refresher RemoteInstanceRefresher,
) error {
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution {
		return nil
	}
	instance, err := m.kubernetesRefreshStatusInstance(ctx, execution)
	if err != nil {
		return err
	}
	refresh, err := refresher.RefreshRemoteInstance(ctx, instance)
	if err != nil || refresh == nil {
		return err
	}
	return m.applyTrackedRemoteRefresh(ctx, execution, refresh)
}

type kubernetesExecutorReader interface {
	GetExecutor(ctx context.Context, id string) (*models.Executor, error)
}

func (m *Manager) kubernetesRefreshStatusInstance(
	ctx context.Context,
	execution *AgentExecution,
) (*ExecutorInstance, error) {
	instance := m.remoteStatusInstance(ctx, execution)
	if execution == nil || execution.RuntimeName != agentruntime.RuntimeKubernetes {
		return instance, nil
	}
	metadata, err := m.currentKubernetesConnectionMetadata(ctx, instance.Metadata)
	if err != nil {
		return nil, err
	}
	instance.Metadata = metadata
	return instance, nil
}

func (m *Manager) currentKubernetesConnectionMetadata(
	ctx context.Context,
	metadata map[string]interface{},
) (map[string]interface{}, error) {
	reader, ok := m.runningWriter.(kubernetesExecutorReader)
	executorID := strings.TrimSpace(getMetadataString(metadata, "executor_id"))
	if !ok || executorID == "" {
		return metadata, nil
	}
	current, err := reader.GetExecutor(ctx, executorID)
	if err != nil {
		return nil, fmt.Errorf("load current Kubernetes executor %q: %w", executorID, err)
	}
	if current == nil || current.Type != models.ExecutorTypeKubernetes {
		return nil, fmt.Errorf("current executor %q is not a Kubernetes executor", executorID)
	}
	config, err := kubeexecutor.ParseExecutorConfig(current.Config)
	if err != nil {
		return nil, fmt.Errorf("parse current Kubernetes executor %q: %w", executorID, err)
	}
	return overlayCurrentKubernetesConnectionMetadata(metadata, current.Config, config), nil
}

func overlayCurrentKubernetesConnectionMetadata(
	metadata map[string]interface{},
	configValues map[string]string,
	config kubeexecutor.ExecutorConfig,
) map[string]interface{} {
	resolved := cloneKubernetesMetadata(metadata)
	for _, key := range kubernetesConnectionMetadataKeys {
		resolved[key] = configValues[key]
	}
	resolved[MetadataKeyKubernetesExecutorConfigHash] = kubernetesConfigHash(config)
	return resolved
}

func (m *Manager) applyTrackedRemoteRefresh(
	ctx context.Context,
	execution *AgentExecution,
	refresh *RemoteInstanceRefresh,
) error {
	committed := false
	defer func() {
		if !committed && refresh.Abort != nil {
			refresh.Abort()
		}
	}()
	if refresh.Instance == nil || refresh.Instance.Client == nil {
		return errors.New("remote refresh returned an incomplete agentctl instance")
	}
	newACPSessionID, err := m.prepareKubernetesRefreshProcess(ctx, execution, refresh)
	if err != nil {
		return err
	}
	rollbackPersistence, err := m.persistActiveKubernetesRefresh(ctx, execution, refresh.Instance)
	if err != nil {
		return err
	}
	committed, err = m.commitTrackedRemoteRefresh(
		ctx, execution, refresh, newACPSessionID, rollbackPersistence,
	)
	if err != nil {
		return err
	}
	if m.streamManager != nil {
		go m.streamManager.ReconnectAll(execution)
	}
	return nil
}

func (m *Manager) prepareKubernetesRefreshProcess(
	ctx context.Context,
	execution *AgentExecution,
	refresh *RemoteInstanceRefresh,
) (string, error) {
	if !refresh.ProcessRestarted {
		return "", nil
	}
	return m.prepareRestartedKubernetesAgentctl(ctx, execution, refresh)
}

func (m *Manager) commitTrackedRemoteRefresh(
	ctx context.Context,
	execution *AgentExecution,
	refresh *RemoteInstanceRefresh,
	newACPSessionID string,
	rollbackPersistence func(context.Context) error,
) (bool, error) {
	if refresh.Commit == nil {
		rollbackErr := rollbackPersistence(ctx)
		return false, errors.Join(errors.New("remote refresh has no commit operation"), rollbackErr)
	}
	published := false
	execution.agentctlLifecycleMu.Lock()
	previousURL := execution.AgentctlURL()
	refresh.Instance.Client.SetTraceContext(execution.SessionTraceContext())
	execution.publishAgentctlURL(refresh.Instance.Client.BaseURL())
	// Drain workspace callbacks before Commit takes an executor-wide lock.
	execution.agentctlSourceMu.Lock()
	commitErr := refresh.Commit(func() {
		execution.replaceAgentctlClientLocked(refresh.Instance.Client)
		if newACPSessionID != "" {
			execution.ACPSessionID = newACPSessionID
			execution.setSessionInitialized(true)
		}
		published = true
	})
	if !published {
		execution.publishAgentctlURL(previousURL)
	}
	execution.agentctlSourceMu.Unlock()
	execution.agentctlLifecycleMu.Unlock()
	if commitErr != nil && published {
		return true, fmt.Errorf("remote refresh commit failed after publishing replacement: %w", commitErr)
	}
	if commitErr != nil {
		return false, errors.Join(commitErr, rollbackPersistence(ctx))
	}
	if !published {
		return true, errors.New("remote refresh commit did not publish its replacement")
	}
	return true, nil
}

func (m *Manager) prepareRestartedKubernetesAgentctl(
	ctx context.Context,
	execution *AgentExecution,
	refresh *RemoteInstanceRefresh,
) (bootCommand string, retErr error) {
	client := refresh.Instance.Client
	priorDelivery := execution.projectMCPDeliverySnapshot()
	priorClient, priorGeneration := execution.projectMCPRemotePrepared()
	defer func() {
		if retErr == nil {
			return
		}
		currentClient, currentGeneration := execution.projectMCPRemotePrepared()
		if currentGeneration != priorGeneration || currentClient != priorClient {
			_ = m.cleanupProjectMCPFiles(context.Background(), execution, client)
		}
		execution.setProjectMCPDelivery(priorDelivery)
		execution.setProjectMCPRemotePrepared(priorClient, priorGeneration)
	}()
	env := execution.RuntimeEnvironment()
	if env == nil {
		env = runtimeEnvFromMetadata(execution.MetadataSnapshot())
	}
	normalizeManagedGitHelperEnvironment(execution.RuntimeName, env)
	if execution.AgentCommand == "" {
		return "", fmt.Errorf("execution %q has no recorded agent command for Kubernetes restart", execution.ID)
	}
	delivery, err := m.prepareRestartedProjectMCP(ctx, execution, refresh, client)
	if err != nil {
		return "", fmt.Errorf("prepare project MCP after Kubernetes restart: %w", err)
	}
	if delivery != nil {
		if err := client.RequireCapability(ctx, agentctltypes.ProjectMCPDeliveryCapability); err != nil {
			return "", err
		}
	}
	if err := hydrateExecutionAgentAuthPolicy(execution); err != nil {
		return "", err
	}
	m.hydrateLLMProxyProviderEnvKeys(execution)
	if execution.LLMProxy != nil {
		if err := m.ensureLLMProxyExecution(ctx, execution, client); err != nil {
			return "", fmt.Errorf("restore llm proxy binding after Kubernetes restart: %w", err)
		}
	}
	if err := client.ConfigureAgentRuntimeWithAuthPolicy(
		ctx, execution.AgentCommand, execution.AgentArgs, env,
		execution.ContinueCommand, execution.ContinueArgs, delivery, nil,
		execution.OpenCodeRuntime, execution.LaunchWrapper, execution.preferACPV2,
		string(execution.AgentAuthMode), execution.AgentAuthModeExplicit, execution.AgentProviderEnvKeys, execution.AgentProviderEnvKeyPrefixes,
	); err != nil {
		if execution.AgentAuthMode != "" {
			return "", fmt.Errorf("%w: configure agent authentication policy: %v", ErrExecutorRuntimeMismatch, err)
		}
		return "", fmt.Errorf("configure agent after Kubernetes restart: %w", err)
	}
	if err := m.provisionOpenCodeCredentials(ctx, execution, client); err != nil {
		return "", err
	}
	if _, err := client.Start(ctx); err != nil {
		return "", fmt.Errorf("start agent after Kubernetes restart: %w", err)
	}
	if refresh.AgentConfig == nil || m.sessionManager == nil {
		return "", nil
	}
	closeStagedStream, err := m.connectStagedKubernetesAgentctlStream(ctx, execution, client)
	if err != nil {
		return "", err
	}
	defer closeStagedStream()

	policy := m.resolveStartModelPolicy(ctx, execution.AgentProfileID)
	runtimeModel, _, _ := m.sessionRuntimeOverrides(ctx, execution)
	modelID := policy.Model
	if runtimeModel != "" {
		modelID = runtimeModel
	}
	var previousModelState *CachedModelState
	restoreModelState := false
	if modelID != "" {
		previousModelState = execution.GetModelState()
		execution.SetModelState(nil)
		restoreModelState = true
		defer func() {
			if restoreModelState {
				execution.SetModelState(previousModelState)
			}
		}()
	}
	result, err := m.sessionManager.InitializeSession(
		ctx, execution, client, refresh.AgentConfig, execution.ACPSessionID,
		execution.WorkspacePath, kubernetesRefreshMcpServers(refresh.McpServers),
		RestoreIdentity{
			SessionID:            execution.SessionID,
			NativeSessionID:      execution.ACPSessionID,
			OriginalWorkspace:    execution.OriginalWorkspacePath,
			TargetWorkspace:      execution.WorkspacePath,
			NativeStateReference: execution.ACPSessionID,
		},
	)
	if err != nil {
		return "", fmt.Errorf("resume ACP session after Kubernetes restart: %w", err)
	}
	if err := m.applyRestartedKubernetesModel(
		ctx, execution, client, result.SessionID, modelID,
	); err != nil {
		return "", fmt.Errorf("apply start model after Kubernetes restart: %w", err)
	}
	restoreModelState = false
	return result.SessionID, nil
}

func (m *Manager) applyRestartedKubernetesModel(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
	sessionID, modelID string,
) error {
	if modelID == "" {
		return nil
	}
	modelState, ready := sessionModelStateFromClient(client)
	if !ready {
		waitForFreshSessionModelStateFromClient(ctx, m.logger, execution, client)
		modelState, ready = sessionModelStateFromClient(client)
	}
	if !ready {
		// Keep policy evaluation independent from any late event delivered by
		// the old, still-published client while the replacement is staged.
		execution.SetModelState(nil)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("wait for replacement session model catalog: %w", ctxErr)
		}
	}
	if ready {
		execution.SetModelState(modelState)
	}
	return m.reapplySessionModelAfterResetWithClientAndState(
		ctx, execution, client, modelState, sessionID, modelID,
	)
}

func (m *Manager) connectStagedKubernetesAgentctlStream(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctlclient.Client,
) (func(), error) {
	if client == nil {
		return nil, errors.New("connect staged Kubernetes agentctl stream: client is unavailable")
	}
	if client.HasAgentStream() {
		return client.CloseUpdatesStream, nil
	}
	var mcpHandler agentctlclient.MCPHandler
	if m.streamManager != nil {
		mcpHandler = m.streamManager.mcpHandlerFor(execution)
	}
	if err := client.StreamUpdates(ctx, func(agentctlclient.AgentEvent) {}, mcpHandler, nil); err != nil {
		return nil, fmt.Errorf("connect staged Kubernetes agentctl stream: %w", err)
	}
	return client.CloseUpdatesStream, nil
}

func kubernetesRefreshMcpServers(configs []McpServerConfig) []agentctltypes.McpServer {
	servers := make([]agentctltypes.McpServer, 0, len(configs))
	for _, config := range configs {
		servers = append(servers, agentctltypes.McpServer{
			Name: config.Name, Command: config.Command, Args: append([]string(nil), config.Args...),
			URL: config.URL, Type: config.Type, Env: cloneStringMap(config.Env),
			Headers: cloneStringMap(config.Headers),
		})
	}
	return servers
}

func (m *Manager) persistActiveKubernetesRefresh(
	ctx context.Context,
	execution *AgentExecution,
	instance *ExecutorInstance,
) (func(context.Context) error, error) {
	if m.secretStore == nil || m.runningWriter == nil {
		return nil, errors.New("persist Kubernetes remote refresh: durable stores are unavailable")
	}
	persistCtx, cancelPersist := kubernetesDurableContext(ctx)
	defer cancelPersist()
	record := buildRunningFromExecution(execution, nil)
	if environment, err := m.kubernetesRuntimeEnvironment(persistCtx, record); err != nil {
		return nil, err
	} else if environment != nil {
		// Shared control owns rotation, including recovery from a consumed nonce.
		return m.persistKubernetesRefreshInventory(persistCtx, execution, instance, nil)
	}
	if getMetadataBool(record.Metadata, metadataKubernetesTaskOwned) {
		return nil, errRuntimeSecretOwner
	}
	auth, authErr := sessionRuntimeSecret(record, MetadataKeyAuthTokenSecret)
	nonceRef, nonceErr := sessionRuntimeSecret(record, MetadataKeyBootstrapNonceSecret)
	if err := errors.Join(authErr, nonceErr); err != nil {
		return nil, err
	}
	if !auth.internal || !nonceRef.internal || instance.AuthToken == "" || instance.BootstrapNonce == "" {
		return nil, errors.New("persist Kubernetes remote refresh: required secret references are incomplete")
	}
	oldToken, err := auth.reveal(persistCtx, m.secretStore)
	if err != nil {
		return nil, fmt.Errorf("reveal prior Kubernetes auth token: %w", err)
	}
	nonce, err := nonceRef.reveal(persistCtx, m.secretStore)
	if err != nil {
		return nil, fmt.Errorf("reveal Kubernetes bootstrap nonce: %w", err)
	}
	if nonce != instance.BootstrapNonce {
		return nil, errors.New("persist Kubernetes remote refresh: bootstrap nonce changed")
	}
	if err := m.secretStore.Update(auth.context(persistCtx), auth.id, &secrets.UpdateSecretRequest{Value: &instance.AuthToken}); err != nil {
		return nil, fmt.Errorf("rotate Kubernetes auth token: %w", err)
	}
	restore := func(ctx context.Context) error {
		return m.secretStore.Update(auth.context(ctx), auth.id, &secrets.UpdateSecretRequest{Value: &oldToken})
	}
	return m.persistKubernetesRefreshInventory(persistCtx, execution, instance, restore)
}

func (m *Manager) persistKubernetesRefreshInventory(
	persistCtx context.Context,
	execution *AgentExecution,
	instance *ExecutorInstance,
	restoreToken func(context.Context) error,
) (func(context.Context) error, error) {
	rollbackMetadata := execution.mergeMetadataWithRollback(kubernetesRefreshMetadata(instance.Metadata))
	restore := func(ctx context.Context) error {
		rollbackMetadata()
		if restoreToken != nil {
			return restoreToken(ctx)
		}
		return nil
	}
	if err := m.persistExecutorRunningResult(persistCtx, execution); err != nil {
		restoreCtx, cancelRestore := kubernetesDurableContext(persistCtx)
		defer cancelRestore()
		return nil, errors.Join(fmt.Errorf("persist Kubernetes refreshed inventory: %w", err), restore(restoreCtx))
	}
	rollback := func(rollbackCtx context.Context) error {
		durableRollbackCtx, cancelRollback := kubernetesDurableContext(rollbackCtx)
		defer cancelRollback()
		secretErr := restore(durableRollbackCtx)
		rowErr := m.persistExecutorRunningResult(durableRollbackCtx, execution)
		return errors.Join(secretErr, rowErr)
	}
	return rollback, nil
}

func kubernetesRefreshMetadata(metadata map[string]interface{}) map[string]interface{} {
	keys := append([]string(nil), kubernetesConnectionMetadataKeys[:]...)
	keys = append(keys,
		MetadataKeyKubernetesExecutorConfigHash,
		MetadataKeyKubernetesAgentctlRemotePort,
		MetadataKeyKubernetesContainerRestartCount,
		MetadataKeyKubernetesInventoryState,
		metadataWorkspaceSlotKeys,
		MetadataKeyIsRemote,
	)
	refreshed := make(map[string]interface{}, len(keys))
	for _, key := range keys {
		if value, exists := metadata[key]; exists {
			refreshed[key] = value
		}
	}
	return refreshed
}

// prepareRestartedProjectMCP rebuilds Pi's project file on the staged helper
// and returns evidence bound to that replacement client. Strategies without
// explicit project-delivery support keep their existing restart behavior.
func (m *Manager) prepareRestartedProjectMCP(
	ctx context.Context,
	execution *AgentExecution,
	refresh *RemoteInstanceRefresh,
	client *agentctlclient.Client,
) (*agentctltypes.ProjectMCPDelivery, error) {
	agentConfig := refresh.AgentConfig
	if agentConfig == nil {
		// A restarted helper without a recorded agent configuration keeps its
		// previous restart behavior; only an authoritative profile can opt into
		// project delivery.
		if m.profileResolver == nil || execution.AgentProfileID == "" {
			return nil, nil
		}
		var err error
		agentConfig, err = m.getAgentConfigForExecution(execution)
		if err != nil {
			return nil, err
		}
	}
	if agentConfig == nil {
		return nil, nil
	}
	rt := agentConfig.Runtime()
	if rt == nil || rt.ProjectMCPStrategy == nil {
		execution.clearProjectMCPDelivery()
		return nil, nil
	}
	if _, supported := mcpconfig.ProjectDeliveryStrategyKey(rt.ProjectMCPStrategy); !supported {
		execution.clearProjectMCPDelivery()
		return nil, nil
	}
	operation, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		return nil, err
	}
	if err := m.materializeRuntimeProjectMCPWithClient(
		ctx, execution, agentConfig, nil, execution.ExecutorType, client, nil, operation,
	); err != nil {
		return nil, err
	}
	return execution.mcpProjectDeliveryFor(client)
}
