package backendapp

import (
	"context"
	"fmt"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/review"
)

// reviewOriginLookup reads the writer of the session a workflow review reads.
type reviewOriginLookup struct {
	sessions reviewSessionGetter
}

func (l reviewOriginLookup) ReviewOrigin(ctx context.Context, sessionID string) (*review.OriginIdentity, error) {
	if l.sessions == nil || sessionID == "" {
		return nil, nil
	}
	session, err := l.sessions.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return review.OriginFromSession(session), nil
}

// ReviewerOriginProfile reads a concrete profile directly. ReviewerProfile would
// route a dynamic profile and could identify a new candidate as the writer.
func (l reviewProfileLookup) ReviewerOriginProfile(ctx context.Context, id string) (review.ReviewerProfile, bool, error) {
	if l.profiles == nil {
		return review.ReviewerProfile{}, false, nil
	}
	profile, err := l.profiles.GetAgentProfile(ctx, id)
	if err != nil || profile == nil {
		return review.ReviewerProfile{}, false, err
	}
	agents, ok := l.profiles.(interface {
		GetAgent(context.Context, string) (*agentsettingsmodels.Agent, error)
	})
	if !ok {
		return review.ReviewerProfile{}, false, fmt.Errorf("review origin agent identity unavailable")
	}
	agent, err := agents.GetAgent(ctx, profile.AgentID)
	if err != nil || agent == nil {
		return review.ReviewerProfile{}, false, err
	}
	return review.ReviewerProfile{AgentID: agent.Name, Model: profile.Model, Mode: profile.Mode,
		CLIPassthrough: profile.CLIPassthrough, Name: profile.Name}, true, nil
}

// reviewExecutionContext narrows dynamic and concrete profile selection to the
// candidates that are not the writer. Without writer exclusion it is a no-op.
func reviewExecutionContext(ctx context.Context) context.Context {
	if !review.OriginExclusionActive(ctx) {
		return ctx
	}
	return agentruntime.WithExecutionCandidateFilter(ctx, func(id, agent, model string) bool {
		return review.ReviewerCandidateAllowed(ctx, id, agent, model)
	})
}

// validateReviewExecution re-reads the concrete profile a review attempt is
// about to run and refuses it when it changed since selection or is the writer.
func (r reviewInference) validateReviewExecution(ctx context.Context, id, agent, model string) error {
	if !review.OriginExclusionActive(ctx) {
		return nil
	}
	if id != "" {
		if r.originProfiles == nil {
			return fmt.Errorf("%w: concrete reviewer identity unavailable", review.ErrAgentUnavailable)
		}
		actual, found, err := r.originProfiles.ReviewerOriginProfile(ctx, id)
		if err != nil {
			return fmt.Errorf("%w: read concrete reviewer: %w", review.ErrAgentUnavailable, err)
		}
		effectiveModel, known := review.ReviewerEffectiveModel(ctx, actual.AgentID, actual.Model)
		if !found || actual.CLIPassthrough || actual.AgentID != agent || !known || effectiveModel != model {
			return fmt.Errorf("%w: concrete reviewer changed after selection", review.ErrAgentUnavailable)
		}
	}
	if !review.ReviewerCandidateAllowed(ctx, id, agent, model) {
		return fmt.Errorf("%w: %w", review.ErrAgentUnavailable, review.ErrNoDistinctReviewer)
	}
	return nil
}

// reviewDispatchModel is the model a profile dispatch must run. Under writer
// exclusion it is the model that passed the check, which may be the inherited
// utility default of a profile with no model. Otherwise the profile's own
// model applies, as before.
func reviewDispatchModel(ctx context.Context, identity review.ReviewerIdentity) string {
	if review.OriginExclusionActive(ctx) {
		return identity.Model
	}
	return ""
}
