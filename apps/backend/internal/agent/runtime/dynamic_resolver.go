package runtime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agent/runtime/routingpolicy"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agent/settings/store"
)

var ErrDynamicRoutingDisabled = errors.New("dynamic agent routing is disabled")

const (
	dynamicRouteStatusActionRequired = "action_required"
	dynamicRouteStatusRetrying       = "retrying"
	dynamicRouteStatusWaiting        = "waiting"
)

// ProfileExecution is the caller-facing result of resolving a logical
// profile. Concrete callers receive the same ID for both fields. Dynamic
// callers retain their logical ID while the resolver records the concrete
// candidate that owns the downstream launch.
type ProfileExecution struct {
	LogicalProfileID   string
	ExecutionProfileID string
	AgentName          string
	RouteSessionID     string
	Generation         int64
	ProfileVersion     int64
	Profile            *agentsettingsmodels.AgentProfile
	Decision           dynamic.RouteDecision
}

// ProfileExecutionResolver is the shared profile-kind boundary. Callers pass
// one profile ID and never need to branch on the dynamic family themselves.
// It intentionally returns a route decision rather than launching an agent;
// the conductor/lifecycle layer owns downstream ACP sessions.
type ProfileExecutionResolver struct {
	profiles               store.Repository
	dynamic                store.DynamicProfileRepository
	engine                 *dynamic.Engine
	bindingResolver        *dynamic.CredentialBindingResolver
	keywordBindingResolver func(context.Context, string, *agentsettingsmodels.AgentProfile, string) dynamic.CredentialBindingDescriptor
	// modelProvider resolves the provider segment named by a harness model
	// selector. A missing lookup leaves the credential binding unqualified.
	modelProvider func(agentName, model string) string
	// billingType reads the registered adapter's authentication mechanism.
	// Stored profiles do not persist this controller-only projection, so a
	// missing lookup leaves the binding on the conservative profile scope.
	billingType func(agentName string) string
	enabled     atomic.Bool
	// candidateUsage reads the last observed provider usage for one concrete
	// profile. It never fetches; an absent observation leaves the candidate
	// unknown, which the engine ranks below measured capacity but above a
	// measured exhausted allowance.
	candidateUsage          func(string) dynamic.CandidateUsage
	sessionExcludedProvider func(context.Context, string) ([]string, error)
}

func NewProfileExecutionResolver(profiles store.Repository, engine *dynamic.Engine, enabled bool) *ProfileExecutionResolver {
	var dynamicRepo store.DynamicProfileRepository
	if repo, ok := profiles.(store.DynamicProfileRepository); ok {
		dynamicRepo = repo
	}
	resolver := &ProfileExecutionResolver{profiles: profiles, dynamic: dynamicRepo, engine: engine}
	resolver.enabled.Store(enabled)
	return resolver
}

func (r *ProfileExecutionResolver) SetEnabled(enabled bool) { r.enabled.Store(enabled) }

// SetCandidateUsageLookup supplies the last observed provider usage per
// concrete profile. The resolver only reads it while composing candidates, so
// the lookup must not perform provider I/O.
func (r *ProfileExecutionResolver) SetCandidateUsageLookup(lookup func(string) dynamic.CandidateUsage) {
	r.candidateUsage = lookup
}

// Enabled reports the effective dynamic-agent-routing flag value this
// resolver was constructed or last set with. Callers outside this package
// use it to gate durable recovery and manual route-action launch paths that
// do not otherwise pass through a selection method.
func (r *ProfileExecutionResolver) Enabled() bool { return r.enabled.Load() }

// NativeRouteOwnersEnabled gates durable non-task routes with the same ordered
// tier flag as the shared selection engine.
func (r *ProfileExecutionResolver) NativeRouteOwnersEnabled() bool {
	return r != nil && r.enabled.Load() && r.engine.OrderedTiersEnabled()
}

// SetCredentialBindingResolver supplies the installation-scoped fingerprint
// used to share provider health between concrete profiles that prove the same
// credential binding. A missing or incomplete descriptor remains isolated to
// the concrete profile through the resolver's conservative fallback.
func (r *ProfileExecutionResolver) SetCredentialBindingResolver(resolver *dynamic.CredentialBindingResolver) {
	r.bindingResolver = resolver
}

// SetModelProviderResolver supplies the inference provider named by a harness
// model selector such as "anthropic/claude-sonnet". Only harnesses that
// declare ProviderQualifiedModelAgent return a non-empty provider; every other
// harness keeps its existing credential binding.
func (r *ProfileExecutionResolver) SetModelProviderResolver(resolve func(agentName, model string) string) {
	r.modelProvider = resolve
}

// SetBillingTypeResolver supplies the registered adapter's authentication
// mechanism for profiles read from storage, where BillingType is not stored.
func (r *ProfileExecutionResolver) SetBillingTypeResolver(resolve func(agentName string) string) {
	r.billingType = resolve
}

// SetSessionExcludedProviders supplies per-session provider exclusions, such
// as an Office review's author provider. The lookup must be read-only.
func (r *ProfileExecutionResolver) SetSessionExcludedProviders(lookup func(context.Context, string) ([]string, error)) {
	r.sessionExcludedProvider = lookup
}

func (r *ProfileExecutionResolver) excludedProvidersForSession(ctx context.Context, sessionID string) (map[string]bool, error) {
	if r == nil || r.sessionExcludedProvider == nil || sessionID == "" {
		return nil, nil
	}
	providers, err := r.sessionExcludedProvider(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if len(providers) == 0 {
		return nil, nil
	}
	out := make(map[string]bool, len(providers))
	for _, provider := range providers {
		if provider = strings.TrimSpace(provider); provider != "" {
			out[provider] = true
		}
	}
	return out, nil
}

// NewConductor creates the lifecycle-facing conductor with the same engine,
// profile loader, and feature-gate state as this resolver.
func (r *ProfileExecutionResolver) NewConductor(
	downstream dynamic.DownstreamRuntime,
	options ...dynamic.ConductorOption,
) *dynamic.Conductor {
	if persistence := r.engine.ContinuationPersistence(); persistence != nil {
		options = append(options, dynamic.WithContinuationPersistence(persistence))
	}
	return dynamic.NewConductor(r.engine, r, downstream, options...)
}

// ValidateProfile performs the disabled-mode check without claiming a route
// generation or writing any durable state. Callers use it before creating a
// task session so a stored dynamic profile remains inert while the feature is
// disabled.
func (r *ProfileExecutionResolver) ValidateProfile(ctx context.Context, profileID string) error {
	if profileID == "" {
		// The ordinary launch path may resolve a workspace or workflow default
		// later. There is no profile family to gate until that resolution has
		// produced an ID.
		return nil
	}
	if r.profiles == nil {
		return errors.New("profile execution resolver has no profile store")
	}
	_, _, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return fmt.Errorf("validate profile %s: %w", profileID, err)
	}
	if agent.Name == agents.DynamicAgentID && !r.enabled.Load() {
		if _, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, "", profileID); ok {
			return fallbackErr
		}
		return ErrDynamicRoutingDisabled
	}
	return nil
}

