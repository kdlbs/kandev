package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9

func TestTransferTaskRepositoryProviderObservations(t *testing.T) {
	runRepositoryProviderObservationScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskRepositoryProviderObservations(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRepositoryProviderObservationScenario(t, newPostgresRepositoryTransferRepo)
}

// newGitLabTransferFixture adds one GitLab repository, registered in both
// workspaces under the same project ID, with a merge request watch.
func newGitLabTransferFixture(t *testing.T, repo *Repository, destinationPath string) *repositoryTransferFixture {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, repo)
	for _, registration := range []*models.Repository{
		{ID: "repo-src-gitlab", WorkspaceID: "ws-source", ProviderName: "widgets"},
		{ID: "repo-dst-gitlab", WorkspaceID: "ws-destination", ProviderName: destinationPath},
	} {
		registration.Name, registration.SourceType, registration.Provider = "gitlab", "provider", "gitlab"
		registration.ProviderHost, registration.ProviderOwner, registration.ProviderRepoID = "https://gitlab.com", "acme", "42"
		if err := repo.CreateRepository(ctx, registration); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.CreateTaskRepository(ctx, &models.TaskRepository{
		ID: "tr-gitlab", TaskID: fixture.task.ID, RepositoryID: "repo-src-gitlab", BaseBranch: "main", Position: 2}); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`CREATE TABLE gitlab_configs (workspace_id TEXT PRIMARY KEY, host TEXT NOT NULL, last_ok INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE gitlab_mr_watches (id TEXT PRIMARY KEY, task_id TEXT NOT NULL, repository_id TEXT NOT NULL, project_path TEXT NOT NULL)`,
		`INSERT INTO gitlab_configs (workspace_id, host) VALUES ('ws-destination', 'https://gitlab.com')`,
		`INSERT INTO gitlab_mr_watches (id, task_id, repository_id, project_path)
			VALUES ('mr-watch', 'task-repository-transfer', 'repo-src-gitlab', 'acme/widgets')`,
	} {
		mustExecTransferTest(t, repo, statement)
	}
	return fixture
}

func gitLabRepositoryMapping() map[string]string {
	mapping := forwardRepositoryMapping()
	mapping["repo-src-gitlab"] = "repo-dst-gitlab"
	return mapping
}

const (
	automationSwitchColumns = `task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '', auto_fix_enabled BOOLEAN NOT NULL DEFAULT FALSE,
		auto_merge_enabled BOOLEAN NOT NULL DEFAULT FALSE, prompt_on_review_requested BOOLEAN NOT NULL DEFAULT FALSE,
		prompt_on_merged BOOLEAN NOT NULL DEFAULT FALSE, prompt_on_closed BOOLEAN NOT NULL DEFAULT FALSE`
	automationStateColumns = `task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '', pr_number INTEGER NOT NULL,
		auto_fix_attempt_state TEXT NOT NULL DEFAULT 'acknowledged', auto_fix_round_count INTEGER NOT NULL DEFAULT 0,
		last_merge_result TEXT NOT NULL DEFAULT '', last_error TEXT, last_error_kind TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (task_id, repository_id, pr_number)`
)

