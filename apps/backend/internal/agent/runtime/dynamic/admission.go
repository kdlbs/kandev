package dynamic

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

// LimitVerdict is the mutable account capacity of one candidate at a new turn.
// Empty Reason means the candidate may be admitted.
type LimitVerdict struct {
	Reason  string
	RetryAt time.Time
}

// LimitChecker checks configured provider allowances when a candidate profile
// loads. A blocked candidate is suspended until the verdict's retry time, never
// reordered or replaced by another model. An error means the allowance is
// unknown and admits the candidate.
type LimitChecker interface {
	CheckLimit(context.Context, Candidate, string, time.Time) (LimitVerdict, error)
}

// LimitObserver records a classified provider limit against the candidate's
// account. It never changes the routing decision.
type LimitObserver interface {
	ObserveLimit(context.Context, Candidate, *routingerr.Error, time.Time)
}

// LimitSuspension names the scope a limit failure's reset belongs to.
type LimitSuspension int

const (
	// SuspensionBinding is the existing binding-wide behavior.
	SuspensionBinding LimitSuspension = iota
	// SuspensionProvider covers one provider on one credential binding.
	SuspensionProvider
	// SuspensionModel covers one model on one credential binding.
	SuspensionModel
)

// LimitFailureResolver refines a classified limit failure with account evidence
// (for example a provider key counter that separates a minute block from the
// daily reset) and reports the suspension scope its reset belongs to. A nil
// result keeps the original failure.
type LimitFailureResolver interface {
	ResolveLimitFailure(context.Context, Candidate, *routingerr.Error) (*routingerr.Error, LimitSuspension)
}

// SetLimitObserver installs classified-limit observation.
func (e *Engine) SetLimitObserver(observer LimitObserver) { e.limitObserver = observer }

// SetLimitFailureResolver installs classified-limit refinement.
func (e *Engine) SetLimitFailureResolver(resolver LimitFailureResolver) { e.limitFailure = resolver }

func (e *Engine) resolveLimitFailure(
	ctx context.Context,
	candidate Candidate,
	failure *routingerr.Error,
) (*routingerr.Error, LimitSuspension) {
	if e == nil || e.limitFailure == nil || failure == nil {
		return failure, SuspensionBinding
	}
	resolved, scope := e.limitFailure.ResolveLimitFailure(ctx, candidate, failure)
	if resolved == nil {
		return failure, scope
	}
	return resolved, scope
}

func (e *Engine) observeLimitFailure(
	ctx context.Context,
	profile Profile,
	candidateID string,
	failure *routingerr.Error,
) {
	if e == nil || e.limitObserver == nil || failure == nil {
		return
	}
	candidate, ok := candidateByID(profile, candidateID)
	if !ok {
		return
	}
	e.limitObserver.ObserveLimit(ctx, candidate, failure, e.now())
}

// openLimitScopedCircuit opens a provider- or model-scoped circuit until the
// reset of a limit failure whose scope the limit resolver established. Every
// other failure keeps the existing binding-wide circuit.
func (e *Engine) openLimitScopedCircuit(profile Profile, candidateID string, failure *routingerr.Error, scope LimitSuspension) {
	if failure == nil || scope == SuspensionBinding || routingerr.HoldsUntilRelease(failure.Code) || !qualifiesForCircuit(failure.Code) {
		e.openCircuitForFailure(profile, candidateID, failure)
		return
	}
	candidate, ok := candidateByID(profile, candidateID)
	if !ok || candidate.BindingKey == "" || candidate.ModelID == "" {
		e.openCircuitForFailure(profile, candidateID, failure)
		return
	}
	key := limitSuspensionKey(candidate, scope)
	if key == "" {
		e.openCircuitForFailure(profile, candidateID, failure)
		return
	}
	if failure.ResetHint != nil && failure.ResetHint.After(e.now()) {
		e.circuits.OpenPreservingDeadline(key, *failure.ResetHint, failure.Code)
		return
	}
	// A known quota scope also narrows the short backoff when the provider
	// reported no reset; no reset is invented for it.
	if failure.ResetHint == nil && shortQuotaSuspension(candidate, failure, scope) {
		e.circuits.OpenFailure(key, FailureOpen{Code: failure.Code, Now: e.now(), ResetHintInferred: failure.ResetHintInferred})
		return
	}
	e.openCircuitForFailure(profile, candidateID, failure)
}

// limitSuspensionKey is the circuit key of one provider or one model on the
// candidate's credential binding.
func limitSuspensionKey(candidate Candidate, scope LimitSuspension) string {
	switch scope {
	case SuspensionProvider:
		if provider := ProviderOf(candidate.ModelID); provider != "" {
			return "limit_provider:" + candidate.BindingKey + "|" + provider
		}
	case SuspensionModel:
		return "limit_model:" + candidate.BindingKey + "|" + candidate.ModelID
	}
	return ""
}

// limitSuspensionKeys are the narrow keys a limit failure may have opened for
// a candidate. They are probed together with its binding key.
func limitSuspensionKeys(candidate Candidate) []string {
	if candidate.ModelID == "" || candidate.BindingKey == "" {
		return nil
	}
	keys := make([]string, 0, 2)
	// Known free Go models keep their separate allowances and do not share the
	// Go subscription suspension.
	goFree := ProviderOf(candidate.ModelID) == providerOpenCodeGo && (candidate.CatalogFree || IsFreeModel(candidate.ModelID))
	if key := limitSuspensionKey(candidate, SuspensionProvider); key != "" && !goFree {
		keys = append(keys, key)
	}
	return append(keys, limitSuspensionKey(candidate, SuspensionModel))
}
