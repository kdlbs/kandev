package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/gorilla/websocket"

	brokerllm "github.com/kandev/kandev/internal/agent/llmproxy"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

// SetLLMProxyBroker wires the Mechanism A credential broker. Nil keeps the
// legacy credential-delivery path for launches without an explicit intent.
func (m *Manager) SetLLMProxyBroker(broker *brokerllm.Broker) {
	m.llmProxyBroker = broker
}

// VerifyLLMProxyGeneration confirms the owner tuple against the live
// execution store before the broker releases credential material.
func (m *Manager) VerifyLLMProxyGeneration(
	_ context.Context,
	session *models.TaskSession,
	owner llmproxy.Owner,
) (bool, error) {
	if m.executionStore == nil || session == nil {
		return false, nil
	}
	execution, ok := m.executionStore.GetBySessionID(owner.SessionID)
	if !ok || execution == nil {
		return false, nil
	}
	if execution.ID != owner.ExecutionID || execution.TaskID != session.TaskID {
		return false, nil
	}
	return execution.DeliveryHarnessGeneration == owner.HarnessGeneration, nil
}

func shouldRevokeLLMProxyOnStop(reason string, preserveRuntime bool) bool {
	if reason == StopReasonBackendShutdown {
		return false
	}
	// Resume can reuse a retained binding. A new execution owner needs its own binding.
	return !preserveRuntime || (reason != StopReasonRecoverableAgentFailure && reason != StopReasonAgentBootstrapFailed)
}

func (m *Manager) revokeLLMProxyBinding(ctx context.Context, execution *AgentExecution) {
	if execution == nil || execution.LLMProxy == nil || m.llmProxyBroker == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return
	}
	evidence := llmProxyEvidence(ctx, execution, client)
	if _, _, err := m.llmProxyBroker.RevokeNext(ctx, evidence, client); err != nil {
		m.logger.Warn("llm proxy revocation failed; marker retained for reconnect",
			zap.Error(err))
	}
}

func llmProxyEvidence(ctx context.Context, execution *AgentExecution, client *agentctl.Client) brokerllm.PeerEvidence {
	evidence := brokerllm.PeerEvidence{
		Authenticated: true,
		InstanceID:    execution.ID,
		Owner:         execution.LLMProxy.Owner,
	}
	if client != nil && client.InstanceID() != "" {
		evidence.InstanceID = client.InstanceID()
	}
	if identity, ok := authn.IdentityFromContext(ctx); ok {
		evidence.ActorUserID = identity.UserID
		evidence.ActorRole = string(identity.Role)
		evidence.ActorSynthetic = identity.Synthetic
	}
	return evidence
}

// reconcileLLMProxyBinding reauthorizes and reinstalls the persisted binding
// for a retained, adopted, or replaced process. Mode A2 reopens its tunnel.
func (m *Manager) ensureLLMProxyExecution(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if execution == nil || execution.LLMProxy == nil {
		return nil
	}
	intent := execution.LLMProxy
	if err := m.admitLLMProxyLaunch(ctx, client, intent); err != nil {
		return err
	}
	if m.llmProxyBroker == nil {
		return errors.New("llm proxy launch requires a configured credential broker")
	}
	// Proxy delivery suppresses raw provider credentials but keeps managed
	// agent auth so the managed home and durable state policy still apply.
	status, err := client.ProbeLLMProxyBinding(ctx, intent.Owner)
	if err != nil {
		return fmt.Errorf("probe llm proxy binding: %w", err)
	}
	if !status.Installed {
		if record, ok := m.committedLLMProxyRecord(ctx, execution.SessionID); ok {
			return m.reconcileLLMProxyReplacement(ctx, execution, client, record)
		}
		return m.provisionLLMProxyOnClient(ctx, execution, intent, client)
	}
	return m.reconcileLLMProxyBinding(ctx, execution, client)
}

func (m *Manager) committedLLMProxyRecord(ctx context.Context, sessionID string) (brokerllm.Record, bool) {
	if m.executorProfileReader == nil || sessionID == "" {
		return brokerllm.Record{}, false
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return brokerllm.Record{}, false
	}
	record := brokerllm.RecordFromSession(session)
	if !record.Installed || record.RevokedThrough >= record.Generation {
		return brokerllm.Record{}, false
	}
	return record, true
}

