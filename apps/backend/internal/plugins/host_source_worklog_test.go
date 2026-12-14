package plugins

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/pluginsdk"
)

func TestSourceIssueWorklogReceipts(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7", URL: "https://tracker.example/issues/ACME-7",
		Title: "Coordinate release", StatusID: "open", StatusName: "Open",
		Operations:  []string{"comment", "transition", "worklog"},
		Transitions: []pluginsdk.SourceIssueTransition{{TargetID: "done", TargetName: "Done"}},
		Revision:    "revision-7", ResourceVersion: "source-v1",
	}
	var mu sync.Mutex
	var received []SourceIssueWritebackInput
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		mu.Lock()
		defer mu.Unlock()
		received = append(received, fixture.controller.lastInput)
		return "worklog-9", nil
	}
	manager, ok := pluginsdk.HostSourceIssueWorklog(fixture.host)
	if !ok {
		t.Fatal("plugin Host does not expose source issue worklogs")
	}

	command := fixture.worklogCommand()
	result, receipt, err := manager.Log(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandApplied || receipt == nil ||
		receipt.Operation != "worklog" || receipt.ProviderReceiptID != "worklog-9" || len(received) != 1 {
		t.Fatalf("worklog = result:%+v receipt:%+v received:%+v err:%v", result, receipt, received, err)
	}
	if received[0].SessionID != "session-1" || received[0].DurationSeconds != 900 ||
		received[0].StartedAt != "2026-11-30T09:00:00Z" || received[0].Comment != "pairing" {
		t.Fatalf("provider input = %+v", received[0])
	}

	replayed, replayReceipt, err := manager.Log(ctx, command)
	if err != nil || replayed == nil || replayed.Status != pluginsdk.CommandAlreadyApplied || replayReceipt == nil ||
		replayReceipt.OperationID != receipt.OperationID || len(received) != 1 {
		t.Fatalf("worklog replay = result:%+v receipt:%+v received:%d err:%v", replayed, replayReceipt, len(received), err)
	}

	changed := command
	changed.RequestID = "worklog-request-changed"
	changed.Comment = "different"
	conflicted, _, err := manager.Log(ctx, changed)
	if err != nil || conflicted == nil || conflicted.Status != pluginsdk.CommandConflict || len(received) != 1 {
		t.Fatalf("changed worklog = result:%+v received:%d err:%v", conflicted, len(received), err)
	}

	foreignSession := command
	foreignSession.RequestID = "worklog-request-foreign"
	foreignSession.IdempotencyKey = "worklog-key-foreign"
	foreignSession.SessionID = "session-other"
	denied, _, err := manager.Log(ctx, foreignSession)
	if err != nil || denied == nil || denied.Status != pluginsdk.CommandDenied || len(received) != 1 {
		t.Fatalf("foreign session = result:%+v received:%d err:%v", denied, len(received), err)
	}

	invalidDuration := command
	invalidDuration.RequestID = "worklog-request-duration"
	invalidDuration.IdempotencyKey = "worklog-key-duration"
	invalidDuration.DurationSeconds = 0
	invalid, _, err := manager.Log(ctx, invalidDuration)
	if err != nil || invalid == nil || invalid.Status != pluginsdk.CommandInvalid {
		t.Fatalf("invalid duration = result:%+v err:%v", invalid, err)
	}

	fixture.controller.capabilities.Operations = []string{"comment"}
	unsupportedCommand := command
	unsupportedCommand.RequestID = "worklog-request-unsupported"
	unsupportedCommand.IdempotencyKey = "worklog-key-unsupported"
	unsupported, _, err := manager.Log(ctx, unsupportedCommand)
	if err != nil || unsupported == nil || unsupported.Status != pluginsdk.CommandUnsupported || len(received) != 1 {
		t.Fatalf("unsupported worklog = result:%+v received:%d err:%v", unsupported, len(received), err)
	}

	fixture.controller.capabilities.Operations = []string{"comment", "transition", "worklog"}
	uncertain := command
	uncertain.RequestID = "worklog-request-uncertain"
	uncertain.IdempotencyKey = "worklog-key-uncertain"
	uncertain.StartedAt = "2026-11-30T09:30:00Z"
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		mu.Lock()
		received = append(received, fixture.controller.lastInput)
		mu.Unlock()
		return "", &SourceIssueError{Kind: SourceIssueErrorUncertain}
	}
	uncertainResult, uncertainReceipt, err := manager.Log(ctx, uncertain)
	if err != nil || uncertainResult == nil || uncertainResult.Status != pluginsdk.CommandUncertain ||
		uncertainReceipt == nil || uncertainReceipt.State != "uncertain" || len(received) != 2 {
		t.Fatalf("uncertain worklog = result:%+v receipt:%+v received:%d err:%v",
			uncertainResult, uncertainReceipt, len(received), err)
	}
	uncertainReplay, _, err := manager.Log(ctx, uncertain)
	if err != nil || uncertainReplay == nil || uncertainReplay.Status != pluginsdk.CommandUncertain || len(received) != 2 {
		t.Fatalf("uncertain worklog replay = result:%+v received:%d err:%v", uncertainReplay, len(received), err)
	}

	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		mu.Lock()
		received = append(received, fixture.controller.lastInput)
		mu.Unlock()
		return "worklog-9", nil
	}
	firstFractional := command
	firstFractional.RequestID = "worklog-fractional-1"
	firstFractional.IdempotencyKey = "worklog-key-fractional"
	firstFractional.StartedAt = "2026-11-30T09:00:00.100Z"
	firstFractional.Comment = "fractional"
	fractionalResult, _, err := manager.Log(ctx, firstFractional)
	if err != nil || fractionalResult == nil || fractionalResult.Status != pluginsdk.CommandApplied || len(received) != 3 {
		t.Fatalf("fractional worklog = result:%+v received:%d err:%v", fractionalResult, len(received), err)
	}
	secondFractional := firstFractional
	secondFractional.RequestID = "worklog-fractional-2"
	secondFractional.StartedAt = "2026-11-30T09:00:00.900Z"
	conflicted, _, err = manager.Log(ctx, secondFractional)
	if err != nil || conflicted == nil || conflicted.Status != pluginsdk.CommandConflict || len(received) != 3 {
		t.Fatalf("distinct fractional time = result:%+v received:%d err:%v", conflicted, len(received), err)
	}
}

