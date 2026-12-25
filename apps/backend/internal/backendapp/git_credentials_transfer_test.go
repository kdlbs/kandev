package backendapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	dbutil "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/gitcredentials"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// transferCredentialResolver runs whileResolving once, between the broker's first
// authorization and the provider's answer.
type transferCredentialResolver struct{ whileResolving func() }

func (*transferCredentialResolver) Supports(string) bool { return true }
func (*transferCredentialResolver) Binding(context.Context, gitcredentials.Scope) (string, error) {
	return "generation", nil
}
func (r *transferCredentialResolver) Resolve(context.Context, gitcredentials.Scope) (gitcredentials.Credential, error) {
	if run := r.whileResolving; run != nil {
		r.whileResolving = nil
		run()
	}
	return gitcredentials.Credential{Username: "x-access-token", Password: "secret", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8
func TestTransferTaskRepositoryCredentialAuthority(t *testing.T) {
	connection, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "transfer.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(connection, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	runTransferCredentialScenario(t, db)
}

func TestPostgresTransferTaskRepositoryCredentialAuthority(t *testing.T) {
	runTransferCredentialScenario(t, testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t)))
}

// runTransferCredentialScenario moves a stopped, resumable conversation. The
// broker and its authorizer are the production ones; only the provider that
// would return a secret is replaced.
func runTransferCredentialScenario(t *testing.T, db *sqlx.DB) {
	t.Helper()
	ctx := context.Background()
	repo, err := sqliterepo.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init task schema: %v", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, side := range []string{"source", "destination"} {
		must(repo.CreateWorkspace(ctx, &taskmodels.Workspace{ID: "ws-" + side, Name: side, OwnerID: "owner"}))
		must(repo.CreateWorkflow(ctx, &taskmodels.Workflow{ID: "wf-" + side, WorkspaceID: "ws-" + side, Name: side}))
		_, err := db.Exec(db.Rebind(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, ?, 'Work', 0)`), "step-"+side, "wf-"+side)
		must(err)
		must(repo.CreateRepository(ctx, &taskmodels.Repository{ID: "repo-" + side, WorkspaceID: "ws-" + side, Name: "acme/widgets",
			SourceType: "provider", Provider: "github", ProviderOwner: "acme", ProviderName: "widgets",
			RemoteURL: "https://github.com/acme/widgets.git"}))
	}
	must(repo.CreateTask(ctx, &taskmodels.Task{ID: "task", WorkspaceID: "ws-source", WorkflowID: "wf-source",
		WorkflowStepID: "step-source", Title: "Transfer", State: v1.TaskStateInProgress}))
	must(repo.CreateTaskRepository(ctx, &taskmodels.TaskRepository{ID: "link", TaskID: "task", RepositoryID: "repo-source", BaseBranch: "main"}))
	must(repo.CreateTaskSession(ctx, &taskmodels.TaskSession{ID: "session", TaskID: "task", IsPrimary: true,
		RepositoryID: "repo-source", State: taskmodels.TaskSessionStateWaitingForInput}))

	signer, err := gitcredentials.NewReissueCapabilitySigner("transfer-test-key")
	must(err)
	resolver := &transferCredentialResolver{}
	broker := gitcredentials.NewBroker(resolver, &githubBrokerScopeAuthorizer{repo: repo})
	broker.SetReissueCapabilitySigner(signer)
	scope := func(side string) gitcredentials.Scope {
		return gitcredentials.Scope{ProviderID: "github", WorkspaceID: "ws-" + side, TaskID: "task", SessionID: "session",
			RepositoryID: "repo-" + side, Host: "github.com", Path: "/acme/widgets.git"}
	}
	redemption := func(side, token string) gitcredentials.Redemption {
		return gitcredentials.Redemption{Lease: token, TaskID: "task", SessionID: "session", RepositoryID: "repo-" + side,
			Host: "github.com", Path: "/acme/widgets.git"}
	}
	lease, capability, err := broker.IssueWithReissueCapability(ctx, scope("source"))
	must(err)
	if _, err := broker.Redeem(ctx, redemption("source", lease.Token)); err != nil {
		t.Fatalf("redeem before the move: %v", err)
	}
	if _, err := broker.Issue(ctx, scope("destination")); err == nil {
		t.Fatal("destination credential was issued before the move")
	}

	task, err := repo.GetTask(ctx, "task")
	must(err)
	snapshot, err := repo.ReadTaskTransferRepositorySnapshot(ctx, "task", "ws-destination")
	must(err)
	command := taskmodels.TaskTransferCommand{TaskID: "task", ExpectedSourceWorkspaceID: "ws-source",
		ExpectedSourceWorkflowID: "wf-source", ExpectedSourceStepID: "step-source", ExpectedTaskUpdatedAt: task.UpdatedAt,
		DestinationWorkspaceID: "ws-destination", DestinationWorkflowID: "wf-destination", DestinationStepID: "step-destination",
		IdempotencyKey: "credential", PreservationPolicy: taskmodels.TaskTransferPreservationPolicyV1,
		Actor:             taskmodels.TaskTransferActor{Kind: taskmodels.TaskTransferActorHuman, ID: "owner"},
		AuthorizedOwnerID: "owner", OwnerPredicateSet: true,
		RepositoryProof: &taskmodels.TaskTransferRepositoryProof{Snapshot: *snapshot,
			Mapping: map[string]string{"repo-source": "repo-destination"}, Storage: taskmodels.TaskTransferStorageReusable}}

	resolver.whileResolving = func() {
		_, err := repo.TransferTask(ctx, command)
		must(err)
	}
	if _, err := broker.Redeem(ctx, redemption("source", lease.Token)); err == nil {
		t.Error("source credential was released by a redemption that the move overtook")
	}
	if _, err := broker.Redeem(ctx, redemption("source", lease.Token)); err == nil {
		t.Error("source lease still redeems after the move")
	}
	if _, err := broker.Issue(ctx, scope("source")); err == nil {
		t.Error("source credential was issued after the move")
	}
	if _, err := broker.Reissue(ctx, gitcredentials.ReissueRequest{Capability: capability.Token, TaskID: "task",
		SessionID: "session", RepositoryID: "repo-source", Host: "github.com", Path: "/acme/widgets.git"}); err == nil {
		t.Error("source capability still reissues after the move")
	}
	destination, err := broker.Issue(ctx, scope("destination"))
	if err != nil {
		t.Fatalf("issue for the destination: %v", err)
	}
	if _, err := broker.Redeem(ctx, redemption("destination", destination.Token)); err != nil {
		t.Fatalf("redeem for the destination: %v", err)
	}
}
