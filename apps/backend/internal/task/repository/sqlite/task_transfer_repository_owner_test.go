package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferTaskRepositoryOwner(t *testing.T) {
	runRepositoryOwnerScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskRepositoryOwner(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRepositoryOwnerScenario(t, newPostgresRepositoryTransferRepo)
}

// runRepositoryOwnerScenario covers owners that have not recorded the task yet.
func runRepositoryOwnerScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	for name, tc := range map[string]struct {
		creator, policy, origin, metadata string
		refused                           bool
	}{
		"github issue watch":      {creator: "github_issue_watches", metadata: `{"issue_watch_id":"creator"}`, refused: true},
		"github review watch":     {creator: "github_review_watches", metadata: `{"review_watch_id":"creator"}`, refused: true},
		"gitlab issue watch":      {creator: "gitlab_issue_watches", metadata: `{"gitlab_issue_watch_id":"creator"}`, refused: true},
		"gitlab review watch":     {creator: "gitlab_review_watches", metadata: `{"gitlab_review_watch_id":"creator"}`, refused: true},
		"jira watch":              {creator: "jira_issue_watches", metadata: `{"jira_issue_watch_id":"creator"}`, refused: true},
		"linear watch":            {creator: "linear_issue_watches", metadata: `{"linear_issue_watch_id":"creator"}`, refused: true},
		"sentry watch":            {creator: "sentry_issue_watches", metadata: `{"sentry_issue_watch_id":"creator"}`, refused: true},
		"per-PR automation":       {creator: transferTableAutomations, policy: "reuse_per_pr", metadata: `{"automation_id":"creator"}`, refused: true},
		"hidden automation run":   {origin: "automation_run", metadata: `{}`, refused: true},
		"deleted watch":           {creator: "jira_issue_watches", metadata: `{"jira_issue_watch_id":"deleted"}`},
		"ordinary automation":     {creator: transferTableAutomations, policy: "new_task", origin: "automation_task", metadata: `{"automation_id":"creator"}`},
		"integration not in use":  {metadata: `{"linear_issue_watch_id":"creator"}`},
		"no metadata of a watch":  {creator: "sentry_issue_watches", metadata: `{"other":"creator"}`},
		"metadata that is absent": {},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			command := fixture.command(t, "repository-owner", forwardRepositoryMapping())
			if tc.creator != "" {
				mustExecTransferTest(t, fixture.repo, `CREATE TABLE `+tc.creator+` (id TEXT PRIMARY KEY, continuation_policy TEXT)`)
				mustExecTransferTest(t, fixture.repo, `INSERT INTO `+tc.creator+` (id, continuation_policy) VALUES ('creator', ?)`, tc.policy)
			}
			mustExecTransferTest(t, fixture.repo, `UPDATE tasks SET origin = ?, metadata = ? WHERE id = ?`,
				tc.origin, tc.metadata, fixture.task.ID)

			_, err := fixture.repo.TransferTask(context.Background(), command)
			reason, _ := repoerrors.TaskTransferConflictReasonOf(err)
			switch {
			case tc.refused && reason != repoerrors.TaskTransferWorkspaceRelationUnmapped:
				t.Fatalf("TransferTask = %v, want %q", err, repoerrors.TaskTransferWorkspaceRelationUnmapped)
			case !tc.refused && err != nil:
				t.Fatalf("TransferTask = %v, want success", err)
			}
		})
	}
}
