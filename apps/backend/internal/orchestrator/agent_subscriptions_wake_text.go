package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/sysprompt"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	agentSubscriptionWakeMaxCharacters   = 600
	agentSubscriptionReviewStateApproved = "approved"
)

func (s *Service) renderAgentSubscriptionWakeText(
	ctx context.Context,
	subscription *models.AgentSubscription,
	event string,
	pending *models.AgentSubscriptionPendingOccurrence,
) string {
	if subscription == nil || pending == nil {
		return ""
	}

	subject := s.agentSubscriptionWakeSubject(ctx, subscription)
	terminal := pending.Terminal || event == agentSubscriptionEventEnded ||
		event == string(models.AgentSubscriptionEndMerged) || event == string(models.AgentSubscriptionEndClosed)
	stop := "Stop: unsubscribe_kandev subscription_id=" + subscription.ID
	if terminal {
		stop = "Subscription ended."
	}
	block := []string{fmt.Sprintf("[kandev subscription=%s event=%s occurrence=%s]",
		subscription.ID, event, agentSubscriptionOccurrenceReference(subscription.ID, event, pending.OccurrenceID)), "Target: "}
	if event == agentSubscriptionEventChecksStalled {
		block = append(block, "Something may be blocking CI, such as a missing label or approval. Investigate.")
	}
	block = append(block, "Read current target state; notifications may coalesce.", stop)
	wrappedWithoutTarget := sysprompt.Wrap(strings.Join(block, "\n"))
	targetBudget := runeCount("Target: ") + max(0,
		agentSubscriptionWakeMaxCharacters-runeCount(wrappedWithoutTarget)-1-200,
	)
	block[1] = agentSubscriptionWakeTarget(subscription, pending.HeadSHA, targetBudget)
	wrapped := sysprompt.Wrap(strings.Join(block, "\n"))
	available := agentSubscriptionWakeMaxCharacters - runeCount(wrapped) - 1
	line := agentSubscriptionWakeVisibleLine(subscription, pending, event, subject, available)
	return wrapped + "\n" + line
}

func (s *Service) agentSubscriptionWakeSubject(
	ctx context.Context,
	subscription *models.AgentSubscription,
) string {
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		if s != nil && s.repo != nil {
			session, err := s.repo.GetTaskSession(ctx, subscription.TargetSessionID)
			if err == nil && session != nil {
				return s.agentSubscriptionCurrentSessionSubject(ctx, subscription, session)
			}
		}
		return agentSubscriptionStoredSessionSubject(subscription)
	case models.AgentSubscriptionTargetTask:
		if s != nil && s.repo != nil {
			task, err := s.repo.GetTask(ctx, subscription.TargetTaskID)
			if err == nil && task != nil {
				return "Task **" + safeAgentSubscriptionSubjectName(task.Title) + "**"
			}
		}
		return agentSubscriptionStoredTaskSubject(subscription)
	case models.AgentSubscriptionTargetChangeRequest:
		return agentSubscriptionChangeRequestSubject(subscription)
	default:
		return safeAgentSubscriptionMarkdown(subscription.TargetLabel)
	}
}

