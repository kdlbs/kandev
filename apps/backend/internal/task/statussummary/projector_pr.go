package statussummary

import (
	"fmt"
	"sort"
	"strings"
)

func applyPullRequestInputs(state *projectionState, inputs []PullRequestInput) {
	for index, input := range inputs {
		key := strings.TrimSpace(input.Key)
		if key == "" {
			key = strings.TrimSpace(input.URL)
		}
		if key == "" && input.Number > 0 {
			key = fmt.Sprintf("#%d", input.Number)
		}
		if key == "" {
			key = fmt.Sprintf("index:%d", index)
		}
		checksState, checkDisplayState, checkDisplayAuthoritative := effectiveChecksStates(
			input.ChecksState, input.CheckDisplayState, input.CheckDisplayHeadSHA, input.HeadSHA, input.CheckDisplayObserved,
		)
		state.prs[key] = pullRequestObservation{
			state:                     input.State,
			owner:                     input.Owner,
			repo:                      input.Repo,
			number:                    maxInt(input.Number, 0),
			url:                       input.URL,
			reviewState:               input.ReviewState,
			checksState:               checksState,
			checkDisplayState:         checkDisplayState,
			checkDisplayAuthoritative: checkDisplayAuthoritative,
			checkDisplayActive:        input.CheckDisplayActive,
			mergeableState:            input.MergeableState,
			hasMergeConflicts:         input.HasMergeConflicts,
			mergeQueueState:           input.MergeQueueState,
			unresolvedReviewCount:     maxInt(input.UnresolvedReviewCount, 0),
			pendingReviewCount:        maxInt(input.PendingReviewCount, 0),
			requiredReviews:           maxInt(input.RequiredReviews, 0),
			checksTotal:               maxInt(input.ChecksTotal, 0),
			checksPassing:             maxInt(input.ChecksPassing, 0),
			autoFixEnabled:            input.AutoFixEnabled,
			autoMergeEnabled:          input.AutoMergeEnabled,
			headSHA:                   boundedWorkflowValue(input.HeadSHA),
			workflowAttentionState:    boundedWorkflowValue(input.WorkflowAttentionState),
			workflowAttentionHeadSHA:  boundedWorkflowValue(input.WorkflowAttentionHeadSHA),
			workflowAttentionStale:    input.WorkflowAttentionStale,
		}
	}
}

// effectiveChecksStates keeps provider check state for readiness and returns
// the current-head display state for the CI indication. A known display state
// outranks aggregate counts from an older observation.
func effectiveChecksStates(state, display, displayHead, head string, displayObserved bool) (string, string, bool) {
	if !displayObserved || displayHead == "" || head == "" || displayHead != head {
		return state, "", false
	}
	return state, strings.ToLower(strings.TrimSpace(display)), true
}

func derivePullRequestSummary(state *projectionState) *PullRequestSummary {
	if !state.prObserved && state.prBaseline != nil {
		copy := *state.prBaseline
		return &copy
	}
	var summary PullRequestSummary
	var representative *pullRequestObservation
	var approvalRepresentative *pullRequestObservation
	var conflictRepresentative *pullRequestObservation
	var ciPick ciSelection
	keys := make([]string, 0, len(state.prs))
	for key := range state.prs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		observation := state.prs[key]
		summary.Count++
		if pullRequestHasMergeConflict(observation) {
			summary.HasMergeConflicts = true
			if conflictRepresentative == nil || betterPRRepresentative(observation, *conflictRepresentative) {
				copy := observation
				conflictRepresentative = &copy
			}
		}
		if strings.EqualFold(observation.state, prStateOpen) {
			summary.OpenCount++
			ciPick.consider(observation)
			if workflowApprovalRequired(observation) {
				if approvalRepresentative == nil ||
					(approvalRepresentative.workflowAttentionStale && !observation.workflowAttentionStale) ||
					(approvalRepresentative.workflowAttentionStale == observation.workflowAttentionStale &&
						betterPRRepresentative(observation, *approvalRepresentative)) {
					copy := observation
					approvalRepresentative = &copy
				}
			}
			if observation.autoFixEnabled {
				summary.AutoFixEnabled = true
			}
			if observation.autoMergeEnabled {
				summary.AutoMergeEnabled = true
			}
		}
		if pullRequestNeedsAttention(observation) {
			summary.Attention = true
		}
		if representative == nil || betterPRRepresentative(observation, *representative) {
			copy := observation
			representative = &copy
		}
	}
	if representative == nil {
		return nil
	}
	summary.State = representative.state
	summary.Number = representative.number
	summary.URL = truncateString(representative.url, maxPullRequestURLBytes)
	summary.AggregateState = aggregatePullRequestState(state.prs)
	if approvalRepresentative != nil {
		summary.WorkflowApprovalRequired = true
		summary.WorkflowApprovalStale = approvalRepresentative.workflowAttentionStale
		summary.WorkflowApprovalPRNumber = approvalRepresentative.number
		summary.WorkflowApprovalRepository = pullRequestRepositoryIdentity(*approvalRepresentative)
	}
	if conflictRepresentative != nil {
		summary.MergeConflictPRNumber = conflictRepresentative.number
		summary.MergeConflictRepository = pullRequestRepositoryIdentity(*conflictRepresentative)
	}
	ciPick.apply(&summary)
	summary.CornerHasProgress = pullRequestCornerHasProgress(conflictRepresentative, ciPick)
	summary.CornerHasFailure = conflictRepresentative != nil && conflictRepresentative.hasMixedCI()
	return &summary
}

