package plugins

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

const authResultHeader = "X-Kandev-Login-Result"

var ErrSSOAdapterProtocol = errors.New("plugins: invalid SSO adapter response")

// SSOAdapterReady reports whether the admitted runtime can serve a provider.
func (s *Service) SSOAdapterReady(plugin string) bool {
	return s.runtime != nil && s.runtime.Running(plugin)
}

// HoldSSOAdapter retains the admitted generation during the final local write.
// The caller must not perform remote I/O while holding this completion lease.
func (s *Service) HoldSSOAdapter(ctx context.Context, in auth.SSOAdapterRequest) (func(), error) {
	record, release, err := s.leaseSSOAdapter(ctx, in)
	if err != nil {
		return nil, err
	}
	if s.SSOAdapterReady(in.PluginID) {
		for _, provider := range record.AuthAdapterProviders() {
			if provider.ID == in.ProviderID {
				return release, nil
			}
		}
	}
	release()
	return nil, auth.SSOExpired
}

func (s *Service) leaseSSOAdapter(ctx context.Context, in auth.SSOAdapterRequest) (*store.Record, func(), error) {
	record, err := s.Get(in.PluginID)
	if err != nil {
		return nil, nil, auth.SSOExpired
	}
	leased, release, err := s.beginPluginDispatchContext(ctx, in.PluginID, dispatchGeneration(record))
	if err != nil {
		return nil, nil, auth.SSOExpired
	}
	if in.Pins.AdapterRevision == "" || in.Pins.AdapterRevision != leased.AgentToolPolicyVersion {
		release()
		return nil, nil, auth.SSOExpired
	}
	return leased, release, nil
}

// DispatchSSOAdapter accepts only the authority's selected active adapter
// revision. It sends a new relay request made solely from host protocol data.
func (s *Service) DispatchSSOAdapter(ctx context.Context, in auth.SSOAdapterRequest) (auth.SSOAdapterResult, error) {
	leased, release, err := s.leaseSSOAdapter(ctx, in)
	if err != nil {
		return auth.SSOAdapterResult{}, err
	}
	defer release()
	for _, provider := range leased.AuthAdapterProviders() {
		if provider.ID != in.ProviderID {
			continue
		}
		key := provider.Initiate
		if in.Callback {
			key = provider.Callback
		}
		result, err := s.InvokeWebhook(ctx, in.PluginID, newSSOProtocolRequest(key, in))
		if err != nil {
			return auth.SSOAdapterResult{}, err
		}
		return decodeSSOAdapterResponse(result, in.Callback)
	}
	return auth.SSOAdapterResult{}, auth.SSOExpired
}

func newSSOProtocolRequest(key string, in auth.SSOAdapterRequest) *pluginsdk.WebhookRequest {
	return &pluginsdk.WebhookRequest{
		WebhookKey: key, Method: http.MethodGet, Query: in.Query,
		Headers: map[string]string{
			"X-Kandev-Login-Version":                "2",
			"X-Kandev-Login-Binding":                in.Binding,
			"X-Kandev-Login-State":                  in.State,
			"X-Kandev-Login-Redirect-Uri":           in.RedirectURI,
			"X-Kandev-Login-Issuer":                 in.Pins.Issuer,
			"X-Kandev-Login-Authorization-Endpoint": in.Pins.Endpoint,
		},
	}
}

func decodeSSOAdapterResponse(resp *pluginsdk.WebhookResponse, callback bool) (auth.SSOAdapterResult, error) {
	if resp == nil {
		return auth.SSOAdapterResult{}, ErrSSOAdapterProtocol
	}
	assertion, assertionSet, assertionAmbiguous := singleSSODirective(resp.Headers, authLoginHeader)
	failure, failureSet, failureAmbiguous := singleSSODirective(resp.Headers, authResultHeader)
	location, locationSet, locationAmbiguous := singleSSODirective(resp.Headers, "Location")
	if assertionAmbiguous || failureAmbiguous || locationAmbiguous {
		return auth.SSOAdapterResult{}, ErrSSOAdapterProtocol
	}
	if failureSet {
		return decodeSSOAdapterFailure(resp.Status, failure, assertionSet || locationSet)
	}
	if callback && assertion != "" && !locationSet && resp.Status == http.StatusOK {
		return auth.SSOAdapterResult{Assertion: []byte(assertion)}, nil
	}
	if !callback && !assertionSet && location != "" && supportedSSORedirectStatus(resp.Status) {
		return auth.SSOAdapterResult{Location: location}, nil
	}
	return auth.SSOAdapterResult{}, ErrSSOAdapterProtocol
}

func decodeSSOAdapterFailure(status int32, failure string, mixed bool) (auth.SSOAdapterResult, error) {
	outcome := auth.SSOOutcome(failure)
	if mixed || status < http.StatusBadRequest || status > 599 ||
		(outcome != auth.SSOExpired && outcome != auth.SSOUnavailable) {
		return auth.SSOAdapterResult{}, ErrSSOAdapterProtocol
	}
	return auth.SSOAdapterResult{Failure: outcome}, nil
}

func supportedSSORedirectStatus(status int32) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}

func singleSSODirective(headers map[string]string, name string) (value string, present, ambiguous bool) {
	for key, candidate := range headers {
		if !strings.EqualFold(key, name) {
			continue
		}
		if present {
			return "", true, true
		}
		value, present = candidate, true
	}
	return value, present, false
}