func (s *Service) agentSubscriptionCurrentSessionSubject(
	ctx context.Context,
	subscription *models.AgentSubscription,
	session *models.TaskSession,
) string {
	name := strings.TrimSpace(session.Name)
	if name == "" {
		name = "Agent session"
	}
	subject := "**" + safeAgentSubscriptionSubjectName(name) + "**"
	taskID := session.TaskID
	if taskID == "" {
		taskID = subscription.TargetTaskID
	}
	if taskID == "" || taskID == subscription.SubscriberTaskID || s == nil || s.repo == nil {
		return subject
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || strings.TrimSpace(task.Title) == "" {
		return subject
	}
	return subject + " in \"" + safeAgentSubscriptionSubjectName(task.Title) + "\""
}

func agentSubscriptionStoredSessionSubject(subscription *models.AgentSubscription) string {
	name, remainder, ok := agentSubscriptionQuotedLabel(subscription.TargetLabel, "Session ")
	if !ok || agentSubscriptionIsIDName(name, subscription.TargetSessionID) {
		name = "Agent session"
	}
	subject := "**" + safeAgentSubscriptionSubjectName(name) + "**"
	if subscription.TargetTaskID == subscription.SubscriberTaskID {
		return subject
	}
	taskName, trailing, ok := agentSubscriptionQuotedLabel(remainder, "in task ")
	if !ok || trailing != "" {
		return subject
	}
	if agentSubscriptionIsIDName(taskName, subscription.TargetTaskID) {
		taskName = "Task"
	}
	return subject + " in \"" + safeAgentSubscriptionSubjectName(taskName) + "\""
}

func agentSubscriptionStoredTaskSubject(subscription *models.AgentSubscription) string {
	title, trailing, ok := agentSubscriptionQuotedLabel(subscription.TargetLabel, "Task ")
	if !ok || trailing != "" || agentSubscriptionIsIDName(title, subscription.TargetTaskID) {
		title = "Task"
	}
	return "Task **" + safeAgentSubscriptionSubjectName(title) + "**"
}

func agentSubscriptionIsIDName(name, id string) bool {
	if id == "" {
		return false
	}
	return name == id || name == agentSubscriptionBoundedTargetID(id)
}

func agentSubscriptionBoundedTargetID(id string) string {
	runes := []rune(id)
	if len(runes) <= 24 {
		return id
	}
	return string(runes[:23]) + "…"
}

func safeAgentSubscriptionSubjectName(value string) string {
	clean := sanitizeAgentSubscriptionText(sysprompt.StripTags(value))
	return safeAgentSubscriptionMarkdown(truncateAgentSubscriptionText(clean, 60))
}

func agentSubscriptionQuotedLabel(label, prefix string) (string, string, bool) {
	label = strings.TrimSpace(sanitizeAgentSubscriptionText(sysprompt.StripTags(label)))
	if !strings.HasPrefix(label, prefix) {
		return "", "", false
	}
	quoted := strings.TrimSpace(strings.TrimPrefix(label, prefix))
	if !strings.HasPrefix(quoted, `"`) {
		return "", "", false
	}
	escaped := false
	for index := 1; index < len(quoted); index++ {
		if escaped {
			escaped = false
			continue
		}
		if quoted[index] == '\\' {
			escaped = true
			continue
		}
		if quoted[index] != '"' {
			continue
		}
		value, err := strconv.Unquote(quoted[:index+1])
		if err != nil {
			return "", "", false
		}
		return value, strings.TrimSpace(quoted[index+1:]), true
	}
	return "", "", false
}

func agentSubscriptionChangeRequestSubject(subscription *models.AgentSubscription) string {
	gitLab := strings.Contains(subscription.TargetKey, ":gitlab:")
	separator, prefix := "#", "PR #"
	if gitLab {
		separator, prefix = "!", "MR !"
	}
	label := subscription.TargetLabel
	index := strings.LastIndex(label, separator)
	if index < 0 && gitLab {
		index = strings.LastIndex(subscription.TargetKey, "#")
		label = subscription.TargetKey
	}
	if index < 0 || index+1 >= len(label) {
		return safeAgentSubscriptionMarkdown(label)
	}
	return "**" + prefix + safeAgentSubscriptionMarkdown(label[index+1:]) + "**"
}

func agentSubscriptionOccurrenceReference(subscriptionID, event, occurrenceID string) string {
	prefix := subscriptionID + ":" + event + ":"
	if suffix, ok := strings.CutPrefix(occurrenceID, prefix); ok {
		occurrenceID = suffix
	}
	if runeCount(occurrenceID) > 32 {
		digest := sha256.Sum256([]byte(occurrenceID))
		return hex.EncodeToString(digest[:])[:16]
	}
	return occurrenceID
}

func agentSubscriptionWakeTarget(subscription *models.AgentSubscription, headSHA string, maxLineCharacters int) string {
	var target string
	switch subscription.TargetKind {
	case models.AgentSubscriptionTargetSession:
		target = "session:" + subscription.TargetSessionID
	case models.AgentSubscriptionTargetTask:
		target = "task:" + subscription.TargetTaskID
	case models.AgentSubscriptionTargetChangeRequest:
		target = subscription.TargetLabel
		if headSHA != "" {
			target += " head " + headSHA
		}
	default:
		target = subscription.TargetLabel
	}
	target = safeAgentSubscriptionSystemValue(target)
	line := "Target: " + target
	if runeCount(line) <= maxLineCharacters {
		return line
	}
	if subscription.TargetKind == models.AgentSubscriptionTargetChangeRequest {
		separator := "#"
		if strings.Contains(subscription.TargetKey, ":gitlab:") {
			separator = "!"
		}
		if index := strings.LastIndex(target, separator); index >= 0 {
			path := target[:index]
			suffix := target[index:]
			pathBudget := maxLineCharacters - runeCount("Target: ") - runeCount(suffix)
			shortPath := agentSubscriptionMiddleTruncate(path, pathBudget)
			return "Target: " + shortPath + suffix
		}
	}
	return truncateAgentSubscriptionText(line, maxLineCharacters)
}

func agentSubscriptionMiddleTruncate(value string, maxCharacters int) string {
	if maxCharacters <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxCharacters {
		return value
	}
	if maxCharacters == 1 {
		return "…"
	}
	remaining := maxCharacters - 1
	left := (remaining + 1) / 2
	right := remaining - left
	return string(runes[:left]) + "…" + string(runes[len(runes)-right:])
}

func agentSubscriptionWakeVisibleLine(
	subscription *models.AgentSubscription,
	pending *models.AgentSubscriptionPendingOccurrence,
	event string,
	subject string,
	budget int,
) string {
	if budget <= 0 {
		return ""
	}
	if pending.CheckWake != nil {
		return agentSubscriptionFitCheckWakeLine(subject, event, pending.CheckWake, budget)
	}
	body := agentSubscriptionWakeEventBody(subscription, pending, event)
	line := subject + body
	line = sysprompt.StripTags(line)
	return truncateAgentSubscriptionText(line, budget)
}

func agentSubscriptionWakeEventBody(
	subscription *models.AgentSubscription,
	pending *models.AgentSubscriptionPendingOccurrence,
	event string,
) string {
	detail := pending.Detail
	switch event {
	case agentSubscriptionEventSettled:
		return agentSubscriptionSettledWakeBody(subscription.TargetKind, detail)
	case agentSubscriptionEventNeedsInput:
		if tool, ok := strings.CutPrefix(sanitizeAgentSubscriptionText(detail), "permission for "); ok && tool != "" {
			return " needs permission for " + safeAgentSubscriptionMarkdown(tool) + "."
		}
		return " is waiting for an answer."
	case agentSubscriptionEventFailed:
		failure := strings.TrimSuffix(sanitizeAgentSubscriptionText(detail), ".")
		if failure == "" {
			failure = agentSubscriptionDefaultFailure
		}
		return " failed: " + safeAgentSubscriptionMarkdown(failure) + "."
	case agentSubscriptionEventChecksFinished, agentSubscriptionEventChecksStalled:
		return agentSubscriptionCheckWakeFallbackBody(event)
	case agentSubscriptionEventNewFeedback:
		return ": " + agentSubscriptionFormatFeedbackWake(pending.FeedbackWake)
	case agentSubscriptionEventEnded:
		occurrenceKey := pending.OccurrenceID
		if occurrence, ok := subscription.Occurrences[event]; ok && occurrence.LastKey != "" {
			occurrenceKey = occurrence.LastKey
		}
		return agentSubscriptionEndedBody(subscription.EndReason, occurrenceKey)
	case string(models.AgentSubscriptionEndMerged), string(models.AgentSubscriptionEndClosed):
		return agentSubscriptionChangeRequestTerminalBody(event)
	default:
		return " " + safeAgentSubscriptionMarkdown(detail)
	}
}

func agentSubscriptionCheckWakeFallbackBody(event string) string {
	if event == agentSubscriptionEventChecksFinished {
		return " CI finished."
	}
	return " CI stuck."
}

func agentSubscriptionChangeRequestTerminalBody(event string) string {
	if event == string(models.AgentSubscriptionEndMerged) {
		return " was merged."
	}
	return " was closed without merging."
}

func agentSubscriptionSettledWakeBody(targetKind models.AgentSubscriptionTargetKind, detail string) string {
	if targetKind == models.AgentSubscriptionTargetTask {
		return agentSubscriptionTaskSettledBody(detail)
	}
	return " finished its turn."
}

func agentSubscriptionTaskSettledBody(detail string) string {
	fields := strings.Fields(strings.TrimSuffix(sanitizeAgentSubscriptionText(detail), "."))
	if len(fields) == 4 && fields[0] == "All" && fields[2] == "sessions" {
		return ": all " + fields[1] + " sessions finished."
	}
	if len(fields) == 4 && fields[1] == "settled," && fields[3] == agentSubscriptionEventEnded {
		return ": " + fields[0] + " finished, " + strings.TrimSuffix(fields[2], ",") + " ended."
	}
	return " finished its turn."
}

func agentSubscriptionEndedBody(reason models.AgentSubscriptionEndReason, occurrenceID string) string {
	key := occurrenceID
	if index := strings.LastIndex(key, ":"); index >= 0 {
		key = key[index+1:]
	}
	switch strings.ToLower(key) {
	case agentEventCompleted:
		return " completed."
	case stopReasonCancelled, "canceled":
		return " was cancelled."
	case agentSubscriptionTerminalArchived:
		return " was archived."
	case "deleted":
		return " was deleted."
	}
	if reason == models.AgentSubscriptionEndMerged {
		return " was merged."
	}
	if reason == models.AgentSubscriptionEndClosed {
		return " was closed without merging."
	}
	return " ended."
}

func agentSubscriptionFormatFeedbackWake(wake *models.AgentSubscriptionFeedbackWake) string {
	if wake == nil {
		return "review status changed."
	}
	parts := make([]string, 0, 4)
	if wake.ReviewState == ciAutomationChangesRequested && (wake.ReviewStateChanged || wake.NewApprovals > 0) {
		parts = append(parts, "changes requested")
	} else if wake.ReviewStateChanged && wake.NewApprovals == 0 {
		switch wake.ReviewState {
		case agentSubscriptionReviewStateApproved:
			parts = append(parts, "approved")
		default:
			parts = append(parts, "review status changed")
		}
	}
	if wake.NewApprovals > 0 {
		parts = append(parts, fmt.Sprintf("%d new %s", wake.NewApprovals,
			agentSubscriptionWakeNoun(wake.NewApprovals, "approval")))
	}
	if wake.NewComments > 0 {
		parts = append(parts, fmt.Sprintf("%d new %s", wake.NewComments,
			agentSubscriptionWakeNoun(wake.NewComments, "comment")))
	}
	if wake.UnresolvedThreads > 0 {
		parts = append(parts, fmt.Sprintf("%d unresolved %s", wake.UnresolvedThreads,
			agentSubscriptionWakeNoun(wake.UnresolvedThreads, "thread")))
	}
	if len(parts) == 0 {
		return "review status changed."
	}
	return strings.Join(parts, ", ") + "."
}

func agentSubscriptionWakeNoun(count int, singular string) string {
	if count == 1 {
		return singular
	}
	return singular + "s"
}

func agentSubscriptionCheckWakeSummary(
	snapshot *agentSubscriptionCheckSnapshot,
	event string,
	quiet time.Duration,
) *models.AgentSubscriptionCheckWake {
	if snapshot == nil {
		return nil
	}
	summary := &models.AgentSubscriptionCheckWake{}
	switch event {
	case agentSubscriptionEventChecksFinished:
		summary.Passed = snapshot.Passed
		summary.Failed = snapshot.Failed
		summary.Skipped = snapshot.Skipped
		summary.FailedNames = append([]string(nil), snapshot.FailedNames...)
	case agentSubscriptionEventChecksStalled:
		summary.Minutes = int(quiet / time.Minute)
		summary.Unfinished = snapshot.Unfinished
		for i, check := range snapshot.UnfinishedRuns {
			if i >= 3 {
				break
			}
			summary.UnfinishedRuns = append(summary.UnfinishedRuns, models.AgentSubscriptionWakeCheckRun{
				Name: check.Name, Description: check.Description,
			})
		}
	default:
		return nil
	}
	return summary
}

func agentSubscriptionFitCheckWakeLine(
	subject, event string,
	summary *models.AgentSubscriptionCheckWake,
	budget int,
) string {
	maxNames := 5
	if event == agentSubscriptionEventChecksStalled {
		maxNames = 3
	}
	showDescriptions := true
	showCounts := true
	for {
		line := subject + ": " + agentSubscriptionFormatCheckWake(event, summary, showDescriptions, maxNames, showCounts)
		line = sysprompt.StripTags(line)
		if runeCount(line) <= budget {
			return line
		}
		if showDescriptions && event == agentSubscriptionEventChecksStalled {
			showDescriptions = false
			continue
		}
		if maxNames > 0 {
			maxNames--
			continue
		}
		if showCounts {
			showCounts = false
			continue
		}
		return truncateAgentSubscriptionText(line, budget)
	}
}

func agentSubscriptionFormatCheckWake(
	event string,
	summary *models.AgentSubscriptionCheckWake,
	showDescriptions bool,
	maxNames int,
	showCounts bool,
) string {
	if event == agentSubscriptionEventChecksStalled {
		return agentSubscriptionFormatStalledWake(summary, showDescriptions, maxNames, showCounts)
	}
	return agentSubscriptionFormatFinishedWake(summary, maxNames, showCounts)
}

func agentSubscriptionFormatFinishedWake(
	summary *models.AgentSubscriptionCheckWake,
	maxNames int,
	showCounts bool,
) string {
	if summary.Failed > 0 {
		return agentSubscriptionFormatFailedWake(summary, maxNames, showCounts)
	}
	if summary.Passed == 0 && summary.Skipped > 0 {
		if summary.Skipped == 1 {
			return "CI finished, 1 check skipped."
		}
		if showCounts {
			return fmt.Sprintf("CI finished, all %d checks skipped.", summary.Skipped)
		}
		return "CI finished, all checks skipped."
	}
	parts := []string{"CI passed"}
	if showCounts && summary.Passed > 0 {
		parts = append(parts, fmt.Sprintf("%d passed", summary.Passed))
	}
	if showCounts && summary.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", summary.Skipped))
	}
	return strings.Join(parts, ", ") + "."
}

