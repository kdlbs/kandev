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
			isDraft:                   cloneBoolPtr(input.IsDraft),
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
			reviewCount:               maxInt(input.ReviewCount, 0),
			pendingReviewCount:        maxInt(input.PendingReviewCount, 0),
			requiredReviews:           maxInt(input.RequiredReviews, 0),
			requiredReviewsUnmet:      cloneBoolPtr(input.RequiredReviewsUnmet),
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
	var activeNonDraft []*pullRequestObservation
	var activeDraft []*pullRequestObservation
	var terminal []*pullRequestObservation
	keys := make([]string, 0, len(state.prs))
	for key := range state.prs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		observation := state.prs[key]
		summary.Count++
		if strings.EqualFold(observation.state, prStateOpen) {
			summary.OpenCount++
			if pullRequestHasMergeConflict(observation) {
				summary.HasAnyMergeConflicts = true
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
		copy := observation
		if strings.EqualFold(observation.state, prStateOpen) {
			if pullRequestIsDraft(observation) {
				activeDraft = append(activeDraft, &copy)
			} else {
				activeNonDraft = append(activeNonDraft, &copy)
			}
		} else {
			terminal = append(terminal, &copy)
		}
	}
	candidates := activeNonDraft
	if len(candidates) == 0 {
		candidates = activeDraft
	}
	if len(candidates) == 0 {
		candidates = terminal
	}
	winner := selectPullRequestWinner(candidates)
	if winner == nil {
		return nil
	}
	summary.State = winner.state
	summary.Number = winner.number
	summary.URL = truncateString(winner.url, maxPullRequestURLBytes)
	summary.AggregateState = pullRequestAggregateState(*winner)
	if summary.Count > 1 {
		summary.AggregateState = pullRequestMultiAggregateState(*winner)
	}
	summary.HasMergeConflicts = pullRequestHasMergeConflict(*winner)
	if summary.HasMergeConflicts {
		summary.MergeConflictPRNumber = winner.number
		summary.MergeConflictRepository = pullRequestRepositoryIdentity(*winner)
	}
	if workflowApprovalRequired(*winner) {
		summary.WorkflowApprovalRequired = true
		summary.WorkflowApprovalStale = winner.workflowAttentionStale
		summary.WorkflowApprovalPRNumber = winner.number
		summary.WorkflowApprovalRepository = pullRequestRepositoryIdentity(*winner)
	}
	summary.CIState = pullRequestCIState(*winner)
	if summary.CIState != prCIStateNone {
		summary.CIPRNumber = winner.number
		summary.CIRepository = pullRequestRepositoryIdentity(*winner)
		summary.CIStale = winner.workflowAttentionStale
	}
	summary.CIHasActiveChecks = summary.CIState == prCIStateFailed && winner.hasMixedCI()
	summary.CornerHasProgress = pullRequestCornerHasProgress(*winner)
	summary.CornerHasFailure = summary.HasMergeConflicts && winner.hasMixedCI()
	return &summary
}

// pullRequestCornerHasProgress reports selected-check activity alongside a
// non-progress corner symbol. A running CI state draws its own ring.
func pullRequestCornerHasProgress(pr pullRequestObservation) bool {
	if pullRequestHasMergeConflict(pr) {
		return pr.hasCheckProgress()
	}
	if !pr.hasCheckProgress() {
		return false
	}
	switch pullRequestCIState(pr) {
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

func pullRequestIsDraft(pr pullRequestObservation) bool {
	if strings.EqualFold(strings.TrimSpace(pr.state), prStateDraft) {
		return true
	}
	if pr.isDraft != nil {
		return *pr.isDraft
	}
	return strings.EqualFold(strings.TrimSpace(pr.mergeableState), prStateDraft)
}

func selectPullRequestWinner(candidates []*pullRequestObservation) *pullRequestObservation {
	var winner *pullRequestObservation
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		if winner == nil || betterPullRequestWinner(*candidate, *winner) {
			winner = candidate
		}
	}
	return winner
}

func betterPullRequestWinner(candidate, current pullRequestObservation) bool {
	candidateRank := pullRequestAttentionRank(candidate)
	currentRank := pullRequestAttentionRank(current)
	if candidateRank != currentRank {
		return candidateRank > currentRank
	}
	if candidate.number != current.number {
		return candidate.number < current.number
	}
	return candidate.url < current.url
}

func pullRequestAttentionRank(pr pullRequestObservation) int {
	if !strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) {
		return pullRequestTerminalAttentionRank(pr)
	}

	if rank, ok := pullRequestConflictAttentionRank(pr); ok {
		return rank
	}
	ciState := pullRequestCIState(pr)
	if rank, ok := pullRequestCIAttentionRank(pr, ciState); ok {
		return rank
	}
	return pullRequestReadinessAttentionRank(pr)
}

