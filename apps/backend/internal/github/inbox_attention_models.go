package github

import (
	"context"
	"time"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	inboxReasonManualMerge      = "awaiting_manual_merge"
	inboxReasonReviewRequested  = "review_requested"
	inboxReasonChangesRequested = "changes_requested"
	inboxHealthReady            = "ready"
	inboxHealthAuthRequired     = "auth_required"
	inboxReasonChecksFailed     = QueueRemovalCauseChecksFailed
	inboxReviewRequired         = "REVIEW_REQUIRED"
	inboxMergeClean             = "clean"
	inboxMergeDirty             = "dirty"
	inboxQueueUnknown           = "unknown"

	inboxAttentionDefaultLimit  = 50
	inboxAttentionMaxLimit      = 200
	inboxAttentionScanLimit     = 1000
	inboxAttentionBootScanLimit = 200
)

// InboxTaskReader supplies current task eligibility independently of session history.
type InboxTaskReader interface {
	LoadPRInboxTaskState(context.Context, []string) (map[string]taskmodels.PRInboxTaskState, error)
}

type InboxAttentionReason struct {
	PreviousHeadSHA string     `json:"previous_head_sha,omitempty"`
	Kind            string     `json:"kind"`
	Stale           bool       `json:"stale"`
	ObservedAt      *time.Time `json:"observed_at,omitempty"`
}

type InboxAttentionPR struct {
	AssociationID string                 `json:"association_id"`
	GitHubHost    string                 `json:"github_host"`
	Owner         string                 `json:"owner"`
	Repo          string                 `json:"repo"`
	Number        int                    `json:"number"`
	URL           string                 `json:"url"`
	HeadSHA       string                 `json:"head_sha"`
	Reasons       []InboxAttentionReason `json:"reasons"`
}

type InboxAttentionTask struct {
	TaskID        string             `json:"task_id"`
	TaskTitle     string             `json:"task_title"`
	PRs           []InboxAttentionPR `json:"prs"`
	PRsIncomplete bool               `json:"prs_incomplete"`
}

// InboxAttentionHealth describes status collection, not clarification delivery.
type InboxAttentionHealth struct {
	State      string                    `json:"state"`
	Category   PRDiscoveryHealthCategory `json:"category,omitempty"`
	RetryAt    *time.Time                `json:"retry_at,omitempty"`
	ObservedAt *time.Time                `json:"observed_at,omitempty"`
}

type InboxAttentionPage struct {
	Tasks      []InboxAttentionTask `json:"tasks"`
	Count      int                  `json:"count"`
	HasMore    bool                 `json:"has_more"`
	NextCursor string               `json:"next_cursor,omitempty"`
	Complete   bool                 `json:"complete"`
	Health     InboxAttentionHealth `json:"health"`
}

type inboxAttentionCursor struct {
	WorkspaceID string `json:"w"`
	TaskID      string `json:"t"`
	Host        string `json:"h"`
	Owner       string `json:"o"`
	Repo        string `json:"r"`
	Number      int    `json:"n"`
	ID          string `json:"i"`
}
