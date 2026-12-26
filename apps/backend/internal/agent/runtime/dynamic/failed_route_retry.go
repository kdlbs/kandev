package dynamic

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
)

// Failed-route automatic retry is the durable bookkeeping behind the
// per-profile opt-in that submits one unattended Retry route action for a
// route that a classified provider-capacity failure left in manual recovery.
// The engine only records, fences, and consumes the schedule; the
// orchestrator owns the timer and submits the route action through the same
// transaction a person uses.

// ErrFailedRouteRetryDeclined reports that a failed route may not be retried
// automatically: the route is not in a retryable recovery state, the chain
// already used its attempts, the same failure repeated, or no candidate can
// recover without an owner action.
var ErrFailedRouteRetryDeclined = errors.New("automatic failed-route retry declined")

// FailedRouteFailure identifies the classified failure that left a route in
// recovery, including the turn to alert if automatic recovery stops.
type FailedRouteFailure struct {
	ExecutionProfileID string          `json:"execution_profile_id"`
	Code               routingerr.Code `json:"code"`
	TurnID             string          `json:"turn_id,omitempty"`
}

// PendingFailedRouteRetry is one scheduled automatic retry. It belongs to the
// exhausted route generation it was scheduled for and is never carried to a
// later generation.
type PendingFailedRouteRetry struct {
	Generation int64              `json:"generation"`
	Due        time.Time          `json:"due"`
	Failure    FailedRouteFailure `json:"failure"`
}

// FailedRouteRetryChain records the automatic retries of one session since
// its last successful turn. It is carried across route generations so the
// cap and the repeated-failure stop survive the retry's own new claim and a
// backend restart.
type FailedRouteRetryChain struct {
	Attempts         int                      `json:"attempts"`
	Failures         []FailedRouteFailure     `json:"failures,omitempty"`
	Pending          *PendingFailedRouteRetry `json:"pending,omitempty"`
	LastFailedTurnID string                   `json:"last_failed_turn_id,omitempty"`
	Stopped          bool                     `json:"stopped,omitempty"`
}

func (c *FailedRouteRetryChain) empty() bool {
	return c == nil || (c.Attempts == 0 && len(c.Failures) == 0 && c.Pending == nil && c.LastFailedTurnID == "" && !c.Stopped)
}

// stopFailedRouteRetry cancels the schedule and rejects re-delivered failure
// observations for this generation. The next claim carries the attempt history
// and the current failed-turn identity.
func (p *PolicyState) stopFailedRouteRetry() {
	chain := FailedRouteRetryChain{Stopped: true}
	if old := p.FailedRouteRetry; old != nil {
		chain.Attempts, chain.Failures, chain.LastFailedTurnID = old.Attempts, old.Failures, old.LastFailedTurnID
	}
	p.FailedRouteRetry = &chain
}

// failedRouteRetryStatus reports whether a durable route status is a manual
// recovery state an automatic Retry may resume: action_required (a stopped
// candidate) or waiting (no eligible candidate remained).
func failedRouteRetryStatus(status string) bool {
	return status == routeStatusActionRequired || status == routeStatusWaiting
}

// FailedRouteRetryPending returns the schedule recorded in a route's policy
// state for its current generation. Restart recovery uses it to re-arm timers.
func FailedRouteRetryPending(state RouteState) (PendingFailedRouteRetry, bool) {
	if !failedRouteRetryStatus(state.Status) {
		return PendingFailedRouteRetry{}, false
	}
	chain := decodePolicyState(state.PolicyStateJSON).FailedRouteRetry
	if chain == nil || chain.Stopped || chain.Pending == nil || chain.Pending.Generation != state.Generation {
		return PendingFailedRouteRetry{}, false
	}
	return *chain.Pending, true
}

