package plugins

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/plugins/manifest"
	"github.com/kandev/kandev/internal/plugins/state"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	_ "github.com/mattn/go-sqlite3"
)

type sourceIssueHostFixture struct {
	service    *Service
	host       *pluginHost
	store      *state.CommandStore
	record     *pluginstore.Record
	workspace  string
	controller *sourceIssueControllerFake
}

func newSourceIssueHostFixture(t *testing.T, providers []string, capabilities manifest.Capabilities) *sourceIssueHostFixture {
	t.Helper()
	connection, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = connection.Close() })
	commandStore, err := state.NewCommandStore(db.NewPool(connection, connection))
	if err != nil {
		t.Fatalf("NewCommandStore: %v", err)
	}
	taskTime := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	if _, err := connection.Exec(`
		CREATE TABLE IF NOT EXISTS tasks (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, updated_at TIMESTAMP NOT NULL);
		INSERT INTO tasks (id, workspace_id, updated_at) VALUES ('task-source-1', 'source-workspace', ?);
	`, taskTime); err != nil {
		t.Fatalf("create task: %v", err)
	}
	record := &pluginstore.Record{
		Manifest: manifest.Manifest{
			ID: "source-provider", Capabilities: capabilities, SourceIssueProviders: providers,
		},
		InstallationID: "source-provider-installation", Status: StatusActive,
	}
	registry := NewRegistry()
	registry.Add(record)
	svc := NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, testLogger(t))
	if err := svc.SetPluginsDir(t.TempDir()); err != nil {
		t.Fatalf("SetPluginsDir: %v", err)
	}
	svc.SetExactCommandStore(commandStore)
	t.Cleanup(func() { _ = svc.Close() })
	const workspaceID = "source-workspace"
	granted := []string{"host.v2.read:source_issues"}
	for _, resource := range capabilities.APIWrite {
		granted = append(granted, "host.v2.write:"+resource)
	}
	if _, err := svc.approvalGrant(record.InstallationID, workspaceID, 1, ManifestCapabilityDigest(record.Manifest),
		granted, "human", "grant", "source-issue-approval"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	controller := &sourceIssueControllerFake{}
	host := svc.hostForPluginForProcess(record.ID).(*pluginHost)
	host.commandStore = commandStore
	host.sourceIssueController = controller
	host.taskData = sourceIssueTaskData{task: &taskmodels.Task{
		ID: "task-source-1", WorkspaceID: workspaceID, Title: "Coordinate release",
		UpdatedAt: taskTime,
	}, sessions: map[string][]*taskmodels.TaskSession{
		"task-source-1": {{ID: "session-1", TaskID: "task-source-1"}},
	}}
	return &sourceIssueHostFixture{
		service: svc, host: host, store: commandStore, record: record,
		workspace: workspaceID, controller: controller,
	}
}

type sourceIssueTaskData struct {
	taskDataSource
	task     *taskmodels.Task
	sessions map[string][]*taskmodels.TaskSession
	err      error
}

func (d sourceIssueTaskData) GetTask(_ context.Context, id string) (*taskmodels.Task, error) {
	if d.err != nil {
		return nil, d.err
	}
	if d.task == nil || d.task.ID != id {
		return nil, errors.New("task not found")
	}
	copy := *d.task
	return &copy, nil
}

func (d sourceIssueTaskData) ListTaskSessions(_ context.Context, taskID string) ([]*taskmodels.TaskSession, error) {
	if d.err != nil {
		return nil, d.err
	}
	return d.sessions[taskID], nil
}

func (f *sourceIssueHostFixture) manifestDigest() string {
	return ManifestCapabilityDigest(f.record.Manifest)
}

func (f *sourceIssueHostFixture) taskVersion() string {
	return time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC).UTC().Format(time.RFC3339Nano)
}

func (f *sourceIssueHostFixture) linkCommand() pluginsdk.SourceIssueLinkCommand {
	return pluginsdk.SourceIssueLinkCommand{
		RequestID: "link-request-1", WorkspaceID: f.workspace, TaskID: "task-source-1",
		IdempotencyKey: "link-key-1", ExpectedTaskResourceVersion: f.taskVersion(),
		Provider: "acme", SourceID: "ACME-7", SourceURL: "https://tracker.example/issues/ACME-7",
		ApprovalRevision: 1, ManifestDigest: f.manifestDigest(),
	}
}

