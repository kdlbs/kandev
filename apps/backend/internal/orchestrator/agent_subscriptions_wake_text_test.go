package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/gitlab"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAgentSubscriptionCheckWakePersistsObservedHeadForDelayedDelivery(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	first := taskPRWithSettlement("abcdef1234567890", "complete-set", base, base,
		github.CheckSettlement{Finished: 1, Passed: 1})
	fixture.service.SetGitHubService(&mockGitHubService{taskPRs: []*github.TaskPR{first}})
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind: models.AgentSubscriptionTargetChangeRequest,
		TargetKey:  "change_request:github:github.com:acme/app#482", TargetTaskID: "t1",
		TargetURL: first.PRURL, TargetLabel: "acme/app#482", Events: []string{agentSubscriptionEventChecksFinished},
	})
	require.NoError(t, err)

	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, first))
	second := taskPRWithSettlement("abcdef1234567890", "complete-set", base, base,
		github.CheckSettlement{Finished: 1, Passed: 1})
	second.CheckSummary.Settlement.ObservedAt = base.Add(time.Minute)
	require.NoError(t, fixture.service.evaluateGitHubChangeRequestSubscription(ctx, subscription, second))

	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	pending := stored.Occurrences[agentSubscriptionEventChecksFinished].Pending
	require.NotNil(t, pending)
	require.Equal(t, "abcdef123456", pending.HeadSHA)
	require.NotNil(t, pending.CheckWake)
	require.Equal(t, 1, pending.CheckWake.Passed)
}

func TestAgentSubscriptionWakeTextUsesCurrentTargetSubject(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "target-task", "target-session", "step1")
	targetSession, err := repo.GetTaskSession(ctx, "target-session")
	require.NoError(t, err)
	targetSession.Name = "Current worker"
	require.NoError(t, repo.RenameTaskSession(ctx, targetSession.ID, targetSession.Name))
	targetTask, err := repo.GetTask(ctx, "target-task")
	require.NoError(t, err)
	targetTask.Title = "Current task"
	require.NoError(t, repo.UpdateTask(ctx, targetTask))
	service := &Service{repo: repo}

	tests := []struct {
		name             string
		targetKind       models.AgentSubscriptionTargetKind
		subscriberTaskID string
		targetTaskID     string
		targetSessionID  string
		targetLabel      string
		detail           string
		want             string
	}{
		{
			name: "session in subscriber task omits task title", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "target-task", targetTaskID: "target-task", targetSessionID: "target-session",
			targetLabel: `Session "Stale label"`, detail: "question",
			want: `**Current worker** is waiting for an answer.`,
		},
		{
			name: "session in another task includes current title", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "subscriber-task", targetTaskID: "target-task", targetSessionID: "target-session",
			targetLabel: `Session "Stale label"`, detail: "question",
			want: `**Current worker** in "Current task" is waiting for an answer.`,
		},
		{
			name: "deleted target falls back to stored label", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "subscriber-task", targetTaskID: "gone-task", targetSessionID: "gone-session",
			targetLabel: fmt.Sprintf("Session %q in task %q", "Archived worker", "Archived task"), detail: "question",
			want: `**Archived worker** in "Archived task" is waiting for an answer.`,
		},
		{
			name: "deleted session in subscriber task omits task suffix", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "gone-task", targetTaskID: "gone-task", targetSessionID: "gone-session",
			targetLabel: fmt.Sprintf("Session %q in task %q", "Archived worker", "Archived task"), detail: "question",
			want: `**Archived worker** is waiting for an answer.`,
		},
		{
			name: "deleted session parses quoted names", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "subscriber-task", targetTaskID: "gone-task", targetSessionID: "gone-session",
			targetLabel: fmt.Sprintf("Session %q in task %q", `Worker "quoted" \ ops`, "Archived release"), detail: "question",
			want: `**Worker "quoted" \\ ops** in "Archived release" is waiting for an answer.`,
		},
		{
			name: "shortened session ID fallback is generic", targetKind: models.AgentSubscriptionTargetSession,
			subscriberTaskID: "subscriber-task", targetTaskID: "gone-task",
			targetSessionID: strings.Repeat("s", 30),
			targetLabel:     fmt.Sprintf("Session %q in task %q", strings.Repeat("s", 23)+"…", "Archived task"), detail: "question",
			want: `**Agent session** in "Archived task" is waiting for an answer.`,
		},
		{
			name: "task uses current title", targetKind: models.AgentSubscriptionTargetTask,
			subscriberTaskID: "subscriber-task", targetTaskID: "target-task",
			targetLabel: `Task "Stale title"`, detail: "All 2 sessions settled.",
			want: `Task **Current task**: all 2 sessions finished.`,
		},
		{
			name: "deleted task parses production label", targetKind: models.AgentSubscriptionTargetTask,
			subscriberTaskID: "subscriber-task", targetTaskID: strings.Repeat("t", 30),
			targetLabel: fmt.Sprintf("Task %q", strings.Repeat("t", 23)+"…"), detail: "All 2 sessions settled.",
			want: `Task **Task**: all 2 sessions finished.`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			subscription := &models.AgentSubscription{
				ID: "sub-1", TargetKind: test.targetKind, SubscriberTaskID: test.subscriberTaskID,
				TargetTaskID: test.targetTaskID, TargetSessionID: test.targetSessionID,
				TargetLabel: test.targetLabel,
			}
			pending := &models.AgentSubscriptionPendingOccurrence{
				OccurrenceID: "sub-1:occurrence", Detail: test.detail,
			}

			wake := service.agentSubscriptionWakeText(ctx, subscription, agentSubscriptionEventNeedsInput, pending)
			if test.targetKind == models.AgentSubscriptionTargetTask {
				wake = service.agentSubscriptionWakeText(ctx, subscription, agentSubscriptionEventSettled, pending)
			}
			require.Contains(t, wake, test.want)
		})
	}
}

