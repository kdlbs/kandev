package sqlite

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/constants"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/kandev/kandev/internal/testutil"
)

// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
// @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.8

func TestTransferTaskRepositoryQuiescence(t *testing.T) {
	runRepositoryQuiescenceScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskRepositoryQuiescence(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRepositoryQuiescenceScenario(t, newPostgresRepositoryTransferRepo)
}

type repositoryAdmission struct {
	name   string
	admit  func(t *testing.T, repo *Repository, taskID string)
	settle func(t *testing.T, repo *Repository)
	reason repoerrors.TaskTransferConflictReason
}

func admissionSQL(admit, settle string, args ...interface{}) (func(*testing.T, *Repository, string), func(*testing.T, *Repository)) {
	return func(t *testing.T, repo *Repository, _ string) { mustExecTransferTest(t, repo, admit, args...) },
		func(t *testing.T, repo *Repository) { mustExecTransferTest(t, repo, settle) }
}

func repositoryAdmissions() []repositoryAdmission {
	busy := repoerrors.TaskTransferRepositoryRuntimeBusy
	var admissions []repositoryAdmission
	add := func(name string, reason repoerrors.TaskTransferConflictReason, admit, settle string, args ...interface{}) {
		admission := repositoryAdmission{name: name, reason: reason}
		admission.admit, admission.settle = admissionSQL(admit, settle, args...)
		admissions = append(admissions, admission)
	}
	now := time.Now().UTC()
	for _, state := range []string{"CREATED", "STARTING", "RUNNING"} {
		add("session "+state, busy, `UPDATE task_sessions SET state = '`+state+`' WHERE id = 'session-stopped'`,
			`UPDATE task_sessions SET state = 'COMPLETED' WHERE id = 'session-stopped'`)
	}
	for _, status := range []string{"starting", "ready", "prepared", "failed", "unrecognized"} {
		add("executor "+status, busy, `INSERT INTO executors_running
			(id, session_id, task_id, executor_id, status, created_at, updated_at)
			VALUES ('session-stopped', 'session-stopped', 'task-repository-transfer', 'exec', '`+status+`', ?, ?)`,
			`UPDATE executors_running SET status = 'stopped' WHERE id = 'session-stopped'`, now, now)
	}
	add("environment being created", busy, `UPDATE task_environments SET status = 'creating' WHERE id = 'env-transfer'`,
		`UPDATE task_environments SET status = 'ready' WHERE id = 'env-transfer'`)
	add("environment materializer elected", busy,
		`UPDATE task_environments SET materialization_session_id = 'session-stopped' WHERE id = 'env-transfer'`,
		`UPDATE task_environments SET materialization_session_id = '' WHERE id = 'env-transfer'`)
	add("worktree preparation retained", busy,
		`UPDATE task_environments SET worktree_preparation_root = '/tmp/preparing' WHERE id = 'env-transfer'`,
		`UPDATE task_environments SET worktree_preparation_root = NULL WHERE id = 'env-transfer'`)
	add("environment recovery claimed", repoerrors.TaskTransferCleanupActive, `INSERT INTO task_environment_recovery_claims
		(task_environment_id, owner_task_id, ownership_generation, session_id, operation_id, executor_type, created_at, updated_at)
		VALUES ('env-transfer', 'task-repository-transfer', 1, 'session-stopped', 'op', 'local_pc', ?, ?)`,
		`DELETE FROM task_environment_recovery_claims`, now, now)
	add("recovery operation running without a repository", busy, `INSERT INTO task_environment_recovery_operations
		(task_environment_id, owner_task_id, ownership_generation, session_id, operation_id, attempt_id, kind, revision,
		 runner_instance_id, state, phase, selected_repository_ids_json, started_at, updated_at)
		VALUES ('env-transfer', 'task-repository-transfer', 1, 'session-stopped', 'op', 'attempt', 'recover', 1,
		 'runner', 'running', 'prepare', '["repo-src-local"]', ?, ?)`,
		`UPDATE task_environment_recovery_operations SET state = 'completed'`, now, now)
	add("open turn", busy, `INSERT INTO task_session_turns
		(id, task_session_id, task_id, started_at, created_at, updated_at)
		VALUES ('turn-open', 'session-stopped', 'task-repository-transfer', ?, ?, ?)`,
		`UPDATE task_session_turns SET completed_at = started_at WHERE id = 'turn-open'`, now, now, now)
	for _, state := range []string{"prepared", "accepted", "dispatching"} {
		add("delivery "+state, busy, `INSERT INTO agent_delivery_submissions
			(id, session_id, incarnation_id, harness_generation, owner_generation, payload_hash, payload, state, created_at, updated_at)
			VALUES ('submission', 'session-stopped', 'incarnation', 1, 1, 'hash', 'payload', '`+state+`', ?, ?)`,
			`UPDATE agent_delivery_submissions SET state = 'completed' WHERE id = 'submission'`, now, now)
	}
	add("unresolved delivery recovery", busy, `INSERT INTO session_recovery_blocks
		(id, session_id, incarnation_id, expected_generation, reason, state, created_at, updated_at)
		VALUES ('block', 'session-stopped', 'incarnation', 1, 'interrupted', 'open', ?, ?)`,
		`UPDATE session_recovery_blocks SET state = 'resolved' WHERE id = 'block'`, now, now)
	add("delivery of unknown outcome", busy, `INSERT INTO agent_delivery_submissions
		(id, session_id, incarnation_id, harness_generation, owner_generation, payload_hash, payload, state, created_at, updated_at)
		VALUES ('submission', 'session-stopped', 'incarnation', 1, 1, 'hash', 'payload', 'interrupted_unknown', ?, ?)`,
		`UPDATE agent_delivery_submissions SET state = 'cancelled' WHERE id = 'submission'`, now, now)
	for name, change := range map[string]struct{ parent, columns, values, settle string }{
		"content preservation pending": {"ready", "preservation_state, content_complete", "'pending', FALSE", "preservation_state = 'ready', content_complete = TRUE"},
		"content export queued":        {"ready", "export_state, content_complete", "'queued', FALSE", "export_state = 'complete', content_complete = TRUE"},
		"expired refs not removed":     {"expired", "content_source, source_git_dir", "'git_common', '/source/.git'", "source_git_dir = ''"},
		"expired archive not removed":  {"expired", "content_source, preservation_receipt", "'git_archive', 'receipt'", "preservation_receipt = ''"},
	} {
		add("turn "+name, busy, "", `UPDATE turn_repository_changes SET `+change.settle+` WHERE id = 'change'`)
		admissions[len(admissions)-1].admit = func(t *testing.T, repo *Repository, taskID string) {
			mustExecTransferTest(t, repo, `INSERT INTO task_session_turns
				(id, task_session_id, task_id, started_at, completed_at, created_at, updated_at)
				VALUES ('turn-done', 'session-stopped', ?, ?, ?, ?, ?)`, taskID, now, now, now, now)
			mustExecTransferTest(t, repo, `INSERT INTO turn_change_sets
				(id, task_id, session_id, turn_id, task_environment_id, availability, created_at, updated_at)
				VALUES ('changes', ?, 'session-stopped', 'turn-done', 'env-transfer', ?, ?, ?)`, taskID, change.parent, now, now)
			mustExecTransferTest(t, repo, `INSERT INTO turn_repository_changes
				(id, change_set_id, checkout_id, repository_id, availability, created_at, updated_at, `+change.columns+`)
				VALUES ('change', 'changes', 'checkout', 'repo-src-local', 'ready', ?, ?, `+change.values+`)`, now, now)
		}
	}
	add("background workload without a run", busy, `INSERT INTO task_session_background_work (id, task_id, session_id, state)
		VALUES ('work', 'task-repository-transfer', 'session-stopped', 'unknown')`,
		`UPDATE task_session_background_work SET state = 'completed' WHERE id = 'work'`)
	add("runtime being created", busy, `INSERT INTO task_runtime_creations (id, task_id, session_id, expires_at)
		VALUES ('creation', 'task-repository-transfer', 'session-stopped', ?)`,
		`UPDATE task_runtime_creations SET expires_at = 1 WHERE id = 'creation'`, now.Add(time.Hour).Unix())
	for _, state := range []string{"registered", "waiting", "ready", "dispatching", "expired"} {
		add("workflow wait "+state, busy, `INSERT INTO workflow_waits (wait_id, task_id, workspace_id, session_id,
			session_incarnation_id, kind, source_ref, operation_id, payload_digest, yield_turn_id, state, deadline,
			next_attempt_at, created_at, updated_at)
			VALUES ('wait', 'task-repository-transfer', 'ws-source', 'session-stopped', 'incarnation', 'ci', 'source',
			 'op', 'digest', 'turn', '`+state+`', ?, ?, ?, ?)`,
			`UPDATE workflow_waits SET state = 'dispatched' WHERE wait_id = 'wait'`, now, now, now, now)
	}
	add("review running", busy, `INSERT INTO task_review_runs (id, task_id, session_id, status, created_at)
		VALUES ('review-live', 'task-repository-transfer', 'session-stopped', 'running', ?)`,
		`UPDATE task_review_runs SET status = 'cancelled' WHERE id = 'review-live'`, now)
	add("background run in progress", busy, `INSERT INTO task_session_background_runs (id, workload_id, session_id, state)
		VALUES ('run', 'work', 'session-stopped', 'running')`,
		`UPDATE task_session_background_runs SET state = 'completed' WHERE id = 'run'`)
	add("queued message", busy, `INSERT INTO queued_messages (id, session_id, task_id)
		VALUES ('queued', 'session-stopped', 'task-repository-transfer')`, `DELETE FROM queued_messages`)
	for name, run := range map[string]string{
		"start owned by an automation":        `'triggered', '', ''`,
		"continuation by an automation":       `'triggered', 'task-repository-transfer', ''`,
		"retryable continuation of a session": `'task_created', 'task-repository-transfer', 'group'`,
	} {
		admissions = append(admissions, repositoryAdmission{
			name: name, reason: busy,
			admit: func(t *testing.T, repo *Repository, taskID string) {
				mustExecTransferTest(t, repo, `CREATE TABLE automation_runs (id TEXT PRIMARY KEY, status TEXT NOT NULL, task_id TEXT, retry_group_id TEXT NOT NULL)`)
				mustExecTransferTest(t, repo, `INSERT INTO automation_runs (id, status, task_id, retry_group_id) VALUES ('run-1', `+run+`)`)
				mustExecTransferTest(t, repo, `UPDATE tasks SET metadata = '{"automation_start_owned":"run-1"}' WHERE id = ?`, taskID)
			},
			// The marker outlives a run that has ended.
			settle: func(t *testing.T, repo *Repository) {
				mustExecTransferTest(t, repo, `UPDATE automation_runs SET status = 'succeeded'`)
			},
		})
	}
	add("deferred launch", busy, `UPDATE tasks SET metadata = '{"deferred_launch":{"prompt":"later"}}' WHERE id = 'task-repository-transfer'`,
		`UPDATE tasks SET metadata = '{}' WHERE id = 'task-repository-transfer'`)
	for _, table := range []string{
		"github_issue_watch_tasks", "github_review_pr_tasks", "gitlab_issue_watch_tasks", "gitlab_review_mr_tasks",
		"jira_issue_watch_tasks", "linear_issue_watch_tasks", "sentry_issue_watch_tasks",
		"automation_pr_continuations",
	} {
		admissions = append(admissions, repositoryAdmission{
			name: "owned by a watch in " + table, reason: repoerrors.TaskTransferWorkspaceRelationUnmapped,
			admit: func(t *testing.T, repo *Repository, taskID string) {
				mustExecTransferTest(t, repo, `CREATE TABLE `+table+` (id TEXT PRIMARY KEY, task_id TEXT NOT NULL)`)
				mustExecTransferTest(t, repo, `INSERT INTO `+table+` (id, task_id) VALUES ('watched', ?)`, taskID)
			},
			settle: func(t *testing.T, repo *Repository) { mustExecTransferTest(t, repo, `DELETE FROM `+table) },
		})
	}
	return admissions
}

// runRepositoryQuiescenceScenario admits work after preflight, without touching
// the request's source predicate. The same key stays usable and commits once
// the work settles.
func runRepositoryQuiescenceScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	for _, tc := range repositoryAdmissions() {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			mustExecTransferTest(t, fixture.repo, `CREATE TABLE IF NOT EXISTS queued_messages
				(id TEXT PRIMARY KEY, session_id TEXT NOT NULL, task_id TEXT NOT NULL)`)
			command := fixture.command(t, "repository-quiescence", forwardRepositoryMapping())
			command.DurableRejection = true
			before := fixture.bindings(t)
			tc.admit(t, fixture.repo, fixture.task.ID)

			_, err := fixture.repo.TransferTask(ctx, command)
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != tc.reason {
				t.Fatalf("TransferTask with admitted work = %v (reason %q), want %q", err, reason, tc.reason)
			}
			fixture.assertUnmoved(t, before)
			// Work settles by itself, so its refusal leaves the operation retryable.
			// Someone has to resolve a relation first, which ends the operation.
			audit := "conflict"
			if tc.reason == repoerrors.TaskTransferWorkspaceRelationUnmapped {
				audit = "failed"
			}
			if results := repositoryTransferAuditResults(t, fixture.repo, command.IdempotencyKey); strings.Join(results, ",") != audit {
				t.Fatalf("audit = %v, want one %s row", results, audit)
			}

			tc.settle(t, fixture.repo)
			if audit == "failed" {
				command.IdempotencyKey += "-resolved"
			}
			command.RepositoryProof = fixture.proof(t, "ws-destination", forwardRepositoryMapping())
			if _, err := fixture.repo.TransferTask(ctx, command); err != nil {
				t.Fatalf("transfer after the work settled: %v", err)
			}
			if fixture.placement(t) != "ws-destination" {
				t.Fatal("settled task did not move")
			}
		})
	}
}

