// Package sqlite provides SQLite-based repository implementations.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/startup"
	"github.com/kandev/kandev/internal/task/models"
)

// migrateMessagePayloadStorage adds digest-backed external storage for large
// tool-message payloads (currently shell command stdout/stderr) so
// task_session_messages.metadata stays bounded while preserving lazy,
// integrity-verified detail loading. See externalizeMessagePayload (write
// path) and RehydrateMessagePayload (explicit authorized read path) in
// message_payload.go. task_message_payloads is content-addressed by SHA-256
// digest, so an identical payload referenced by more than one message is
// stored exactly once.
func (r *Repository) migrateMessagePayloadStorage() {
	_ = r.migrate.Apply("task_session_messages.payload_digest", `ALTER TABLE task_session_messages ADD COLUMN payload_digest TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_session_messages.payload_size", `ALTER TABLE task_session_messages ADD COLUMN payload_size INTEGER NOT NULL DEFAULT 0`)
	_ = r.migrate.Apply("idx_messages_payload_digest", `CREATE INDEX IF NOT EXISTS idx_messages_payload_digest ON task_session_messages(payload_digest)`)
	_ = r.migrate.Apply("task_message_payloads.table", fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS task_message_payloads (
			digest TEXT PRIMARY KEY,
			compressed_content %s NOT NULL,
			uncompressed_size INTEGER NOT NULL,
			compressed_size INTEGER NOT NULL,
			created_at TIMESTAMP NOT NULL
		)`, dialect.BlobType(r.db.DriverName())))
}

// migrateExecutorProfiles adds mcp_policy column and drops is_default from executor_profiles.
func (r *Repository) migrateExecutorProfiles() error {
	r.migrate.Apply("executor_profiles.mcp_policy", `ALTER TABLE executor_profiles ADD COLUMN mcp_policy TEXT DEFAULT ''`)
	// Drop is_default column - SQLite doesn't support DROP COLUMN before 3.35.0,
	// so we just ignore the old column if present. New schema omits it.
	return nil
}

// migrateTaskSessions adds new columns to task_sessions.
func (r *Repository) migrateTaskSessions() error {
	r.migrate.Apply("task_sessions.executor_profile_id", `ALTER TABLE task_sessions ADD COLUMN executor_profile_id TEXT DEFAULT ''`)
	// NULL marks a historical row created before per-session state layout
	// pinning existed. New unpinned rows store an explicit empty value, so the
	// two states stay distinguishable across migration replay.
	_ = r.migrate.Apply("task_sessions.state_layout", `ALTER TABLE task_sessions ADD COLUMN state_layout TEXT`)
	return nil
}

