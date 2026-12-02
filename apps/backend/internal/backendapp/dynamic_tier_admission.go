package backendapp

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// tierLimitAdapter maps the provider tier service onto the dynamic routing
// allowance seams.
type tierLimitAdapter struct {
	tiers  *providerTierLimitService
	limits *providerLimitService
}

func installTierLimitAdapter(resolver *agentruntime.ProfileExecutionResolver, tiers *providerTierLimitService, limits *providerLimitService) {
	if resolver == nil || tiers == nil {
		return
	}
	adapter := &tierLimitAdapter{tiers: tiers, limits: limits}
	resolver.SetLimitChecker(adapter)
	resolver.SetLimitObserver(adapter)
	resolver.SetLimitFailureResolver(adapter)
}

// CheckLimit reports the first exhausted configured allowance. An error means
// the allowance is unknown, which the caller admits.
func (a *tierLimitAdapter) CheckLimit(
	ctx context.Context,
	candidate dynamicruntime.Candidate,
	sessionID string,
	now time.Time,
) (dynamicruntime.LimitVerdict, error) {
	verdict, err := a.tiers.Check(ctx, candidate.ID, sessionID, now)
	return dynamicruntime.LimitVerdict{Reason: verdict.Reason, RetryAt: verdict.RetryAt}, err
}

// ResolveLimitFailure refines a classified limit with account evidence and
// reports the scope its reset belongs to.
func (a *tierLimitAdapter) ResolveLimitFailure(
	ctx context.Context,
	candidate dynamicruntime.Candidate,
	failure *routingerr.Error,
) (*routingerr.Error, dynamicruntime.LimitSuspension) {
	resolved := a.tiers.resolveFailure(ctx, candidate, failure)
	if resolved == nil {
		resolved = failure
	}
	scope := limitSuspensionScope(candidate, failure, resolved)
	if dynamicruntime.IsGoSubscriptionQuota(candidate, resolved) && a.goAccountBound(ctx, candidate.ID) {
		// Go subscription exhaustion covers its non-free models on this
		// account, while other providers on the same credential binding and
		// known free Go models remain usable.
		scope = dynamicruntime.SuspensionProvider
	}
	// A classified quota limit on a paid model without the provider's own
	// reset waits for the provider's monthly reset, which is provider-scoped.
	if reset, ok := a.monthlyReset(ctx, candidate, resolved); ok {
		copy := *resolved
		copy.ResetHint = &reset
		return &copy, dynamicruntime.SuspensionProvider
	}
	return resolved, scope
}

// limitSuspensionScope chooses how widely a limit failure suspends routing.
func limitSuspensionScope(candidate dynamicruntime.Candidate, failure, resolved *routingerr.Error) dynamicruntime.LimitSuspension {
	if resolved != failure {
		// The OpenRouter key counter separates a minute block from the
		// account's daily free allowance. A minute block is provider scope; a
		// free daily exhaustion suspends only the failing model.
		if resolved.ClassifierRule == "account_limit.daily" && freeCandidate(candidate) {
			return dynamicruntime.SuspensionModel
		}
		return dynamicruntime.SuspensionProvider
	}
	if dynamicruntime.FailureCauseFor(candidate, failure) == dynamicruntime.CauseFreeDailyLimit &&
		(dynamicruntime.IsFreeModel(candidate.ModelID) || dynamicruntime.ModelScoped(candidate.ModelID)) {
		return dynamicruntime.SuspensionModel
	}
	return dynamicruntime.SuspensionBinding
}

func freeCandidate(candidate dynamicruntime.Candidate) bool {
	return candidate.CatalogFree || dynamicruntime.IsFreeModel(candidate.ModelID)
}

// monthlyReset returns the monthly reset for a paid-model quota failure that
// carried no reset of its own: the provider's reported monthly window, then a
// configured monthly budget, then the owner's monthly reset setting.
func (a *tierLimitAdapter) monthlyReset(ctx context.Context, candidate dynamicruntime.Candidate, failure *routingerr.Error) (time.Time, bool) {
	if failure.Code != routingerr.CodeQuotaLimited || failure.ResetHint != nil || freeCandidate(candidate) {
		return time.Time{}, false
	}
	now := time.Now()
	if a.limits != nil {
		windows := a.limits.observedWindows(ctx, providerProfile{profileID: candidate.ID, modelID: candidate.ModelID})
		if reset, ok := observedMonthlyReset(windows, now); ok {
			return reset, true
		}
	}
	if reset, ok := a.tiers.windowReset(ctx, candidate.ID, "month", now, false); ok {
		return reset, true
	}
	if a.limits == nil {
		return time.Time{}, false
	}
	limit, ok := a.limits.providerLimit(ctx, dynamicruntime.ProviderOf(candidate.ModelID))
	if !ok {
		return time.Time{}, false
	}
	reset, ok := limit.NextMonthlyReset(now)
	return reset, ok && reset.After(now)
}

// ObserveLimit records the classified limit and learns an undisclosed
// allowance off the routing path.
func (a *tierLimitAdapter) ObserveLimit(
	ctx context.Context,
	candidate dynamicruntime.Candidate,
	failure *routingerr.Error,
	at time.Time,
) {
	if failure == nil || (failure.Code != routingerr.CodeRateLimited && failure.Code != routingerr.CodeQuotaLimited) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		observation := &sqliterepo.UsageLimitObservation{
			ID: uuid.NewString(), ExecutionProfileID: candidate.ID,
			AccountKey: a.accountKey(ctx, candidate.ID), Code: string(failure.Code), ObservedAt: at,
		}
		_ = a.tiers.recordObservation(ctx, candidate, failure, observation)
	}()
}

func (a *tierLimitAdapter) accountKey(ctx context.Context, profileID string) string {
	if profile, agentType, ok := a.tiers.usage.loadProfile(ctx, profileID); ok {
		if binding, bound := a.tiers.usage.bindingFor(profile, agentType); bound && binding.accountKey != "" {
			return binding.accountKey
		}
	}
	return accountPrefixProfile + ":" + profileID
}

// goAccountBound reports that the profile's proved binding is the separate
// OpenCode Go account. An override or unavailable profile keeps the
// binding-wide scope rather than being attributed to the host account.
func (a *tierLimitAdapter) goAccountBound(ctx context.Context, profileID string) bool {
	profile, agentType, ok := a.tiers.usage.loadProfile(ctx, profileID)
	if !ok {
		return false
	}
	binding, ok := a.tiers.usage.bindingFor(profile, agentType)
	return ok && strings.HasPrefix(binding.accountKey, accountPrefixOpenCodeGo+":")
}
