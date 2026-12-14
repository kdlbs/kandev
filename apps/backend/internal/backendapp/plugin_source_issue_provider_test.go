package backendapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/jira"
	"github.com/kdlbs/kandev/apps/backend/internal/linear"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/pluginsdk"
)

type pluginSourceIssueLinkFake struct {
	link plugins.SourceIssueLink
	err  error
}

func (f pluginSourceIssueLinkFake) SourceIssueLink(context.Context, string, string) (plugins.SourceIssueLink, error) {
	if f.err != nil {
		return plugins.SourceIssueLink{}, f.err
	}
	return f.link, nil
}

type pluginSourceIssueProviderFake struct {
	capabilities  *plugins.SourceIssueProviderCapabilities
	capabilityErr error
	receiptID     string
	writebackErr  error
	binding       plugins.SourceIssueProviderBinding
	writeback     plugins.SourceIssueProviderWriteback
	calls         int
}

func (f *pluginSourceIssueProviderFake) GetSourceIssueProviderCapabilities(_ context.Context, binding plugins.SourceIssueProviderBinding) (*plugins.SourceIssueProviderCapabilities, error) {
	f.binding = binding
	return f.capabilities, f.capabilityErr
}

func (f *pluginSourceIssueProviderFake) ApplySourceIssueProviderWriteback(_ context.Context, binding plugins.SourceIssueProviderBinding, input plugins.SourceIssueProviderWriteback, beforeSend func() error) (string, error) {
	f.binding = binding
	f.writeback = input
	f.calls++
	if f.writebackErr != nil {
		return "", f.writebackErr
	}
	if err := beforeSend(); err != nil {
		return "", err
	}
	return f.receiptID, nil
}

func pluginSourceIssueTask() *taskmodels.Task {
	return &taskmodels.Task{
		ID: "task-1", WorkspaceID: "workspace-1", Title: "Coordinate release",
		UpdatedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
	}
}

func TestPluginSourceIssueProviderEndToEnd(t *testing.T) {
	ctx := context.Background()
	task := pluginSourceIssueTask()
	links := pluginSourceIssueLinkFake{link: plugins.SourceIssueLink{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme",
		InstallationID: "installation-acme", SourceID: "ACME-7",
		SourceURL: "https://tracker.example/issues/ACME-7",
	}}
	provider := &pluginSourceIssueProviderFake{
		capabilities: &plugins.SourceIssueProviderCapabilities{
			SourceID: "ACME-7", Identifier: "ACME-7", URL: "https://untrusted.example/redirect",
			Title: "Fix the widget", StatusID: "open", StatusName: "Open",
			Transitions: []pluginsdk.SourceIssueTransition{{TargetID: "done", TargetName: "Done"}},
			Operations:  []string{"comment", "transition", "worklog"},
			Revision:    "revision-7", Generation: "1.0.0:/plugins/acme:9",
		},
		receiptID: "provider-comment-1",
	}
	controller := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task}, links: links, provider: provider,
	}

	capabilities, err := controller.GetCapabilities(ctx, task.WorkspaceID, task.ID)
	if err != nil {
		t.Fatalf("GetCapabilities: %v", err)
	}
	if capabilities.Provider != "acme" || capabilities.SourceID != "ACME-7" || capabilities.Identifier != "ACME-7" ||
		capabilities.URL != links.link.SourceURL ||
		capabilities.StatusID != "open" || capabilities.Revision != "revision-7" ||
		capabilities.TaskResourceVersion != task.UpdatedAt.Format(time.RFC3339Nano) ||
		capabilities.ResourceVersion == "" || len(capabilities.Operations) != 3 ||
		len(capabilities.Transitions) != 1 || capabilities.Transitions[0].TargetID != "done" {
		t.Fatalf("capabilities = %+v", capabilities)
	}
	if provider.binding.InstallationID != "installation-acme" || provider.binding.SourceID != "ACME-7" {
		t.Fatalf("provider binding = %+v", provider.binding)
	}

	sent := false
	receiptID, err := controller.ApplyWriteback(ctx, plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme", SourceID: "ACME-7",
		Operation: "comment", ExpectedTaskResourceVersion: capabilities.TaskResourceVersion,
		ExpectedSourceResourceVersion: capabilities.ResourceVersion, Body: "ready",
	}, func() error { sent = true; return nil })
	if err != nil || receiptID != "provider-comment-1" || !sent || provider.writeback.Operation != "comment" ||
		provider.writeback.Body != "ready" || provider.writeback.ExpectedRevision != "revision-7" ||
		provider.writeback.ExpectedGeneration != capabilities.Generation {
		t.Fatalf("comment = receipt:%q sent:%v writeback:%+v err:%v", receiptID, sent, provider.writeback, err)
	}

	stale := plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme", SourceID: "ACME-7",
		Operation: "comment", ExpectedTaskResourceVersion: capabilities.TaskResourceVersion,
		ExpectedSourceResourceVersion: "stale-version", Body: "ready",
	}
	if _, err := controller.ApplyWriteback(ctx, stale, func() error { return nil }); err == nil {
		t.Fatal("stale source version was accepted")
	} else {
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorStale {
			t.Fatalf("stale error = %v", err)
		}
	}

	notAdvertised := stale
	notAdvertised.Operation = "transition"
	notAdvertised.ExpectedSourceResourceVersion = capabilities.ResourceVersion
	notAdvertised.TargetID = "missing"
	if _, err := controller.ApplyWriteback(ctx, notAdvertised, func() error { return nil }); err == nil {
		t.Fatal("unadvertised transition was accepted")
	}

	worklog := plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme", SourceID: "ACME-7",
		Operation: "worklog", ExpectedTaskResourceVersion: capabilities.TaskResourceVersion,
		ExpectedSourceResourceVersion: capabilities.ResourceVersion,
		SessionID:                     "session-1", DurationSeconds: 900,
		StartedAt: "2026-11-30T09:00:00Z", Comment: "pairing",
	}
	provider.receiptID = "provider-worklog-1"
	receiptID, err = controller.ApplyWriteback(ctx, worklog, func() error { return nil })
	if err != nil || receiptID != "provider-worklog-1" || provider.writeback.Operation != "worklog" ||
		provider.writeback.DurationSeconds != 900 || provider.writeback.StartedAt != "2026-11-30T09:00:00Z" {
		t.Fatalf("worklog = receipt:%q writeback:%+v err:%v", receiptID, provider.writeback, err)
	}

	denied := worklog
	denied.WorkspaceID = "workspace-foreign"
	if _, err := controller.ApplyWriteback(ctx, denied, func() error { return nil }); err == nil {
		t.Fatal("foreign workspace was accepted")
	} else {
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorNotFound {
			t.Fatalf("foreign workspace error = %v", err)
		}
	}
}

