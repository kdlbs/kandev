package orchestrator

import (
	"time"

	"github.com/kandev/kandev/internal/github"
)

// observeNoReviewRequests records an explicit zero for the observed PR head.
func observeNoReviewRequests(pr *github.TaskPR, headSHA string, at time.Time) {
	zero := 0
	pr.HeadSHA = headSHA
	pr.PendingReviewCount = 0
	pr.InboxEvidence = &github.InboxEvidence{
		IdentityObservedAt: at,
		Reviews: &github.InboxEvidenceGroup{
			HeadSHA: headSHA, ObservedAt: at, RequestedReviewCount: &zero,
		},
	}
}
