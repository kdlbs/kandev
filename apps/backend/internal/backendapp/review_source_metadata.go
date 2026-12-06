package backendapp

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	mcporigin "github.com/kandev/kandev/internal/mcp/origin"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	"github.com/kandev/kandev/internal/review"
	"github.com/kandev/kandev/internal/task/models"
)

// reviewSourceTaskAccess is the task-service surface a local review source is
// authorized against at collection time.
type reviewSourceTaskAccess interface {
	review.TaskSourceLookup
	GetTask(ctx context.Context, id string) (*models.Task, error)
	GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error)
	AuthorizeTaskScope(context.Context, string, authz.Scope) error
	AuthorizeReviewSourceOperator(context.Context, string) error
	ReadReviewSourceApproval(context.Context, string) (*models.ReviewSourceApproval, error)
}

// reviewSourceContext implements review.ReviewSourceLookup. It is wired only
// while features.reviewMcpTools is enabled.
type reviewSourceContext struct {
	tasks            reviewSourceTaskAccess
	operatorIdentity func(context.Context, string) (authn.Identity, bool)
}

// SavedReviewSource prefers task metadata, with session metadata as a fallback.
func (c reviewSourceContext) SavedReviewSource(ctx context.Context, taskID, sessionID string) (*review.Source, error) {
	if c.tasks == nil {
		return nil, nil
	}
	task, err := c.tasks.GetTask(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("%w: read task review source: %v", review.ErrWorkspaceUnavailable, err)
	}
	if task != nil && task.Metadata[review.SourceMetadataKey] != nil {
		return c.admittedReviewSource(ctx, taskID, task.Metadata, true)
	}
	if sessionID == "" {
		return nil, nil
	}
	session, err := c.tasks.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("%w: read session review source: %v", review.ErrWorkspaceUnavailable, err)
	}
	if session != nil && session.TaskID == taskID {
		return c.admittedReviewSource(ctx, taskID, session.Metadata, false)
	}
	return nil, nil
}

// admittedReviewSource re-checks a saved source against the task's current
// checkouts, or, for a task-level selection only, against the operator
// approval saved with it.
func (c reviewSourceContext) admittedReviewSource(
	ctx context.Context, taskID string, metadata map[string]any, taskSource bool,
) (*review.Source, error) {
	source, err := review.SourceFromMetadata(metadata)
	if err != nil || source == nil {
		return nil, err
	}
	if c.tasks.AuthorizeTaskScope(ctx, taskID, authz.ScopeWorkspaceRead) != nil {
		return nil, review.ErrWorkspaceUnavailable
	}
	resolved, err := review.ResolveSourcePath(*source)
	if err != nil {
		return nil, err
	}
	admitted, err := review.TaskReviewSource(ctx, c.tasks, taskID, resolved)
	if err != nil {
		return nil, err
	}
	if admitted != nil {
		return admitted, nil
	}
	if taskSource {
		approval, err := c.tasks.ReadReviewSourceApproval(ctx, taskID)
		if err != nil {
			return nil, err
		}
		if c.reviewOperatorStillAuthorized(ctx, taskID, approval) {
			return review.ApprovedSource(ctx, resolved, approval)
		}
	}
	return nil, fmt.Errorf("%w: saved review source is no longer authorized for this task", review.ErrWorkspaceUnavailable)
}

// ExplicitReviewSource admits a source named on the run request. A checkout
// outside the task's own repositories needs an authenticated browser operator
// who may manage the task's workspace.
func (c reviewSourceContext) ExplicitReviewSource(ctx context.Context, taskID string, source review.Source) (*review.Source, error) {
	if c.tasks == nil || c.tasks.AuthorizeTaskScope(ctx, taskID, authz.ScopeTaskWrite) != nil {
		return nil, review.ErrWorkspaceUnavailable
	}
	resolved, err := review.ResolveSourcePath(source)
	if err != nil {
		return nil, err
	}
	admitted, err := review.TaskReviewSource(ctx, c.tasks, taskID, resolved)
	if err != nil {
		return nil, err
	}
	if admitted != nil {
		return admitted, nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	_, agent := mcpscope.PrincipalFromContext(ctx)
	if !agent && !mcporigin.IsTrustedExternalTransport(ctx) && ok &&
		!identity.Synthetic && identity.UserID != "" && identity.SessionID != "" &&
		c.tasks.AuthorizeReviewSourceOperator(ctx, taskID) == nil {
		return review.PinSource(ctx, resolved)
	}
	return nil, review.ErrWorkspaceUnavailable
}

// reviewOperatorStillAuthorized re-reads the approving operator, so a saved
// external checkout stops working once that user loses workspace management.
func (c reviewSourceContext) reviewOperatorStillAuthorized(
	ctx context.Context, taskID string, approval *models.ReviewSourceApproval,
) bool {
	if approval == nil || c.operatorIdentity == nil {
		return false
	}
	identity, ok := c.operatorIdentity(ctx, approval.UserID)
	if !ok || identity.Synthetic || identity.UserID != approval.UserID {
		return false
	}
	operatorCtx := authn.WithIdentity(ctx, identity)
	return c.tasks.AuthorizeReviewSourceOperator(operatorCtx, taskID) == nil
}