func (m *Manager) reconcileLLMProxyReplacement(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	record brokerllm.Record,
) error {
	if m.llmProxyBroker == nil {
		return errors.New("llm proxy launch requires a configured credential broker")
	}
	evidence := llmProxyEvidence(ctx, execution, client)
	evidence.ActorUserID = record.ActorUserID
	evidence.ActorRole = record.ActorRole
	evidence.ActorSynthetic = record.ActorSynthetic
	if _, err := m.llmProxyBroker.ReconcileReplacement(ctx, evidence, client); err != nil {
		return fmt.Errorf("reconcile llm proxy replacement: %w", err)
	}
	if execution.LLMProxy.Mode == llmproxy.ModeA2 {
		if err := m.startLLMProxyTunnel(ctx, execution, evidence, client); err != nil {
			return fmt.Errorf("reopen llm proxy tunnel: %w", err)
		}
	}
	return nil
}

func (m *Manager) reconcileLLMProxyBinding(ctx context.Context, execution *AgentExecution, client *agentctl.Client) error {
	if execution == nil || execution.LLMProxy == nil || m.llmProxyBroker == nil {
		return nil
	}
	if client == nil {
		return errors.New("llm proxy reconcile requires a bound agentctl client")
	}
	evidence := llmProxyEvidence(ctx, execution, client)
	if _, err := m.llmProxyBroker.Reconcile(ctx, evidence, client); err != nil {
		return fmt.Errorf("reconcile llm proxy binding: %w", err)
	}
	if execution.LLMProxy.Mode == llmproxy.ModeA2 {
		if err := m.startLLMProxyTunnel(ctx, execution, evidence, client); err != nil {
			return fmt.Errorf("reopen llm proxy tunnel: %w", err)
		}
	}
	return nil
}

func (m *Manager) provisionLLMProxy(
	ctx context.Context,
	execution *AgentExecution,
	intent *llmproxy.Intent,
) error {
	if intent == nil {
		return nil
	}
	if m.llmProxyBroker == nil {
		return errors.New("llm proxy launch requires a configured credential broker")
	}
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	return m.provisionLLMProxyOnClient(ctx, execution, intent, client)
}

func (m *Manager) provisionLLMProxyOnClient(
	ctx context.Context,
	execution *AgentExecution,
	intent *llmproxy.Intent,
	client *agentctl.Client,
) error {
	if intent == nil {
		return nil
	}
	if m.llmProxyBroker == nil {
		return errors.New("llm proxy launch requires a configured credential broker")
	}
	if client == nil {
		return errors.New("llm proxy launch requires a bound agentctl client")
	}
	evidence := llmProxyEvidence(ctx, execution, client)
	options := brokerllm.InstallOptions{
		Mode:        intent.Mode,
		Adapter:     intent.Adapter,
		Routes:      make([]brokerllm.RouteSelection, 0, len(intent.Routes)),
		Credentials: append([]llmproxy.CredentialRef(nil), intent.Credentials...),
	}
	for _, route := range intent.Routes {
		options.Routes = append(options.Routes, brokerllm.RouteSelection{
			RouteID: route.ID, AuthKind: route.AuthKind,
		})
	}
	if _, err := m.llmProxyBroker.Install(ctx, evidence, client, options); err != nil {
		return fmt.Errorf("install llm proxy binding: %w", err)
	}
	if intent.Mode != llmproxy.ModeA2 {
		return nil
	}
	if err := m.startLLMProxyTunnel(ctx, execution, evidence, client); err != nil {
		return fmt.Errorf("start llm proxy tunnel: %w", err)
	}
	return nil
}

func (m *Manager) startLLMProxyTunnel(ctx context.Context, execution *AgentExecution, evidence brokerllm.PeerEvidence, client *agentctl.Client) error {
	if execution.RuntimeName != agentruntime.RuntimeRemoteDocker {
		return m.llmProxyBroker.StartTunnel(ctx, evidence, client)
	}
	dialer := &remoteDockerProxyDialer{execution: execution}
	dialer.initial.Store(client)
	return m.llmProxyBroker.StartTunnel(ctx, evidence, dialer)
}

type remoteDockerProxyDialer struct {
	execution *AgentExecution
	initial   atomic.Pointer[agentctl.Client]
}

func (d *remoteDockerProxyDialer) DialLLMProxyTunnel(ctx context.Context, owner llmproxy.Owner, generation uint64) (*websocket.Conn, error) {
	// Startup and adoption authenticate the supplied client before publication.
	if client := d.initial.Swap(nil); client != nil {
		return client.DialLLMProxyTunnel(ctx, owner, generation)
	}
	client, release := d.execution.AcquireAgentCtlClient()
	defer release()
	if client == nil || client.IsClosed() {
		return nil, ErrDeliveryTransportUnavailable
	}
	return client.DialLLMProxyTunnel(ctx, owner, generation)
}
