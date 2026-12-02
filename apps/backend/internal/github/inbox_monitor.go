package github

import (
	"context"
	"errors"
	"time"
)

// syncInboxUnwatchedTargets participates in the existing monitor tick, including zero-watch instances.
func (s *Service) syncInboxUnwatchedTargets(ctx context.Context, watches []*PRWatch) {
	if s == nil || s.store == nil || s.inboxTaskReader == nil {
		return
	}
	rows := s.inboxMonitorCandidates(ctx)
	if len(rows) == 0 {
		return
	}
	groups := s.inboxUnwatchedGroups(ctx, rows, watches)
	for workspace, pending := range groups {
		if ctx.Err() != nil {
			return
		}
		if retry, _ := s.InboxAttentionRetryAt(ctx, workspace); retry != nil && retry.After(s.now()) {
			continue
		}
		scopedCtx := s.withInboxSyncScope(ctx, workspace)
		_ = s.refreshInboxAssociations(scopedCtx, workspace, pending)
	}
}

func (s *Service) inboxMonitorCandidates(ctx context.Context) []*TaskPR {
	s.inboxHealthMu.Lock()
	cursor := s.inboxMonitorCursor
	s.inboxHealthMu.Unlock()
	var rows []*TaskPR
	err := s.store.ro.SelectContext(ctx, &rows, s.store.ro.Rebind(`SELECT `+taskPRColumns+` FROM github_task_prs WHERE state = 'open' AND detached_at IS NULL AND id > ? ORDER BY id LIMIT 21`), cursor)
	if err != nil {
		return nil
	}
	next := ""
	if len(rows) > 20 {
		rows = rows[:20]
		next = rows[len(rows)-1].ID
	}
	s.inboxHealthMu.Lock()
	s.inboxMonitorCursor = next
	s.inboxHealthMu.Unlock()

	return rows
}

func (s *Service) inboxUnwatchedGroups(ctx context.Context, rows []*TaskPR, watches []*PRWatch) map[string][]*TaskPR {
	tasks, err := s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows))
	if err != nil {
		return nil
	}
	watched := make(map[string]bool, len(watches))
	for _, w := range watches {
		if w == nil || w.PRNumber == 0 {
			continue
		}
		watched[inboxMonitorTarget(w.WorkspaceID, w.GitHubHost, w.Owner, w.Repo, w.PRNumber)] = true
	}
	groups := make(map[string][]*TaskPR)
	for _, row := range rows {
		task, exists := tasks[row.TaskID]
		if !exists || task.Archived || task.Ephemeral || task.WorkspaceID != row.WorkspaceID {
			continue
		}
		if watched[inboxMonitorTarget(row.WorkspaceID, row.GitHubHost, row.Owner, row.Repo, row.PRNumber)] {
			continue
		}
		if !taskPRNeedsUnwatchedSync(row, s.now()) {
			continue
		}
		if err := hydrateTaskPRMetadata(row); err != nil {
			continue
		}
		groups[row.WorkspaceID] = append(groups[row.WorkspaceID], row)
	}

	return groups
}

func inboxMonitorTarget(workspace, host, owner, repo string, number int) string {
	return workspace + "\x00" + normalizedResourceHost(host) + "\x00" + prStatusCacheKey(owner, repo, number)
}

func (s *Service) markInboxWatchFailures(ctx context.Context, workspace string, watches []*PRWatch, err error, attemptedAt time.Time) {
	if s == nil || s.store == nil || errors.Is(err, ErrBackgroundAdmissionDeferred) || errors.Is(err, errGraphQLUnsupported) {
		return
	}
	rows, readErr := s.store.listInboxCandidates(ctx, workspace, inboxAttentionCursor{}, inboxAttentionScanLimit)
	if readErr != nil {
		return
	}
	failed := make(map[string]bool, len(watches))
	for _, watch := range watches {
		failed[inboxMonitorTarget(workspace, watch.GitHubHost, watch.Owner, watch.Repo, watch.PRNumber)] = true
	}
	for _, row := range rows {
		if failed[inboxMonitorTarget(workspace, row.GitHubHost, row.Owner, row.Repo, row.PRNumber)] {
			s.markInboxAssociationsStale(ctx, []*TaskPR{row}, attemptedAt)
		}
	}
}
