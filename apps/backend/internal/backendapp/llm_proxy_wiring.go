package backendapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	brokerllm "github.com/kandev/kandev/internal/agent/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	"go.uber.org/zap"
)

// wireLLMProxyBroker builds the Mechanism A credential broker. The route
// registry is server-owned; only built-in provider origins are registered
// until an operator-owned gateway registry is supplied.
func wireLLMProxyBroker(
	setBroker func(*brokerllm.Broker),
	verifyGeneration brokerllm.GenerationVerifier,
	store brokerllm.Store,
	secretStore secrets.SecretStore,
	proxyConfig config.LLMProxyConfig,
	log *logger.Logger,
) *brokerllm.Broker {
	routes, err := brokerllm.NewBuiltinRegistry(nil)
	if err != nil {
		log.Error("llm proxy built-in routes are invalid", zap.Error(err))
		return nil
	}
	registerLLMProxyGateways(routes, proxyConfig, log)
	broker := brokerllm.NewBroker(brokerllm.BrokerConfig{
		Store:  store,
		Routes: routes,
		Resolve: func(ctx context.Context, req brokerllm.ResolveRequest) (llmproxy.Credential, error) {
			if req.Ref.SecretID == "" {
				return llmproxy.Credential{}, errors.New("llm proxy credential reference is unavailable")
			}
			if req.ActorUserID == "" && !req.ActorSynthetic {
				return llmproxy.Credential{}, errors.New("llm proxy requires an authenticated secret owner")
			}
			ctx = authn.WithIdentity(ctx, authn.Identity{
				UserID: req.ActorUserID, Role: authn.Role(req.ActorRole), Synthetic: req.ActorSynthetic,
			})
			value, err := secrets.RevealSelected(ctx, secretStore, req.Ref.SecretID, req.Task.WorkspaceID)
			if err != nil {
				if errors.Is(err, secrets.ErrNotFound) || errors.Is(err, secrets.ErrWorkspaceAccessDenied) {
					return llmproxy.Credential{}, fmt.Errorf("%w: %v", brokerllm.ErrAuthRequired, err)
				}
				return llmproxy.Credential{}, err
			}
			return llmproxy.Credential{Value: value}, nil
		},
		VerifyGeneration: verifyGeneration,
		Logger:           log,
	})
	setBroker(broker)
	return broker
}

func (p routeParams) handleLLMProxyMetrics(c *gin.Context) {
	if p.llmProxyBroker == nil {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	p.llmProxyBroker.Metrics().WritePrometheus(c.Writer)
}

func registerLLMProxyGateways(registry *brokerllm.Registry, cfg config.LLMProxyConfig, log *logger.Logger) {
	for _, gateway := range cfg.Gateways {
		entry := brokerllm.RegistryEntry{
			ID:                      gateway.ID,
			Provider:                llmproxy.ProviderGateway,
			UpstreamURL:             gateway.UpstreamURL,
			DefaultAuthKind:         llmproxy.AuthKind(gateway.DefaultAuthKind),
			AllowPrivateDestination: gateway.AllowPrivateDestination,
			PinnedAddresses:         append([]string(nil), gateway.PinnedAddresses...),
		}
		for _, kind := range gateway.AllowedAuthKinds {
			entry.AllowedAuthKinds = append(entry.AllowedAuthKinds, llmproxy.AuthKind(kind))
		}
		if err := registry.RegisterGateway(entry); err != nil {
			log.Warn("llm proxy gateway route rejected", zap.String("route", gateway.ID), zap.Error(err))
		}
	}
}