// ciSelection keeps the highest-priority CI observation and its state
// together so the reduction does not track parallel variables.
type ciSelection struct {
	observation *pullRequestObservation
	state       string
}

func (c *ciSelection) consider(observation pullRequestObservation) {
	next := pullRequestCIState(observation)
	if next == prCIStateNone || !betterCIRepresentative(observation, next, c.observation, c.state) {
		return
	}
	copy := observation
	c.observation, c.state = &copy, next
}

func (c ciSelection) apply(summary *PullRequestSummary) {
	summary.CIState = prCIStateNone
	if c.observation == nil {
		return
	}
	summary.CIState = c.state
	summary.CIHasActiveChecks = c.state == prCIStateFailed && c.observation.hasMixedCI()
	summary.CIPRNumber = c.observation.number
	summary.CIRepository = pullRequestRepositoryIdentity(*c.observation)
	summary.CIStale = c.observation.workflowAttentionStale
}

// pullRequestCornerHasProgress reports whether the corner's status symbol has
// concurrent selected-check activity. A conflict owns the corner, so only that
// conflict's own PR supplies the signal. Otherwise progress belongs to the
// chosen CI observation and is meaningful alongside a non-progress symbol.
func pullRequestCornerHasProgress(conflict *pullRequestObservation, ci ciSelection) bool {
	if conflict != nil {
		return conflict.hasCheckProgress()
	}
	if ci.observation == nil || !ci.observation.hasCheckProgress() {
		return false
	}
	switch ci.state {
	case prCIStateFailed, prCIStateApprovalRequired, prCIStateAttention:
		return true
	default:
		return false
	}
}

// hasCheckProgress reports queued or running selected checks for the current
// head. Workflow attention, reviews, mergeability, aggregate color, and counts
// never imply activity.
func (pr pullRequestObservation) hasCheckProgress() bool {
	if !pr.checkDisplayAuthoritative {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(pr.checkDisplayState)) {
	case prStatePending:
		return true
	case prStateFailure:
		return pr.checkDisplayActive
	default:
		return false
	}
}

func pullRequestRepositoryIdentity(observation pullRequestObservation) string {
	owner := strings.TrimSpace(observation.owner)
	repo := strings.TrimSpace(observation.repo)
	if owner == "" || repo == "" {
		return ""
	}
	return truncateString(owner+"/"+repo, maxPullRequestRepositoryBytes)
}

func workflowApprovalRequired(pr pullRequestObservation) bool {
	return strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) &&
		pr.headSHA != "" &&
		strings.EqualFold(pr.headSHA, pr.workflowAttentionHeadSHA) &&
		strings.EqualFold(pr.workflowAttentionState, "approval_required")
}

// pullRequestCIState is the ordered display decision table for one pull
// request. It is intentionally independent of the aggregate icon state, which
// mutes draft PRs, and never infers CI from review, queue, or mergeability.
func pullRequestCIState(pr pullRequestObservation) string {
	if !strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) {
		return prCIStateNone
	}
	checksState := pr.effectiveChecksState()
	if strings.EqualFold(strings.TrimSpace(checksState), prStateFailure) {
		return prCIStateFailed
	}
	if workflowApprovalRequired(pr) {
		return prCIStateApprovalRequired
	}
	if workflowActionRequired(pr) || strings.EqualFold(strings.TrimSpace(checksState), prStateUnstable) {
		return prCIStateAttention
	}
	if strings.EqualFold(strings.TrimSpace(checksState), prStatePending) {
		return prCIStateInProgress
	}
	return prCIStateNone
}