func (f *repositoryTransferFixture) assertUnmoved(t *testing.T, before map[string]string) {
	t.Helper()
	if f.placement(t) != "ws-source" {
		t.Fatal("rejected transfer changed task placement")
	}
	identity := map[string]string{}
	for _, repositoryID := range before {
		identity[repositoryID] = repositoryID
	}
	assertRepositoryBindingsMapped(t, before, f.bindings(t), identity)
}

func TestTransferTaskRepositoryUnsupportedRuntimeIsTerminal(t *testing.T) {
	runRepositoryUnsupportedRuntimeScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferTaskRepositoryUnsupportedRuntimeIsTerminal(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRepositoryUnsupportedRuntimeScenario(t, newPostgresRepositoryTransferRepo)
}

func runRepositoryUnsupportedRuntimeScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		prepare func(*testing.T, *repositoryTransferFixture, *models.TaskTransferCommand)
	}{
		{"remote executor", func(t *testing.T, f *repositoryTransferFixture, command *models.TaskTransferCommand) {
			mustExecTransferTest(t, f.repo, `UPDATE task_environments SET executor_type = 'ssh' WHERE id = 'env-transfer'`)
			command.RepositoryProof = f.proof(t, "ws-destination", forwardRepositoryMapping())
		}},
		{"retained container", func(t *testing.T, f *repositoryTransferFixture, command *models.TaskTransferCommand) {
			mustExecTransferTest(t, f.repo, `UPDATE task_environments SET container_id = 'container' WHERE id = 'env-transfer'`)
			command.RepositoryProof = f.proof(t, "ws-destination", forwardRepositoryMapping())
		}},
		{"stopped conversation without a resume token", func(t *testing.T, f *repositoryTransferFixture, _ *models.TaskTransferCommand) {
			f.stopConversation(t, "profile", "")
		}},
		{"stopped conversation of another agent profile", func(t *testing.T, f *repositoryTransferFixture, _ *models.TaskTransferCommand) {
			f.stopConversation(t, "other-profile", "native-token")
		}},
		{"token of a profile the session no longer runs", func(t *testing.T, f *repositoryTransferFixture, _ *models.TaskTransferCommand) {
			f.stopConversation(t, "profile", "native-token")
			mustExecTransferTest(t, f.repo, `UPDATE task_sessions SET execution_profile_id = 'routed-profile' WHERE id = 'session-stopped'`)
		}},
		{"conversation without its execution record", func(t *testing.T, f *repositoryTransferFixture, _ *models.TaskTransferCommand) {
			f.stopConversation(t, "profile", "")
			mustExecTransferTest(t, f.repo, `DELETE FROM executors_running`)
			mustExecTransferTest(t, f.repo, `UPDATE task_sessions SET metadata = '{"acp":{"session_id":"native-token"}}'
				WHERE id = 'session-stopped'`)
		}},
		{"source-owned storage", func(_ *testing.T, _ *repositoryTransferFixture, command *models.TaskTransferCommand) {
			command.RepositoryProof.Storage = models.TaskTransferStorageUnsupported
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepo(t))
			before := fixture.bindings(t)
			command := fixture.command(t, "repository-unsupported-runtime", forwardRepositoryMapping())
			command.DurableRejection = true
			tc.prepare(t, fixture, &command)
			_, err := fixture.repo.TransferTask(context.Background(), command)
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryUnsupported {
				t.Fatalf("TransferTask error = %v, want repository_context_unsupported", err)
			}
			fixture.assertUnmoved(t, before)
			if results := repositoryTransferAuditResults(t, fixture.repo, command.IdempotencyKey); strings.Join(results, ",") != "failed" {
				t.Fatalf("audit = %v, want one failed barrier", results)
			}
		})
	}
}