func agentSubscriptionFormatFailedWake(
	summary *models.AgentSubscriptionCheckWake,
	maxNames int,
	showCounts bool,
) string {
	parts := []string{"CI failed"}
	if showCounts && summary.Passed > 0 {
		parts = append(parts, fmt.Sprintf("%d passed", summary.Passed))
	}
	failed := agentEventFailed
	if showCounts {
		failed = fmt.Sprintf("%d failed", summary.Failed)
	}
	if names := agentSubscriptionVisibleCheckNames(summary.FailedNames, summary.Failed, maxNames, showCounts); names != "" {
		failed += " (" + names + ")"
	}
	parts = append(parts, failed)
	if showCounts && summary.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", summary.Skipped))
	}
	return strings.Join(parts, ", ") + "."
}

func agentSubscriptionFormatStalledWake(
	summary *models.AgentSubscriptionCheckWake,
	showDescriptions bool,
	maxNames int,
	showCounts bool,
) string {
	if summary.Unfinished == 0 {
		if showCounts {
			return fmt.Sprintf("no CI checks appeared for %d min.", summary.Minutes)
		}
		return "no CI checks appeared."
	}
	parts := []string{"CI stuck"}
	if showCounts && summary.Minutes > 0 {
		parts[0] += fmt.Sprintf(" for %d min", summary.Minutes)
	}
	names := make([]string, 0, min(len(summary.UnfinishedRuns), maxNames)+1)
	for i, check := range summary.UnfinishedRuns {
		if i >= maxNames {
			break
		}
		name := safeAgentSubscriptionMarkdown(check.Name)
		if showDescriptions && strings.TrimSpace(check.Description) != "" {
			name += ` ("` + safeAgentSubscriptionMarkdown(check.Description) + `")`
		}
		names = append(names, name)
	}
	if showCounts {
		more := max(0, summary.Unfinished-len(summary.UnfinishedRuns))
		if maxNames < len(summary.UnfinishedRuns) {
			more += len(summary.UnfinishedRuns) - maxNames
		}
		if more > 0 {
			names = append(names, fmt.Sprintf("+%d more", more))
		}
	}
	if len(names) == 0 {
		return parts[0] + "."
	}
	return parts[0] + ", waiting on " + strings.Join(names, ", ") + "."
}

