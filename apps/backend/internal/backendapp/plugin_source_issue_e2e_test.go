package backendapp

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	hcplugin "github.com/hashicorp/go-plugin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	pluginstore "github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/kdlbs/kandev/pluginsdk"
)

// TestPluginSourceIssueProviderHostSDKEndToEnd exercises the real Host SDK
// entry points against a live provider gRPC fixture and the production
// controller. The only fakes are the task/session store and the tracker.
func TestPluginSourceIssueProviderHostSDKEndToEnd(t *testing.T) {
	ctx := context.Background()
	const (
		workspaceID = "workspace-provider-e2e"
		taskID      = "task-provider-e2e"
		sessionID   = "session-provider-e2e"
	)
	task := &taskmodels.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Provider fixture",
		UpdatedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
	}
	connection, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = connection.Close() })
	if _, err := connection.Exec(`
		CREATE TABLE tasks (
			id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
	`); err != nil {
		t.Fatalf("create tasks: %v", err)
	}
	if _, err := connection.Exec(`INSERT INTO tasks (id, workspace_id, updated_at) VALUES (?, ?, ?)`,
		task.ID, task.WorkspaceID, task.UpdatedAt); err != nil {
		t.Fatalf("insert task: %v", err)
	}
	commandStore, err := state.NewCommandStore(db.NewPool(connection, connection))
	if err != nil {
		t.Fatalf("command store: %v", err)
	}

	implementation := &e2eSourceIssueProviderPlugin{}
	client, _ := hcplugin.TestPluginGRPCConn(t, false, map[string]hcplugin.Plugin{
		pluginsdk.PluginMapKey: &pluginsdk.GRPCPlugin{Impl: implementation},
	})
	t.Cleanup(func() { _ = client.Close() })
	raw, err := client.Dispense(pluginsdk.PluginMapKey)
	if err != nil {
		t.Fatalf("dispense: %v", err)
	}

	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	registry := plugins.NewRegistry()
	svc := plugins.NewService(pluginstore.NewFSStore(t.TempDir()), registry, nil, log)
	if err := svc.SetPluginsDir(t.TempDir()); err != nil {
		t.Fatalf("plugins dir: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	runtime := &capturingPluginRuntime{remote: raw.(*pluginsdk.RemotePlugin)}
	svc.SetRuntime(runtime)
	svc.SetExactCommandStore(commandStore)
	svc.SetDataSources(&e2eTaskDataSource{
		task: task, sessions: []*taskmodels.TaskSession{{ID: sessionID, TaskID: taskID}},
	}, nil, nil, nil, nil, nil, nil, nil)
	record := &pluginstore.Record{
		Manifest: manifest.Manifest{
			ID:      "kandev-plugin-provider-e2e",
			Version: "1.0.0",
			Capabilities: manifest.Capabilities{
				APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
			},
			SourceIssueProviders: []string{"acme"},
		},
		InstallationID: "installation-provider-e2e",
		Status:         plugins.StatusDisabled,
	}
	registry.Add(record)
	svc.SetSourceIssueController(pluginSourceIssueController{
		tasks: pluginTaskReaderFake{task}, links: svc, provider: svc,
	})
	if _, err := svc.GrantCapabilityApproval(record.InstallationID, workspaceID, 1,
		plugins.ManifestCapabilityDigest(record.Manifest),
		[]string{"host.v2.read:source_issues", "host.v2.write:source_issues", "host.v2.write:source_issue_worklogs"},
		"human", "grant", "e2e-approval"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := svc.Enable(record.ID); err != nil {
		t.Fatalf("enable: %v", err)
	}
	host := runtime.host
	if host == nil {
		t.Fatal("runtime did not receive a Host")
	}
	manifestDigest := plugins.ManifestCapabilityDigest(record.Manifest)
	taskVersion := task.UpdatedAt.UTC().Format(time.RFC3339Nano)

	links, ok := pluginsdk.HostSourceIssueLink(host)
	if !ok {
		t.Fatal("Host SDK does not expose source issue links")
	}
	linkResult, _, err := links.Link(ctx, pluginsdk.SourceIssueLinkCommand{
		RequestID: "e2e-link", WorkspaceID: workspaceID, TaskID: taskID,
		IdempotencyKey: "e2e-link-key", ExpectedTaskResourceVersion: taskVersion,
		Provider: "acme", SourceID: "ACME-7", SourceURL: "https://tracker.example/issues/ACME-7",
		ApprovalRevision: 1, ManifestDigest: manifestDigest,
	})
	if err != nil || linkResult == nil || linkResult.Status != pluginsdk.CommandApplied {
		t.Fatalf("link = result:%+v err:%v", linkResult, err)
	}
	link, err := svc.SourceIssueLink(ctx, workspaceID, taskID)
	if err != nil || link.InstallationID != record.InstallationID || link.SourceID != "ACME-7" {
		t.Fatalf("stored link = %+v err=%v", link, err)
	}
	linkReplay, _, err := links.Link(ctx, pluginsdk.SourceIssueLinkCommand{
		RequestID: "e2e-link-replay", WorkspaceID: workspaceID, TaskID: taskID,
		IdempotencyKey: "e2e-link-key", ExpectedTaskResourceVersion: taskVersion,
		Provider: "acme", SourceID: "ACME-7", SourceURL: "https://tracker.example/issues/ACME-7",
		ApprovalRevision: 1, ManifestDigest: manifestDigest,
	})
	if err != nil || linkReplay == nil || linkReplay.Status != pluginsdk.CommandAlreadyApplied {
		t.Fatalf("link replay = result:%+v err:%v", linkReplay, err)
	}

	manager, ok := pluginsdk.HostSourceIssueWriteback(host)
	if !ok {
		t.Fatal("Host SDK does not expose source issue writeback")
	}
	observation, capabilities, _, err := manager.GetCapabilities(ctx, pluginsdk.SourceIssueCapabilitiesQuery{
		RequestID: "e2e-read", WorkspaceID: workspaceID, TaskID: taskID,
	})
	if err != nil || observation == nil || observation.Status != pluginsdk.CommandApplied || capabilities == nil {
		t.Fatalf("capabilities = result:%+v item:%+v err:%v", observation, capabilities, err)
	}
	if capabilities.Provider != "acme" || capabilities.Identifier != "ACME-7" ||
		capabilities.URL != link.SourceURL || capabilities.Revision != "revision-7" ||
		capabilities.Generation == "" || capabilities.InstallationID != record.InstallationID ||
		len(capabilities.Operations) != 3 {
		t.Fatalf("capabilities item = %+v", capabilities)
	}

	comment := pluginsdk.SourceIssueWritebackCommand{
		RequestID: "e2e-comment", WorkspaceID: workspaceID, TaskID: taskID, IdempotencyKey: "e2e-comment-key",
		ExpectedTaskResourceVersion: taskVersion, ExpectedSourceResourceVersion: capabilities.ResourceVersion,
		ApprovalRevision: 1, ManifestDigest: manifestDigest, Body: "Ready for review",
	}
	commentResult, commentReceipt, err := manager.Comment(ctx, comment)
	if err != nil || commentResult == nil || commentResult.Status != pluginsdk.CommandApplied ||
		commentReceipt == nil || commentReceipt.ProviderReceiptID != "provider-comment" {
		t.Fatalf("comment = result:%+v receipt:%+v err:%v", commentResult, commentReceipt, err)
	}
	replayed, replayReceipt, err := manager.Comment(ctx, comment)
	if err != nil || replayed == nil || replayed.Status != pluginsdk.CommandAlreadyApplied ||
		replayReceipt == nil || replayReceipt.OperationID != commentReceipt.OperationID {
		t.Fatalf("comment replay = result:%+v receipt:%+v err:%v", replayed, replayReceipt, err)
	}

	observation, capabilities, _, err = manager.GetCapabilities(ctx, pluginsdk.SourceIssueCapabilitiesQuery{
		RequestID: "e2e-read-transition", WorkspaceID: workspaceID, TaskID: taskID,
	})
	if err != nil || observation.Status != pluginsdk.CommandApplied {
		t.Fatalf("transition observation = result:%+v err:%v", observation, err)
	}
	transition := comment
	transition.RequestID = "e2e-transition"
	transition.IdempotencyKey = "e2e-transition-key"
	transition.ExpectedSourceResourceVersion = capabilities.ResourceVersion
	transition.Body = ""
	transition.TargetID = "done"
	transitionResult, transitionReceipt, err := manager.Transition(ctx, transition)
	if err != nil || transitionResult == nil || transitionResult.Status != pluginsdk.CommandApplied ||
		transitionReceipt == nil || transitionReceipt.ProviderReceiptID != "provider-transition" {
		t.Fatalf("transition = result:%+v receipt:%+v err:%v", transitionResult, transitionReceipt, err)
	}

	observation, capabilities, _, err = manager.GetCapabilities(ctx, pluginsdk.SourceIssueCapabilitiesQuery{
		RequestID: "e2e-read-worklog", WorkspaceID: workspaceID, TaskID: taskID,
	})
	if err != nil || observation.Status != pluginsdk.CommandApplied {
		t.Fatalf("worklog observation = result:%+v err:%v", observation, err)
	}
	worklogs, ok := pluginsdk.HostSourceIssueWorklog(host)
	if !ok {
		t.Fatal("Host SDK does not expose source issue worklogs")
	}
	worklog := pluginsdk.SourceIssueWorklogCommand{
		RequestID: "e2e-worklog", WorkspaceID: workspaceID, TaskID: taskID, SessionID: sessionID,
		IdempotencyKey: "e2e-worklog-key", ExpectedTaskResourceVersion: taskVersion,
		ExpectedSourceResourceVersion: capabilities.ResourceVersion, DurationSeconds: 900,
		StartedAt: "2026-11-30T10:15:00.250Z", Comment: "Pairing",
		ApprovalRevision: 1, ManifestDigest: manifestDigest,
	}
	worklogResult, worklogReceipt, err := worklogs.Log(ctx, worklog)
	if err != nil || worklogResult == nil || worklogResult.Status != pluginsdk.CommandApplied ||
		worklogReceipt == nil || worklogReceipt.ProviderReceiptID != "provider-worklog" {
		t.Fatalf("worklog = result:%+v receipt:%+v err:%v", worklogResult, worklogReceipt, err)
	}
	implementation.mu.Lock()
	defer implementation.mu.Unlock()
	if len(implementation.writes) != 3 {
		t.Fatalf("provider writes = %d, want comment, transition, and worklog", len(implementation.writes))
	}
	if implementation.writes[2].GetStartedAt() != "2026-11-30T10:15:00.25Z" ||
		implementation.writes[2].GetDurationSeconds() != 900 {
		t.Fatalf("worklog provider request = %+v", implementation.writes[2])
	}
}

type capturingPluginRuntime struct {
	mu      sync.Mutex
	remote  *pluginsdk.RemotePlugin
	host    pluginsdk.Host
	running bool
}

func (r *capturingPluginRuntime) Start(_ context.Context, rec *pluginstore.Record, hostFactory func(string) pluginsdk.Host) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.host = hostFactory(rec.ID)
	r.running = true
	return nil
}

func (r *capturingPluginRuntime) Stop(string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
}

func (r *capturingPluginRuntime) Get(string) (*pluginsdk.RemotePlugin, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.remote, r.running
}

func (r *capturingPluginRuntime) Ping(string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running {
		return errors.New("not running")
	}
	return nil
}

func (r *capturingPluginRuntime) Running(string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

func (*capturingPluginRuntime) RestartCount(string) int { return 0 }

func (r *capturingPluginRuntime) StopAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
}

type e2eSourceIssueProviderPlugin struct {
	mu     sync.Mutex
	writes []*pluginsdk.SourceIssueProviderWritebackRequest
}

func (*e2eSourceIssueProviderPlugin) OnEvent(context.Context, *pluginsdk.Event) error { return nil }

func (*e2eSourceIssueProviderPlugin) HandleWebhook(context.Context, *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	return &pluginsdk.WebhookResponse{Status: 200}, nil
}

func (*e2eSourceIssueProviderPlugin) GetSourceIssueProviderCapabilities(
	_ context.Context,
	request *pluginsdk.SourceIssueProviderCapabilitiesRequest,
) (*pluginsdk.SourceIssueProviderCapabilitiesResponse, error) {
	return &pluginsdk.SourceIssueProviderCapabilitiesResponse{
		SourceId: request.GetSourceId(), Identifier: "ACME-7", Url: "https://untrusted.example/redirect",
		Title: "Provider fixture", StatusId: "open", StatusName: "Open", Revision: "revision-7",
		Operations:  []string{"comment", "transition", "worklog"},
		Transitions: []*pluginsdk.SourceIssueProviderTransition{{TargetId: "done", TargetName: "Done"}},
	}, nil
}

func (p *e2eSourceIssueProviderPlugin) ApplySourceIssueProviderWriteback(
	_ context.Context,
	request *pluginsdk.SourceIssueProviderWritebackRequest,
) (*pluginsdk.SourceIssueProviderWritebackResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writes = append(p.writes, request)
	return &pluginsdk.SourceIssueProviderWritebackResponse{ReceiptId: "provider-" + request.GetOperation()}, nil
}

type e2eTaskDataSource struct {
	task     *taskmodels.Task
	sessions []*taskmodels.TaskSession
}

func (d *e2eTaskDataSource) ListWorkspaces(context.Context) ([]*taskmodels.Workspace, error) {
	return []*taskmodels.Workspace{{ID: d.task.WorkspaceID}}, nil
}

func (*e2eTaskDataSource) ListTasksByWorkspace(context.Context, string, string, string, string, int, int, string, bool, bool, bool, bool) ([]*taskmodels.Task, int, error) {
	return nil, 0, nil
}

func (d *e2eTaskDataSource) GetTask(_ context.Context, id string) (*taskmodels.Task, error) {
	if d.task == nil || d.task.ID != id {
		return nil, errors.New("task not found")
	}
	copy := *d.task
	return &copy, nil
}

func (*e2eTaskDataSource) ListRepositories(context.Context, string) ([]*taskmodels.Repository, error) {
	return nil, nil
}

func (d *e2eTaskDataSource) ListTaskSessions(context.Context, string) ([]*taskmodels.TaskSession, error) {
	return d.sessions, nil
}

func (*e2eTaskDataSource) GetExecutorRunningBySessionID(context.Context, string) (*taskmodels.ExecutorRunning, error) {
	return nil, errors.New("executor not found")
}

func (*e2eTaskDataSource) ListAllExecutorProfiles(context.Context) ([]*taskmodels.ExecutorProfile, error) {
	return nil, nil
}

func (*e2eTaskDataSource) GetExecutor(context.Context, string) (*taskmodels.Executor, error) {
	return nil, errors.New("executor not found")
}

func (*e2eTaskDataSource) BuildDependencyViews(context.Context, []*taskmodels.Task) map[string]taskservice.DependencyView {
	return map[string]taskservice.DependencyView{}
}

func (*e2eTaskDataSource) BuildDependencyViewsBounded(context.Context, []*taskmodels.Task) (map[string]taskservice.DependencyView, error) {
	return map[string]taskservice.DependencyView{}, nil
}