func TestAgentSubscriptionWakeTextUsesApprovedEventCopy(t *testing.T) {
	service := &Service{}
	tests := []struct {
		name         string
		targetKind   models.AgentSubscriptionTargetKind
		targetLabel  string
		event        string
		lastKey      string
		detail       string
		checkWake    *models.AgentSubscriptionCheckWake
		feedbackWake *models.AgentSubscriptionFeedbackWake
		wantLine     string
	}{
		{
			name: "session settled", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventSettled,
			wantLine: `**API worker** finished its turn.`,
		},
		{
			name: "question", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventNeedsInput,
			wantLine: `**API worker** is waiting for an answer.`,
		},
		{
			name: "permission", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventNeedsInput,
			detail:   "permission for terminal.exec",
			wantLine: `**API worker** needs permission for terminal.exec.`,
		},
		{
			name: "failure classification", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventFailed,
			detail: "process exited", wantLine: `**API worker** failed: process exited.`,
		},
		{
			name: "completed", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventEnded,
			lastKey: "completed", wantLine: `**API worker** completed.`,
		},
		{
			name: "cancelled", targetKind: models.AgentSubscriptionTargetSession,
			targetLabel: `Session "API worker"`, event: agentSubscriptionEventEnded,
			lastKey: "cancelled", wantLine: `**API worker** was cancelled.`,
		},
		{
			name: "archived", targetKind: models.AgentSubscriptionTargetTask,
			targetLabel: `Task "Build"`, event: agentSubscriptionEventEnded,
			lastKey: "archived", wantLine: `Task **Build** was archived.`,
		},
		{
			name: "deleted", targetKind: models.AgentSubscriptionTargetTask,
			targetLabel: `Task "Build"`, event: agentSubscriptionEventEnded,
			lastKey: "deleted", wantLine: `Task **Build** was deleted.`,
		},
		{
			name: "unknown end reason", targetKind: models.AgentSubscriptionTargetTask,
			targetLabel: `Task "Build"`, event: agentSubscriptionEventEnded,
			lastKey: "unknown_end_reason", wantLine: `Task **Build** ended.`,
		},
		{
			name: "merged", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: string(models.AgentSubscriptionEndMerged),
			wantLine: `**PR #482** was merged.`,
		},
		{
			name: "closed", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: string(models.AgentSubscriptionEndClosed),
			wantLine: `**PR #482** was closed without merging.`,
		},
		{
			name: "feedback increases", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventNewFeedback,
			feedbackWake: &models.AgentSubscriptionFeedbackWake{
				NewApprovals: 1, NewComments: 3, UnresolvedThreads: 2,
				ReviewState: ciAutomationChangesRequested, ReviewStateChanged: true,
			},
			wantLine: `**PR #482**: changes requested, 1 new approval, 3 new comments, 2 unresolved threads.`,
		},
		{
			name: "approved state only", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventNewFeedback,
			feedbackWake: &models.AgentSubscriptionFeedbackWake{ReviewState: "approved", ReviewStateChanged: true},
			wantLine:     `**PR #482**: approved.`,
		},
		{
			name: "other state only", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventNewFeedback,
			feedbackWake: &models.AgentSubscriptionFeedbackWake{ReviewState: "pending", ReviewStateChanged: true},
			wantLine:     `**PR #482**: review status changed.`,
		},
		{
			name: "one unresolved thread", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventNewFeedback,
			feedbackWake: &models.AgentSubscriptionFeedbackWake{UnresolvedThreads: 1},
			wantLine:     `**PR #482**: 1 unresolved thread.`,
		},
		{
			name: "checks failed", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventChecksFinished,
			checkWake: &models.AgentSubscriptionCheckWake{Passed: 2, Failed: 1, Skipped: 1, FailedNames: []string{"lint"}},
			wantLine:  `**PR #482**: CI failed, 2 passed, 1 failed (lint), 1 skipped.`,
		},
		{
			name: "all checks skipped", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventChecksFinished,
			checkWake: &models.AgentSubscriptionCheckWake{Skipped: 4},
			wantLine:  `**PR #482**: CI finished, all 4 checks skipped.`,
		},
		{
			name: "one check skipped", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventChecksFinished,
			checkWake: &models.AgentSubscriptionCheckWake{Skipped: 1},
			wantLine:  `**PR #482**: CI finished, 1 check skipped.`,
		},
		{
			name: "check name escapes only formatting syntax", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventChecksFinished,
			checkWake: &models.AgentSubscriptionCheckWake{Failed: 1, FailedNames: []string{"npm_test (node 24) + e2e #2"}},
			wantLine:  `**PR #482**: CI failed, 1 failed (npm\_test (node 24) + e2e #2).`,
		},
		{
			name: "stalled without reported checks", targetKind: models.AgentSubscriptionTargetChangeRequest,
			targetLabel: "acme/app#482", event: agentSubscriptionEventChecksStalled,
			checkWake: &models.AgentSubscriptionCheckWake{Minutes: 10},
			wantLine:  `**PR #482**: no CI checks appeared for 10 min.`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			subscription := &models.AgentSubscription{
				ID: "subscription-1", TargetKind: test.targetKind, TargetLabel: test.targetLabel,
				Occurrences: map[string]models.AgentSubscriptionOccurrence{
					test.event: {LastKey: test.lastKey},
				},
			}
			pending := &models.AgentSubscriptionPendingOccurrence{
				OccurrenceID: "subscription-1:old-occurrence", Detail: test.detail, Terminal: true,
				CheckWake: test.checkWake, FeedbackWake: test.feedbackWake,
			}
			wake := service.agentSubscriptionWakeText(context.Background(), subscription, test.event, pending)
			_, visible, ok := strings.Cut(wake, "</kandev-system>\n")
			require.True(t, ok)
			require.Equal(t, test.wantLine, visible)
		})
	}
}

