package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
)

func TestDeleteWorkspaceDataDeletesOwnedOfficeRows(t *testing.T) {
	repo, db := newWorkspaceDeletionRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedWorkspaceDeletionRows(t, repo, "ws-delete", now)
	seedWorkspaceDeletionRows(t, repo, "ws-keep", now)

	if err := repo.DeleteWorkspaceData(ctx, "ws-delete"); err != nil {
		t.Fatalf("DeleteWorkspaceData: %v", err)
	}

	assertWorkspaceOfficeRows(t, db, "ws-delete", 0)
	assertWorkspaceOfficeRows(t, db, "ws-keep", 1)

	for _, table := range []string{
		"office_agent_memory",
		"office_agent_instructions",
		"office_agent_runtime",
		"runs",
		"run_events",
		"office_run_route_attempts",
		"office_run_skills",
		"office_run_sessions",
		"agent_wakeup_requests",
		"agent_continuation_summaries",
		"office_routine_triggers",
		"office_routine_runs",
		"office_task_labels",
		"office_provider_health",
		"office_workspace_routing",
		"office_workspace_settings",
		"task_workspace_groups",
		"task_workspace_group_members",
		"office_task_tree_holds",
		"office_task_tree_hold_members",
	} {
		assertTableCount(t, db, table, "ws-delete", 0)
		assertTableCount(t, db, table, "ws-keep", 1)
	}
	var deletedRecoveries, keptRecoveries int
	if err := db.Get(&deletedRecoveries,
		`SELECT COUNT(*) FROM office_agent_pause_recoveries WHERE agent_id = ?`,
		"ws-delete-agent"); err != nil {
		t.Fatalf("count deleted pause recoveries: %v", err)
	}
	if err := db.Get(&keptRecoveries,
		`SELECT COUNT(*) FROM office_agent_pause_recoveries WHERE agent_id = ?`,
		"ws-keep-agent"); err != nil {
		t.Fatalf("count kept pause recoveries: %v", err)
	}
	if deletedRecoveries != 0 || keptRecoveries != 1 {
		t.Fatalf("pause recoveries = deleted:%d kept:%d, want 0 and 1",
			deletedRecoveries, keptRecoveries)
	}
}

func TestGetWorkspaceDeletionCounts(t *testing.T) {
	repo, _ := newWorkspaceDeletionRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	seedWorkspaceDeletionRows(t, repo, "ws-delete", now)
	seedWorkspaceDeletionRows(t, repo, "ws-keep", now)

	counts, err := repo.GetWorkspaceDeletionCounts(ctx, "ws-delete")
	if err != nil {
		t.Fatalf("GetWorkspaceDeletionCounts: %v", err)
	}

	if counts.Agents != 1 {
		t.Fatalf("agents = %d, want 1", counts.Agents)
	}
	if counts.Skills != 1 {
		t.Fatalf("skills = %d, want 1", counts.Skills)
	}
}

func newWorkspaceDeletionRepo(t *testing.T) (*sqlite.Repository, *sqlx.DB) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store init: %v", err)
	}
	repo, err := sqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	return repo, db
}