// FailedRouteRetryNotificationTurnID returns the failed turn that still needs
// an alert after an automatic retry stopped. Provider delivery deduplicates by
// turn ID, so startup reconciliation may publish it again after a crash.
func FailedRouteRetryNotificationTurnID(state RouteState) string {
	if !failedRouteRetryStatus(state.Status) {
		return ""
	}
	chain := decodePolicyState(state.PolicyStateJSON).FailedRouteRetry
	if chain == nil || chain.Pending != nil || !chain.Stopped {
		return ""
	}
	return chain.LastFailedTurnID
}

// StopFailedRouteRetry records that the automatic retry left the route in
// manual recovery. The turn identity remains durable for startup replay.
func (e *Engine) StopFailedRouteRetry(ctx context.Context, sessionID string, expectedGeneration int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, exists, err := e.loadStateLocked(ctx, sessionID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrRouteStateNotFound
	}
	if state.Generation != expectedGeneration {
		return ErrStaleGeneration
	}
	if !failedRouteRetryStatus(state.Status) {
		return ErrFailedRouteRetryDeclined
	}
	policyState := decodePolicyState(state.PolicyStateJSON)
	if policyState.FailedRouteRetry == nil || policyState.FailedRouteRetry.Pending != nil {
		return ErrFailedRouteRetryDeclined
	}
	chain := *policyState.FailedRouteRetry
	if chain.Stopped {
		return nil
	}
	chain.Stopped = true
	return e.persistConsumedFailedRouteRetryLocked(ctx, state, policyState, chain)
}

// carryFailedRouteRetry copies the chain's attempts and failures from the
// previous route state onto the policy state of a newly claimed generation. A
// pending schedule belongs to the old generation and is dropped.
func carryFailedRouteRetry(previousRaw, nextRaw string) string {
	previous := decodePolicyState(previousRaw).FailedRouteRetry
	if previous == nil || (previous.Attempts == 0 && len(previous.Failures) == 0 && previous.LastFailedTurnID == "") {
		return nextRaw
	}
	next := decodePolicyState(nextRaw)
	next.FailedRouteRetry = &FailedRouteRetryChain{
		Attempts:         previous.Attempts,
		Failures:         slices.Clone(previous.Failures),
		LastFailedTurnID: previous.LastFailedTurnID,
	}
	return string(mustJSON(next))
}

// ScheduleFailedRouteRetry durably records one automatic retry for the route
// generation a classified failure left in recovery. The due time is never
// earlier than now+minDelay, nor than the earliest expiry of an open circuit
// of a candidate the retry could use. A schedule already recorded for the
// same generation is returned with scheduled=false, so a redelivered failure
// never schedules twice.
func (e *Engine) ScheduleFailedRouteRetry(
	ctx context.Context,
	sessionID string,
	profile Profile,
	expectedGeneration int64,
	failure FailedRouteFailure,
	maxAttempts int,
	minDelay time.Duration,
) (PendingFailedRouteRetry, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, exists, err := e.loadStateLocked(ctx, sessionID)
	if err != nil {
		return PendingFailedRouteRetry{}, false, err
	}
	if !exists {
		return PendingFailedRouteRetry{}, false, ErrRouteStateNotFound
	}
	if state.Generation != expectedGeneration {
		return PendingFailedRouteRetry{}, false, ErrStaleGeneration
	}
	if !failedRouteRetryStatus(state.Status) {
		return PendingFailedRouteRetry{}, false, ErrFailedRouteRetryDeclined
	}
	policyState := decodePolicyState(state.PolicyStateJSON)
	chain := policyState.FailedRouteRetry
	if chain == nil {
		chain = &FailedRouteRetryChain{}
	}
	if chain.Pending != nil && chain.Pending.Generation == state.Generation {
		return *chain.Pending, false, nil
	}
	if chain.Stopped || chain.Attempts >= maxAttempts || slices.Contains(chain.Failures, failure) {
		return PendingFailedRouteRetry{}, false, ErrFailedRouteRetryDeclined
	}
	now := e.now()
	due, recoverable := e.failedRouteRetryDueLocked(profile, state, now.Add(minDelay))
	if !recoverable {
		return PendingFailedRouteRetry{}, false, ErrFailedRouteRetryDeclined
	}
	pending := PendingFailedRouteRetry{Generation: state.Generation, Due: due, Failure: failure}
	next := state
	updated := *chain
	updated.Pending = &pending
	policyState.FailedRouteRetry = &updated
	next.PolicyStateJSON = string(mustJSON(policyState))
	next.UpdatedAt = now
	if err := e.persistSnapshot(ctx, state.Status, state.PolicyStateJSON, next); err != nil {
		return PendingFailedRouteRetry{}, false, err
	}
	e.states[sessionID] = next
	return pending, true, nil
}

