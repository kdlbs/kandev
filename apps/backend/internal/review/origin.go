package review

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/kandev/kandev/internal/task/models"
)

var (
	// ErrNoDistinctReviewer means no configured reviewer is independent of the writer.
	ErrNoDistinctReviewer = errors.New("reviewer would be the writer's own model or profile")
	// ErrOriginUnreadable means the writer's model cannot be established.
	ErrOriginUnreadable = errors.New("the writer's execution identity is unavailable")
)

// OriginIdentity is the execution that wrote the changes under review. It is
// read from the trusted task session, never from review input. The session
// snapshot keeps the model that wrote the diff even if the profile has changed.
type OriginIdentity struct {
	ProfileID          string
	ExecutionProfileID string
	AgentID            string
	Model              string
}

// OriginLookup reads the writer identity of the session a review reads. A nil
// origin means the session has no readable agent writer.
type OriginLookup interface {
	ReviewOrigin(ctx context.Context, sessionID string) (origin *OriginIdentity, err error)
}

// OriginFromSession captures the session's writer identity. It returns nil for
// a session with no agent profile.
func OriginFromSession(session *models.TaskSession) *OriginIdentity {
	if session == nil || (session.AgentProfileID == "" && session.ExecutionProfileID == "") {
		return nil
	}
	origin := &OriginIdentity{ProfileID: session.AgentProfileID, ExecutionProfileID: session.ExecutionProfileID}
	actualID := session.ExecutionProfileID
	if actualID == "" {
		actualID = session.AgentProfileID
	}
	if models.StringFromAny(session.AgentProfileSnapshot["id"]) == actualID {
		origin.AgentID = models.StringFromAny(session.AgentProfileSnapshot["agent_name"])
		origin.Model = models.StringFromAny(session.AgentProfileSnapshot["model"])
	}
	return origin
}

// originExclusion is the writer captured for one review run. It travels on the
// run's context so every selection, fallback and dispatch applies the same check.
type originExclusion struct {
	profileID, executionProfileID string
	agentID, model                string
	defaults                      DefaultsLookup
	defaultOnce                   sync.Once
	defaultAgent, defaultModel    string
}

type originExclusionKey struct{}

// OriginProfileLookup reads a concrete profile without dynamic selection, so a
// writer's dynamic profile is never resolved into a new candidate.
type OriginProfileLookup interface {
	ReviewerOriginProfile(context.Context, string) (ReviewerProfile, bool, error)
}

// originExclusion builds the exclusion for a required writer. A nil origin or
// one whose agent and model cannot be read fails closed.
func (r *Resolver) originExclusion(ctx context.Context, origin *OriginIdentity) (*originExclusion, error) {
	if origin == nil {
		return nil, fmt.Errorf("%w: %w", ErrAgentUnavailable, ErrOriginUnreadable)
	}
	ex := &originExclusion{profileID: origin.ProfileID, executionProfileID: origin.ExecutionProfileID,
		agentID: origin.AgentID, model: origin.Model, defaults: r.Defaults}
	if ex.agentID != "" && ex.model != "" {
		return ex, nil
	}
	id := origin.ExecutionProfileID
	if id == "" {
		id = origin.ProfileID
	}
	lookup, ok := r.Profiles.(OriginProfileLookup)
	if !ok || id == "" {
		return nil, fmt.Errorf("%w: %w", ErrAgentUnavailable, ErrOriginUnreadable)
	}
	profile, found, err := lookup.ReviewerOriginProfile(ctx, id)
	if err != nil || !found || profile.AgentID == "" || profile.Model == "" {
		return nil, errors.Join(fmt.Errorf("%w: %w", ErrAgentUnavailable, ErrOriginUnreadable), err)
	}
	ex.agentID, ex.model = profile.AgentID, profile.Model
	return ex, nil
}

// OriginExclusionActive reports whether this request must exclude its writer.
func OriginExclusionActive(ctx context.Context) bool {
	_, ok := ctx.Value(originExclusionKey{}).(*originExclusion)
	return ok
}

// ReviewerCandidateAllowed compares a candidate with the captured writer. A
// candidate whose effective model cannot be established is refused.
func ReviewerCandidateAllowed(ctx context.Context, profileID, agentID, model string) bool {
	ex, _ := ctx.Value(originExclusionKey{}).(*originExclusion)
	if ex == nil {
		return true
	}
	if profileID != "" && (profileID == ex.profileID || profileID == ex.executionProfileID) {
		return false
	}
	model, known := ReviewerEffectiveModel(ctx, agentID, model)
	return agentID != "" && known && (agentID != ex.agentID || model != ex.model)
}