func TestSourceIssueWorklogDeniedBeforeSessionLookup(t *testing.T) {
	ctx := context.Background()
	command := func(sessionID string) pluginsdk.SourceIssueWorklogCommand {
		return pluginsdk.SourceIssueWorklogCommand{
			RequestID: "worklog-denied-" + sessionID, WorkspaceID: "source-workspace", TaskID: "task-source-1",
			SessionID: sessionID, IdempotencyKey: "worklog-denied-key-" + sessionID,
			ExpectedTaskResourceVersion: sourceIssueTestTaskVersion, ExpectedSourceResourceVersion: "source-v1",
			DurationSeconds: 900, StartedAt: "2026-11-30T09:00:00Z", ApprovalRevision: 1,
		}
	}

	unapproved := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	deniedManager, _ := pluginsdk.HostSourceIssueWorklog(unapproved.host)
	validSession := command("session-1")
	validSession.ManifestDigest = unapproved.manifestDigest()
	missingSession := command("session-missing")
	missingSession.ManifestDigest = unapproved.manifestDigest()
	first, _, firstErr := deniedManager.Log(ctx, validSession)
	second, _, secondErr := deniedManager.Log(ctx, missingSession)
	if firstErr != nil || secondErr != nil || first == nil || second == nil || first.Status != pluginsdk.CommandDenied ||
		second.Status != pluginsdk.CommandDenied || first.Reason != second.Reason {
		t.Fatalf("unapproved worklog denials = first:%+v second:%+v err:%v/%v", first, second, firstErr, secondErr)
	}

	approved := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	approved.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: approved.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
		Provider: "acme", SourceID: "ACME-7", Operations: []string{"worklog"}, ResourceVersion: "source-v1",
	}
	approvedManager, _ := pluginsdk.HostSourceIssueWorklog(approved.host)
	invalid := command("session-missing")
	invalid.ManifestDigest = approved.manifestDigest()
	invalidResult, _, err := approvedManager.Log(ctx, invalid)
	if err != nil || invalidResult == nil || invalidResult.Status != pluginsdk.CommandDenied ||
		invalidResult.Reason != "session_not_on_task" || approved.controller.sends != 0 {
		t.Fatalf("approved invalid session = result:%+v sends:%d err:%v", invalidResult, approved.controller.sends, err)
	}
}

