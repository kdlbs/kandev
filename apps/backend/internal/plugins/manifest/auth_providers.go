package manifest

import "fmt"

// AuthAdapterProviders returns unambiguous declarations for host-owned sign-in.
// Legacy declarations have no callback and are never eligible.
func (m *Manifest) AuthAdapterProviders() []AuthProvider {
	var providers []AuthProvider
	if m.Capabilities.Auth {
		m.checkAuthProviders(func(provider AuthProvider, err error) {
			if err == nil {
				providers = append(providers, provider)
			}
		})
	}
	return providers
}

func (m *Manifest) validateAuthProviders() []error {
	var errs []error
	m.checkAuthProviders(func(_ AuthProvider, err error) {
		if err != nil {
			errs = append(errs, err)
		}
	})
	return errs
}

func (m *Manifest) checkAuthProviders(check func(AuthProvider, error)) {
	if len(m.AuthProviders) == 0 {
		return
	}
	ids := make(map[string]int, len(m.AuthProviders))
	keys := make(map[string]int, len(m.AuthProviders)*2)
	for _, provider := range m.AuthProviders {
		ids[provider.ID]++
		keys[provider.Initiate]++
		keys[provider.Callback]++
	}
	webhooks := make(map[string]Webhook, len(m.Webhooks))
	for _, webhook := range m.Webhooks {
		if _, present := webhooks[webhook.Key]; present {
			keys[webhook.Key]++
		}
		webhooks[webhook.Key] = webhook
	}
	for _, provider := range m.AuthProviders {
		if provider.Callback == "" {
			continue
		}
		check(provider, m.checkAuthProvider(provider, ids[provider.ID], keys, webhooks))
	}
}

func (m *Manifest) checkAuthProvider(p AuthProvider, idCount int, keys map[string]int, webhooks map[string]Webhook) error {
	switch {
	case !m.Capabilities.Auth:
		return fmt.Errorf("auth provider %q requires capabilities.auth", p.ID)
	case !idPattern.MatchString(p.ID):
		return fmt.Errorf("invalid auth provider ID %q", p.ID)
	case idCount != 1:
		return fmt.Errorf("duplicate provider ID %q", p.ID)
	}
	for _, key := range [...]string{p.Initiate, p.Callback} {
		if !actionKeyPattern.MatchString(key) {
			return fmt.Errorf("auth provider %q has invalid webhook key %q", p.ID, key)
		}
		if keys[key] != 1 {
			return fmt.Errorf("auth provider %q has shared webhook key %q", p.ID, key)
		}
		webhook, ok := webhooks[key]
		if !ok {
			return fmt.Errorf("auth provider %q has undeclared webhook %q", p.ID, key)
		}
		if webhook.EffectiveAccess(m.APIVersion) != WebhookAccessAuthenticated {
			return fmt.Errorf("auth provider %q webhook %q must require authenticated access", p.ID, key)
		}
	}
	return nil
}
