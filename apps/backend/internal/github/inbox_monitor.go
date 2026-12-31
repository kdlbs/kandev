package github

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
)

func inboxMonitorTarget(workspace, host, owner, repo string, number int) string {
	return workspace + "\x00" + normalizedResourceHost(host) + "\x00" + prStatusCacheKey(owner, repo, number)
}

func (s *Service) markInboxWatchFailures(ctx context.Context, workspace string, watches []*PRWatch, err error, attemptedAt time.Time) {
	if s == nil || s.store == nil || errors.Is(err, ErrBackgroundAdmissionDeferred) || errors.Is(err, errGraphQLUnsupported) {
		return
	}
	seen := make(map[string]bool)
	for _, watch := range watches {
		if watch == nil || watch.PRNumber == 0 {
			continue
		}
		key := inboxMonitorTarget(workspace, watch.GitHubHost, watch.Owner, watch.Repo, watch.PRNumber)
		if seen[key] {
			continue
		}
		seen[key] = true
		rows, readErr := s.store.ListTaskPRsByPRNumberForHost(ctx, workspace, watch.GitHubHost, watch.Owner, watch.Repo, watch.PRNumber)
		if readErr != nil {
			s.logger.Debug("load failed PR target associations", zap.Error(readErr))
			continue
		}
		s.markInboxAssociationsStale(ctx, rows, attemptedAt)
	}
}

// A watched provider target can also belong to tasks with no live session.
func (s *Service) syncInboxWatchConsumers(ctx context.Context, watch *PRWatch, taskID string, status *PRStatus) error {
	rows, err := s.store.ListTaskPRsByPRNumberForHost(ctx, watch.WorkspaceID, watch.GitHubHost, watch.Owner, watch.Repo, watch.PRNumber)
	if err != nil {
		return err
	}
	var failures []error
	for _, row := range rows {
		if row.TaskID == taskID {
			continue
		}
		if err := s.CheckPRWatchTargetAdmissionForWorkspace(ctx, row.WorkspaceID, "", row.TaskID, row.RepositoryID, row.HeadBranch); err != nil {
			if !errors.Is(err, ErrPRWatchRetired) {
				failures = append(failures, err)
			}
			continue
		}
		failures = append(failures, s.syncTaskPRFromWorkspace(ctx, watch.WorkspaceID, row.TaskID, status))
	}
	return errors.Join(failures...)
}
