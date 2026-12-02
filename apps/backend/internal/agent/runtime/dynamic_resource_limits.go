package runtime

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentusage "github.com/kandev/kandev/internal/agent/usage"
)

// ProviderLimitReader supplies the operator-entered provider limit settings.
type ProviderLimitReader interface {
	ListProviderLimits(ctx context.Context) ([]dynamic.ProviderLimit, error)
}

// SetProviderLimitReader wires the operator-entered provider blocks into
// candidate resolution. It is installed before service start; nil keeps the
// existing candidate resolution.
func (r *ProfileExecutionResolver) SetProviderLimitReader(reader ProviderLimitReader) {
	r.providerLimits = reader
}

// SetLimitChecker installs configured provider allowance admission. The
// verdict is read while the candidate profile loads, before the engine takes
// its selection lock, so a slow usage read never holds routing.
func (r *ProfileExecutionResolver) SetLimitChecker(checker dynamic.LimitChecker) {
	r.limitChecker = checker
}

// SetLimitObserver installs classified-limit observation.
func (r *ProfileExecutionResolver) SetLimitObserver(observer dynamic.LimitObserver) {
	if r != nil && r.engine != nil {
		r.engine.SetLimitObserver(observer)
	}
}

// SetLimitFailureResolver installs classified-limit refinement.
func (r *ProfileExecutionResolver) SetLimitFailureResolver(resolver dynamic.LimitFailureResolver) {
	if r != nil && r.engine != nil {
		r.engine.SetLimitFailureResolver(resolver)
	}
}

// providerLimitMap loads the provider settings keyed by provider. A read
// failure answers no settings: an operator block is an addition to failure
// suspensions, so losing it never makes a suspended candidate selectable.
func (r *ProfileExecutionResolver) providerLimitMap(ctx context.Context) map[string]dynamic.ProviderLimit {
	if r.providerLimits == nil {
		return nil
	}
	limits, err := r.providerLimits.ListProviderLimits(ctx)
	if err != nil {
		return nil
	}
	byProvider := make(map[string]dynamic.ProviderLimit, len(limits))
	for _, limit := range limits {
		byProvider[dynamic.NormalizeProvider(limit.Provider)] = limit
	}
	return byProvider
}

// applyResourceLimits gives each enabled candidate the operator block
// covering its provider and, when allowance admission is installed, the reset
// of its exhausted configured allowance. An unknown allowance admits.
func (r *ProfileExecutionResolver) applyResourceLimits(ctx context.Context, sessionID string, candidates []dynamic.Candidate) {
	if r.providerLimits == nil && r.limitChecker == nil {
		return
	}
	limits := r.providerLimitMap(ctx)
	now := time.Now()
	for index := range candidates {
		candidate := &candidates[index]
		if !candidate.Enabled || candidate.ModelID == "" {
			continue
		}
		if free, known := agentusage.CatalogFreeModel(candidate.ModelID); known && free {
			candidate.CatalogFree = true
		}
		if limit, ok := limits[dynamic.ProviderOf(candidate.ModelID)]; ok {
			if until, blocked := limit.BlockedUntil(now); blocked {
				candidate.SuspendedUntil = until
			}
		}
		if r.limitChecker == nil {
			continue
		}
		verdict, err := r.limitChecker.CheckLimit(ctx, *candidate, sessionID, now)
		if err == nil && verdict.Reason != "" && verdict.RetryAt.After(now) && verdict.RetryAt.After(candidate.SuspendedUntil) {
			candidate.SuspendedUntil = verdict.RetryAt
		}
	}
}