func TestLinkTaskSourceIssueExact(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.linkErr = nil
	manager, ok := pluginsdk.HostSourceIssueLink(fixture.host)
	if !ok {
		t.Fatal("plugin Host does not expose source issue links")
	}

	command := fixture.linkCommand()
	result, receipt, err := manager.Link(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandApplied || receipt != nil {
		t.Fatalf("link = result:%+v receipt:%+v err:%v", result, receipt, err)
	}
	link, err := fixture.store.GetTaskSourceIssueLink(ctx, fixture.workspace, "task-source-1")
	if err != nil || link.Provider != "acme" || link.InstallationID != fixture.record.InstallationID ||
		link.SourceID != "ACME-7" || link.SourceURL != command.SourceURL {
		t.Fatalf("stored link = %+v err=%v", link, err)
	}
	if fixture.controller.linkCalls != 1 {
		t.Fatalf("controller link calls = %d", fixture.controller.linkCalls)
	}

	replayed, _, err := manager.Link(ctx, command)
	if err != nil || replayed == nil || replayed.Status != pluginsdk.CommandAlreadyApplied {
		t.Fatalf("link replay = result:%+v err:%v", replayed, err)
	}

	conflict := command
	conflict.RequestID = "link-request-2"
	conflict.IdempotencyKey = "link-key-2"
	conflict.SourceID = "ACME-8"
	conflicted, _, err := manager.Link(ctx, conflict)
	if err != nil || conflicted == nil || conflicted.Status != pluginsdk.CommandConflict {
		t.Fatalf("conflicting link = result:%+v err:%v", conflicted, err)
	}

	undeclared := command
	undeclared.RequestID = "link-request-3"
	undeclared.IdempotencyKey = "link-key-3"
	undeclared.Provider = "other"
	denied, _, err := manager.Link(ctx, undeclared)
	if err != nil || denied == nil || denied.Status != pluginsdk.CommandDenied {
		t.Fatalf("undeclared provider = result:%+v err:%v", denied, err)
	}

	invalid := command
	invalid.RequestID = "link-request-4"
	invalid.IdempotencyKey = "link-key-4"
	invalid.SourceURL = "javascript:alert(1)"
	invalidResult, _, err := manager.Link(ctx, invalid)
	if err != nil || invalidResult == nil || invalidResult.Status != pluginsdk.CommandInvalid {
		t.Fatalf("invalid url = result:%+v err:%v", invalidResult, err)
	}
}

func TestLinkTaskSourceIssueRejectsStaleTaskVersion(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	staleVersion := "2026-11-30T09:00:00Z"
	fixture.controller.linkValidate = func(input SourceIssueLinkInput) error {
		if input.ExpectedTaskResourceVersion != staleVersion {
			t.Fatalf("link validation expected version = %q, want %q", input.ExpectedTaskResourceVersion, staleVersion)
		}
		return &SourceIssueError{Kind: SourceIssueErrorStale}
	}
	manager, _ := pluginsdk.HostSourceIssueLink(fixture.host)
	command := fixture.linkCommand()
	command.ExpectedTaskResourceVersion = staleVersion
	result, _, err := manager.Link(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandConflict {
		t.Fatalf("stale link = result:%+v err:%v", result, err)
	}
	if _, err := fixture.store.GetTaskSourceIssueLink(ctx, fixture.workspace, "task-source-1"); !errors.Is(err, state.ErrSourceIssueLinkNotFound) {
		t.Fatalf("stale link was persisted: %v", err)
	}
}

func (f *sourceIssueHostFixture) worklogCommand() pluginsdk.SourceIssueWorklogCommand {
	return pluginsdk.SourceIssueWorklogCommand{
		RequestID: "worklog-request-1", WorkspaceID: f.workspace, TaskID: "task-source-1", SessionID: "session-1",
		IdempotencyKey: "worklog-key-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", DurationSeconds: 900,
		StartedAt: "2026-11-30T10:00:00+01:00", Comment: "pairing",
		ApprovalRevision: 1, ManifestDigest: f.manifestDigest(),
	}
}

func TestSourceIssueWorklogReceipts(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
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
			ExpectedTaskResourceVersion: "task-v1", ExpectedSourceResourceVersion: "source-v1",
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
		WorkspaceID: approved.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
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

func TestSourceIssueConcurrentDuplicateWaitsForLiveSend(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		Operations: []string{"comment"}, ResourceVersion: "source-v1",
	}
	started := make(chan struct{})
	release := make(chan struct{})
	var sends int
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		sends++
		close(started)
		<-release
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	command := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "concurrent-comment-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1",
		IdempotencyKey: "concurrent-key-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	firstResult := make(chan *pluginsdk.CommandResult, 1)
	firstReceipt := make(chan *pluginsdk.SourceIssueWritebackReceipt, 1)
	go func() {
		result, receipt, _ := manager.Comment(ctx, command)
		firstResult <- result
		firstReceipt <- receipt
	}()
	<-started

	second := command
	second.RequestID = "concurrent-comment-2"
	waiting := make(chan struct{})
	fixture.service.sourceWritebackWaitHook = func() { close(waiting) }
	secondDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Comment(ctx, second)
		secondDone <- result
	}()
	<-waiting
	select {
	case <-secondDone:
		t.Fatal("duplicate returned while the winner was still sending")
	default:
	}
	close(release)
	winner := <-firstResult
	duplicate := <-secondDone
	receipt := <-firstReceipt
	if winner == nil || winner.Status != pluginsdk.CommandApplied || duplicate == nil ||
		duplicate.Status != pluginsdk.CommandAlreadyApplied || sends != 1 {
		t.Fatalf("winner=%+v duplicate=%+v sends=%d", winner, duplicate, sends)
	}
	if receipt == nil || receipt.Operation != "comment" {
		t.Fatalf("winner receipt = %+v", receipt)
	}
}

func TestSourceWritebackRevocationBeforeReservationPreventsSend(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		Operations: []string{"comment"}, ResourceVersion: "source-v1",
	}
	sends := 0
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		// Simulate a revocation that lands after admission but before the send
		// reservation.
		if _, err := fixture.service.RevokeCapabilityApproval(fixture.record.InstallationID, fixture.workspace, 1,
			"human", "revoke", "revoke-before-send"); err != nil {
			return "", err
		}
		if err := beforeSend(); err != nil {
			return "", err
		}
		sends++
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	command := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "revoked-comment-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1",
		IdempotencyKey: "revoked-key-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	result, _, err := manager.Comment(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandDenied || sends != 0 {
		t.Fatalf("revoked send = result:%+v sends:%d err:%v", result, sends, err)
	}
}

