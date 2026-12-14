package github

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/events"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

var errInboxNoObservation = errors.New("PR refresh produced no observation")

const inboxRefreshApplyReserve = 5 * time.Second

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
	applying := false
	defer func() {
		if resultErr != nil && !applying && !inboxOutcomeIgnored(resultErr) {
			s.recordInboxSyncOutcome(ctx, workspace, resultErr)
			scope, _ := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
			if !errors.Is(resultErr, ErrBackgroundAdmissionDeferred) {
				s.markInboxAssociationsStale(ctx, rows, scope.attemptedAt)
			}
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
	applying = true
	live := s.fetchInboxStatuses(ctx, resolved, refs, eligible)
	return s.applyInboxRefreshStatuses(ctx, workspace, eligible, live)
}

type inboxRefreshResult struct {
	status *PRStatus
	err    error
}

func (s *Service) applyInboxRefreshStatuses(ctx context.Context, workspace string, eligible []*TaskPR, live map[string]inboxRefreshResult) error {
	observed := false
	failures := make(map[string]error)
	targets := make(map[string][]*TaskPR)
	for _, pr := range eligible {
		key := prStatusCacheKey(pr.Owner, pr.Repo, pr.PRNumber)
		result := live[key]
		err := s.CheckPRWatchTargetAdmissionForWorkspace(ctx, workspace, "", pr.TaskID, pr.RepositoryID, pr.HeadBranch)
		if errors.Is(err, ErrPRWatchRetired) {
			continue
		}
		targets[key] = append(targets[key], pr)
		if err == nil {
			err = result.err
		}
		if err == nil && (result.status == nil || result.status.PR == nil) {
			err = errInboxNoObservation
		}
		if err == nil {
			err = s.SyncTaskPR(ctx, pr.TaskID, result.status)
		}
		if err != nil {
			failures[key] = errors.Join(failures[key], err)
		} else {
			observed = true
		}
	}
	var all []error
	for key, rows := range targets {
		err := failures[key]
		targetCtx := withInboxSyncTargets(ctx, inboxRowHealthTargets(rows))
		if err != nil {
			scope, _ := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
			if !errors.Is(err, ErrBackgroundAdmissionDeferred) {
				s.markInboxAssociationsStale(targetCtx, rows, scope.attemptedAt)
			}
			if errors.Is(err, errInboxNoObservation) {
				err = errors.New("PR refresh returned an incomplete result")
			}
			all = append(all, err)
		}
		s.recordInboxSyncOutcome(targetCtx, workspace, err)
	}
	if len(all) > 0 {
		return errors.Join(all...)
	}
	if !observed {
		return errInboxNoObservation
	}
	return nil
}

func (s *Service) inboxRefreshTargets(ctx context.Context, workspace string, rows []*TaskPR, resolved *resolvedServiceClient, settings *WorkspaceSettings) ([]*TaskPR, []graphQLPRRef, error) {
	var tasks map[string]taskmodels.PRInboxTaskState
	if s.inboxTaskReader != nil && len(rows) > 0 {
		var err error
		tasks, err = s.inboxTaskReader.LoadPRInboxTaskState(ctx, inboxTaskIDs(rows))
		if err != nil {
			return nil, nil, err
		}
	}
	eligible := make([]*TaskPR, 0, len(rows))
	refs := make([]graphQLPRRef, 0, len(rows))
	seen := make(map[string]bool)
	resolvedHost := normalizedResourceHost(resolved.host().String())
	for _, pr := range rows {
		if tasks != nil {
			task, found := tasks[pr.TaskID]
			if !found || task.WorkspaceID != workspace || task.Archived || task.Ephemeral {
				continue
			}
		}
		if normalizedResourceHost(pr.GitHubHost) != resolvedHost || !repositoryInWorkspaceScope(settings, pr.Owner, pr.Repo) {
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

func (s *Service) fetchInboxStatuses(ctx context.Context, resolved *resolvedServiceClient, refs []graphQLPRRef, rows []*TaskPR) map[string]inboxRefreshResult {
	ctx = withWorkflowAttentionCollector(ctx, func(collectorCtx context.Context, client Client, owner, repo string, pr *PR) (*workflowObservation, error) {
		return s.collectWorkflowObservation(collectorCtx, client, resolved.CacheScope, owner, repo, pr)
	})
	results := make(map[string]inboxRefreshResult, len(refs))
	if exec, err := graphQLExecutorFor(resolved.Client); err == nil {
		live, fetchErr := s.batchedUnwatchedFetch(ctx, exec, resolved.Client, resolved.CacheScope, refs, true)
		for _, ref := range refs {
			key := prStatusCacheKey(ref.Owner, ref.Repo, ref.Number)
			if status := live[key]; status != nil {
				copy := *status
				results[key] = inboxRefreshResult{status: &copy}
			} else {
				results[key] = inboxRefreshResult{err: fetchErr}
			}
		}
		s.confirmInboxBatchChecks(ctx, resolved, refs, rows, results)
		return results
	}
	for _, ref := range refs {
		status, err := resolved.Client.GetPRStatus(ctx, ref.Owner, ref.Repo, ref.Number)
		results[prStatusCacheKey(ref.Owner, ref.Repo, ref.Number)] = inboxRefreshResult{status: status, err: err}
	}
	return results
}

func (s *Service) confirmInboxBatchChecks(
	ctx context.Context, resolved *resolvedServiceClient, refs []graphQLPRRef, rows []*TaskPR, results map[string]inboxRefreshResult,
) {
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-inboxRefreshApplyReserve))
		defer cancel()
	}
	now := s.now()
	s.pruneBatchedFailureEscalations(now)
	budget := newBatchedFailureEscalationBudget()
	saved := make(map[string][]*TaskPR, len(rows))
	for _, row := range rows {
		key := prStatusCacheKey(row.Owner, row.Repo, row.PRNumber)
		saved[key] = append(saved[key], row)
	}
	keyFor := func(ref graphQLPRRef) string {
		return scopedCacheKey(resolved.CacheScope, "inbox:"+prStatusCacheKey(ref.Owner, ref.Repo, ref.Number))
	}
	keys := make([]string, len(refs))
	for i, ref := range refs {
		keys[i] = keyFor(ref)
	}
	attempts := s.batchedFailureAttemptTimes(keys)
	ordered := slices.Clone(refs)
	slices.SortStableFunc(ordered, func(a, b graphQLPRRef) int {
		return attempts[keyFor(a)].Compare(attempts[keyFor(b)])
	})
	for _, ref := range ordered {
		if ctx.Err() != nil {
			budget.remaining = 0
		}
		key := prStatusCacheKey(ref.Owner, ref.Repo, ref.Number)
		status := results[key].status
		s.confirmBatchedFailureDisplay(batchedFailureRead{
			key: keyFor(ref), status: status,
			fetch: func() (*PRStatus, error) {
				if err := requireGitHubOperationCurrent(ctx); err != nil {
					return nil, err
				}
				return resolved.Client.GetPRStatus(ctx, ref.Owner, ref.Repo, ref.Number)
			},
			stored: func() *CheckDisplayObservation {
				return newestInboxCheckDisplay(saved[key], status.PR.HeadSHA)
			},
		}, now, budget)
	}
}

func newestInboxCheckDisplay(rows []*TaskPR, head string) *CheckDisplayObservation {
	var newest *CheckDisplayObservation
	for _, row := range rows {
		if display := storedCheckDisplay(row.CheckSummary, head); display != nil &&
			(newest == nil || display.ObservedAt.After(newest.ObservedAt)) {
			newest = display
		}
	}
	return newest
}

func (s *Service) markInboxAssociationsStale(ctx context.Context, rows []*TaskPR, attemptedAt time.Time) {
	if len(rows) == 0 {
		return
	}
	fingerprint, err := s.WorkspaceConnectionFingerprint(ctx, rows[0].WorkspaceID)
	scope, scoped := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
	if err != nil || fingerprint == "" || (scoped && scope.fingerprint != fingerprint) || requireGitHubOperationCurrent(ctx) != nil {
		return
	}
	for _, row := range rows {
		stored, changed, err := s.store.MarkTaskPRInboxEvidenceStale(ctx, row.ID, row.HeadSHA, inboxEvidenceScope(ctx), fingerprint, attemptedAt)
		if err == nil && changed && stored != nil {
			if s.eventBus != nil {
				_ = s.eventBus.Publish(ctx, events.GitHubTaskPRUpdated, bus.NewEvent(events.GitHubTaskPRUpdated, "github", stored))
			}
		}
	}
}