// Storage evidence is stale as soon as any retained slot changes, even when no
// repository reference does.
func TestTransferTaskRepositoryQuiescenceRejectsStorageChangedAfterPreflight(t *testing.T) {
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	before := fixture.bindings(t)
	command := fixture.command(t, "storage-changed", forwardRepositoryMapping())
	mustExecTransferTest(t, fixture.repo, `UPDATE task_environment_repos SET worktree_source_clone_path = '/other' WHERE id = 'slot-deleted'`)
	_, err := fixture.repo.TransferTask(context.Background(), command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
		t.Fatalf("TransferTask error = %v, want repository_runtime_busy", err)
	}
	fixture.assertUnmoved(t, before)
}

// stopConversation leaves the session waiting after one finished turn, with the
// resume state its last execution recorded.
func (f *repositoryTransferFixture) stopConversation(t *testing.T, executionProfile, token string) {
	t.Helper()
	now := time.Now().UTC()
	mustExecTransferTest(t, f.repo, `UPDATE task_sessions SET state = 'WAITING_FOR_INPUT', agent_profile_id = 'profile' WHERE id = 'session-stopped'`)
	mustExecTransferTest(t, f.repo, `INSERT INTO task_session_turns
		(id, task_session_id, task_id, started_at, completed_at, created_at, updated_at)
		VALUES ('turn-finished', 'session-stopped', ?, ?, ?, ?, ?)`, f.task.ID, now, now, now, now)
	mustExecTransferTest(t, f.repo, `INSERT INTO executors_running
		(id, session_id, task_id, executor_id, execution_profile_id, resume_token, status, created_at, updated_at)
		VALUES ('session-stopped', 'session-stopped', ?, 'exec', ?, ?, 'stopped', ?, ?)`, f.task.ID, executionProfile, token, now, now)
}