func TestSourceWritebackProviderIsolation(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		Operations: []string{"comment"}, ResourceVersion: "source-v1",
	}
	blocked := make(chan struct{})
	release := make(chan struct{})
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if fixture.controller.lastInput.Body == "blocked" {
			close(blocked)
			<-release
		}
		if err := beforeSend(); err != nil {
			return "", err
		}
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	base := pluginsdk.SourceIssueWritebackCommand{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(),
	}
	first := base
	first.RequestID, first.IdempotencyKey, first.Body = "blocked-write", "blocked-key", "blocked"
	firstDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Comment(ctx, first)
		firstDone <- result
	}()
	<-blocked

	second := base
	second.RequestID, second.IdempotencyKey, second.Body = "unrelated-write", "unrelated-key", "unrelated"
	unrelatedCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, _, err := manager.Comment(unrelatedCtx, second)
	if err != nil || result == nil || result.Status != pluginsdk.CommandApplied {
		t.Fatalf("unrelated write = result:%+v err:%v", result, err)
	}
	close(release)
	if winner := <-firstDone; winner == nil || winner.Status != pluginsdk.CommandApplied {
		t.Fatalf("blocked write = %+v", winner)
	}
}

func TestSourceWritebackReplayRequiresCurrentApproval(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		Operations: []string{"comment"}, ResourceVersion: "source-v1",
	}
	started := make(chan struct{})
	release := make(chan struct{})
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		close(started)
		<-release
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	command := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "replay-revoke-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1",
		IdempotencyKey: "replay-revoke-key-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	firstDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Comment(ctx, command)
		firstDone <- result
	}()
	<-started
	duplicate := command
	duplicate.RequestID = "replay-revoke-2"
	duplicateWaiting := make(chan struct{})
	fixture.service.sourceWritebackWaitHook = func() { close(duplicateWaiting) }
	duplicateDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Comment(ctx, duplicate)
		duplicateDone <- result
	}()
	<-duplicateWaiting
	if _, err := fixture.service.RevokeCapabilityApproval(fixture.record.InstallationID, fixture.workspace, 1,
		"human", "revoke", "revoke-during-send"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	close(release)
	if winner := <-firstDone; winner == nil || winner.Status != pluginsdk.CommandApplied {
		t.Fatalf("winner = %+v", winner)
	}
	if replay := <-duplicateDone; replay == nil || replay.Status != pluginsdk.CommandDenied {
		t.Fatalf("replay after revocation = %+v, want denied", replay)
	}
}