func workflowActionRequired(pr pullRequestObservation) bool {
	return strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) &&
		pr.headSHA != "" &&
		strings.EqualFold(pr.headSHA, pr.workflowAttentionHeadSHA) &&
		strings.EqualFold(pr.workflowAttentionState, prStateActionRequired)
}

func workflowAttentionRequired(pr pullRequestObservation) bool {
	return workflowApprovalRequired(pr) || workflowActionRequired(pr)
}

// effectiveChecksState prefers a current-head display observation over the
// provider aggregate. The display value is authoritative even when empty.
func (pr pullRequestObservation) effectiveChecksState() string {
	if pr.checkDisplayAuthoritative {
		return strings.ToLower(strings.TrimSpace(pr.checkDisplayState))
	}
	return strings.ToLower(strings.TrimSpace(pr.checksState))
}

func pullRequestCIStateRank(state string) int {
	switch state {
	case prCIStateFailed:
		return 4
	case prCIStateApprovalRequired:
		return 3
	case prCIStateAttention:
		return 2
	case prCIStateInProgress:
		return 1
	default:
		return 0
	}
}

func (pr pullRequestObservation) hasMixedCI() bool {
	return pr.checkDisplayAuthoritative && pr.checkDisplayState == prStateFailure && pr.checkDisplayActive
}

func betterCIRepresentative(
	candidate pullRequestObservation,
	candidateState string,
	current *pullRequestObservation,
	currentState string,
) bool {
	if current == nil {
		return true
	}
	candidateRank := pullRequestCIStateRank(candidateState)
	currentRank := pullRequestCIStateRank(currentState)
	if candidateRank != currentRank {
		return candidateRank > currentRank
	}
	if candidateState == prCIStateFailed && candidate.hasMixedCI() != current.hasMixedCI() {
		return candidate.hasMixedCI()
	}
	if candidate.workflowAttentionStale != current.workflowAttentionStale {
		return current.workflowAttentionStale
	}
	if candidate.number != current.number {
		return candidate.number < current.number
	}
	return candidate.url < current.url
}

func boundedWorkflowValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 {
		return ""
	}
	return value
}

func equalPullRequestSummary(left, right *PullRequestSummary) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func pullRequestNeedsAttention(pr pullRequestObservation) bool {
	if strings.EqualFold(pr.reviewState, prStateChanges) ||
		strings.EqualFold(pr.checksState, prStateFailure) ||
		strings.EqualFold(pr.mergeableState, prStateBlocked) ||
		strings.EqualFold(pr.mergeableState, prStateDirty) ||
		pr.unresolvedReviewCount > 0 {
		return true
	}
	if pr.requiredReviews > 0 && pr.pendingReviewCount > 0 {
		return true
	}
	if strings.EqualFold(pr.checksState, prStatePending) {
		return true
	}
	return pr.checksTotal > 0 && pr.checksPassing < pr.checksTotal
}

func betterPRRepresentative(candidate, current pullRequestObservation) bool {
	candidateOpen := strings.EqualFold(candidate.state, prStateOpen)
	currentOpen := strings.EqualFold(current.state, prStateOpen)
	if candidateOpen != currentOpen {
		return candidateOpen
	}
	candidateAttention := pullRequestNeedsAttention(candidate)
	currentAttention := pullRequestNeedsAttention(current)
	if candidateAttention != currentAttention {
		return candidateAttention
	}
	if candidate.number != current.number {
		return candidate.number < current.number
	}
	return candidate.url < current.url
}

func aggregatePullRequestState(prs map[string]pullRequestObservation) string {
	best := prStateNeutral
	bestRank := 0
	for _, pr := range prs {
		state := pullRequestAggregateState(pr)
		rank := pullRequestStateRank(state)
		if rank > bestRank {
			best = state
			bestRank = rank
		}
	}
	return best
}

