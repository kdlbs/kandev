package github

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	subscribedPRChecksEvent             = "checks_finished"
	subscribedPRChecksPerTick           = 10
	subscribedPRCheckPassTimeout        = 60 * time.Second
	subscribedPRCheckRunningInterval    = 2 * time.Minute
	subscribedPRCheckSettledInterval    = 5 * time.Minute
	subscribedPRCheckConfirmationWindow = CheckSettlementConfirmationWindow
	subscribedPRCheckStallWindow        = CheckSettlementStallWindow
)

type subscribedPRCheckTargetKey struct {
	workspace string
	host      string
	owner     string
	repo      string
	number    int
}

type subscribedPRCheckTarget struct {
	key             subscribedPRCheckTargetKey
	rows            []*TaskPR
	observedAt      time.Time
	oldestIsMissing bool
	due             bool
}

func subscribedPRCheckReadDue(now time.Time, currentHead string, settlement *CheckSettlement) bool {
	if settlement == nil || settlement.HeadSHA != currentHead || settlement.ObservedAt.IsZero() {
		return true
	}
	if now.Before(settlement.ObservedAt) {
		return false
	}
	if settlement.Running > 0 {
		return now.Sub(settlement.ObservedAt) >= subscribedPRCheckRunningInterval
	}
	quiet := settlement.ObservedAt.Sub(settlement.UnchangedSince)
	if quiet < 0 {
		return false
	}
	eventWindow := subscribedPRCheckStallWindow
	if settlement.Finished > 0 && settlement.Unfinished == 0 {
		eventWindow = subscribedPRCheckConfirmationWindow
	}
	if quiet < eventWindow {
		return true
	}
	return now.Sub(settlement.ObservedAt) >= subscribedPRCheckSettledInterval
}