// ResolveOfficeDynamicFallback resolves an Office identity's bound dynamic
// profile to its first enabled concrete candidate while dynamic routing is
// disabled. It returns ok=false for non-Office or non-dynamic bindings and
// while dynamic routing is enabled. It does not create route state or attempt
// fallback.
func (r *ProfileExecutionResolver) ResolveOfficeDynamicFallback(
	ctx context.Context, sessionID, logicalProfileID string,
) (ProfileExecution, bool, error) {
	if r == nil || r.profiles == nil || r.enabled.Load() || logicalProfileID == "" {
		return ProfileExecution{}, false, nil
	}
	logical, err := r.profiles.GetAgentProfile(ctx, logicalProfileID)
	if err != nil {
		return ProfileExecution{}, false, err
	}
	if logical == nil || logical.ExecutionAgentProfileID == "" {
		return ProfileExecution{}, false, nil
	}
	_, _, agent, err := r.resolveExecutionSource(ctx, logicalProfileID)
	if err != nil {
		return ProfileExecution{}, true, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{}, false, nil
	}
	concrete, err := r.firstEnabledOfficeCandidate(ctx, logicalProfileID)
	if err != nil {
		return ProfileExecution{}, true, err
	}
	if concrete == nil {
		return ProfileExecution{}, true, &dynamic.NoEligibleCandidateError{
			SessionID: sessionID, LogicalProfile: logicalProfileID,
		}
	}
	concreteAgentName, err := r.agentNameForProfile(ctx, concrete)
	if err != nil {
		return ProfileExecution{}, true, err
	}
	return ProfileExecution{
		LogicalProfileID: logicalProfileID, ExecutionProfileID: concrete.ID,
		AgentName: concreteAgentName, RouteSessionID: sessionID, Profile: concrete,
	}, true, nil
}

func (r *ProfileExecutionResolver) firstEnabledOfficeCandidate(
	ctx context.Context, logicalProfileID string,
) (*agentsettingsmodels.AgentProfile, error) {
	if r.dynamic == nil {
		return nil, errors.New("dynamic profile execution is not configured")
	}
	sourceProfileID, err := r.dynamicSourceProfileID(ctx, logicalProfileID)
	if err != nil {
		return nil, err
	}
	_, routes, err := r.dynamic.GetDynamicAgentProfile(ctx, sourceProfileID)
	if err != nil {
		return nil, fmt.Errorf("load dynamic profile %s: %w", logicalProfileID, err)
	}
	for _, route := range routes {
		if !route.Enabled {
			continue
		}
		concrete, err := r.profiles.GetAgentProfile(ctx, route.ExecutionProfileID)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, store.ErrAgentProfileDeleted) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve execution profile %s: %w", route.ExecutionProfileID, err)
		}
		if concrete == nil || concrete.DeletedAt != nil || !concrete.Enabled {
			continue
		}
		return concrete, nil
	}
	return nil, nil
}

func (r *ProfileExecutionResolver) resolveExecutionSource(
	ctx context.Context, logicalProfileID string,
) (*agentsettingsmodels.AgentProfile, *agentsettingsmodels.AgentProfile, *agentsettingsmodels.Agent, error) {
	logical, err := r.profiles.GetAgentProfile(ctx, logicalProfileID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve profile %s: %w", logicalProfileID, err)
	}
	source, err := r.resolveBoundSource(ctx, logical)
	if err != nil {
		return nil, nil, nil, err
	}
	agent, err := r.profiles.GetAgent(ctx, source.AgentID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("resolve profile family %s: %w", logicalProfileID, err)
	}
	if err := r.validateBoundProfileFamily(ctx, logical, source, agent); err != nil {
		return nil, nil, nil, err
	}
	return logical, source, agent, nil
}

func (r *ProfileExecutionResolver) resolveBoundSource(
	ctx context.Context, logical *agentsettingsmodels.AgentProfile,
) (*agentsettingsmodels.AgentProfile, error) {
	if logical.ExecutionAgentProfileID == "" {
		return logical, nil
	}
	bound, err := r.profiles.GetAgentProfile(ctx, logical.ExecutionAgentProfileID)
	if err != nil {
		return nil, fmt.Errorf("resolve bound execution profile %s: %w", logical.ExecutionAgentProfileID, err)
	}
	if bound == nil || bound.DeletedAt != nil || !bound.Enabled {
		return nil, fmt.Errorf("bound execution profile %s is unavailable", logical.ExecutionAgentProfileID)
	}
	if bound.WorkspaceID != "" && logical.WorkspaceID != "" && bound.WorkspaceID != logical.WorkspaceID {
		return nil, fmt.Errorf("bound execution profile %s belongs to another workspace", logical.ExecutionAgentProfileID)
	}
	return bound, nil
}

func (r *ProfileExecutionResolver) validateBoundProfileFamily(
	ctx context.Context,
	logical, source *agentsettingsmodels.AgentProfile,
	agent *agentsettingsmodels.Agent,
) error {
	if logical.ExecutionAgentProfileID == "" || agent.Name == agents.DynamicAgentID || r.dynamic == nil {
		return nil
	}
	config, _, err := r.dynamic.GetDynamicAgentProfile(ctx, source.ID)
	if err == nil && config != nil {
		return fmt.Errorf("bound execution profile %s has an inconsistent profile family", source.ID)
	}
	return nil
}

// ProfileAgentID returns the agent a concrete profile launches, so callers can
// tell whether two dynamic candidates run the same agent.
func (r *ProfileExecutionResolver) ProfileAgentID(ctx context.Context, profileID string) (string, error) {
	if r.profiles == nil {
		return "", errors.New("profile execution resolver has no profile store")
	}
	profile, err := r.profiles.GetAgentProfile(ctx, profileID)
	if err != nil {
		return "", fmt.Errorf("read profile %s agent: %w", profileID, err)
	}
	if profile == nil || profile.AgentID == "" {
		return "", fmt.Errorf("profile %s has no agent", profileID)
	}
	return profile.AgentID, nil
}

// ProfileName returns the display name of a concrete or dynamic profile.
func (r *ProfileExecutionResolver) ProfileName(ctx context.Context, profileID string) (string, error) {
	if r.profiles == nil {
		return "", errors.New("profile execution resolver has no profile store")
	}
	profile, err := r.profiles.GetAgentProfile(ctx, profileID)
	if err != nil {
		return "", fmt.Errorf("read profile %s name: %w", profileID, err)
	}
	if profile == nil || profile.Name == "" {
		return "", fmt.Errorf("profile %s has no name", profileID)
	}
	return profile.Name, nil
}

// ResolveExecution preserves the small utility resolver contract for callers
// that do not carry a session identity.
func (r *ProfileExecutionResolver) ResolveExecution(ctx context.Context, profileID string) (*agentsettingsmodels.AgentProfile, string, error) {
	return r.ResolveExecutionForSession(ctx, "", profileID)
}