func pullRequestTerminalAttentionRank(pr pullRequestObservation) int {
	state := strings.ToLower(strings.TrimSpace(pr.state))
	if state == prStateClosed {
		return 5
	}
	if state == prStateMerged {
		return 1
	}
	return 0
}

func pullRequestConflictAttentionRank(pr pullRequestObservation) (int, bool) {
	if !pullRequestHasMergeConflict(pr) {
		return 0, false
	}
	if pullRequestCIState(pr) == prCIStateFailed && pr.hasMixedCI() {
		return 100, true
	}
	if pr.hasCheckProgress() {
		return 95, true
	}
	return 90, true
}

func pullRequestCIAttentionRank(pr pullRequestObservation, ciState string) (int, bool) {
	if ciState == prCIStateFailed && pr.hasMixedCI() {
		return 85, true
	}
	if strings.EqualFold(strings.TrimSpace(pr.reviewState), prStateChanges) || ciState == prCIStateFailed {
		return 80, true
	}
	if ciState == prCIStateApprovalRequired {
		return 70, true
	}
	if ciState == prCIStateAttention {
		return 60, true
	}
	if pullRequestHasInProgressAttention(pr, ciState) {
		return 50, true
	}
	return 0, false
}

func pullRequestHasInProgressAttention(pr pullRequestObservation, ciState string) bool {
	if strings.EqualFold(strings.TrimSpace(pr.mergeableState), "behind") ||
		ciState == prCIStateInProgress ||
		pullRequestHasPendingChecks(pr, pr.effectiveChecksState()) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(pr.reviewState), prStatePending) &&
		!pullRequestMultiAwaitsReview(pr)
}