// ReviewerEffectiveModel applies the existing same-agent utility default to a
// candidate with no model. It never borrows another provider's model or guesses
// when the default is unreadable.
func ReviewerEffectiveModel(ctx context.Context, agentID, model string) (string, bool) {
	if model != "" {
		return model, true
	}
	ex, _ := ctx.Value(originExclusionKey{}).(*originExclusion)
	if ex == nil || ex.defaults == nil || agentID == "" {
		return "", false
	}
	ex.defaultOnce.Do(func() {
		agent, selected, err := ex.defaults.DefaultUtilitySettings(ctx)
		if err == nil {
			ex.defaultAgent, ex.defaultModel = agent, selected
		}
	})
	if ex.defaultAgent != agentID || ex.defaultModel == "" {
		return "", false
	}
	return ex.defaultModel, true
}

func reviewerIdentityAllowed(ctx context.Context, identity ReviewerIdentity) bool {
	profileID, agentID, model := identity.ProfileID, identity.AgentID, identity.Model
	if route := identity.Route; route != nil {
		profileID, agentID, model = route.ExecutionProfileID, route.AgentID, route.Model
	}
	return ReviewerCandidateAllowed(ctx, profileID, agentID, model)
}

// checkedIdentity fills a candidate's missing model with the same-agent default
// the exclusion check uses, so the run records and dispatches exactly that model.
func checkedIdentity(ctx context.Context, identity ReviewerIdentity) ReviewerIdentity {
	if identity.Model == "" {
		identity.Model, _ = ReviewerEffectiveModel(ctx, identity.AgentID, "")
	}
	if route := identity.Route; route != nil && route.Model == "" && identity.Model != "" && route.AgentID == identity.AgentID {
		copy := *route
		copy.Model = identity.Model
		identity.Route = &copy
	}
	return identity
}

// resolveDistinct keeps the configured precedence (step profile, code-review
// utility agent, user default) and skips a level whose reviewer is the writer.
func (r *Resolver) resolveDistinct(ctx context.Context, profileID string) (ReviewerIdentity, error) {
	if profileID = strings.TrimSpace(profileID); profileID != "" {
		identity, err := r.resolveFromProfile(ctx, profileID)
		if identity = checkedIdentity(ctx, identity); err == nil && reviewerIdentityAllowed(ctx, identity) {
			return identity, nil
		}
		if err != nil && !errors.Is(err, ErrNoDistinctReviewer) {
			return ReviewerIdentity{}, err
		}
	}
	identity, err := r.resolveFromUtilityAgent(ctx)
	if identity = checkedIdentity(ctx, identity); err == nil && reviewerIdentityAllowed(ctx, identity) {
		return identity, nil
	}
	if err != nil && !errors.Is(err, errDeferToDefaults) && !errors.Is(err, ErrNoDistinctReviewer) {
		return ReviewerIdentity{}, err
	}
	identity, err = r.resolveFromDefaults(ctx)
	if err != nil {
		return ReviewerIdentity{}, err
	}
	if identity = checkedIdentity(ctx, identity); !reviewerIdentityAllowed(ctx, identity) {
		return ReviewerIdentity{}, fmt.Errorf("%w: %w", ErrAgentUnavailable, ErrNoDistinctReviewer)
	}
	return identity, nil
}

// prepareWriterExclusion attaches the writer exclusion to a workflow-step run
// when the feature is enabled. A manual review started through MCP carries its
// writer in req.Origin; other triggers keep their selection unchanged.
func (r *Runner) prepareWriterExclusion(ctx context.Context, req *RunRequest) (context.Context, error) {
	if !r.excludeWorkflowWriter {
		return ctx, nil
	}
	if req.Trigger != models.ReviewTriggerWorkflowStep {
		return r.prepareCallerOriginExclusion(ctx, req)
	}
	if r.origins == nil {
		return ctx, fmt.Errorf("%w: %w", ErrAgentUnavailable, ErrOriginUnreadable)
	}
	origin, err := r.origins.ReviewOrigin(ctx, req.SessionID)
	if err != nil {
		return ctx, fmt.Errorf("%w: %w: %w", ErrAgentUnavailable, ErrOriginUnreadable, err)
	}
	ex, err := r.resolver.originExclusion(ctx, origin)
	if err != nil {
		return ctx, err
	}
	req.originExclusion = ex
	return withOriginExclusion(ctx, ex), nil
}

// prepareCallerOriginExclusion applies the writer an MCP caller supplied. A
// nil, optional origin means a person wrote the changes, so nothing is excluded.
func (r *Runner) prepareCallerOriginExclusion(ctx context.Context, req *RunRequest) (context.Context, error) {
	if req.Origin == nil && !req.OriginRequired {
		return ctx, nil
	}
	ex, err := r.resolver.originExclusion(ctx, req.Origin)
	if err != nil {
		return ctx, err
	}
	req.originExclusion = ex
	return withOriginExclusion(ctx, ex), nil
}

func withOriginExclusion(ctx context.Context, ex *originExclusion) context.Context {
	if ex == nil {
		return ctx
	}
	return context.WithValue(ctx, originExclusionKey{}, ex)
}
