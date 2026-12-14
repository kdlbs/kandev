package backendapp

import (
	"context"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func orgAwareProxyCredentialResolver(service *secrets.Service, store secrets.SecretStore) brokerllm.CredentialResolver {
	return func(ctx context.Context, req brokerllm.ResolveRequest) (llmproxy.Credential, error) {
		if req.Task == nil || req.Ref.SecretID == "" || (req.ActorUserID == "" && !req.ActorSynthetic) {
			return llmproxy.Credential{}, brokerllm.ErrAuthRequired
		}
		ctx = authn.WithIdentity(ctx, authn.Identity{UserID: req.ActorUserID, Role: authn.Role(req.ActorRole), Synthetic: req.ActorSynthetic})
		var value string
		var err error
		if secrets.IsOrgSecretID(req.Ref.SecretID) {
			use := secrets.WorkspaceSecretUse{ActorUserID: req.ActorUserID, EnvKey: "provider.proxy"}
			if req.TaskExposure {
				if req.Session == nil || req.Session.ID == "" || req.Task.ID == "" {
					return llmproxy.Credential{}, brokerllm.ErrAuthRequired
				}
				use.TaskID = req.Task.ID
				use.SessionID = req.Session.ID
				use.AutomationRunID, _ = req.Task.Metadata[models.MetaKeyAutomationRunID].(string)
			}
			// The service refreshes the current account and tenant before policy lookup.
			// Only direct delivery to the task peer records an exposure.
			value, err = service.ResolveOrgValue(ctx, use, req.Ref.SecretID, req.Task.WorkspaceID)
		} else {
			value, err = secrets.RevealSelected(ctx, store, req.Ref.SecretID, req.Task.WorkspaceID)
		}
		if err != nil {
			return llmproxy.Credential{}, mapLLMProxyCredentialError(err)
		}
		return llmproxy.Credential{Value: value}, nil
	}
}
