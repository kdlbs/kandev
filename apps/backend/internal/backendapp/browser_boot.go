package backendapp

import (
	"context"
	"net/http"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpapi "github.com/kandev/kandev/internal/auth/httpapi"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/webapp"
)

const bootAuthKey = "auth"

type protectedBrowserBoot struct {
	routes        authhttpmw.SSOBrowserRoutes
	delivery      *auth.BrowserDelivery
	flow          *auth.SSOFlow
	offers        func(context.Context) []auth.SSOProvider
	linkOffers    func(context.Context, string) []auth.SSOProvider
	adapterActive auth.SSOAdapterAvailability
}

func (b *protectedBrowserBoot) credentialTransport() *authhttpapi.BrowserCredentials {
	if b == nil {
		return nil
	}
	return &authhttpapi.BrowserCredentials{
		Delivery: b.delivery, Flow: b.flow, AllowMutation: b.routes.IsCanonicalBrowserMutation,
		LinkOffers: b.linkOffers, AdapterActive: b.adapterActive,
	}
}

func (b *protectedBrowserBoot) register(p routeParams) {
	b.routes.RegisterBrowserTransport(p.router, b.delivery, func(req *http.Request, route string, identity authn.Identity) (webapp.BootPayload, error) {
		ctx := authn.WithIdentity(req.Context(), identity)
		payload := bootPayload(ctx, req.WithContext(ctx), p, webapp.ClassifyRoute(route))
		payload.Runtime.BrowserReadbackRequired = true
		return payload, nil
	})
}

// Neither initial shell nor the fallback GET may invoke protected loaders on
// the canonical origin. Readback supplies the verified identity separately.
func initialBrowserBoot(req *http.Request, p routeParams, route webapp.RouteClassification) webapp.BootPayload {
	if p.browserBoot == nil || p.authSvc.Mode() == auth.ModeDisabled || !p.browserBoot.routes.MatchesCanonicalOrigin(req) {
		return bootPayload(req.Context(), req, p, route)
	}
	runtime := webRuntimeConfig(p.devMode, p.webTitlePrefix, req)
	runtime.BrowserReadbackRequired = true
	state := p.authSvc.StateFor(req.Context(), nil)
	if p.browserBoot.offers != nil {
		state.SSOProviders = p.browserBoot.offers(req.Context())
	}
	return webapp.NewBootPayload(route, runtime, map[string]any{
		"features":  p.features,
		bootAuthKey: state,
	})
}