func TestPluginSourceIssueProviderCapabilityFailure(t *testing.T) {
	ctx := context.Background()
	task := pluginSourceIssueTask()
	controller := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		links: pluginSourceIssueLinkFake{link: plugins.SourceIssueLink{
			WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme",
			InstallationID: "installation-acme", SourceID: "ACME-7",
		}},
		provider: &pluginSourceIssueProviderFake{
			capabilityErr: &plugins.SourceIssueError{Kind: plugins.SourceIssueErrorUnavailable},
		},
	}
	capabilities, err := controller.GetCapabilities(ctx, task.WorkspaceID, task.ID)
	if err == nil {
		t.Fatal("provider failure was accepted")
	}
	var sourceErr *plugins.SourceIssueError
	if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorUnavailable {
		t.Fatalf("provider failure = %v", err)
	}
	if capabilities == nil || capabilities.ResourceVersion == "" {
		t.Fatal("failed observation did not retain an opaque version")
	}
}

func TestPluginSourceIssueLinkValidation(t *testing.T) {
	ctx := context.Background()
	task := pluginSourceIssueTask()
	expectedVersion := task.UpdatedAt.UTC().Format(time.RFC3339Nano)
	linkInput := plugins.SourceIssueLinkInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme",
		SourceID: "ACME-7", SourceURL: "https://tracker.example/issues/ACME-7",
		ExpectedTaskResourceVersion: expectedVersion,
	}

	controller := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		links: pluginSourceIssueLinkFake{err: state.ErrSourceIssueLinkNotFound},
	}
	if err := controller.ValidateSourceIssueLink(ctx, linkInput); err != nil {
		t.Fatalf("valid link rejected: %v", err)
	}
	stale := linkInput
	stale.ExpectedTaskResourceVersion = "task-v0"
	if err := controller.ValidateSourceIssueLink(ctx, stale); err == nil {
		t.Fatal("stale task version accepted")
	}
	foreign := linkInput
	foreign.WorkspaceID = "workspace-foreign"
	if err := controller.ValidateSourceIssueLink(ctx, foreign); err == nil {
		t.Fatal("foreign workspace accepted")
	}

	native := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		jira: &pluginJiraSourceFake{link: &jira.TaskIssueLink{
			WorkspaceID: task.WorkspaceID, IssueKey: "ENG-7", IssueURL: "https://jira.example/browse/ENG-7",
		}},
	}
	if err := native.ValidateSourceIssueLink(ctx, linkInput); err == nil {
		t.Fatal("task with a native link accepted a plugin link")
	}

	different := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		links: pluginSourceIssueLinkFake{link: plugins.SourceIssueLink{
			WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme",
			InstallationID: "installation-acme", SourceID: "ACME-8",
		}},
	}
	if err := different.ValidateSourceIssueLink(ctx, linkInput); err == nil {
		t.Fatal("different existing link was accepted")
	}
}

