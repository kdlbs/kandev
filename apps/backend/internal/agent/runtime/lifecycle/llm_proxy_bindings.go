package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/launchwrapper"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// resolveConfiguredLLMProxyIntent turns a saved executor-profile binding into
// the trusted launch intent. It runs before environment preparation so no
// legacy provider reveal, upload, or setup script can race the proxy delivery.
func (m *Manager) resolveConfiguredLLMProxyIntent(req *LaunchRequest, agentConfig agents.Agent) error {
	if req == nil || req.LLMProxy != nil || agentConfig == nil {
		return nil
	}
	bindings, err := remoteauth.ProxyBindingsFromConfig(req.ExecutorProfileConfig)
	if err != nil {
		return err
	}
	binding, ok := remoteauth.ProxyBindingFor(bindings, agentConfig.ID())
	if !ok {
		return nil
	}
	if err := remoteauth.ValidateProxyBindingsConfig(req.ExecutorProfileConfig); err != nil {
		return err
	}
	if req.AgentAuthMode != authmode.Managed || !req.AgentAuthModeExplicit {
		return fmt.Errorf(
			"%w: %s requires an explicit managed authentication mode",
			remoteauth.ErrLLMProxyBindingConfig, remoteauth.LLMProxyBindingsConfigKey)
	}
	adapter, err := qualifiedProxyAdapter(agentConfig)
	if err != nil {
		return err
	}
	intent, err := buildLLMProxyIntent(req, binding, adapter)
	if err != nil {
		return err
	}
	// Structure is validated by the parser; the owner tuple is bound later by
	// resolveLLMProxyIntent, which runs the full wire validation.
	req.LLMProxy = &intent
	return nil
}

func qualifiedProxyAdapter(agentConfig agents.Agent) (*agents.AgentProxyAdapterSpec, error) {
	adapter := agents.ProxyAdapterFor(agentConfig)
	if adapter == nil || !adapter.AnyQualified() {
		return nil, fmt.Errorf(
			"%w: agent %q has no qualified llm proxy adapter; run the real-CLI qualification before enabling it",
			remoteauth.ErrLLMProxyBindingConfig, agentConfig.ID())
	}
	return adapter, nil
}

func buildLLMProxyIntent(
	req *LaunchRequest,
	binding remoteauth.ProxyBinding,
	adapter *agents.AgentProxyAdapterSpec,
) (llmproxy.Intent, error) {
	intent := llmproxy.Intent{
		Mode:    binding.Mode,
		Adapter: adapter.ID,
		Routes:  make([]llmproxy.Route, 0, len(binding.Credentials)),
	}
	if intent.Mode == "" {
		intent.Mode = llmproxy.ModeA1Static
	}
	for _, credential := range binding.Credentials {
		if !agents.ProxyAdapterSupportsRoute(adapter, credential.RouteID) {
			return llmproxy.Intent{}, fmt.Errorf(
				"%w: route %q is not supported by the %s adapter",
				remoteauth.ErrLLMProxyBindingConfig, credential.RouteID, adapter.ID)
		}
		if credential.WorkspaceID != "" && req.WorkspaceID != "" &&
			credential.WorkspaceID != req.WorkspaceID {
			return llmproxy.Intent{}, fmt.Errorf(
				"%w: workspace selection for route %q does not match the task workspace",
				remoteauth.ErrLLMProxyBindingConfig, credential.RouteID)
		}
		intent.Routes = append(intent.Routes, llmproxy.Route{
			ID:       credential.RouteID,
			Provider: llmproxy.ProviderForRouteID(credential.RouteID),
			AuthKind: credential.AuthKind,
		})
		ref := llmproxy.CredentialRef{
			RouteID:  credential.RouteID,
			SecretID: credential.SecretID,
			HandleID: credential.HandleID,
		}
		if ref.HandleID != "" {
			ref.WorkspaceID = credential.WorkspaceID
			intent.Mode = llmproxy.ModeA2
		}
		intent.Credentials = append(intent.Credentials, ref)
	}
	return intent, nil
}

// restoreAcceptedLLMProxyIntent carries the accepted launch mechanism across a
// replacement when the latest profile no longer selects it. Exact execution
// evidence wins; the committed task-session broker record is the fallback after
// runtime-row loss.
func (m *Manager) restoreAcceptedLLMProxyIntent(ctx context.Context, req *LaunchRequest) error {
	if req == nil || req.LLMProxy != nil || req.SessionID == "" {
		return nil
	}
	if err := m.restoreLLMProxyFromExecution(req); err != nil {
		return err
	}
	if req.LLMProxy != nil {
		return nil
	}
	return m.restoreLLMProxyFromSession(ctx, req)
}

func (m *Manager) restoreLLMProxyFromExecution(req *LaunchRequest) error {
	if m.executionStore == nil {
		return nil
	}
	execution, ok := m.executionStore.GetBySessionID(req.SessionID)
	if !ok || execution == nil {
		return nil
	}
	if intent := cloneLLMProxyIntent(execution.LLMProxy); intent != nil {
		req.LLMProxy = intent
		return nil
	}
	if raw, exists := execution.MetadataSnapshot()[MetadataKeyLLMProxyIntent]; exists && raw != nil {
		return errors.New("recorded llm proxy intent is invalid")
	}
	return nil
}