func agentSubscriptionVisibleCheckNames(names []string, total, maxNames int, showCounts bool) string {
	visible := make([]string, 0, min(len(names), maxNames)+1)
	for i, name := range names {
		if i >= maxNames {
			break
		}
		visible = append(visible, safeAgentSubscriptionMarkdown(name))
	}
	if showCounts {
		more := max(0, total-len(names))
		if maxNames < len(names) {
			more += len(names) - maxNames
		}
		if more > 0 {
			visible = append(visible, fmt.Sprintf("+%d more", more))
		}
	}
	return strings.Join(visible, ", ")
}

func safeAgentSubscriptionMarkdown(value string) string {
	value = sanitizeAgentSubscriptionText(sysprompt.StripTags(value))
	return strings.NewReplacer(
		"\\", "\\\\", "`", "\\`", "*", "\\*", "_", "\\_", "~", "\\~",
		"[", "\\[", "]", "\\]", "<", "\\<",
	).Replace(value)
}

func safeAgentSubscriptionSystemValue(value string) string {
	value = sanitizeAgentSubscriptionText(sysprompt.StripTags(value))
	value = strings.ReplaceAll(value, "<", "\\<")
	return strings.ReplaceAll(value, ">", "\\>")
}

func runeCount(value string) int {
	return len([]rune(value))
}