func TestSourceIssueWorklogTransientLookupDoesNotBecomeDenial(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
		Provider: "acme", SourceID: "ACME-7", Operations: []string{"worklog"}, ResourceVersion: "source-v1",
	}
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		fixture.controller.sends++
		return "worklog-9", nil
	}
	healthy := fixture.host.taskData
	fixture.host.taskData = nil
	manager, _ := pluginsdk.HostSourceIssueWorklog(fixture.host)
	command := pluginsdk.SourceIssueWorklogCommand{
		RequestID: "worklog-transient-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1", SessionID: "session-1",
		IdempotencyKey: "worklog-transient-key", ExpectedTaskResourceVersion: fixture.taskVersion(),
		ExpectedSourceResourceVersion: "source-v1", DurationSeconds: 60,
		StartedAt: "2026-11-30T09:00:00Z", ApprovalRevision: 1, ManifestDigest: fixture.manifestDigest(),
	}
	result, _, err := manager.Log(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandUnavailable ||
		result.Reason != "session_lookup_unavailable" || fixture.controller.sends != 0 {
		t.Fatalf("missing task data = result:%+v sends:%d err:%v", result, fixture.controller.sends, err)
	}
	fixture.host.taskData = sourceIssueTaskData{err: errors.New("session store unavailable")}
	result, _, err = manager.Log(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandUnavailable ||
		result.Reason != "session_lookup_unavailable" || fixture.controller.sends != 0 {
		t.Fatalf("transient lookup = result:%+v sends:%d err:%v", result, fixture.controller.sends, err)
	}
	fixture.host.taskData = healthy
	result, _, err = manager.Log(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandApplied || fixture.controller.sends != 1 {
		t.Fatalf("retry after transient lookup = result:%+v sends:%d err:%v", result, fixture.controller.sends, err)
	}
}

func TestSourceIssueWorklogDuplicateWaitsBeforeSessionValidation(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
		Provider: "acme", SourceID: "ACME-7", Operations: []string{"worklog"}, ResourceVersion: "source-v1",
	}
	started := make(chan struct{})
	release := make(chan struct{})
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		close(started)
		<-release
		fixture.controller.sends++
		return "worklog-9", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWorklog(fixture.host)
	command := pluginsdk.SourceIssueWorklogCommand{
		RequestID: "worklog-duplicate-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1", SessionID: "session-1",
		IdempotencyKey: "worklog-duplicate-key", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
		ExpectedSourceResourceVersion: "source-v1", DurationSeconds: 60,
		StartedAt: "2026-11-30T09:00:00Z", ApprovalRevision: 1, ManifestDigest: fixture.manifestDigest(),
	}
	winnerDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Log(ctx, command)
		winnerDone <- result
	}()
	<-started
	duplicate := command
	duplicate.RequestID = "worklog-duplicate-2"
	waiting := make(chan struct{})
	fixture.service.sourceWritebackWaitHook = func() { close(waiting) }
	duplicateDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Log(ctx, duplicate)
		duplicateDone <- result
	}()
	<-waiting
	// A session lookup failure now cannot complete the shared command as denied;
	// the duplicate is already waiting for the live winner.
	fixture.host.taskData = sourceIssueTaskData{err: errors.New("session store unavailable")}
	close(release)
	winner := <-winnerDone
	replay := <-duplicateDone
	if winner == nil || winner.Status != pluginsdk.CommandApplied || replay == nil ||
		(replay.Status != pluginsdk.CommandApplied && replay.Status != pluginsdk.CommandAlreadyApplied) {
		t.Fatalf("winner=%+v replay=%+v", winner, replay)
	}
}