func seedWorkspaceDeletionRows(t *testing.T, repo *sqlite.Repository, workspaceID string, now time.Time) {
	t.Helper()
	agentID := workspaceID + "-agent"
	projectID := workspaceID + "-project"
	routineID := workspaceID + "-routine"
	labelID := workspaceID + "-label"
	runID := workspaceID + "-run"
	groupID := workspaceID + "-group"
	treeHoldID := workspaceID + "-hold"
	taskID := workspaceID + "-task"

	// Office agents now live in agent_profiles (workspace_id != ''). The
	// seed inserts the minimum columns the merged schema requires.
	execRaw(t, repo, `INSERT INTO agent_profiles (
		id, agent_id, name, agent_display_name, model,
		created_at, updated_at,
		workspace_id, role
	) VALUES (?, '', ?, ?, '', ?, ?, ?, 'worker')`, agentID, agentID, agentID, now, now, workspaceID)
	execRaw(t, repo, `INSERT INTO office_skills (id, workspace_id, name, slug, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, workspaceID+"-skill", workspaceID, "Skill "+workspaceID, "skill-"+workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, projectID, workspaceID, "Project "+workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_agent_runtime (agent_id, status, updated_at) VALUES (?, 'running', ?)`, agentID, now)
	execRaw(t, repo, `INSERT INTO office_agent_memory (id, agent_profile_id, layer, key, created_at, updated_at) VALUES (?, ?, 'project', 'note', ?, ?)`, workspaceID+"-memory", agentID, now, now)
	execRaw(t, repo, `INSERT INTO office_agent_instructions (id, agent_profile_id, filename, content, created_at, updated_at) VALUES (?, ?, 'guide.md', 'content', ?, ?)`, workspaceID+"-instruction", agentID, now, now)
	execRaw(t, repo, `INSERT INTO runs (id, agent_profile_id, reason, requested_at) VALUES (?, ?, 'test', ?)`, runID, agentID, now)
	execRaw(t, repo, `INSERT INTO run_events (run_id, seq, event_type, payload, created_at) VALUES (?, 1, 'queued', '{}', ?)`, runID, now)
	execRaw(t, repo, `INSERT INTO office_run_route_attempts (run_id, seq, provider_id, model, tier, outcome, started_at) VALUES (?, 1, 'codex', 'gpt', 'balanced', 'failed', ?)`, runID, now)
	execRaw(t, repo, `INSERT INTO office_run_skills (run_id, skill_id, version, content_hash, materialized_path) VALUES (?, ?, 'v1', 'hash', '/tmp/skill')`, runID, workspaceID+"-skill")
	execRaw(t, repo, `INSERT INTO office_run_sessions (id, workspace_id, agent_profile_id, run_id, attempt, state, created_at) VALUES (?, ?, ?, ?, 1, 'finished', ?)`, workspaceID+"-run-session", workspaceID, agentID, runID, now)
	execRaw(t, repo, `INSERT INTO agent_wakeup_requests (id, agent_profile_id, source, status, requested_at) VALUES (?, ?, 'test', 'queued', ?)`, workspaceID+"-wakeup", agentID, now)
	execRaw(t, repo, `INSERT INTO agent_continuation_summaries (agent_profile_id, scope, content) VALUES (?, 'workspace', 'summary')`, agentID)
	execRaw(t, repo, `INSERT INTO office_agent_pause_recoveries (agent_id, task_id, failed_run_id) VALUES (?, ?, ?)`, agentID, taskID, runID)
	execRaw(t, repo, `INSERT INTO office_cost_events (id, agent_profile_id, project_id, occurred_at, created_at) VALUES (?, ?, ?, ?, ?)`, workspaceID+"-cost", agentID, projectID, now, now)
	execRaw(t, repo, `INSERT INTO office_budget_policies (id, workspace_id, scope_type, scope_id, limit_subcents, period, created_at, updated_at) VALUES (?, ?, 'workspace', ?, 100, 'month', ?, ?)`, workspaceID+"-budget", workspaceID, workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_routines (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, routineID, workspaceID, "Routine "+workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_routine_triggers (id, routine_id, kind, created_at, updated_at) VALUES (?, ?, 'manual', ?, ?)`, workspaceID+"-trigger", routineID, now, now)
	execRaw(t, repo, `INSERT INTO office_routine_runs (id, routine_id, source, created_at) VALUES (?, ?, 'manual', ?)`, workspaceID+"-routine-run", routineID, now)
	execRaw(t, repo, `INSERT INTO office_labels (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, labelID, workspaceID, "Label "+workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_task_labels (task_id, label_id, created_at) VALUES (?, ?, ?)`, taskID, labelID, now)
	execRaw(t, repo, `INSERT INTO office_agent_chats (workspace_id, agent_profile_id, task_id) VALUES (?, ?, ?)`, workspaceID, agentID, taskID)
	execRaw(t, repo, `INSERT INTO task_comments (id, task_id, author_type, author_id, body, created_at) VALUES (?, ?, 'user', 'user', 'hello', ?)`, workspaceID+"-comment", taskID, now)
	execRaw(t, repo, `INSERT INTO office_agent_chat_deliveries (comment_id) VALUES (?)`, workspaceID+"-comment")
	execRaw(t, repo, `INSERT INTO office_agent_chat_message_projects (comment_id, project_id) VALUES (?, ?)`, workspaceID+"-comment", projectID)
	execRaw(t, repo, `INSERT INTO office_channels (id, workspace_id, agent_profile_id, platform, created_at, updated_at) VALUES (?, ?, ?, 'slack', ?, ?)`, workspaceID+"-channel", workspaceID, agentID, now, now)
	execRaw(t, repo, `INSERT INTO office_approvals (id, workspace_id, type, created_at, updated_at) VALUES (?, ?, 'test', ?, ?)`, workspaceID+"-approval", workspaceID, now, now)
	execRaw(t, repo, `INSERT INTO office_activity_log (id, workspace_id, actor_type, actor_id, action, created_at) VALUES (?, ?, 'agent', ?, 'created', ?)`, workspaceID+"-activity", workspaceID, agentID, now)
	execRaw(t, repo, `INSERT INTO office_workspace_pauses (id, workspace_id, reason, created_by, created_by_kind, created_at) VALUES (?, ?, 'test', ?, 'user', ?)`, workspaceID+"-pause", workspaceID, agentID, now)
	execRaw(t, repo, `INSERT INTO office_deferred_assignments (task_id, workspace_id, agent_profile_id, assignment_generation, pause_id, created_at) VALUES (?, ?, ?, 1, ?, ?)`, taskID, workspaceID, agentID, workspaceID+"-pause", now)
	execRaw(t, repo, `INSERT INTO office_onboarding (workspace_id, completed, ceo_agent_id, created_at) VALUES (?, 1, ?, ?)`, workspaceID, agentID, now)
	execRaw(t, repo, `INSERT INTO office_workspace_governance (workspace_id, key, value) VALUES (?, 'require_approval_for_new_agents', 1)`, workspaceID)
	execRaw(t, repo, `INSERT INTO office_workspace_routing (workspace_id, enabled, default_tier, provider_order, provider_profiles, updated_at) VALUES (?, 1, 'balanced', '["codex"]', '{}', ?)`, workspaceID, now)
	execRaw(t, repo, `INSERT INTO office_provider_health (workspace_id, provider_id, scope, scope_value, state, updated_at) VALUES (?, 'codex', 'provider', '', 'degraded', ?)`, workspaceID, now)
	execRaw(t, repo, `INSERT INTO office_workspace_settings (workspace_id, agent_failure_threshold, updated_at) VALUES (?, 3, ?)`, workspaceID, now)
	execRaw(t, repo, `INSERT INTO task_workspace_groups (id, workspace_id, owner_task_id, materialized_kind, created_at, updated_at) VALUES (?, ?, ?, 'local', ?, ?)`, groupID, workspaceID, taskID, now, now)
	execRaw(t, repo, `INSERT INTO task_workspace_group_members (workspace_group_id, task_id, created_at) VALUES (?, ?, ?)`, groupID, taskID, now)
	execRaw(t, repo, `INSERT INTO office_task_tree_holds (id, workspace_id, root_task_id, mode, created_at) VALUES (?, ?, ?, 'manual', ?)`, treeHoldID, workspaceID, taskID, now)
	execRaw(t, repo, `INSERT INTO office_task_tree_hold_members (hold_id, task_id, depth) VALUES (?, ?, 0)`, treeHoldID, taskID)
}

func execRaw(t *testing.T, repo *sqlite.Repository, query string, args ...interface{}) {
	t.Helper()
	if _, err := repo.ExecRaw(context.Background(), query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func assertWorkspaceOfficeRows(t *testing.T, db *sqlx.DB, workspaceID string, want int) {
	t.Helper()
	for _, table := range []string{
		"office_agent_chats",
		"office_agent_chat_deliveries",
		"office_agent_chat_message_projects",
		"task_comments",
		"agent_profiles",
		"office_skills",
		"office_projects",
		"office_cost_events",
		"office_budget_policies",
		"office_routines",
		"office_labels",
		"office_channels",
		"office_approvals",
		"office_activity_log",
		"office_workspace_pauses",
		"office_deferred_assignments",
		"office_onboarding",
		"office_workspace_governance",
	} {
		assertTableCount(t, db, table, workspaceID, want)
	}
}

func assertTableCount(t *testing.T, db *sqlx.DB, table, workspaceID string, want int) {
	t.Helper()
	spec := workspaceDeletionTableSpec(table)
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE "+spec.column+" "+spec.operator+" ?", spec.value(workspaceID)).Scan(&count)
	if err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if count != want {
		t.Fatalf("%s count for %s = %d, want %d", table, workspaceID, count, want)
	}
}

type workspaceDeletionCountSpec struct {
	column   string
	operator string
	value    func(string) interface{}
}

func workspaceDeletionTableSpec(table string) workspaceDeletionCountSpec {
	likeID := func(workspaceID string) interface{} { return workspaceID + "-%" }
	eqWorkspace := func(workspaceID string) interface{} { return workspaceID }
	switch table {
	case "agent_profiles", "office_skills", "office_projects", "office_cost_events",
		"office_budget_policies", "office_routines", "office_labels", "office_channels",
		"office_approvals", "office_activity_log":
		return workspaceDeletionCountSpec{column: "id", operator: "LIKE", value: likeID}
	case "office_agent_memory", "office_agent_instructions", "runs", "agent_wakeup_requests",
		"agent_continuation_summaries":
		return workspaceDeletionCountSpec{column: "agent_profile_id", operator: "LIKE", value: likeID}
	case "office_agent_runtime":
		return workspaceDeletionCountSpec{column: "agent_id", operator: "LIKE", value: likeID}
	case "run_events", "office_run_route_attempts", "office_run_skills":
		return workspaceDeletionCountSpec{column: "run_id", operator: "LIKE", value: likeID}
	case "office_routine_triggers", "office_routine_runs":
		return workspaceDeletionCountSpec{column: "routine_id", operator: "LIKE", value: likeID}
	case "office_agent_chat_deliveries", "office_agent_chat_message_projects":
		return workspaceDeletionCountSpec{column: "comment_id", operator: "LIKE", value: likeID}
	case "office_task_labels", "task_comments":
		return workspaceDeletionCountSpec{column: "task_id", operator: "LIKE", value: likeID}
	case "task_workspace_group_members":
		return workspaceDeletionCountSpec{column: "workspace_group_id", operator: "LIKE", value: likeID}
	case "office_task_tree_hold_members":
		return workspaceDeletionCountSpec{column: "hold_id", operator: "LIKE", value: likeID}
	case "task_workspace_groups":
		return workspaceDeletionCountSpec{column: "id", operator: "LIKE", value: likeID}
	case "office_task_tree_holds":
		return workspaceDeletionCountSpec{column: "id", operator: "LIKE", value: likeID}
	default:
		return workspaceDeletionCountSpec{column: "workspace_id", operator: "=", value: eqWorkspace}
	}
}