func TestPluginSourceIssueWorklogCapabilities(t *testing.T) {
	ctx := context.Background()
	task := pluginSourceIssueTask()
	jiraSource := &pluginJiraSourceFake{
		link:             &jira.TaskIssueLink{WorkspaceID: task.WorkspaceID, IssueKey: "ENG-7", IssueURL: "https://jira.example/browse/ENG-7"},
		ticket:           &jira.JiraTicket{ID: "jira-id-7", Key: "ENG-7", Summary: "Fix", StatusID: "open", Updated: "2026-11-30T12:00:00Z"},
		worklogSupported: true,
	}
	task.Metadata = map[string]interface{}{
		"jira_issue_key": "ENG-7", "jira_issue_url": "https://jira.example/browse/ENG-7",
	}
	controller := pluginSourceIssueController{tasks: pluginTaskReaderFake{task}, jira: jiraSource}
	capabilities, err := controller.GetCapabilities(ctx, task.WorkspaceID, task.ID)
	if err != nil || !pluginOperationsContain(capabilities.Operations, "worklog") {
		t.Fatalf("Jira capabilities = %+v err=%v", capabilities, err)
	}

	withoutWorklog := *jiraSource
	withoutWorklog.worklogSupported = false
	withoutWorklogController := pluginSourceIssueController{tasks: pluginTaskReaderFake{task}, jira: &withoutWorklog}
	withoutWorklogCapabilities, err := withoutWorklogController.GetCapabilities(ctx, task.WorkspaceID, task.ID)
	if err != nil || pluginOperationsContain(withoutWorklogCapabilities.Operations, "worklog") {
		t.Fatalf("Jira without worklog = %+v err=%v", withoutWorklogCapabilities, err)
	}

	sent := false
	receiptID, err := controller.ApplyWriteback(ctx, plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "jira", SourceID: capabilities.SourceID,
		Operation: "worklog", ExpectedTaskResourceVersion: capabilities.TaskResourceVersion,
		ExpectedSourceResourceVersion: capabilities.ResourceVersion, DurationSeconds: 600,
		StartedAt: "2026-11-30T09:00:00Z", Comment: "pairing",
	}, func() error { sent = true; return nil })
	if err != nil || !sent || receiptID != "jira-worklog-1" || jiraSource.lastIssue != "ENG-7" || jiraSource.lastBody != "pairing" {
		t.Fatalf("Jira worklog = receipt:%q sent:%v issue:%q body:%q err:%v", receiptID, sent, jiraSource.lastIssue, jiraSource.lastBody, err)
	}

	linearSource := &pluginLinearSourceFake{
		link: &linear.TaskIssueLink{
			WorkspaceID: "workspace-1", IssueIdentifier: "ENG-9", IssueURL: "https://linear.app/issue/ENG-9",
		},
		issue: &linear.LinearIssue{
			ID: "linear-uuid-9", Identifier: "ENG-9", Title: "Linear issue", StateID: "state-open", StateName: "Open",
			URL: "https://linear.app/issue/ENG-9", Updated: "2026-11-30T12:00:00Z",
		},
	}
	task.Metadata = map[string]interface{}{
		"linear_issue_identifier": "ENG-9", "linear_issue_url": "https://linear.app/issue/ENG-9",
	}
	linearController := pluginSourceIssueController{tasks: pluginTaskReaderFake{task}, linear: linearSource}
	linearCapabilities, err := linearController.GetCapabilities(ctx, task.WorkspaceID, task.ID)
	if err != nil || pluginOperationsContain(linearCapabilities.Operations, "worklog") {
		t.Fatalf("Linear capabilities = %+v err=%v", linearCapabilities, err)
	}
	if _, err := linearController.ApplyWriteback(ctx, plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "linear", SourceID: linearCapabilities.SourceID,
		Operation: "worklog", ExpectedTaskResourceVersion: linearCapabilities.TaskResourceVersion,
		ExpectedSourceResourceVersion: linearCapabilities.ResourceVersion, DurationSeconds: 600,
		StartedAt: "2026-11-30T09:00:00Z",
	}, func() error { return nil }); err == nil {
		t.Fatal("Linear worklog was accepted")
	}
}

func pluginOperationsContain(operations []string, operation string) bool {
	for _, candidate := range operations {
		if candidate == operation {
			return true
		}
	}
	return false
}

