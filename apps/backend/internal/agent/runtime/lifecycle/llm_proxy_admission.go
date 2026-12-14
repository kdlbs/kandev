package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

// resolveLLMProxyIntent binds a trusted launch intent to the exact execution
// owner before any credential resolution or executor materialization.
func (m *Manager) resolveLLMProxyIntent(req *LaunchRequest, executionID string) error {
	if req == nil || req.LLMProxy == nil {
		return nil
	}
	intent := *req.LLMProxy
	intent.Owner = llmproxy.Owner{
		SessionID:         req.SessionID,
		ExecutionID:       executionID,
		HarnessGeneration: req.DeliveryHarnessGeneration,
	}
	if err := intent.Validate(); err != nil {
		return fmt.Errorf("invalid llm proxy launch intent: %w", err)
	}
	req.LLMProxy = &intent
	if req.Metadata == nil {
		req.Metadata = map[string]interface{}{}
	}
	req.Metadata[MetadataKeyLLMProxyIntent] = intent
	return nil
}

// resolveLLMProxyExecutionIntent binds the intent on the executor create
// request, which is the shape used by workspace-only preparation.
func resolveLLMProxyExecutionIntent(req *ExecutorCreateRequest, executionID string) error {
	if req == nil || req.LLMProxy == nil {
		return nil
	}
	intent := *req.LLMProxy
	intent.Owner = llmproxy.Owner{
		SessionID:         req.SessionID,
		ExecutionID:       executionID,
		HarnessGeneration: req.DeliveryHarnessGeneration,
	}
	if err := intent.Validate(); err != nil {
		return fmt.Errorf("invalid llm proxy launch intent: %w", err)
	}
	req.LLMProxy = &intent
	if req.Metadata == nil {
		req.Metadata = map[string]interface{}{}
	}
	req.Metadata[MetadataKeyLLMProxyIntent] = intent
	return nil
}

// MetadataKeyLLMProxyIntent stores the non-secret binding intent on the
// execution so retained and replacement processes can reconcile it.
const MetadataKeyLLMProxyIntent = "llm_proxy_intent"

func restoreLLMProxyIntent(metadata map[string]interface{}) *llmproxy.Intent {
	if metadata == nil {
		return nil
	}
	raw, ok := metadata[MetadataKeyLLMProxyIntent]
	if !ok || raw == nil {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var intent llmproxy.Intent
	if err := json.Unmarshal(encoded, &intent); err != nil {
		return nil
	}
	if err := intent.Validate(); err != nil {
		return nil
	}
	return &intent
}

// admitLLMProxyLaunch fails closed before the agent process starts when the
// selected helper lacks the capability, positive control authentication, or a
// protected binding probe.
func (m *Manager) admitLLMProxyLaunch(
	ctx context.Context,
	client *agentctl.Client,
	intent *llmproxy.Intent,
) error {
	if intent == nil {
		return nil
	}
	if client == nil {
		return errors.New("llm proxy launch requires an agentctl client for the selected instance")
	}
	if err := client.RequireCapability(ctx, llmproxy.Capability); err != nil {
		return fmt.Errorf(
			"llm proxy is required but the execution runtime does not support %s; update the execution runtime before retrying: %w",
			llmproxy.Capability,
			err,
		)
	}
	if intent.Adapter != "" {
		if err := client.RequireCapability(ctx, llmproxy.AdapterCapability); err != nil {
			return fmt.Errorf(
				"llm proxy adapter %q is required but the execution runtime does not support %s; update the execution runtime before retrying: %w",
				intent.Adapter,
				llmproxy.AdapterCapability,
				err,
			)
		}
	}
	status, err := client.ProbeLLMProxyBinding(ctx, intent.Owner)
	if err != nil {
		if errors.Is(err, agentctl.ErrLLMProxyBindingAuthRequired) {
			return fmt.Errorf("%w: llm proxy binding requires authentication: %v", brokerllm.ErrAuthRequired, err)
		}
		if errors.Is(err, agentctl.ErrLLMProxyOwnerMismatch) {
			return fmt.Errorf("llm proxy binding belongs to a different execution owner: %w", err)
		}
		if errors.Is(err, agentctl.ErrLLMProxyControlAuthRequired) {
			return fmt.Errorf(
				"llm proxy requires positive authenticated instance control; configure a control credential for this execution: %w",
				err,
			)
		}
		return fmt.Errorf("llm proxy admission probe failed: %w", err)
	}
	if status.Installed {
		if status.Owner != intent.Owner {
			return fmt.Errorf("llm proxy binding belongs to a different execution owner")
		}
		if status.Mode != intent.Mode {
			return fmt.Errorf("llm proxy binding mode does not match the launch intent")
		}
	}
	return nil
}
