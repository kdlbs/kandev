package github

import (
	"context"
	"errors"
	"time"

	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
)

var errInboxNoObservation = errors.New("PR refresh produced no observation")

// RequestInboxAttentionRefresh joins the service-owned workspace refresh lifetime.
func (s *Service) RequestInboxAttentionRefresh(ctx context.Context, workspace string) (*time.Time, error) {
	if err := s.authorizeWorkspaceAccess(ctx, workspace); err != nil {
		return nil, err
	}
	retry, err := s.InboxAttentionRetryAt(ctx, workspace)
	if err != nil || (retry != nil && retry.After(s.now())) {
		return retry, err
	}
	key := "inbox:" + workspace
	if _, busy := s.inflightWorkspaceRefreshes.LoadOrStore(key, struct{}{}); busy {
		return nil, nil
	}
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		defer s.inflightWorkspaceRefreshes.Delete(key)
		base := s.stopCtx
		if base == nil {
			base = context.Background()
		}
		refreshCtx, cancel := context.WithTimeout(base, 60*time.Second)
		defer cancel()
		refreshCtx = s.withInboxSyncScope(refreshCtx, workspace)
		rows, err := s.inboxRefreshCandidates(refreshCtx, workspace)
		if err == nil {
			_ = s.refreshInboxAssociations(refreshCtx, workspace, rows)
		}
	}()
	return nil, nil
}

func (s *Service) inboxRefreshCandidates(ctx context.Context, workspace string) ([]*TaskPR, error) {
	s.inboxHealthMu.Lock()
	raw := s.inboxRefreshCursor[workspace]
	s.inboxHealthMu.Unlock()
	cursor, err := decodeInboxCursor(raw, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.listInboxCandidates(ctx, workspace, cursor, 21)
	if err != nil {
		return nil, err
	}
	next := ""
	if len(rows) > 20 {
		rows = rows[:20]
		next = encodeInboxCursor(workspace, rows[len(rows)-1])
	}
	s.inboxHealthMu.Lock()
	if s.inboxRefreshCursor == nil {
		s.inboxRefreshCursor = make(map[string]string)
	}
	s.inboxRefreshCursor[workspace] = next
	s.inboxHealthMu.Unlock()
	return rows, nil
}

func (s *Service) refreshInboxAssociations(ctx context.Context, workspace string, rows []*TaskPR) (resultErr error) {
	if _, scoped := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope); !scoped {
		ctx = s.withInboxSyncScope(ctx, workspace)
	}
	ctx = withInboxSyncTargets(ctx, inboxRowHealthTargets(rows))
	defer func() {
		if resultErr != nil {
			s.recordInboxSyncOutcome(ctx, workspace, resultErr)
		}
	}()

	if len(rows) == 0 {
		return errInboxNoObservation
	}
	resolved, err := s.resolveAutomationClient(ctx, workspace, "", "")
	if err != nil {
		return err
	}
	ctx = withGitHubOperationFence(ctx, s, workspace, resolved)
	settings, err := s.GetWorkspaceSettings(ctx, workspace)
	if err != nil {
		return err
	}
	eligible, refs, err := s.inboxRefreshTargets(ctx, workspace, rows, resolved, settings)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return errInboxNoObservation
	}
	attemptedAt := s.now()
	live, err := s.fetchInboxStatuses(ctx, resolved, refs)
	if err != nil {
		s.markInboxAssociationsStale(ctx, eligible, attemptedAt)
		return err
	}
	return s.applyInboxRefreshStatuses(ctx, workspace, eligible, live)
}

func (s *Service) applyInboxRefreshStatuses(ctx context.Context, workspace string, eligible []*TaskPR, live map[string]*PRStatus) error {
	observed := false
	for _, pr := range eligible {
		status := live[prStatusCacheKey(pr.Owner, pr.Repo, pr.PRNumber)]
		if status == nil || status.PR == nil {
			continue
		}
		if err := s.CheckPRWatchTargetAdmissionForWorkspace(ctx, workspace, "", pr.TaskID, pr.RepositoryID, pr.HeadBranch); err != nil {
			if errors.Is(err, ErrPRWatchRetired) {
				continue
			}
			return err
		}
		if err := s.SyncTaskPR(ctx, pr.TaskID, status); err != nil {
			return err
		}
		s.recordInboxSyncOutcome(withInboxSyncTargets(ctx, inboxRowHealthTargets([]*TaskPR{pr})), workspace, nil)
		observed = true
	}
	if !observed {
		return errInboxNoObservation
	}
	return nil
}

func (s *Service) inboxRefreshTargets(ctx context.Context, workspace string, rows []*TaskPR, resolved *resolvedServiceClient, settings *WorkspaceSettings) ([]*TaskPR, []graphQLPRRef, error) {
	eligible := make([]*TaskPR, 0, len(rows))
	refs := make([]graphQLPRRef, 0, len(rows))
	seen := make(map[string]bool)
	for _, pr := range rows {
		if pr.GitHubHost != resolved.host().String() || !repositoryInWorkspaceScope(settings, pr.Owner, pr.Repo) {
			continue
		}
		if err := s.CheckPRWatchTargetAdmissionForWorkspace(ctx, workspace, "", pr.TaskID, pr.RepositoryID, pr.HeadBranch); err != nil {
			if errors.Is(err, ErrPRWatchRetired) {
				continue
			}
			return nil, nil, err
		}
		eligible = append(eligible, pr)
		key := prStatusCacheKey(pr.Owner, pr.Repo, pr.PRNumber)
		if !seen[key] {
			seen[key] = true
			refs = append(refs, graphQLPRRef{Owner: pr.Owner, Repo: pr.Repo, Number: pr.PRNumber})
		}
	}

	return eligible, refs, nil
}

func (s *Service) fetchInboxStatuses(ctx context.Context, resolved *resolvedServiceClient, refs []graphQLPRRef) (map[string]*PRStatus, error) {
	if exec, err := graphQLExecutorFor(resolved.Client); err == nil {
		return s.batchedUnwatchedFetch(ctx, exec, resolved.Client, resolved.CacheScope, refs, true)
	}
	ctx = withWorkflowAttentionCollector(ctx, func(collectorCtx context.Context, client Client, owner, repo string, pr *PR) (*workflowObservation, error) {
		return s.collectWorkflowObservation(collectorCtx, client, resolved.CacheScope, owner, repo, pr)
	})
	live := make(map[string]*PRStatus, len(refs))
	for _, ref := range refs {
		status, err := resolved.Client.GetPRStatus(ctx, ref.Owner, ref.Repo, ref.Number)
		if err != nil {
			return nil, err
		}
		live[prStatusCacheKey(ref.Owner, ref.Repo, ref.Number)] = status
	}
	return live, nil
}

func (s *Service) markInboxAssociationsStale(ctx context.Context, rows []*TaskPR, attemptedAt time.Time) {
	for _, row := range rows {
		stored, changed, err := s.store.MarkTaskPRInboxEvidenceStale(ctx, row.ID, row.HeadSHA, inboxEvidenceScope(ctx), attemptedAt)
		if err == nil && changed && stored != nil {
			if s.eventBus != nil {
				_ = s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, bus.NewEvent(events.GitHubTaskPRUpdated, "github", stored))
			}
		}
	}
}