func pullRequestAggregateState(pr pullRequestObservation) string {
	state := strings.ToLower(strings.TrimSpace(pr.state))
	mergeable := strings.ToLower(strings.TrimSpace(pr.mergeableState))
	checks := pr.effectiveChecksState()
	review := strings.ToLower(strings.TrimSpace(pr.reviewState))
	if state == prStateMerged || state == prStateClosed {
		return pullRequestLifecycleState(state, mergeable)
	}
	if strings.TrimSpace(pr.mergeQueueState) != "" {
		return prStateQueued
	}
	if lifecycle := pullRequestLifecycleState(state, mergeable); lifecycle != "" {
		return lifecycle
	}
	if pullRequestHasFailure(pr, review, checks) {
		return prStateFailure
	}
	if pullRequestHasMergeConflict(pr) {
		return prStateFailure
	}
	if workflowAttentionRequired(pr) {
		return prStatePending
	}
	if pullRequestHasPendingChecks(pr, checks) {
		return prStatePending
	}
	if pullRequestAwaitsReview(pr, review, checks) {
		return prStateAwaiting
	}
	if review == prStatePending {
		return prStatePending
	}
	if mergeable == prStateBlocked || mergeable == prStateDirty {
		return prStateBlocked
	}
	// An explicit empty selected-check observation is authoritative for CI,
	// but it is not evidence that the PR is ready. Only a stronger readiness
	// signal may keep the compact aggregate green.
	if pr.checkDisplayAuthoritative && checks == "" {
		if pullRequestReadyWithEmptyDisplay(pr, review, mergeable) {
			return prStateReady
		}
		return prStateNeutral
	}
	if review == prStateApproved && (checks == "" || checks == prStateSuccess) {
		return prStateReady
	}
	if checks == prStateSuccess {
		return prStatePassing
	}
	if state == prStateOpen {
		return prStateReady
	}
	return prStateNeutral
}

func pullRequestLifecycleState(state, mergeable string) string {
	switch {
	case state == prStateMerged:
		return prStateMerged
	case state == prStateClosed:
		return prStateClosed
	case state == prStateDraft || mergeable == prStateDraft:
		return prStateDraft
	default:
		return ""
	}
}

func pullRequestHasFailure(pr pullRequestObservation, review, checks string) bool {
	return review == prStateChanges || checks == prStateFailure || pr.unresolvedReviewCount > 0
}

func pullRequestHasMergeConflict(pr pullRequestObservation) bool {
	if !strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) {
		return false
	}
	if pr.hasMergeConflicts != nil {
		return *pr.hasMergeConflicts
	}
	return strings.EqualFold(strings.TrimSpace(pr.mergeableState), prStateDirty)
}

func pullRequestReadyWithEmptyDisplay(pr pullRequestObservation, review, mergeable string) bool {
	if mergeable != "clean" || pr.pendingReviewCount > 0 {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(pr.checksState), prStateSuccess) {
		return false
	}
	if pr.requiredReviews > 0 && review != prStateApproved {
		return false
	}
	return review == prStateApproved || review == ""
}

func pullRequestHasPendingChecks(pr pullRequestObservation, checks string) bool {
	if checks == prStatePending {
		return true
	}
	if pr.checkDisplayAuthoritative {
		return false
	}
	return pr.checksTotal > 0 && pr.checksPassing < pr.checksTotal && checks != prStateSuccess
}

func pullRequestAwaitsReview(pr pullRequestObservation, review, checks string) bool {
	if !pullRequestChecksPassed(pr, checks) {
		return false
	}
	return pr.pendingReviewCount > 0 || (pr.requiredReviews > 0 && review == prStatePending)
}

func pullRequestChecksPassed(pr pullRequestObservation, checks string) bool {
	if checks == prStateSuccess {
		return true
	}
	if pr.checkDisplayAuthoritative {
		return false
	}
	return checks == "" && pr.checksTotal > 0 && pr.checksPassing >= pr.checksTotal
}

func pullRequestStateRank(state string) int {
	switch state {
	case prStateFailure:
		return 100
	case prStatePending:
		return 90
	case prStateAwaiting:
		return 80
	case prStateBlocked:
		return 70
	case prStateReady:
		return 60
	case prStateQueued:
		return 55
	case prStatePassing:
		return 50
	case prStateDraft:
		return 40
	case prStateMerged:
		return 20
	case prStateClosed:
		return 10
	default:
		return 0
	}
}
