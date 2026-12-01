package backendapp

import (
	"net/http"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authhttpmw "github.com/kandev/kandev/internal/auth/httpmw"
	"github.com/kandev/kandev/internal/webapp"
)

const bootAuthKey = "auth"

type protectedBrowserBoot struct {
	routes   authhttpmw.SSOBrowserRoutes
	delivery *auth.BrowserDelivery
}

func (b *protectedBrowserBoot) register(p routeParams) {
	b.routes.RegisterBrowserTransport(p.router, b.delivery, func(req *http.Request, route string, identity authn.Identity) (webapp.BootPayload, error) {
		ctx := authn.WithIdentity(req.Context(), identity)
		return bootPayload(ctx, req.WithContext(ctx), p, webapp.ClassifyRoute(route)), nil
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
	return webapp.NewBootPayload(route, runtime, map[string]any{
		"features":  p.features,
		bootAuthKey: p.authSvc.StateFor(req.Context(), nil),
	})
}
