package github

import "time"

func findLatestCommentTime(comments []PRComment) *time.Time {
	var latest *time.Time
	for _, c := range comments {
		t := c.UpdatedAt
		if latest == nil || t.After(*latest) {
			latest = &t
		}
	}
	return latest
}

// computeOverallCheckStatus reduces per-check runs to a single PR-level status.
// Mirrors GitHub's own UI: skipped/neutral conclusions are ignored; any failing
// terminal state (failure, timed_out, action_required) makes the PR failed;
// cancelled checks are ignored because GitHub may cancel superseded runs.
// Non-completed checks keep the PR pending.
func computeOverallCheckStatus(checks []CheckRun) string {
	if len(checks) == 0 {
		return ""
	}
	hasPending := false
	hasPassing := false
	for _, c := range checks {
		if c.Status != checkStatusCompleted {
			hasPending = true
			continue
		}
		switch c.Conclusion {
		case checkConclusionFail, checkConclusionTimedOut, checkConclusionActionRequired:
			return checkConclusionFail
		case checkConclusionCancelled, checkConclusionSkipped, checkConclusionNeutral:
			// Ignore superseded, skipped, and neutral checks.
		default:
			// Treat success and any future unknown terminal conclusion as passing.
			// Being permissive preserves the success signal if GitHub introduces
			// a new conclusion we haven't mapped yet.
			hasPassing = true
		}
	}
	if hasPending {
		return checkStatusPending
	}
	if hasPassing {
		return checkStatusSuccess
	}
	return ""
}

func computeOverallReviewState(reviews []PRReview) string {
	return reduceReviewSummary(reviewSamplesFromPRReviews(reviews))
}

func countPendingRequestedReviewers(pr *PR) int {
	if pr == nil || pr.RequestedReviewCount == nil {
		return 0
	}
	return *pr.RequestedReviewCount
}

func deriveReviewSyncState(pr *PR, reviews []PRReview) (string, int) {
	return deriveReviewSyncStateFromSamples(pr, reviewSamplesFromPRReviews(reviews))
}