func TestTransferTaskRepositoryKeepsResumableConversation(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *repositoryTransferFixture){
		"recorded by the last execution": func(t *testing.T, f *repositoryTransferFixture) { f.stopConversation(t, "profile", "native-token") },
		"waiting before its first turn": func(t *testing.T, f *repositoryTransferFixture) {
			mustExecTransferTest(t, f.repo, `UPDATE task_sessions SET state = 'WAITING_FOR_INPUT' WHERE id = 'session-stopped'`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
			prepare(t, fixture)
			if _, err := fixture.repo.TransferTask(context.Background(),
				fixture.command(t, "resumable", forwardRepositoryMapping())); err != nil {
				t.Fatalf("TransferTask: %v", err)
			}
		})
	}
}

// A runtime prepared for the source must not start once the task has moved, and
// a move must not commit while one is being created.
func TestTransferRepositoryRuntimeCreationAdmission(t *testing.T) {
	runRuntimeCreationAdmissionScenario(t, newRepoForWorkflowSourceTests)
}

func TestPostgresTransferRepositoryRuntimeCreationAdmission(t *testing.T) {
	testutil.PostgresDSNFromEnv(t)
	runRuntimeCreationAdmissionScenario(t, newPostgresRepositoryTransferRepo)
}

func runRuntimeCreationAdmissionScenario(t *testing.T, newRepo func(*testing.T) *Repository) {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepo(t))
	_, release, err := fixture.repo.AdmitRuntimeCreation(ctx, fixture.task.ID, transferRepoSession, "ws-source")
	if err != nil {
		t.Fatalf("AdmitRuntimeCreation: %v", err)
	}
	command := fixture.command(t, "during-creation", forwardRepositoryMapping())
	_, err = fixture.repo.TransferTask(ctx, command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
		t.Fatalf("TransferTask during creation = %v, want repository_runtime_busy", err)
	}
	if err := release(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, err := fixture.repo.TransferTask(ctx, command); err != nil {
		t.Fatalf("TransferTask after creation: %v", err)
	}
	if _, _, err := fixture.repo.AdmitRuntimeCreation(ctx, fixture.task.ID, transferRepoSession, "ws-source"); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("stale AdmitRuntimeCreation error = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
	_, release, err = fixture.repo.AdmitRuntimeCreation(ctx, fixture.task.ID, transferRepoSession, "ws-destination")
	if err != nil {
		t.Fatalf("AdmitRuntimeCreation in the destination: %v", err)
	}
	if err := release(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
}

// Attaching and checking out repositories outside a runtime holds the task too.
func TestTransferRepositoryPlacementReservation(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *repositoryTransferFixture){
		"with repositories": func(*testing.T, *repositoryTransferFixture) {},
		// The last repository can be removed while work on it still runs.
		"after its last repository was removed": func(t *testing.T, f *repositoryTransferFixture) { f.removeRepositories(t) },
	} {
		t.Run(name, func(t *testing.T) { runPlacementReservationScenario(t, prepare) })
	}
}

func runPlacementReservationScenario(t *testing.T, prepare func(*testing.T, *repositoryTransferFixture)) {
	t.Helper()
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	prepare(t, fixture)
	held, release, err := fixture.repo.ReserveTaskPlacement(ctx, fixture.task.ID, "ws-source")
	if err != nil {
		t.Fatalf("ReserveTaskPlacement: %v", err)
	}
	command := fixture.command(t, "during-attachment", forwardRepositoryMapping())
	if len(command.RepositoryProof.Snapshot.References) == 0 {
		command.RepositoryProof = nil
	}
	_, err = fixture.repo.TransferTask(ctx, command)
	if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
		t.Fatalf("TransferTask during attachment = %v, want repository_runtime_busy", err)
	}
	if err := release(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	if held.Err() == nil {
		t.Fatal("the held context outlived its release")
	}
	if _, err := fixture.repo.TransferTask(ctx, command); err != nil {
		t.Fatalf("TransferTask after attachment: %v", err)
	}
	if _, _, err := fixture.repo.ReserveTaskPlacement(ctx, fixture.task.ID, "ws-source"); !errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		t.Fatalf("stale ReserveTaskPlacement error = %v, want ErrTaskRepositoryPlacementChanged", err)
	}
}

