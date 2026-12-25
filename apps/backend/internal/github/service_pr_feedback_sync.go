package github

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// persistPRFeedbackState reconciles the workspace's github_task_prs rows for a
// PR from the live data a feedback fetch just retrieved.
//
// The feedback read is the same server-side GitHub fetch the status sync makes
// — GetPR + ListPRReviews + ListCheckRuns, plus comments — so the authoritative
// PR state is already in hand here. It used to be shipped to the browser and
// re-derived there (useSyncLivePRState in pr-detail-panel.tsx), which patched
// only the Zustand copy: opening a PR's detail panel turned that one tab purple
// while the kanban card, the boot payload and every other surface kept reading
// state=open from the stale row, and a reload snapped it back. Writing through
// SyncTaskPR here makes the backend the single writer and lets the resulting
// github.task_pr.updated event converge every surface at once.
//
// Best-effort by contract: this hangs off a read endpoint, so every failure is
// logged at Debug and swallowed. A dead store must never turn a working PR
// panel into an error.
//
// Scoping: rows are looked up inside workspaceID only, matching the credential
// scope the caller already passed ensureRepositoryInWorkspaceScope with. The
// legacy workspace-less GetPRFeedback entry point passes "" and is skipped
// rather than being allowed to write across workspaces.
func (s *Service) persistPRFeedbackState(ctx context.Context, workspaceID string, feedback *PRFeedback) {
	// A connection change during the provider read makes the observation stale.
	if err := requireGitHubOperationCurrent(ctx); err != nil {
		s.logger.Debug("skip stale PR feedback persist",
			zap.String("workspace_id", workspaceID), zap.Error(err))
		return
	}
	rows := s.feedbackTaskPRs(ctx, workspaceID, feedback)
	if len(rows) == 0 {
		return
	}
	pr := feedback.PR
	// Persist the unmodified ambiguous observation. SyncTaskPR resolves it
	// against each task row's own same-head evidence, so one row's verified
	// reason never becomes another row's display claim.
	status := newPRStatusWithCheckState(
		pr, feedback.Reviews, feedback.Checks, feedback.WorkflowAttention, feedback.ChecksState,
		feedback.checkFailureRecords,
	)
	status.feedbackOnly = true
	// Several tasks in a workspace can link the same PR; each owns its own row.
	// SyncTaskPR re-narrows by (task, owner, repo, number) internally.
	seen := make(map[string]struct{}, len(rows))
	for _, tp := range rows {
		if tp == nil || tp.TaskID == "" {
			continue
		}
		effectiveTaskID := tp.TaskID
		if !IsObservationTaskPR(tp) {
			effectiveTaskID = s.reconcileTaskPROwnership(ctx, "", tp.TaskID, tp.RepositoryID, pr.Number)
		}
		if _, dup := seen[effectiveTaskID]; dup {
			continue
		}
		seen[effectiveTaskID] = struct{}{}
		if syncErr := s.syncTaskPRFromWorkspace(ctx, workspaceID, effectiveTaskID, status); syncErr != nil {
			s.logger.Debug("task PR sync from PR feedback failed",
				zap.String("task_id", effectiveTaskID), zap.Int("pr_number", pr.Number), zap.Error(syncErr))
		}
	}
}

// resolvePRFeedbackAttention returns the feedback to cache and display, with
// ambiguous workflow reasons resolved from stored evidence. It does not write.
func (s *Service) resolvePRFeedbackAttention(
	ctx context.Context, workspaceID string, feedback *PRFeedback,
) *PRFeedback {
	rows := s.feedbackTaskPRs(ctx, workspaceID, feedback)
	if len(rows) == 0 {
		return feedback
	}
	return resolveFeedbackWorkflowAttention(feedback, rows)
}

// feedbackTaskPRs lists the workspace's task PR rows for the feedback's PR.
// Lookup failures are logged and yield no rows.
func (s *Service) feedbackTaskPRs(ctx context.Context, workspaceID string, feedback *PRFeedback) []*TaskPR {
	if s == nil || s.store == nil || workspaceID == "" ||
		feedback == nil || feedback.PR == nil || feedback.PR.Number == 0 {
		return nil
	}
	pr := feedback.PR
	rows, err := s.store.ListTaskPRsByPRNumberForHost(ctx, workspaceID, historicalGitHubURLHost(pr.HTMLURL), pr.RepoOwner, pr.RepoName, pr.Number)
	if err != nil {
		s.logger.Debug("list task PRs for feedback persist failed",
			zap.String("workspace_id", workspaceID), zap.String("owner", pr.RepoOwner),
			zap.String("repo", pr.RepoName), zap.Int("pr_number", pr.Number), zap.Error(err))
		return nil
	}
	return rows
}

