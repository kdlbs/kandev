package sqlite

import (
	"context"
	"testing"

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
	const leftoverState = `CREATE TABLE github_task_ci_pr_state (task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '', pr_number INTEGER NOT NULL);
		INSERT INTO github_task_ci_pr_state (task_id, pr_number) VALUES ('task-repository-transfer', 8)`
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
		{name: "automation of a merge request without a repository", destinationPath: "widgets", refused: repoerrors.TaskTransferRepositoryRecordsRetained,
			before: []string{`CREATE TABLE gitlab_task_mr_automation_options (task_id TEXT NOT NULL, repository_id TEXT NOT NULL DEFAULT '')`,
				`INSERT INTO gitlab_task_mr_automation_options (task_id) VALUES ('task-repository-transfer')`}},
		{name: "automation of a linked pull request", destinationPath: "widgets", refused: repoerrors.TaskTransferRepositoryRecordsRetained,
			before: []string{unattached, leftoverState, `UPDATE github_task_prs SET github_host = 'https://github.com'`}},
		{name: "automation state left by an unlinked pull request", destinationPath: "widgets", moves: true,
			before: []string{unattached, leftoverState, `UPDATE github_task_prs SET detached_at = '2026-12-01' WHERE id = 'pr-unattached'`}},
		{name: "automation state left by a deleted merge request", destinationPath: "widgets", moves: true, before: []string{
			`CREATE TABLE gitlab_task_mrs (id TEXT PRIMARY KEY, task_id TEXT NOT NULL, repository_id TEXT NOT NULL, project_path TEXT NOT NULL, mr_iid INTEGER NOT NULL)`,
			`CREATE TABLE gitlab_task_mr_state (task_id TEXT NOT NULL, repository_id TEXT NOT NULL, project_path TEXT NOT NULL, mr_iid INTEGER NOT NULL)`,
			`INSERT INTO gitlab_task_mr_state VALUES ('task-repository-transfer', 'repo-src-gitlab', 'acme/widgets', 7)`}},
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