func (p *Poller) runSubscribedPRCheckPass(ctx context.Context) error {
	if p == nil || p.service == nil || p.service.store == nil || ctx.Err() != nil {
		return nil
	}
	passCtx, cancel := context.WithTimeout(ctx, subscribedPRCheckPassTimeout)
	defer cancel()
	passCtx = withWaitingGitHubAdmission(passCtx)
	targets, err := p.service.subscribedPRTargets(passCtx)
	if err != nil {
		return fmt.Errorf("list subscribed PR check targets: %w", err)
	}
	selected, taskIDs := activeSubscribedPRCheckTargets(targets)
	if len(selected) == 0 {
		return nil
	}
	rowsByTask, err := p.service.ListTaskPRsByTaskIDs(passCtx, taskIDs)
	if err != nil {
		return fmt.Errorf("list subscribed PR task rows: %w", err)
	}
	due := oldestDueSubscribedPRCheckTargets(p.subscribedPRCheckTargets(passCtx, selected, rowsByTask))
	if len(due) == 0 {
		return nil
	}
	var failures []error
	for _, target := range due {
		if passCtx.Err() != nil {
			break
		}
		p.recordSubscribedPRCheckAttempt(target.key)
		if err := p.refreshAndSyncSubscribedPRChecks(passCtx, target); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func activeSubscribedPRCheckTargets(targets []SubscribedPRTarget) ([]SubscribedPRTarget, []string) {
	selected := make([]SubscribedPRTarget, 0, len(targets))
	taskIDs := make([]string, 0, len(targets))
	seenTasks := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if target.WorkspaceID == "" || target.TaskID == "" || target.PRNumber < 1 ||
			!containsSubscribedPREvent(target.Events, subscribedPRChecksEvent) {
			continue
		}
		selected = append(selected, target)
		if _, ok := seenTasks[target.TaskID]; ok {
			continue
		}
		seenTasks[target.TaskID] = struct{}{}
		taskIDs = append(taskIDs, target.TaskID)
	}
	return selected, taskIDs
}

func oldestDueSubscribedPRCheckTargets(due []subscribedPRCheckTarget) []subscribedPRCheckTarget {
	sort.Slice(due, func(i, j int) bool {
		if !due[i].observedAt.Equal(due[j].observedAt) {
			if due[i].observedAt.IsZero() {
				return true
			}
			if due[j].observedAt.IsZero() {
				return false
			}
			return due[i].observedAt.Before(due[j].observedAt)
		}
		return subscribedPRCheckKeyString(due[i].key) < subscribedPRCheckKeyString(due[j].key)
	})
	if len(due) > subscribedPRChecksPerTick {
		return due[:subscribedPRChecksPerTick]
	}
	return due
}

func containsSubscribedPREvent(events []string, event string) bool {
	for _, candidate := range events {
		if candidate == event {
			return true
		}
	}
	return false
}

func (p *Poller) subscribedPRCheckTargets(
	ctx context.Context,
	targets []SubscribedPRTarget,
	rowsByTask map[string][]*TaskPR,
) []subscribedPRCheckTarget {
	groups := make(map[subscribedPRCheckTargetKey]*subscribedPRCheckTarget, len(targets))
	now := p.now()
	for _, target := range targets {
		key := subscribedPRCheckKey(target)
		for _, row := range rowsByTask[target.TaskID] {
			if !subscribedPRCheckRowMatches(target, key, row) {
				continue
			}
			group := groups[key]
			if group == nil {
				group = &subscribedPRCheckTarget{key: key}
				groups[key] = group
			}
			group.addSubscribedPRCheckRow(row, now)
		}
	}
	result := make([]subscribedPRCheckTarget, 0, len(groups))
	for _, group := range groups {
		if !group.due {
			continue
		}
		group.rows = sortTaskPRRowsByTask(group.rows)
		// A read that keeps failing must not hold its place in the queue.
		if attempted := p.subscribedCheckAttempts[group.key]; attempted.After(group.observedAt) {
			group.observedAt = attempted
		}
		result = append(result, *group)
	}
	return result
}

func (p *Poller) recordSubscribedPRCheckAttempt(key subscribedPRCheckTargetKey) {
	if p.subscribedCheckAttempts == nil {
		p.subscribedCheckAttempts = make(map[subscribedPRCheckTargetKey]time.Time)
	}
	p.subscribedCheckAttempts[key] = p.now()
}

func subscribedPRCheckKey(target SubscribedPRTarget) subscribedPRCheckTargetKey {
	return subscribedPRCheckTargetKey{
		workspace: target.WorkspaceID,
		host:      normalizedResourceHost(target.GitHubHost),
		owner:     strings.ToLower(strings.TrimSpace(target.Owner)),
		repo:      strings.ToLower(strings.TrimSpace(target.Repo)),
		number:    target.PRNumber,
	}
}

func subscribedPRCheckRowMatches(target SubscribedPRTarget, key subscribedPRCheckTargetKey, row *TaskPR) bool {
	return row != nil && row.TaskID == target.TaskID && row.WorkspaceID == target.WorkspaceID &&
		row.DetachedAt == nil && row.State == prStateOpen && row.PRNumber == target.PRNumber &&
		strings.EqualFold(row.Owner, target.Owner) && strings.EqualFold(row.Repo, target.Repo) &&
		normalizedResourceHost(row.GitHubHost) == key.host
}

func (group *subscribedPRCheckTarget) addSubscribedPRCheckRow(row *TaskPR, now time.Time) {
	group.rows = appendUniqueTaskPR(group.rows, row)
	var settlement *CheckSettlement
	if summary := validCheckSummary(row.CheckSummary, row.HeadSHA); summary != nil {
		settlement = summary.Settlement
	}
	if subscribedPRCheckReadDue(now, row.HeadSHA, settlement) {
		group.due = true
	}
	if settlement == nil || settlement.ObservedAt.IsZero() {
		group.observedAt = time.Time{}
		group.oldestIsMissing = true
		return
	}
	if !group.oldestIsMissing && (group.observedAt.IsZero() || settlement.ObservedAt.Before(group.observedAt)) {
		group.observedAt = settlement.ObservedAt
	}
}

func appendUniqueTaskPR(rows []*TaskPR, candidate *TaskPR) []*TaskPR {
	for _, row := range rows {
		if row.ID == candidate.ID {
			return rows
		}
	}
	return append(rows, candidate)
}

func sortTaskPRRowsByTask(rows []*TaskPR) []*TaskPR {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].TaskID != rows[j].TaskID {
			return rows[i].TaskID < rows[j].TaskID
		}
		return rows[i].ID < rows[j].ID
	})
	return rows
}

func subscribedPRCheckKeyString(key subscribedPRCheckTargetKey) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d", key.workspace, key.host, key.owner, key.repo, key.number)
}