// failedRouteRetryDueLocked returns the earliest moment an automatic retry of
// the route can find a usable candidate. An action_required route retries its
// own candidate; a waiting route reselects from every enabled candidate. A
// candidate held until its owner releases it never recovers by waiting, so a
// route whose usable candidates are all held is not recoverable.
func (e *Engine) failedRouteRetryDueLocked(profile Profile, state RouteState, notBefore time.Time) (time.Time, bool) {
	var paceIDs map[string]bool
	if e.usesOrderedTiers(profile) {
		if tiers, err := deriveOrderedTiers(profile.Candidates); err == nil {
			paceIDs = paceCandidateIDsForTiers(tiers)
		}
	}
	var earliest time.Time
	for _, candidate := range profile.Candidates {
		if !candidate.Enabled || (state.Status == routeStatusActionRequired && candidate.ID != state.ExecutionProfileID) {
			continue
		}
		due, recoverable := e.failedRouteRetryCandidateDue(candidate, notBefore, paceIDs[candidate.ID])
		if recoverable && (earliest.IsZero() || due.Before(earliest)) {
			earliest = due
		}
	}
	return earliest, !earliest.IsZero()
}

func (e *Engine) failedRouteRetryCandidateDue(candidate Candidate, notBefore time.Time, paceTier bool) (time.Time, bool) {
	if e.circuits.IsHeld(accountBlockKey(candidate.ID)) {
		return time.Time{}, false
	}
	due := notBefore
	for _, key := range candidateCircuitKeys(candidate) {
		if key == "" {
			continue
		}
		if e.circuits.IsHeld(key) {
			return time.Time{}, false
		}
		if until, open := e.circuits.OpenUntil(key); open && until.After(due) {
			due = until
		}
	}
	if paceTier {
		due = failedRouteRetryUsageDue(candidate, due)
	}
	return due, true
}

// failedRouteRetryUsageDue keeps a pace-tier retry from firing while selection
// would still reject the candidate as usage-limited. A fresh limited reading
// waits for its proved reset, or for the reading to expire; a retry claim that
// still sees the limited reading defers the same way without spending an attempt.
func failedRouteRetryUsageDue(candidate Candidate, notBefore time.Time) time.Time {
	usage := normalizedCandidateUsage(candidate.Usage, notBefore)
	if !usage.Limited {
		return notBefore
	}
	expiry := candidate.Usage.FetchedAt.Add(maxTierUsageAge)
	if usage.ResetAtKnown && candidate.Usage.ResetAt.After(notBefore) && candidate.Usage.ResetAt.Before(expiry) {
		return candidate.Usage.ResetAt
	}
	return expiry
}

