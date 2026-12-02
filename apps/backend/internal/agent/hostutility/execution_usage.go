package hostutility

// SetProviderUsageLimitsEnabled is installed before the manager starts. OFF
// keeps profile utility prompts on the legacy request without a usage policy.
func (m *Manager) SetProviderUsageLimitsEnabled(enabled bool) { m.providerUsageLimits = enabled }