func TestAgentSubscriptionWakeTextBoundsLongTaskTitleBeforeEventText(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "long-title-task", "long-title-session", "step1")
	task, err := repo.GetTask(ctx, "long-title-task")
	require.NoError(t, err)
	task.Title = strings.Repeat("title", 60)
	require.NoError(t, repo.UpdateTask(ctx, task))
	subscription := &models.AgentSubscription{
		ID: "subscription-1", TargetKind: models.AgentSubscriptionTargetTask,
		SubscriberTaskID: "subscriber-task", TargetTaskID: "long-title-task",
	}
	wake := (&Service{repo: repo}).agentSubscriptionWakeText(ctx, subscription, agentSubscriptionEventSettled,
		&models.AgentSubscriptionPendingOccurrence{OccurrenceID: "subscription-1:settled:turn-1", Detail: "All 2 sessions settled."})
	_, visible, ok := strings.Cut(wake, "</kandev-system>\n")
	require.True(t, ok)
	require.LessOrEqual(t, runeCount(wake), agentSubscriptionWakeMaxCharacters)
	expectedTitle := strings.Repeat("title", 11) + "ti..."
	require.Equal(t, "Task **"+expectedTitle+"**: all 2 sessions finished.", visible)
	require.Equal(t, 2, strings.Count(visible, "**"), "the task title remains a balanced bold subject")
}