func pullRequestReadinessAttentionRank(pr pullRequestObservation) int {
	if pullRequestMultiAwaitsReview(pr) {
		return 40
	}
	if strings.EqualFold(strings.TrimSpace(pr.mergeableState), prStateBlocked) {
		return 30
	}
	if strings.TrimSpace(pr.mergeQueueState) != "" {
		return 25
	}
	if pullRequestMultiIsReadyToMerge(pr) {
		return 20
	}
	if pullRequestMultiChecksPassedWithoutReviewWait(pr) {
		return 15
	}
	return 10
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

func (pr pullRequestObservation) hasMixedCI() bool {
	return pr.checkDisplayAuthoritative && pr.checkDisplayState == prStateFailure && pr.checkDisplayActive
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
	if pr.pendingReviewCount > 0 || pullRequestRequiredReviewsUnmet(pr) {
		return true
	}
	if strings.EqualFold(pr.checksState, prStatePending) {
		return true
	}
	return pr.checksTotal > 0 && pr.checksPassing < pr.checksTotal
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

// pullRequestMultiAggregateState mirrors the hydrated PR glyph color mapping.
// The compact projection keeps its legacy single-PR aggregate state unchanged.
func pullRequestMultiAggregateState(pr pullRequestObservation) string {
	state := strings.ToLower(strings.TrimSpace(pr.state))
	mergeable := strings.ToLower(strings.TrimSpace(pr.mergeableState))
	checks := pr.effectiveChecksState()
	review := strings.ToLower(strings.TrimSpace(pr.reviewState))
	if state == prStateMerged || state == prStateClosed {
		return pullRequestLifecycleState(state, mergeable)
	}
	if state := pullRequestMultiQueueOrDraftState(pr); state != "" {
		return state
	}
	if pullRequestMultiHasFailure(pr, review, checks) {
		return prStateFailure
	}
	if pullRequestHasMergeConflict(pr) {
		return prStateFailure
	}
	if mergeable == "behind" {
		return prStatePending
	}
	if workflowAttentionRequired(pr) {
		return prStatePending
	}
	if pullRequestMultiIsReadyToMerge(pr) {
		return prStateReady
	}
	if pullRequestMultiAwaitsReview(pr) {
		return prStateAwaiting
	}
	if pullRequestMultiWaitingOnBranchProtection(pr) {
		return prStateBlocked
	}
	if pullRequestMultiChecksPassedWithoutReviewWait(pr) {
		return prStatePassing
	}
	if pullRequestHasPendingChecks(pr, checks) || review == prStatePending {
		return prStatePending
	}
	return prStateNeutral
}

func pullRequestMultiQueueOrDraftState(pr pullRequestObservation) string {
	if strings.TrimSpace(pr.mergeQueueState) != "" {
		return prStateQueued
	}
	if pullRequestIsDraft(pr) {
		return prStateDraft
	}
	return ""
}

func pullRequestMultiHasFailure(pr pullRequestObservation, review, checks string) bool {
	return strings.EqualFold(strings.TrimSpace(review), prStateChanges) || checks == prStateFailure
}

func pullRequestMultiWaitingOnBranchProtection(pr pullRequestObservation) bool {
	if !strings.EqualFold(strings.TrimSpace(pr.mergeableState), prStateBlocked) ||
		pullRequestMultiIsReadyToMerge(pr) ||
		!pullRequestChecksPassed(pr, pr.effectiveChecksState()) {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(pr.reviewState), prStateChanges) {
		return false
	}
	return !pullRequestMultiAwaitsReview(pr)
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
	return pr.pendingReviewCount > 0 ||
		(pr.requiredReviews > 0 && review == prStatePending)
}

func pullRequestMultiAwaitsReview(pr pullRequestObservation) bool {
	if !strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) ||
		!pullRequestChecksPassed(pr, pr.effectiveChecksState()) {
		return false
	}
	review := strings.ToLower(strings.TrimSpace(pr.reviewState))
	return pr.pendingReviewCount > 0 || pullRequestMultiRequiredReviewsUnmet(pr) ||
		(review != prStateApproved && review == prStatePending)
}

func pullRequestMultiRequiredReviewsUnmet(pr pullRequestObservation) bool {
	if pr.requiredReviewsUnmet != nil {
		return *pr.requiredReviewsUnmet
	}
	return pullRequestRequiredReviewsUnmet(pr)
}

func pullRequestRequiredReviewsUnmet(pr pullRequestObservation) bool {
	return pr.requiredReviews > 0 && pr.reviewCount < pr.requiredReviews
}

func pullRequestMultiIsReadyToMerge(pr pullRequestObservation) bool {
	if !strings.EqualFold(strings.TrimSpace(pr.state), prStateOpen) ||
		workflowAttentionRequired(pr) ||
		!strings.EqualFold(strings.TrimSpace(pr.checksState), prStateSuccess) ||
		!strings.EqualFold(strings.TrimSpace(pr.mergeableState), "clean") ||
		pr.pendingReviewCount > 0 {
		return false
	}
	review := strings.ToLower(strings.TrimSpace(pr.reviewState))
	if pr.requiredReviews > 0 && (review != prStateApproved || pullRequestMultiRequiredReviewsUnmet(pr)) {
		return false
	}
	return review == prStateApproved || review == ""
}

func pullRequestMultiChecksPassedWithoutReviewWait(pr pullRequestObservation) bool {
	review := strings.ToLower(strings.TrimSpace(pr.reviewState))
	if !pullRequestChecksPassed(pr, pr.effectiveChecksState()) || pr.pendingReviewCount > 0 {
		return false
	}
	if pr.requiredReviews > 0 && (review != prStateApproved || pullRequestMultiRequiredReviewsUnmet(pr)) {
		return false
	}
	return review == prStateApproved || review == ""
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
