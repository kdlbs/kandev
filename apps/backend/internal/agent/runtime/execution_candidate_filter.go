package runtime

import (
	"context"
	"errors"
	"fmt"

	"github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/settings/models"
)

// ErrExecutionCandidateExcluded distinguishes an explicitly excluded execution
// from provider health or capacity failures, whose routing policy is unchanged.
var ErrExecutionCandidateExcluded = errors.New("execution candidate is excluded by this request")

// ExecutionCandidateFilter reports whether a concrete execution profile, with
// its agent name and model, may serve this request.
type ExecutionCandidateFilter func(profileID, agentName, model string) bool

type executionCandidateFilterKey struct{}

// WithExecutionCandidateFilter restricts only this request's selection view. It
// does not change stored profiles, route order, health or policy.
func WithExecutionCandidateFilter(ctx context.Context, allowed ExecutionCandidateFilter) context.Context {
	return context.WithValue(ctx, executionCandidateFilterKey{}, allowed)
}

func executionCandidateAllowed(ctx context.Context, profile *models.AgentProfile, agentName string) bool {
	allowed, _ := ctx.Value(executionCandidateFilterKey{}).(ExecutionCandidateFilter)
	return allowed == nil || allowed(profile.ID, agentName, profile.Model)
}

// filterExecutionCandidates disables the dynamic candidates this request
// excludes. It fails with ErrExecutionCandidateExcluded only when the filter,
// not health or configuration, removed the last enabled candidate.
func (r *ProfileExecutionResolver) filterExecutionCandidates(ctx context.Context, profile *dynamic.Profile) error {
	if ctx.Value(executionCandidateFilterKey{}) == nil {
		return nil
	}
	excluded, remaining := false, false
	for i := range profile.Candidates {
		candidate := &profile.Candidates[i]
		if !candidate.Enabled {
			continue
		}
		concrete, err := r.profiles.GetAgentProfile(ctx, candidate.ID)
		if err != nil {
			return fmt.Errorf("read execution candidate %s: %w", candidate.ID, err)
		}
		if concrete == nil {
			return fmt.Errorf("execution candidate %s is unavailable", candidate.ID)
		}
		name, err := r.agentNameForProfile(ctx, concrete)
		if err != nil {
			return err
		}
		if executionCandidateAllowed(ctx, concrete, name) {
			remaining = true
			continue
		}
		candidate.Enabled = false
		excluded = true
	}
	if excluded && !remaining {
		return ErrExecutionCandidateExcluded
	}
	return nil
}
