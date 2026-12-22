package sqlite

import "fmt"

// initAgentProjectWorkerSchema adds the additive project worker lifecycle
// columns and tables. The same statements run on SQLite and PostgreSQL through
// the shared migration helper; all identifiers are TEXT, counters BIGINT, flags
// BOOLEAN and timestamps epoch milliseconds.
func (r *Repository) initAgentProjectWorkerSchema() error {
	migrations := projectWorkerMigrations()
	for _, migration := range migrations {
		if err := r.migrate.Apply(migration.name, migration.stmt); err != nil {
			return fmt.Errorf("apply agent project migration %q: %w", migration.name, err)
		}
	}
	// Existing workers start at generation one with automatic archive disabled.
	if err := r.migrate.Apply("project_worker_reviews.backfill", `
		INSERT INTO project_worker_reviews (worker_task_id, project_id, generation, auto_archive, state, updated_at)
		SELECT t.id, t.agent_project_id, 1, FALSE, 'working', 0
		FROM tasks t
		WHERE COALESCE(t.agent_project_id, '') <> '' AND COALESCE(t.parent_id, '') <> ''
		ON CONFLICT (worker_task_id) DO NOTHING
	`); err != nil {
		return fmt.Errorf("backfill project worker reviews: %w", err)
	}
	return nil
}

func projectWorkerMigrations() []struct{ name, stmt string } {
	return []struct{ name, stmt string }{
		{"agent_projects.delegation_mode", `ALTER TABLE agent_projects ADD COLUMN delegation_mode TEXT NOT NULL DEFAULT 'advisory'`},
		{"agent_projects.next_event_seq", `ALTER TABLE agent_projects ADD COLUMN next_event_seq BIGINT NOT NULL DEFAULT 0`},
		{"project_worker_reviews.table", `CREATE TABLE IF NOT EXISTS project_worker_reviews (
			worker_task_id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			generation BIGINT NOT NULL DEFAULT 1,
			auto_archive BOOLEAN NOT NULL DEFAULT FALSE,
			state TEXT NOT NULL DEFAULT 'working',
			latest_report_id TEXT NOT NULL DEFAULT '',
			blocked_reason TEXT NOT NULL DEFAULT '',
			cleanup_epoch BIGINT NOT NULL DEFAULT 0,
			updated_at BIGINT NOT NULL DEFAULT 0,
			FOREIGN KEY (project_id) REFERENCES agent_projects(id) ON DELETE CASCADE,
			FOREIGN KEY (worker_task_id) REFERENCES tasks(id) ON DELETE CASCADE
		)`},
		{"project_worker_reports.table", `CREATE TABLE IF NOT EXISTS project_worker_reports (
			id TEXT PRIMARY KEY,
			worker_task_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			turn_id TEXT NOT NULL,
			submission_id TEXT NOT NULL,
			summary TEXT NOT NULL,
			artifacts_json TEXT NOT NULL DEFAULT '[]',
			created_at BIGINT NOT NULL,
			UNIQUE (worker_task_id, generation, submission_id),
			FOREIGN KEY (project_id) REFERENCES agent_projects(id) ON DELETE CASCADE
		)`},
		{"project_worker_events.table", `CREATE TABLE IF NOT EXISTS project_worker_events (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			seq BIGINT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			incarnation TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			source_id TEXT NOT NULL,
			delivery TEXT NOT NULL DEFAULT 'pending',
			attempts BIGINT NOT NULL DEFAULT 0,
			last_error TEXT NOT NULL DEFAULT '',
			payload_json TEXT NOT NULL DEFAULT '{}',
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL,
			UNIQUE (project_id, seq),
			UNIQUE (kind, source_id),
			FOREIGN KEY (project_id) REFERENCES agent_projects(id) ON DELETE CASCADE
		)`},
		{"project_queue_receipts.table", `CREATE TABLE IF NOT EXISTS project_queue_receipts (
			event_id TEXT PRIMARY KEY,
			message_id TEXT UNIQUE,
			consumed_at BIGINT
		)`},
		{"project_worker_actions.table", `CREATE TABLE IF NOT EXISTS project_worker_actions (
			worker_task_id TEXT NOT NULL,
			request_id TEXT NOT NULL,
			payload_hash TEXT NOT NULL,
			result_json TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			PRIMARY KEY (worker_task_id, request_id)
		)`},
		{"project_worker_handoffs.table", `CREATE TABLE IF NOT EXISTS project_worker_handoffs (
			report_id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			worker_task_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			summary TEXT NOT NULL,
			artifacts_json TEXT NOT NULL DEFAULT '[]',
			accepted_at BIGINT NOT NULL,
			archive_state TEXT NOT NULL DEFAULT 'pending',
			UNIQUE (worker_task_id, generation),
			FOREIGN KEY (project_id) REFERENCES agent_projects(id) ON DELETE CASCADE
		)`},
		{"idx_project_worker_events_pending", `CREATE INDEX IF NOT EXISTS idx_project_worker_events_pending ON project_worker_events(project_id, delivery, seq)`},
		{"idx_project_worker_reviews_cleanup", `CREATE INDEX IF NOT EXISTS idx_project_worker_reviews_cleanup ON project_worker_reviews(project_id, state)`},
		{"idx_project_worker_handoffs_history", `CREATE INDEX IF NOT EXISTS idx_project_worker_handoffs_history ON project_worker_handoffs(project_id, accepted_at, report_id)`},
	}
}
