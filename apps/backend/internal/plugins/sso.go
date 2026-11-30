package plugins

import "github.com/kandev/kandev/internal/plugins/store"

// SSOProvider describes an active adapter declaration, not a public offer.
type SSOProvider struct {
	Key         string
	DisplayName string
	InitiateURL string
}

// SSOProviders lists valid adapter declarations before applying sign-in policy.
func (s *Service) SSOProviders() []SSOProvider {
	var out []SSOProvider
	for _, rec := range s.List() {
		if rec.Status != StatusActive {
			continue
		}
		for _, p := range rec.AuthAdapterProviders() {
			key := rec.ID + "/" + p.ID
			out = append(out, SSOProvider{
				Key:         key,
				DisplayName: p.DisplayName,
				InitiateURL: "/api/v1/auth/sso/start/" + key,
			})
		}
	}
	return out
}

// Reserve declared v2 keys even if a persisted declaration no longer validates.
func isAuthAdapterWebhook(record *store.Record, key string) bool {
	for _, provider := range record.AuthProviders {
		if provider.Callback != "" && (key == provider.Initiate || key == provider.Callback) {
			return true
		}
	}
	return false
}
