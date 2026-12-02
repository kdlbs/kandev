package runtime

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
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
// covering its provider.
func (r *ProfileExecutionResolver) applyResourceLimits(ctx context.Context, candidates []dynamic.Candidate) {
	if r.providerLimits == nil {
		return
	}
	limits := r.providerLimitMap(ctx)
	now := time.Now()
	for index := range candidates {
		candidate := &candidates[index]
		if !candidate.Enabled || candidate.ModelID == "" {
			continue
		}
		if limit, ok := limits[dynamic.ProviderOf(candidate.ModelID)]; ok {
			if until, blocked := limit.BlockedUntil(now); blocked {
				candidate.SuspendedUntil = until
			}
		}
	}
}
