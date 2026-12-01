package backendapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/plugins"
)

func deriveBrowserProofKey(masterKey []byte) []byte {
	signer := hmac.New(sha256.New, masterKey)
	_, _ = signer.Write([]byte("kandev/auth/browser-delivery/v2"))
	return signer.Sum(nil)
}

func prepareLocalLoginAtStartup(ctx context.Context, cfg *config.Config, services *Services) error {
	return services.Auth.ValidateLocalLoginOverride(ctx, func() {
		if services.Plugins != nil && cfg.Auth.CanonicalOrigin != "" {
			services.Plugins.StartSSOAdaptersForReadiness(ctx)
		}
	})
}

func installSSORecoveryGuards(services *Services) {
	if services.Plugins != nil {
		services.Plugins.SetSSOProviderLossGuard(services.Auth.PrepareSSOPluginLoss)
	}
	if services.Org != nil && services.Org.Enabled() {
		services.Org.SetRecoveryGuard(func(ctx context.Context, tx *sqlx.Tx) error {
			err := services.Auth.RequireSSORecovery(ctx, tx)
			if errors.Is(err, auth.ErrLastSSORecovery) {
				return org.ErrRecoveryAuthority
			}
			return err
		})
	}
}

func newProductionBrowserBoot(cfg *config.Config, routes authhttpmw.SSOBrowserRoutes, authService *auth.Service, pluginService *plugins.Service, key []byte) (*protectedBrowserBoot, error) {
	if !cfg.Features.Auth || cfg.Auth.CanonicalOrigin == "" {
		return nil, nil
	}
	delivery, err := auth.NewBrowserDelivery(authService, key, cfg.Auth.CanonicalOrigin)
	if err != nil {
		return nil, err
	}
	authority := productionSSOAuthority{svc: authService, plugins: pluginService}
	if cfg.Features.MultiTenancy {
		authority.tenant = org.ActiveInAuthTransaction
	}
	authService.SetSSOAdapterAvailability(authority.isActive)
	return &protectedBrowserBoot{
		routes: routes, delivery: delivery, flow: auth.NewSSOFlow(delivery, authority),
		offers:        func(ctx context.Context) []auth.SSOProvider { return authority.offers(ctx, nil) },
		linkOffers:    func(ctx context.Context, orgID string) []auth.SSOProvider { return authority.offers(ctx, &orgID) },
		adapterActive: authority.isActive,
	}, nil
}

type productionSSOAuthority struct {
	svc     *auth.Service
	plugins *plugins.Service
	tenant  auth.SSOTenantGuard
}

func (a productionSSOAuthority) Select(ctx context.Context, plugin, provider string) (auth.SSOAdapterPins, error) {
	if a.plugins != nil && a.plugins.SSOAdapterReady(plugin) {
		record, err := a.plugins.Get(plugin)
		if err == nil {
			for _, declaration := range ssoDeclarationsForRecord(record) {
				if declaration.ProviderID == provider {
					return a.svc.SelectApprovedSSOAdapter(ctx, plugin, provider, declaration.Revision)
				}
			}
		}
	}
	return auth.SSOAdapterPins{}, auth.SSOExpired
}

func (a productionSSOAuthority) Dispatch(ctx context.Context, in auth.SSOAdapterRequest) (auth.SSOAdapterResult, error) {
	return a.plugins.DispatchSSOAdapter(ctx, in)
}

func (a productionSSOAuthority) HoldSSOCompletion(ctx context.Context, in auth.SSOAdapterRequest) (func(), error) {
	return a.plugins.HoldSSOAdapter(ctx, in)
}

func (a productionSSOAuthority) PrepareAccount(ctx context.Context, in auth.SSOAdapterRequest, assertion auth.SSOAssertion) (auth.SSOAccountCommit, error) {
	return a.svc.PrepareApprovedSSOSignIn(ctx, in, assertion, a.tenant)
}

func (a productionSSOAuthority) offers(ctx context.Context, forOrg *string) []auth.SSOProvider {
	if a.svc.Mode() == auth.ModeDisabled {
		return nil
	}
	var eligible []auth.SSOProvider
	for _, declaration := range installedSSODeclarations(a.plugins) {
		if !a.plugins.SSOAdapterReady(declaration.PluginID) {
			continue
		}
		if offer, ok := a.svc.ApprovedSSOOffer(ctx, declaration.SSOProviderKey, declaration.Revision, declaration.Label, forOrg); ok {
			eligible = append(eligible, offer)
		}
	}
	return eligible
}

func (a productionSSOAuthority) isActive(key authstore.SSOProviderKey, revision string) bool {
	if a.plugins == nil || !a.plugins.SSOAdapterReady(key.PluginID) {
		return false
	}
	record, err := a.plugins.Get(key.PluginID)
	if err != nil || record.Status != plugins.StatusActive || record.AgentToolPolicyVersion != revision {
		return false
	}
	for _, provider := range record.AuthAdapterProviders() {
		if provider.ID == key.ProviderID {
			return true
		}
	}
	return false
}