func TestTransferTaskMovesSettledAutomation(t *testing.T) {
	runSettledAutomationScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskMovesSettledAutomation(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runSettledAutomationScenario(t, newPostgresRepositoryTransferRepo)
}

// Settled automation and a finished recovery follow the task. A row that an
// earlier stay in the destination left behind must not take their key.
func runSettledAutomationScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	fixture := newGitLabTransferFixture(t, newRepo(t), "widgets")
	now := time.Now().UTC()
	for _, statement := range []string{
		`CREATE TABLE github_task_pr_automation_options (` + automationSwitchColumns + `, pr_number INTEGER NOT NULL, updated_at TEXT NOT NULL, PRIMARY KEY (task_id, repository_id, pr_number))`,
		`CREATE TABLE github_task_ci_pr_state (` + automationStateColumns + `)`,
		`CREATE TABLE gitlab_task_mr_automation_options (` + automationSwitchColumns + `, mr_iid INTEGER NOT NULL)`,
		`CREATE TABLE gitlab_task_mr_state (task_id TEXT NOT NULL, repository_id TEXT NOT NULL, project_path TEXT NOT NULL, mr_iid INTEGER NOT NULL)`,
		`ALTER TABLE github_task_prs ADD COLUMN detached_at TIMESTAMP`,
		`INSERT INTO github_task_pr_automation_options (task_id, repository_id, pr_number, updated_at) VALUES
			('task-repository-transfer', 'repo-src-github', 7, 'live'), ('task-repository-transfer', 'repo-dst-github', 7, 'left'), ('task-other', 'repo-src-github', 7, 'live')`,
		`INSERT INTO github_task_ci_pr_state (task_id, repository_id, pr_number, auto_fix_attempt_state, auto_fix_round_count) VALUES
			('task-repository-transfer', 'repo-src-github', 7, 'awaiting_provider_progress', 3), ('task-repository-transfer', 'repo-dst-github', 7, 'queued', 1)`,
		`INSERT INTO github_task_ci_pr_state (task_id, repository_id, pr_number, last_merge_result, auto_fix_round_count) VALUES
			('task-repository-transfer', 'repo-src-github', 8, 'in_flight', 8), ('task-repository-transfer', 'repo-src-github', 9, 'accepted', 9), ('task-other', 'repo-src-github', 8, 'in_flight', 10)`,
		`CREATE TABLE github_task_ci_options (task_id TEXT PRIMARY KEY, auto_merge_enabled BOOLEAN NOT NULL, pr_scope_migrated_at TIMESTAMP, updated_at TIMESTAMP NOT NULL)`,
		`INSERT INTO github_task_ci_options VALUES ('task-repository-transfer', TRUE, NULL, '2026-01-01 00:00:00'), ('task-other', TRUE, NULL, '2026-01-01 00:00:00')`,
		`CREATE TABLE gitlab_task_mr_options (task_id TEXT PRIMARY KEY, automation_revision INTEGER NOT NULL)`,
		`INSERT INTO gitlab_task_mr_options VALUES ('task-repository-transfer', 4), ('task-other', 7)`,
		`INSERT INTO gitlab_task_mr_automation_options (task_id, repository_id, mr_iid) VALUES ('task-repository-transfer', 'repo-src-gitlab', 9)`,
		`INSERT INTO gitlab_task_mr_state VALUES ('task-repository-transfer', 'repo-src-gitlab', 'acme/widgets', 9)`,
	} {
		mustExecTransferTest(t, fixture.repo, statement)
	}
	mustExecTransferTest(t, fixture.repo, `INSERT INTO task_environment_recovery_operations
		(task_environment_id, owner_task_id, ownership_generation, session_id, operation_id, attempt_id, kind, revision,
		 runner_instance_id, state, phase, repository_id, selected_repository_ids_json, started_at, updated_at)
		VALUES ('env-transfer', 'task-repository-transfer', 1, 'session-stopped', 'op', 'attempt', 'recover', 1,
		 'runner', 'failed', 'checking', 'repo-src-local', '["repo-src-local","repo-gone"]', ?, ?)`, now, now)
	if _, err := fixture.repo.TransferTask(context.Background(), fixture.command(t, "settled", gitLabRepositoryMapping())); err != nil {
		t.Fatalf("TransferTask: %v", err)
	}
	for query, want := range map[string]string{
		`SELECT repository_id FROM github_task_pr_automation_options WHERE task_id = 'task-repository-transfer' AND updated_at = 'live'`:                                 "repo-dst-github",
		`SELECT repository_id FROM github_task_pr_automation_options WHERE task_id = 'task-other'`:                                                                       "repo-src-github",
		`SELECT repository_id || '/' || auto_fix_attempt_state || '/' || CAST(auto_fix_round_count AS TEXT) FROM github_task_ci_pr_state WHERE auto_fix_round_count = 3`: "repo-dst-github/awaiting_provider_progress/3",
		`SELECT repository_id FROM github_task_ci_pr_state WHERE auto_fix_round_count = 1`:                                                                               "repo-src-github",
		`SELECT repository_id || '/' || last_merge_result || '/' || last_error_kind FROM github_task_ci_pr_state WHERE auto_fix_round_count = 8 AND last_error <> ''`:    "repo-dst-github/failed/auto_merge",
		`SELECT last_merge_result FROM github_task_ci_pr_state WHERE auto_fix_round_count = 9`:                                                                           "accepted",
		`SELECT last_merge_result FROM github_task_ci_pr_state WHERE auto_fix_round_count = 10`:                                                                          "in_flight",
		`SELECT task_id FROM github_task_ci_options WHERE updated_at > '2026-01-02 00:00:00'`:                                                                            "task-repository-transfer",
		`SELECT task_id FROM github_task_ci_options WHERE pr_scope_migrated_at IS NULL`:                                                                                  "task-other",
		`SELECT task_id FROM gitlab_task_mr_options WHERE automation_revision = 5`:                                                                                       "task-repository-transfer",
		`SELECT task_id FROM gitlab_task_mr_options WHERE automation_revision = 7`:                                                                                       "task-other",
		`SELECT repository_id FROM gitlab_task_mr_automation_options`:                                                                                                    "repo-dst-gitlab",
		`SELECT repository_id FROM gitlab_task_mr_state`:                                                                                                                 "repo-dst-gitlab",
		`SELECT repository_id || selected_repository_ids_json FROM task_environment_recovery_operations`:                                                                 `repo-dst-local["repo-dst-local","repo-gone"]`,
	} {
		var got []string
		if err := fixture.repo.db.Select(&got, query); err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s = %q, want %q", query, got, want)
		}
	}
}

func runRepositoryProviderObservationScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	const connect = `CREATE TABLE github_workspace_connections (workspace_id TEXT PRIMARY KEY, github_host TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'active')`
	const credentialSettings = `CREATE TABLE github_workspace_settings (workspace_id TEXT PRIMARY KEY, task_git_credentials_mode TEXT NOT NULL);
		INSERT INTO github_workspace_settings VALUES ('ws-destination', 'managed')`
	const unattached = `ALTER TABLE github_task_prs ADD COLUMN github_host TEXT NOT NULL DEFAULT 'https://github.com';
		ALTER TABLE github_task_prs ADD COLUMN detached_at TIMESTAMP;
		INSERT INTO github_task_prs (id, workspace_id, task_id, owner, repo, pr_number, github_host)
			VALUES ('pr-unattached', 'ws-source', 'task-repository-transfer', 'other', 'tool', 8, 'https://github.example.com')`
	const (
		task        = "'task-repository-transfer'"
		switches    = `CREATE TABLE github_task_pr_automation_options (` + automationSwitchColumns + `, pr_number INTEGER NOT NULL)`
		attempt     = `CREATE TABLE github_task_ci_pr_state (` + automationStateColumns + `)`
		addSwitches = `INSERT INTO github_task_pr_automation_options (task_id, repository_id, pr_number) VALUES (` + task + `, 'repo-src-github', 7)`
		addAttempt  = `INSERT INTO github_task_ci_pr_state (task_id, pr_number, auto_fix_attempt_state) VALUES (` + task + `, 8, 'queued')`
		samePublic  = `UPDATE github_task_prs SET github_host = 'https://github.com'`
		mrSwitches  = `CREATE TABLE gitlab_task_mr_automation_options (` + automationSwitchColumns + `)`
		approvals   = `CREATE TABLE github_fork_ci_approval_claims (run_id BIGINT NOT NULL, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL, repository_id TEXT NOT NULL, state TEXT NOT NULL)`
		addApproval = `INSERT INTO github_fork_ci_approval_claims VALUES (1, 'ws-source', ` + task + `, 'repo-src-github', 'claimed')`
	)
	retained := repoerrors.TaskTransferRepositoryRecordsRetained
	for _, tc := range []struct {
		name, destinationPath string
		// before runs ahead of preflight, after between preflight and commit.
		before, after []string
		moves         bool
		// refused defaults to repository_mapping_required.
		refused repoerrors.TaskTransferConflictReason
	}{
		{name: "same path and host", destinationPath: "widgets", moves: true},
		{name: "registrations known only by remote URL", destinationPath: "widgets", moves: true, before: []string{
			`UPDATE repositories SET source_type = 'local', provider = '', provider_host = '', provider_owner = '', provider_name = '',
				provider_repo_id = '', remote_url = 'git@gitlab.example.com:acme/widgets.git' WHERE provider = 'gitlab'`,
			`UPDATE gitlab_configs SET host = 'https://gitlab.example.com'`}},
		{name: "remote URL of another project", destinationPath: "widgets", refused: repoerrors.TaskTransferRepositoryUnsupported, before: []string{
			`UPDATE repositories SET source_type = 'local', provider = '', provider_host = '', provider_owner = '', provider_name = '',
				provider_repo_id = '', remote_url = 'git@gitlab.com:acme/other.git' WHERE id = 'repo-dst-gitlab'`}},
		{name: "Git credentials left to the executor after preflight", destinationPath: "widgets",
			before: []string{credentialSettings}, after: []string{`UPDATE github_workspace_settings SET task_git_credentials_mode = 'executor'`}},
		{name: "source credentials changed after preflight", destinationPath: "widgets", moves: true,
			before: []string{credentialSettings}, after: []string{`INSERT INTO github_workspace_settings VALUES ('ws-source', 'executor')`}},
		{name: "automation of a merge request without a repository", destinationPath: "widgets", refused: retained,
			before: []string{mrSwitches, `INSERT INTO gitlab_task_mr_automation_options (task_id, auto_fix_enabled) VALUES (` + task + `, TRUE)`}},
		{name: "automation settings of an unknown shape", destinationPath: "widgets", refused: retained,
			before: []string{`CREATE TABLE gitlab_task_mr_automation_options (task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '')`,
				`INSERT INTO gitlab_task_mr_automation_options (task_id) VALUES (` + task + `)`}},
		{name: "automatic merge turned on after preflight", destinationPath: "widgets", refused: retained,
			before: []string{switches, addSwitches}, after: []string{`UPDATE github_task_pr_automation_options SET auto_merge_enabled = TRUE`}},
		{name: "prompt on close turned on", destinationPath: "widgets", refused: retained,
			before: []string{switches, addSwitches, `UPDATE github_task_pr_automation_options SET prompt_on_closed = TRUE`}},
		{name: "repair of a linked pull request is queued", destinationPath: "widgets", refused: retained,
			before: []string{unattached, attempt, addAttempt, samePublic}},
		{name: "repair of a linked pull request is running", destinationPath: "widgets", refused: retained,
			before: []string{unattached, attempt, addAttempt, samePublic, `UPDATE github_task_ci_pr_state SET auto_fix_attempt_state = 'running'`}},
		{name: "repair state left by an unlinked pull request", destinationPath: "widgets", moves: true,
			before: []string{unattached, attempt, addAttempt, `UPDATE github_task_prs SET detached_at = '2026-12-01' WHERE id = 'pr-unattached'`}},
		{name: "approval of a fork run is in flight", destinationPath: "widgets", refused: retained, before: []string{approvals, addApproval}},
		{name: "approval of a fork run is settled", destinationPath: "widgets", moves: true,
			before: []string{approvals, addApproval, `UPDATE github_fork_ci_approval_claims SET state = 'approved'`}},
		{name: "health check recorded after preflight", destinationPath: "widgets", moves: true,
			after: []string{`UPDATE gitlab_configs SET last_ok = 1`}},
		{name: "project renamed since the watch", destinationPath: "gadgets"},
		{name: "destination has no GitLab connection", destinationPath: "widgets",
			before: []string{`DELETE FROM gitlab_configs`}},
		{name: "destination connects to another GitLab", destinationPath: "widgets",
			before: []string{`UPDATE gitlab_configs SET host = 'https://gitlab.example.com'`}},
		{name: "connection removed after preflight", destinationPath: "widgets",
			after: []string{`DELETE FROM gitlab_configs`}},
		{name: "connection changed after preflight without a watch", destinationPath: "widgets",
			before: []string{`DELETE FROM gitlab_mr_watches`}, after: []string{`UPDATE gitlab_configs SET host = 'https://gitlab.example.com'`}},
		{name: "destination connects to a GitHub Enterprise host", destinationPath: "widgets",
			before: []string{connect, `INSERT INTO github_workspace_connections (workspace_id, github_host) VALUES ('ws-destination', 'github.example.com')`}},
		{name: "destination connects to public GitHub", destinationPath: "widgets", moves: true,
			before: []string{connect, `INSERT INTO github_workspace_connections (workspace_id, github_host) VALUES ('ws-destination', 'github.com')`}},
		{name: "destination connection is suspended", destinationPath: "widgets", before: []string{connect,
			`INSERT INTO github_workspace_connections VALUES ('ws-destination', 'github.com', 'suspended')`}},
		{name: "connection suspended after preflight", destinationPath: "widgets",
			before: []string{connect, `INSERT INTO github_workspace_connections (workspace_id, github_host) VALUES ('ws-destination', 'github.com')`},
			after:  []string{`UPDATE github_workspace_connections SET status = 'suspended'`}},
		{name: "self-hosted project without a record or connection", destinationPath: "widgets",
			before: []string{`DELETE FROM gitlab_mr_watches`, `DELETE FROM gitlab_configs`,
				`UPDATE repositories SET provider_host = 'https://gitlab.example.com' WHERE provider = 'gitlab'`}},
		{name: "self-hosted project without a record", destinationPath: "widgets", moves: true,
			before: []string{`DELETE FROM gitlab_mr_watches`, `UPDATE gitlab_configs SET host = 'https://gitlab.example.com'`,
				`UPDATE repositories SET provider_host = 'https://gitlab.example.com' WHERE provider = 'gitlab'`}},
		{name: "public project without a record or connection", destinationPath: "widgets", moves: true,
			before: []string{`DELETE FROM gitlab_mr_watches`, `DELETE FROM gitlab_configs`}},
		{name: "pull request of an unattached repository on another host", destinationPath: "widgets", before: []string{unattached}},
		{name: "unlinked pull request of an unattached repository", destinationPath: "widgets", moves: true,
			before: []string{unattached, `UPDATE github_task_prs SET detached_at = '2026-12-01' WHERE id = 'pr-unattached'`}},
		{name: "pull request of an unattached repository changed after preflight", destinationPath: "widgets",
			refused: repoerrors.TaskTransferRepositoryRuntimeBusy, before: []string{unattached, `UPDATE github_task_prs SET github_host = 'https://github.com'`},
			after: []string{`UPDATE github_task_prs SET github_host = 'https://github.example.com' WHERE id = 'pr-unattached'`}},
		{name: "pull request of an unattached repository on the connected host", destinationPath: "widgets", moves: true,
			before: []string{unattached, `UPDATE github_task_prs SET github_host = 'https://github.com' WHERE id = 'pr-unattached'`}},
		{name: "pull request in a parent repository", destinationPath: "widgets", moves: true,
			before: []string{`UPDATE github_task_prs SET owner = 'upstream'`, `UPDATE github_pr_watches SET owner = 'upstream'`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newGitLabTransferFixture(t, newRepo(t), tc.destinationPath)
			for _, statement := range tc.before {
				mustExecTransferTest(t, fixture.repo, statement)
			}
			before := fixture.bindings(t)
			command := fixture.command(t, "provider-observation", gitLabRepositoryMapping())
			for _, statement := range tc.after {
				mustExecTransferTest(t, fixture.repo, statement)
			}
			_, err := fixture.repo.TransferTask(context.Background(), command)
			if tc.moves {
				if err != nil {
					t.Fatalf("TransferTask: %v", err)
				}
				return
			}
			want := tc.refused
			if want == "" {
				want = repoerrors.TaskTransferRepositoryMappingRequired
			}
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != want {
				t.Fatalf("TransferTask error = %v, want %s", err, want)
			}
			fixture.assertUnmoved(t, before)
		})
	}
}