func TestAgentSubscriptionWakeTextUnknownPluginUsesDefaultKindAndEvent(t *testing.T) {
	subscription := &models.AgentSubscription{
		ID: "subscription-1", TargetKind: models.AgentSubscriptionTargetPlugin,
		TargetLabel: "Acme Deploy: Deployment", TargetKey: "plugin:acme-deploy/deploy",
	}
	pending := &models.AgentSubscriptionPendingOccurrence{
		OccurrenceID: "subscription-1:deploy_succeeded:run-1", Detail: "deployment finished.",
	}
	wake := (&Service{}).agentSubscriptionWakeText(context.Background(), subscription, "deploy_succeeded", pending)

	require.Contains(t, wake, "Target: Acme Deploy: Deployment")
	require.Contains(t, wake, "Acme Deploy: Deployment deployment finished.")
}

func TestAgentSubscriptionCheckWakeShortensDescriptionsNamesThenCounts(t *testing.T) {
	subject := `**MR !42**`
	summary := &models.AgentSubscriptionCheckWake{
		Minutes: 10, Unfinished: 8,
		UnfinishedRuns: []models.AgentSubscriptionWakeCheckRun{
			{Name: "Build one", Description: strings.Repeat("description ", 5)},
			{Name: "Build two", Description: strings.Repeat("description ", 5)},
			{Name: "Build three", Description: strings.Repeat("description ", 5)},
		},
	}

	withoutDescriptions := `**MR !42**: CI stuck for 10 min, waiting on Build one, Build two, Build three, +5 more.`
	line := agentSubscriptionFitCheckWakeLine(subject, agentSubscriptionEventChecksStalled, summary, runeCount(withoutDescriptions))
	require.Equal(t, withoutDescriptions, line)

	withoutThirdName := `**MR !42**: CI stuck for 10 min, waiting on Build one, Build two, +6 more.`
	line = agentSubscriptionFitCheckWakeLine(subject, agentSubscriptionEventChecksStalled, summary, runeCount(withoutThirdName))
	require.Equal(t, withoutThirdName, line)

	withoutCounts := `**MR !42**: CI stuck.`
	line = agentSubscriptionFitCheckWakeLine(subject, agentSubscriptionEventChecksStalled, summary, runeCount(withoutCounts))
	require.Equal(t, withoutCounts, line)
}