// ProfileLabels returns safe provider/model labels for one concrete profile.
// Missing or unreadable profiles return empty labels rather than an error so
// event publication never blocks lifecycle progress.
func (r *ProfileExecutionResolver) ProfileLabels(ctx context.Context, profileID string) (string, string) {
	if r == nil || r.profiles == nil || profileID == "" {
		return "", ""
	}
	profile, err := r.profiles.GetAgentProfile(ctx, profileID)
	if err != nil || profile == nil {
		return "", ""
	}
	provider, err := r.agentNameForProfile(ctx, profile)
	if err != nil {
		provider = ""
	}
	return provider, profile.Model
}

// LoadDynamicProfile implements dynamic.ProfileLoader for the conductor. It
// returns the same ordered, fail-closed candidate view used by ordinary
// profile resolution, without claiming a route generation.
func (r *ProfileExecutionResolver) LoadDynamicProfile(ctx context.Context, profileID string) (dynamic.Profile, error) {
	return r.loadDynamicProfile(ctx, profileID, "")
}

// LoadDynamicProfileForSession retains launch locality for opt-in account keys.
func (r *ProfileExecutionResolver) LoadDynamicProfileForSession(ctx context.Context, sessionID, profileID string) (dynamic.Profile, error) {
	return r.loadDynamicProfile(ctx, profileID, sessionID)
}

// ResolveExecutionForSession resolves one logical profile for a caller that
// has a durable session identity. Concrete profiles pass through unchanged;
// dynamic profiles claim a generation and return the selected concrete row.
func (r *ProfileExecutionResolver) ResolveExecutionForSession(ctx context.Context, sessionID, profileID string) (*agentsettingsmodels.AgentProfile, string, error) {
	execution, err := r.ResolveExecutionDetails(ctx, sessionID, profileID)
	if err != nil {
		return nil, "", err
	}
	return execution.Profile, execution.ExecutionProfileID, nil
}

// ResolveScheduledExecution returns the concrete profile for an already
// selected durable route generation, or selects the first candidate when no
// route state exists yet. Callers re-dispatching an existing run use it after
// a post-start failure has advanced the route.
func (r *ProfileExecutionResolver) ResolveScheduledExecution(
	ctx context.Context, sessionID, profileID string,
) (ProfileExecution, error) {
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		return execution, fallbackErr
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source}, nil
	}
	if !r.enabled.Load() {
		return ProfileExecution{}, ErrDynamicRoutingDisabled
	}
	if r.engine == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	state, exists, err := r.engine.LoadState(ctx, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if !exists {
		return r.ResolveExecutionDetails(ctx, sessionID, profileID)
	}
	if state.ExecutionProfileID == "" {
		return r.Resolve(ctx, sessionID, profileID, state.Generation, "")
	}
	return r.executionFromDecision(ctx, profileID, sessionID, dynamic.RouteDecision{
		SessionID: sessionID, LogicalProfileID: profileID,
		ExecutionProfileID: state.ExecutionProfileID, Generation: state.Generation,
		ProfileVersion: state.ProfileVersion, Reason: "candidate_order", Status: state.Status,
	})
}

// ResolveExecutionAfterFailureForRoute applies a classified failure to the
// route's current durable generation. It is used by non-task callers that do
// not carry the generation in their event identity.
func (r *ProfileExecutionResolver) ResolveExecutionAfterFailureForRoute(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	failure *routingerr.Error,
) (ProfileExecution, error) {
	if r.engine == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	state, exists, err := r.engine.LoadState(ctx, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if !exists {
		return ProfileExecution{}, dynamic.ErrRouteStateNotFound
	}
	return r.ResolveExecutionAfterFailure(
		ctx, sessionID, profileID, currentExecutionProfileID, state.Generation, failure,
	)
}

// ResolveExecutionDetails returns the concrete profile and route metadata for
// a logical profile. Sessionless utility calls receive an isolated route ID.
func (r *ProfileExecutionResolver) ResolveExecutionDetails(ctx context.Context, sessionID, profileID string) (ProfileExecution, error) {
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		return execution, fallbackErr
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source}, nil
	}
	if !r.enabled.Load() {
		return ProfileExecution{}, ErrDynamicRoutingDisabled
	}
	// Utility calls always get an isolated route state, even when the template
	// context belongs to an already-routed task session. Reusing that session
	// would consume or fence the task's durable generation.
	routeSessionID := "utility:" + uuid.NewString()
	if r.NativeRouteOwnersEnabled() && strings.HasPrefix(sessionID, "native:") {
		routeSessionID = sessionID
	}
	decision, err := r.Resolve(ctx, routeSessionID, profileID, 0, "")
	if err != nil {
		return ProfileExecution{}, err
	}
	decision.RouteSessionID = routeSessionID
	return decision, nil
}

// ResolveExecutionAfterFailure applies a classified prompt failure and
// returns the next concrete execution profile for the same logical route.
func (r *ProfileExecutionResolver) ResolveExecutionAfterFailure(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	failure *routingerr.Error,
) (ProfileExecution, error) {
	if r.profiles == nil || r.engine == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		return execution, fallbackErr
	}
	if err := r.ValidateProfile(ctx, profileID); err != nil {
		return ProfileExecution{}, err
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source}, nil
	}
	if sessionID == "" {
		sessionID = "utility:" + uuid.NewString()
	}
	profileConfig, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	decision, err := r.engine.ApplyFailureContext(ctx, sessionID, profileConfig, expectedGeneration, currentExecutionProfileID, failure)
	if err != nil && !errors.Is(err, dynamic.ErrRecoveryPending) {
		return ProfileExecution{}, err
	}
	routeErr := err
	concrete, err := r.profiles.GetAgentProfile(ctx, decision.ExecutionProfileID)
	if err != nil {
		return ProfileExecution{}, fmt.Errorf("resolve execution profile %s: %w", decision.ExecutionProfileID, err)
	}
	concreteAgentName, err := r.agentNameForProfile(ctx, concrete)
	if err != nil {
		return ProfileExecution{}, err
	}
	return ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: decision.ExecutionProfileID,
		AgentName:      concreteAgentName,
		RouteSessionID: sessionID, Generation: decision.Generation,
		ProfileVersion: decision.ProfileVersion, Profile: concrete, Decision: decision,
	}, routeErr
}

// HoldAccountBlock keeps the concrete execution profile whose provider account
// was restricted out of later selections until its owner releases it. An error
// means the hold applies in memory but is not yet durable.
func (r *ProfileExecutionResolver) HoldAccountBlock(executionProfileID string, code routingerr.Code) error {
	if r == nil || r.engine == nil {
		return nil
	}
	return r.engine.HoldAccountBlock(executionProfileID, code)
}

// RecordFailureCircuit opens the shared resource circuit of the concrete
// candidate that produced a qualifying classified failure, without advancing
// the route. It reports whether a circuit was opened; a failure for a
// superseded generation or candidate returns dynamic.ErrStaleGeneration.
func (r *ProfileExecutionResolver) RecordFailureCircuit(
	ctx context.Context,
	sessionID, profileID, candidateID string,
	generation int64,
	failure *routingerr.Error,
) (bool, error) {
	if r == nil || r.engine == nil || sessionID == "" || profileID == "" {
		return false, nil
	}
	profile, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return false, err
	}
	return r.engine.RecordFailureCircuit(ctx, sessionID, profile, generation, candidateID, failure)
}

