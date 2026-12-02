package backendapp

import (
	agentregistry "github.com/kandev/kandev/internal/agent/registry"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	agentsettingscontroller "github.com/kandev/kandev/internal/agent/settings/controller"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/events/bus"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// wireProviderLimits installs the provider limits API, the operator provider
// block and configured allowance admission in dynamic routing, and observes
// the agent stream for request counts. It runs only while
// features.providerUsageLimits is on; with the flag off neither the API nor
// routing changes.
func wireProviderLimits(
	settings settingsstore.Repository,
	registry *agentregistry.Registry,
	tasks *sqliterepo.Repository,
	controller *agentsettingscontroller.Controller,
	resolver *agentruntime.ProfileExecutionResolver,
	eventBus bus.EventBus,
) (bus.Subscription, error) {
	usage := newUsageProviderAdapter(settings, registry)
	tiers := newProviderTierLimitService(usage, tasks)
	usage.tierLimits = tiers
	limits := newProviderLimitService(tasks, settings, usage, tiers)
	controller.SetProviderLimitService(limits)
	if resolver != nil {
		resolver.SetProviderLimitReader(tasks)
		installTierLimitAdapter(resolver, tiers, limits)
	}
	if eventBus == nil {
		return nil, nil
	}
	return tiers.Subscribe(eventBus)
}
