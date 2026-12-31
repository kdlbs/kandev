package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type githubPRSubscriptionReader interface {
	GetPRForWorkspace(context.Context, string, string, string, string, int) (*github.PR, error)
}

func agentSubscriptionGitHubTargetKey(pr *github.TaskPR) string {
	if pr == nil || pr.PRNumber < 1 {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(pr.GitHubHost))
	if host == "" {
		if parsed, err := url.Parse(pr.PRURL); err == nil {
			host = strings.ToLower(parsed.Host)
		}
	}
	if host == "" {
		host = "github.com"
	}
	identity := fmt.Sprintf("github:%s:%s/%s#%d", host,
		strings.ToLower(strings.TrimSpace(pr.Owner)), strings.ToLower(strings.TrimSpace(pr.Repo)), pr.PRNumber)
	return agentSubscriptionTargetKey(models.AgentSubscriptionTargetChangeRequest, identity)
}

func (s *Service) ResolveAgentSubscriptionChangeRequest(
	ctx context.Context,
	workspaceID, taskID, identity string,
) (*models.AgentSubscription, error) {
	if strings.HasPrefix(identity, "gitlab:") {
		return s.resolveAgentSubscriptionGitLabMR(ctx, workspaceID, taskID, identity)
	}
	if s.githubService == nil {
		return nil, errors.New("GitHub service is unavailable")
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.WorkspaceID != workspaceID || taskArchived(task) {
		return nil, repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	targetKey := agentSubscriptionTargetKey(models.AgentSubscriptionTargetChangeRequest, identity)
	pr, err := s.agentSubscriptionLinkedGitHubPR(ctx, taskID, targetKey)
	if err != nil {
		return nil, err
	}
	if pr == nil {
		return nil, repoerrors.ErrAgentSubscriptionNotLinked
	}
	if reason := agentSubscriptionGitHubEndReason(pr.State); reason != "" {
		return nil, repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	if reader, ok := s.githubService.(githubPRSubscriptionReader); ok {
		remote, readErr := reader.GetPRForWorkspace(ctx, workspaceID, "", pr.Owner, pr.Repo, pr.PRNumber)
		if readErr != nil {
			return nil, readErr
		}
		if remote != nil {
			if reason := agentSubscriptionGitHubEndReason(remote.State); reason != "" || remote.Locked {
				return nil, repoerrors.ErrAgentSubscriptionTargetUnavailable
			}
		}
	}
	label := fmt.Sprintf("%s/%s#%d", pr.Owner, pr.Repo, pr.PRNumber)
	return &models.AgentSubscription{
		WorkspaceID: workspaceID, TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey: targetKey, TargetTaskID: taskID, TargetURL: pr.PRURL, TargetLabel: label,
	}, nil
}

func (s *Service) agentSubscriptionLinkedGitHubPR(
	ctx context.Context,
	taskID, targetKey string,
) (*github.TaskPR, error) {
	if s.githubService == nil {
		return nil, errors.New("GitHub service is unavailable")
	}
	byTask, err := s.githubService.ListTaskPRs(ctx, []string{taskID})
	if err != nil {
		return nil, err
	}
	for _, pr := range byTask[taskID] {
		if pr != nil && pr.DetachedAt == nil && agentSubscriptionGitHubTargetKey(pr) == targetKey {
			return pr, nil
		}
	}
	return nil, nil
}

func agentSubscriptionGitHubEndReason(state string) models.AgentSubscriptionEndReason {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case githubPRStateMerged:
		return models.AgentSubscriptionEndMerged
	case githubPRStateClosed:
		return models.AgentSubscriptionEndClosed
	default:
		return ""
	}
}

func (s *Service) agentSubscriptionChangeRequestAdmissionBaseline(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
) (models.AgentSubscriptionOccurrence, error) {
	if subscription != nil && strings.HasPrefix(subscription.TargetKey, "change_request:gitlab:") {
		return s.agentSubscriptionGitLabAdmissionBaseline(ctx, subscription, event)
	}
	if subscription == nil || (event != agentSubscriptionEventChecksFinished &&
		event != agentSubscriptionEventChecksStalled && event != agentSubscriptionEventNewFeedback) {
		return models.AgentSubscriptionOccurrence{}, nil
	}
	pr, err := s.agentSubscriptionLinkedGitHubPR(ctx, subscription.TargetTaskID, subscription.TargetKey)
	if err != nil || pr == nil {
		return models.AgentSubscriptionOccurrence{}, err
	}
	switch event {
	case agentSubscriptionEventChecksFinished, agentSubscriptionEventChecksStalled:
		settlement := taskPRCheckSettlement(pr)
		if settlement == nil || settlement.SetDigest == "" {
			return models.AgentSubscriptionOccurrence{SourceUpdatedAt: pr.UpdatedAt}, nil
		}
		observedEvent := agentSubscriptionCheckEvent(&agentSubscriptionCheckSnapshot{
			HeadSHA: settlement.HeadSHA, SetDigest: settlement.SetDigest, Running: settlement.Running,
			Unfinished: settlement.Unfinished, Finished: settlement.Finished,
			UnchangedSince: settlement.UnchangedSince, ObservedAt: settlement.ObservedAt,
		})
		if observedEvent != event {
			return models.AgentSubscriptionOccurrence{SourceUpdatedAt: pr.UpdatedAt}, nil
		}
		return models.AgentSubscriptionOccurrence{LastKey: settlement.SetDigest,
			SeenKeys: []string{settlement.SetDigest}, SourceUpdatedAt: pr.UpdatedAt}, nil
	case agentSubscriptionEventNewFeedback:
		return models.AgentSubscriptionOccurrence{
			LastKey: agentSubscriptionFeedbackKey(taskPRFeedbackSnapshot(pr)), SourceUpdatedAt: pr.UpdatedAt,
		}, nil
	default:
		return models.AgentSubscriptionOccurrence{}, nil
	}
}

func (s *Service) agentSubscriptionChangeRequestCurrentState(
	ctx context.Context,
	taskID, targetKey string,
) (string, string, error) {
	if strings.HasPrefix(targetKey, "change_request:gitlab:") {
		return s.agentSubscriptionGitLabCurrentState(ctx, taskID, targetKey)
	}
	pr, err := s.agentSubscriptionLinkedGitHubPR(ctx, taskID, targetKey)
	if err != nil {
		return "", "", err
	}
	if pr == nil {
		return "", "", repoerrors.ErrAgentSubscriptionNotLinked
	}
	return agentSubscriptionGitHubCurrentState(pr)
}

func agentSubscriptionGitHubCurrentState(pr *github.TaskPR) (string, string, error) {
	return agentSubscriptionChangeRequestCheckState(agentSubscriptionGitHubCheckSnapshot(taskPRCheckSettlement(pr)))
}

func agentSubscriptionChangeRequestCheckState(snapshot *agentSubscriptionCheckSnapshot) (string, string, error) {
	if snapshot == nil {
		return "checks_running", "Current reported check state is not available.", nil
	}
	quiet := snapshot.ObservedAt.Sub(snapshot.UnchangedSince)
	if quiet < 0 {
		quiet = 0
	}
	if snapshot.Running == 0 && snapshot.Unfinished == 0 && snapshot.Finished == 0 {
		if quiet >= agentSubscriptionCheckStalledDelay {
			return agentSubscriptionEventChecksStalled, "No reported checks.", nil
		}
		return "no_checks", "No reported checks.", nil
	}
	if snapshot.Running == 0 && snapshot.Unfinished == 0 && snapshot.Finished > 0 &&
		quiet >= agentSubscriptionCheckFinishedDelay {
		state := "checks_passed"
		if snapshot.Failed > 0 {
			state = "checks_failed"
		} else if snapshot.Skipped == snapshot.Finished {
			state = "checks_skipped"
		}
		return state, fmt.Sprintf("%d passed, %d failed, %d skipped.",
			snapshot.Passed, snapshot.Failed, snapshot.Skipped), nil
	}
	if snapshot.Running == 0 && quiet >= agentSubscriptionCheckStalledDelay {
		return agentSubscriptionEventChecksStalled,
			fmt.Sprintf("%d running, %d unfinished.", snapshot.Running, snapshot.Unfinished), nil
	}
	return "checks_running", fmt.Sprintf("%d running, %d unfinished, %d finished.",
		snapshot.Running, snapshot.Unfinished, snapshot.Finished), nil
}

func (s *Service) handleAgentSubscriptionGitHubPRUpdated(ctx context.Context, event *bus.Event) error {
	if event == nil {
		return nil
	}
	pr, ok := event.Data.(*github.TaskPR)
	if !ok || pr == nil {
		return nil
	}
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return err
	}
	rows, err := store.ListActiveByTargetKey(ctx, pr.WorkspaceID, agentSubscriptionGitHubTargetKey(pr))
	if err != nil {
		return err
	}
	return s.evaluateAgentSubscriptionGitHubPRRows(ctx, pr, rows)
}

func (s *Service) evaluateAgentSubscriptionGitHubPRRows(
	ctx context.Context,
	pr *github.TaskPR,
	rows []*models.AgentSubscription,
) error {
	for _, subscription := range rows {
		if subscription == nil || subscription.TargetTaskID != pr.TaskID ||
			subscription.WorkspaceID != pr.WorkspaceID {
			continue
		}
		if reason := agentSubscriptionGitHubEndReason(pr.State); reason != "" {
			event := string(reason)
			_, _, err := s.endAgentSubscription(ctx, subscription.ID, reason, event, pr.HeadSHA)
			if err != nil {
				return err
			}
			continue
		}
		if err := s.evaluateGitHubChangeRequestSubscription(ctx, subscription, pr); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) evaluateGitHubChangeRequestSubscription(
	ctx context.Context,
	subscription *models.AgentSubscription,
	pr *github.TaskPR,
) error {
	settlement := taskPRCheckSettlement(pr)
	checks := agentSubscriptionGitHubCheckSnapshot(settlement)
	observedAt := pr.UpdatedAt
	if settlement != nil {
		observedAt = settlement.ObservedAt
	}
	return s.evaluateAgentSubscriptionChangeRequest(ctx, subscription.ID, checks,
		taskPRFeedbackSnapshot(pr), pr.UpdatedAt, observedAt)
}

func agentSubscriptionGitHubCheckSnapshot(settlement *github.CheckSettlement) *agentSubscriptionCheckSnapshot {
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

func taskPRCheckSettlement(pr *github.TaskPR) *github.CheckSettlement {
	if pr == nil || pr.CheckSummary == nil || pr.CheckSummary.HeadSHA != pr.HeadSHA {
		return nil
	}
	return pr.CheckSummary.Settlement
}

func taskPRFeedbackSnapshot(pr *github.TaskPR) agentSubscriptionFeedbackSnapshot {
	if pr == nil {
		return agentSubscriptionFeedbackSnapshot{}
	}
	historyPopulated := pr.InboxEvidence != nil && pr.InboxEvidence.ReviewHistory != nil &&
		pr.InboxEvidence.ReviewHistory.HeadSHA == pr.HeadSHA &&
		pr.InboxEvidence.ReviewHistory.ReviewCount != nil
	return agentSubscriptionFeedbackSnapshot{
		HeadSHA: pr.HeadSHA, ReviewHistoryPopulated: historyPopulated,
		ReviewCount: pr.ReviewCount, CommentCount: pr.CommentCount,
		UnresolvedReviewThreads: pr.UnresolvedReviewThreads, ReviewState: pr.ReviewState,
	}
}

func (s *Service) handleAgentSubscriptionGitHubPRDeleted(ctx context.Context, event *bus.Event) error {
	deleted, ok := event.Data.(*github.TaskPRDeletedEvent)
	if !ok || deleted == nil || deleted.TaskID == "" {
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
			subscription.TargetTaskID == deleted.TaskID && subscription.WorkspaceID == deleted.WorkspaceID {
			if err := s.reconcileAgentSubscription(ctx, subscription); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) reconcileAgentChangeRequestTarget(
	ctx context.Context,
	subscription *models.AgentSubscription,
) error {
	if strings.HasPrefix(subscription.TargetKey, "change_request:gitlab:") {
		return s.reconcileAgentGitLabChangeRequestTarget(ctx, subscription)
	}
	pr, err := s.agentSubscriptionLinkedGitHubPR(ctx, subscription.TargetTaskID, subscription.TargetKey)
	if err != nil {
		return err
	}
	if pr == nil {
		_, _, err := s.endAgentSubscription(ctx, subscription.ID, models.AgentSubscriptionEndUnlinked, "", "")
		return err
	}
	if reason := agentSubscriptionGitHubEndReason(pr.State); reason != "" {
		_, _, err := s.endAgentSubscription(ctx, subscription.ID, reason, string(reason), pr.HeadSHA)
		return err
	}
	return s.evaluateGitHubChangeRequestSubscription(ctx, subscription, pr)
}

func (s *Service) ListSubscribedPRTargets(ctx context.Context) ([]github.SubscribedPRTarget, error) {
	store, err := s.agentSubscriptionRepository()
	if err != nil {
		return nil, err
	}
	rows, err := store.ListAgentSubscriptionsForReconciliation(ctx)
	if err != nil {
		return nil, err
	}
	targets := make([]github.SubscribedPRTarget, 0, len(rows))
	targetIndexes := make(map[string]int, len(rows))
	for _, subscription := range rows {
		if subscription == nil || subscription.Status != models.AgentSubscriptionStatusActive ||
			subscription.TargetKind != models.AgentSubscriptionTargetChangeRequest ||
			(!containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventChecksFinished) &&
				!containsAgentSubscriptionEvent(subscription.Events, agentSubscriptionEventNewFeedback)) {
			continue
		}
		host, owner, repo, number, ok := parseAgentSubscriptionGitHubIdentity(subscription.TargetKey)
		if !ok {
			continue
		}
		identity := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%d",
			subscription.WorkspaceID, subscription.TargetTaskID, host, owner, repo, number)
		index, exists := targetIndexes[identity]
		if !exists {
			index = len(targets)
			targetIndexes[identity] = index
			targets = append(targets, github.SubscribedPRTarget{
				WorkspaceID: subscription.WorkspaceID, TaskID: subscription.TargetTaskID,
				GitHubHost: host, Owner: owner, Repo: repo, PRNumber: number,
			})
		}
		targets[index].Events = appendUniqueString(targets[index].Events, subscription.Events...)
	}
	return targets, nil
}

func appendUniqueString(values []string, additions ...string) []string {
	for _, addition := range additions {
		if addition == "" || containsAgentSubscriptionEvent(values, addition) {
			continue
		}
		values = append(values, addition)
	}
	return values
}

func parseAgentSubscriptionGitHubIdentity(targetKey string) (string, string, string, int, bool) {
	identity := strings.TrimPrefix(targetKey, "change_request:")
	if identity == targetKey || !strings.HasPrefix(identity, "github:") {
		return "", "", "", 0, false
	}
	value := strings.TrimPrefix(identity, "github:")
	separator := strings.LastIndex(value, ":")
	if separator < 1 {
		return "", "", "", 0, false
	}
	host := value[:separator]
	repository := value[separator+1:]
	ownerRepo, numberValue, ok := strings.Cut(repository, "#")
	if !ok {
		return "", "", "", 0, false
	}
	owner, repo, ok := strings.Cut(ownerRepo, "/")
	if !ok || strings.Contains(repo, "/") {
		return "", "", "", 0, false
	}
	number, err := strconv.Atoi(numberValue)
	return host, owner, repo, number, err == nil && host != "" && owner != "" && repo != "" && number > 0
}
