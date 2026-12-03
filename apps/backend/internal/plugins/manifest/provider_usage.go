package manifest

import (
	"errors"
	"regexp"
)

type ProviderUsage struct {
	Providers []string `yaml:"providers" json:"providers"`
}

var providerUsageID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func (m *Manifest) validateProviderUsage() error {
	if m.ProviderUsage == nil {
		return nil
	}
	if !m.IsManaged() {
		return errors.New("provider_usage requires runtime.type: binary")
	}
	if len(m.ProviderUsage.Providers) == 0 {
		return errors.New("provider_usage.providers must contain at least one provider")
	}
	seen := make(map[string]bool)
	for _, id := range m.ProviderUsage.Providers {
		if !providerUsageID.MatchString(id) {
			return errors.New("provider_usage.providers identifiers must match " + providerUsageID.String())
		}
		if seen[id] {
			return errors.New("provider_usage.providers must contain unique provider identifiers")
		}
		seen[id] = true
	}
	return nil
}
