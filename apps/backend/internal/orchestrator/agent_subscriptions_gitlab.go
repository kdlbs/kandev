package orchestrator

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func agentSubscriptionGitLabTargetKey(mr *gitlab.TaskMR) string {
	if mr == nil || mr.MRIID < 1 || strings.TrimSpace(mr.ProjectPath) == "" {
		return ""
	}
	host := normalizeGitLabSubscriptionHost(mr.Host)
	if host == "" {
		if parsed, err := url.Parse(mr.MRURL); err == nil {
			host = strings.ToLower(parsed.Host)
		}
	}
	if host == "" {
		return ""
	}
	identity := fmt.Sprintf("gitlab:%s/%s#%d", host, strings.ToLower(strings.TrimSpace(mr.ProjectPath)), mr.MRIID)
	return agentSubscriptionTargetKey(models.AgentSubscriptionTargetChangeRequest, identity)
}

func normalizeGitLabSubscriptionHost(host string) string {
	host = strings.TrimSpace(host)
	if parsed, err := url.Parse(host); err == nil && parsed.Host != "" {
		return strings.ToLower(parsed.Host)
	}
	return strings.ToLower(strings.TrimRight(host, "/"))
}

func parseAgentSubscriptionGitLabIdentity(targetKey string) (string, string, int, bool) {
	identity := strings.TrimPrefix(targetKey, "change_request:")
	if identity == targetKey || !strings.HasPrefix(identity, "gitlab:") {
		return "", "", 0, false
	}
	value := strings.TrimPrefix(identity, "gitlab:")
	host, repository, ok := strings.Cut(value, "/")
	if !ok || host == "" {
		return "", "", 0, false
	}
	projectPath, iidValue, ok := strings.Cut(repository, "#")
	if !ok || projectPath == "" || strings.Contains(iidValue, "#") {
		return "", "", 0, false
	}
	iid, err := strconv.Atoi(iidValue)
	return host, projectPath, iid, err == nil && iid > 0
}

