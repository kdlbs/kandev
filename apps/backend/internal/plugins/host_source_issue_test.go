package plugins

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	pluginstore "github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
	_ "github.com/mattn/go-sqlite3"
)

const sourceIssueTestTaskVersion = "2026-11-30T10:00:00Z"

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
	return sourceIssueTestTaskVersion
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

func TestLinkTaskSourceIssueTransientErrorRetry(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	manager, _ := pluginsdk.HostSourceIssueLink(fixture.host)
	command := fixture.linkCommand()
	fixture.controller.linkErr = &SourceIssueError{Kind: SourceIssueErrorUnavailable}
	result, _, err := manager.Link(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandUnavailable {
		t.Fatalf("transient link error = result:%+v err:%v", result, err)
	}
	fixture.controller.linkErr = nil
	retried, _, err := manager.Link(ctx, command)
	if err != nil || retried == nil || retried.Status != pluginsdk.CommandApplied {
		t.Fatalf("link retry after transient error = result:%+v err:%v", retried, err)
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
		IdempotencyKey: "worklog-key-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
		ExpectedSourceResourceVersion: "source-v1", DurationSeconds: 900,
		StartedAt: "2026-11-30T10:00:00+01:00", Comment: "pairing",
		ApprovalRevision: 1, ManifestDigest: f.manifestDigest(),
	}
}

func TestSourceIssueConcurrentDuplicateWaitsForLiveSend(t *testing.T) {
	ctx := context.Background()
	fixture := newSourceIssueHostFixture(t, []string{"acme"}, manifest.Capabilities{
		APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues"},
	})
	fixture.controller.capabilities = &pluginsdk.SourceIssueCapabilities{
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		IdempotencyKey: "concurrent-key-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		IdempotencyKey: "revoked-key-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		IdempotencyKey: "replay-revoke-key-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		IdempotencyKey: "generation-write-key-1", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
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
		WorkspaceID: fixture.workspace, TaskID: "task-source-1", TaskResourceVersion: sourceIssueTestTaskVersion,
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
		IdempotencyKey: "owner-revoked-key", ExpectedTaskResourceVersion: sourceIssueTestTaskVersion,
		ExpectedSourceResourceVersion: "source-v1", ApprovalRevision: 1,
		ManifestDigest: fixture.manifestDigest(), Body: "ready",
	}
	result, _, err := manager.Comment(ctx, command)
	if err != nil || result == nil || result.Status != pluginsdk.CommandDenied || sends != 0 {
		t.Fatalf("owner-revoked send = result:%+v sends:%d err:%v", result, sends, err)
	}
}