// ResetCircuitFailures clears the consecutive failure count of the concrete
// candidate's shared circuit after its turn completed without a provider
// error. It reports whether a count was cleared.
func (r *ProfileExecutionResolver) ResetCircuitFailures(
	ctx context.Context,
	sessionID, profileID, candidateID string,
	generation int64,
) (bool, error) {
	if r == nil || !r.Enabled() || r.engine == nil || sessionID == "" || profileID == "" {
		return false, nil
	}
	profile, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return false, err
	}
	return r.engine.ResetCircuitFailures(ctx, sessionID, profile, generation, candidateID)
}

// ReleaseAccountBlock closes the owner-release hold of one concrete execution
// profile and reports whether a hold was closed.
func (r *ProfileExecutionResolver) ReleaseAccountBlock(_ context.Context, executionProfileID string) (bool, error) {
	if r == nil || r.engine == nil {
		return false, nil
	}
	return r.engine.ReleaseAccountBlock(executionProfileID)
}

// AccountBlockHeld reads the same account-block resource key admission uses.
// The second result distinguishes an unavailable runtime from a clear profile.
func (r *ProfileExecutionResolver) AccountBlockHeld(executionProfileID string) (bool, bool) {
	if r == nil || r.engine == nil || executionProfileID == "" {
		return false, false
	}
	return r.engine.Circuits().IsHeld(dynamic.ResourceKey(dynamic.ScopeAccountBlock, executionProfileID)), true
}

// CircuitSnapshots exposes the live routing circuits to read-only surfaces.
// An unconfigured resolver reports an empty list rather than an error: the
// read says what the router is acting on, and an inert router acts on nothing.
func (r *ProfileExecutionResolver) CircuitSnapshots() []dynamic.CircuitSnapshot {
	if r == nil {
		return []dynamic.CircuitSnapshot{}
	}
	return r.engine.CircuitSnapshots()
}

// RouteAfterUnclassifiedFailure validates the logical profile and applies the
// narrow repeated-failure policy only with evidence built by a trusted task
// runtime boundary.
func (r *ProfileExecutionResolver) RouteAfterUnclassifiedFailure(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	failure *routingerr.Error,
	evidence dynamic.UnclassifiedFailureEvidence,
) (dynamic.RouteDecision, error) {
	if r.engine == nil || sessionID == "" {
		return dynamic.RouteDecision{}, errors.New("dynamic profile execution is not configured")
	}
	if err := r.ValidateProfile(ctx, profileID); err != nil {
		return dynamic.RouteDecision{}, err
	}
	profile, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return dynamic.RouteDecision{}, err
	}
	return r.engine.ApplyUnclassifiedFailureContext(
		ctx, sessionID, profile, expectedGeneration, currentExecutionProfileID, failure, evidence,
	)
}

// ClaimUnclassifiedFallbackLaunch performs the final contextual fence before
// a detached automatic successor begins launch work.
func (r *ProfileExecutionResolver) ClaimUnclassifiedFallbackLaunch(
	ctx context.Context,
	decision dynamic.RouteDecision,
	evidence dynamic.UnclassifiedFailureEvidence,
) error {
	if r == nil || r.engine == nil {
		return dynamic.ErrUnclassifiedWorkflowContextUnavailable
	}
	return r.engine.ClaimUnclassifiedFallbackLaunch(ctx, decision, evidence)
}

// UnclassifiedPolicyEnabled reports whether a concrete candidate of a logical
// profile has an enabled repeated unclassified policy. Any load failure
// reports false, so a caller keeps its ordinary behavior.
func (r *ProfileExecutionResolver) UnclassifiedPolicyEnabled(
	ctx context.Context,
	profileID, candidateID string,
) bool {
	if r == nil || profileID == "" || candidateID == "" {
		return false
	}
	profile, err := r.loadDynamicProfile(ctx, profileID, "")
	if err != nil {
		return false
	}
	return dynamic.CandidateUnclassifiedEnabled(profile, candidateID)
}

// MidTurnFailoverEnabled reports whether the dynamic profile that drives a
// route opted into automatic Try next after a mid-turn provider-capacity
// failure. The setting is read from the profile's source document, so a
// materialized Office route follows the profile it executes. Disabled
// routing, a concrete or missing profile, and any load failure report false.
func (r *ProfileExecutionResolver) MidTurnFailoverEnabled(ctx context.Context, profileID string) bool {
	if r == nil || profileID == "" || !r.enabled.Load() || r.dynamic == nil {
		return false
	}
	sourceProfileID, err := r.dynamicSourceProfileID(ctx, profileID)
	if err != nil {
		return false
	}
	config, _, err := r.dynamic.GetDynamicAgentProfile(ctx, sourceProfileID)
	return err == nil && config != nil && config.MidTurnFailoverEnabled
}

// FailedRouteAutoRetryLimit returns the automatic failed-route retry limit of
// the dynamic profile that drives a route, or zero when its opt-in is off. It
// reads the same source document as MidTurnFailoverEnabled, and every load
// failure, a concrete or missing profile, or disabled routing reports zero.
func (r *ProfileExecutionResolver) FailedRouteAutoRetryLimit(ctx context.Context, profileID string) int {
	if r == nil || profileID == "" || !r.enabled.Load() || r.dynamic == nil {
		return 0
	}
	sourceProfileID, err := r.dynamicSourceProfileID(ctx, profileID)
	if err != nil {
		return 0
	}
	config, _, err := r.dynamic.GetDynamicAgentProfile(ctx, sourceProfileID)
	if err != nil {
		return 0
	}
	return config.FailedRouteAutoRetryLimit()
}

// ClearUnclassifiedStreak removes the session-owned count after a current
// successful output/effect/turn event has been validated by the orchestrator.
func (r *ProfileExecutionResolver) ClearUnclassifiedStreak(
	ctx context.Context,
	sessionID string,
	generation int64,
	candidateID string,
) error {
	if r == nil || r.engine == nil {
		return errors.New("dynamic profile execution is not configured")
	}
	return r.engine.ClearUnclassifiedStreak(ctx, sessionID, generation, candidateID)
}

// ClearUnclassifiedStartupStreak removes a startup count only after the
// lifecycle confirms that the agent session is initialized and ready.
func (r *ProfileExecutionResolver) ClearUnclassifiedStartupStreak(
	ctx context.Context,
	sessionID string,
	generation int64,
	candidateID string,
) error {
	if r == nil || r.engine == nil {
		return errors.New("dynamic profile execution is not configured")
	}
	return r.engine.ClearUnclassifiedStartupStreak(ctx, sessionID, generation, candidateID)
}

