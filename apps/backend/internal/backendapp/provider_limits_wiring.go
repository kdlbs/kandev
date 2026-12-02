package backendapp

import (
	agentregistry "github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// wireProviderLimits installs the provider limits API and the operator
// provider block in dynamic routing. It runs only while
// features.providerUsageLimits is on; with the flag off neither the API nor
// routing changes.
func wireProviderLimits(
	settings settingsstore.Repository,
	registry *agentregistry.Registry,
	tasks *sqliterepo.Repository,
	controller *agentsettingscontroller.Controller,
	resolver *agentruntime.ProfileExecutionResolver,
) {
	usage := newUsageProviderAdapter(settings, registry)
	tiers := newProviderTierLimitService(usage, tasks)
	usage.tierLimits = tiers
	controller.SetProviderLimitService(newProviderLimitService(tasks, settings, usage, tiers))
	if resolver != nil {
		resolver.SetProviderLimitReader(tasks)
	}
}