func (s *Service) resolveAgentSubscriptionGitLabMR(
	ctx context.Context,
	workspaceID, taskID, identity string,
) (*models.AgentSubscription, error) {
	if s.gitlabMRAutomation == nil {
		return nil, fmt.Errorf("GitLab service is unavailable")
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.WorkspaceID != workspaceID || taskArchived(task) {
		return nil, repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	targetKey := agentSubscriptionTargetKey(models.AgentSubscriptionTargetChangeRequest, identity)
	mr, err := s.agentSubscriptionLinkedGitLabMR(ctx, taskID, targetKey)
	if err != nil {
		return nil, err
	}
	if mr == nil {
		return nil, repoerrors.ErrAgentSubscriptionNotLinked
	}
	if agentSubscriptionGitLabEndReason(mr.State) != "" || strings.EqualFold(strings.TrimSpace(mr.State), "locked") {
		return nil, repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	snapshot, err := s.gitlabMRAutomation.GetMRAutomationSnapshot(
		ctx, workspaceID, mr.Host, mr.ProjectPath, mr.MRIID,
	)
	if err != nil {
		return nil, err
	}
	if err := s.applyAgentSubscriptionGitLabAdmissionSnapshot(ctx, mr, snapshot); err != nil {
		return nil, err
	}
	label := fmt.Sprintf("%s!%d", mr.ProjectPath, mr.MRIID)
	return &models.AgentSubscription{
		WorkspaceID: workspaceID, TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey: targetKey, TargetTaskID: taskID, TargetURL: mr.MRURL, TargetLabel: label,
	}, nil
}

func (s *Service) applyAgentSubscriptionGitLabAdmissionSnapshot(
	ctx context.Context,
	mr *gitlab.TaskMR,
	snapshot *gitlab.MRAutomationSnapshot,
) error {
	if snapshot == nil {
		return nil
	}
	if snapshot.MR != nil &&
		(agentSubscriptionGitLabEndReason(snapshot.MR.State) != "" || strings.EqualFold(snapshot.MR.State, "locked")) {
		return repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	return s.updateAgentSubscriptionGitLabDiscussionCount(ctx, mr, snapshot.UnresolvedDiscussions)
}

func (s *Service) agentSubscriptionLinkedGitLabMR(
	ctx context.Context,
	taskID, targetKey string,
) (*gitlab.TaskMR, error) {
	if s.gitlabMRAutomation == nil {
		return nil, fmt.Errorf("GitLab service is unavailable")
	}
	mrs, err := s.gitlabMRAutomation.ListTaskMRsByTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	for _, mr := range mrs {
		if mr != nil && agentSubscriptionGitLabTargetKey(mr) == targetKey {
			return mr, nil
		}
	}
	return nil, nil
}

func agentSubscriptionGitLabEndReason(state string) models.AgentSubscriptionEndReason {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case githubPRStateMerged:
		return models.AgentSubscriptionEndMerged
	case githubPRStateClosed:
		return models.AgentSubscriptionEndClosed
	default:
		return ""
	}
}

func (s *Service) agentSubscriptionGitLabAdmissionBaseline(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
) (models.AgentSubscriptionOccurrence, error) {
	if subscription == nil {
		return models.AgentSubscriptionOccurrence{}, nil
	}
	mr, err := s.agentSubscriptionLinkedGitLabMR(ctx, subscription.TargetTaskID, subscription.TargetKey)
	if err != nil || mr == nil {
		return models.AgentSubscriptionOccurrence{}, err
	}
	switch event {
	case agentSubscriptionEventChecksFinished, agentSubscriptionEventChecksStalled:
		settlement := taskMRGitLabCheckSettlement(mr)
		if settlement == nil || settlement.SetDigest == "" {
			return models.AgentSubscriptionOccurrence{SourceUpdatedAt: mr.UpdatedAt}, nil
		}
		observedEvent := agentSubscriptionCheckEvent(agentSubscriptionGitLabCheckSnapshot(settlement))
		if observedEvent != event {
			return models.AgentSubscriptionOccurrence{SourceUpdatedAt: mr.UpdatedAt}, nil
		}
		return models.AgentSubscriptionOccurrence{
			LastKey: settlement.SetDigest, SeenKeys: []string{settlement.SetDigest}, SourceUpdatedAt: mr.UpdatedAt,
		}, nil
	case agentSubscriptionEventNewFeedback:
		return models.AgentSubscriptionOccurrence{
			LastKey:         agentSubscriptionFeedbackKey(agentSubscriptionGitLabFeedbackSnapshot(mr)),
			SourceUpdatedAt: mr.UpdatedAt,
		}, nil
	default:
		return models.AgentSubscriptionOccurrence{}, nil
	}
}

func (s *Service) agentSubscriptionGitLabCurrentState(
	ctx context.Context,
	taskID, targetKey string,
) (string, string, error) {
	mr, err := s.agentSubscriptionLinkedGitLabMR(ctx, taskID, targetKey)
	if err != nil {
		return "", "", err
	}
	if mr == nil {
		return "", "", repoerrors.ErrAgentSubscriptionNotLinked
	}
	return agentSubscriptionChangeRequestCheckState(agentSubscriptionGitLabCheckSnapshot(taskMRGitLabCheckSettlement(mr)))
}

func taskMRGitLabCheckSettlement(mr *gitlab.TaskMR) *github.CheckSettlement {
	if mr == nil || mr.CheckSettlement == nil || mr.CheckSettlement.HeadSHA != mr.HeadSHA {
		return nil
	}
	return mr.CheckSettlement
}

func agentSubscriptionGitLabCheckSnapshot(settlement *github.CheckSettlement) *agentSubscriptionCheckSnapshot {
	if settlement == nil {
		return nil
	}
	snapshot := &agentSubscriptionCheckSnapshot{
		HeadSHA: settlement.HeadSHA, SetDigest: settlement.SetDigest, Running: settlement.Running,
		Unfinished: settlement.Unfinished, Finished: settlement.Finished, Passed: settlement.Passed,
		Failed: settlement.Failed, Skipped: settlement.Skipped, UnchangedSince: settlement.UnchangedSince,
		ObservedAt: settlement.ObservedAt, FailedNames: append([]string(nil), settlement.FailedNames...),
	}
	for _, check := range settlement.UnfinishedRuns {
		snapshot.UnfinishedRuns = append(snapshot.UnfinishedRuns, agentSubscriptionUnfinishedCheck{
			Name: check.Name, Description: check.Description,
		})
	}
	return snapshot
}

func agentSubscriptionGitLabFeedbackSnapshot(mr *gitlab.TaskMR) agentSubscriptionFeedbackSnapshot {
	if mr == nil {
		return agentSubscriptionFeedbackSnapshot{}
	}
	return agentSubscriptionFeedbackSnapshot{
		HeadSHA: mr.HeadSHA, ReviewHistoryPopulated: true,
		ReviewCount: mr.ApprovalCount, UnresolvedReviewThreads: mr.UnresolvedDiscussions,
		ReviewState: mr.ApprovalState,
	}
}

func (s *Service) agentSubscriptionGitLabRows(
	ctx context.Context,
	workspaceID string,
	mr *gitlab.TaskMR,
) ([]*models.AgentSubscription, error) {
	if mr == nil || workspaceID == "" {
		return nil, nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		if s.repo == nil {
			return nil, nil
		}
		if _, ok := s.repo.(agentSubscriptionStore); !ok {
			return nil, nil
		}
		return nil, err
	}
	return store.ListActiveByTargetKey(ctx, workspaceID, agentSubscriptionGitLabTargetKey(mr))
}

func agentSubscriptionGitLabRowsNeedFeedback(taskID string, rows []*models.AgentSubscription) bool {
	for _, subscription := range rows {
		if subscription != nil && subscription.TargetTaskID == taskID &&
			subscription.Status == models.AgentSubscriptionStatusActive &&
			containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventNewFeedback) {
			return true
		}
	}
	return false
}

func (s *Service) evaluateAgentSubscriptionGitLabMRRows(
	ctx context.Context,
	workspaceID string,
	mr *gitlab.TaskMR,
	rows []*models.AgentSubscription,
) error {
	if mr == nil {
		return nil
	}
	for _, subscription := range rows {
		if subscription == nil || subscription.TargetTaskID != mr.TaskID || subscription.WorkspaceID != workspaceID ||
			subscription.Status != models.AgentSubscriptionStatusActive {
			continue
		}
		if reason := agentSubscriptionGitLabEndReason(mr.State); reason != "" {
			_, _, err := s.endAgentSubscription(ctx, subscription.ID, reason, string(reason), mr.HeadSHA)
			if err != nil {
				return err
			}
			continue
		}
		if err := s.evaluateGitLabChangeRequestSubscription(ctx, subscription, mr); err != nil {
			return err
		}
	}
	return nil
}

func cloneGitLabTaskMR(mr *gitlab.TaskMR) *gitlab.TaskMR {
	if mr == nil {
		return nil
	}
	cloned := *mr
	return &cloned
}

type gitLabMRDiscussionCountUpdater interface {
	UpdateTaskMRUnresolvedDiscussionsAt(context.Context, string, int) (time.Time, error)
}

func (s *Service) updateAgentSubscriptionGitLabDiscussionCount(
	ctx context.Context,
	mr *gitlab.TaskMR,
	count int,
) error {
	if mr == nil {
		return nil
	}
	if updater, ok := s.gitlabMRAutomation.(gitLabMRDiscussionCountUpdater); ok && mr.ID != "" {
		updatedAt, err := updater.UpdateTaskMRUnresolvedDiscussionsAt(ctx, mr.ID, count)
		if err != nil {
			return err
		}
		mr.UpdatedAt = updatedAt
	}
	mr.UnresolvedDiscussions = count
	return nil
}

func (s *Service) evaluateGitLabChangeRequestSubscription(
	ctx context.Context,
	subscription *models.AgentSubscription,
	mr *gitlab.TaskMR,
) error {
	checks := agentSubscriptionGitLabCheckSnapshot(taskMRGitLabCheckSettlement(mr))
	observedAt := mr.UpdatedAt
	if mr.CheckSettlement != nil {
		observedAt = mr.CheckSettlement.ObservedAt
	} else if mr.LastSyncedAt != nil {
		observedAt = *mr.LastSyncedAt
	}
	return s.evaluateAgentSubscriptionChangeRequest(ctx, subscription.ID, checks,
		agentSubscriptionGitLabFeedbackSnapshot(mr), mr.UpdatedAt, observedAt)
}

func (s *Service) handleAgentSubscriptionGitLabMRDeleted(ctx context.Context, event *bus.Event) error {
	var deleted gitlab.TaskMRDeletedEvent
	if !decodeAgentSubscriptionEvent(event, &deleted) || deleted.TaskID == "" || deleted.WorkspaceID == "" {
		return nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return err
	}
	for _, subscription := range rows {
		if subscription != nil && subscription.Status == models.AgentSubscriptionStatusActive &&
			subscription.TargetKind == models.AgentSubscriptionTargetChangeRequest &&
			subscription.TargetTaskID == deleted.TaskID && subscription.WorkspaceID == deleted.WorkspaceID &&
			strings.HasPrefix(subscription.TargetKey, "change_request:gitlab:") {
			if err := s.reconcileAgentSubscription(ctx, subscription); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) reconcileAgentGitLabChangeRequestTarget(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	mr, err := s.agentSubscriptionLinkedGitLabMR(ctx, subscription.TargetTaskID, subscription.TargetKey)
	if err != nil {
		return err
	}
	if mr == nil {
		_, _, err := s.endAgentSubscription(ctx, subscription.ID, models.AgentSubscriptionEndUnlinked, "", "")
		return err
	}
	if reason := agentSubscriptionGitLabEndReason(mr.State); reason != "" {
		_, _, err := s.endAgentSubscription(ctx, subscription.ID, reason, string(reason), mr.HeadSHA)
		return err
	}
	return s.evaluateGitLabChangeRequestSubscription(ctx, subscription, mr)
}

func (s *Service) ListSubscribedMRTargets(ctx context.Context) ([]gitlab.SubscribedMRTarget, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return nil, err
	}
	targets := make([]gitlab.SubscribedMRTarget, 0, len(rows))
	indexes := make(map[string]int, len(rows))
	for _, subscription := range rows {
		if subscription == nil || subscription.Status != models.AgentSubscriptionStatusActive ||
			subscription.TargetKind != models.AgentSubscriptionTargetChangeRequest {
			continue
		}
		host, projectPath, iid, ok := parseAgentSubscriptionGitLabIdentity(subscription.TargetKey)
		if !ok {
			continue
		}
		linked, err := s.agentSubscriptionLinkedGitLabMR(ctx, subscription.TargetTaskID, subscription.TargetKey)
		if err != nil {
			return nil, err
		}
		if linked == nil {
			continue
		}
		identity := strings.Join([]string{subscription.WorkspaceID, subscription.TargetTaskID, host, projectPath, strconv.Itoa(iid)}, "\x00")
		index, exists := indexes[identity]
		if !exists {
			index = len(targets)
			indexes[identity] = index
			targets = append(targets, gitlab.SubscribedMRTarget{
				WorkspaceID: subscription.WorkspaceID, TaskID: linked.TaskID,
				RepositoryID: linked.RepositoryID, GitLabHost: linked.Host,
				ProjectPath: linked.ProjectPath, MRIID: linked.MRIID,
			})
		}
		targets[index].Events = appendUniqueString(targets[index].Events, subscription.Events...)
	}
	return targets, nil
}