func (p *Poller) refreshAndSyncSubscribedPRChecks(ctx context.Context, target subscribedPRCheckTarget) error {
	service := p.service
	workspace := target.key.workspace
	scope := service.withInboxSyncScope(ctx, workspace)
	scope = withInboxSyncTargets(scope, inboxRowHealthTargets(target.rows))
	deferred, err := p.subscribedPRCheckReadDeferred(scope, workspace)
	if err != nil {
		p.recordSubscribedPRCheckOutcome(scope, workspace, target.rows, err)
		return err
	}
	if deferred {
		return nil
	}
	resolved, err := p.resolveSubscribedPRCheckClient(scope, target)
	if err != nil {
		p.recordSubscribedPRCheckOutcome(scope, workspace, target.rows, err)
		return err
	}
	eligible, err := p.eligibleSubscribedPRCheckRows(scope, target)
	if err != nil {
		p.recordSubscribedPRCheckOutcome(scope, workspace, target.rows, err)
		return err
	}
	if len(eligible) == 0 {
		return nil
	}
	operationCtx := withGitHubOperationFence(scope, service, workspace, resolved)
	operationCtx = withWaitingGitHubAdmission(operationCtx)
	err = p.readAndSyncSubscribedPRChecks(operationCtx, target, resolved, eligible)
	p.recordSubscribedPRCheckOutcome(scope, workspace, eligible, err)
	return err
}

func (p *Poller) subscribedPRCheckReadDeferred(ctx context.Context, workspace string) (bool, error) {
	now := p.now()
	p.refreshWorkspaceCircuitFingerprint(ctx, workspace)
	if p.circuits != nil && p.circuits.open(workspace, now) {
		incAuthCircuitSkip()
		return true, nil
	}
	retry, err := p.service.InboxAttentionRetryAt(ctx, workspace)
	if err != nil {
		return false, err
	}
	return retry != nil && retry.After(now), nil
}

func (p *Poller) resolveSubscribedPRCheckClient(
	ctx context.Context,
	target subscribedPRCheckTarget,
) (*resolvedServiceClient, error) {
	resolved, err := p.service.resolveAutomationClient(ctx, target.key.workspace, target.key.owner, target.key.repo)
	if err != nil {
		return nil, err
	}
	if normalizedResourceHost(resolved.host().String()) != target.key.host {
		return nil, ErrGitHubHostMismatch
	}
	settings, err := p.service.GetWorkspaceSettings(ctx, target.key.workspace)
	if err != nil {
		return nil, err
	}
	if !repositoryInWorkspaceScope(settings, target.key.owner, target.key.repo) {
		return nil, newRepoOutsideScopeErr(target.key.owner, target.key.repo)
	}
	return resolved, nil
}

func (p *Poller) eligibleSubscribedPRCheckRows(
	ctx context.Context,
	target subscribedPRCheckTarget,
) ([]*TaskPR, error) {
	eligible := make([]*TaskPR, 0, len(target.rows))
	for _, row := range target.rows {
		err := p.service.CheckPRWatchTargetAdmissionForWorkspace(
			ctx, target.key.workspace, "", row.TaskID, row.RepositoryID, row.HeadBranch,
		)
		if errors.Is(err, ErrPRWatchRetired) {
			continue
		}
		if err != nil {
			return nil, err
		}
		eligible = append(eligible, row)
	}
	return eligible, nil
}

func (p *Poller) readAndSyncSubscribedPRChecks(
	ctx context.Context,
	target subscribedPRCheckTarget,
	resolved *resolvedServiceClient,
	eligible []*TaskPR,
) error {
	status, err := resolved.Client.GetPRStatus(ctx, target.key.owner, target.key.repo, target.key.number)
	if err == nil && (status == nil || status.PR == nil) {
		err = errInboxNoObservation
	}
	if err == nil {
		for _, row := range eligible {
			if err = p.service.CheckPRWatchTargetAdmissionForWorkspace(
				ctx, target.key.workspace, "", row.TaskID, row.RepositoryID, row.HeadBranch,
			); err != nil {
				if errors.Is(err, ErrPRWatchRetired) {
					err = nil
					continue
				}
				break
			}
			if err = p.service.SyncTaskPR(ctx, row.TaskID, status); err != nil {
				break
			}
		}
	}
	return err
}

func (p *Poller) recordSubscribedPRCheckOutcome(ctx context.Context, workspace string, rows []*TaskPR, err error) {
	service := p.service
	service.recordInboxSyncOutcome(withInboxSyncTargets(ctx, inboxRowHealthTargets(rows)), workspace, err)
	if p.circuits != nil {
		p.circuits.recordError(workspace, err, p.now())
	}
	if err != nil && !errors.Is(err, ErrBackgroundAdmissionDeferred) && !inboxOutcomeIgnored(err) {
		scope, _ := ctx.Value(inboxSyncScopeKey{}).(inboxSyncScope)
		service.markInboxAssociationsStale(withInboxSyncTargets(ctx, inboxRowHealthTargets(rows)), rows, scope.attemptedAt)
	}
}
