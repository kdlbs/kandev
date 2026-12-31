package statussummary

import (
	"strings"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// RebuildSession is the durable/session-backed portion of a task summary.
// Callers may add live activity values when an in-memory activity provider is
// available; the rest of the fields come from task_sessions and metadata.
type RebuildSession struct {
	ID                  string
	State               string
	IsPrimary           bool
	ForegroundActivity  string
	ActiveSubagentCount int
	ActiveError         *ActiveErrorSummary
	// Unread is the session's cursor and newest qualifying rank; nil when its
	// unread state was not read.
	Unread *SessionUnreadState
}

// RebuildGit is one authoritative Git snapshot. Repository is empty for the
// single-repository shape and is otherwise the stable repository key.
type RebuildGit struct {
	Repository string
	Summary    GitSummary
}

// PullRequestInput is the bounded GitHub state needed to rebuild a task row.
// It deliberately does not expose the full provider record to the summary
// package or to the WebSocket payload.
type PullRequestInput struct {
	Key                      string
	Owner                    string
	Repo                     string
	State                    string
	IsDraft                  *bool
	Number                   int
	URL                      string
	ReviewState              string
	ChecksState              string
	CheckDisplayState        string
	CheckDisplayHeadSHA      string
	CheckDisplayObserved     bool
	CheckDisplayActive       bool
	MergeableState           string
	HasMergeConflicts        *bool
	MergeQueueState          string
	UnresolvedReviewCount    int
	ReviewCount              int
	PendingReviewCount       int
	RequiredReviews          int
	RequiredReviewsUnmet     *bool
	ChecksTotal              int
	ChecksPassing            int
	AutoFixEnabled           bool
	AutoMergeEnabled         bool
	HeadSHA                  string
	WorkflowAttentionState   string
	WorkflowAttentionHeadSHA string
	WorkflowAttentionStale   bool
}

// RebuildInput contains the authoritative bounded facts available from
// durable stores and optional live providers. Every source is marked as
// observed by its corresponding boolean so an unavailable optional provider
// does not masquerade as an authoritative empty value.
type RebuildInput struct {
	Sessions []RebuildSession
	// SessionsObserved distinguishes a complete empty snapshot from an
	// unavailable or partial session source.
	SessionsObserved  bool
	TaskError         *ActiveErrorSummary
	TurnError         *TurnErrorSummary
	TurnErrorObserved bool
	PendingActions    map[string]string
	ActivityObserved  bool
	LastActivityAt    *time.Time
	Git               []RebuildGit
	GitObserved       bool
	PullRequests      []PullRequestInput
	PRObserved        bool
	// QueuedPromptCount is the authoritative pending prompt count for the task
	// (all sessions). Supplied by the caller; 0 means nothing is queued.
	QueuedPromptCount          int
	LaunchQueue                *LaunchQueueSummary
	QuotaWait                  *QuotaWaitSummary
	CompletionGate             *CompletionGateSummary
	CompletionGateObserved     bool
	WorkflowCompletion         *WorkflowCompletionSummary
	WorkflowCompletionObserved bool
	// UnreadObserved marks Sessions' Unread ranks as authoritative. When false
	// the rebuilt summary projects no unread aggregate.
	UnreadObserved bool
	// LatestMessages holds the newest previewable agent message per session.
	// Nil projects none.
	LatestMessages map[string]SessionLatestMessages
	Now            time.Time
}

// BuildFromAuthoritative derives the same summary semantics used by the live
// projector, but starts from a batch-loaded snapshot. It is used to repair
// rows created before the projector existed, without subscribing to or
// replaying any session stream.
func BuildFromAuthoritative(input RebuildInput) TaskStatusSummary {
	state := &projectionState{
		sessions:                   make(map[string]sessionObservation, len(input.Sessions)),
		sessionsObserved:           input.SessionsObserved,
		pending:                    make(map[string]string, len(input.PendingActions)),
		pendingRequests:            make(map[string]pendingRequestIdentity),
		errors:                     make(map[string]*ActiveErrorSummary),
		clearedErrorStamps:         make(map[string]string),
		git:                        make(map[string]GitSummary, len(input.Git)),
		prs:                        make(map[string]pullRequestObservation, len(input.PullRequests)),
		pendingObserved:            true,
		activityObserved:           input.ActivityObserved,
		errorsObserved:             true,
		gitObserved:                input.GitObserved,
		prObserved:                 input.PRObserved,
		launchQueueObserved:        true,
		launchQueue:                cloneLaunchQueue(input.LaunchQueue),
		quotaWait:                  cloneQuotaWait(input.QuotaWait),
		completionGateObserved:     input.CompletionGateObserved,
		completionGate:             cloneCompletionGate(input.CompletionGate),
		workflowCompletionObserved: input.WorkflowCompletionObserved,
		workflowCompletion:         cloneWorkflowCompletion(input.WorkflowCompletion),
		unreadObserved:             input.UnreadObserved,
		latestMessages:             input.LatestMessages,
		latestObserved:             true,
	}
	for _, inputSession := range input.Sessions {
		if strings.TrimSpace(inputSession.ID) == "" {
			continue
		}
		state.sessions[inputSession.ID] = sessionObservation{
			id:                  inputSession.ID,
			state:               inputSession.State,
			isPrimary:           inputSession.IsPrimary,
			foregroundActivity:  inputSession.ForegroundActivity,
			activeSubagentCount: maxInt(inputSession.ActiveSubagentCount, 0),
			unread:              unreadRanksFromState(inputSession.Unread),
		}
		if inputSession.ActiveError != nil {
			if activeError := normalizeRebuildError(inputSession.ActiveError, input.Now); activeError != nil {
				state.errors[inputSession.ID] = activeError
			}
		}
	}
	if taskError := normalizeRebuildError(input.TaskError, input.Now); taskError != nil {
		state.taskError = taskError
		state.taskErrorObserved = true
	}
	if input.TurnErrorObserved {
		state.turnError = cloneTurnError(input.TurnError)
		state.turnErrorObserved = true
	}
	for sessionID, action := range input.PendingActions {
		if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(action) == "" {
			continue
		}
		state.pending[sessionID] = action
	}
	recomputeTaskPending(state)
	for _, git := range input.Git {
		repository := strings.TrimSpace(git.Repository)
		if repository == "" {
			repository = RootRepositoryKey
		}
		state.git[repository] = git.Summary
	}
	applyPullRequestInputs(state, input.PullRequests)
	state.queuedCount = maxInt(input.QueuedPromptCount, 0)
	summary := deriveSummary(state)
	if input.LastActivityAt != nil {
		lastActivityAt := input.LastActivityAt.UTC()
		summary.LastActivityAt = &lastActivityAt
	}
	return summary
}

func normalizeRebuildError(input *ActiveErrorSummary, now time.Time) *ActiveErrorSummary {
	if input == nil {
		return nil
	}
	copy := *input
	if copy.OccurredAt.IsZero() {
		copy.OccurredAt = now.UTC()
	}
	copy.Preview = truncateString(copy.Preview, MaxActiveErrorPreviewBytes)
	copy.Scope = normalizeErrorScope(copy.Scope, copy.SessionID != "")
	copy.SessionID = truncateString(copy.SessionID, maxSessionIDBytes)
	copy.TaskRepositoryID = truncateString(copy.TaskRepositoryID, maxTaskRepositoryIDBytes)
	copy.ExecutionID = truncateString(copy.ExecutionID, maxSessionIDBytes)
	copy.AttemptID = truncateString(copy.AttemptID, maxSessionIDBytes)
	if copy.Phase != models.LaunchErrorPhaseBootstrap {
		copy.Phase = ""
	}
	copy.Category = truncateString(copy.Category, maxActiveErrorCategoryBytes)
	copy.RecoveryActions = normalizeRecoveryActionsForCategory(copy.Category, copy.RecoveryActions)
	copy.Causes = models.NormalizeAgentErrorCauses(copy.Causes)
	copy.Details = models.NormalizeAgentErrorDetails(copy.Details, copy.Causes)
	if copy.Stamp == "" {
		copy.Stamp = copy.OccurredAt.UTC().Format(time.RFC3339Nano) + ":" + copy.Preview
	}
	copy.Stamp = truncateString(copy.Stamp, maxActiveErrorStampBytes)
	return &copy
}

func normalizeErrorScope(scope string, sessionOwned bool) string {
	if scope == models.ErrorScopeSession || scope == models.ErrorScopeTask {
		return scope
	}
	if sessionOwned {
		return models.ErrorScopeSession
	}
	return models.ErrorScopeTask
}