func (m *Manager) restoreLLMProxyFromSession(ctx context.Context, req *LaunchRequest) error {
	if m.executorProfileReader == nil {
		return nil
	}
	session, err := m.executorProfileReader.GetTaskSession(ctx, req.SessionID)
	if err != nil {
		if errors.Is(err, models.ErrTaskSessionNotFound) {
			return nil
		}
		return fmt.Errorf("restore accepted llm proxy evidence: %w", err)
	}
	if session == nil {
		return nil
	}
	record := brokerllm.RecordFromSession(session)
	intent, ok := record.AcceptedIntent()
	if ok {
		req.LLMProxy = &intent
		return nil
	}
	if raw, exists := session.Metadata[brokerllm.MetadataKey]; exists && raw != nil {
		return errors.New("recorded llm proxy binding evidence is incomplete")
	}
	return nil
}

// restoreAcceptedLLMProxyForSession is the workspace-only-create equivalent.
func (m *Manager) restoreAcceptedLLMProxyForSession(
	ctx context.Context,
	req *LaunchRequest,
	executionID string,
) error {
	if err := m.restoreAcceptedLLMProxyIntent(ctx, req); err != nil {
		return err
	}
	if req.LLMProxy == nil {
		return nil
	}
	return m.resolveLLMProxyIntent(req, executionID)
}

// adoptPromotionLLMProxyIntent preserves a prepared proxy intent instead of
// overwriting it with a nil selection from a profile that has since changed.
func (m *Manager) adoptPromotionLLMProxyIntent(
	ctx context.Context,
	req *LaunchRequest,
	execution *AgentExecution,
) error {
	if req == nil || execution == nil {
		return nil
	}
	if req.LLMProxy == nil {
		if intent := cloneLLMProxyIntent(execution.LLMProxy); intent != nil {
			req.LLMProxy = intent
		}
	}
	if err := m.restoreAcceptedLLMProxyIntent(ctx, req); err != nil {
		return err
	}
	if req.LLMProxy == nil {
		return nil
	}
	if err := m.resolveLLMProxyIntent(req, execution.ID); err != nil {
		return err
	}
	execution.LLMProxy = req.LLMProxy
	execution.setMetadataValue(MetadataKeyLLMProxyIntent, *req.LLMProxy)
	return nil
}

func cloneLLMProxyIntent(intent *llmproxy.Intent) *llmproxy.Intent {
	if intent == nil {
		return nil
	}
	clone := *intent
	clone.Routes = append([]llmproxy.Route(nil), intent.Routes...)
	clone.Credentials = append([]llmproxy.CredentialRef(nil), intent.Credentials...)
	return &clone
}

// validateLLMProxyAdapterRuntime proves the adapter's independent runtime
// family, package, and inclusive floor against the effective launch. It runs
// after managed-runtime resolution and before any worker is created.
func validateLLMProxyAdapterRuntime(
	intent *llmproxy.Intent,
	agentConfig agents.Agent,
	evidence agents.AgentProxyRuntimeEvidence,
) error {
	if intent == nil || intent.Adapter == "" {
		return nil
	}
	adapter := agents.ProxyAdapterFor(agentConfig)
	if adapter == nil || adapter.ID != intent.Adapter {
		return errors.New("llm proxy adapter does not match the selected agent")
	}
	if !adapter.AnyQualified() {
		return fmt.Errorf("llm proxy adapter %q has no recorded qualification", adapter.ID)
	}
	variant, ok := adapter.RuntimeVariantFor(evidence.Family)
	if !ok || !variant.Qualified {
		return fmt.Errorf("llm proxy adapter %q has no qualification for runtime family %q",
			adapter.ID, evidence.Family)
	}
	if !agents.ProxyAdapterRuntimeEligibleFor(adapter, evidence) {
		if variant.RuntimePackage != "" && evidence.Package != variant.RuntimePackage {
			return fmt.Errorf("llm proxy adapter %q requires package %s; observed %q",
				adapter.ID, variant.RuntimePackage, evidence.Package)
		}
		return fmt.Errorf("llm proxy adapter %q requires observed runtime %s or newer for family %q",
			adapter.ID, variant.MinRuntimeVersion, evidence.Family)
	}
	return nil
}

// hydrateLLMProxyProviderEnvKeys rebuilds a missing or partial strip list from
// the concrete agent before a prepared restart handles ambient environment.
func (m *Manager) hydrateLLMProxyProviderEnvKeys(execution *AgentExecution) {
	if execution == nil || execution.LLMProxy == nil || execution.AgentID == "" {
		return
	}
	agentConfig, err := m.resolveLaunchableAgent(execution.AgentID)
	if err != nil || agentConfig == nil {
		return
	}
	execution.AgentProviderEnvKeys = llmProxyStripKeys(agentConfig, execution.AgentProviderEnvKeys)
	execution.AgentProviderEnvKeyPrefixes = providerEnvKeyPrefixesForMode(
		agentConfig, execution.AgentAuthMode, execution.LLMProxy)
}

// validateLLMProxyBinaryOverride rejects a proxy launch whose effective
// environment, profile launch wrapper, or executor template selects another
// binary than the qualified managed runtime.
func validateLLMProxyBinaryOverride(
	agentConfig agents.Agent,
	env map[string]string,
	wrapper launchwrapper.Spec,
	metadata map[string]interface{},
) error {
	spec := agents.ProxyAdapterFor(agentConfig)
	if spec == nil || spec.BinaryOverrideEnvVar == "" {
		return nil
	}
	req := &ExecutorCreateRequest{
		AgentConfig:   agentConfig,
		Env:           env,
		LaunchWrapper: wrapper,
		Metadata:      metadata,
	}
	if kubernetesAgentHasBinaryOverride(req, &agents.AgentStateSpec{BinaryOverrideEnvVar: spec.BinaryOverrideEnvVar}) {
		return fmt.Errorf("llm proxy adapter %q cannot use an opaque %s override",
			spec.ID, spec.BinaryOverrideEnvVar)
	}
	return nil
}