// ClaimFailedRouteRetry consumes the schedule recorded for expectedGeneration
// just before the automatic Retry is submitted: it counts the attempt and
// records its failure, then clears the schedule, in one snapshot-fenced
// write. Consuming first makes the retry at most once even across a crash. A
// schedule that is not yet due returns ErrRecoveryNotDue with its due time.
func (e *Engine) ClaimFailedRouteRetry(
	ctx context.Context,
	sessionID string,
	profile Profile,
	expectedGeneration int64,
	maxAttempts int,
) (PendingFailedRouteRetry, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, exists, err := e.loadStateLocked(ctx, sessionID)
	if err != nil {
		return PendingFailedRouteRetry{}, err
	}
	if !exists {
		return PendingFailedRouteRetry{}, ErrRouteStateNotFound
	}
	if state.Generation != expectedGeneration {
		return PendingFailedRouteRetry{}, ErrStaleGeneration
	}
	pending, ok := FailedRouteRetryPending(state)
	if !ok {
		return PendingFailedRouteRetry{}, ErrFailedRouteRetryDeclined
	}
	policyState := decodePolicyState(state.PolicyStateJSON)
	chain := *policyState.FailedRouteRetry
	due, recoverable := e.failedRouteRetryDueLocked(profile, state, pending.Due)
	if chain.Attempts >= maxAttempts || !recoverable {
		chain.LastFailedTurnID = pending.Failure.TurnID
		return pending, e.declineFailedRouteRetryLocked(ctx, state, policyState, chain)
	}
	pending.Due = due
	if e.now().Before(due) {
		return pending, ErrRecoveryNotDue
	}
	chain.Attempts++
	chain.Failures = append(slices.Clone(chain.Failures), pending.Failure)
	chain.LastFailedTurnID = pending.Failure.TurnID
	return pending, e.persistConsumedFailedRouteRetryLocked(ctx, state, policyState, chain)
}

func (e *Engine) declineFailedRouteRetryLocked(ctx context.Context, state RouteState, policyState PolicyState, chain FailedRouteRetryChain) error {
	chain.Stopped = true
	if err := e.persistConsumedFailedRouteRetryLocked(ctx, state, policyState, chain); err != nil {
		return err
	}
	return ErrFailedRouteRetryDeclined
}

func (e *Engine) persistConsumedFailedRouteRetryLocked(ctx context.Context, state RouteState, policyState PolicyState, chain FailedRouteRetryChain) error {
	chain.Pending = nil
	policyState.FailedRouteRetry = &chain
	next := state
	next.PolicyStateJSON = string(mustJSON(policyState))
	next.UpdatedAt = e.now()
	if err := e.persistSnapshot(ctx, state.Status, state.PolicyStateJSON, next); err != nil {
		return err
	}
	e.states[state.SessionID] = next
	return nil
}

// ClearFailedRouteRetry ends a session's automatic retry chain after a
// successful turn, so a later failure starts a new chain. A route without a
// chain is left untouched and costs no write.
func (e *Engine) ClearFailedRouteRetry(ctx context.Context, sessionID string, expectedGeneration int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	state, exists, err := e.loadStateLocked(ctx, sessionID)
	if err != nil || !exists {
		return err
	}
	if state.Generation != expectedGeneration {
		return ErrStaleGeneration
	}
	policyState := decodePolicyState(state.PolicyStateJSON)
	if policyState.FailedRouteRetry.empty() {
		return nil
	}
	policyState.FailedRouteRetry = nil
	next := state
	next.PolicyStateJSON = string(mustJSON(policyState))
	next.UpdatedAt = e.now()
	if err := e.persistSnapshot(ctx, state.Status, state.PolicyStateJSON, next); err != nil {
		return err
	}
	e.states[sessionID] = next
	return nil
}

// FailedRouteRetryChainFor returns a copy of the session's current chain, for
// diagnostics and tests.
func (e *Engine) FailedRouteRetryChainFor(ctx context.Context, sessionID string) (FailedRouteRetryChain, error) {
	state, exists, err := e.LoadState(ctx, sessionID)
	if err != nil || !exists {
		return FailedRouteRetryChain{}, err
	}
	var policyState PolicyState
	if state.PolicyStateJSON != "" {
		if err := json.Unmarshal([]byte(state.PolicyStateJSON), &policyState); err != nil {
			return FailedRouteRetryChain{}, err
		}
	}
	if policyState.FailedRouteRetry == nil {
		return FailedRouteRetryChain{}, nil
	}
	return *policyState.FailedRouteRetry, nil
}