func TestLinkTaskSourceIssueConcurrentReplay(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	started := make(chan struct{})
	release := make(chan struct{})
	fixture.controller.linkHook = func() {
		select {
		case <-started:
		default:
			close(started)
			<-release
		}
	}
	manager, _ := pluginsdk.HostSourceIssueLink(fixture.host)
	command := fixture.linkCommand()
	firstDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Link(ctx, command)
		firstDone <- result
	}()
	<-started
	second := command
	second.RequestID = "link-request-concurrent"
	secondWaiting := make(chan struct{})
	fixture.service.sourceIssueLinkLockHook = func(requestID string) {
		if requestID == second.RequestID {
			close(secondWaiting)
		}
	}
	secondDone := make(chan *pluginsdk.CommandResult, 1)
	go func() {
		result, _, _ := manager.Link(ctx, second)
		secondDone <- result
	}()
	<-secondWaiting
	select {
	case <-secondDone:
		t.Fatal("follower returned before the first link completed")
	default:
	}
	close(release)
	first := <-firstDone
	replay := <-secondDone
	if first == nil || first.Status != pluginsdk.CommandApplied || replay == nil || replay.Status != pluginsdk.CommandAlreadyApplied {
		t.Fatalf("first=%+v replay=%+v", first, replay)
	}
	link, err := fixture.store.GetTaskSourceIssueLink(ctx, fixture.workspace, "task-source-1")
	if err != nil || link.SourceID != "ACME-7" {
		t.Fatalf("stored link = %+v err=%v", link, err)
	}
}

func TestSourceWritebackReservationRejectsChangedGeneration(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		InstallationID: fixture.record.InstallationID, Generation: "replaced-generation",
		Operations: []string{"comment"}, ResourceVersion: "source-v1",
	}
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if err := beforeSend(); err != nil {
			return "", err
		}
		fixture.controller.sends++
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	command := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "generation-write-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1",
		IdempotencyKey: "generation-write-key-1", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	result, receipt, err := manager.Comment(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandConflict || receipt == nil ||
		receipt.ProviderReceiptID != "" || fixture.controller.sends != 0 {
		t.Fatalf("changed generation = result:%+v receipt:%+v sends:%d err:%v",
			result, receipt, fixture.controller.sends, err)
	}
}

func TestSourceWritebackOwnerRevocationBeforeReservationPreventsSend(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
		Provider: "acme", SourceID: "ACME-7", Identifier: "ACME-7",
		InstallationID: fixture.record.InstallationID,
		Generation:     fixture.service.sourceIssueProviderGeneration(fixture.record),
		Operations:     []string{"comment"}, ResourceVersion: "source-v1",
	}
	sends := 0
	fixture.controller.apply = func(beforeSend func() error) (string, error) {
		if _, err := fixture.service.RevokeCapabilityApproval(fixture.record.InstallationID, fixture.workspace, 1,
			"human", "revoke", "revoke-owner-before-send"); err != nil {
			return "", err
		}
		if err := beforeSend(); err != nil {
			return "", err
		}
		sends++
		return "provider-comment-1", nil
	}
	manager, _ := pluginsdk.HostSourceIssueWriteback(fixture.host)
	command := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "owner-revoked-comment", WorkspaceID: fixture.workspace, TaskID: "task-source-1",
		IdempotencyKey: "owner-revoked-key", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	result, _, err := manager.Comment(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandDenied || sends != 0 {
		t.Fatalf("owner-revoked send = result:%+v sends:%d err:%v", result, sends, err)
	}
}

func TestSourceIssueWorklogTransientLookupDoesNotBecomeDenial(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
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
	fixture.host.taskData = sourceIssueTaskData{err: errors.New("session store unavailable")}
	manager, _ := pluginsdk.HostSourceIssueWorklog(fixture.host)
	command := pluginsdk.SourceIssueWorklogCommand{
		RequestID: "worklog-transient-1", WorkspaceID: fixture.workspace, TaskID: "task-source-1", SessionID: "session-1",
		IdempotencyKey: "worklog-transient-key", ExpectedTaskResourceVersion: "task-v1",
		ExpectedSourceResourceVersion: "source-v1", DurationSeconds: 60,
		StartedAt: "2026-11-30T09:00:00Z", ApprovalRevision: 1, ManifestDigest: fixture.manifestDigest(),
	}
	result, _, err := manager.Log(ctx, command)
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: "task-v1",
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
		IdempotencyKey: "worklog-duplicate-key", ExpectedTaskResourceVersion: "task-v1",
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
