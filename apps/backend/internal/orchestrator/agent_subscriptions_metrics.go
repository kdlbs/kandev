package orchestrator

import (
	"expvar"
)

var (
	agentSubscriptionsActive        = expvar.NewMap("agent_subscriptions_active")
	agentSubscriptionWakesTotal     = expvar.NewMap("agent_subscription_wakes_total")
	agentSubscriptionWakesDiscarded = expvar.NewMap("agent_subscription_wakes_discarded_total")
)