// A runtime of a task without repositories has never kept the task in place.
func TestTransferRepositoryFreeTaskWhileItStarts(t *testing.T) {
	ctx := context.Background()
	fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
	fixture.removeRepositories(t)
	_, release, err := fixture.repo.AdmitRuntimeCreation(ctx, fixture.task.ID, "", "ws-source")
	if err != nil {
		t.Fatalf("AdmitRuntimeCreation: %v", err)
	}
	defer func() { _ = release(ctx) }()
	command := fixture.command(t, "during-start", forwardRepositoryMapping())
	command.RepositoryProof = nil
	if _, err := fixture.repo.TransferTask(ctx, command); err != nil {
		t.Fatalf("TransferTask during a start: %v", err)
	}
}

// Preparation can outlast the first lifetime of its reservation. Work whose
// reservation is gone must stop, because the task can move.
func TestTransferRepositoryReservationRenewal(t *testing.T) {
	for name, tc := range map[string]struct {
		row  string
		lost bool
	}{
		"held":    {`INSERT INTO task_runtime_creations (id, task_id, session_id, expires_at) VALUES ('held', 'task', '', ?)`, false},
		"removed": {`DELETE FROM task_runtime_creations WHERE expires_at = ?`, true},
		"expired": {`INSERT INTO task_runtime_creations (id, task_id, session_id, expires_at) VALUES ('held', 'task', '', ? - 7200)`, true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := newRepoForWorkflowSourceTests(t)
			first := time.Now().Add(time.Minute)
			mustExecTransferTest(t, repo, tc.row, first.Unix())
			lost := make(chan struct{})
			stop := repo.renewRuntimeCreation(ctx, "held", 50*time.Millisecond, first, func() { close(lost) })
			defer stop()
			deadline := time.Now().Add(10 * time.Second)
			for renewed := false; !renewed; {
				select {
				case <-lost:
					if !tc.lost {
						t.Fatal("a held reservation was reported lost")
					}
					return
				default:
				}
				if time.Now().After(deadline) {
					t.Fatal("reservation was neither renewed nor reported lost")
				}
				if err := repo.db.Get(&renewed, `SELECT EXISTS (SELECT 1 FROM task_runtime_creations WHERE id = 'held' AND expires_at > ?)`, first.Unix()); err != nil {
					t.Fatal(err)
				}
			}
			if tc.lost {
				t.Fatal("a lost reservation was renewed")
			}
		})
	}
}