// resolveFeedbackWorkflowAttention reconciles ambiguous run reasons with the
// same-head evidence already stored on the workspace's task PR rows. It returns
// the original feedback unless every scoped row that has evidence for a run
// agrees on its verified reason; the upgraded value is a copy so the shared
// fetch result and cached entry stay immutable.
func resolveFeedbackWorkflowAttention(feedback *PRFeedback, rows []*TaskPR) *PRFeedback {
	attention := feedbackWorkflowAttentionForHead(feedback)
	if attention == nil || len(attention.ambiguousRunIDs) == 0 {
		return feedback
	}
	evidence := storedWorkflowAttentionRuns(rows, attention.HeadSHA)
	if storedWorkflowAttentionHasClear(rows, attention.HeadSHA) {
		return feedback
	}
	resolved := cloneWorkflowAttention(attention)
	changed := false
	for index, run := range resolved.Runs {
		if run.RunID <= 0 || !workflowAttentionRunAmbiguous(resolved, run.RunID) {
			continue
		}
		reason, ok := agreedStoredWorkflowAttentionReason(evidence[run.RunID], run)
		if !ok || reason == run.Reason {
			continue
		}
		resolved.Runs[index].Reason = reason
		changed = true
	}
	if !changed {
		return feedback
	}
	resolved.State = workflowAttentionStateFromRuns(resolved.Runs)
	upgraded := *feedback
	upgraded.WorkflowAttention = resolved
	return &upgraded
}

func feedbackWorkflowAttentionForHead(feedback *PRFeedback) *WorkflowAttention {
	if feedback == nil || feedback.PR == nil {
		return nil
	}
	attention := feedback.WorkflowAttention
	if attention == nil || attention.HeadSHA == "" || attention.HeadSHA != feedback.PR.HeadSHA {
		return nil
	}
	return attention
}

// storedWorkflowAttentionRuns groups verified attention reasons by run ID.
// Evidence from another head, another PR, or a task row without a stored
// observation is ignored.
func storedWorkflowAttentionRuns(rows []*TaskPR, headSHA string) map[int64][]WorkflowAttentionRun {
	evidence := make(map[int64][]WorkflowAttentionRun)
	if headSHA == "" {
		return evidence
	}
	for _, row := range rows {
		if row == nil || row.HeadSHA != headSHA {
			continue
		}
		attention := row.WorkflowAttention
		if attention == nil || attention.HeadSHA != headSHA {
			continue
		}
		for _, run := range attention.Runs {
			if run.RunID <= 0 || !workflowAttentionReasonVerified(run.Reason) {
				continue
			}
			evidence[run.RunID] = append(evidence[run.RunID], run)
		}
	}
	return evidence
}

func workflowAttentionReasonVerified(reason string) bool {
	return reason == workflowAttentionApprovalRequiredReason || reason == workflowAttentionActionRequiredReason
}

// storedWorkflowAttentionHasClear reports an authoritative same-head clear on
// any scoped row. A clear disagrees with promoting another row's positive
// reason into the shared feedback display.
func storedWorkflowAttentionHasClear(rows []*TaskPR, headSHA string) bool {
	if headSHA == "" {
		return false
	}
	for _, row := range rows {
		if row == nil || row.HeadSHA != headSHA {
			continue
		}
		attention := row.WorkflowAttention
		if attention != nil && attention.HeadSHA == headSHA &&
			attention.State == WorkflowAttentionNone && len(attention.Runs) == 0 {
			return true
		}
	}
	return false
}

func agreedStoredWorkflowAttentionReason(
	previous []WorkflowAttentionRun, incoming WorkflowAttentionRun,
) (string, bool) {
	reason := ""
	for _, run := range previous {
		if !workflowAttentionRunAttemptMatches(run, incoming) {
			continue
		}
		if reason == "" {
			reason = run.Reason
			continue
		}
		if reason != run.Reason {
			return "", false
		}
	}
	return reason, reason != ""
}

func taskPRStatusSyncTimestamp(tp *TaskPR, status *PRStatus, headSHA, baseBranch string) *time.Time {
	if status.feedbackOnly {
		if tp.HeadSHA != headSHA || tp.BaseBranch != baseBranch {
			return nil
		}
		return tp.LastSyncedAt
	}
	now := time.Now().UTC()
	return &now
}
