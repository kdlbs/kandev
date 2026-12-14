package backendapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	brokerllm "github.com/kdlbs/kandev/apps/backend/internal/agent/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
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

// wireLLMProxyCredentialAuthorization connects the broker to the live secret
// authority. Workspace-scoped secrets and protected handles are rechecked on
// every install, reconnect, and Mode A2 stream.
func wireLLMProxyCredentialAuthorization(broker *brokerllm.Broker, secretsSvc *secrets.Service, store secrets.SecretStore) {
	if broker == nil || secretsSvc == nil {
		return
	}
	broker.SetCredentialResolver(orgAwareProxyCredentialResolver(secretsSvc, store))
	broker.SetCredentialAuthorizer(func(ctx context.Context, req brokerllm.ResolveRequest) error {
		if req.Task == nil {
			return brokerllm.ErrAuthRequired
		}
		if req.Ref.HasHandle() {
			handle, err := secretsSvc.ValidateLLMProxyHandleForActor(
				ctx, req.Ref.HandleID, req.Task.WorkspaceID, req.ActorUserID)
			if err != nil {
				return mapLLMProxyCredentialError(err)
			}
			if handle.RouteID != req.RouteID {
				return brokerllm.ErrAuthRequired
			}
			if req.AuthKind != "" && handle.AuthKind != string(req.AuthKind) {
				return brokerllm.ErrAuthRequired
			}
			return nil
		}
		if req.Ref.SecretID == "" {
			return brokerllm.ErrAuthRequired
		}
		if secrets.IsOrgSecretID(req.Ref.SecretID) {
			return authorizeOrgProxyCredential(ctx, secretsSvc, req)
		}
		err := secretsSvc.AuthorizeLLMProxySecretReference(
			ctx, req.Ref.SecretID, req.Task.WorkspaceID, req.ActorUserID, req.ActorSynthetic)
		return mapLLMProxyCredentialError(err)
	})
	broker.SetHandleResolver(func(ctx context.Context, req brokerllm.ResolveRequest) (llmproxy.Credential, error) {
		if req.Task == nil || !req.Ref.HasHandle() {
			return llmproxy.Credential{}, brokerllm.ErrAuthRequired
		}
		value, err := secretsSvc.RevealLLMProxyHandleForActor(
			ctx, req.Ref.HandleID, req.Task.WorkspaceID, req.ActorUserID)
		if err != nil {
			return llmproxy.Credential{}, mapLLMProxyCredentialError(err)
		}
		return llmproxy.Credential{Value: value}, nil
	})
	secretsSvc.SetLLMProxyHandleRouteValidator(
		func(_ context.Context, routeID, authKind string) (string, error) {
			_, kind, err := broker.Routes().Lookup(routeID, llmproxy.AuthKind(authKind))
			if err != nil {
				return "", err
			}
			return string(kind), nil
		})
}

func mapLLMProxyCredentialError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, secrets.ErrLLMProxyHandlesRequireAuth),
		errors.Is(err, secrets.ErrLLMProxyCredentialAuthRequired),
		errors.Is(err, secrets.ErrForbidden),
		errors.Is(err, secrets.ErrOrgSecretNotPermitted),
		errors.Is(err, secrets.ErrNotFound),
		errors.Is(err, secrets.ErrWorkspaceAccessDenied):
		return brokerllm.ErrAuthRequired
	default:
		return fmt.Errorf("%w: %v", brokerllm.ErrUnavailable, err)
	}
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

func authorizeOrgProxyCredential(ctx context.Context, service *secrets.Service, req brokerllm.ResolveRequest) error {
	if req.ActorSynthetic || req.ActorUserID == "" {
		return brokerllm.ErrAuthRequired
	}
	ctx = authn.WithIdentity(ctx, authn.Identity{UserID: req.ActorUserID, Role: authn.Role(req.ActorRole)})
	_, err := service.ResolveOrgValue(ctx, secrets.WorkspaceSecretUse{ActorUserID: req.ActorUserID, ValidateOnly: true}, req.Ref.SecretID, req.Task.WorkspaceID)
	return mapLLMProxyCredentialError(err)
}
