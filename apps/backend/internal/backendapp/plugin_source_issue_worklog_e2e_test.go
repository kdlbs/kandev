package backendapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/jira"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/manifest"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/state"
	pluginstore "github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/pluginsdk"
)

// TestJiraWorklogUnconfirmedRetry makes the real Jira client receive a 2xx
// response without a worklog ID through the Host SDK. The Host must report
// UNCERTAIN once and suppress a second tracker POST on the same key.
func TestJiraWorklogUnconfirmedRetry(t *testing.T) {
	ctx := context.Background()
	const (
		workspaceID = "workspace-jira-worklog"
		taskID      = "task-jira-worklog"
		sessionID   = "session-jira-worklog"
	)
	task := &taskmodels.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Jira worklog",
		UpdatedAt: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
		Metadata: map[string]interface{}{
			"jira_issue_key": "ENG-7",
			"jira_issue_url": "https://jira.example/browse/ENG-7",
		},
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
	posts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	jiraSource := &pluginJiraSourceFake{
		link: &jira.TaskIssueLink{
			WorkspaceID: workspaceID, IssueKey: "ENG-7", IssueURL: "https://jira.example/browse/ENG-7",
		},
		ticket: &jira.JiraTicket{
			ID: "jira-id-7", Key: "ENG-7", Summary: "Jira worklog", StatusID: "open",
			Updated: "2026-11-30T12:00:00Z",
		},
		worklogSupported: true,
		worklogClient: jira.NewCloudClient(&jira.JiraConfig{
			SiteURL: server.URL, AuthMethod: jira.AuthMethodAPIToken,
		}, "token"),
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
	runtime := &capturingPluginRuntime{}
	svc.SetRuntime(runtime)
	svc.SetExactCommandStore(commandStore)
	svc.SetDataSources(&e2eTaskDataSource{
		task: task, sessions: []*taskmodels.TaskSession{{ID: sessionID, TaskID: taskID}},
	}, nil, nil, nil, nil, nil, nil, nil)
	record := &pluginstore.Record{
		Manifest: manifest.Manifest{
			ID:      "kandev-plugin-jira-worklog",
			Version: "1.0.0",
			Capabilities: manifest.Capabilities{
				APIRead: []string{"source_issues"}, APIWrite: []string{"source_issues", "source_issue_worklogs"},
			},
		},
		InstallationID: "installation-jira-worklog",
		Status:         plugins.StatusDisabled,
	}
	registry.Add(record)
	svc.SetSourceIssueController(pluginSourceIssueController{tasks: pluginTaskReaderFake{task}, jira: jiraSource})
	if _, err := svc.GrantCapabilityApproval(record.InstallationID, workspaceID, 1,
		plugins.ManifestCapabilityDigest(record.Manifest),
		[]string{"host.v2.read:source_issues", "host.v2.write:source_issues", "host.v2.write:source_issue_worklogs"},
		"human", "grant", "jira-worklog-approval"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := svc.Enable(record.ID); err != nil {
		t.Fatalf("enable: %v", err)
	}
	host := runtime.host
	if host == nil {
		t.Fatal("runtime did not receive a Host")
	}
	sourceManager, ok := pluginsdk.HostSourceIssueWriteback(host)
	if !ok {
		t.Fatal("Host SDK does not expose source issue writeback")
	}
	observation, capabilities, _, err := sourceManager.GetCapabilities(ctx,
		pluginsdk.SourceIssueCapabilitiesQuery{RequestID: "jira-worklog-read", WorkspaceID: workspaceID, TaskID: taskID})
	if err != nil || observation == nil || observation.Status != pluginsdk.CommandApplied || capabilities == nil {
		t.Fatalf("capabilities = result:%+v item:%+v err:%v", observation, capabilities, err)
	}
	worklogs, ok := pluginsdk.HostSourceIssueWorklog(host)
	if !ok {
		t.Fatal("Host SDK does not expose source issue worklogs")
	}
	command := pluginsdk.SourceIssueWorklogCommand{
		RequestID: "jira-worklog-1", WorkspaceID: workspaceID, TaskID: taskID, SessionID: sessionID,
		IdempotencyKey: "jira-worklog-key", ExpectedTaskResourceVersion: task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		ExpectedSourceResourceVersion: capabilities.ResourceVersion, DurationSeconds: 600,
		StartedAt: "2026-11-30T10:15:00Z", Comment: "Jira pairing",
		ApprovalRevision: 1, ManifestDigest: plugins.ManifestCapabilityDigest(record.Manifest),
	}
	first, firstReceipt, err := worklogs.Log(ctx, command)
	if err != nil || first == nil || first.Status != pluginsdk.CommandUncertain ||
		firstReceipt == nil || firstReceipt.State != "uncertain" || posts != 1 || jiraSource.worklogCalls != 1 {
		t.Fatalf("unconfirmed worklog = result:%+v receipt:%+v posts:%d calls:%d err:%v",
			first, firstReceipt, posts, jiraSource.worklogCalls, err)
	}
	replay, _, err := worklogs.Log(ctx, command)
	if err != nil || replay == nil || replay.Status != pluginsdk.CommandUncertain ||
		posts != 1 || jiraSource.worklogCalls != 1 {
		t.Fatalf("worklog replay = result:%+v posts:%d calls:%d err:%v",
			replay, posts, jiraSource.worklogCalls, err)
	}
}