func TestPluginSourceIssueWriteErrorsTreatTransportFailuresAsUncertain(t *testing.T) {
	for name, err := range map[string]error{
		"jira":             pluginJiraWriteError(errors.New("connection reset after request")),
		"linear":           pluginLinearWriteError(errors.New("connection reset after request")),
		"jira unconfirmed": pluginJiraWriteError(jira.ErrWorklogReceiptMissing),
	} {
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorUncertain {
			t.Fatalf("%s transport failure = %v, want uncertain", name, err)
		}
	}
}

func TestPluginSourceIssueWritebackReservationRejectsLateChanges(t *testing.T) {
	ctx := context.Background()
	task := pluginSourceIssueTask()
	link := plugins.SourceIssueLink{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme",
		InstallationID: "installation-acme", SourceID: "ACME-7",
		SourceURL: "https://tracker.example/issues/ACME-7",
	}
	controller := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		links: pluginSourceIssueLinkFake{link: link},
	}
	input := plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "acme", SourceID: "ACME-7",
		ExpectedTaskResourceVersion: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		ExpectedInstallationID:      "installation-acme",
	}
	if err := controller.ValidateSourceIssueWritebackReservation(ctx, input); err != nil {
		t.Fatalf("valid reservation rejected: %v", err)
	}

	edited := pluginSourceIssueTask()
	edited.UpdatedAt = edited.UpdatedAt.Add(time.Second)
	editedController := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{edited},
		links: pluginSourceIssueLinkFake{link: link},
	}
	if err := editedController.ValidateSourceIssueWritebackReservation(ctx, input); err == nil {
		t.Fatal("task edit was accepted at reservation")
	} else {
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorStale {
			t.Fatalf("task edit = %v, want stale", err)
		}
	}

	removed := pluginSourceIssueController{tasks: pluginTaskReaderFake{task}, jira: &pluginJiraSourceFake{}}
	nativeInput := plugins.SourceIssueWritebackInput{
		WorkspaceID: task.WorkspaceID, TaskID: task.ID, Provider: "jira",
		ExpectedTaskResourceVersion: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		ExpectedSourceIdentifier:    "ENG-7",
	}
	if err := removed.ValidateSourceIssueWritebackReservation(ctx, nativeInput); err == nil {
		t.Fatal("missing native link was accepted at reservation")
	}

	nativeTask := *task
	nativeTask.Metadata = map[string]interface{}{
		"jira_issue_key": "ENG-8", "jira_issue_url": "https://jira.example/browse/ENG-8",
	}
	replacedNative := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{&nativeTask},
		jira: &pluginJiraSourceFake{link: &jira.TaskIssueLink{
			WorkspaceID: task.WorkspaceID, IssueKey: "ENG-8", IssueURL: "https://jira.example/browse/ENG-8",
		}},
	}
	if err := replacedNative.ValidateSourceIssueWritebackReservation(ctx, nativeInput); err == nil {
		t.Fatal("changed native link identity was accepted at reservation")
	}

	replaced := link
	replaced.InstallationID = "installation-other"
	replacedController := pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task},
		links: pluginSourceIssueLinkFake{link: replaced},
	}
	if err := replacedController.ValidateSourceIssueWritebackReservation(ctx, input); err == nil {
		t.Fatal("replaced link owner was accepted at reservation")
	} else {
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != plugins.SourceIssueErrorStale {
			t.Fatalf("replaced link = %v, want stale", err)
		}
	}
}

type pluginTaskReaderErrorFake struct{ err error }

func (f pluginTaskReaderErrorFake) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return nil, f.err
}

func TestPluginSourceIssueLinkDistinguishesTaskLookupFailures(t *testing.T) {
	ctx := context.Background()
	input := plugins.SourceIssueLinkInput{
		WorkspaceID: "workspace-1", TaskID: "task-1", Provider: "acme",
		SourceID: "ACME-7", SourceURL: "https://tracker.example/issues/ACME-7",
		ExpectedTaskResourceVersion: "task-v1",
	}
	for name, tc := range map[string]struct {
		err  error
		kind plugins.SourceIssueErrorKind
	}{
		"not found": {err: repoerrors.ErrTaskNotFound, kind: plugins.SourceIssueErrorNotFound},
		"lookup":    {err: errors.New("database unavailable"), kind: plugins.SourceIssueErrorUnavailable},
	} {
		controller := pluginSourceIssueController{tasks: pluginTaskReaderErrorFake{err: tc.err}}
		err := controller.ValidateSourceIssueLink(ctx, input)
		var sourceErr *plugins.SourceIssueError
		if !errors.As(err, &sourceErr) || sourceErr.Kind != tc.kind {
			t.Fatalf("%s lookup error = %v, want %s", name, err, tc.kind)
		}
	}
}