// removeRepositories removes every repository reference of the task.
func (f *repositoryTransferFixture) removeRepositories(t *testing.T) {
	t.Helper()
	mustExecTransferTest(t, f.repo, `UPDATE task_sessions SET repository_id = ''`)
	for table := range f.bindings(t) {
		if name, _, _ := strings.Cut(table, "/"); name != "task_sessions" {
			mustExecTransferTest(t, f.repo, `DELETE FROM `+name)
		}
	}
}

// Attachments can be removed between preflight and the move. The changed
// inventory is busy work, not a missing destination repository, even when
// nothing is left to rebind.
func TestTransferTaskRepositoryRefusesInventoryRemovedAfterPreflight(t *testing.T) {
	for name, remove := range map[string]func(*testing.T, *repositoryTransferFixture){
		"all": func(t *testing.T, f *repositoryTransferFixture) { f.removeRepositories(t) },
		"one": func(t *testing.T, f *repositoryTransferFixture) {
			for _, table := range []string{"task_repositories", "github_task_prs", "github_pr_watches", "task_delivery_ledger", "task_review_findings"} {
				mustExecTransferTest(t, f.repo, `DELETE FROM `+table+` WHERE repository_id = ?`, transferRepoSourceGitHub)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newRepositoryTransferFixture(t, newRepoForWorkflowSourceTests(t))
			command := fixture.command(t, "removed-inventory", forwardRepositoryMapping())
			remove(t, fixture)
			_, err := fixture.repo.TransferTask(context.Background(), command)
			if reason, _ := repoerrors.TaskTransferConflictReasonOf(err); reason != repoerrors.TaskTransferRepositoryRuntimeBusy {
				t.Fatalf("TransferTask error = %v, want repository_runtime_busy", err)
			}
		})
	}
}

func TestRuntimeCreationLifetimeIsBounded(t *testing.T) {
	previous := constants.AgentLaunchTimeout
	t.Cleanup(func() { constants.AgentLaunchTimeout = previous })
	constants.AgentLaunchTimeout = math.MaxInt64
	if lifetime := runtimeCreationLifetime(); lifetime <= 0 || lifetime > 48*time.Hour {
		t.Fatalf("runtimeCreationLifetime = %s, want at most 48h", lifetime)
	}
}