func TestAgentSubscriptionWakeTextPreservesSystemBlockWithinLimit(t *testing.T) {
	fixture := newLifecycleDeliveryFixture(t, false)
	ctx := context.Background()
	base := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	path := strings.Repeat("nested-group/", 20) + "billing-service"
	digest := strings.Repeat("set-digest", 8)
	failedNames := []string{
		strings.Repeat("lint-stage-", 8), strings.Repeat("test-stage-", 8),
		strings.Repeat("build-stage-", 8), strings.Repeat("typecheck-", 8), strings.Repeat("package-", 8),
	}
	initial := &gitlab.TaskMR{
		ID: "association-42", TaskID: "t1", Host: "https://gitlab.example.com", ProjectPath: path, MRIID: 42,
		MRURL: "https://gitlab.example.com/" + path + "/-/merge_requests/42", State: "open", HeadSHA: "abcdef1234567890",
		UpdatedAt: base, CheckSettlement: &github.CheckSettlement{
			HeadSHA: "abcdef1234567890", SetDigest: digest, Finished: 6, Failed: 6,
			FailedNames: failedNames, UnchangedSince: base, ObservedAt: base,
		},
	}
	fixture.service.SetGitLabMRAutomationService(&mockGitLabMRAutomationService{taskMRs: []*gitlab.TaskMR{initial}})
	targetKey := "change_request:gitlab:gitlab.example.com/" + strings.ToLower(path) + "#42"
	require.Equal(t, targetKey, agentSubscriptionGitLabTargetKey(initial))
	baseline, err := fixture.service.agentSubscriptionGitLabAdmissionBaseline(ctx, &models.AgentSubscription{
		TargetTaskID: "t1", TargetKey: targetKey,
	}, agentSubscriptionEventChecksFinished)
	require.NoError(t, err)
	require.Equal(t, base, baseline.SourceUpdatedAt)
	subscription, _, err := fixture.service.AdmitAgentSubscription(ctx, &models.AgentSubscription{
		WorkspaceID: "ws1", SubscriberTaskID: "t1", SubscriberSessionID: "s1",
		TargetKind:   models.AgentSubscriptionTargetChangeRequest,
		TargetKey:    targetKey,
		TargetTaskID: "t1", TargetLabel: path + "!42", Events: []string{agentSubscriptionEventChecksFinished},
	})
	require.NoError(t, err)
	require.NotEmpty(t, subscription.Occurrences[agentSubscriptionEventChecksFinished].SourceUpdatedAt,
		"admission stores the source version for the long path")
	second := *initial
	second.UpdatedAt = base.Add(time.Minute)
	second.CheckSettlement = &github.CheckSettlement{
		HeadSHA: initial.HeadSHA, SetDigest: digest, Finished: 6, Failed: 6,
		FailedNames: failedNames, UnchangedSince: base, ObservedAt: base.Add(time.Minute),
	}
	require.NoError(t, fixture.service.evaluateGitLabChangeRequestSubscription(ctx, subscription, &second))
	stored, err := fixture.repo.GetAgentSubscription(ctx, subscription.ID)
	require.NoError(t, err)
	pending := stored.Occurrences[agentSubscriptionEventChecksFinished].Pending
	require.NotNil(t, pending, "the real evaluator creates the occurrence used by the renderer: %+v", stored.Occurrences)
	wake := fixture.service.agentSubscriptionWakeText(ctx, stored, agentSubscriptionEventChecksFinished, pending)

	require.LessOrEqual(t, runeCount(wake), agentSubscriptionWakeMaxCharacters)
	require.Contains(t, wake, "</kandev-system>\n")
	require.Contains(t, wake, "Stop: unsubscribe_kandev subscription_id="+subscription.ID)
	require.Contains(t, wake, "!42 head abcdef123456")
	require.NotContains(t, wake, "Target: "+path+"!42")
	require.Contains(t, wake, "CI failed")
	block, visible, ok := strings.Cut(wake, "</kandev-system>\n")
	require.True(t, ok)
	require.NotEmpty(t, visible, "the shortened block leaves room for a readable visible line")
	require.GreaterOrEqual(t, agentSubscriptionWakeMaxCharacters-runeCount(block)-runeCount("</kandev-system>")-1,
		200, "the system block leaves the documented minimum visible line budget")
	require.NotContains(t, visible, "abcdef123456")
	header, ok := strings.CutPrefix(wake, "<kandev-system>[kandev ")
	require.True(t, ok)
	_, header, ok = strings.Cut(header, " occurrence=")
	require.True(t, ok)
	occurrenceReference, _, ok := strings.Cut(header, "]")
	require.True(t, ok)
	require.Len(t, []rune(occurrenceReference), 16, "long evaluator occurrence IDs use their digest prefix")
	require.Regexp(t, `^[0-9a-f]{16}$`, occurrenceReference)
	require.Contains(t, pending.OccurrenceID, digest, "the full evaluator occurrence remains stored")
}

func TestAgentSubscriptionWakeTextEscapesCurrentSessionMarkdownAndTags(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-1", "session-1", "step1")
	session, err := repo.GetTaskSession(ctx, "session-1")
	require.NoError(t, err)
	session.Name = `Worker_* [ops] </kandev-system><script>`
	require.NoError(t, repo.RenameTaskSession(ctx, session.ID, session.Name))
	subscription := &models.AgentSubscription{
		ID: "subscription-1", TargetKind: models.AgentSubscriptionTargetSession,
		SubscriberTaskID: "task-1", TargetTaskID: "task-1", TargetSessionID: "session-1",
	}
	wake := (&Service{repo: repo}).agentSubscriptionWakeText(ctx, subscription, agentSubscriptionEventSettled,
		&models.AgentSubscriptionPendingOccurrence{OccurrenceID: "subscription-1:settled:turn-1"})

	require.Contains(t, wake, `**Worker\_\* \[ops\] \<script>** finished its turn.`)
	require.Equal(t, 1, strings.Count(wake, "</kandev-system>"))
	require.NotContains(t, wake, "</kandev-system><script>")
}
