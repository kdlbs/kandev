package backendapp

import (
	"context"
	"testing"

	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

type orgProxyBindingPeer struct {
	binding  llmproxy.Binding
	installs int
	onProbe  func()
}

func (p *orgProxyBindingPeer) status() llmproxy.BindingStatus {
	status := llmproxy.BindingStatus{Installed: p.installs > 0, Mode: p.binding.Mode, Owner: p.binding.Owner, Generation: p.binding.Generation}
	for _, route := range p.binding.Routes {
		status.Routes = append(status.Routes, llmproxy.RouteStatus{ID: route.ID, Provider: route.Provider, AuthKind: route.AuthKind})
	}
	return status
}
func (p *orgProxyBindingPeer) ProbeLLMProxyBinding(context.Context, llmproxy.Owner) (llmproxy.BindingStatus, error) {
	if p.onProbe != nil {
		p.onProbe()
	}
	return p.status(), nil
}
func (p *orgProxyBindingPeer) InstallLLMProxyBinding(_ context.Context, request llmproxy.InstallRequest) (llmproxy.BindingStatus, error) {
	p.binding = request.Binding
	p.installs++
	return p.status(), nil
}
func (p *orgProxyBindingPeer) RevokeLLMProxyBinding(context.Context, llmproxy.RevokeRequest) (llmproxy.BindingStatus, error) {
	p.binding = llmproxy.Binding{}
	return llmproxy.BindingStatus{}, nil
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3 AC-WORKSPACES-ORG-SECRETS-003.1
func TestOrgSecretProxyBrokerCurrentAuthorityAndExposure(t *testing.T) {
	for _, mode := range []llmproxy.Mode{llmproxy.ModeA2, llmproxy.ModeA1Static} {
		t.Run(string(mode), func(t *testing.T) {
			f := newSharedMCPFixture(t)
			admin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "current-org"})
			central, err := f.service.Create(admin, &secrets.CreateSecretRequest{Name: "proxy-central", Value: "synthetic-current-org-key", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			foreignAdmin := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin, OrgID: "foreign-org"})
			_, err = f.service.Create(foreignAdmin, &secrets.CreateSecretRequest{Name: "proxy-central", Value: "synthetic-foreign-org-key", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			currentTenant := "current-org"
			f.service.SetOrgIdentityResolver(func(_ context.Context, userID string) (authn.Identity, bool) {
				if userID == "owner" {
					return authn.Identity{UserID: userID, Role: authn.RoleAdmin, OrgID: "current-org"}, true
				}
				return authn.Identity{UserID: userID, Role: authn.RoleMember, OrgID: currentTenant}, userID == "collaborator"
			})
			require.NoError(t, f.h.taskRepo.SetTaskMetadataKey(t.Context(), "shared-mcp-task", models.MetaKeyAutomationRunID, "org-proxy-run"))
			owner := llmproxy.Owner{SessionID: "org-proxy-session", ExecutionID: "org-proxy-execution", HarnessGeneration: 3}
			require.NoError(t, f.h.taskRepo.CreateTaskSession(t.Context(), &models.TaskSession{ID: owner.SessionID, TaskID: "shared-mcp-task", State: models.TaskSessionStateRunning, AgentExecutionID: owner.ExecutionID, Metadata: map[string]interface{}{brokerllm.HarnessGenerationMetadataKey: owner.HarnessGeneration}}))
			require.NoError(t, f.h.taskRepo.UpsertExecutorRunning(t.Context(), &models.ExecutorRunning{ID: owner.ExecutionID, AgentExecutionID: owner.ExecutionID, TaskID: "shared-mcp-task", SessionID: owner.SessionID, Status: models.ExecutorRunningStatusRunning}))
			routes, err := brokerllm.NewRegistry([]brokerllm.RegistryEntry{{ID: "/openai", Provider: llmproxy.ProviderOpenAI, UpstreamURL: "https://provider.example", AllowedAuthKinds: []llmproxy.AuthKind{llmproxy.AuthBearer}, DefaultAuthKind: llmproxy.AuthBearer}}, nil)
			require.NoError(t, err)
			broker := brokerllm.NewBroker(brokerllm.BrokerConfig{Store: f.h.taskRepo, Routes: routes, Logger: f.log})
			wireLLMProxyCredentialAuthorization(broker, f.service, f.store)
			peer := &orgProxyBindingPeer{}
			evidence := brokerllm.PeerEvidence{Authenticated: true, InstanceID: "org-proxy-peer", Owner: owner, ActorUserID: "collaborator", ActorRole: string(authn.RoleMember)}
			options := brokerllm.InstallOptions{Mode: mode, Generation: 1, Routes: []brokerllm.RouteSelection{{RouteID: "/openai"}}, Credentials: []brokerllm.CredentialRef{{RouteID: "/openai", SecretID: central.ID}}}
			_, err = broker.Install(t.Context(), evidence, peer, options)
			require.NoError(t, err)
			require.Equal(t, 1, peer.installs)
			if mode == llmproxy.ModeA2 {
				require.Empty(t, peer.binding.Credentials, "backend egress binding contains no key")
				stream, resolveErr := broker.ResolveStream(t.Context(), evidence, "/openai")
				require.NoError(t, resolveErr)
				require.Equal(t, "synthetic-current-org-key", stream.Credential.Value)
				currentTenant = "foreign-org"
				stream, resolveErr = broker.ResolveStream(t.Context(), evidence, "/openai")
				require.ErrorIs(t, resolveErr, brokerllm.ErrAuthRequired)
				require.Nil(t, stream, "foreign refreshed tenant must fail before a credential reaches the stream consumer")
			} else {
				require.Len(t, peer.binding.Credentials, 1)
				require.Equal(t, "synthetic-current-org-key", peer.binding.Credentials[0].Credential.Value)
				peer.onProbe = func() { currentTenant = "foreign-org" }
				options.Generation = 2
				_, err = broker.Install(t.Context(), evidence, peer, options)
				require.ErrorIs(t, err, brokerllm.ErrAuthRequired, "probe-time tenant changes must be checked before delivery")
				require.Equal(t, 1, peer.installs)
				peer.onProbe = nil
			}
			options.Generation = 2
			_, err = broker.Install(t.Context(), evidence, peer, options)
			require.ErrorIs(t, err, brokerllm.ErrAuthRequired)
			require.Equal(t, 1, peer.installs, "foreign identity must fail before peer installation")
			currentTenant = "current-org"
			policy := secrets.AccessPolicyAdminsOnly
			_, err = f.service.UpdateOrgSecret(admin, central.ID, &secrets.UpdateSecretRequest{AccessPolicy: &policy})
			require.NoError(t, err)
			if mode == llmproxy.ModeA2 {
				stream, resolveErr := broker.ResolveStream(t.Context(), evidence, "/openai")
				require.ErrorIs(t, resolveErr, brokerllm.ErrAuthRequired)
				require.Nil(t, stream)
			}
			_, err = broker.Install(t.Context(), evidence, peer, options)
			require.ErrorIs(t, err, brokerllm.ErrAuthRequired)
			require.Equal(t, 1, peer.installs)
			uses, err := f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(t.Context(), "shared-mcp-task")
			require.NoError(t, err)
			if mode == llmproxy.ModeA2 {
				require.Empty(t, uses, "backend-only egress must not claim exposure to the task")
			} else {
				require.Len(t, uses, 1)
				require.Equal(t, secrets.OwnerKindOrg, uses[0].OwnerKind)
				require.Equal(t, owner.SessionID, uses[0].SessionID)
				require.Equal(t, "shared-mcp-workspace", uses[0].WorkspaceID)
				require.Equal(t, "org-proxy-run", uses[0].AutomationRunID)
				require.Equal(t, "collaborator", uses[0].ActorUserID)
				require.Equal(t, "provider.proxy", uses[0].EnvKey)
			}
		})
	}
}
