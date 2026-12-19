package sqlite

import (
	"fmt"
	"strings"

	internaldb "github.com/kandev/kandev/internal/db"
)

// taskUsageRecoveryStatements is the additive schema for durable acceptance,
// provider counters, native turn bindings, bounded pending work, Office
// obligations and reversible corrections. Every statement is idempotent so a
// fresh database and an upgraded database converge on the same shape.
var taskUsageRecoveryStatements = []struct {
	name string
	sql  string
}{
	{
		name: "task_usage_counters",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_counters (
			counter_key TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			provider_thread_id TEXT NOT NULL DEFAULT '',
			currency TEXT NOT NULL DEFAULT '',
			epoch TEXT NOT NULL DEFAULT '',
			high_water BIGINT NOT NULL DEFAULT 0,
			observed INTEGER NOT NULL DEFAULT 0,
			revision BIGINT NOT NULL DEFAULT 0,
			updated_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "idx_task_usage_counters_scope",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_counters_scope ON task_usage_counters(task_id, session_id)`,
	},
	{
		name: "task_usage_receipts",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_receipts (
			receipt_id TEXT PRIMARY KEY,
			dedupe_key TEXT NOT NULL,
			usage_event_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL DEFAULT '',
			turn_id TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			counter_key TEXT NOT NULL DEFAULT '',
			counter_high_water BIGINT NOT NULL DEFAULT 0,
			accepted_cost BIGINT NOT NULL DEFAULT 0,
			transport TEXT NOT NULL DEFAULT '',
			correlation_id TEXT NOT NULL DEFAULT '',
			occurred_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "uniq_task_usage_receipts_dedupe",
		sql:  `CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_usage_receipts_dedupe ON task_usage_receipts(dedupe_key)`,
	},
	{
		name: "idx_task_usage_receipts_task",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_receipts_task ON task_usage_receipts(task_id, occurred_at, receipt_id)`,
	},
	{
		name: "idx_task_usage_receipts_event",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_receipts_event ON task_usage_receipts(usage_event_id)`,
	},
	{
		name: "task_usage_turn_bindings",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_turn_bindings (
			binding_key TEXT PRIMARY KEY,
			binding_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL DEFAULT '',
			turn_id TEXT NOT NULL DEFAULT '',
			usage_binding_id TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL DEFAULT '',
			provider_thread_id TEXT NOT NULL DEFAULT '',
			provider_turn_id TEXT NOT NULL DEFAULT '',
			provider_response_id TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			prompt_generation BIGINT NOT NULL DEFAULT 0,
			scope TEXT NOT NULL DEFAULT '',
			parent_tool_call_id TEXT NOT NULL DEFAULT '',
			workflow_run_id TEXT NOT NULL DEFAULT '',
			workflow_step_id TEXT NOT NULL DEFAULT '',
			agent_profile_id TEXT NOT NULL DEFAULT '',
			execution_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "idx_task_usage_turn_bindings_scope",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_turn_bindings_scope ON task_usage_turn_bindings(task_id, session_id, turn_id)`,
	},
	{
		name: "task_usage_native_turn_modes",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_native_turn_modes (
			scope_key TEXT PRIMARY KEY,
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			provider TEXT NOT NULL DEFAULT '',
			provider_thread_id TEXT NOT NULL DEFAULT '',
			provider_turn_id TEXT NOT NULL DEFAULT '',
			mode TEXT NOT NULL,
			usage_event_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "task_usage_pending_writes",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_pending_writes (
			pending_id TEXT PRIMARY KEY,
			dedupe_key TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL,
			payload_bytes BIGINT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "idx_task_usage_pending_writes_age",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_pending_writes_age ON task_usage_pending_writes(expires_at, created_at, pending_id)`,
	},
	{
		name: "task_usage_pending_observations",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_pending_observations (
			pending_id TEXT PRIMARY KEY,
			scope_key TEXT NOT NULL,
			task_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL,
			payload_bytes BIGINT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			expires_at TIMESTAMP NOT NULL
		)`,
	},
	{
		name: "idx_task_usage_pending_scope",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_pending_scope ON task_usage_pending_observations(scope_key, expires_at, pending_id)`,
	},
	{
		name: "task_usage_office_obligations",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_office_obligations (
			obligation_id TEXT PRIMARY KEY,
			receipt_id TEXT NOT NULL DEFAULT '',
			usage_event_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
			session_id TEXT NOT NULL DEFAULT '',
			turn_id TEXT NOT NULL DEFAULT '',
			workspace_id TEXT NOT NULL DEFAULT '',
			occurred_at TIMESTAMP NOT NULL,
			payload TEXT NOT NULL DEFAULT '{}',
			status TEXT NOT NULL DEFAULT 'pending',
			attempts INTEGER NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			delivery_receipt_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			delivered_at TIMESTAMP
		)`,
	},
	{
		name: "uniq_task_usage_office_obligations_event",
		sql:  `CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_usage_office_obligations_event ON task_usage_office_obligations(usage_event_id) WHERE usage_event_id <> ''`,
	},
	{
		name: "idx_task_usage_office_obligations_pending",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_office_obligations_pending ON task_usage_office_obligations(status, workspace_id, occurred_at, obligation_id)`,
	},
	{
		name: "task_usage_corrections",
		sql: `CREATE TABLE IF NOT EXISTS task_usage_corrections (
			correction_id TEXT PRIMARY KEY,
			digest TEXT NOT NULL,
			workspace_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL DEFAULT '',
			scope_key TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			previous_digest TEXT NOT NULL DEFAULT '',
			payload TEXT NOT NULL DEFAULT '{}',
			inverse_payload TEXT NOT NULL DEFAULT '{}',
			applied_at TIMESTAMP NOT NULL,
			undone_at TIMESTAMP
		)`,
	},
	{
		name: "uniq_task_usage_corrections_digest",
		sql:  `CREATE UNIQUE INDEX IF NOT EXISTS uniq_task_usage_corrections_digest ON task_usage_corrections(digest)`,
	},
	{
		name: "idx_task_usage_corrections_scope",
		sql:  `CREATE INDEX IF NOT EXISTS idx_task_usage_corrections_scope ON task_usage_corrections(workspace_id, task_id, applied_at)`,
	},
}

func taskUsageRecoveryDDL() string {
	parts := make([]string, 0, len(taskUsageRecoveryStatements))
	for _, statement := range taskUsageRecoveryStatements {
		parts = append(parts, strings.TrimSpace(statement.sql))
	}
	return strings.Join(parts, ";\n") + ";"
}

func (r *Repository) taskUsageRecoverySchemaPresent() (bool, error) {
	return internaldb.TableExistsContext(r.migrationContext(), r.db, "task_usage_pending_writes")
}

func (r *Repository) ensureTaskUsageRecoverySchema() error {
	// Fresh initialization creates the complete schema in one batch. Existing
	// databases are upgraded once with replayable statements.
	present, err := r.taskUsageRecoverySchemaPresent()
	if err == nil && present {
		return nil
	}
	for _, statement := range taskUsageRecoveryStatements {
		if err := r.migrate.Apply(statement.name, statement.sql); err != nil {
			return fmt.Errorf("task usage recovery schema %s: %w", statement.name, err)
		}
	}
	return nil
}
