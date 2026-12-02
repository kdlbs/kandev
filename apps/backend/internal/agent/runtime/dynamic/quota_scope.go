package dynamic

import "github.com/kandev/kandev/internal/agent/runtime/routingerr"

// IsGoSubscriptionQuota reports a quota failure on a non-free OpenCode Go
// model. Published free models have separate allowances from the subscription
// pool.
func IsGoSubscriptionQuota(candidate Candidate, failure *routingerr.Error) bool {
	return failure != nil && failure.Code == routingerr.CodeQuotaLimited &&
		ProviderOf(candidate.ModelID) == providerOpenCodeGo && !candidate.CatalogFree && !IsFreeModel(candidate.ModelID)
}

// shortQuotaSuspension reports a quota failure whose established provider or
// model scope also applies to the short backoff when no reset was reported.
func shortQuotaSuspension(candidate Candidate, failure *routingerr.Error, scope LimitSuspension) bool {
	if failure == nil || failure.Code != routingerr.CodeQuotaLimited {
		return false
	}
	switch scope {
	case SuspensionProvider:
		return IsGoSubscriptionQuota(candidate, failure)
	case SuspensionModel:
		return isFreeUsageQuota(candidate, failure)
	default:
		return false
	}
}

// freeUsageQuotaRules are the explicit OpenCode Free usage-limit signatures.
var freeUsageQuotaRules = map[string]bool{
	"opencode.stderr.free_usage_unlabelled.v1": true,
	"opencode.stderr.free_usage_prefixed.v1":   true,
}

// isFreeUsageQuota reports an explicit Free usage-limit notice on a free
// OpenCode Zen candidate. It never relabels a paid model or another provider.
func isFreeUsageQuota(candidate Candidate, failure *routingerr.Error) bool {
	provider := ProviderOf(candidate.ModelID)
	if failure == nil || failure.Code != routingerr.CodeQuotaLimited ||
		(provider != "opencode" && provider != "opencode-zen") ||
		(!candidate.CatalogFree && !IsFreeModel(candidate.ModelID)) {
		return false
	}
	return freeUsageQuotaRules[failure.ClassifierRule]
}
