package review

import (
	"context"
	"fmt"
)

// ReviewSourceLookup supplies an authorized source for immediate collection.
type ReviewSourceLookup interface {
	SavedReviewSource(ctx context.Context, taskID, sessionID string) (*Source, error)
	ExplicitReviewSource(ctx context.Context, taskID string, source Source) (*Source, error)
}

// collectRequestChanges reads an explicit source when the request names one.
// Otherwise it reads the session workspace and falls back to the task's saved
// source only when the workspace has no readable changes.
func (r *Runner) collectRequestChanges(ctx context.Context, req RunRequest) ([]ChangedFile, error) {
	if req.WorktreePath != "" || req.BaseRef != "" || req.HeadRef != "" {
		if r.reviewSources == nil {
			return nil, fmt.Errorf("%w: explicit review sources are disabled", ErrWorkspaceUnavailable)
		}
		source, err := r.reviewSources.ExplicitReviewSource(ctx, req.TaskID, Source{
			WorktreePath: req.WorktreePath, BaseRef: req.BaseRef, HeadRef: req.HeadRef,
		})
		if err != nil {
			return nil, err
		}
		if source == nil {
			return nil, ErrWorkspaceUnavailable
		}
		return CollectLocalChanges(ctx, *source)
	}
	files, workspaceErr := CollectChanges(ctx, r.changes, req.SessionID, req.RepositoryID)
	if (workspaceErr == nil && len(files) > 0) || r.reviewSources == nil {
		return files, workspaceErr
	}
	source, err := r.reviewSources.SavedReviewSource(ctx, req.TaskID, req.SessionID)
	if err != nil {
		return nil, err
	}
	if source == nil {
		return files, workspaceErr
	}
	return CollectLocalChanges(ctx, *source)
}
