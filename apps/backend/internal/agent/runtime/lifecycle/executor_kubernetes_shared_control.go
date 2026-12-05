package lifecycle

import (
	"context"
	"errors"
	"fmt"

	kubeexecutor "github.com/kandev/kandev/internal/agent/kubernetes"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/secrets"
	corev1 "k8s.io/api/core/v1"
)

func (r *KubernetesExecutor) connectSharedKubernetesAgentctl(ctx context.Context, runtime *kubernetesRuntimeClient, req *ExecutorCreateRequest, pod *corev1.Pod, remoteID string, restarted bool) (_ *agentctl.Client, _ kubeexecutor.PortForwardSession, _ string, _ int, returnedErr error) {
	container := getMetadataString(req.Metadata, MetadataKeyKubernetesMainContainer)
	if err := r.prepareSharedKubernetesReconnect(ctx, runtime, req, pod, container, restarted); err != nil {
		return nil, nil, "", 0, err
	}
	forward, control, err := r.connectHealthyKubernetesControl(ctx, runtime, pod)
	if err != nil {
		return nil, nil, "", 0, err
	}
	defer func() { _ = forward.Close() }()
	unlock := r.lockInstance("control:" + req.TaskEnvironmentID)
	defer unlock()
	token, err := r.sharedKubernetesControlToken(ctx, req)
	if err != nil {
		return nil, nil, "", 0, err
	}
	secretID := getMetadataString(req.Metadata, MetadataKeyAuthTokenSecret)
	control.SetAuthToken(token)
	prepareNewInstance := func() error {
		return r.prepareSharedKubernetesAgentConfig(ctx, runtime, req, pod, container)
	}
	response, created, err := getOrCreateSharedKubernetesInstance(ctx, control, req, remoteID, prepareNewInstance)
	defer func() {
		if returnedErr != nil && created {
			rollbackCtx, cancel := kubernetesDurableContext(ctx)
			defer cancel()
			returnedErr = errors.Join(returnedErr, control.DeleteInstance(rollbackCtx, remoteID))
		}
	}()
	if isAgentctlAuthError(err) && req.BootstrapNonce != "" {
		token, err = control.Handshake(ctx, req.BootstrapNonce)
		if err == nil && r.secretStore != nil && secretID != "" {
			err = r.persistSharedKubernetesControlToken(ctx, secretID, token)
		}
		if err == nil {
			response, created, err = getOrCreateSharedKubernetesInstance(ctx, control, req, remoteID, prepareNewInstance)
		}
	}
	if err != nil {
		return nil, nil, "", 0, err
	}
	r.reconcileKubernetesDurableState(ctx, control, req)
	instanceForward, err := startKubernetesForward(ctx, runtime.streams, pod, uint16(response.Port))
	if err != nil {
		return nil, nil, "", 0, err
	}
	client := newKubernetesAgentctlClient(r.logger, req, response.ID, token, instanceForward.LocalPort(), response.ScopedMCPRoutes)
	if err := client.Health(ctx); err != nil {
		client.Close()
		_ = instanceForward.Close()
		return nil, nil, "", 0, err
	}
	return client, instanceForward, token, response.Port, nil
}

// prepareSharedKubernetesReconnect restores the memory-backed control credential
// when the Pod restarted without losing its disk-backed runtime volume, then
// refreshes the session credentials derived from the current request.
func (r *KubernetesExecutor) prepareSharedKubernetesReconnect(
	ctx context.Context,
	runtime *kubernetesRuntimeClient,
	req *ExecutorCreateRequest,
	pod *corev1.Pod,
	container string,
	restarted bool,
) error {
	if !restarted {
		restarted = r.kubernetesWorkerWaitingForAuthVolume(ctx, runtime, pod, container)
	}
	if restarted {
		if err := r.restoreKubernetesAuthVolume(ctx, runtime, req, pod, container); err != nil {
			return err
		}
	}
	return r.prepareSharedKubernetesCredentials(ctx, runtime, req, pod, container)
}

// getOrCreateSharedKubernetesInstance reattaches to an existing instance
// without touching its remote files. prepareNewInstance runs only before a new
// instance is created, so fresh processes receive current configuration while
// retained instances keep their edits.
func getOrCreateSharedKubernetesInstance(
	ctx context.Context,
	control kubernetesAgentctlInstanceControl,
	req *ExecutorCreateRequest,
	remoteID string,
	prepareNewInstance func() error,
) (*agentctl.CreateInstanceResponse, bool, error) {
	request := buildReconnectCreateInstanceRequest(req, remoteID)
	request.ScopedInstanceAuth = kubernetesUsesScopedInstanceAuth(req.Metadata)
	applyKubernetesDurableJournalPath(request, req)
	info, err := control.GetInstance(ctx, remoteID)
	if err == nil {
		response := &agentctl.CreateInstanceResponse{ID: info.ID, Port: info.Port, ScopedMCPRoutes: info.ScopedMCPRoutes, ScopedInstanceAuth: info.ScopedInstanceAuth}
		if err := validateKubernetesAgentctlInstanceResponse(response, request); err != nil {
			return nil, false, err
		}
		if info.TaskID != request.TaskID || info.SessionID != request.SessionID {
			return nil, false, errors.New("kubernetes instance owner does not match request")
		}
		if info.WorkspacePath != request.WorkspacePath {
			return nil, false, fmt.Errorf("kubernetes instance workspace mismatch")
		}
		if err := retainKubernetesBuiltinBinding(req); err != nil {
			return nil, false, err
		}
		return response, false, nil
	}
	if !errors.Is(err, agentctl.ErrInstanceNotFound) {
		return nil, false, err
	}
	if prepareNewInstance != nil {
		if err := prepareNewInstance(); err != nil {
			return nil, false, err
		}
	}
	response, createErr := createOrReconcileKubernetesAgentctlInstance(ctx, control, request)
	return response, true, createErr
}

func (r *KubernetesExecutor) sharedKubernetesControlToken(ctx context.Context, req *ExecutorCreateRequest) (string, error) {
	id := getMetadataString(req.Metadata, MetadataKeyAuthTokenSecret)
	if r.secretStore == nil || id == "" {
		return req.AuthToken, nil
	}
	r.mu.Lock()
	pending := r.pendingControlTokens[id]
	r.mu.Unlock()
	if pending == "" {
		var err error
		pending, err = r.secretStore.Reveal(ctx, kubernetesControlRecoverySecretID(id))
		if err != nil && !errors.Is(err, secrets.ErrNotFound) {
			return "", err
		}
	}
	if pending != "" {
		if err := r.persistSharedKubernetesControlToken(ctx, id, pending); err != nil {
			return "", err
		}
	}
	return r.secretStore.Reveal(ctx, id)
}