// migrateSessionsAddCostColumns backfills the per-session cost/token columns on
// task_sessions. These are otherwise only introduced inside two gated
// CREATE-TABLE statements — the fresh create (a no-op once the table exists) and
// the agent_execution_id-drop rebuild (gated on that column still being present).
// A DB that no longer contains the rebuild trigger columns would never gain the
// cost columns, breaking the office cost subscriber's IncrementTaskSessionUsage
// with "no such column: tokens_in". These additive ALTERs are idempotent — the
// required migration logger tolerates only "duplicate column name" on replay.
func (r *Repository) migrateSessionsAddCostColumns() {
	r.migrate.Apply("task_sessions.cost_subcents", `ALTER TABLE task_sessions ADD COLUMN cost_subcents INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_sessions.tokens_in", `ALTER TABLE task_sessions ADD COLUMN tokens_in INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_sessions.tokens_out", `ALTER TABLE task_sessions ADD COLUMN tokens_out INTEGER NOT NULL DEFAULT 0`)
	// BIGINT, not INTEGER: office_cost_events.tokens_cached_in routinely
	// accumulates well past int4's 2,147,483,647 ceiling over a long-running
	// session (the reported bug measured up to 98,805,109 on one already-
	// completed task). SQLite's INTEGER is 64-bit regardless, but on Postgres
	// INTEGER is int4 - an overflowing session would abort the single
	// multi-column UPDATE in IncrementTaskSessionUsage, silently taking
	// tokens_in/tokens_out/cost_subcents down with it for that session.
	r.migrate.Apply("task_sessions.tokens_cached_in", `ALTER TABLE task_sessions ADD COLUMN tokens_cached_in BIGINT NOT NULL DEFAULT 0`)
}

// runMigrations applies idempotent ALTER TABLE migrations for schema evolution.
//
//nolint:cyclop,funlen,maintidx // Legacy flat list of ~60 independent idempotent migration steps predating startup-step instrumentation; splitting it is out of scope here.
func (r *Repository) runMigrations(ctx context.Context) error {
	// SQLite checks this child key for every session removed by a task cascade.
	if !dialect.IsPostgres(r.db.DriverName()) {
		if _, err := r.db.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_task_step_transitions_session
 ON task_step_transitions(session_id) WHERE session_id IS NOT NULL`); err != nil {
			return fmt.Errorf("index transition session references: %w", err)
		}
	}
	if err := r.ensureExecutorOwnershipSchema(); err != nil {
		return err
	}
	if err := r.migrateAgentDeliverySegmentationColumns(ctx); err != nil {
		return err
	}
	// Existing transition rows have no run identity; new writes capture it
	// from the trusted execution owner when it is available.
	_ = r.migrate.Apply("task_step_transitions.causing_run_id", `ALTER TABLE task_step_transitions ADD COLUMN causing_run_id TEXT`)
	for _, migration := range []struct{ name, query string }{
		{"agent_subscriptions.mode", `ALTER TABLE agent_subscriptions ADD COLUMN mode TEXT NOT NULL DEFAULT 'wait'`},
		{"task_sessions.admitted_execution_grade", `ALTER TABLE task_sessions ADD COLUMN admitted_execution_grade TEXT NOT NULL DEFAULT ''`},
		{"task_sessions.admitted_execution_grade_known", `ALTER TABLE task_sessions ADD COLUMN admitted_execution_grade_known INTEGER NOT NULL DEFAULT 0`},
		{"tasks.execution_grade", `ALTER TABLE tasks ADD COLUMN execution_grade TEXT NOT NULL DEFAULT ''`},
		{"control_server_records.process_id", `ALTER TABLE control_server_records ADD COLUMN process_id INTEGER NOT NULL DEFAULT 0`},
		{"control_server_records.process_group_id", `ALTER TABLE control_server_records ADD COLUMN process_group_id INTEGER NOT NULL DEFAULT 0`},
		{"control_server_records.process_session_id", `ALTER TABLE control_server_records ADD COLUMN process_session_id INTEGER NOT NULL DEFAULT 0`},
		{"control_server_records.process_birth_token", `ALTER TABLE control_server_records ADD COLUMN process_birth_token TEXT NOT NULL DEFAULT ''`},
		{"session_recovery_blocks.delivery_submission_id", `ALTER TABLE session_recovery_blocks ADD COLUMN delivery_submission_id TEXT NOT NULL DEFAULT ''`},
		{"session_recovery_blocks.delivery_stream_id", `ALTER TABLE session_recovery_blocks ADD COLUMN delivery_stream_id TEXT NOT NULL DEFAULT ''`},
		{"session_recovery_blocks.delivery_sequence", `ALTER TABLE session_recovery_blocks ADD COLUMN delivery_sequence BIGINT NOT NULL DEFAULT 0`},
		{"session_recovery_blocks.delivery_turn_id", `ALTER TABLE session_recovery_blocks ADD COLUMN delivery_turn_id TEXT NOT NULL DEFAULT ''`},
		{"session_recovery_blocks.delivery_outcome", `ALTER TABLE session_recovery_blocks ADD COLUMN delivery_outcome TEXT NOT NULL DEFAULT ''`},
		{"session_restore_attempts.checkpoint_json", `ALTER TABLE session_restore_attempts ADD COLUMN checkpoint_json TEXT NOT NULL DEFAULT ''`},
		{"agent_delivery_effects.session_id", `ALTER TABLE agent_delivery_effects ADD COLUMN session_id TEXT NOT NULL DEFAULT ''`},
		{"agent_delivery_effects.incarnation_id", `ALTER TABLE agent_delivery_effects ADD COLUMN incarnation_id TEXT NOT NULL DEFAULT ''`},
		{"agent_delivery_effects.harness_generation", `ALTER TABLE agent_delivery_effects ADD COLUMN harness_generation BIGINT NOT NULL DEFAULT 0`},
		{"agent_delivery_effects.submission_id", `ALTER TABLE agent_delivery_effects ADD COLUMN submission_id TEXT NOT NULL DEFAULT ''`},
		{"agent_delivery_effects.turn_id", `ALTER TABLE agent_delivery_effects ADD COLUMN turn_id TEXT NOT NULL DEFAULT ''`},
		{"agent_delivery_effects.outcome", `ALTER TABLE agent_delivery_effects ADD COLUMN outcome TEXT NOT NULL DEFAULT ''`},
		{"task_session_background_work.capabilities", `ALTER TABLE task_session_background_work ADD COLUMN capabilities TEXT NOT NULL DEFAULT ''`},
		{"task_session_background_work.source_provenance", `ALTER TABLE task_session_background_work ADD COLUMN source_provenance TEXT NOT NULL DEFAULT ''`},
		{"task_session_background_runs.command_wait_json", `ALTER TABLE task_session_background_runs ADD COLUMN command_wait_json TEXT`},
		{"task_session_background_work.command", `ALTER TABLE task_session_background_work ADD COLUMN command TEXT NOT NULL DEFAULT ''`},
		{"task_session_turns.usage_binding_id", `ALTER TABLE task_session_turns ADD COLUMN usage_binding_id TEXT NOT NULL DEFAULT ''`},
		{"task_sessions.usage_execution_binding_id", `ALTER TABLE task_sessions ADD COLUMN usage_execution_binding_id TEXT NOT NULL DEFAULT ''`},
		{"task_usage_events.usage_binding_id", `ALTER TABLE task_usage_events ADD COLUMN usage_binding_id TEXT NOT NULL DEFAULT ''`},
		{"task_usage_events.workflow_step_id", `ALTER TABLE task_usage_events ADD COLUMN workflow_step_id TEXT`},
		{"task_usage_events.workflow_transition_id", `ALTER TABLE task_usage_events ADD COLUMN workflow_transition_id BIGINT`},
		{"task_usage_corrections.step_stamps", `ALTER TABLE task_usage_corrections ADD COLUMN step_stamps TEXT`},
		{"task_step_transitions.to_workspace_id", `ALTER TABLE task_step_transitions ADD COLUMN to_workspace_id TEXT`},
		{"task_step_transitions.to_workflow_name", `ALTER TABLE task_step_transitions ADD COLUMN to_workflow_name TEXT`},
		{"task_step_transitions.to_workflow_step_name", `ALTER TABLE task_step_transitions ADD COLUMN to_workflow_step_name TEXT`},
		{"task_workflow_completions.selected_candidate_id", `ALTER TABLE task_workflow_completions ADD COLUMN selected_candidate_id TEXT NOT NULL DEFAULT ''`},
		{"task_workflow_completions.owner_turn_id", `ALTER TABLE task_workflow_completions ADD COLUMN owner_turn_id TEXT NOT NULL DEFAULT ''`},
		{"task_workflow_completions.cause", `ALTER TABLE task_workflow_completions ADD COLUMN cause TEXT NOT NULL DEFAULT ''`},
		{"workflow_waits.table", workflowWaitSchemaDDL},
		{"workflow_waits.source_label", `ALTER TABLE workflow_waits ADD COLUMN source_label TEXT NOT NULL DEFAULT ''`},
		{"workflow_waits.source_generation", `ALTER TABLE workflow_waits ADD COLUMN source_generation TEXT NOT NULL DEFAULT ''`},
		{"workflow_waits.last_event_at", `ALTER TABLE workflow_waits ADD COLUMN last_event_at TIMESTAMP`},
		{"workflow_waits.restart_evaluations", `ALTER TABLE workflow_waits ADD COLUMN restart_evaluations INTEGER NOT NULL DEFAULT 0`},
		{"workflow_waits.last_probe_at", `ALTER TABLE workflow_waits ADD COLUMN last_probe_at TIMESTAMP`},
		{"workflow_waits.hint_key", `ALTER TABLE workflow_waits ADD COLUMN hint_key TEXT NOT NULL DEFAULT ''`},
		{"workflow_waits.hint_attempts", `ALTER TABLE workflow_waits ADD COLUMN hint_attempts INTEGER NOT NULL DEFAULT 0`},
		{"workflow_waits.hint_at", `ALTER TABLE workflow_waits ADD COLUMN hint_at TIMESTAMP`},
		{"workflow_waits.pending_terminal_refresh", `ALTER TABLE workflow_waits ADD COLUMN pending_terminal_refresh INTEGER NOT NULL DEFAULT 0`},
		{"workflow_review_candidates.table", `CREATE TABLE IF NOT EXISTS workflow_review_candidates (
			candidate_ref TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			workspace_id TEXT NOT NULL,
			workflow_id TEXT NOT NULL DEFAULT '',
			source_step_id TEXT NOT NULL,
			destination_step_id TEXT NOT NULL DEFAULT '',
			source_entry_id BIGINT NOT NULL DEFAULT 0,
			source_session_id TEXT NOT NULL DEFAULT '',
			reviewer_session_id TEXT NOT NULL DEFAULT '',
			request_id TEXT NOT NULL,
			lineage_id TEXT NOT NULL,
			source_signal_id TEXT NOT NULL DEFAULT '',
			generation BIGINT NOT NULL DEFAULT 1,
			evidence_version BIGINT NOT NULL DEFAULT 1,
			review_state TEXT NOT NULL,
			disposition TEXT NOT NULL DEFAULT '',
			input_digest TEXT NOT NULL DEFAULT '',
			input_generation BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		)`},
		{"workflow_review_candidates.input_generation", `ALTER TABLE workflow_review_candidates ADD COLUMN input_generation BIGINT NOT NULL DEFAULT 0`},
		{"workflow_review_input_generations.table", `CREATE TABLE IF NOT EXISTS workflow_review_input_generations (
			task_id TEXT PRIMARY KEY,
			generation BIGINT NOT NULL DEFAULT 0
		)`},
		{"workflow_review_candidates.task", `CREATE INDEX IF NOT EXISTS idx_workflow_review_candidates_task ON workflow_review_candidates(task_id, created_at)`},
		{"workflow_review_candidates.reviewer", `CREATE INDEX IF NOT EXISTS idx_workflow_review_candidates_reviewer ON workflow_review_candidates(task_id, reviewer_session_id, updated_at)`},
		{"workflow_review_findings.table", `CREATE TABLE IF NOT EXISTS workflow_review_findings (
			finding_id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			lineage_id TEXT NOT NULL,
			candidate_ref TEXT NOT NULL,
			request_id TEXT NOT NULL,
			author_session_id TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		)`},
		{"workflow_review_findings.lineage", `CREATE INDEX IF NOT EXISTS idx_workflow_review_findings_lineage ON workflow_review_findings(task_id, lineage_id, status)`},
	} {
		if err := r.migrate.Apply(migration.name, migration.query); err != nil {
			return fmt.Errorf("apply migration %q: %w", migration.name, err)
		}
	}
	if err := r.migrateSessionRecoveryBlockIncidentUniqueness(ctx); err != nil {
		return fmt.Errorf("migrate session recovery block incident uniqueness: %w", err)
	}
	if err := r.migrateWorkspaceProtection(ctx); err != nil {
		return err
	}
	if err := r.dropRetiredAzureDevOpsSchema(); err != nil {
		return err
	}
	if err := r.migrateTaskPriorityToTextPostgres(); err != nil {
		return err
	}
	if err := r.ensureTaskWorkspaceFoldersSchema(); err != nil {
		return err
	}
	if err := r.ensureRepositorySetsSchema(); err != nil {
		return err
	}
	if err := r.ensureTeamAccessSchema(); err != nil {
		return err
	}
	_ = r.migrate.Apply("repository_set_items.base_branch", `ALTER TABLE repository_set_items ADD COLUMN base_branch TEXT NOT NULL DEFAULT ''`)
	if err := r.ensureRepositoryBranchPoliciesSchema(); err != nil {
		return err
	}
	r.migrate.Apply("task_sessions.execution_profile_id", `ALTER TABLE task_sessions ADD COLUMN execution_profile_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_sessions.route_generation", `ALTER TABLE task_sessions ADD COLUMN route_generation INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_sessions.route_state", `ALTER TABLE task_sessions ADD COLUMN route_state TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_sessions.route_reason", `ALTER TABLE task_sessions ADD COLUMN route_reason TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_sessions.downstream_acp_session_id", `ALTER TABLE task_sessions ADD COLUMN downstream_acp_session_id TEXT NOT NULL DEFAULT ''`)
	if err := r.migrate.Apply("session_continuation_snapshots.target_generation", `ALTER TABLE session_continuation_snapshots ADD COLUMN target_generation BIGINT NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if err := r.migrate.Apply("session_continuation_snapshots.submission_id", `ALTER TABLE session_continuation_snapshots ADD COLUMN submission_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := r.migrate.Apply("session_continuation_snapshots.authorized_blocks_json", `ALTER TABLE session_continuation_snapshots ADD COLUMN authorized_blocks_json TEXT NOT NULL DEFAULT 'null'`); err != nil {
		return err
	}
	if err := r.migrate.Apply("harness_session_generations.history_continuation_snapshot_id", `ALTER TABLE harness_session_generations ADD COLUMN history_continuation_snapshot_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	r.migrate.Apply("dynamic_route_states.continuation_json", `ALTER TABLE dynamic_route_states ADD COLUMN continuation_json TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("dynamic_route_states.policy_state_json", `ALTER TABLE dynamic_route_states ADD COLUMN policy_state_json TEXT NOT NULL DEFAULT ''`)
	if err := r.migrate.Apply("dynamic_resource_circuits.failure_count", `ALTER TABLE dynamic_resource_circuits ADD COLUMN failure_count INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if err := r.migrate.Apply("dynamic_route_attempts.selection_ordinal", `ALTER TABLE dynamic_route_attempts ADD COLUMN selection_ordinal BIGINT`); err != nil {
		return err
	}
	if err := r.backfillLegacyActiveDynamicRoutes(); err != nil {
		return err
	}
	if err := r.ensureNativeRouteOwners(ctx); err != nil {
		return err
	}
	r.migrate.Apply("executors_running.execution_profile_id", `ALTER TABLE executors_running ADD COLUMN execution_profile_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("executors_running.last_message_uuid", `ALTER TABLE executors_running ADD COLUMN last_message_uuid TEXT DEFAULT ''`)
	r.migrate.Apply("executors_running.metadata", `ALTER TABLE executors_running ADD COLUMN metadata TEXT DEFAULT '{}'`)
	// local_pid holds a host-local liveness handle (the standalone agentctl
	// control-server PID Kandev spawns) for local/standalone rows. It is kept
	// deliberately separate from the SSH-only `pid` column, which holds an
	// agentctl PID on the *remote* host. See ADR 0025 / issue #1597.
	r.migrate.Apply("executors_running.local_pid", `ALTER TABLE executors_running ADD COLUMN local_pid INTEGER DEFAULT 0`)
	r.migrate.Apply("tasks.is_ephemeral", `ALTER TABLE tasks ADD COLUMN is_ephemeral INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_repositories.checkout_branch", `ALTER TABLE task_repositories ADD COLUMN checkout_branch TEXT DEFAULT ''`)
	if err := r.migrate.Apply("task_workspace_folders.workspace_relative_path", `ALTER TABLE task_workspace_folders ADD COLUMN workspace_relative_path TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	r.migrate.Apply("task_repositories.branch_policy_id", `ALTER TABLE task_repositories ADD COLUMN branch_policy_id TEXT DEFAULT ''`)
	r.migrate.Apply("task_repositories.branch_policy_name", `ALTER TABLE task_repositories ADD COLUMN branch_policy_name TEXT DEFAULT ''`)
	r.migrate.Apply("task_repositories.branch_policy_base_branch", `ALTER TABLE task_repositories ADD COLUMN branch_policy_base_branch TEXT DEFAULT ''`)
	r.migrate.Apply("task_repositories.branch_policy_branch_template", `ALTER TABLE task_repositories ADD COLUMN branch_policy_branch_template TEXT DEFAULT ''`)
	r.migrate.Apply("task_repositories.branch_policy_pull_request_target", `ALTER TABLE task_repositories ADD COLUMN branch_policy_pull_request_target TEXT DEFAULT ''`)
	// Multi-branch support: drop the old UNIQUE(task_id, repository_id) and
	// replace it with UNIQUE(task_id, repository_id, checkout_branch) so the
	// same repo can appear multiple times in a task on different branches.
	if err := r.migrateTaskRepositoriesAllowMultiBranch(); err != nil {
		return err
	}
	// Must run after the task_repositories rebuild above. The rebuild copies an
	// explicit column list and supplies the legacy empty default for this field.
	_ = r.migrate.Apply("task_repositories.workspace_relative_path", `ALTER TABLE task_repositories ADD COLUMN workspace_relative_path TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("tasks.wip_admitted", `ALTER TABLE tasks ADD COLUMN wip_admitted INTEGER NOT NULL DEFAULT 1`)
	r.migrate.Apply("tasks.queued_for_step_id", `ALTER TABLE tasks ADD COLUMN queued_for_step_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("tasks.queued_at", `ALTER TABLE tasks ADD COLUMN queued_at TIMESTAMP`)
	r.migrate.Apply("task_sessions.base_commit_sha", `ALTER TABLE task_sessions ADD COLUMN base_commit_sha TEXT DEFAULT ''`)
	r.migrate.Apply("workspaces.default_config_agent_profile_id", `ALTER TABLE workspaces ADD COLUMN default_config_agent_profile_id TEXT DEFAULT ''`)
	r.migrate.Apply("task_sessions.task_environment_id", `ALTER TABLE task_sessions ADD COLUMN task_environment_id TEXT DEFAULT ''`)
	if err := r.migrateWorkflowSessionBindings(); err != nil {
		return err
	}
	r.migrate.Apply("tasks.parent_id", `ALTER TABLE tasks ADD COLUMN parent_id TEXT DEFAULT ''`)
	r.migrate.Apply("tasks.autopilot_enabled", `ALTER TABLE tasks ADD COLUMN autopilot_enabled INTEGER NOT NULL DEFAULT 0`)
	// Remove FK constraint on workflow_id to allow ephemeral tasks without workflows
	if err := r.migrateTasksRemoveWorkflowFK(); err != nil {
		return err
	}
	// This follows the table rebuild so upgraded databases retain project identity.
	if err := r.migrate.Apply("tasks.agent_project_id", `ALTER TABLE tasks ADD COLUMN agent_project_id TEXT REFERENCES agent_projects(id) ON DELETE RESTRICT`); err != nil {
		return err
	}
	if err := r.migrate.Apply("idx_tasks_agent_project_id", `CREATE INDEX IF NOT EXISTS idx_tasks_agent_project_id ON tasks(agent_project_id)`); err != nil {
		return err
	}
	if err := r.migrate.Apply("idx_tasks_agent_project_coordinator", `CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_agent_project_coordinator ON tasks(agent_project_id) WHERE agent_project_id IS NOT NULL AND parent_id = ''`); err != nil {
		return err
	}
	if err := r.migrate.Apply("tasks.agent_project_tier", `ALTER TABLE tasks ADD COLUMN agent_project_tier TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := r.migrate.Apply("tasks.agent_project_profile_id", `ALTER TABLE tasks ADD COLUMN agent_project_profile_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	// Store task-local fixed-step profile substitutions after the workflow-FK
	// rebuild so legacy databases cannot lose the column during that recreate.
	_ = r.migrate.Apply("tasks.workflow_agent_overrides", `ALTER TABLE tasks ADD COLUMN workflow_agent_overrides TEXT`)
	// Capture eligibility and the pinned profile record share the same
	// post-rebuild placement as the explicit task overrides.
	_ = r.migrate.Apply("tasks.workflow_profile_snapshot", `ALTER TABLE tasks ADD COLUMN workflow_profile_snapshot TEXT`)
	_ = r.migrate.Apply("tasks.workflow_profile_pinning", `ALTER TABLE tasks ADD COLUMN workflow_profile_pinning TEXT`)
	// Must run AFTER migrateTasksRemoveWorkflowFK: that migration recreates
	// tasks from an explicit column list. Adding this column beforehand would
	// have it silently dropped by the recreate on any database still carrying
	// the legacy FK, leaving it absent for the remainder of that boot (the
	// same hazard class as the task_sessions.name comment above).
	_ = r.migrate.Apply("tasks.assignment_generation", `ALTER TABLE tasks ADD COLUMN assignment_generation INTEGER NOT NULL DEFAULT 0`)
	// Must run after migrateTasksRemoveWorkflowFK because that migration
	// recreates tasks from an explicit column list.
	_ = r.migrate.Apply("tasks.initial_workspace_layout", `ALTER TABLE tasks ADD COLUMN initial_workspace_layout TEXT NOT NULL DEFAULT ''`)
	if err := r.dropRetiredSlackIntegration(); err != nil {
		return err
	}
	r.migrate.Apply("idx_tasks_queued_for_step", `CREATE INDEX IF NOT EXISTS idx_tasks_queued_for_step ON tasks(queued_for_step_id, queued_at)`)
	r.migrate.Apply("idx_tasks_updated_at_id", `CREATE INDEX IF NOT EXISTS idx_tasks_updated_at_id ON tasks(updated_at, id)`)
	// Remove deprecated workflow_step_id column from task_sessions
	if err := r.migrateSessionsRemoveWorkflowStepID(); err != nil {
		return err
	}
	// Backfill executors_running from task_sessions and drop the denormalized
	// agent_execution_id / container_id columns. After this migration,
	// executors_running is the single source of truth for "active execution per
	// session" - see persistence.go in the lifecycle package for the new ownership
	// model. Order matters: backfill must run BEFORE the column drop.
	if err := r.backfillExecutorsRunningFromTaskSessions(); err != nil {
		return err
	}
	if err := r.migrateSessionsRemoveAgentExecutionID(); err != nil {
		return err
	}
	// Repair runtime identities on legacy inventory rows so fail-closed
	// selection admission does not permanently block upgraded sessions.
	if err := r.backfillExecutorRunningRuntime(); err != nil {
		return err
	}
	// Must run BEFORE migrateTaskEnvironmentsRemoveAgentExecutionID, which copies task_dir_name into the recreated table.
	r.migrate.Apply("task_environments.task_dir_name", `ALTER TABLE task_environments ADD COLUMN task_dir_name TEXT DEFAULT ''`)
	r.migrate.Apply("task_environments.materialization_session_id", `ALTER TABLE task_environments ADD COLUMN materialization_session_id TEXT DEFAULT ''`)
	r.migrate.Apply("task_environments.container_bootstrap_nonce_secret_id", `ALTER TABLE task_environments ADD COLUMN container_bootstrap_nonce_secret_id TEXT DEFAULT ''`)
	r.migrate.Apply("task_environments.container_control_auth_token_secret_id", `ALTER TABLE task_environments ADD COLUMN container_control_auth_token_secret_id TEXT DEFAULT ''`)
	if err := r.migrate.Apply("task_environments.sprites_token_secret_id", `ALTER TABLE task_environments ADD COLUMN sprites_token_secret_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	r.migrate.Apply("task_environments.ownership_generation", `ALTER TABLE task_environments ADD COLUMN ownership_generation INTEGER NOT NULL DEFAULT 1`)
	if err := r.migrate.Apply("task_environments.worktree_preparation_root", `ALTER TABLE task_environments ADD COLUMN worktree_preparation_root TEXT`); err != nil {
		return err
	}
	if err := r.migrateTaskEnvironmentsRemoveAgentExecutionID(); err != nil {
		return err
	}
	// Must run after the task_environments rebuild above, which copies an
	// explicit column list and supplies the legacy empty default for this field.
	_ = r.migrate.Apply("task_environments.workspace_layout", `ALTER TABLE task_environments ADD COLUMN workspace_layout TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environments.retired_at", `ALTER TABLE task_environments ADD COLUMN retired_at TIMESTAMP`)
	if err := r.migrate.Apply("task_environments.worktree_preparation_root_unique", worktreePreparationRootUniqueIndexSQL); err != nil {
		return err
	}
	if err := r.migrateTaskEnvironmentReposAllowMultiBranch(); err != nil {
		return err
	}
	_ = r.migrate.Apply("task_environment_repos.worktree_branch_owner", `ALTER TABLE task_environment_repos ADD COLUMN worktree_branch_owner TEXT NOT NULL DEFAULT 'unknown'`)
	_ = r.migrate.Apply("task_environment_repos.worktree_integration_ref", `ALTER TABLE task_environment_repos ADD COLUMN worktree_integration_ref TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environment_repos.worktree_recovery_head_sha", `ALTER TABLE task_environment_repos ADD COLUMN worktree_recovery_head_sha TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environment_repos.worktree_source_clone_path", `ALTER TABLE task_environment_repos ADD COLUMN worktree_source_clone_path TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environment_repos.worktree_source_common_dir", `ALTER TABLE task_environment_repos ADD COLUMN worktree_source_common_dir TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environment_repos.worktree_branch_compacted_at", `ALTER TABLE task_environment_repos ADD COLUMN worktree_branch_compacted_at TIMESTAMP`)
	// Must run after the task_environment_repos rebuild above, which copies an
	// explicit column list and supplies the legacy empty default for this field.
	_ = r.migrate.Apply("task_environment_repos.workspace_relative_path", `ALTER TABLE task_environment_repos ADD COLUMN workspace_relative_path TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_environment_repos.worktree_origin", `ALTER TABLE task_environment_repos ADD COLUMN worktree_origin TEXT NOT NULL DEFAULT 'kandev'`)
	if err := r.migrate.Apply("task_detached_worktrees.table", `
		CREATE TABLE IF NOT EXISTS task_detached_worktrees (
			task_id TEXT NOT NULL,
			worktree_path TEXT NOT NULL,
			detached_at TIMESTAMP NOT NULL,
			PRIMARY KEY (task_id, worktree_path),
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)
	`); err != nil {
		return err
	}
	r.migrate.Apply("workflows.sort_order", `ALTER TABLE workflows ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("workflows.agent_profile_id", `ALTER TABLE workflows ADD COLUMN agent_profile_id TEXT DEFAULT ''`)
	r.migrate.Apply("workflows.hidden", `ALTER TABLE workflows ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_sessions.workspace_path", `ALTER TABLE task_sessions ADD COLUMN workspace_path TEXT DEFAULT ''`)
	// User-supplied session tab label. Must run after the
	// migrateSessionsRemoveAgentExecutionID rebuild above — that rebuild
	// recreates task_sessions from an explicit column list and would drop a
	// column added earlier.
	r.migrate.Apply("task_sessions.name", `ALTER TABLE task_sessions ADD COLUMN name TEXT DEFAULT ''`)
	r.migrate.Apply("repositories.copy_files", `ALTER TABLE repositories ADD COLUMN copy_files TEXT DEFAULT ''`)
	r.migrate.Apply("repository_secret_bindings.table", `
		CREATE TABLE IF NOT EXISTS repository_secret_bindings (
			repository_id TEXT NOT NULL,
			key TEXT NOT NULL,
			secret_id TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (repository_id, key),
			FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE
		)`)
	r.migrate.Apply("repository_secret_bindings.index", `
		CREATE INDEX IF NOT EXISTS idx_repository_secret_bindings_repository
		ON repository_secret_bindings(repository_id)`)
	r.migrate.Apply("repositories.remote_url", `ALTER TABLE repositories ADD COLUMN remote_url TEXT DEFAULT ''`)
	r.migrate.Apply("repositories.provider_host", `ALTER TABLE repositories ADD COLUMN provider_host TEXT DEFAULT ''`)
	r.migrate.Apply("repositories.provider_scope", `ALTER TABLE repositories ADD COLUMN provider_scope TEXT DEFAULT ''`)
	r.migrate.Apply("repositories.provider_host.github_backfill", `
		UPDATE repositories
		SET provider_host = 'https://github.com'
		WHERE LOWER(TRIM(provider)) = 'github'
			AND TRIM(COALESCE(provider_host, '')) = ''`)
	if err := r.recordRetiredAzureDevOpsProviderHost(); err != nil {
		return err
	}
	r.migrate.Apply("repositories.worktree_branch_template", `ALTER TABLE repositories ADD COLUMN worktree_branch_template TEXT DEFAULT ''`)
	r.migrate.Apply("repositories.worktree_branch_template.backfill", `
		UPDATE repositories
		SET worktree_branch_template = COALESCE(NULLIF(TRIM(worktree_branch_prefix), ''), 'feature/') || '{title}-{suffix}'
		WHERE TRIM(COALESCE(worktree_branch_template, '')) = ''`)
	r.migrate.Apply("task_plans.implementation_started_at", `ALTER TABLE task_plans ADD COLUMN implementation_started_at TIMESTAMP`)
	r.migrate.Apply("task_plans.implementation_started_session_id", `ALTER TABLE task_plans ADD COLUMN implementation_started_session_id TEXT`)
	r.migrate.Apply("task_plans.implementation_started_by", `ALTER TABLE task_plans ADD COLUMN implementation_started_by TEXT`)
	_ = r.migrate.Apply("task_plans.comments_revision", `ALTER TABLE task_plans ADD COLUMN comments_revision INTEGER NOT NULL DEFAULT 0`)
	if err := r.migrate.Apply("task_plans.write_version", `ALTER TABLE task_plans ADD COLUMN write_version TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := r.backfillTaskPlanWriteVersions(); err != nil {
		return err
	}

	// Authoritative per-message change signal (chat render-perf). SQLite forbids a
	// non-constant default on ADD COLUMN, so the column is added nullable and
	// existing rows are backfilled to created_at; new inserts/updates set it
	// explicitly in CreateMessage/UpdateMessage. The backfill UPDATE is idempotent
	// (WHERE updated_at IS NULL).
	r.migrate.Apply("task_session_messages.updated_at", `ALTER TABLE task_session_messages ADD COLUMN updated_at TIMESTAMP`)
	startup.BeginStep(ctx, startup.StepMessageTimestampsBackfill)
	r.migrate.Apply("task_session_messages.updated_at.backfill", `UPDATE task_session_messages SET updated_at = created_at WHERE updated_at IS NULL`)
	startup.EndStep(ctx, startup.StepMessageTimestampsBackfill)
	r.migrate.Apply("idx_messages_session_updated", `CREATE INDEX IF NOT EXISTS idx_messages_session_updated ON task_session_messages(task_session_id, updated_at)`)

	// task_session_commits gains a uniqueness constraint before its writer
	// starts firing from more than just archive capture (CreateSessionCommit
	// was previously a plain INSERT). Must dedupe existing duplicates first:
	// CREATE UNIQUE INDEX fails on a duplicate pair, and an idempotent migration
	// helper must not classify that data error as an existing schema object, so an unhandled duplicate would
	// silently leave both the index and every future ON CONFLICT missing.
	if err := r.migrateSessionCommitsDedupeAndActivation(); err != nil {
		return err
	}

	// Backfill the per-session cost/token columns. Runs after the gated
	// task_sessions rebuilds above so it repairs legacy DBs whose schema can no
	// longer trigger a rebuild (see migrateSessionsAddCostColumns).
	r.migrateSessionsAddCostColumns()
	// AC-28: widen the three still-INTEGER rollup columns to BIGINT (Postgres
	// only). Must run after migrateSessionsAddCostColumns so a legacy DB has
	// the columns to widen before this ALTERs their type.
	r.migrateTaskSessionsRollupColumnsToBigint()
	r.migrateTaskUsageObservationColumns()

	// Office task extensions - net-new columns on existing main tables.
	// Idempotent ALTERs; main upgrades pick them up at first boot.
	// The transient in-branch columns (requires_approval,
	// execution_policy, execution_state, assignee_agent_profile_id,
	// task_sessions.agent_instance_id) were never on main and are
	// therefore not added or dropped here.
	r.migrate.Apply("tasks.origin", `ALTER TABLE tasks ADD COLUMN origin TEXT DEFAULT 'manual'`)
	r.migrate.Apply("tasks.project_id", `ALTER TABLE tasks ADD COLUMN project_id TEXT DEFAULT ''`)
	r.migrate.Apply("idx_tasks_project_id", `CREATE INDEX IF NOT EXISTS idx_tasks_project_id ON tasks(project_id)`)
	r.migrate.Apply("tasks.labels", `ALTER TABLE tasks ADD COLUMN labels TEXT DEFAULT '[]'`)
	r.migrate.Apply("tasks.identifier", `ALTER TABLE tasks ADD COLUMN identifier TEXT`)
	// Office task-handoffs phase 6 - tag tasks archived as part of a cascade so
	// unarchive can restore exactly the descendants that cascade archived.
	r.migrate.Apply("tasks.archived_by_cascade_id", `ALTER TABLE tasks ADD COLUMN archived_by_cascade_id TEXT DEFAULT ''`)

	// Task create-idempotency (docs/specs/tasks/system-design/external-id-idempotency.md).
	// external_id needs an explicit deterministic collation: SQLite TEXT
	// columns already compare BINARY by default, but an unqualified Postgres
	// column silently inherits the database's default collation, which may be
	// case-insensitive or nondeterministic. The partial unique index syntax
	// (CREATE UNIQUE INDEX ... WHERE ...) is supported identically by both
	// dialects, so it needs no branch.
	if dialect.IsPostgres(r.db.DriverName()) {
		r.migrate.Apply("tasks.external_id", `ALTER TABLE tasks ADD COLUMN external_id TEXT COLLATE "C"`)
	} else {
		r.migrate.Apply("tasks.external_id", `ALTER TABLE tasks ADD COLUMN external_id TEXT COLLATE BINARY`)
	}
	r.migrate.Apply("tasks.external_id_settled_at", `ALTER TABLE tasks ADD COLUMN external_id_settled_at TIMESTAMP`)
	r.migrate.Apply("uniq_tasks_external_id", `CREATE UNIQUE INDEX IF NOT EXISTS uniq_tasks_external_id ON tasks(workspace_id, external_id) WHERE external_id IS NOT NULL`)

	if err := r.migrate.Apply("workspaces.app_preferences", `ALTER TABLE workspaces ADD COLUMN app_preferences TEXT`); err != nil {
		return err
	}

	// Office workspace extensions
	if err := r.migrate.Apply("workspaces.ownership_revision", `ALTER TABLE workspaces ADD COLUMN ownership_revision BIGINT NOT NULL DEFAULT 1`); err != nil {
		return err
	}
	r.migrate.Apply("workspaces.task_prefix", `ALTER TABLE workspaces ADD COLUMN task_prefix TEXT DEFAULT 'KAN'`)
	r.migrate.Apply("workspaces.task_sequence", `ALTER TABLE workspaces ADD COLUMN task_sequence INTEGER DEFAULT 0`)
	r.migrate.Apply("workspaces.office_workflow_id", `ALTER TABLE workspaces ADD COLUMN office_workflow_id TEXT DEFAULT ''`)
	_ = r.migrate.Apply("workspaces.acp_idle_suspension_enabled", `ALTER TABLE workspaces ADD COLUMN acp_idle_suspension_enabled BOOLEAN NOT NULL DEFAULT FALSE`)
	_ = r.migrate.Apply("workspaces.acp_idle_timeout_minutes", `ALTER TABLE workspaces ADD COLUMN acp_idle_timeout_minutes INTEGER NOT NULL DEFAULT 120 CHECK (acp_idle_timeout_minutes > 0)`)
	_ = r.migrate.Apply("executors_running.idle_suspension_state", `ALTER TABLE executors_running ADD COLUMN idle_suspension_state TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("executors_running.idle_suspension_policy_updated_at", `ALTER TABLE executors_running ADD COLUMN idle_suspension_policy_updated_at TIMESTAMP`)

	// Office session cost tracking extensions are declared in
	// initSessionWorktreeSchema's CREATE TABLE (cost_subcents, tokens_in,
	// tokens_cached_in, tokens_out). task_sessions.agent_profile_id existed
	// on main as NOT NULL; migrateSessionsRemoveAgentExecutionID rebuilds the
	// table with the column nullable and the cost columns added.

	r.migrate.Apply("workflows.is_system", `ALTER TABLE workflows ADD COLUMN is_system INTEGER DEFAULT 0`)

	// Phase 2 (ADR-0004) - workflows.style is a UX hint for the frontend
	// ("kanban" | "office" | "custom"). Backend code MUST NOT branch on
	// this value. Idempotent ALTER; default "kanban" preserves the current
	// presentation for existing workflows.
	r.migrate.Apply("workflows.style", `ALTER TABLE workflows ADD COLUMN style TEXT NOT NULL DEFAULT 'kanban'`)

	// Workflow-sync provenance: which system owns the workflow definition
	// ("manual" | "github") and, for synced workflows, the repo-relative
	// file path it was synced from.
	r.migrate.Apply("workflows.source", `ALTER TABLE workflows ADD COLUMN source TEXT NOT NULL DEFAULT 'manual'`)
	r.migrate.Apply("workflows.source_path", `ALTER TABLE workflows ADD COLUMN source_path TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("workflows.prompt", `ALTER TABLE workflows ADD COLUMN prompt TEXT NOT NULL DEFAULT ''`)
	// Fork CI approval is a workflow-scoped opt-in. Existing and new rows keep
	// manual approval until a workspace manager saves the switch on.
	_ = r.migrate.Apply("workflows.auto_approve_fork_ci", `ALTER TABLE workflows ADD COLUMN auto_approve_fork_ci BOOLEAN NOT NULL DEFAULT FALSE`)
	if err := r.ensureImproveKandevWorkflowTemplateUniqueness(); err != nil {
		return err
	}

	// Native code review — indexes for the task_review_* tables. Declared here
	// rather than in initTaskReviewSchema because schema init is a no-op on an
	// existing DB (see AGENTS.md "Schema & migrations").
	r.migrate.Apply("idx_task_review_runs_task", `CREATE INDEX IF NOT EXISTS idx_task_review_runs_task ON task_review_runs(task_id, created_at)`)
	r.migrate.Apply("idx_task_review_findings_run", `CREATE INDEX IF NOT EXISTS idx_task_review_findings_run ON task_review_findings(run_id)`)
	r.migrate.Apply("idx_task_review_findings_task_status", `CREATE INDEX IF NOT EXISTS idx_task_review_findings_task_status ON task_review_findings(task_id, status)`)
	r.migrate.Apply("idx_task_review_findings_anchor", `CREATE INDEX IF NOT EXISTS idx_task_review_findings_anchor ON task_review_findings(task_id, repository_name, file_path)`)

	// entry_id carries the step-transition ledger row identifier of the
	// step-entry action that requested a run_code_review pass
	// (AC-OFFICE-STEP-ENTRY-001.10). The partial unique index is the durable
	// backstop: a redelivery of the same entry must not create a second run
	// row even if a caller races the FindRunByEntryID pre-check. Must run
	// after the ADD COLUMN — see AGENTS.md "Schema & migrations".
	r.migrate.Apply("task_review_runs.entry_id", `ALTER TABLE task_review_runs ADD COLUMN entry_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("idx_task_review_runs_entry_id",
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_task_review_runs_entry_id ON task_review_runs(entry_id) WHERE entry_id != ''`)

	// ADR 0005 Wave F — ensure the runner-projection tables exist so
	// task SELECTs that reference them via correlated subquery don't
	// fail. Required for tests and any environment where the workflow
	// repo hasn't run yet.
	if err := r.ensureRunnerProjectionTables(); err != nil {
		return err
	}
	if err := r.migrate.Apply("workflow_steps.wip_limit", `ALTER TABLE workflow_steps ADD COLUMN wip_limit INTEGER NOT NULL DEFAULT 0`); err != nil {
		return fmt.Errorf("migrate workflow_steps.wip_limit: %w", err)
	}
	if err := r.migrate.Apply("workflow_steps.pull_from_step_id", `ALTER TABLE workflow_steps ADD COLUMN pull_from_step_id TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("migrate workflow_steps.pull_from_step_id: %w", err)
	}
	if err := r.migrate.Apply("workflow_step_participants.provenance", `ALTER TABLE workflow_step_participants ADD COLUMN provenance TEXT NOT NULL DEFAULT 'manual'`); err != nil {
		return fmt.Errorf("migrate workflow_step_participants.provenance: %w", err)
	}
	// Keep the projection table compatible with existing task-only stores.
	// The workflow repository owns this table in production, but task queries
	// can run before that repository initializes its schema in isolated stores.
	_ = r.migrate.Apply("workflow_step_participants.created_at", `
		ALTER TABLE workflow_step_participants
		ADD COLUMN created_at TIMESTAMP NOT NULL DEFAULT '1970-01-01 00:00:00'
	`)
	// Keep the projection table compatible with databases whose workflow
	// repository has not replayed its own migrations yet. These additive
	// migrations are idempotent and preserve the false default for legacy rows.
	r.migrate.Apply("workflow_steps.auto_advance_requires_signal", `ALTER TABLE workflow_steps ADD COLUMN auto_advance_requires_signal INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("workflow_steps.cancel_triggers_turn_complete", `ALTER TABLE workflow_steps ADD COLUMN cancel_triggers_turn_complete INTEGER NOT NULL DEFAULT 0`)
	_ = r.migrate.Apply("workflow_steps.complete_task_on_enter", `ALTER TABLE workflow_steps ADD COLUMN complete_task_on_enter INTEGER NOT NULL DEFAULT 0`)
	if err := r.migrate.Apply("workflow_steps.completion_conditions", `ALTER TABLE workflow_steps ADD COLUMN completion_conditions TEXT`); err != nil {
		return fmt.Errorf("migrate workflow_steps.completion_conditions: %w", err)
	}
	if err := r.migrate.Apply("workflow_steps.early_stop", `ALTER TABLE workflow_steps ADD COLUMN early_stop TEXT`); err != nil {
		return fmt.Errorf("migrate workflow_steps.early_stop: %w", err)
	}
	r.migrate.Apply("workflow_steps.profile_session_start_policy", `ALTER TABLE workflow_steps ADD COLUMN profile_session_start_policy TEXT NOT NULL DEFAULT 'reuse'`)
	_ = r.migrate.Apply("workflow_steps.profile_session_end_policy", `ALTER TABLE workflow_steps ADD COLUMN profile_session_end_policy TEXT NOT NULL DEFAULT 'park'`)
	_ = r.migrate.Apply("workflow_steps.disable_unclassified_fallback", `ALTER TABLE workflow_steps ADD COLUMN disable_unclassified_fallback INTEGER NOT NULL DEFAULT 0`)
	_ = r.migrate.Apply("workflow_steps.session_target", `ALTER TABLE workflow_steps ADD COLUMN session_target TEXT`)
	_ = r.migrate.Apply("workflow_steps.session_target_json_null", `UPDATE workflow_steps SET session_target = NULL WHERE session_target = 'null'`)
	// Kanban task reordering (REQ-TASKS-KANBAN-TASK-REORDERING-001.25). Kept
	// compatible with databases whose workflow repository has not replayed its
	// own migrations yet, same as the columns above.
	_ = r.migrate.Apply("workflow_steps.order_revision", `ALTER TABLE workflow_steps ADD COLUMN order_revision INTEGER NOT NULL DEFAULT 0`)
	// Remove the steps that workflow deletes left behind while workflow_steps
	// had no foreign key (see pruneOrphanWorkflowStepsOnce). Runs after the
	// projection table exists; the workflows table is created by initSchema.
	if err := r.pruneOrphanWorkflowStepsOnce(); err != nil {
		return err
	}

	// Slack-style unread divider: the read cursor a session advances to the
	// latest message id whenever it becomes the visible chat panel. The
	// frontend snapshots the prior value before the advance to position the
	// "New" divider (see models.TaskSession.LastReadMessageID).
	r.migrate.Apply("task_sessions.last_read_message_id", `ALTER TABLE task_sessions ADD COLUMN last_read_message_id TEXT DEFAULT ''`)
	_ = r.migrate.Apply("task_sessions.copilot_managed_plugins_warning_at", `ALTER TABLE task_sessions ADD COLUMN copilot_managed_plugins_warning_at TIMESTAMP`)
	_ = r.migrate.Apply("task_sessions.queue_incarnation_id", `ALTER TABLE task_sessions ADD COLUMN queue_incarnation_id TEXT NOT NULL DEFAULT ''`)
	if err := r.backfillTaskSessionQueueIncarnations(); err != nil {
		return err
	}
	r.migrate.Apply("task_session_turns.execution_profile_id", `ALTER TABLE task_session_turns ADD COLUMN execution_profile_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_session_turns.route_generation", `ALTER TABLE task_session_turns ADD COLUMN route_generation BIGINT NOT NULL DEFAULT 0`)

	// Bounded task-level status projection. Keep this on the replay path as well
	// as the fresh schema path so an existing installation gets the table
	// without a destructive rebuild.
	r.migrate.Apply("task_status_summaries.table", `
		CREATE TABLE IF NOT EXISTS task_status_summaries (
			task_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			revision INTEGER NOT NULL DEFAULT 0,
			summary TEXT NOT NULL DEFAULT '{}',
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`)
	r.migrate.Apply("task_status_summaries.workspace", `
		CREATE INDEX IF NOT EXISTS idx_task_status_summaries_workspace
			ON task_status_summaries(workspace_id)`)
	if err := r.ensureAgentSubscriptionIndexes(); err != nil {
		return err
	}

	if err := r.clearRecoveredAgentErrors(); err != nil {
		return err
	}

	// The execution-aware task_session_subagents schema is created directly by
	// initSubagentContextSchema. The predecessor change that introduced the
	// table is not part of the supported upgrade path, so there is no
	// intermediate-shape rebuild to run here. Only the historical-message
	// backfill belongs in the migration phase.
	r.migrateSubagentContextBackfill(ctx)

	// Durable per-session prompt ordinals. prompt_seq is allocated from a
	// per-session sequence counter inside the create write boundary, so an
	// ordinal survives message deletion and clock corrections. Previously the
	// ordinal was derived from the session's remaining user rows (a correlated
	// count), which renumbered prompts after a delete. SQLite forbids
	// non-constant column defaults, so the column is added with DEFAULT 0 and
	// existing user rows are backfilled with the previously derived ordinal
	// (count of user rows ordered before them by the normalized microsecond
	// key, ties by id); the counter is seeded to each session's backfilled
	// maximum. The backfill predicate (prompt_seq = 0) and ON CONFLICT keep
	// every statement idempotent across replays.
	r.migrate.Apply("task_session_messages.prompt_seq", `ALTER TABLE task_session_messages ADD COLUMN prompt_seq INTEGER NOT NULL DEFAULT 0`)
	r.migrate.Apply("task_session_prompt_seq.table", `
		CREATE TABLE IF NOT EXISTS task_session_prompt_seq (
			task_session_id TEXT PRIMARY KEY,
			last_seq INTEGER NOT NULL
		)`)
	if err := r.migrate.ApplyContext(ctx, "task_session_messages.pending_prompt_seq.index", `CREATE INDEX IF NOT EXISTS idx_messages_pending_prompt_seq
		ON task_session_messages(task_session_id) WHERE author_type = 'user' AND prompt_seq = 0`); err != nil {
		return err
	}
	if err := r.backfillPromptSeq(ctx); err != nil {
		return err
	}

	// Bounded operational payload storage (PR-watch/storage-bounds plan,
	// wave 2): digest-backed external storage for large tool-message
	// payloads (currently shell command stdout/stderr - see
	// externalizeMessagePayload/RehydrateMessagePayload) and a content
	// digest on git snapshots so content-equivalent rows become
	// identifiable via ListDuplicateGitSnapshotCandidates for a later,
	// explicit maintenance pass to prune.
	r.migrateMessagePayloadStorage()
	if err := r.migrateGitSnapshotPackedColumn(); err != nil {
		return err
	}
	if err := r.migrateGitSnapshotContentDigest(); err != nil {
		return err
	}
	if err := r.migrateDetailPackingSchema(); err != nil {
		return err
	}

	// Workflow step display snapshot on plan revisions, same pattern as
	// author_name: the step a task was on when the revision was written.
	// Pre-existing revisions get empty strings, matching the fresh-DB default.
	r.migrate.Apply("task_plan_revisions.workflow_step_id", `ALTER TABLE task_plan_revisions ADD COLUMN workflow_step_id TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_plan_revisions.workflow_step_name", `ALTER TABLE task_plan_revisions ADD COLUMN workflow_step_name TEXT NOT NULL DEFAULT ''`)
	r.migrate.Apply("task_plan_revisions.workflow_step_color", `ALTER TABLE task_plan_revisions ADD COLUMN workflow_step_color TEXT NOT NULL DEFAULT ''`)

	// The allocated marker-bearing position set for a step entry
	// (AC-OFFICE-STEP-ENTRY-DISPATCH-002.4/.9): an ordered, comma-separated
	// list of the positions allocateStepEntryIfPending claimed markers for,
	// computed once at allocation time and never re-derived from the live
	// on_enter declaration. Existing rows (created before this column
	// existed) backfill to '' — deliberately not reconstructed from the
	// current step definition, which may have changed since that entry was
	// allocated.
	_ = r.migrate.Apply("workflow_step_entries.marker_positions", `ALTER TABLE workflow_step_entries ADD COLUMN marker_positions TEXT NOT NULL DEFAULT ''`)

	// One row per SSH executor holding observed reachability — deliberately
	// not columns on executors, which holds user-authored config and a
	// user-controlled status switch. No foreign key: deletion is explicit
	// (DeleteExecutor deletes the row in the same transaction as the soft
	// delete), not a cascade.
	_ = r.migrate.Apply("executor_reachability.table", `
		CREATE TABLE IF NOT EXISTS executor_reachability (
			executor_id          TEXT PRIMARY KEY,
			state                TEXT NOT NULL DEFAULT 'unknown',
			reason               TEXT NOT NULL DEFAULT '',
			message              TEXT NOT NULL DEFAULT '',
			consecutive_failures INTEGER NOT NULL DEFAULT 0,
			host                 TEXT NOT NULL DEFAULT '',
			checked_at           TIMESTAMP,
			last_success_at      TIMESTAMP,
			updated_at           TIMESTAMP NOT NULL
		)`)

	// Exact task command identity shares the task commit boundary. It has no
	// foreign key because retained operation identities must survive task
	// deletion and prevent an old command from being replayed after recovery.
	_ = r.migrate.Apply("exact_task_command_operations.table", `
		CREATE TABLE IF NOT EXISTS exact_task_command_operations (
			operation_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			result_resource_version TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		)`)
	_ = r.migrate.Apply("exact_task_command_operations.task", `
		CREATE INDEX IF NOT EXISTS idx_exact_task_command_operations_task
			ON exact_task_command_operations(workspace_id, task_id, created_at)`)

	// A task has at most one current management claim. Released claims remain
	// as rows with an empty owner so the monotonically increasing generation
	// cannot be reset by a later acquisition. The append-only history is kept
	// separately so human takeover remains inspectable after owner changes.
	_ = r.migrate.Apply("task_management_claims.table", `
		CREATE TABLE IF NOT EXISTS task_management_claims (
			task_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			owner_kind TEXT NOT NULL DEFAULT '' CHECK (owner_kind IN ('', 'plugin', 'human')),
			owner_actor_id TEXT NOT NULL DEFAULT '',
			installation_id TEXT NOT NULL DEFAULT '',
			instance_key TEXT NOT NULL DEFAULT '',
			generation INTEGER NOT NULL DEFAULT 0 CHECK (generation >= 0),
			resource_version TEXT NOT NULL,
			acquired_at TIMESTAMP,
			updated_at TIMESTAMP NOT NULL,
			updated_by_actor TEXT NOT NULL DEFAULT '',
			CHECK ((owner_kind = '' AND owner_actor_id = '' AND installation_id = '' AND instance_key = '' AND acquired_at IS NULL) OR
				(owner_kind = 'plugin' AND owner_actor_id = '' AND installation_id <> '' AND instance_key <> '' AND acquired_at IS NOT NULL) OR
				(owner_kind = 'human' AND owner_actor_id <> '' AND installation_id = '' AND instance_key = '' AND acquired_at IS NOT NULL)),
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`)
	_ = r.migrate.Apply("task_management_claims.workspace", `
		CREATE INDEX IF NOT EXISTS idx_task_management_claims_workspace
			ON task_management_claims(workspace_id, task_id)`)
	_ = r.migrate.Apply("task_management_claim_history.table", `
		CREATE TABLE IF NOT EXISTS task_management_claim_history (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			action TEXT NOT NULL CHECK (action IN ('acquired', 'released', 'transferred', 'human_superseded')),
			previous_owner_kind TEXT NOT NULL DEFAULT '',
			previous_owner_actor_id TEXT NOT NULL DEFAULT '',
			previous_installation_id TEXT NOT NULL DEFAULT '',
			previous_instance_key TEXT NOT NULL DEFAULT '',
			installation_id TEXT NOT NULL DEFAULT '',
			instance_key TEXT NOT NULL DEFAULT '',
			owner_kind TEXT NOT NULL DEFAULT '' CHECK (owner_kind IN ('', 'plugin', 'human')),
			owner_actor_id TEXT NOT NULL DEFAULT '',
			generation INTEGER NOT NULL CHECK (generation >= 0),
			actor_id TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			resource_version TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`)
	_ = r.migrate.Apply("task_management_claim_history.task", `
		CREATE INDEX IF NOT EXISTS idx_task_management_claim_history_task
			ON task_management_claim_history(workspace_id, task_id, created_at, id)`)

	// Task completion criteria remain task-owned and revisioned even when the
	// current set is empty. Criterion evidence is replaced only by exact verify
	// commands; history is append-only and is deleted with its task.
	_ = r.migrate.Apply("task_completion_sets.table", `
		CREATE TABLE IF NOT EXISTS task_completion_sets (
			task_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0),
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`)
	_ = r.migrate.Apply("task_completion_criteria.table", `
		CREATE TABLE IF NOT EXISTS task_completion_criteria (
			task_id TEXT NOT NULL,
			criterion_id TEXT NOT NULL,
			description TEXT NOT NULL,
			criterion_revision BIGINT NOT NULL CHECK (criterion_revision > 0),
			subject_kind TEXT NOT NULL,
			subject_id TEXT NOT NULL,
			verified_revision BIGINT NOT NULL DEFAULT 0,
			evidence_kind TEXT NOT NULL DEFAULT '',
			evidence_id TEXT NOT NULL DEFAULT '',
			evidence_revision TEXT NOT NULL DEFAULT '',
			evidence_summary TEXT NOT NULL DEFAULT '',
			evidence_reference TEXT NOT NULL DEFAULT '',
			verifier_kind TEXT NOT NULL DEFAULT '',
			verifier_id TEXT NOT NULL DEFAULT '',
			verified_at TIMESTAMP,
			PRIMARY KEY (task_id, criterion_id),
			FOREIGN KEY (task_id) REFERENCES task_completion_sets(task_id) ON DELETE CASCADE
		)`)
	_ = r.migrate.Apply("task_completion_gate_history.table", `
		CREATE TABLE IF NOT EXISTS task_completion_gate_history (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			revision BIGINT NOT NULL,
			action TEXT NOT NULL,
			actor_kind TEXT NOT NULL,
			actor_id TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			details TEXT NOT NULL DEFAULT '{}',
			created_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`)
	_ = r.migrate.Apply("task_completion_gate_history.task", `
		CREATE INDEX IF NOT EXISTS idx_task_completion_gate_history_task
			ON task_completion_gate_history(workspace_id, task_id, created_at, id)`)
	// Exact plugin completion commands retain their applied result so a retry
	// after a lost receipt can return the same gate snapshot without replaying a
	// criteria mutation under a stale revision.
	_ = r.migrate.Apply("task_completion_gate_operations.table", `
		CREATE TABLE IF NOT EXISTS task_completion_gate_operations (
			operation_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			action TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			result_json TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		) `)
	_ = r.migrate.Apply("task_completion_gate_operations.task", `
		CREATE INDEX IF NOT EXISTS idx_task_completion_gate_operations_task
			ON task_completion_gate_operations(workspace_id, task_id, created_at)`)

	_ = r.migrate.Apply("tasks.executor_actor_user_id", "ALTER TABLE tasks ADD COLUMN executor_actor_user_id TEXT NOT NULL DEFAULT ''")
	_ = r.migrate.Apply("workflows.created_by_user_id", "ALTER TABLE workflows ADD COLUMN created_by_user_id TEXT NOT NULL DEFAULT ''")

	if err := r.migrateTurnChangeHistorySchema(); err != nil {
		return err
	}

	// A task message send operation is claimed before the first delivery side
	// effect so a caller that lost the response can read the outcome back
	// instead of retrying blind. It carries no foreign key: a retained
	// operation record must outlive the task it named so a late readback still
	// resolves, and a caller must not be able to erase its own history by
	// deleting the target. The delivery-determining request fields are stored
	// verbatim -- there is deliberately no derived digest column.
	_ = r.migrate.Apply("task_message_send_operations.table", `
		CREATE TABLE IF NOT EXISTS task_message_send_operations (
			id TEXT PRIMARY KEY,
			operation_id TEXT NOT NULL,
			sender_task_id TEXT NOT NULL,
			sender_session_id TEXT NOT NULL,
			target_task_id TEXT NOT NULL DEFAULT '',
			target_session_id TEXT NOT NULL DEFAULT '',
			requested_prompt TEXT NOT NULL DEFAULT '',
			requested_delivery_mode TEXT NOT NULL DEFAULT '',
			requested_session_id TEXT NOT NULL DEFAULT '',
			requested_question_id TEXT NOT NULL DEFAULT '',
			requested_workflow_message TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL CHECK (state IN ('pending', 'committed', 'failed')),
			delivery_status TEXT NOT NULL DEFAULT '',
			message_id TEXT NOT NULL DEFAULT '',
			queued_entry_id TEXT NOT NULL DEFAULT '',
			failure_code TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			settled_at TIMESTAMP
		)`)
	// Same explicit deterministic collation rationale as tasks.external_id: an
	// unqualified PostgreSQL TEXT column inherits the database default, which
	// may be case-insensitive or nondeterministic, and two identities differing
	// only in case would then collide. This index is what makes claim-before-
	// delivery authoritative, so a failure to create it must fail startup via
	// the migrate.Err() check below rather than silently leaving concurrent
	// claims for one identity. No WHERE clause is needed here (unlike
	// uniq_tasks_external_id): operation_id is NOT NULL and a send without an
	// identity writes no row at all.
	if dialect.IsPostgres(r.db.DriverName()) {
		_ = r.migrate.Apply("task_message_send_operations.identity", `
			CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_message_send_operations_identity
				ON task_message_send_operations(sender_task_id, sender_session_id, operation_id COLLATE "C")`)
	} else {
		_ = r.migrate.Apply("task_message_send_operations.identity", `
			CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_message_send_operations_identity
				ON task_message_send_operations(sender_task_id, sender_session_id, operation_id COLLATE BINARY)`)
	}
	_ = r.migrate.Apply("task_message_send_operations.requested_workflow_message", `ALTER TABLE task_message_send_operations ADD COLUMN requested_workflow_message TEXT NOT NULL DEFAULT ''`)
	_ = r.migrate.Apply("task_message_send_operations.retention", `
		CREATE INDEX IF NOT EXISTS idx_task_message_send_operations_retention
			ON task_message_send_operations(created_at)`)

	// Delivery refresh resolves snapshots through their environment owner or a
	// task/session binding. Both keys are needed by that correlated lookup, and
	// the environment must lead because each outer snapshot supplies it. Create
	// the index after both legacy session-table rebuilds above so neither
	// rebuild can drop it.
	if err := r.migrate.ApplyContext(ctx, "task_sessions.environment_task_index", `
		CREATE INDEX IF NOT EXISTS idx_task_sessions_environment_task
		ON task_sessions(task_environment_id, task_id)`); err != nil {
		return fmt.Errorf("create task session environment index: %w", err)
	}

	// Checked last so a failure on any required migration above --
	// including this file's own marker_positions column -- fails startup
	// instead of leaving a schema that allocateStepEntryIfPending can't write to.
	if err := r.migrate.Err(); err != nil {
		return fmt.Errorf("required task migration: %w", err)
	}

	if _, err := r.db.ExecContext(ctx, kubernetesEnvironmentSchemaDDL); err != nil {
		return fmt.Errorf("create Kubernetes environment inventory: %w", err)
	}
	if err := r.migrate.ApplyContext(ctx, "task_environment_kubernetes.storage_layout",
		`ALTER TABLE task_environment_kubernetes ADD COLUMN storage_layout TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("migrate Kubernetes environment storage layout: %w", err)
	}
	if err := r.classifyWorkflowProfilePinning(ctx); err != nil {
		return fmt.Errorf("classify workflow profile pinning: %w", err)
	}

	return nil
}

func (r *Repository) ensureAgentSubscriptionIndexes() error {
	indexes := []struct {
		name  string
		query string
	}{
		{
			name:  "idx_agent_subscriptions_active_target",
			query: `CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_subscriptions_active_target ON agent_subscriptions(subscriber_session_id, target_key) WHERE status = 'active'`,
		},
		{
			name:  "idx_agent_subscriptions_active_target_key",
			query: `CREATE INDEX IF NOT EXISTS idx_agent_subscriptions_active_target_key ON agent_subscriptions(workspace_id, target_key, status)`,
		},
		{
			name:  "idx_agent_subscriptions_subscriber_session",
			query: `CREATE INDEX IF NOT EXISTS idx_agent_subscriptions_subscriber_session ON agent_subscriptions(subscriber_session_id, status)`,
		},
		{
			name:  "idx_agent_subscriptions_subscriber_task",
			query: `CREATE INDEX IF NOT EXISTS idx_agent_subscriptions_subscriber_task ON agent_subscriptions(subscriber_task_id, status, created_at)`,
		},
		{
			name:  "idx_agent_subscriptions_target_task",
			query: `CREATE INDEX IF NOT EXISTS idx_agent_subscriptions_target_task ON agent_subscriptions(target_task_id, target_kind, status)`,
		},
		{
			name:  "idx_agent_subscriptions_plugin_installation",
			query: `CREATE INDEX IF NOT EXISTS idx_agent_subscriptions_plugin_installation ON agent_subscriptions(plugin_installation_id, status) WHERE plugin_installation_id != ''`,
		},
	}
	for _, index := range indexes {
		if err := r.migrate.Apply(index.name, index.query); err != nil {
			return fmt.Errorf("apply migration %q: %w", index.name, err)
		}
	}
	return nil
}

func (r *Repository) migrateAgentDeliverySegmentationColumns(ctx context.Context) error {
	for _, column := range agentDeliverySegmentationColumns {
		query := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", column.table, column.column, column.definition)
		if dialect.IsPostgres(r.db.DriverName()) {
			query = fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", column.table, column.column, column.definition)
		}
		name := "agent_delivery_segmentation.column." + column.table + "." + column.column
		if err := r.migrate.ApplyContext(ctx, name, query); err != nil {
			return fmt.Errorf("apply migration %q: %w", name, err)
		}
	}
	return nil
}

// backfillTaskPlanWriteVersions assigns a fresh opaque token to legacy HEAD
// rows. The empty-value predicate makes startup replay and an interrupted
// backfill safe without changing an already assigned version.
func (r *Repository) backfillTaskPlanWriteVersions() error {
	ctx := r.migrationContext()
	rows, err := r.db.QueryxContext(ctx, r.db.Rebind(`
		SELECT id FROM task_plans
		WHERE COALESCE(write_version, '') = ''
	`))
	if err != nil {
		return fmt.Errorf("list plans missing write versions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var planIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scan plan missing write version: %w", err)
		}
		planIDs = append(planIDs, id)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate plans missing write versions: %w", err)
	}
	for _, id := range planIDs {
		if _, err := r.db.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_plans
			SET write_version = ?
			WHERE id = ? AND COALESCE(write_version, '') = ''
		`), uuid.NewString(), id); err != nil {
			return fmt.Errorf("backfill plan write version %s: %w", id, err)
		}
	}
	return nil
}

func (r *Repository) backfillTaskSessionQueueIncarnations() error {
	ctx := r.migrationContext()
	rows, err := r.db.QueryxContext(ctx, `SELECT id FROM task_sessions WHERE queue_incarnation_id = ''`)
	if err != nil {
		return fmt.Errorf("list sessions missing queue incarnation: %w", err)
	}
	var sessionIDs []string
	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan session missing queue incarnation: %w", err)
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close queue incarnation rows: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate sessions missing queue incarnation: %w", err)
	}
	for _, sessionID := range sessionIDs {
		if _, err := r.db.ExecContext(ctx, r.db.Rebind(`
			UPDATE task_sessions
			   SET queue_incarnation_id = ?
			 WHERE id = ? AND queue_incarnation_id = ''
		`), uuid.NewString(), sessionID); err != nil {
			return fmt.Errorf("backfill queue incarnation for session %s: %w", sessionID, err)
		}
	}
	return nil
}

// backfillPromptSeq assigns existing user rows their previously derived
// ordinal (the correlated count over the session's user rows using the same
// normalized-microsecond predicate the create boundary used) and seeds each
// session's sequence counter at its backfilled maximum. Idempotent: user rows
// already carrying a nonzero prompt_seq are untouched, and the counter seed
// ignores existing rows.
func (r *Repository) backfillPromptSeq(ctx context.Context) error {
	startup.BeginStep(ctx, startup.StepPromptSeqBackfill)
	defer startup.EndStep(ctx, startup.StepPromptSeqBackfill)
	var outstanding bool
	if err := r.db.GetContext(ctx, &outstanding, `SELECT EXISTS(SELECT 1 FROM task_session_messages
		WHERE author_type = 'user' AND prompt_seq = 0)`); err != nil {
		return fmt.Errorf("find unnumbered prompts: %w", err)
	}
	if outstanding {
		if err := r.backfillOutstandingPromptSeq(ctx); err != nil {
			return err
		}
	}
	var missingCounters bool
	if err := r.db.GetContext(ctx, &missingCounters, `SELECT EXISTS(SELECT 1 FROM task_sessions s
		WHERE NOT EXISTS (SELECT 1 FROM task_session_prompt_seq p WHERE p.task_session_id = s.id)
		AND EXISTS (SELECT 1 FROM task_session_messages m WHERE m.task_session_id = s.id
			AND m.author_type = 'user' AND m.prompt_seq > 0))`); err != nil {
		return fmt.Errorf("find missing prompt counters: %w", err)
	}
	if !missingCounters {
		return nil
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO task_session_prompt_seq (task_session_id, last_seq)
		SELECT s.id, (SELECT MAX(m.prompt_seq) FROM task_session_messages m
			WHERE m.task_session_id = s.id AND m.author_type = 'user' AND m.prompt_seq > 0)
		FROM task_sessions s
		WHERE NOT EXISTS (SELECT 1 FROM task_session_prompt_seq p WHERE p.task_session_id = s.id)
		AND EXISTS (SELECT 1 FROM task_session_messages m WHERE m.task_session_id = s.id
			AND m.author_type = 'user' AND m.prompt_seq > 0)
		ON CONFLICT(task_session_id) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("seed prompt sequence counters: %w", err)
	}
	return nil
}

func (r *Repository) backfillOutstandingPromptSeq(ctx context.Context) error {
	var sessions []string
	if err := r.db.SelectContext(ctx, &sessions, `SELECT DISTINCT task_session_id FROM task_session_messages WHERE author_type='user' AND prompt_seq=0`); err != nil {
		return fmt.Errorf("list unnumbered prompt sessions: %w", err)
	}
	for _, id := range sessions {
		if err := r.repairSessionPromptSeq(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) repairSessionPromptSeq(ctx context.Context, sessionID string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	nmU := dialect.NormalizedMicrosecond(r.db.DriverName(), "u.created_at")
	nmM := dialect.NormalizedMicrosecond(r.db.DriverName(), "task_session_messages.created_at")
	update := fmt.Sprintf(`UPDATE task_session_messages SET prompt_seq=(
 SELECT COUNT(*) FROM task_session_messages u
 WHERE u.task_session_id=task_session_messages.task_session_id AND u.author_type='user'
 AND (%s < %s OR (%s = %s AND u.id <= task_session_messages.id)))
 WHERE task_session_id=? AND author_type='user' AND prompt_seq=0`, nmU, nmM, nmU, nmM)
	if _, err := tx.ExecContext(ctx, tx.Rebind(update), sessionID); err != nil {
		return fmt.Errorf("backfill prompt_seq: %w", err)
	}
	// The ordinal repair and counter advance commit together so replay can use
	// the outstanding-row index as its complete repair predicate.
	_, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO task_session_prompt_seq(task_session_id,last_seq)
 SELECT ?,MAX(prompt_seq) FROM task_session_messages WHERE task_session_id=? AND author_type='user'
 ON CONFLICT(task_session_id) DO UPDATE SET last_seq=CASE
 WHEN excluded.last_seq > task_session_prompt_seq.last_seq THEN excluded.last_seq ELSE task_session_prompt_seq.last_seq END`), sessionID, sessionID)
	if err != nil {
		return fmt.Errorf("advance repaired prompt counter: %w", err)
	}
	return tx.Commit()
}

// clearRecoveredAgentErrors repairs sessions whose stored agent failure was
// overtaken by successful work before the orchestrator learned to clear it.
//
// Nothing used to retire `last_agent_error`, so a failure the agent recovered
// from weeks ago still reads as live and keeps a red error icon on the task list
// forever. The orchestrator now clears the record on turn completion; this
// applies the same rule to history.
//
// Deliberately narrow: a record is cleared only when the session has an ordinary
// agent message newer than the failure — the same "the agent has produced good
// output since" signal. A failure with no successful work after it is current
// and is left alone.
func (r *Repository) clearRecoveredAgentErrors() error {
	postgres := dialect.IsPostgres(r.db.DriverName())

	sessionError := func(key string) string {
		return jsonText(postgres, "s.metadata", "last_agent_error", key)
	}
	recoveredSessions := `
		SELECT s.id
		FROM task_sessions s
		WHERE ` + sessionError("message") + ` IS NOT NULL
			AND EXISTS (
				SELECT 1 FROM task_session_messages m
				WHERE m.task_session_id = s.id
					AND m.author_type = 'agent'
					AND m.type NOT IN ('error', 'status')
					AND ` + timestampColumn(postgres, "m.created_at") + ` > ` +
		timestampFromText(postgres, sessionError("occurred_at")) + `
			)`

	r.migrate.Apply("task_sessions.last_agent_error.recovered_cleanup",
		`UPDATE task_sessions SET metadata = `+jsonRemoveKey(postgres, "metadata", "last_agent_error")+
			` WHERE id IN (`+recoveredSessions+`)`)

	// The summary row caches the derived error, so clearing the session record
	// alone would leave the icon up until that session next emitted an event.
	// A cached error naming a session that has no stored failure is stale by
	// definition, which also sweeps up any earlier drift.
	r.migrate.Apply("task_status_summaries.active_error.recovered_cleanup", `
		UPDATE task_status_summaries
		SET summary = `+jsonRemoveKey(postgres, "summary", "active_error")+`
		WHERE `+jsonText(postgres, "summary", "active_error", "session_id")+` IN (
			SELECT s.id FROM task_sessions s
			WHERE `+sessionError("message")+` IS NULL
		)`)
	return nil
}

// jsonColumn makes a TEXT-typed JSON column safe to parse. Both dialects raise
// on an empty or malformed document — Postgres on the `::jsonb` cast, SQLite in
// `json_extract` — and these statements scan every row before filtering, so a
// single such row aborts the whole migration. The repository writes ” and
// 'null' for "no metadata", so both are normalized the way the rest of the
// package already does.
func jsonColumn(postgres bool, column string) string {
	empty, open := "'{}'", ""
	if postgres {
		empty, open = "'{}'::jsonb", "::jsonb"
	}
	return "(CASE WHEN " + column + " IS NULL OR " + column + " = 'null' OR " + column +
		" = '' THEN " + empty + " ELSE " + column + open + " END)"
}

// jsonText extracts a nested JSON text value from a TEXT-typed JSON column.
func jsonText(postgres bool, column, parent, key string) string {
	base := jsonColumn(postgres, column)
	if postgres {
		return "(" + base + " #>> '{" + parent + "," + key + "}')"
	}
	return "json_extract(" + base + ", '$." + parent + "." + key + "')"
}

// timestampColumn normalizes a timestamp column for comparison. SQLite stores
// timestamps as text and would compare them lexically, so it needs Julian days;
// on Postgres the column is already a timestamp.
func timestampColumn(postgres bool, column string) string {
	if postgres {
		return "(" + column + ")::timestamptz"
	}
	return "julianday(" + column + ")"
}

// timestampFromText normalizes a timestamp extracted from JSON so it compares
// against timestampColumn — the two carry different text shapes
// ('2026-08-01 10:00:00+00:00' vs RFC3339 '2026-08-01T10:00:00Z'). NULLIF keeps
// an empty stored timestamp from raising on the Postgres cast; it then compares
// as NULL, so the row simply does not match.
func timestampFromText(postgres bool, expression string) string {
	if postgres {
		return "(NULLIF(" + expression + ", '')::timestamptz)"
	}
	return "julianday(" + expression + ")"
}

func jsonRemoveKey(postgres bool, column, key string) string {
	base := jsonColumn(postgres, column)
	if postgres {
		return "(" + base + " - '" + key + "')::text"
	}
	return "json_remove(" + base + ", '$." + key + "')"
}

// jsonKey extracts a text value at a JSON path from a TEXT-typed JSON column.
// key may itself be dot-separated ("normalized.kind") to reach a field nested
// several levels deep — jsonInt and jsonBoolToInt build on this by folding
// their parent/key pair into one such path before extracting.
func jsonKey(postgres bool, column, key string) string {
	base := jsonColumn(postgres, column)
	segments := strings.Join(strings.Split(key, "."), ",")
	if postgres {
		return "(" + base + " #>> '{" + segments + "}')"
	}
	return "json_extract(" + base + ", '$." + strings.ReplaceAll(segments, ",", ".") + "')"
}

// jsonInt extracts a nested numeric field and normalizes it the way every
// unreported-or-invalid metric in this table normalizes: NULL, never a
// fabricated 0 for "not reported" and never a negative count (AC-7, AC-9,
// AC-23). Postgres casts to BIGINT, SQLite to INTEGER.
func jsonInt(postgres bool, column, parent, key string) string {
	extracted := jsonKey(postgres, column, parent+"."+key)
	castType := "INTEGER"
	if postgres {
		castType = "BIGINT"
	}
	cast := "CAST(NULLIF(" + extracted + ", '') AS " + castType + ")"
	return "(CASE WHEN " + cast + " < 0 THEN NULL ELSE " + cast + " END)"
}

// jsonBoolToInt normalizes is_async's dialect-inconsistent boolean spelling —
// Postgres's #>> text extraction yields 'true'/'false', SQLite's json_extract
// on a JSON boolean yields '1'/'0' — into the single 1/0 the column stores.
// An absent or false field yields 0, matching the column's own DEFAULT 0.
func jsonBoolToInt(postgres bool, column, parent, key string) string {
	extracted := jsonKey(postgres, column, parent+"."+key)
	// SQLite's json_extract returns a JSON boolean as the storage-class
	// INTEGER 1/0, not the text '1'/'0' — comparing that INTEGER against a
	// TEXT literal via IN never matches (SQLite orders INTEGER < TEXT by
	// storage class), so the extracted value must be cast to TEXT first.
	return "(CASE WHEN CAST(" + extracted + " AS TEXT) IN ('1', 'true') THEN 1 ELSE 0 END)"
}

// ensureImproveKandevWorkflowTemplateUniqueness removes the broad index from
// the initial implementation, reconciles legacy bootstrap duplicates, then
// enforces uniqueness only for the two hidden workflows created by this flow.
func (r *Repository) ensureImproveKandevWorkflowTemplateUniqueness() error {
	tx, err := r.db.BeginTxx(r.migrationContext(), nil)
	if err != nil {
		return fmt.Errorf("begin improve kandev workflow migration: %w", err)
	}
	// Keep this template list synchronized with every hidden Improve Kandev
	// workflow bootstrapped by internal/improvekandev. Add new IDs to both this
	// reconciliation query and the partial-index predicate below.
	if _, err := tx.ExecContext(r.migrationContext(), `
		UPDATE workflows
		SET workflow_template_id = ''
		WHERE id IN (
			SELECT duplicate.id
			FROM workflows AS duplicate
			WHERE duplicate.workflow_template_id IN ('improve-kandev', 'report-kandev-issue')
				AND EXISTS (
					SELECT 1
					FROM workflows AS canonical
					WHERE canonical.workspace_id = duplicate.workspace_id
						AND canonical.workflow_template_id = duplicate.workflow_template_id
						AND canonical.hidden = duplicate.hidden
						AND (
							canonical.created_at < duplicate.created_at
							OR (canonical.created_at = duplicate.created_at AND canonical.id < duplicate.id)
						)
				)
		)`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("reconcile improve kandev workflow duplicates: %w", err)
	}
	if _, err := tx.ExecContext(r.migrationContext(), `DROP INDEX IF EXISTS uniq_workflows_workspace_template_hidden`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("drop broad workflow template index: %w", err)
	}
	if _, err := tx.ExecContext(r.migrationContext(), `CREATE UNIQUE INDEX IF NOT EXISTS uniq_improve_kandev_workflows
		ON workflows(workspace_id, workflow_template_id, hidden)
		WHERE workflow_template_id IN ('improve-kandev', 'report-kandev-issue')`); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("create improve kandev workflow index: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit improve kandev workflow migration: %w", err)
	}
	return nil
}

// ensureTaskWorkspaceFoldersSchema upgrades databases created before durable
// folder attachments existed. CREATE TABLE/INDEX IF NOT EXISTS is replay-safe
// on SQLite and Postgres.
func (r *Repository) ensureTaskWorkspaceFoldersSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), `
		CREATE TABLE IF NOT EXISTS task_workspace_folders (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			local_path TEXT NOT NULL,
			display_name TEXT NOT NULL,
			workspace_relative_path TEXT NOT NULL DEFAULT '',
			position INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
			UNIQUE(task_id, local_path),
			UNIQUE(task_id, display_name)
		);
		CREATE INDEX IF NOT EXISTS idx_task_workspace_folders_task_position
			ON task_workspace_folders(task_id, position);
	`); err != nil {
		return fmt.Errorf("create task workspace folders schema: %w", err)
	}
	return nil
}

// ensureRepositorySetsSchema upgrades databases created before repository sets
// existed. It replays the same DDL as the schema-init step; CREATE TABLE/INDEX
// IF NOT EXISTS is replay-safe on SQLite and Postgres.
func (r *Repository) ensureRepositorySetsSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), repositorySetsSchemaDDL); err != nil {
		return fmt.Errorf("create repository sets schema: %w", err)
	}
	return nil
}

// ensureRepositoryBranchPoliciesSchema replays the policy DDL for databases
// created before repository branch policies existed.
func (r *Repository) ensureRepositoryBranchPoliciesSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), repositoryBranchPoliciesSchemaDDL); err != nil {
		return fmt.Errorf("create repository branch policies schema: %w", err)
	}
	return nil
}

// recreateTable checks whether tableName's DDL contains triggerPhrase and, if so,
// runs statements inside a transaction with FK enforcement disabled.
// This is the standard SQLite pattern for dropping columns or FK constraints,
// since SQLite has no ALTER TABLE DROP COLUMN / DROP CONSTRAINT.
// Note: PRAGMA statements cannot run inside a transaction in SQLite, so FK enforcement
// is toggled outside the transaction. The writer pool must have MaxOpenConns(1) so that
// the PRAGMA and the subsequent transaction use the same connection.
// Returns true if the migration actually ran (gate fired), false if it was a no-op.
func (r *Repository) recreateTable(tableName, triggerPhrase string, statements []string) (bool, error) {
	if dialect.IsPostgres(r.db.DriverName()) {
		return false, nil
	}

	var tableSql string
	err := r.db.QueryRowContext(r.migrationContext(), `SELECT sql FROM sqlite_master WHERE type='table' AND name=?`, tableName).Scan(&tableSql)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // Table doesn't exist yet; migration not applicable
	}
	if err != nil {
		return false, fmt.Errorf("query %s schema: %w", tableName, err)
	}
	if !strings.Contains(tableSql, triggerPhrase) {
		return false, nil // Trigger phrase absent; migration already applied or not needed
	}

	if _, err := r.db.ExecContext(r.migrationContext(), `PRAGMA foreign_keys=OFF`); err != nil {
		return false, fmt.Errorf("disable foreign keys: %w", err)
	}
	// This restoration is cleanup, so it must not inherit a canceled startup
	// context and leave the shared SQLite writer with foreign-key checks off.
	defer func() { _, _ = r.db.ExecContext(context.Background(), `PRAGMA foreign_keys=ON`) }()

	tx, err := r.db.BeginTxx(r.migrationContext(), nil)
	if err != nil {
		return false, fmt.Errorf("begin migration transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, stmt := range statements {
		if _, err := tx.ExecContext(r.migrationContext(), stmt); err != nil {
			return false, fmt.Errorf("migration %s failed: %w", tableName, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit migration transaction: %w", err)
	}
	return true, nil
}

// recreateTableNamed wraps recreateTable and logs "migration applied" when the
// gate fires (trigger phrase found and statements ran).
func (r *Repository) recreateTableNamed(name, tableName, triggerPhrase string, statements []string) error {
	fired, err := r.recreateTable(tableName, triggerPhrase, statements)
	if err != nil {
		return err
	}
	if fired && r.log != nil {
		r.log.Info("migration applied", zap.String("name", name))
	}
	return nil
}

// migrateTasksRemoveWorkflowFK removes the foreign key constraint on workflow_id
// to allow ephemeral tasks (quick chat) to have empty workflow_id.
func (r *Repository) migrateTasksRemoveWorkflowFK() error {
	if err := r.migrate.Apply("tasks.flag_note", `ALTER TABLE tasks ADD COLUMN flag_note TEXT NOT NULL DEFAULT ''`); err != nil {
		return err
	}
	if err := r.migrate.Apply("tasks.executor_actor_user_id", "ALTER TABLE tasks ADD COLUMN executor_actor_user_id TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	hasGrade, err := db.ColumnExistsContext(r.migrationContext(), r.db, "tasks", "execution_grade")
	if err != nil {
		return fmt.Errorf("probe tasks.execution_grade before rebuild: %w", err)
	}
	gradeExpression := "''"
	if hasGrade {
		gradeExpression = "execution_grade"
	}
	return r.recreateTableNamed("tasks.recreate_drop_workflow_fk", "tasks", "FOREIGN KEY (workflow_id)", []string{
		`CREATE TABLE tasks_new (
			id TEXT PRIMARY KEY,
 executor_actor_user_id TEXT NOT NULL DEFAULT '',
			workspace_id TEXT NOT NULL DEFAULT '',
			initial_workspace_layout TEXT NOT NULL DEFAULT '',
			workflow_id TEXT NOT NULL DEFAULT '',
			workflow_step_id TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			description TEXT DEFAULT '',
			flag_note TEXT NOT NULL DEFAULT '',
			state TEXT DEFAULT 'TODO',
			priority INTEGER DEFAULT 0,
			execution_grade TEXT NOT NULL DEFAULT '',
			position INTEGER DEFAULT 0,
			wip_admitted INTEGER NOT NULL DEFAULT 1,
			queued_for_step_id TEXT NOT NULL DEFAULT '',
			queued_at TIMESTAMP,
			metadata TEXT DEFAULT '{}',
			is_ephemeral INTEGER NOT NULL DEFAULT 0,
			parent_id TEXT DEFAULT '',
			autopilot_enabled INTEGER NOT NULL DEFAULT 0,
			archived_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		)`,
		fmt.Sprintf(`INSERT INTO tasks_new SELECT
			id, executor_actor_user_id, workspace_id, '', workflow_id, workflow_step_id, title, description, flag_note,
			state, priority, %s, position, wip_admitted, queued_for_step_id, queued_at, metadata, is_ephemeral, parent_id, autopilot_enabled, archived_at, created_at, updated_at
		FROM tasks`, gradeExpression),
		`DROP TABLE tasks`,
		`ALTER TABLE tasks_new RENAME TO tasks`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_workflow_id ON tasks(workflow_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_workflow_step_id ON tasks(workflow_step_id)`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_archived_at ON tasks(archived_at)`,
	})
}

// backfillExecutorsRunningFromTaskSessions creates an executors_running row for
// any session that has a non-empty task_sessions.agent_execution_id but no matching
// executors_running row. This preserves the data we're about to drop from
// task_sessions in the canonical executors_running table.
//
// Sessions with empty agent_execution_id are skipped intentionally — they were
// never launched (e.g. CREATED state, PR-watcher review tasks), and the new
// invariant says "executors_running row exists iff session was launched".
//
// Idempotent: rows that already exist on either side are left untouched.
func (r *Repository) backfillExecutorsRunningFromTaskSessions() error {
	if dialect.IsPostgres(r.db.DriverName()) {
		return nil
	}

	// Check whether task_sessions still has the column. If migration already ran,
	// the column is gone and there's nothing to backfill.
	var tableSql string
	if err := r.db.QueryRowContext(r.migrationContext(), `SELECT sql FROM sqlite_master WHERE type='table' AND name='task_sessions'`).Scan(&tableSql); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("backfill executors_running: read schema: %w", err)
	}
	if !strings.Contains(tableSql, "agent_execution_id") {
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	// SELECT … LEFT JOIN to find sessions with execution data but no executors_running row.
	// Insert with the minimum field set; runtime/status are best-effort defaults
	// (subsequent Launch / Resume will overwrite via the lifecycle manager's persistence).
	if _, err := r.db.ExecContext(r.migrationContext(), `
		INSERT INTO executors_running (
			id, session_id, task_id, executor_id, runtime, status, resumable,
			resume_token, last_message_uuid, agent_execution_id, container_id,
			agentctl_url, agentctl_port, pid, worktree_id, worktree_path, worktree_branch,
			error_message, metadata, created_at, updated_at
		)
		-- executors_running.id mirrors session_id (both columns must hold the same UUID
		-- so the row is self-referential by design — the dupword linter complaint is
		-- a false positive on the SQL projection list).
		SELECT
			ts.id AS er_id,
			ts.id AS er_session_id,
			ts.task_id, ts.executor_id, '', 'unknown', 1,
			'', '', ts.agent_execution_id, ts.container_id,
			'', 0, 0, '', '', '',
			'', '{}', ts.started_at, ?
		FROM task_sessions ts
		LEFT JOIN executors_running er ON er.session_id = ts.id
		WHERE COALESCE(ts.agent_execution_id, '') != '' AND er.id IS NULL
	`, now); err != nil {
		return fmt.Errorf("backfill executors_running: %w", err)
	}
	return nil
}

// backfillExecutorRunningRuntime repairs inventory rows created before runtime
// identity was recorded. Only persisted executor evidence is used: an executor
// row, the session's executor snapshot, or the task environment. Rows whose
// identity cannot be established stay empty and remain fail-closed.
func (r *Repository) backfillExecutorRunningRuntime() error {
	type legacyRuntimeRow struct {
		ID           string `db:"id"`
		ExecutorType string `db:"executor_type"`
	}
	rows, err := r.db.QueryxContext(r.migrationContext(), `
		SELECT
			er.id AS id,
			COALESCE(e.type, '') AS executor_type
		FROM executors_running er
		LEFT JOIN executors e ON e.id = er.executor_id
		WHERE COALESCE(er.runtime, '') = ''
	`)
	if err != nil {
		return fmt.Errorf("backfill executor runtime: query legacy rows: %w", err)
	}
	var legacyRows []legacyRuntimeRow
	for rows.Next() {
		var legacy legacyRuntimeRow
		if err := rows.StructScan(&legacy); err != nil {
			_ = rows.Close()
			return fmt.Errorf("backfill executor runtime: scan legacy row: %w", err)
		}
		legacyRows = append(legacyRows, legacy)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("backfill executor runtime: iterate legacy rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("backfill executor runtime: close legacy rows: %w", err)
	}

	for _, legacy := range legacyRows {
		executorType := strings.TrimSpace(legacy.ExecutorType)
		if executorType == "" {
			continue
		}
		// Only types that cannot have fallen back to standalone are safe to
		// backfill from the selected executor. Docker/SSH/Kubernetes rows may
		// describe a legacy fallback execution and must stay fail-closed.
		if models.ExecutorType(executorType).Runtime() != agentruntime.RuntimeStandalone {
			continue
		}
		runtimeName := agentruntime.RuntimeStandalone
		if _, err := r.db.ExecContext(r.migrationContext(),
			r.db.Rebind(`UPDATE executors_running SET runtime = ? WHERE id = ? AND COALESCE(runtime, '') = ''`),
			string(runtimeName), legacy.ID,
		); err != nil {
			return fmt.Errorf("backfill executor runtime: update row %q: %w", legacy.ID, err)
		}
	}
	return nil
}

// commitCaptureActivatedAtMetaKey is the kandev_meta key published by
// migrateSessionCommitsDedupeAndActivation.
const commitCaptureActivatedAtMetaKey = "commit_capture_activated_at"

// migrateSessionCommitsDedupeAndActivation enforces uniqueness on
// task_session_commits(session_id, commit_sha) and publishes the point in
// time commit capture started firing from more than just archive capture, so
// downstream readers (the Rill extract, ListSessionCodeStats) can tell
// "capture wasn't running yet" apart from "session made zero commits" -
// both previously read as a plain 0.
//
// Dedup keeps the earliest-observed row per (session_id, commit_sha), ties
// broken by id: task_session_commits is an append-only observation ledger
// (a rebase/squash adds new SHAs, it never retroactively changes which row
// was first seen), so "earliest seen" is the row future replays preserve.
//
// Rebase/squash decision: immutable observation history, not the final
// branch object set. A rebase that drops a previously-observed commit SHA
// from reachable history leaves that row in place - it is not deleted or
// reconciled against the current branch. Same tradeoff the task brief
// already accepts for summed commit diffstats counting churn and reverts
// (task_session_git_snapshots deltas are the net-branch-growth answer;
// commit rows are the observation-history answer, published side by side,
// not merged into one number). Live capture makes this more visible than
// the old archive-only design (which only ever ran GetGitLog once, at
// archive time, so it naturally reflected whatever was reachable from HEAD
// at that instant) - continuous capture can now persist a commit that a
// later rebase makes unreachable. Accepted rather than reconciled: pruning
// on every rebase/force-push would require diffing against live git state
// on every sweep, and "what got captured" is itself useful observability
// (e.g. abandoned work), not just noise.
//
// Must run before CreateSessionCommit starts firing from more than archive -
// CREATE UNIQUE INDEX fails on an existing duplicate pair. An unhandled
// duplicate must not silently leave both the index and every future
// ON CONFLICT missing. That is exactly why these two statements, unlike most
// migrations in this file, do NOT go through r.migrate.Apply: the writer's
// ON CONFLICT (session_id, commit_sha) target hard-requires this index to
// exist, so a failure here must abort boot (propagated below) rather than
// leave every future commit insert failing silently forever.
func (r *Repository) migrateSessionCommitsDedupeAndActivation() error {
	if _, err := r.db.ExecContext(r.migrationContext(), `
		DELETE FROM task_session_commits
		WHERE id NOT IN (
			SELECT id FROM (
				SELECT id,
					ROW_NUMBER() OVER (
						PARTITION BY session_id, commit_sha
						ORDER BY created_at ASC, id ASC
					) AS rn
				FROM task_session_commits
			) ranked
			WHERE rn = 1
		)
	`); err != nil {
		return fmt.Errorf("dedupe task_session_commits: %w", err)
	}
	if _, err := r.db.ExecContext(r.migrationContext(),
		`CREATE UNIQUE INDEX IF NOT EXISTS uniq_session_commits_session_sha ON task_session_commits(session_id, commit_sha)`,
	); err != nil {
		return fmt.Errorf("create uniq_session_commits_session_sha: %w", err)
	}
	if r.log != nil {
		r.log.Info("migration applied", zap.String("name", "task_session_commits.dedupe_and_unique_index"))
	}

	// kandev_meta already exists by the time repository migrations run in
	// production (persistence.Provide creates it before opening any
	// repository), but repo-level tests build a bare DB via NewWithDB where
	// it does not, so recreate it defensively.
	if _, err := r.db.ExecContext(r.migrationContext(), `
		CREATE TABLE IF NOT EXISTS kandev_meta (
			key   TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)`); err != nil {
		return fmt.Errorf("ensure kandev_meta: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := r.db.ExecContext(r.migrationContext(), r.db.Rebind(`
		INSERT INTO kandev_meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO NOTHING
	`), commitCaptureActivatedAtMetaKey, now); err != nil {
		return fmt.Errorf("write %s: %w", commitCaptureActivatedAtMetaKey, err)
	}
	return nil
}

// migrateSessionsRemoveAgentExecutionID drops the agent_execution_id and
// container_id columns from task_sessions. After this migration, executors_running
// is the single source of truth for both fields — no more denormalization.
//
// Must run after backfillExecutorsRunningFromTaskSessions so any data we're about
// to drop is preserved on the executors_running side.
//
// The trigger phrase "agent_execution_id" detects when the migration hasn't yet
// run (column still present); recreateTable is a no-op once the column is gone.
func (r *Repository) migrateSessionsRemoveAgentExecutionID() error {
	if err := r.ensureExecutorActorSchema(); err != nil {
		return err
	}
	return r.recreateTableNamed("task_sessions.recreate_drop_agent_execution_id", "task_sessions", "agent_execution_id", []string{
		`CREATE TABLE task_sessions_new (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			agent_profile_id TEXT,
			execution_profile_id TEXT NOT NULL DEFAULT '',
			admitted_execution_grade TEXT NOT NULL DEFAULT '',
			admitted_execution_grade_known INTEGER NOT NULL DEFAULT 0,
			route_generation INTEGER NOT NULL DEFAULT 0,
			route_state TEXT NOT NULL DEFAULT '',
			route_reason TEXT NOT NULL DEFAULT '',
			downstream_acp_session_id TEXT NOT NULL DEFAULT '',
			executor_id TEXT DEFAULT '',
			executor_profile_id TEXT DEFAULT '',
			environment_id TEXT DEFAULT '',
			repository_id TEXT DEFAULT '',
			base_branch TEXT DEFAULT '',
			agent_profile_snapshot TEXT DEFAULT '{}',
			executor_snapshot TEXT DEFAULT '{}',
			environment_snapshot TEXT DEFAULT '{}',
			repository_snapshot TEXT DEFAULT '{}',
			state TEXT NOT NULL DEFAULT 'CREATED',
			error_message TEXT DEFAULT '',
			metadata TEXT DEFAULT '{}',
			started_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			updated_at TIMESTAMP NOT NULL,
			is_primary INTEGER DEFAULT 0,
			is_passthrough INTEGER DEFAULT 0,
			review_status TEXT DEFAULT '',
			base_commit_sha TEXT DEFAULT '',
			task_environment_id TEXT DEFAULT '',
			cost_subcents INTEGER NOT NULL DEFAULT 0,
			tokens_in INTEGER NOT NULL DEFAULT 0,
			tokens_cached_in BIGINT NOT NULL DEFAULT 0,
			tokens_out INTEGER NOT NULL DEFAULT 0,
			executor_actor_user_id TEXT NOT NULL DEFAULT '',
			usage_execution_binding_id TEXT NOT NULL DEFAULT '',
			state_layout TEXT,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`INSERT INTO task_sessions_new SELECT
			id, task_id, agent_profile_id, execution_profile_id, admitted_execution_grade, admitted_execution_grade_known,
			route_generation, route_state, route_reason, downstream_acp_session_id,
			executor_id, executor_profile_id, environment_id, repository_id, base_branch,
			agent_profile_snapshot, executor_snapshot, environment_snapshot, repository_snapshot,
			state, error_message, metadata, started_at, completed_at, updated_at,
			is_primary, is_passthrough, review_status,
			COALESCE(base_commit_sha, ''), COALESCE(task_environment_id, ''),
			0, 0, 0, 0, executor_actor_user_id, COALESCE(usage_execution_binding_id, ''), state_layout
		FROM task_sessions`,
		`DROP TABLE task_sessions`,
		`ALTER TABLE task_sessions_new RENAME TO task_sessions`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_task_id ON task_sessions(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_state ON task_sessions(state)`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_task_state ON task_sessions(task_id, state)`,
	})
}

// migrateTaskEnvironmentsRemoveAgentExecutionID drops the agent_execution_id
// column from task_environments. Like task_sessions, this column was a stale
// denormalized copy that drifted from the in-memory store. The orchestrator
// now reads execution state from executors_running only.
func (r *Repository) migrateTaskEnvironmentsRemoveAgentExecutionID() error {
	hasRetiredAt, err := db.ColumnExistsContext(r.migrationContext(), r.db, "task_environments", "retired_at")
	if err != nil {
		return fmt.Errorf("probe task_environments.retired_at before rebuild: %w", err)
	}
	retiredAtExpr := "NULL"
	if hasRetiredAt {
		retiredAtExpr = "retired_at"
	}
	return r.recreateTableNamed("task_environments.recreate_drop_agent_execution_id", "task_environments", "agent_execution_id", []string{
		`CREATE TABLE task_environments_new (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			ownership_generation INTEGER NOT NULL DEFAULT 1,
			repository_id TEXT DEFAULT '',
			executor_type TEXT NOT NULL DEFAULT '',
			executor_id TEXT DEFAULT '',
			executor_profile_id TEXT DEFAULT '',
			control_port INTEGER DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'creating',
			materialization_session_id TEXT DEFAULT '',
			worktree_id TEXT DEFAULT '',
			worktree_path TEXT DEFAULT '',
			worktree_branch TEXT DEFAULT '',
			workspace_path TEXT DEFAULT '',
			workspace_layout TEXT NOT NULL DEFAULT '',
			container_id TEXT DEFAULT '',
			container_bootstrap_nonce_secret_id TEXT DEFAULT '',
			container_control_auth_token_secret_id TEXT DEFAULT '',
			sprites_token_secret_id TEXT NOT NULL DEFAULT '',
			sandbox_id TEXT DEFAULT '',
			task_dir_name TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			retired_at TIMESTAMP,
			worktree_preparation_root TEXT,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		fmt.Sprintf(`INSERT INTO task_environments_new SELECT
			id, task_id, ownership_generation, repository_id, executor_type, executor_id, executor_profile_id,
			control_port, status, '', worktree_id, worktree_path, worktree_branch,
			workspace_path, '', container_id, COALESCE(container_bootstrap_nonce_secret_id, ''), COALESCE(container_control_auth_token_secret_id, ''), COALESCE(sprites_token_secret_id, ''), sandbox_id,
			COALESCE(task_dir_name, ''), created_at, updated_at, %s, worktree_preparation_root
		FROM task_environments`, retiredAtExpr),
		`DROP TABLE task_environments`,
		`ALTER TABLE task_environments_new RENAME TO task_environments`,
		`CREATE INDEX IF NOT EXISTS idx_task_environments_task_id ON task_environments(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_task_environments_status ON task_environments(status)`,
		// uniq_task_environments_task_id is created by ensureTaskEnvironmentTaskUniqueIndex
		// AFTER healDuplicateTaskEnvironments collapses any pre-existing duplicates.
		// Creating it here would fail on databases that still have duplicate task_id rows.
	})
}

func (r *Repository) migrateTaskEnvironmentReposAllowMultiBranch() error {
	if dialect.IsPostgres(r.db.DriverName()) {
		return r.migrateTaskEnvironmentReposAllowMultiBranchPostgres()
	}
	return r.recreateTableNamed(
		"task_environment_repos.recreate_allow_multi_branch",
		"task_environment_repos",
		"UNIQUE(task_environment_id, repository_id)",
		[]string{
			`CREATE TABLE task_environment_repos_new (
				id TEXT PRIMARY KEY,
				task_environment_id TEXT NOT NULL,
				repository_id TEXT NOT NULL,
				workspace_relative_path TEXT NOT NULL DEFAULT '',
				branch_slug TEXT NOT NULL DEFAULT '',
				worktree_id TEXT DEFAULT '',
				worktree_path TEXT DEFAULT '',
				worktree_branch TEXT DEFAULT '',
				position INTEGER DEFAULT 0,
				error_message TEXT DEFAULT '',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL,
				FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE,
				UNIQUE(task_environment_id, repository_id, branch_slug)
			)`,
			`INSERT INTO task_environment_repos_new SELECT
				id, task_environment_id, repository_id, '', '',
				worktree_id, worktree_path, worktree_branch,
				position, error_message, created_at, updated_at
			FROM task_environment_repos`,
			`DROP TABLE task_environment_repos`,
			`ALTER TABLE task_environment_repos_new RENAME TO task_environment_repos`,
			`CREATE INDEX IF NOT EXISTS idx_task_environment_repos_env_id ON task_environment_repos(task_environment_id)`,
			`CREATE INDEX IF NOT EXISTS idx_task_environment_repos_repository_id ON task_environment_repos(repository_id)`,
		},
	)
}

func (r *Repository) migrateTaskEnvironmentReposAllowMultiBranchPostgres() error {
	if _, err := r.db.ExecContext(r.migrationContext(), `ALTER TABLE task_environment_repos ADD COLUMN IF NOT EXISTS branch_slug TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add task_environment_repos.branch_slug: %w", err)
	}
	if _, err := r.db.ExecContext(r.migrationContext(), `
DO $$
DECLARE
	old_constraint_name text;
BEGIN
	SELECT con.conname INTO old_constraint_name
	FROM pg_constraint con
	JOIN pg_class rel ON rel.oid = con.conrelid
	JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
	WHERE rel.relname = 'task_environment_repos'
		AND nsp.nspname = current_schema()
		AND con.contype = 'u'
		AND (
			SELECT array_agg(attr.attname::text ORDER BY cols.ordinality)
			FROM unnest(con.conkey) WITH ORDINALITY AS cols(attnum, ordinality)
			JOIN pg_attribute attr ON attr.attrelid = con.conrelid AND attr.attnum = cols.attnum
		) = ARRAY['task_environment_id', 'repository_id'];

	IF old_constraint_name IS NOT NULL THEN
		EXECUTE format('ALTER TABLE task_environment_repos DROP CONSTRAINT %I', old_constraint_name);
	END IF;

	IF NOT EXISTS (
		SELECT 1
		FROM pg_constraint con
		JOIN pg_class rel ON rel.oid = con.conrelid
		JOIN pg_namespace nsp ON nsp.oid = rel.relnamespace
		WHERE rel.relname = 'task_environment_repos'
			AND nsp.nspname = current_schema()
			AND con.contype = 'u'
			AND (
				SELECT array_agg(attr.attname::text ORDER BY cols.ordinality)
				FROM unnest(con.conkey) WITH ORDINALITY AS cols(attnum, ordinality)
				JOIN pg_attribute attr ON attr.attrelid = con.conrelid AND attr.attnum = cols.attnum
			) = ARRAY['task_environment_id', 'repository_id', 'branch_slug']
	) THEN
		ALTER TABLE task_environment_repos
			ADD CONSTRAINT task_environment_repos_env_repo_branch_key
			UNIQUE (task_environment_id, repository_id, branch_slug);
	END IF;
END $$;
	`); err != nil {
		return fmt.Errorf("migrate task_environment_repos unique constraint: %w", err)
	}
	return nil
}

// migrateTaskRepositoriesAllowMultiBranch swaps the legacy
// UNIQUE(task_id, repository_id) constraint on task_repositories for
// UNIQUE(task_id, repository_id, base_branch, checkout_branch). The wider
// key lets the same repo coexist on N branches per task, including the
// worktree-executor case where the branch lives in base_branch and
// checkout_branch is empty. The trigger phrase matches both the legacy
// two-column constraint and the intermediate three-column variant added in
// the first multi-branch landing; the recreate becomes a no-op once the
// four-column constraint is in place.
func (r *Repository) migrateTaskRepositoriesAllowMultiBranch() error {
	if err := r.recreateTaskRepositoriesForMultiBranch("UNIQUE(task_id, repository_id)\n"); err != nil {
		return err
	}
	return r.recreateTaskRepositoriesForMultiBranch("UNIQUE(task_id, repository_id, checkout_branch)")
}

func (r *Repository) recreateTaskRepositoriesForMultiBranch(trigger string) error {
	return r.recreateTableNamed(
		"task_repositories.recreate_allow_multi_branch",
		"task_repositories",
		trigger,
		[]string{
			`CREATE TABLE task_repositories_new (
				id TEXT PRIMARY KEY,
				task_id TEXT NOT NULL,
				repository_id TEXT NOT NULL,
				workspace_relative_path TEXT NOT NULL DEFAULT '',
				base_branch TEXT DEFAULT '',
				checkout_branch TEXT DEFAULT '',
				branch_policy_id TEXT DEFAULT '',
				branch_policy_name TEXT DEFAULT '',
				branch_policy_base_branch TEXT DEFAULT '',
				branch_policy_branch_template TEXT DEFAULT '',
				branch_policy_pull_request_target TEXT DEFAULT '',
				position INTEGER DEFAULT 0,
				metadata TEXT DEFAULT '{}',
				created_at TIMESTAMP NOT NULL,
				updated_at TIMESTAMP NOT NULL,
				FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
				FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE,
				UNIQUE(task_id, repository_id, base_branch, checkout_branch)
			)`,
			`INSERT INTO task_repositories_new SELECT
				id, task_id, repository_id, '', base_branch,
				COALESCE(checkout_branch, ''),
				COALESCE(branch_policy_id, ''), COALESCE(branch_policy_name, ''),
				COALESCE(branch_policy_base_branch, ''), COALESCE(branch_policy_branch_template, ''),
				COALESCE(branch_policy_pull_request_target, ''),
				position, metadata, created_at, updated_at
			FROM task_repositories`,
			`DROP TABLE task_repositories`,
			`ALTER TABLE task_repositories_new RENAME TO task_repositories`,
			`CREATE INDEX IF NOT EXISTS idx_task_repositories_task_id ON task_repositories(task_id)`,
			`CREATE INDEX IF NOT EXISTS idx_task_repositories_repository_id ON task_repositories(repository_id)`,
		},
	)
}

// migrateSessionsRemoveWorkflowStepID removes the deprecated workflow_step_id column
// from task_sessions. Workflow step is now tracked on the task, not the session.
func (r *Repository) migrateSessionsRemoveWorkflowStepID() error {
	if err := r.ensureExecutorActorSchema(); err != nil {
		return err
	}
	return r.recreateTableNamed("task_sessions.recreate_drop_workflow_step_id", "task_sessions", "workflow_step_id", []string{
		`CREATE TABLE task_sessions_new (
			id TEXT PRIMARY KEY,
			task_id TEXT NOT NULL,
			agent_execution_id TEXT NOT NULL DEFAULT '',
			container_id TEXT NOT NULL DEFAULT '',
			agent_profile_id TEXT,
			execution_profile_id TEXT NOT NULL DEFAULT '',
			admitted_execution_grade TEXT NOT NULL DEFAULT '',
			admitted_execution_grade_known INTEGER NOT NULL DEFAULT 0,
			route_generation INTEGER NOT NULL DEFAULT 0,
			route_state TEXT NOT NULL DEFAULT '',
			route_reason TEXT NOT NULL DEFAULT '',
			downstream_acp_session_id TEXT NOT NULL DEFAULT '',
			executor_id TEXT DEFAULT '',
			executor_profile_id TEXT DEFAULT '',
			environment_id TEXT DEFAULT '',
			repository_id TEXT DEFAULT '',
			base_branch TEXT DEFAULT '',
			agent_profile_snapshot TEXT DEFAULT '{}',
			executor_snapshot TEXT DEFAULT '{}',
			environment_snapshot TEXT DEFAULT '{}',
			repository_snapshot TEXT DEFAULT '{}',
			state TEXT NOT NULL DEFAULT 'CREATED',
			error_message TEXT DEFAULT '',
			metadata TEXT DEFAULT '{}',
			started_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			updated_at TIMESTAMP NOT NULL,
			is_primary INTEGER DEFAULT 0,
			is_passthrough INTEGER DEFAULT 0,
			review_status TEXT DEFAULT '',
			base_commit_sha TEXT DEFAULT '',
			task_environment_id TEXT DEFAULT '',
			executor_actor_user_id TEXT NOT NULL DEFAULT '',
			usage_execution_binding_id TEXT NOT NULL DEFAULT '',
			state_layout TEXT,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`,
		`INSERT INTO task_sessions_new SELECT
			id, task_id, agent_execution_id, container_id, agent_profile_id, execution_profile_id, admitted_execution_grade, admitted_execution_grade_known,
			route_generation, route_state, route_reason, downstream_acp_session_id,
			executor_id, executor_profile_id, environment_id, repository_id, base_branch,
			agent_profile_snapshot, executor_snapshot, environment_snapshot, repository_snapshot,
			state, error_message, metadata, started_at, completed_at, updated_at,
			is_primary, is_passthrough, review_status,
			COALESCE(base_commit_sha, ''), COALESCE(task_environment_id, ''), executor_actor_user_id,
			COALESCE(usage_execution_binding_id, ''), state_layout
		FROM task_sessions`,
		`DROP TABLE task_sessions`,
		`ALTER TABLE task_sessions_new RENAME TO task_sessions`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_task_id ON task_sessions(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_state ON task_sessions(state)`,
		`CREATE INDEX IF NOT EXISTS idx_task_sessions_task_state ON task_sessions(task_id, state)`,
	})
}

// The legacy startup heals for task environments (backfillTaskEnvironments,
// backfillTaskEnvironmentRepos, healTaskEnvironmentWorkspacePaths) were folded
// into the one-time worktree ownership cutover
// (normalizeTaskWorktreeOwnership in worktree_ownership_migration.go). The
// legacy tables and columns they read no longer exist at startup.
// healDuplicateTaskEnvironments collapses rows where a single task has more
// than one active task_environments row (race in lazy create). Keeps the most
// recently updated row, preserves proven loser inventory and snapshot history,
// and re-points any sessions still referring to the loser.
//
// Runs before ensureTaskEnvironmentTaskUniqueIndex so the unique constraint
// can be added cleanly. Idempotent — a no-op once the data is healed.
func (r *Repository) healDuplicateTaskEnvironments() error {
	tx, err := r.db.BeginTxx(r.migrationContext(), nil)
	if err != nil {
		return fmt.Errorf("heal duplicate envs: begin tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck
	if err := lockDuplicateEnvironmentHeal(r.migrationContext(), tx); err != nil {
		return fmt.Errorf("heal duplicate envs: lock: %w", err)
	}

	rows, err := tx.QueryContext(r.migrationContext(), `
		SELECT task_id
		  FROM task_environments
		 WHERE retired_at IS NULL
		 GROUP BY task_id
		HAVING COUNT(*) > 1
	`)
	if err != nil {
		return fmt.Errorf("heal duplicate envs: list duplicates: %w", err)
	}
	var taskIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return fmt.Errorf("heal duplicate envs: scan: %w", err)
		}
		taskIDs = append(taskIDs, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("heal duplicate envs: rows: %w", err)
	}
	_ = rows.Close()

	for _, taskID := range taskIDs {
		if err := healDuplicateTaskEnvForTask(r.migrationContext(), tx, taskID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// healDuplicateTaskEnvForTask keeps the most recently updated env for a task,
// preserves proven loser inventory and snapshot history, re-points only the
// sessions that reference a loser, then deletes the losers.
func healDuplicateTaskEnvForTask(ctx context.Context, tx *sqlx.Tx, taskID string) error {
	var winnerID string
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT id FROM task_environments
		 WHERE task_id = ? AND retired_at IS NULL
		 ORDER BY updated_at DESC, created_at DESC
		 LIMIT 1
	`), taskID).Scan(&winnerID); err != nil {
		return fmt.Errorf("heal duplicate envs: find winner for task %s: %w", taskID, err)
	}

	if err := preserveDuplicateEnvironmentChildren(ctx, tx, taskID, winnerID); err != nil {
		return fmt.Errorf("heal duplicate envs: preserve task %s: %w", taskID, err)
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE task_sessions
		   SET task_environment_id = ?
		 WHERE task_environment_id IN (
		   SELECT id FROM task_environments WHERE task_id = ? AND retired_at IS NULL AND id != ?
		 )
	`), winnerID, taskID, winnerID); err != nil {
		return fmt.Errorf("heal duplicate envs: relink sessions for task %s: %w", taskID, err)
	}

	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		DELETE FROM task_environments
		 WHERE task_id = ? AND retired_at IS NULL
		   AND id != ?
	`), taskID, winnerID); err != nil {
		return fmt.Errorf("heal duplicate envs: delete losers for task %s: %w", taskID, err)
	}
	return nil
}

// ensureTaskEnvironmentTaskUniqueIndex upgrades the legacy full unique index
// once. Retained history does not occupy the task's canonical owner slot.
// It runs after active duplicate healing.
func (r *Repository) ensureTaskEnvironmentTaskUniqueIndex() error {
	definition, err := db.IndexDefinitionContext(r.migrationContext(), r.db, "uniq_task_environments_task_id")
	if err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(definition), "retired_at is null") {
		return nil
	}
	tx, err := r.db.BeginTxx(r.migrationContext(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(r.migrationContext(), `DROP INDEX IF EXISTS uniq_task_environments_task_id`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(r.migrationContext(), `
  CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_environments_task_id
  ON task_environments(task_id) WHERE retired_at IS NULL
 `); err != nil {
		return err
	}
	return tx.Commit()
}

// healSessionTaskEnvironmentIDs backfills task_sessions.task_environment_id
// for any session whose task already has a task_environments row. Sessions
// created via paths that don't write the FK leave shell ops broken because
// every user-shell RPC is env-keyed and the frontend can't resolve session→env
// without this column. Idempotent: rows that already point at the env are
// untouched.
//
// Must run AFTER backfillTaskEnvironments + healDuplicateTaskEnvironments +
// ensureTaskEnvironmentTaskUniqueIndex so each task has exactly one env to
// link to.
func (r *Repository) healSessionTaskEnvironmentIDs() error {
	// LIMIT 1 is defensive — the unique index added by
	// ensureTaskEnvironmentTaskUniqueIndex guarantees ≤1 row per task at
	// runtime, but the SQL reads as non-deterministic in isolation. Belt
	// and suspenders.
	if _, err := r.db.ExecContext(r.migrationContext(), `
		UPDATE task_sessions
		   SET task_environment_id = (
		         SELECT te.id FROM task_environments te WHERE te.task_id = task_sessions.task_id AND te.retired_at IS NULL LIMIT 1
		       )
		 WHERE (task_environment_id = '' OR task_environment_id IS NULL)
		   AND EXISTS (
		         SELECT 1 FROM task_environments te WHERE te.task_id = task_sessions.task_id AND te.retired_at IS NULL
		       )
	`); err != nil {
		return fmt.Errorf("heal session env id: update: %w", err)
	}
	return nil
}

// legacyMessageIndexNames are the message indexes replaced by the partial
// definitions in ensureMessageMetadataIndexes and ensurePromptOrderIndex.
// Dropping runs after every replacement is created, so an interrupted upgrade
// leaves the replacements available and retires these names on the next start.
var legacyMessageIndexNames = []string{
	"idx_messages_turn",
	"idx_messages_metadata_tool_call_id",
	"idx_messages_metadata_parent_tool_call_id",
	"idx_messages_metadata_pending_id",
	"idx_messages_metadata_pending_id_lookup",
	"idx_messages_prompt_user_order",
}

func (r *Repository) dropLegacyMessageIndexes() error {
	for _, index := range legacyMessageIndexNames {
		statement := "DROP INDEX IF EXISTS " + index
		if err := r.migrate.Apply("message_index_footprint.drop_"+index, statement); err != nil {
			return fmt.Errorf("drop legacy message index %s: %w", index, err)
		}
	}
	return nil
}

// Startup healing of orphaned workflow_step_id values was removed: a raw SQL
// UPDATE reassigning tasks to a workflow's start step bypasses every
// domain-level invariant the task service enforces on a move (WIP limits,
// task-state sync, position bookkeeping, session/on_exit/on_enter handling,
// transition history, and event publication). The Kanban/Pipeline "Needs
// Reassignment" fallback column now keeps orphaned tasks visible without any
// automatic mutation, and any real repair should go through
// task.Service.MoveTask (or a dedicated, explicit reassignment operation)
// rather than a migration-time SQL statement.
