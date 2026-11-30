package plugins

import (
	"testing"

	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/store"
)

// webhookAccess assigns access declarations to a test record's webhooks.
type webhookAccess map[string]string

func ssoRecord(id string, status string, auth bool, webhooks []string, providers []manifest.AuthProvider) *store.Record {
	return ssoRecordWithAccess(id, status, auth, webhooks, nil, providers)
}

func ssoRecordWithAccess(
	id, status string, auth bool, webhooks []string, access webhookAccess, providers []manifest.AuthProvider,
) *store.Record {
	whs := make([]manifest.Webhook, 0, len(webhooks))
	for _, k := range webhooks {
		whs = append(whs, manifest.Webhook{Key: k, Access: access[k]})
	}
	return &store.Record{
		Status: status,
		Manifest: manifest.Manifest{
			APIVersion:    manifest.CurrentAPIVersion,
			ID:            id,
			Capabilities:  manifest.Capabilities{Auth: auth},
			Webhooks:      whs,
			AuthProviders: providers,
		},
	}
}

func TestSSOProvidersProjectsOnlyUnambiguousHostAdapters(t *testing.T) {
	const providerID = "oidc"
	provider := manifest.AuthProvider{ID: providerID, DisplayName: "OIDC", Initiate: "initiate", Callback: "callback"}
	reg := NewRegistry()
	for _, pluginID := range []string{"first", "second"} {
		reg.Add(ssoRecord(pluginID, StatusActive, true, []string{"initiate", "callback"}, []manifest.AuthProvider{provider}))
	}
	reg.Add(ssoRecord("broken", StatusActive, true, []string{"initiate"}, []manifest.AuthProvider{provider}))
	reg.Add(ssoRecordWithAccess("public", StatusActive, true, []string{"initiate", "callback"},
		webhookAccess{"initiate": manifest.WebhookAccessPublic}, []manifest.AuthProvider{provider}))
	reg.Add(ssoRecord("nocap", StatusActive, false, []string{"initiate", "callback"}, []manifest.AuthProvider{provider}))
	reg.Add(ssoRecord("inactive", store.StatusDisabled, true, []string{"initiate", "callback"}, []manifest.AuthProvider{provider}))
	legacy := provider
	legacy.Callback = ""
	reg.Add(ssoRecordWithAccess("legacy", StatusActive, true, []string{"initiate"},
		webhookAccess{"initiate": manifest.WebhookAccessPublic}, []manifest.AuthProvider{legacy}))

	svc := &Service{registry: reg}
	expected := map[string]string{
		"/api/v1/auth/sso/start/first/oidc":  "first/oidc",
		"/api/v1/auth/sso/start/second/oidc": "second/oidc",
	}
	for _, got := range svc.SSOProviders() {
		want, ok := expected[got.InitiateURL]
		if !ok || got.Key != want || got.DisplayName != provider.DisplayName {
			t.Errorf("unexpected provider: %+v", got)
		}
		delete(expected, got.InitiateURL)
	}
	if len(expected) != 0 {
		t.Errorf("missing host-owned starts: %v", expected)
	}
}