// ResolveExisting returns the persisted concrete execution for a logical
// session without advancing its route generation. It is used by resume paths
// after a restart, where selecting again would either fence a valid session
// or silently move it to another candidate.
func (r *ProfileExecutionResolver) ResolveExisting(
	ctx context.Context,
	sessionID, profileID, executionProfileID string,
	generation, profileVersion int64,
	reason string,
) (ProfileExecution, error) {
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		return execution, fallbackErr
	}
	if err := r.ValidateProfile(ctx, profileID); err != nil {
		return ProfileExecution{}, err
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source}, nil
	}
	if executionProfileID == "" || generation <= 0 {
		return ProfileExecution{}, errors.New("dynamic session has no persisted execution profile")
	}
	if r.engine != nil && r.engine.Circuits().IsHeld(dynamic.ResourceKey(dynamic.ScopeAccountBlock, executionProfileID)) {
		return ProfileExecution{}, dynamic.ErrExecutionProfileHeld
	}
	concrete, err := r.profiles.GetAgentProfile(ctx, executionProfileID)
	if err != nil {
		return ProfileExecution{}, fmt.Errorf("resolve existing execution profile %s: %w", executionProfileID, err)
	}
	if concrete == nil || concrete.DeletedAt != nil || !concrete.Enabled {
		return ProfileExecution{}, fmt.Errorf("existing execution profile %s is unavailable", executionProfileID)
	}
	concreteAgentName, err := r.agentNameForProfile(ctx, concrete)
	if err != nil {
		return ProfileExecution{}, err
	}
	return ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: executionProfileID,
		AgentName:  concreteAgentName,
		Generation: generation, ProfileVersion: profileVersion, Profile: concrete,
		Decision: dynamic.RouteDecision{
			SessionID: sessionID, LogicalProfileID: profileID,
			ExecutionProfileID: executionProfileID, Generation: generation,
			ProfileVersion: profileVersion, Reason: reason,
		},
	}, nil
}

// ExistingExecutionIsCandidate reports whether executionProfileID is still an
// enabled concrete candidate of the dynamic profile the logical profile
// currently resolves to. Office bindings can change after a session is
// prepared; a persisted route whose concrete profile is no longer a candidate
// must be selected again instead of resuming the stale candidate.
func (r *ProfileExecutionResolver) ExistingExecutionIsCandidate(
	ctx context.Context,
	sessionID, profileID, executionProfileID string,
) (bool, error) {
	if r == nil || r.profiles == nil || executionProfileID == "" {
		return false, nil
	}
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		if fallbackErr != nil {
			return false, fallbackErr
		}
		return execution.ExecutionProfileID == executionProfileID, nil
	}
	if err := r.ValidateProfile(ctx, profileID); err != nil {
		return false, err
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return false, err
	}
	if agent.Name != agents.DynamicAgentID {
		return source.ID == executionProfileID, nil
	}
	profile, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return false, err
	}
	for _, candidate := range profile.Candidates {
		if candidate.ID == executionProfileID {
			return candidate.Enabled, nil
		}
	}
	return false, nil
}

func (r *ProfileExecutionResolver) Resolve(ctx context.Context, sessionID, profileID string, expectedGeneration int64, excludeProfileID string) (ProfileExecution, error) {
	return r.resolve(ctx, sessionID, profileID, expectedGeneration, excludeProfileID, "")
}

// ResolveWithPreference keeps the current concrete candidate for an explicit
// retry when it remains eligible. Try-next callers continue to use Resolve and
// pass the current candidate as the one-time exclusion.
func (r *ProfileExecutionResolver) ResolveWithPreference(
	ctx context.Context,
	sessionID, profileID string,
	expectedGeneration int64,
	excludeProfileID, preferredProfileID string,
) (ProfileExecution, error) {
	return r.resolve(ctx, sessionID, profileID, expectedGeneration, excludeProfileID, preferredProfileID)
}

const (
	// RouteActionAutoTryNext is the unattended Try next the orchestrator
	// submits after an opted-in mid-turn provider-capacity failure. It
	// selects exactly like try_next and records its own route reason.
	RouteActionAutoTryNext = "auto_try_next"
	// RouteReasonAutoProviderFailover is the route reason of that selection.
	RouteReasonAutoProviderFailover = "auto_provider_failover"
	// RouteActionAutoRetry is the unattended Retry the orchestrator submits
	// for an opted-in failed route. It resumes or reselects exactly like
	// retry and records its own route reason.
	RouteActionAutoRetry = "auto_retry"
	// RouteReasonAutoFailedRouteRetry is the route reason of that retry.
	RouteReasonAutoFailedRouteRetry = dynamic.ReasonAutoFailedRouteRetry
	// routeReasonManualRetry identifies a person restarting a waiting route.
	routeReasonManualRetry = dynamic.ReasonManualRetry
)

// ResolveRouteAction applies a manual route action to the durable route
// state. Retry resumes the current generation, even when its policy deadline
// has not elapsed; try-next claims a new generation and excludes the current
// candidate. The caller can then launch the returned concrete profile through
// the normal conductor path.
func (r *ProfileExecutionResolver) ResolveRouteAction(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	action string,
) (ProfileExecution, error) {
	if r.profiles == nil {
		return ProfileExecution{}, errors.New("profile execution resolver has no profile store")
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		return ProfileExecution{LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source}, nil
	}
	if !r.enabled.Load() {
		return ProfileExecution{}, ErrDynamicRoutingDisabled
	}
	if r.dynamic == nil || r.engine == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	if sessionID == "" {
		return ProfileExecution{}, errors.New("dynamic route action requires a session")
	}

	switch action {
	case "retry":
		return r.resolveRetryRouteAction(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, "")
	case RouteActionAutoRetry:
		return r.resolveRetryRouteAction(
			ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, RouteReasonAutoFailedRouteRetry,
		)
	case "try_next", "skip":
		return r.resolveSkipRouteAction(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, "manual_skip")
	case RouteActionAutoTryNext:
		return r.resolveSkipRouteAction(
			ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, RouteReasonAutoProviderFailover,
		)
	case "cancel_wait", "stop":
		return r.resolveCancelRouteAction(ctx, sessionID, profileID, expectedGeneration, action)
	default:
		return ProfileExecution{}, fmt.Errorf("unsupported dynamic route action %q", action)
	}
}

// MarkRouteActive completes a claimed route's starting phase after the
// asynchronous agent process-start callback confirms success.
func (r *ProfileExecutionResolver) MarkRouteActive(ctx context.Context, sessionID string, expectedGeneration int64) error {
	if r.engine == nil {
		return errors.New("dynamic profile execution is not configured")
	}
	return r.engine.MarkActive(ctx, sessionID, expectedGeneration)
}

// MarkRouteActionRequired transitions a claimed route to durable
// action_required regardless of its current status. Callers use this so a
// launch failure after a generation claim always exposes a recovery action
// instead of leaving the route stuck at "starting".
func (r *ProfileExecutionResolver) MarkRouteActionRequired(
	ctx context.Context,
	sessionID string,
	expectedGeneration int64,
	reason string,
) (dynamic.RouteDecision, error) {
	if r.engine == nil {
		return dynamic.RouteDecision{}, errors.New("dynamic profile execution is not configured")
	}
	return r.engine.MarkActionRequired(ctx, sessionID, expectedGeneration, reason)
}

