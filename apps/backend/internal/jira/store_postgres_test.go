package jira

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresStoreSchemaReplay(t *testing.T) {
	ctx := context.Background()
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))

	store, err := NewStore(database, database)
	if err != nil {
		t.Fatalf("first Jira store schema init: %v", err)
	}
	if _, err := NewStore(database, database); err != nil {
		t.Fatalf("second Jira store schema init: %v", err)
	}

	config := &JiraConfig{
		SiteURL:    "https://jira.example.com",
		Email:      "alice@example.com",
		AuthMethod: AuthMethodAPIToken,
	}
	if err := store.UpsertConfigForWorkspace(ctx, "ws-1", config); err != nil {
		t.Fatalf("upsert Jira config: %v", err)
	}
	gotConfig, err := store.GetConfigForWorkspace(ctx, "ws-1")
	if err != nil || gotConfig == nil || gotConfig.SiteURL != config.SiteURL {
		t.Fatalf("get Jira config: config=%+v err=%v", gotConfig, err)
	}
	if err := store.UpdateAuthHealthForWorkspace(ctx, "ws-1", true, "", time.Now().UTC()); err != nil {
		t.Fatalf("update Jira auth health: %v", err)
	}

	watch := &IssueWatch{
		WorkspaceID:       "ws-1",
		WorkflowID:        "workflow-1",
		WorkflowStepID:    "step-1",
		JQL:               "project = ENG",
		AgentProfileID:    "agent-1",
		ExecutorProfileID: "executor-1",
		Enabled:           true,
	}
	if err := store.CreateIssueWatch(ctx, watch); err != nil {
		t.Fatalf("create Jira issue watch: %v", err)
	}
	gotWatch, err := store.GetIssueWatch(ctx, watch.ID)
	if err != nil || gotWatch == nil || gotWatch.JQL != watch.JQL {
		t.Fatalf("get Jira issue watch: watch=%+v err=%v", gotWatch, err)
	}
	if enabled, err := store.ListEnabledIssueWatches(ctx); err != nil || len(enabled) != 1 {
		t.Fatalf("list enabled Jira issue watches: watches=%d err=%v", len(enabled), err)
	}
	if _, err := database.Exec(`CREATE TABLE IF NOT EXISTS tasks (id TEXT PRIMARY KEY)`); err != nil {
		t.Fatalf("create tasks fixture: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO tasks (id) VALUES ($1)`, "task-1"); err != nil {
		t.Fatalf("seed task: %v", err)
	}

	reserved, err := store.ReserveIssueWatchTask(ctx, watch.ID, "ENG-123", "https://jira.example.com/browse/ENG-123")
	if err != nil || !reserved {
		t.Fatalf("reserve Jira issue: reserved=%v err=%v", reserved, err)
	}
	reserved, err = store.ReserveIssueWatchTask(ctx, watch.ID, "ENG-123", "https://jira.example.com/browse/ENG-123")
	if err != nil || reserved {
		t.Fatalf("duplicate Jira issue reservation: reserved=%v err=%v", reserved, err)
	}
	if err := store.AssignIssueWatchTaskID(ctx, watch.ID, "ENG-123", "task-1"); err != nil {
		t.Fatalf("assign Jira issue task: %v", err)
	}
	seen, err := store.ListSeenIssueKeys(ctx, watch.ID)
	if err != nil || len(seen) != 1 {
		t.Fatalf("list Jira seen issues: seen=%d err=%v", len(seen), err)
	}
}

func TestPostgresTeamManagedSchemaUpgradeAndReplay(t *testing.T) {
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))

	store, err := NewStore(database, database)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()

	if err := store.UpsertConfigForWorkspace(ctx, "legacy", &JiraConfig{SiteURL: "https://jira.example", AuthMethod: AuthMethodAPIToken}); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("ALTER TABLE jira_configs DROP COLUMN team_managed"); err != nil {
		t.Fatal(err)
	}
	store, err = NewStore(database, database)
	if err != nil {
		t.Fatal(err)
	}
	protected, err := store.GetConfigForWorkspace(ctx, "legacy")
	if err != nil || protected == nil || protected.TeamManaged {
		t.Fatalf("legacy authority: %+v, %v", protected, err)
	}
	if _, err := database.Exec("UPDATE jira_configs SET team_managed = TRUE"); err != nil {
		t.Fatal(err)
	}
	store, err = NewStore(database, database)
	if err != nil {
		t.Fatal(err)
	}
	team, err := store.GetConfigForWorkspace(ctx, "legacy")
	if err != nil || team == nil || !team.TeamManaged {
		t.Fatalf("replayed authority: %+v, %v", team, err)
	}
}