// resolveRetryRouteAction resumes the current generation's candidate. A
// route left waiting because no candidate was eligible has no candidate to
// resume, so Retry reselects in candidate order, exactly as the next launch
// would. A non-empty reason replaces the recorded route reason (the
// automatic retry); a person's Retry keeps the engine's reasons.
func (r *ProfileExecutionResolver) resolveRetryRouteAction(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	reason string,
) (ProfileExecution, error) {
	state, exists, err := r.engine.LoadState(ctx, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if exists && state.Generation != expectedGeneration {
		return ProfileExecution{}, dynamic.ErrStaleGeneration
	}
	if !exists {
		return r.resolveWithReason(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, reason)
	}
	switch {
	case state.Status == dynamicRouteStatusRetrying:
		// A retry can survive a process restart without its in-memory owner.
		// Reclaim it only when this process does not own the launch.
		if r.engine.OwnsRetryClaim(sessionID, expectedGeneration) {
			return ProfileExecution{}, dynamic.ErrRecoveryPending
		}
		reclaimed, reclaimErr := r.engine.ReclaimRetrying(ctx, sessionID, expectedGeneration)
		if reclaimErr != nil {
			return ProfileExecution{}, reclaimErr
		}
		if reclaimed {
			return r.resolveWithReason(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, reason)
		}
		return ProfileExecution{}, dynamic.ErrRecoveryPending
	case state.ExecutionProfileID == "" && (state.Status == dynamicRouteStatusWaiting ||
		state.Status == dynamicRouteStatusActionRequired):
		return r.reselectRouteWithoutCandidate(ctx, sessionID, profileID, expectedGeneration, reason)
	}
	decision, resumeErr := r.engine.ResumePendingNow(ctx, sessionID, expectedGeneration)
	if resumeErr == nil {
		if reason != "" {
			decision.Reason = reason
		}
		return r.executionFromDecisionWithRecovery(ctx, profileID, sessionID, decision)
	}
	if !errors.Is(resumeErr, dynamic.ErrRouteStateNotFound) {
		return ProfileExecution{}, resumeErr
	}
	return r.resolveWithReason(ctx, sessionID, profileID, currentExecutionProfileID, expectedGeneration, reason)
}

// reselectRouteWithoutCandidate claims the next generation of a route with no
// selected candidate, in candidate order and without excluding any
// candidate. A candidate whose circuit is still open stays ineligible, so the
// route can return to waiting.
func (r *ProfileExecutionResolver) reselectRouteWithoutCandidate(
	ctx context.Context,
	sessionID, profileID string,
	expectedGeneration int64,
	reason string,
) (ProfileExecution, error) {
	profileConfig, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if reason == "" {
		reason = routeReasonManualRetry
	}
	decision, err := r.engine.SelectContextWithReason(ctx, sessionID, profileConfig, expectedGeneration, "", reason)
	if err != nil {
		return ProfileExecution{}, err
	}
	return r.executionFromDecision(ctx, profileID, sessionID, decision)
}

// resolveWithReason retries the current candidate through the ordinary
// resolution and, for the automatic retry, records its route reason.
func (r *ProfileExecutionResolver) resolveWithReason(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	reason string,
) (ProfileExecution, error) {
	execution, err := r.resolve(ctx, sessionID, profileID, expectedGeneration, "", currentExecutionProfileID)
	if err == nil && reason != "" {
		execution.Decision.Reason = reason
	}
	return execution, err
}

func (r *ProfileExecutionResolver) resolveSkipRouteAction(
	ctx context.Context,
	sessionID, profileID, currentExecutionProfileID string,
	expectedGeneration int64,
	reason string,
) (ProfileExecution, error) {
	if state, exists, err := r.engine.LoadState(ctx, sessionID); err != nil {
		return ProfileExecution{}, err
	} else if exists && state.Generation == expectedGeneration && state.Status == dynamicRouteStatusRetrying {
		if r.engine.OwnsRetryClaim(sessionID, expectedGeneration) {
			return ProfileExecution{}, dynamic.ErrRecoveryPending
		}
		reclaimed, reclaimErr := r.engine.ReclaimRetrying(ctx, sessionID, expectedGeneration)
		if reclaimErr != nil {
			return ProfileExecution{}, reclaimErr
		}
		if !reclaimed {
			return ProfileExecution{}, dynamic.ErrRecoveryPending
		}
	}
	profileConfig, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if currentExecutionProfileID == "" {
		state, exists, stateErr := r.engine.LoadState(ctx, sessionID)
		if stateErr != nil {
			return ProfileExecution{}, stateErr
		}
		if exists {
			currentExecutionProfileID = state.ExecutionProfileID
		}
	}
	decision, err := r.engine.SelectContextWithReason(
		ctx, sessionID, profileConfig, expectedGeneration, currentExecutionProfileID, reason,
	)
	if err != nil {
		return ProfileExecution{}, err
	}
	return r.executionFromDecision(ctx, profileID, sessionID, decision)
}

func (r *ProfileExecutionResolver) resolveCancelRouteAction(
	ctx context.Context,
	sessionID, profileID string,
	expectedGeneration int64,
	action string,
) (ProfileExecution, error) {
	reason := "manual_cancel_wait"
	if action == "stop" {
		reason = "manual_stop"
	}
	state, exists, err := r.engine.LoadState(ctx, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if exists && state.Generation == expectedGeneration && state.Status == dynamicRouteStatusRetrying {
		if r.engine.OwnsRetryClaim(sessionID, expectedGeneration) {
			return ProfileExecution{}, dynamic.ErrRecoveryPending
		}
		reclaimed, reclaimErr := r.engine.ReclaimRetrying(ctx, sessionID, expectedGeneration)
		if reclaimErr != nil {
			return ProfileExecution{}, reclaimErr
		}
		if !reclaimed {
			return ProfileExecution{}, dynamic.ErrRecoveryPending
		}
	}
	decision, err := r.engine.CancelPending(ctx, sessionID, expectedGeneration, reason)
	if err != nil {
		return ProfileExecution{}, err
	}
	if decision.ExecutionProfileID == "" {
		return ProfileExecution{
			LogicalProfileID: profileID, RouteSessionID: sessionID,
			Generation: decision.Generation, ProfileVersion: decision.ProfileVersion,
			Decision: decision,
		}, nil
	}
	return r.executionFromDecision(ctx, profileID, sessionID, decision)
}

// ResumePendingRoute advances a due durable policy wait/retry without
// selecting another generation. It is used by the orchestrator's recovery
// scheduler after the persisted deadline has elapsed.
func (r *ProfileExecutionResolver) ResumePendingRoute(
	ctx context.Context,
	sessionID string,
	expectedGeneration int64,
) (ProfileExecution, error) {
	if r.engine == nil || r.profiles == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	if !r.enabled.Load() {
		return ProfileExecution{}, ErrDynamicRoutingDisabled
	}
	state, exists, err := r.engine.LoadState(ctx, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if !exists {
		return ProfileExecution{}, dynamic.ErrRouteStateNotFound
	}
	decision, err := r.engine.ResumePending(ctx, sessionID, expectedGeneration)
	if err != nil {
		return ProfileExecution{}, err
	}
	return r.executionFromDecisionWithRecovery(ctx, state.LogicalProfileID, sessionID, decision)
}

// MarkRouteRecoveryActionRequired returns a claimed "retrying" route to
// manual recovery after its resumed launch failed.
func (r *ProfileExecutionResolver) MarkRouteRecoveryActionRequired(
	ctx context.Context,
	sessionID string,
	expectedGeneration int64,
) error {
	if r.engine == nil {
		return nil
	}
	return r.engine.MarkRecoveryActionRequired(ctx, sessionID, expectedGeneration)
}

func (r *ProfileExecutionResolver) executionFromDecisionWithRecovery(
	ctx context.Context,
	profileID, sessionID string,
	decision dynamic.RouteDecision,
) (ProfileExecution, error) {
	execution, err := r.executionFromDecision(ctx, profileID, sessionID, decision)
	if err == nil || decision.Status != dynamicRouteStatusRetrying {
		return execution, err
	}
	if recoveryErr := r.MarkRouteRecoveryActionRequired(ctx, sessionID, decision.Generation); recoveryErr != nil {
		return ProfileExecution{}, fmt.Errorf("%w; restore route recovery: %v", err, recoveryErr)
	}
	return ProfileExecution{}, fmt.Errorf("%w: %v", dynamic.ErrRecoveryPending, err)
}

func (r *ProfileExecutionResolver) resolve(
	ctx context.Context,
	sessionID, profileID string,
	expectedGeneration int64,
	excludeProfileID, preferredProfileID string,
) (ProfileExecution, error) {
	if r.profiles == nil {
		return ProfileExecution{}, errors.New("profile execution resolver has no profile store")
	}
	if execution, ok, fallbackErr := r.ResolveOfficeDynamicFallback(ctx, sessionID, profileID); ok {
		return execution, fallbackErr
	}
	_, source, agent, err := r.resolveExecutionSource(ctx, profileID)
	if err != nil {
		return ProfileExecution{}, err
	}
	if agent.Name != agents.DynamicAgentID {
		excluded, excludeErr := r.excludedProvidersForSession(ctx, sessionID)
		if excludeErr != nil {
			return ProfileExecution{}, excludeErr
		}
		if excluded[agent.Name] {
			return ProfileExecution{}, &dynamic.NoEligibleCandidateError{
				SessionID: sessionID, LogicalProfile: profileID,
			}
		}
		return ProfileExecution{
			LogicalProfileID: profileID, ExecutionProfileID: source.ID, AgentName: agent.Name, Profile: source,
		}, nil
	}
	if !r.enabled.Load() {
		return ProfileExecution{}, ErrDynamicRoutingDisabled
	}
	if r.dynamic == nil || r.engine == nil {
		return ProfileExecution{}, errors.New("dynamic profile execution is not configured")
	}
	profileConfig, err := r.loadDynamicProfile(ctx, profileID, sessionID)
	if err != nil {
		return ProfileExecution{}, err
	}
	decision, err := r.engine.SelectContextWithPreference(
		ctx, sessionID, profileConfig, expectedGeneration, excludeProfileID, preferredProfileID,
	)
	if err != nil {
		return ProfileExecution{}, err
	}
	concrete, err := r.profiles.GetAgentProfile(ctx, decision.ExecutionProfileID)
	if err != nil {
		return ProfileExecution{}, fmt.Errorf("resolve execution profile %s: %w", decision.ExecutionProfileID, err)
	}
	concreteAgentName, err := r.agentNameForProfile(ctx, concrete)
	if err != nil {
		return ProfileExecution{}, err
	}
	return ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: decision.ExecutionProfileID,
		AgentName:      concreteAgentName,
		RouteSessionID: sessionID,
		Generation:     decision.Generation, ProfileVersion: decision.ProfileVersion,
		Profile:  concrete,
		Decision: decision,
	}, nil
}

func (r *ProfileExecutionResolver) executionFromDecision(
	ctx context.Context,
	profileID, sessionID string,
	decision dynamic.RouteDecision,
) (ProfileExecution, error) {
	concrete, err := r.profiles.GetAgentProfile(ctx, decision.ExecutionProfileID)
	if err != nil {
		return ProfileExecution{}, fmt.Errorf("resolve execution profile %s: %w", decision.ExecutionProfileID, err)
	}
	if concrete == nil || concrete.DeletedAt != nil || !concrete.Enabled {
		return ProfileExecution{}, fmt.Errorf("execution profile %s is unavailable", decision.ExecutionProfileID)
	}
	concreteAgentName, err := r.agentNameForProfile(ctx, concrete)
	if err != nil {
		return ProfileExecution{}, err
	}
	return ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: decision.ExecutionProfileID,
		AgentName:      concreteAgentName,
		RouteSessionID: sessionID, Generation: decision.Generation,
		ProfileVersion: decision.ProfileVersion, Profile: concrete, Decision: decision,
	}, nil
}

// dynamicSourceProfileID returns the profile whose dynamic candidate set backs
// logicalProfileID. An Office identifier binds an execution profile (spec
// dynamic-agent-routing "Use in Office"): the bound profile owns the routes
// while the Office ID remains the logical session identity. Ordinary profiles
// keep selecting themselves.
func (r *ProfileExecutionResolver) dynamicSourceProfileID(ctx context.Context, logicalProfileID string) (string, error) {
	if r.profiles == nil {
		return logicalProfileID, nil
	}
	profile, err := r.profiles.GetAgentProfile(ctx, logicalProfileID)
	if err != nil {
		return "", fmt.Errorf("resolve profile %s: %w", logicalProfileID, err)
	}
	sourceProfileID := logicalProfileID
	if profile != nil && profile.ExecutionAgentProfileID != "" {
		sourceProfileID = profile.ExecutionAgentProfileID
	}
	if err := r.validateDynamicSourceProfile(ctx, logicalProfileID, sourceProfileID, profile); err != nil {
		return "", err
	}
	return sourceProfileID, nil
}

func (r *ProfileExecutionResolver) validateDynamicSourceProfile(
	ctx context.Context, logicalProfileID, sourceProfileID string, logicalProfile *agentsettingsmodels.AgentProfile,
) error {
	source, err := r.profiles.GetAgentProfile(ctx, sourceProfileID)
	if err != nil {
		return fmt.Errorf("resolve dynamic source profile %s: %w", sourceProfileID, err)
	}
	if source == nil || source.DeletedAt != nil || !source.Enabled {
		return fmt.Errorf("dynamic source profile %s is unavailable", sourceProfileID)
	}
	if logicalProfile != nil && sourceProfileID != logicalProfileID &&
		source.WorkspaceID != "" && source.WorkspaceID != logicalProfile.WorkspaceID {
		return fmt.Errorf("dynamic source profile %s belongs to a different workspace", sourceProfileID)
	}
	agent, err := r.profiles.GetAgent(ctx, source.AgentID)
	if err != nil {
		return fmt.Errorf("resolve dynamic source profile family %s: %w", sourceProfileID, err)
	}
	if agent == nil || agent.Name != agents.DynamicAgentID {
		return fmt.Errorf("execution profile %s is not a dynamic profile", sourceProfileID)
	}
	return nil
}

func (r *ProfileExecutionResolver) agentNameForProfile(
	ctx context.Context,
	profile *agentsettingsmodels.AgentProfile,
) (string, error) {
	if profile == nil {
		return "", errors.New("cannot resolve agent name for a nil profile")
	}
	if profile.AgentID == "" {
		return "", nil
	}
	agent, err := r.profiles.GetAgent(ctx, profile.AgentID)
	if err != nil {
		return "", fmt.Errorf("resolve agent for execution profile %s: %w", profile.ID, err)
	}
	if agent.Name == agents.DynamicAgentID {
		return "", fmt.Errorf("execution profile %s: %w", profile.ID, ErrVirtualProfile)
	}
	return agent.Name, nil
}

func (r *ProfileExecutionResolver) loadDynamicProfile(ctx context.Context, profileID, sessionID string) (dynamic.Profile, error) {
	if !r.enabled.Load() {
		return dynamic.Profile{}, ErrDynamicRoutingDisabled
	}
	if r.dynamic == nil {
		return dynamic.Profile{}, errors.New("dynamic profile execution is not configured")
	}
	sourceProfileID, err := r.dynamicSourceProfileID(ctx, profileID)
	if err != nil {
		return dynamic.Profile{}, err
	}
	config, routes, err := r.dynamic.GetDynamicAgentProfile(ctx, sourceProfileID)
	if err != nil {
		return dynamic.Profile{}, fmt.Errorf("load dynamic profile %s: %w", profileID, err)
	}
	profile := dynamic.Profile{
		ID: profileID, HistoryProfileID: sourceProfileID, Version: config.Version,
		Candidates: make([]dynamic.Candidate, 0, len(routes)),
	}
	for _, route := range routes {
		candidate := dynamic.Candidate{
			KeywordContextEnabled: r.enabled.Load(),
			ID:                    route.ExecutionProfileID, Enabled: route.Enabled,
			BindingKey: dynamic.ResourceKey(dynamic.ScopeProfile, route.ExecutionProfileID),
		}
		if route.RulesJSON != "" {
			var selection struct {
				Selection json.RawMessage `json:"selection"`
			}
			if err := json.Unmarshal([]byte(route.RulesJSON), &selection); err != nil {
				return dynamic.Profile{}, err
			}
			candidate.SelectionJSON = selection.Selection
			policy, legacyRules, policyErr := decodeDynamicRoutePolicy(route.RulesJSON)
			if policyErr != nil {
				return dynamic.Profile{}, fmt.Errorf("decode dynamic route %s: %w", route.ExecutionProfileID, policyErr)
			}
			candidate.Policies = policy
			candidate.Rules = legacyRules
		}
		concrete, profileErr := r.profiles.GetAgentProfile(ctx, route.ExecutionProfileID)
		switch {
		case profileErr != nil:
			if errors.Is(profileErr, sql.ErrNoRows) || errors.Is(profileErr, store.ErrAgentProfileDeleted) {
				candidate.Enabled = false
			} else {
				return dynamic.Profile{}, fmt.Errorf("load dynamic candidate %s: %w", route.ExecutionProfileID, profileErr)
			}
		case concrete == nil || concrete.DeletedAt != nil || !concrete.Enabled:
			candidate.Enabled = false
		default:
			if provider, providerErr := r.agentNameForProfile(ctx, concrete); providerErr != nil {
				return dynamic.Profile{}, fmt.Errorf("load dynamic candidate provider %s: %w", route.ExecutionProfileID, providerErr)
			} else {
				candidate.ProviderID = provider
			}
			if r.bindingResolver != nil {
				binding := r.profileCredentialBindingDescriptor(ctx, concrete)
				candidate.BindingKey = dynamic.ResourceKey(
					dynamic.ScopeCredential,
					r.bindingResolver.Resolve(binding, route.ExecutionProfileID),
				)
			}
		}
		r.populateKeywordCandidate(ctx, sessionID, concrete, &candidate)
		profile.Candidates = append(profile.Candidates, candidate)
	}
	excluded, err := r.excludedProvidersForSession(ctx, sessionID)
	if err != nil {
		return dynamic.Profile{}, fmt.Errorf("load excluded providers: %w", err)
	}
	if len(excluded) > 0 {
		for index := range profile.Candidates {
			if excluded[profile.Candidates[index].ProviderID] {
				profile.Candidates[index].Enabled = false
			}
		}
	}
	// Tiers execute only for an explicitly active profile that carries tier
	// metadata. Dormant, unreviewed, and legacy profiles keep the flat traversal.
	orderedTiers := config.TiersActivation == agentsettingsmodels.TiersActivationActive &&
		dynamic.HasTierMetadata(profile.Candidates)
	profile.LegacyFlat = !orderedTiers
	// Only enabled candidates in a pace-ranked tier read usage, so order and
	// round-robin tiers never make the usage refresher poll their candidates.
	if r.candidateUsage != nil && orderedTiers && r.engine.OrderedTiersEnabled() {
		if paceIDs := dynamic.PaceCandidateIDs(profile.Candidates); len(paceIDs) > 0 {
			for index := range profile.Candidates {
				candidate := &profile.Candidates[index]
				if candidate.Enabled && paceIDs[candidate.ID] {
					candidate.Usage = r.candidateUsage(candidate.ID)
				}
			}
		}
	}
	return profile, nil
}

func decodeDynamicRoutePolicy(raw string) (routingpolicy.Document, map[string]dynamic.Action, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return routingpolicy.Document{}, nil, err
	}
	if _, hasVersion := fields["version"]; hasVersion {
		var document routingpolicy.Document
		if err := json.Unmarshal([]byte(raw), &document); err != nil {
			return routingpolicy.Document{}, nil, err
		}
		if err := routingpolicy.ValidateDocument(document); err != nil {
			return routingpolicy.Document{}, nil, err
		}
		return document, nil, nil
	}
	var legacy map[string]dynamic.Action
	if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
		return routingpolicy.Document{}, nil, err
	}
	document := routingpolicy.DefaultDocument()
	classActions := make(map[routingerr.Class]dynamic.Action)
	for key, action := range legacy {
		if key == "on_provider_error" {
			document.Transient = legacyActionPolicy(action)
			document.Hard = legacyActionPolicy(action)
			continue
		}
		class := routingerr.ClassForCode(routingerr.Code(key))
		if class != routingerr.ClassTransient && class != routingerr.ClassHard {
			return routingpolicy.Document{}, nil, fmt.Errorf("legacy rule %q is not a provider error code", key)
		}
		if previous, ok := classActions[class]; ok && previous != action {
			return routingpolicy.Document{}, nil, fmt.Errorf("legacy rules conflict for %s errors", class)
		}
		classActions[class] = action
		if class == routingerr.ClassTransient {
			document.Transient = legacyActionPolicy(action)
		} else {
			document.Hard = legacyActionPolicy(action)
		}
	}
	if err := routingpolicy.ValidateDocument(document); err != nil {
		return routingpolicy.Document{}, nil, err
	}
	return document, legacy, nil
}

func legacyActionPolicy(action dynamic.Action) routingpolicy.Policy {
	policy := routingpolicy.DefaultPolicy()
	switch action {
	case dynamic.ActionRetrySame:
		policy.Retry = routingpolicy.RetryPolicy{Enabled: true, MaxRetries: 1, InitialIntervalSeconds: 5}
		policy.OnExhausted = routingpolicy.OutcomeStop
	case dynamic.ActionStop:
		policy.OnExhausted = routingpolicy.OutcomeStop
	}
	return policy
}
