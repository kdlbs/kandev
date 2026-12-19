CREATE TABLE agent_continuation_summaries (
		agent_profile_id  TEXT NOT NULL,
		scope             TEXT NOT NULL,
		content           TEXT NOT NULL DEFAULT '',
		content_tokens    INTEGER NOT NULL DEFAULT 0,
		updated_at        TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_by_run_id TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (agent_profile_id, scope)
	);
CREATE TABLE agent_delivery_cleanup_jobs (
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			retired_at TIMESTAMP NOT NULL,
			phase TEXT NOT NULL,
			last_stream_id TEXT NOT NULL DEFAULT '',
			last_sequence BIGINT NOT NULL DEFAULT 0,
			last_submission_id TEXT NOT NULL DEFAULT '',
			last_effect_key TEXT NOT NULL DEFAULT '',
			error_code TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY (session_id, incarnation_id)
		);
CREATE TABLE agent_delivery_cursors (
			stream_id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			harness_generation BIGINT NOT NULL,
			received_sequence BIGINT NOT NULL DEFAULT 0,
			projected_sequence BIGINT NOT NULL DEFAULT 0,
			message_segment_boundary_sequence BIGINT CHECK (message_segment_boundary_sequence IS NULL OR message_segment_boundary_sequence >= 0),
			remote_high_water BIGINT NOT NULL DEFAULT 0,
			updated_at TIMESTAMP NOT NULL
		, retired_sequence BIGINT NOT NULL DEFAULT 0 CHECK (retired_sequence >= 0));
CREATE TABLE agent_delivery_effects (
			effect_key TEXT PRIMARY KEY,
			stream_id TEXT NOT NULL,
			sequence BIGINT NOT NULL,
			effect_type TEXT NOT NULL,
			state TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			session_id TEXT NOT NULL DEFAULT '',
			incarnation_id TEXT NOT NULL DEFAULT '',
			harness_generation BIGINT NOT NULL DEFAULT 0,
			submission_id TEXT NOT NULL DEFAULT '',
			turn_id TEXT NOT NULL DEFAULT '',
			outcome TEXT NOT NULL DEFAULT ''
		);
CREATE TABLE agent_delivery_inbox (
			stream_id TEXT NOT NULL,
			sequence BIGINT NOT NULL,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			harness_generation BIGINT NOT NULL,
			task_id TEXT NOT NULL DEFAULT '',
			execution_id TEXT NOT NULL DEFAULT '',
			session_notice_key TEXT NOT NULL DEFAULT '',
			submission_id TEXT NOT NULL DEFAULT '',
			event_type TEXT NOT NULL,
			payload BLOB NOT NULL,
			terminal INTEGER NOT NULL DEFAULT 0,
			received_at TIMESTAMP NOT NULL,
			projected_at TIMESTAMP,
			canonical_message_id TEXT NOT NULL DEFAULT '', content_hash TEXT NOT NULL DEFAULT '', hash_version INTEGER NOT NULL DEFAULT 0, payload_pruned_at TIMESTAMP, payload_bytes BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (stream_id, sequence)
		);
CREATE TABLE agent_delivery_retention_state (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			format_version INTEGER NOT NULL,
			pruning_started_at TIMESTAMP,
			sweep_phase TEXT NOT NULL DEFAULT '',
			last_session_id TEXT NOT NULL DEFAULT '',
			last_stream_id TEXT NOT NULL DEFAULT '',
			last_sequence BIGINT NOT NULL DEFAULT 0 CHECK (last_sequence >= 0),
			last_submission_id TEXT NOT NULL DEFAULT '',
			last_effect_key TEXT NOT NULL DEFAULT '',
			updated_at TIMESTAMP NOT NULL
		, event_sweep_phase TEXT NOT NULL DEFAULT '', last_compaction_at TIMESTAMP, last_compaction_stream_id TEXT NOT NULL DEFAULT '', last_compaction_sequence BIGINT NOT NULL DEFAULT 0);
CREATE TABLE agent_delivery_submissions (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			harness_generation BIGINT NOT NULL,
			owner_generation BIGINT NOT NULL,
			dispatch_attempt_id TEXT NOT NULL DEFAULT '',
			payload_hash TEXT NOT NULL,
			payload BLOB NOT NULL,
			state TEXT NOT NULL,
			outcome TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		, payload_pruned_at TIMESTAMP, payload_bytes BIGINT NOT NULL DEFAULT 0, fully_settled_at TIMESTAMP, terminal_stream_id TEXT NOT NULL DEFAULT '', terminal_sequence BIGINT NOT NULL DEFAULT 0, terminal_turn_id TEXT NOT NULL DEFAULT '');
CREATE TABLE agent_profile_mcp_configs (
		profile_id TEXT PRIMARY KEY,
		enabled INTEGER NOT NULL DEFAULT 0,
		servers_json TEXT NOT NULL DEFAULT '{}',
		meta_json TEXT NOT NULL DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (profile_id) REFERENCES agent_profiles(id) ON DELETE CASCADE
	);
CREATE TABLE agent_profile_orders (
		agent_id TEXT PRIMARY KEY,
		revision INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
	);
CREATE TABLE agent_profiles (
		id TEXT PRIMARY KEY,
		agent_id TEXT NOT NULL,
		name TEXT NOT NULL,
		agent_display_name TEXT NOT NULL,
		model TEXT NOT NULL DEFAULT '',
		mode TEXT DEFAULT NULL,
		migrated_from TEXT DEFAULT NULL,
		auto_approve INTEGER NOT NULL DEFAULT 0,
		dangerously_skip_permissions INTEGER NOT NULL DEFAULT 0,
		allow_indexing INTEGER NOT NULL DEFAULT 1,
		cli_passthrough INTEGER NOT NULL DEFAULT 0,
		enabled INTEGER NOT NULL DEFAULT 1,
		user_modified INTEGER NOT NULL DEFAULT 0,
		plan TEXT DEFAULT '',
		cli_flags TEXT DEFAULT NULL,
		env_vars TEXT NOT NULL DEFAULT '[]',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		deleted_at TIMESTAMP,
		workspace_id TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT '',
		icon TEXT NOT NULL DEFAULT '',
		reports_to TEXT NOT NULL DEFAULT '',
		skill_ids TEXT NOT NULL DEFAULT '[]',
		desired_skills TEXT NOT NULL DEFAULT '[]',
		custom_prompt TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'idle'
			CHECK (status IN ('idle','working','paused','stopped','pending_approval')),
		pause_reason TEXT NOT NULL DEFAULT '',
		working_run_id TEXT NOT NULL DEFAULT '',
		last_run_finished_at TIMESTAMP,
		max_concurrent_sessions INTEGER NOT NULL DEFAULT 1,
		cooldown_sec INTEGER NOT NULL DEFAULT 0,
		skip_idle_runs INTEGER NOT NULL DEFAULT 0,
		consecutive_failures INTEGER NOT NULL DEFAULT 0,
		failure_threshold INTEGER NOT NULL DEFAULT 3,
		executor_preference TEXT NOT NULL DEFAULT '',
		execution_agent_profile_id TEXT NOT NULL DEFAULT '',
		execution_grade TEXT NOT NULL DEFAULT '',
		budget_monthly_cents INTEGER NOT NULL DEFAULT 0,
		settings TEXT NOT NULL DEFAULT '{}',
		permissions TEXT NOT NULL DEFAULT '{}',
		command_prefix TEXT NOT NULL DEFAULT '',
		provider_kind TEXT NOT NULL DEFAULT '',
		provider_base_url TEXT NOT NULL DEFAULT '',
		provider_api_key_secret_id TEXT NOT NULL DEFAULT '',
		provider_api_key_workspace_slot_id TEXT NOT NULL DEFAULT '',
		cursor_mcp_auth_enabled INTEGER NOT NULL DEFAULT 1,
		cursor_plugins_mcp_enabled INTEGER NOT NULL DEFAULT 1,
		mcp_selection_mode TEXT NOT NULL DEFAULT 'inherit',
		mcp_selected_servers TEXT NOT NULL DEFAULT '[]',
		copilot_selected_plugins TEXT NOT NULL DEFAULT '[]',
		sort_order INTEGER NOT NULL DEFAULT 0, fallback_model TEXT NOT NULL DEFAULT '', auto_fallback INTEGER NOT NULL DEFAULT 0, require_exact_model INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (agent_id) REFERENCES agents(id) ON DELETE CASCADE
	);
CREATE TABLE agent_wakeup_requests (
		id                    TEXT PRIMARY KEY,
		agent_profile_id      TEXT NOT NULL,
		source                TEXT NOT NULL,
		reason                TEXT NOT NULL DEFAULT '',
		payload               TEXT NOT NULL DEFAULT '{}',
		status                TEXT NOT NULL,
		coalesced_count       INTEGER NOT NULL DEFAULT 1,
		idempotency_key       TEXT,
		run_id                TEXT NOT NULL DEFAULT '',
		requested_at          TIMESTAMP NOT NULL,
		claimed_at            TIMESTAMP,
		finished_at           TIMESTAMP,
		causation_id          TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE agents (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		workspace_id TEXT DEFAULT NULL,
		supports_mcp INTEGER NOT NULL DEFAULT 0,
		mcp_config_path TEXT DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	, tui_config TEXT DEFAULT NULL);
CREATE TABLE auth_api_tokens (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			prefix TEXT NOT NULL,
			token_sha256 TEXT NOT NULL UNIQUE,
			created_at DATETIME NOT NULL,
			last_used_at DATETIME,
			expires_at DATETIME
		);
CREATE TABLE auth_external_agent_grants (
			token_id TEXT PRIMARY KEY NOT NULL,
			workspace_mode TEXT NOT NULL,
			access TEXT NOT NULL,
			workspace_ids_json TEXT NOT NULL,
			management_grants_json TEXT NOT NULL,
			FOREIGN KEY (token_id) REFERENCES auth_api_tokens(id) ON DELETE CASCADE
		);
CREATE TABLE auth_hostname_cache (
		ip TEXT PRIMARY KEY,
		hostname TEXT NOT NULL DEFAULT '',
		resolved_at TEXT NOT NULL
	);
CREATE TABLE auth_identities (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			provider TEXT NOT NULL DEFAULT 'local',
			subject TEXT NOT NULL DEFAULT '',
			password_hash TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL,
			UNIQUE (user_id, provider),
			UNIQUE (provider, subject)
		);
CREATE TABLE auth_invites (
			id TEXT PRIMARY KEY,
			token_sha256 TEXT NOT NULL UNIQUE,
			email TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT 'member',
			created_by TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			used_by TEXT,
			used_at DATETIME
		, org_id TEXT NOT NULL DEFAULT '');
CREATE TABLE auth_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_sha256 TEXT NOT NULL UNIQUE,
			created_at DATETIME NOT NULL,
			expires_at DATETIME NOT NULL,
			last_seen_at DATETIME NOT NULL,
			user_agent TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT ''
		);
CREATE TABLE automation_credential_choices (
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		profile_id TEXT NOT NULL DEFAULT '',
		repository_id TEXT NOT NULL DEFAULT '',
		env_key TEXT NOT NULL,
		secret_id TEXT NOT NULL,
		source_secret_id TEXT NOT NULL DEFAULT '',
		source_updated_at DATETIME,
		workspace_owner_updated_at DATETIME,
		workspace_owner_revision BIGINT NOT NULL DEFAULT 0,
		creator_user_id TEXT NOT NULL DEFAULT '',
		grantor_user_id TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL,
		revision BIGINT NOT NULL DEFAULT 1,
		secret_name TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (automation_id, kind, profile_id, repository_id, env_key)
	);
CREATE TABLE automation_managed_schedule_operations (
		operation_id TEXT PRIMARY KEY,
		payload_digest TEXT NOT NULL,
		automation_id TEXT NOT NULL,
		operation TEXT NOT NULL,
		resource_revision INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL
	);
CREATE TABLE automation_pr_continuations (
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		pr_subject TEXT NOT NULL,
		repo_owner TEXT NOT NULL,
		repo_name TEXT NOT NULL,
		pr_number INTEGER NOT NULL,
		task_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (automation_id, pr_subject)
	);
CREATE TABLE automation_pr_observations (
		trigger_id TEXT NOT NULL REFERENCES automation_triggers(id) ON DELETE CASCADE,
		repo_owner TEXT NOT NULL,
		repo_name TEXT NOT NULL,
		pr_number INTEGER NOT NULL,
		head_sha TEXT NOT NULL,
		requested TEXT NOT NULL DEFAULT '[]',
		review_generation BIGINT NOT NULL DEFAULT 0,
		pending_review_generation BIGINT NOT NULL DEFAULT 0,
		pending_review_reviewers TEXT NOT NULL DEFAULT '[]',
		pending_head_sha TEXT NOT NULL DEFAULT '',
		pending_since DATETIME,
		tracked_events TEXT NOT NULL DEFAULT '',
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (trigger_id, repo_owner, repo_name, pr_number)
	);
CREATE TABLE automation_repositories (
		id TEXT PRIMARY KEY,
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		repository_id TEXT NOT NULL,
		base_branch TEXT NOT NULL DEFAULT '',
		position INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		UNIQUE(automation_id, repository_id)
	);
CREATE TABLE automation_retry_event_receipts (
		event_id TEXT PRIMARY KEY,
		run_id TEXT REFERENCES automation_runs(id) ON DELETE SET NULL,
		snapshot_version BIGINT NOT NULL DEFAULT 1,
		accepted_at DATETIME NOT NULL
	);
CREATE TABLE automation_retry_groups (
		id TEXT PRIMARY KEY,
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		trigger_id TEXT NOT NULL DEFAULT '',
		trigger_ids TEXT NOT NULL DEFAULT '[]',
		generation BIGINT NOT NULL DEFAULT 1,
		state TEXT NOT NULL DEFAULT 'live',
		superseded_by_run_id TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE automation_retry_launch_protocols (
 run_id TEXT PRIMARY KEY,
  task_id TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL
 );
CREATE TABLE automation_retry_launches (
  run_id TEXT PRIMARY KEY,
  automation_id TEXT NOT NULL,
  group_generation BIGINT NOT NULL,
  task_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  turn_id TEXT NOT NULL,
  submission_id TEXT NOT NULL,
  state TEXT NOT NULL,
  token TEXT NOT NULL DEFAULT '',
  execution_id TEXT NOT NULL DEFAULT '',
  cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
 );
CREATE TABLE automation_retry_outbox (
		event_id TEXT PRIMARY KEY,
		run_id TEXT REFERENCES automation_runs(id) ON DELETE SET NULL,
		snapshot_version BIGINT NOT NULL DEFAULT 1,
		payload_hash TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'pending',
		lease_token TEXT NOT NULL DEFAULT '',
		lease_expires_at DATETIME,
		enqueued_at DATETIME,
		acknowledged_at DATETIME,
		attempts INTEGER NOT NULL DEFAULT 0,
		safe_error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE automation_run_operations (
		operation_id TEXT PRIMARY KEY,
		intent_id TEXT NOT NULL REFERENCES automation_run_task_intents(intent_id),
		run_id TEXT REFERENCES automation_runs(id) ON DELETE SET NULL,
		group_generation BIGINT NOT NULL DEFAULT 0,
		operation_kind TEXT NOT NULL,
		state TEXT NOT NULL,
		lease_token TEXT NOT NULL DEFAULT '',
		lease_expires_at DATETIME,
		external_task_id TEXT NOT NULL DEFAULT '',
		external_session_id TEXT NOT NULL DEFAULT '',
		external_turn_id TEXT NOT NULL DEFAULT '',
		result_json TEXT NOT NULL DEFAULT '{}',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE(intent_id, group_generation, operation_kind)
	);
CREATE TABLE automation_run_task_intents (
		intent_id TEXT PRIMARY KEY,
		run_id TEXT REFERENCES automation_runs(id) ON DELETE SET NULL,
		task_id TEXT,
		state TEXT NOT NULL,
		group_generation BIGINT NOT NULL DEFAULT 0,
		automation_deleted_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE automation_runs (
		id TEXT PRIMARY KEY,
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		protected_creator_user_id TEXT NOT NULL DEFAULT '',
		trigger_id TEXT NOT NULL,
		trigger_type TEXT NOT NULL,
		task_id TEXT DEFAULT '',
		managed_conversation_id TEXT NOT NULL DEFAULT '',
		managed_destination_installation_id TEXT NOT NULL DEFAULT '',
		managed_destination_plugin_id TEXT NOT NULL DEFAULT '',
		managed_destination_instance_key TEXT NOT NULL DEFAULT '',
		managed_destination_revision INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL,
		dedup_key TEXT DEFAULT '',
		trigger_data TEXT NOT NULL DEFAULT '{}',
		error_message TEXT DEFAULT '',
		session_id TEXT DEFAULT '',
		turn_id TEXT DEFAULT '',
		thread_action TEXT DEFAULT '',
		thread_reason TEXT DEFAULT '',
		display_title TEXT DEFAULT '',
		dedup_reason TEXT DEFAULT '',
		repository_reason TEXT DEFAULT '',
		managed_input_id TEXT NOT NULL DEFAULT '',
		delivery_status TEXT NOT NULL DEFAULT '',
		managed_delivery_attempts INTEGER NOT NULL DEFAULT 0,
		retry_group_id TEXT NOT NULL DEFAULT '',
		retry_parent_run_id TEXT NOT NULL DEFAULT '',
		attempt_number BIGINT NOT NULL DEFAULT 1,
		retry_state TEXT NOT NULL DEFAULT 'none',
		retry_scheduled_at DATETIME,
		retry_claimed_at DATETIME,
		retry_claim_expires_at DATETIME,
		retry_claim_token TEXT NOT NULL DEFAULT '',
		retry_group_generation BIGINT NOT NULL DEFAULT 0,
		retry_cancelled_at DATETIME,
		retry_base_title TEXT NOT NULL DEFAULT '',
		retry_failure_phase TEXT NOT NULL DEFAULT '',
		retry_failure_class TEXT NOT NULL DEFAULT '',
		retry_task_intent_id TEXT NOT NULL DEFAULT '',
		retry_policy_snapshot TEXT NOT NULL DEFAULT '{}',
		retry_trigger_snapshot TEXT NOT NULL DEFAULT '{}',
		retry_launch_config_snapshot TEXT NOT NULL DEFAULT '{}',
		retry_launch_config_version BIGINT NOT NULL DEFAULT 1,
		retry_resolved_prompt TEXT NOT NULL DEFAULT '',
		retry_resolved_title TEXT NOT NULL DEFAULT '',
		retry_resolved_trigger_timestamp DATETIME,
		retry_continuation_snapshot TEXT NOT NULL DEFAULT '{}',
		credential_choices_snapshot TEXT NOT NULL DEFAULT '[]',
		automation_revision BIGINT NOT NULL DEFAULT 0,
		trigger_revision BIGINT NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL
	);
CREATE TABLE automation_task_cleanup_jobs (
		task_id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		automation_id TEXT NOT NULL,
		protected_creator_user_id TEXT NOT NULL DEFAULT '',
		last_error TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE automation_triggers (
		id TEXT PRIMARY KEY,
		automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
		type TEXT NOT NULL,
		config TEXT NOT NULL DEFAULT '{}',
		trigger_revision BIGINT NOT NULL DEFAULT 0,
		enabled BOOLEAN DEFAULT 1,
		last_evaluated_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE automation_webhook_bindings (
 id TEXT PRIMARY KEY, trigger_id TEXT NOT NULL UNIQUE REFERENCES automation_triggers(id) ON DELETE CASCADE,
 automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE, workspace_id TEXT NOT NULL,
 revision TEXT NOT NULL, connection_id TEXT NOT NULL, connection_revision TEXT NOT NULL, secret_id TEXT NOT NULL);
CREATE TABLE automation_webhook_receipts (
 id TEXT PRIMARY KEY, binding_id TEXT NOT NULL REFERENCES automation_webhook_bindings(id) ON DELETE CASCADE,
 automation_id TEXT NOT NULL REFERENCES automations(id) ON DELETE CASCADE,
 revision TEXT NOT NULL, identity TEXT NOT NULL, state TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
 payload TEXT NOT NULL DEFAULT '{}', run_id TEXT NOT NULL DEFAULT '', created_at BIGINT NOT NULL, finished_at BIGINT NOT NULL DEFAULT 0, attempt_count INTEGER NOT NULL DEFAULT 0, next_attempt_at BIGINT NOT NULL DEFAULT 0,
 UNIQUE(binding_id, identity));
CREATE TABLE automation_webhook_secret_cleanup (secret_id TEXT PRIMARY KEY);
CREATE TABLE automations (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		task_mode TEXT NOT NULL DEFAULT 'automation_run',
		managed_owner_installation_id TEXT NOT NULL DEFAULT '',
		managed_destination_installation_id TEXT NOT NULL DEFAULT '',
		managed_destination_conversation_id TEXT NOT NULL DEFAULT '',
		managed_destination_plugin_id TEXT NOT NULL DEFAULT '',
		managed_destination_instance_key TEXT NOT NULL DEFAULT '',
		managed_destination_revision INTEGER NOT NULL DEFAULT 0,
		resource_revision INTEGER NOT NULL DEFAULT 1,
		repository_mode TEXT NOT NULL DEFAULT 'none',
		repository_id TEXT NOT NULL DEFAULT '',
		prompt TEXT DEFAULT '',
		task_title_template TEXT DEFAULT '',
		-- execution_mode is retained so existing rows need no migration. The
		-- task/run choice is withdrawn: no firing path consults it. The one
		-- surviving reader is the migration notice, which derives a single
		-- boolean from it (see automationColumns). New rows are written with
		-- an explicit '' — the 'task' DEFAULT below only ever describes rows
		-- that predate the withdrawal.
		execution_mode TEXT NOT NULL DEFAULT 'task',
		enabled BOOLEAN DEFAULT 1,
		max_concurrent_runs INTEGER DEFAULT 1,
		continuation_policy TEXT NOT NULL DEFAULT 'new_task',
		continuation_task_id TEXT DEFAULT '',
		webhook_secret TEXT DEFAULT '',
		retry_policy TEXT NOT NULL DEFAULT '{}',
		plugin_tools TEXT NOT NULL DEFAULT '[]',
 mcp_selection TEXT NOT NULL DEFAULT 'null',
 mcp_selection_revision BIGINT NOT NULL DEFAULT 0,
		automation_revision BIGINT NOT NULL DEFAULT 0,
		last_triggered_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, follow_up_prompt TEXT NOT NULL DEFAULT '', pr_continuation_step_id TEXT NOT NULL DEFAULT '', pr_merged_action TEXT NOT NULL DEFAULT 'keep', pr_closed_action TEXT NOT NULL DEFAULT 'keep', created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE canvas_creation_authority (
  canvas_id TEXT PRIMARY KEY,
  owner_user_id TEXT NOT NULL,
  creating_session_id TEXT NOT NULL,
  policy_version INTEGER NOT NULL,
  consumed_at TEXT NOT NULL DEFAULT ''
);
CREATE TABLE canvas_install_receipts (
  preparation_id TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  canvas_id TEXT NOT NULL UNIQUE,
  workspace_id TEXT NOT NULL,
  package_id TEXT NOT NULL,
  package_version TEXT NOT NULL,
  package_digest TEXT NOT NULL,
  source_id TEXT NOT NULL DEFAULT '',
  repository_url TEXT NOT NULL DEFAULT '',
  origin_kind TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE canvas_lifecycle_admission (
  id INTEGER PRIMARY KEY,
  version INTEGER NOT NULL
);
CREATE TABLE canvas_lifecycle_metadata (
  id TEXT PRIMARY KEY,
  plugin_instance_id TEXT NOT NULL UNIQUE,
  workspace_id TEXT NOT NULL,
  task_id TEXT NOT NULL DEFAULT '',
  origin_task_id TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL,
  created_by_session_id TEXT NOT NULL DEFAULT '',
  promoted_by_user_id TEXT NOT NULL DEFAULT '',
  promoted_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE clarification_inbox_sidecar (
		user_id TEXT NOT NULL,
		pending_id TEXT NOT NULL,
		state TEXT NOT NULL,
		snooze_until TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (user_id, pending_id)
	);
CREATE TABLE control_server_records (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		endpoint TEXT NOT NULL,
		server_identity TEXT NOT NULL,
		credential_secret_id TEXT NOT NULL,
		capabilities TEXT NOT NULL DEFAULT '[]',
		diagnostic_log_path TEXT NOT NULL,
		process_id INTEGER NOT NULL DEFAULT 0,
		process_group_id INTEGER NOT NULL DEFAULT 0,
		process_session_id INTEGER NOT NULL DEFAULT 0,
		process_birth_token TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE conversation_session_revisions (
			session_id TEXT PRIMARY KEY,
			revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0),
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE coordinator_activity (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		action_class TEXT NOT NULL,
		outcome TEXT NOT NULL,
		"authorization" TEXT NOT NULL,
		target_task_id TEXT,
		proposal_id TEXT,
		actor_user_id TEXT,
		reason_code TEXT,
		detail TEXT NOT NULL DEFAULT '',
		refusal_count INTEGER NOT NULL DEFAULT 1,
		edited INTEGER NOT NULL DEFAULT FALSE,
		undone_at DATETIME,
		undone_by TEXT,
		undo_of_id TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, unattended_turn_id TEXT, turn_id TEXT);
CREATE TABLE coordinator_class_changes (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		class TEXT NOT NULL,
		from_value TEXT NOT NULL,
		to_value TEXT NOT NULL,
		changed_by TEXT,
		reason TEXT,
		changed_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_class_reviews (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		class TEXT NOT NULL,
		reviewed_by TEXT NOT NULL,
		reviewed_at DATETIME NOT NULL,
		window_start DATETIME NOT NULL,
		window_end DATETIME NOT NULL,
		row_count INTEGER NOT NULL
	);
CREATE TABLE coordinator_dream_items (
		id TEXT PRIMARY KEY,
		dream_id TEXT NOT NULL,
		position INTEGER NOT NULL,
		kind TEXT NOT NULL,
		text TEXT NOT NULL,
		target_id TEXT NOT NULL DEFAULT '',
		cited_turn_ids TEXT NOT NULL DEFAULT '[]',
		gate TEXT NOT NULL,
		replay_id TEXT,
		replay_verdict TEXT NOT NULL DEFAULT '',
		replay_reason TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE coordinator_dream_ratings (
		item_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		rating TEXT NOT NULL,
		rated_at DATETIME NOT NULL,
		PRIMARY KEY (item_id, user_id)
	);
CREATE TABLE coordinator_dreams (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		status TEXT NOT NULL,
		reason TEXT NOT NULL DEFAULT '',
		window_start DATETIME NOT NULL,
		window_end DATETIME NOT NULL,
		input_hash TEXT NOT NULL DEFAULT '',
		turn_ids TEXT NOT NULL DEFAULT '[]',
		considered TEXT NOT NULL DEFAULT '[]',
		model TEXT NOT NULL DEFAULT '',
		cost_subcents INTEGER,
		episode_task_id TEXT,
		episode_session_id TEXT,
		episode_archived_at DATETIME,
		started_at DATETIME NOT NULL,
		refreshed_at DATETIME NOT NULL,
		finished_at DATETIME
	);
CREATE TABLE coordinator_feedback (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		proposal_id TEXT NOT NULL,
		turn_id TEXT,
		user_id TEXT NOT NULL,
		reason_code TEXT NOT NULL DEFAULT 'none',
		proposal_kind TEXT NOT NULL DEFAULT '',
		to_step_id TEXT NOT NULL DEFAULT '',
		transition_key TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_goals (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		due_on TEXT,
		status TEXT NOT NULL DEFAULT 'active',
		criteria_json TEXT NOT NULL DEFAULT '[]',
		baseline_json TEXT NOT NULL DEFAULT '{}',
		set_at DATETIME NOT NULL,
		met_at DATETIME,
		met_by TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_moveback_seen (
		history_row_id BIGINT NOT NULL,
		coordinator_id TEXT NOT NULL,
		seen_at DATETIME NOT NULL,
		state TEXT NOT NULL DEFAULT 'judged',
		PRIMARY KEY (history_row_id, coordinator_id)
	);
CREATE TABLE coordinator_outcomes (
		proposal_id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		turn_id TEXT,
		kind TEXT NOT NULL,
		decision TEXT NOT NULL,
		automatic INTEGER NOT NULL DEFAULT FALSE,
		decided_at DATETIME NOT NULL,
		edited_fields TEXT NOT NULL DEFAULT '[]',
		reason_code TEXT NOT NULL DEFAULT 'none',
		task_id TEXT,
		task_result TEXT,
		cost_subcents INTEGER,
		reopen_count INTEGER NOT NULL DEFAULT 0,
		approved_at DATETIME,
		merged_at DATETIME,
		last_step_id TEXT NOT NULL DEFAULT '',
		final INTEGER NOT NULL DEFAULT FALSE,
		graded_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_pending_changes (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		proposal_id TEXT NOT NULL UNIQUE,
		field TEXT NOT NULL,
		base_value TEXT NOT NULL,
		new_value TEXT NOT NULL,
		status TEXT NOT NULL,
		decided_by TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_proposals (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		status TEXT NOT NULL,
		spec_json TEXT NOT NULL,
		final_spec_json TEXT,
		claimed_at DATETIME,
		claim_token TEXT,
		task_id TEXT,
		error TEXT,
		reject_reason TEXT,
		decided_by TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, kind TEXT NOT NULL DEFAULT 'create_task', target_task_id TEXT, standing_order_ids TEXT NOT NULL DEFAULT '[]', starts_agent INTEGER NOT NULL DEFAULT FALSE, outcome_json TEXT, reply_text TEXT, reply_delivered_at DATETIME, reply_delivery_claimed_at DATETIME, in_reply_to TEXT, decided_automatically INTEGER NOT NULL DEFAULT 0, claimed_automatically INTEGER NOT NULL DEFAULT 0, automatic_at DATETIME, turn_id TEXT);
CREATE TABLE coordinator_replay_results (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		status TEXT NOT NULL,
		dream_id TEXT,
		item_id TEXT,
		candidate_hash TEXT NOT NULL DEFAULT '',
		baseline_hash TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		prompt_version TEXT NOT NULL DEFAULT '',
		cases TEXT NOT NULL DEFAULT '[]',
		candidate_score INTEGER,
		baseline_score INTEGER,
		heldout_candidate_score INTEGER,
		heldout_baseline_score INTEGER,
		cases_ran_candidate INTEGER NOT NULL DEFAULT 0,
		cases_ran_baseline INTEGER NOT NULL DEFAULT 0,
		cases_compared INTEGER NOT NULL DEFAULT 0,
		heldout_compared INTEGER NOT NULL DEFAULT 0,
		cited_turn_ids TEXT NOT NULL DEFAULT '[]',
		flips TEXT NOT NULL DEFAULT '[]',
		unmatched_candidate INTEGER NOT NULL DEFAULT 0,
		unmatched_baseline INTEGER NOT NULL DEFAULT 0,
		guard TEXT NOT NULL DEFAULT '',
		verdict TEXT NOT NULL DEFAULT '',
		reason TEXT NOT NULL DEFAULT '',
		cost_subcents INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		finished_at DATETIME
	);
CREATE TABLE coordinator_stalls (
		task_id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		stalled_for_ms INTEGER NOT NULL,
		last_event_at DATETIME NOT NULL,
		detected_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_standing_orders (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		text TEXT NOT NULL,
		created_by TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		retired_at DATETIME,
		retired_by TEXT,
		source_proposal_id TEXT,
		last_applied_at DATETIME
	);
CREATE TABLE coordinator_turn_calls (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		turn_id TEXT NOT NULL,
		action TEXT NOT NULL,
		target_task_id TEXT,
		allowed INTEGER NOT NULL,
		recorded_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_turn_snapshots (
		hash TEXT PRIMARY KEY,
		body TEXT NOT NULL,
		created_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_turns (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		session_turn_id TEXT NOT NULL,
		"trigger" TEXT NOT NULL,
		wake_kinds TEXT NOT NULL DEFAULT '[]',
		agent_profile_id TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		harness TEXT NOT NULL DEFAULT '',
		config_revision INTEGER NOT NULL DEFAULT 0,
		policy_revision INTEGER NOT NULL DEFAULT 0,
		prompt_hash TEXT NOT NULL DEFAULT '',
		snapshot_hash TEXT NOT NULL DEFAULT '',
		watch_scope TEXT NOT NULL DEFAULT 'all',
		watch_ids TEXT NOT NULL DEFAULT '[]',
		started_at DATETIME NOT NULL,
		finished_at DATETIME,
		outcome TEXT,
		verdict TEXT,
		calls_truncated INTEGER NOT NULL DEFAULT FALSE
	);
CREATE TABLE coordinator_unattended_denials (
		turn_id TEXT NOT NULL,
		pending_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		PRIMARY KEY (turn_id, pending_id)
	);
CREATE TABLE coordinator_unattended_turns (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		conversation_task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		message_id TEXT,
		session_turn_id TEXT,
		wake_count INTEGER NOT NULL,
		denied_permissions INTEGER NOT NULL DEFAULT 0,
		start_ceiling_subcents BIGINT NOT NULL,
		stop_requested_at DATETIME,
		outcome TEXT,
		cost_subcents BIGINT,
		started_at DATETIME NOT NULL,
		finished_at DATETIME
	, reserved_turn_id TEXT, pause_requested_at DATETIME, pause_cancel_at DATETIME, ledger_turn_id TEXT);
CREATE TABLE coordinator_wakes (
		id TEXT PRIMARY KEY,
		coordinator_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		episode_key TEXT NOT NULL,
		status TEXT NOT NULL,
		turn_id TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE coordinator_watch_projects (
		coordinator_id TEXT NOT NULL,
		entry_kind TEXT NOT NULL,
		entry_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		PRIMARY KEY (coordinator_id, entry_kind, entry_id)
	);
CREATE TABLE coordinator_watches (
		coordinator_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		created_at DATETIME NOT NULL,
		PRIMARY KEY (coordinator_id, workflow_id)
	);
CREATE TABLE coordinators (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		context TEXT NOT NULL DEFAULT '',
		conversation_task_id TEXT,
		config_revision INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, policy_json TEXT, policy_revision INTEGER NOT NULL DEFAULT 0, watch_scope TEXT NOT NULL DEFAULT 'all', project_scope TEXT NOT NULL DEFAULT 'all', include_no_repository INTEGER NOT NULL DEFAULT 0, autonomy_enabled INTEGER NOT NULL DEFAULT 0, cost_ceiling_subcents BIGINT, paused_at DATETIME, paused_by TEXT, task_agent_profile_id TEXT NOT NULL DEFAULT '', task_executor_profile_id TEXT NOT NULL DEFAULT '', shadow_dream_enabled INTEGER NOT NULL DEFAULT 0);
CREATE TABLE custom_prompts (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			content TEXT NOT NULL,
			builtin INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		, source TEXT NOT NULL DEFAULT 'manual', source_path TEXT NOT NULL DEFAULT '', alternate_content TEXT NOT NULL DEFAULT '', conflict INTEGER NOT NULL DEFAULT 0);
CREATE TABLE desktop_discovery_migration (
		id INTEGER PRIMARY KEY,
		home_confirmation_required INTEGER NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE desktop_discovery_roots (
		id TEXT PRIMARY KEY,
		path TEXT NOT NULL UNIQUE,
		display_path TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'connected',
		last_scan_at TIMESTAMP,
		last_failure_at TIMESTAMP,
		last_failure_code TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE dynamic_agent_profiles (
		profile_id TEXT PRIMARY KEY,
		version INTEGER NOT NULL DEFAULT 1,
		midturn_failover_enabled INTEGER NOT NULL DEFAULT 0,
		tiers_activation TEXT DEFAULT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (profile_id) REFERENCES agent_profiles(id) ON DELETE CASCADE
	);
CREATE TABLE dynamic_agent_routes (
		dynamic_profile_id TEXT NOT NULL,
		position INTEGER NOT NULL,
		execution_profile_id TEXT NOT NULL,
		enabled INTEGER NOT NULL DEFAULT 1,
		rules_json TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (dynamic_profile_id, position),
		FOREIGN KEY (dynamic_profile_id) REFERENCES dynamic_agent_profiles(profile_id) ON DELETE CASCADE,
		FOREIGN KEY (execution_profile_id) REFERENCES agent_profiles(id) ON DELETE RESTRICT
	);
CREATE TABLE dynamic_installation_keys (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			key_bytes BLOB NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE dynamic_resource_circuits (
			resource_key TEXT PRIMARY KEY,
			state TEXT NOT NULL,
			until_at TIMESTAMP,
			code TEXT NOT NULL DEFAULT '',
			probe_until TIMESTAMP,
			failure_count INTEGER NOT NULL DEFAULT 0,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE "dynamic_route_attempts" (
   id TEXT PRIMARY KEY, session_id TEXT REFERENCES task_sessions(id) ON DELETE CASCADE, route_id TEXT,
   logical_profile_id TEXT NOT NULL, execution_profile_id TEXT NOT NULL DEFAULT '',
   route_generation BIGINT NOT NULL, profile_version BIGINT NOT NULL, reason TEXT NOT NULL DEFAULT '',
   created_at TIMESTAMP NOT NULL, selection_ordinal BIGINT, history_profile_id TEXT, UNIQUE (session_id, route_generation),
   CHECK ((session_id IS NOT NULL AND route_id IS NULL) OR (session_id IS NULL AND route_id IS NOT NULL AND route_id <> ''))
  );
CREATE TABLE "dynamic_route_states" (
   session_id TEXT UNIQUE REFERENCES task_sessions(id) ON DELETE CASCADE,
   route_id TEXT,
   logical_profile_id TEXT NOT NULL, execution_profile_id TEXT NOT NULL DEFAULT '',
   route_generation BIGINT NOT NULL DEFAULT 0, profile_version BIGINT NOT NULL DEFAULT 0,
   state TEXT NOT NULL DEFAULT 'selecting', continuation_json TEXT NOT NULL DEFAULT '',
   policy_state_json TEXT NOT NULL DEFAULT '', legacy_active_backfill_applied INTEGER NOT NULL DEFAULT 1,
   updated_at TIMESTAMP NOT NULL,
   CHECK ((session_id IS NOT NULL AND route_id IS NULL) OR (session_id IS NULL AND route_id IS NOT NULL AND route_id <> ''))
  );
CREATE TABLE editors (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		command TEXT NOT NULL,
		scheme TEXT NOT NULL,
		config TEXT,
		installed INTEGER NOT NULL DEFAULT 0,
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE environments (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		kind TEXT NOT NULL,
		is_system INTEGER NOT NULL DEFAULT 0,
		worktree_root TEXT DEFAULT '',
		image_tag TEXT DEFAULT '',
		dockerfile TEXT DEFAULT '',
		build_config TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		deleted_at TIMESTAMP
	);
CREATE TABLE exact_task_command_operations (
			operation_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			result_resource_version TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE executor_profiles (
		id TEXT PRIMARY KEY,
		executor_id TEXT NOT NULL,
		name TEXT NOT NULL,
		mcp_policy TEXT DEFAULT '',
		config TEXT DEFAULT '{}',
		prepare_script TEXT DEFAULT '',
		cleanup_script TEXT DEFAULT '',
		env_vars TEXT DEFAULT '[]',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL, owner_user_id TEXT,
		FOREIGN KEY (executor_id) REFERENCES executors(id)
	);
CREATE TABLE executor_reachability (
			executor_id          TEXT PRIMARY KEY,
			state                TEXT NOT NULL DEFAULT 'unknown',
			reason               TEXT NOT NULL DEFAULT '',
			message              TEXT NOT NULL DEFAULT '',
			consecutive_failures INTEGER NOT NULL DEFAULT 0,
			host                 TEXT NOT NULL DEFAULT '',
			checked_at           TIMESTAMP,
			last_success_at      TIMESTAMP,
			updated_at           TIMESTAMP NOT NULL
		);
CREATE TABLE executors (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		is_system INTEGER NOT NULL DEFAULT 0,
		resumable INTEGER NOT NULL DEFAULT 1,
		config TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		deleted_at TIMESTAMP
	, owner_user_id TEXT);
CREATE TABLE executors_running (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL UNIQUE,
		task_id TEXT NOT NULL,
		execution_profile_id TEXT NOT NULL DEFAULT '',
		executor_id TEXT NOT NULL,
		runtime TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'starting',
		idle_suspension_state TEXT NOT NULL DEFAULT '',
		idle_suspension_policy_updated_at TIMESTAMP,
		resumable INTEGER NOT NULL DEFAULT 0,
		resume_token TEXT DEFAULT '',
		agent_execution_id TEXT DEFAULT '',
		container_id TEXT DEFAULT '',
		agentctl_url TEXT DEFAULT '',
		agentctl_port INTEGER DEFAULT 0,
		pid INTEGER DEFAULT 0,
		local_pid INTEGER DEFAULT 0,
		worktree_id TEXT DEFAULT '',
		worktree_path TEXT DEFAULT '',
		worktree_branch TEXT DEFAULT '',
		last_seen_at TIMESTAMP,
		error_message TEXT DEFAULT '',
		metadata TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	, last_message_uuid TEXT DEFAULT '');
CREATE TABLE github_action_presets (
		workspace_id TEXT PRIMARY KEY,
		pr_presets TEXT NOT NULL DEFAULT '[]',
		issue_presets TEXT NOT NULL DEFAULT '[]',
		updated_at DATETIME NOT NULL
	);
CREATE TABLE github_app_import_preparations (
		registration_id TEXT PRIMARY KEY CHECK (registration_id <> ''),
		workspace_id TEXT NOT NULL CHECK (workspace_id <> ''),
		user_id TEXT NOT NULL CHECK (user_id <> ''),
		public_base_url TEXT NOT NULL CHECK (public_base_url <> ''),
		expires_at DATETIME NOT NULL,
		consumed_at DATETIME,
		created_at DATETIME NOT NULL, github_host TEXT NOT NULL DEFAULT 'github.com',
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE github_app_registration_flows (
		state_hash TEXT PRIMARY KEY,
		registration_id TEXT NOT NULL CHECK (registration_id <> ''),
		workspace_id TEXT NOT NULL CHECK (workspace_id <> ''),
		user_id TEXT NOT NULL CHECK (user_id <> ''),
		owner_type TEXT NOT NULL CHECK (owner_type IN ('User', 'Organization')),
		owner_login TEXT NOT NULL CHECK (owner_login <> ''),
		display_name TEXT NOT NULL CHECK (display_name <> ''),
		visibility TEXT NOT NULL CHECK (visibility IN ('private', 'public')),
		public_base_url TEXT NOT NULL CHECK (public_base_url <> ''),
		manifest_revision INTEGER NOT NULL CHECK (manifest_revision > 0),
		expires_at DATETIME NOT NULL,
		consumed_at DATETIME,
		created_at DATETIME NOT NULL, github_host TEXT NOT NULL DEFAULT 'github.com',
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE github_app_registrations (
		id TEXT PRIMARY KEY CHECK (id <> ''),
		source TEXT NOT NULL CHECK (source IN ('managed', 'imported')),
		display_name TEXT NOT NULL CHECK (display_name <> ''),
		github_host TEXT NOT NULL CHECK (github_host <> ''),
		app_id BIGINT NOT NULL CHECK (app_id > 0),
		client_id TEXT NOT NULL CHECK (client_id <> ''),
		slug TEXT NOT NULL CHECK (slug <> ''),
		owner_login TEXT NOT NULL CHECK (owner_login <> ''),
		owner_type TEXT NOT NULL CHECK (owner_type IN ('User', 'Organization')),
		visibility TEXT NOT NULL CHECK (visibility IN ('private', 'public')),
		public_base_url TEXT NOT NULL CHECK (public_base_url <> ''),
		created_for_workspace_id TEXT,
		credential_generation BIGINT NOT NULL CHECK (credential_generation > 0),
		credential_secret_id TEXT NOT NULL CHECK (credential_secret_id <> ''),
		status TEXT NOT NULL CHECK (status IN ('active', 'invalid')),
		webhook_status TEXT NOT NULL CHECK (webhook_status IN ('unverified', 'verified', 'failing')),
		last_webhook_at DATETIME,
		last_error TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE (github_host, app_id)
	);
CREATE TABLE github_auth_flows (
		state_hash TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		app_registration_id TEXT NOT NULL,
		kind TEXT NOT NULL CHECK (kind IN ('app_installation', 'personal')),
		pkce_verifier TEXT NOT NULL DEFAULT '',
		expected_workspace_source TEXT NOT NULL DEFAULT '',
		expected_workspace_generation BIGINT NOT NULL DEFAULT 0,
		expected_installation_id BIGINT,
		expected_workspace_app_registration_id TEXT,
		expected_personal_generation BIGINT NOT NULL DEFAULT 0,
		expires_at DATETIME NOT NULL,
		consumed_at DATETIME,
		created_at DATETIME NOT NULL, team_managed BOOLEAN NOT NULL DEFAULT FALSE, github_host TEXT NOT NULL DEFAULT 'github.com', oauth_policy TEXT NOT NULL DEFAULT 'pkce_s256', redirect_uri TEXT NOT NULL DEFAULT '', app_credential_generation INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (app_registration_id) REFERENCES github_app_registrations(id) ON DELETE RESTRICT
	);
CREATE TABLE github_fork_ci_approval_claims (
		workspace_id TEXT NOT NULL,
		owner TEXT NOT NULL,
		repo TEXT NOT NULL,
		run_id BIGINT NOT NULL,
		run_attempt INTEGER NOT NULL,
		head_sha TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL DEFAULT '',
		repository_id TEXT NOT NULL DEFAULT '',
		pr_number INTEGER NOT NULL DEFAULT 0,
		state TEXT NOT NULL DEFAULT 'claimed',
		error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (workspace_id, owner, repo, run_id, run_attempt)
	);
CREATE TABLE github_issue_watch_tasks (
		id TEXT PRIMARY KEY,
		issue_watch_id TEXT NOT NULL,
		repo_owner TEXT NOT NULL DEFAULT '',
		repo_name TEXT NOT NULL DEFAULT '',
		issue_number INTEGER NOT NULL,
		issue_url TEXT NOT NULL,
		task_id TEXT NOT NULL,
		created_at DATETIME NOT NULL, github_host TEXT NOT NULL DEFAULT 'github.com',
		UNIQUE(issue_watch_id, repo_owner, repo_name, issue_number)
	);
CREATE TABLE github_issue_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		repos TEXT NOT NULL DEFAULT '[]',
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		prompt TEXT DEFAULT '',
		labels TEXT NOT NULL DEFAULT '[]',
		custom_query TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN DEFAULT 1,
		poll_interval_seconds INTEGER DEFAULT 300,
		cleanup_policy TEXT NOT NULL DEFAULT 'auto',
		last_polled_at DATETIME,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, github_host TEXT NOT NULL DEFAULT 'github.com', created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE github_pr_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		owner TEXT NOT NULL,
		repo TEXT NOT NULL,
		pr_number INTEGER NOT NULL,
		branch TEXT NOT NULL,
		last_checked_at DATETIME,
		last_comment_at DATETIME,
		last_check_status TEXT DEFAULT '',
		last_review_state TEXT DEFAULT '',
		retired_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, github_host TEXT NOT NULL DEFAULT 'github.com');
CREATE TABLE github_review_pr_tasks (
		id TEXT PRIMARY KEY,
		review_watch_id TEXT NOT NULL,
		repo_owner TEXT NOT NULL DEFAULT '',
		repo_name TEXT NOT NULL DEFAULT '',
		pr_number INTEGER NOT NULL,
		pr_url TEXT NOT NULL,
		task_id TEXT NOT NULL,
		created_at DATETIME NOT NULL, github_host TEXT NOT NULL DEFAULT 'github.com',
		UNIQUE(review_watch_id, repo_owner, repo_name, pr_number)
	);
CREATE TABLE github_review_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		repos TEXT NOT NULL DEFAULT '[]',
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		prompt TEXT DEFAULT '',
		review_scope TEXT NOT NULL DEFAULT 'user_and_teams',
		custom_query TEXT NOT NULL DEFAULT '',
		target_login TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN DEFAULT 1,
		poll_interval_seconds INTEGER DEFAULT 300,
		cleanup_policy TEXT NOT NULL DEFAULT 'auto',
		last_polled_at DATETIME,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, github_host TEXT NOT NULL DEFAULT 'github.com', created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE github_task_ci_options (
		task_id TEXT PRIMARY KEY,
		auto_fix_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_merge_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_fix_prompt_override TEXT,
		prompt_on_review_requested BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_merged BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_closed BOOLEAN NOT NULL DEFAULT 0,
		review_reviewer_login TEXT NOT NULL DEFAULT '',
		review_prompt_override TEXT,
		merged_prompt_override TEXT,
		closed_prompt_override TEXT,
		pr_scope_migrated_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE github_task_ci_pr_state (
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		pr_number INTEGER NOT NULL,
		last_fix_signature TEXT NOT NULL DEFAULT '',
		last_fix_checkpoint_json TEXT NOT NULL DEFAULT '',
		last_fix_enqueued_at DATETIME,
		last_fix_session_id TEXT,
		auto_fix_round_count INTEGER NOT NULL DEFAULT 0,
		auto_fix_exhausted_at DATETIME,
		last_merge_signature TEXT NOT NULL DEFAULT '',
		last_merge_attempt_at DATETIME,
		last_merge_result TEXT NOT NULL DEFAULT '',
		merge_retry_pending BOOLEAN NOT NULL DEFAULT 0,
		last_queue_attempt_head_sha TEXT NOT NULL DEFAULT '',
		last_queue_fix_event_id TEXT NOT NULL DEFAULT '',
		last_queue_removal_cause TEXT NOT NULL DEFAULT '',
		review_request_initialized BOOLEAN NOT NULL DEFAULT 0,
		last_review_requested BOOLEAN NOT NULL DEFAULT 0,
		last_observed_pr_state TEXT NOT NULL DEFAULT '',
		last_lifecycle_event TEXT NOT NULL DEFAULT '',
		last_lifecycle_prompt_at DATETIME,
		last_lifecycle_session_id TEXT,
		last_error TEXT,
		last_error_kind TEXT NOT NULL DEFAULT '',
		fork_ci_approval_run_id BIGINT NOT NULL DEFAULT 0,
		fork_ci_approval_run_attempt INTEGER NOT NULL DEFAULT 0,
		fork_ci_approval_head_sha TEXT NOT NULL DEFAULT '',
		fork_ci_approval_error_code TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_state TEXT NOT NULL DEFAULT 'acknowledged',
		auto_fix_attempt_queue_entry_id TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_session_id TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_turn_id TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_signature TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_provider_generation TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_outcome TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_summary TEXT NOT NULL DEFAULT '',
		auto_fix_attempt_started_at DATETIME,
		auto_fix_attempt_outcome_at DATETIME,
		auto_fix_attempt_progress_deadline DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (task_id, repository_id, pr_number)
	);
CREATE TABLE github_task_pr_automation_options (
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		pr_number INTEGER NOT NULL,
		auto_fix_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_merge_enabled BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_review_requested BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_merged BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_closed BOOLEAN NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (task_id, repository_id, pr_number)
	);
CREATE TABLE github_task_prs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		owner TEXT NOT NULL,
		repo TEXT NOT NULL,
		pr_number INTEGER NOT NULL,
		pr_url TEXT NOT NULL,
		pr_title TEXT NOT NULL,
		head_branch TEXT NOT NULL,
		base_branch TEXT NOT NULL,
		head_sha TEXT NOT NULL DEFAULT '',
		author_login TEXT NOT NULL,
		state TEXT NOT NULL DEFAULT 'open',
		review_state TEXT NOT NULL DEFAULT '',
		checks_state TEXT NOT NULL DEFAULT '',
		mergeable_state TEXT NOT NULL DEFAULT '',
		has_merge_conflicts BOOLEAN,
		merge_queue_state TEXT NOT NULL DEFAULT '',
		merge_queue_position INTEGER,
		merge_queue_entry_id TEXT NOT NULL DEFAULT '',
		merge_queue_entry_head_sha TEXT NOT NULL DEFAULT '',
		merge_queue_estimated_time_to_merge_seconds INTEGER,
		merge_queue_last_removal_id TEXT NOT NULL DEFAULT '',
		merge_queue_last_removed_at DATETIME,
		merge_queue_last_removal_reason TEXT NOT NULL DEFAULT '',
		merge_queue_last_removal_before_sha TEXT NOT NULL DEFAULT '',
		review_count INTEGER DEFAULT 0,
		pending_review_count INTEGER DEFAULT 0,
		required_reviews INTEGER,
		comment_count INTEGER DEFAULT 0,
		unresolved_review_threads INTEGER DEFAULT 0,
		checks_total INTEGER DEFAULT 0,
		checks_passing INTEGER DEFAULT 0,
		additions INTEGER DEFAULT 0,
		deletions INTEGER DEFAULT 0,
		created_at DATETIME NOT NULL,
		merged_at DATETIME,
		closed_at DATETIME,
		last_synced_at DATETIME,
		detached_at DATETIME,
		updated_at DATETIME NOT NULL,
		is_draft BOOLEAN,
		changed_files INTEGER,
		merged_by_login TEXT,
		closed_by_login TEXT,
		auto_merge_observed_at DATETIME,
		source TEXT NOT NULL DEFAULT '',
		workflow_attention TEXT NOT NULL DEFAULT '',
		inbox_evidence TEXT NOT NULL DEFAULT '',
		check_summary TEXT NOT NULL DEFAULT '', github_host TEXT NOT NULL DEFAULT 'github.com',
		UNIQUE(task_id, repository_id, pr_number)
	);
CREATE TABLE github_user_connection_versions (
		workspace_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		credential_generation BIGINT NOT NULL DEFAULT 0 CHECK (credential_generation >= 0),
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (workspace_id, user_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE github_user_connections (
		workspace_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		app_registration_id TEXT NOT NULL,
		github_user_id BIGINT NOT NULL CHECK (github_user_id > 0),
		login TEXT NOT NULL CHECK (login <> ''),
		status TEXT NOT NULL CHECK (status IN ('active', 'invalid', 'revoked')),
		access_expires_at DATETIME NOT NULL,
		refresh_expires_at DATETIME,
		credential_generation BIGINT NOT NULL DEFAULT 1 CHECK (credential_generation > 0),
		last_error TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (workspace_id, user_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (app_registration_id) REFERENCES github_app_registrations(id) ON DELETE RESTRICT
	);
CREATE TABLE github_webhook_deliveries (
		app_registration_id TEXT NOT NULL,
		delivery_id TEXT NOT NULL,
		event TEXT NOT NULL,
		status TEXT NOT NULL CHECK (status IN ('received', 'processed', 'ignored', 'failed')),
		result TEXT NOT NULL DEFAULT '',
		received_at DATETIME NOT NULL,
		processed_at DATETIME,
		PRIMARY KEY (app_registration_id, delivery_id),
		FOREIGN KEY (app_registration_id) REFERENCES github_app_registrations(id) ON DELETE RESTRICT
	);
CREATE TABLE github_workspace_connections (
		workspace_id TEXT PRIMARY KEY,
		source TEXT NOT NULL CHECK (source IN ('legacy_shared', 'pat', 'gh_cli', 'github_app_installation')),
		github_host TEXT NOT NULL CHECK (github_host <> ''),
		login TEXT,
		installation_id BIGINT,
		installation_account_login TEXT,
		installation_account_type TEXT CHECK (
			installation_account_type IS NULL OR installation_account_type IN ('User', 'Organization')
		),
		app_registration_id TEXT,
		status TEXT NOT NULL CHECK (status IN ('active', 'invalid', 'suspended', 'revoked')),
		credential_generation BIGINT NOT NULL DEFAULT 1 CHECK (credential_generation > 0),
		last_error TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL, team_managed BOOLEAN NOT NULL DEFAULT FALSE,
		CHECK (
			(source = 'legacy_shared' AND login IS NULL AND installation_id IS NULL AND app_registration_id IS NULL) OR
			(source IN ('pat', 'gh_cli') AND login IS NOT NULL AND login <> '' AND installation_id IS NULL AND app_registration_id IS NULL) OR
			(source = 'github_app_installation' AND installation_id IS NOT NULL AND installation_id > 0 AND
			 installation_account_login IS NOT NULL AND installation_account_login <> '' AND
			 installation_account_type IS NOT NULL AND app_registration_id IS NOT NULL)
		),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		FOREIGN KEY (app_registration_id) REFERENCES github_app_registrations(id) ON DELETE RESTRICT
	);
CREATE TABLE github_workspace_settings (
		workspace_id TEXT PRIMARY KEY,
		task_git_credentials_mode TEXT NOT NULL DEFAULT 'managed',
		repo_scope_mode TEXT NOT NULL DEFAULT 'all',
		repo_scope_orgs TEXT NOT NULL DEFAULT '[]',
		repo_scope_repos TEXT NOT NULL DEFAULT '[]',
		saved_presets TEXT NOT NULL DEFAULT '[]',
		default_query_presets TEXT,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, github_host TEXT NOT NULL DEFAULT 'github.com');
CREATE TABLE gitlab_action_presets (
		workspace_id TEXT PRIMARY KEY,
		mr_presets TEXT NOT NULL DEFAULT '[]',
		issue_presets TEXT NOT NULL DEFAULT '[]',
		updated_at DATETIME NOT NULL
	);
CREATE TABLE gitlab_configs (
		workspace_id TEXT PRIMARY KEY,
		host TEXT NOT NULL,
		auth_method TEXT NOT NULL,
		username TEXT NOT NULL DEFAULT '',
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		last_checked_at DATETIME,
		revision INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
		-- The workspaces table is created before integration stores in production.
		-- Isolated package tests may omit it, which SQLite permits at DDL time.
		, team_managed BOOLEAN NOT NULL DEFAULT FALSE, FOREIGN KEY(workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE gitlab_issue_watch_tasks (
		id TEXT PRIMARY KEY,
		issue_watch_id TEXT NOT NULL,
		project_path TEXT NOT NULL DEFAULT '',
		issue_iid INTEGER NOT NULL,
		issue_url TEXT NOT NULL,
		task_id TEXT NOT NULL,
		generation INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		UNIQUE(issue_watch_id, project_path, issue_iid)
	);
CREATE TABLE gitlab_issue_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		projects TEXT NOT NULL DEFAULT '[]',
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		prompt TEXT DEFAULT '',
		repository_id TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL DEFAULT '',
		labels TEXT NOT NULL DEFAULT '[]',
		custom_query TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN DEFAULT 1,
		poll_interval_seconds INTEGER DEFAULT 300,
		cleanup_policy TEXT NOT NULL DEFAULT 'auto',
		max_inflight_tasks INTEGER,
		generation INTEGER NOT NULL DEFAULT 1,
		deleting BOOLEAN NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		last_polled_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE gitlab_mention_scopes (
		workspace_id TEXT PRIMARY KEY,
		host TEXT NOT NULL,
		projects_json TEXT NOT NULL DEFAULT '[]',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE gitlab_mr_watches (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL,
		mr_iid INTEGER NOT NULL,
		branch TEXT NOT NULL,
		last_checked_at DATETIME,
		last_note_at DATETIME,
		last_pipeline_state TEXT DEFAULT '',
		last_approval_state TEXT DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		UNIQUE(session_id, repository_id, branch)
	);
CREATE TABLE gitlab_review_mr_tasks (
		id TEXT PRIMARY KEY,
		review_watch_id TEXT NOT NULL,
		project_path TEXT NOT NULL DEFAULT '',
		mr_iid INTEGER NOT NULL,
		mr_url TEXT NOT NULL,
		task_id TEXT NOT NULL,
		generation INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME NOT NULL,
		UNIQUE(review_watch_id, project_path, mr_iid)
	);
CREATE TABLE gitlab_review_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		projects TEXT NOT NULL DEFAULT '[]',
		agent_profile_id TEXT NOT NULL,
		executor_profile_id TEXT NOT NULL,
		prompt TEXT DEFAULT '',
		repository_id TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL DEFAULT '',
		review_scope TEXT NOT NULL DEFAULT 'user_and_teams',
		custom_query TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN DEFAULT 1,
		poll_interval_seconds INTEGER DEFAULT 300,
		cleanup_policy TEXT NOT NULL DEFAULT 'auto',
		max_inflight_tasks INTEGER,
		generation INTEGER NOT NULL DEFAULT 1,
		deleting BOOLEAN NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		last_polled_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE gitlab_task_mr_automation_options (
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL,
		mr_iid INTEGER NOT NULL,
		auto_fix_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_merge_enabled BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_review_requested BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_merged BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_closed BOOLEAN NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (task_id, repository_id, project_path, mr_iid),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE gitlab_task_mr_options (
		task_id TEXT PRIMARY KEY,
		auto_fix_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_merge_enabled BOOLEAN NOT NULL DEFAULT 0,
		auto_fix_prompt_override TEXT,
		prompt_on_review_requested BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_merged BOOLEAN NOT NULL DEFAULT 0,
		prompt_on_closed BOOLEAN NOT NULL DEFAULT 0,
		review_reviewer_username TEXT NOT NULL DEFAULT '',
		automation_revision INTEGER NOT NULL DEFAULT 0,
		mr_scope_migrated_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE gitlab_task_mr_state (
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL,
		mr_iid INTEGER NOT NULL,
		review_request_initialized BOOLEAN NOT NULL DEFAULT 0,
		last_review_requested BOOLEAN NOT NULL DEFAULT 0,
		last_observed_state TEXT NOT NULL DEFAULT '',
		last_lifecycle_event TEXT NOT NULL DEFAULT '',
		last_lifecycle_prompt_at DATETIME,
		last_lifecycle_session_id TEXT,
		last_error TEXT,
		last_sync_error TEXT,
		last_fix_signature TEXT NOT NULL DEFAULT '',
		last_fix_checkpoint_json TEXT NOT NULL DEFAULT '',
		last_fix_enqueued_at DATETIME,
		last_fix_session_id TEXT,
		auto_fix_round_count INTEGER NOT NULL DEFAULT 0,
		auto_fix_exhausted_at DATETIME,
		last_merge_signature TEXT NOT NULL DEFAULT '',
		last_merge_attempt_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		PRIMARY KEY (task_id, repository_id, project_path, mr_iid),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE gitlab_task_mrs (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		host TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL,
		mr_iid INTEGER NOT NULL,
		mr_url TEXT NOT NULL,
		mr_title TEXT NOT NULL,
		head_branch TEXT NOT NULL,
		head_sha TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL,
		base_sha TEXT NOT NULL DEFAULT '',
		author_username TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'open',
		approval_state TEXT NOT NULL DEFAULT '',
		pipeline_state TEXT NOT NULL DEFAULT '',
		merge_status TEXT NOT NULL DEFAULT '',
		draft INTEGER NOT NULL DEFAULT 0,
		approval_count INTEGER DEFAULT 0,
		required_approvals INTEGER DEFAULT 0,
		pipeline_jobs_total INTEGER DEFAULT 0,
		pipeline_jobs_pass INTEGER DEFAULT 0,
		detailed_merge_status TEXT NOT NULL DEFAULT '',
		reviewer_count INTEGER NOT NULL DEFAULT 0,
		unapproved_reviewers INTEGER NOT NULL DEFAULT 0,
		unresolved_discussions INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL,
		merged_at DATETIME,
		closed_at DATETIME,
		last_synced_at DATETIME,
		updated_at DATETIME NOT NULL,
		UNIQUE(task_id, repository_id, project_path, mr_iid)
	);
CREATE TABLE harness_native_session_rebinds (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			previous_native_session_id TEXT NOT NULL,
			native_session_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			rebound_at TIMESTAMP NOT NULL,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE harness_session_generations (
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			generation BIGINT NOT NULL,
			predecessor_generation BIGINT NOT NULL DEFAULT 0,
			native_session_id TEXT NOT NULL,
			agent_type TEXT NOT NULL DEFAULT '',
			adapter_version TEXT NOT NULL DEFAULT '',
			original_workspace TEXT NOT NULL DEFAULT '',
			current_workspace TEXT NOT NULL DEFAULT '',
			native_state_reference TEXT NOT NULL DEFAULT '',
			history_continuation_snapshot_id TEXT NOT NULL DEFAULT '',
			creation_reason TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			committed_at TIMESTAMP NOT NULL,
			PRIMARY KEY (session_id, incarnation_id, generation),
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE jira_configs (
		workspace_id TEXT PRIMARY KEY,
		site_url TEXT NOT NULL,
		email TEXT NOT NULL DEFAULT '',
		auth_method TEXT NOT NULL,
		instance_type TEXT NOT NULL DEFAULT 'cloud',
		default_project_key TEXT NOT NULL DEFAULT '',
		last_checked_at DATETIME,
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, client_id TEXT NOT NULL DEFAULT '', cloud_id TEXT NOT NULL DEFAULT '', token_expires_at DATETIME, team_managed BOOLEAN NOT NULL DEFAULT FALSE);
CREATE TABLE jira_issue_watch_tasks (
		id TEXT PRIMARY KEY,
		issue_watch_id TEXT NOT NULL,
		issue_key TEXT NOT NULL,
		issue_url TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		UNIQUE(issue_watch_id, issue_key),
		FOREIGN KEY(issue_watch_id) REFERENCES jira_issue_watches(id) ON DELETE CASCADE
	);
CREATE TABLE jira_issue_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		-- Optional repository binding. Empty = unbound (repo-less task, the
		-- historical behaviour). When set, watcher-created tasks launch in an
		-- isolated worktree of this repo cut from base_branch.
		repository_id TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL DEFAULT '',
		jql TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL DEFAULT '',
		executor_profile_id TEXT NOT NULL DEFAULT '',
		prompt TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT 1,
		poll_interval_seconds INTEGER NOT NULL DEFAULT 300,
		-- Cap on concurrent open watcher-created tasks for this watch.
		-- NULL = uncapped. Positive integer = cap. Values <= 0 are rejected at
		-- the API layer. See docs/specs/tasks/system-design/wip-limit-pull-system.md.
		max_inflight_tasks INTEGER DEFAULT 5,
		last_polled_at DATETIME,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE kandev_meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL DEFAULT ''
);
CREATE TABLE linear_configs (
		workspace_id TEXT PRIMARY KEY,
		auth_method TEXT NOT NULL,
		default_team_key TEXT NOT NULL DEFAULT '',
		org_slug TEXT NOT NULL DEFAULT '',
		last_checked_at DATETIME,
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, team_managed BOOLEAN NOT NULL DEFAULT FALSE);
CREATE TABLE linear_issue_watch_pending_issues (
		issue_watch_id TEXT NOT NULL,
		issue_id TEXT NOT NULL,
		PRIMARY KEY(issue_watch_id, issue_id),
		FOREIGN KEY(issue_watch_id) REFERENCES linear_issue_watches(id) ON DELETE CASCADE
	);
CREATE TABLE linear_issue_watch_tasks (
		id TEXT PRIMARY KEY,
		issue_watch_id TEXT NOT NULL,
		issue_identifier TEXT NOT NULL,
		issue_url TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		UNIQUE(issue_watch_id, issue_identifier),
		FOREIGN KEY(issue_watch_id) REFERENCES linear_issue_watches(id) ON DELETE CASCADE
	);
CREATE TABLE linear_issue_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		-- Optional repository binding. Empty = unbound (repo-less task, the
		-- historical behaviour). When set, watcher-created tasks launch in an
		-- isolated worktree of this repo cut from base_branch.
		repository_id TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL DEFAULT '',
		filter_json TEXT NOT NULL DEFAULT '{}',
		agent_profile_id TEXT NOT NULL DEFAULT '',
		executor_profile_id TEXT NOT NULL DEFAULT '',
		prompt TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT 1,
		poll_interval_seconds INTEGER NOT NULL DEFAULT 300,
		-- Cap on concurrent open watcher-created tasks for this watch.
		-- NULL = uncapped. Positive integer = cap. Values <= 0 are rejected at
		-- the API layer. See docs/specs/tasks/system-design/wip-limit-pull-system.md.
		max_inflight_tasks INTEGER DEFAULT 5,
		-- Dispatch order for matched issues under the in-flight cap.
		-- '' = Linear default order (updatedAt desc). See linear/issue_sort.go.
		sort_by TEXT NOT NULL DEFAULT '',
		last_polled_at DATETIME,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	, poll_revision BIGINT NOT NULL DEFAULT 1, created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE llm_proxy_secret_handles (
		id                  TEXT PRIMARY KEY,
		workspace_id        TEXT NOT NULL,
		name                TEXT NOT NULL,
		route_id            TEXT NOT NULL,
		auth_kind           TEXT NOT NULL,
		created_by_user_id  TEXT NOT NULL DEFAULT '',
		encrypted_value     BLOB NOT NULL,
		nonce               BLOB NOT NULL,
		created_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at          TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE mcp_legacy_import_state (
		workspace_id TEXT NOT NULL,
		profile_id TEXT NOT NULL,
		status TEXT NOT NULL,
		failure_code TEXT NOT NULL DEFAULT '',
		failure_reason TEXT NOT NULL DEFAULT '',
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (workspace_id, profile_id)
	);
CREATE TABLE mcp_registry_entries (
		identity TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		version TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'active',
		status_message TEXT NOT NULL DEFAULT '',
		payload_json TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1,
		updated_at TIMESTAMP NOT NULL,
		synced_at TIMESTAMP NOT NULL
	);
CREATE TABLE mcp_registry_sync_state (
		id INTEGER PRIMARY KEY,
		last_successful_at TIMESTAMP,
		last_attempt_at TIMESTAMP,
		updated_since TIMESTAMP,
		degraded INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE mcp_server_definitions (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		runtime_name TEXT NOT NULL,
		normalized_runtime_name TEXT NOT NULL,
		display_name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		enabled INTEGER NOT NULL DEFAULT 1,
		execution_mode TEXT NOT NULL,
		transport TEXT NOT NULL,
		configuration_json TEXT NOT NULL DEFAULT '{}',
		secret_bindings_json TEXT NOT NULL DEFAULT '[]',
		source TEXT NOT NULL,
		source_identity TEXT NOT NULL DEFAULT '',
		revision INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL, team_managed INTEGER NOT NULL DEFAULT 0,
		UNIQUE (workspace_id, normalized_runtime_name)
	);
CREATE TABLE mcp_task_session_apply_state (
		task_session_id TEXT PRIMARY KEY,
		desired_revision INTEGER NOT NULL DEFAULT 0,
		applied_revision INTEGER NOT NULL DEFAULT 0,
		apply_state TEXT NOT NULL DEFAULT '',
		failure_code TEXT NOT NULL DEFAULT '',
		failure_summary TEXT NOT NULL DEFAULT '',
		attachment_attempt_id TEXT NOT NULL DEFAULT '',
		accepted_setup_json TEXT DEFAULT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE notification_deliveries (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		provider_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		task_session_id TEXT NOT NULL,
		occurrence_id TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		UNIQUE(provider_id, event_type, occurrence_id)
	);
CREATE TABLE notification_formatter_bindings (
 provider_id TEXT PRIMARY KEY REFERENCES notification_providers(id) ON DELETE CASCADE,
 provider_type TEXT NOT NULL, plugin_id TEXT NOT NULL, installation_id TEXT NOT NULL,
 formatter_key TEXT NOT NULL, configuration_revision TEXT NOT NULL, digest TEXT NOT NULL,
 revision TEXT NOT NULL
);
CREATE TABLE notification_migrations (
		name TEXT PRIMARY KEY,
		completed_at TIMESTAMP NOT NULL
	);
CREATE TABLE notification_providers (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		config TEXT DEFAULT '{}',
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE notification_subscriptions (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		provider_id TEXT NOT NULL,
		event_type TEXT NOT NULL,
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		UNIQUE(provider_id, event_type),
		FOREIGN KEY (provider_id) REFERENCES notification_providers(id) ON DELETE CASCADE
	);
CREATE TABLE office_activity_log (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		actor_type TEXT NOT NULL,
		actor_id TEXT NOT NULL,
		action TEXT NOT NULL,
		target_type TEXT DEFAULT '',
		target_id TEXT DEFAULT '',
		details TEXT DEFAULT '{}',
		run_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_agent_chat_deliveries (comment_id TEXT PRIMARY KEY);
CREATE TABLE office_agent_chat_handoffs (
        comment_id TEXT PRIMARY KEY REFERENCES task_comments(id) ON DELETE CASCADE,
        source_run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
        chat_id TEXT NOT NULL, project_id TEXT NOT NULL, worker_id TEXT NOT NULL,
        queued BOOLEAN NOT NULL DEFAULT FALSE
    );
CREATE TABLE office_agent_chat_message_projects (comment_id TEXT PRIMARY KEY, project_id TEXT NOT NULL);
CREATE TABLE office_agent_chat_project_access (
		project_id TEXT NOT NULL REFERENCES office_projects(id) ON DELETE CASCADE,
		agent_profile_id TEXT NOT NULL,
		PRIMARY KEY (project_id, agent_profile_id)
	);
CREATE TABLE office_agent_chats (
		workspace_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		task_id TEXT NOT NULL UNIQUE,
		PRIMARY KEY (workspace_id, agent_profile_id)
	);
CREATE TABLE office_agent_instructions (
		id TEXT PRIMARY KEY,
		agent_profile_id TEXT NOT NULL,
		filename TEXT NOT NULL,
		content TEXT NOT NULL DEFAULT '',
		is_entry INTEGER DEFAULT 0,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(agent_profile_id, filename)
	);
CREATE TABLE office_agent_memory (
		id TEXT PRIMARY KEY,
		agent_profile_id TEXT NOT NULL,
		layer TEXT NOT NULL,
		key TEXT NOT NULL,
		content TEXT DEFAULT '',
		metadata TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		UNIQUE(agent_profile_id, layer, key)
	);
CREATE TABLE office_agent_pause_recoveries (
		agent_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		failed_run_id TEXT NOT NULL,
		captured_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (agent_id, task_id)
	);
CREATE TABLE office_agent_runtime (
		agent_id TEXT PRIMARY KEY,
		status TEXT NOT NULL DEFAULT 'idle',
		pause_reason TEXT DEFAULT '',
		last_run_finished_at TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE office_approvals (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		type TEXT NOT NULL,
		requested_by_agent_profile_id TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		payload TEXT DEFAULT '{}',
		decision_note TEXT DEFAULT '',
		decided_by TEXT DEFAULT '',
		decided_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_budget_claims (
		policy_id TEXT NOT NULL,
		period_key TEXT NOT NULL,
		level TEXT NOT NULL,
		revision INTEGER NOT NULL,
		claimed_at TIMESTAMP NOT NULL,
		PRIMARY KEY (policy_id, period_key, level, revision),
		FOREIGN KEY (policy_id) REFERENCES office_budget_policies(id) ON DELETE CASCADE
	);
CREATE TABLE office_budget_default_settings (
		workspace_id TEXT PRIMARY KEY,
		limit_subcents INTEGER NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_budget_policies (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		scope_type TEXT NOT NULL,
		scope_id TEXT NOT NULL,
		limit_subcents INTEGER NOT NULL,
		period TEXT NOT NULL,
		alert_threshold_pct INTEGER DEFAULT 80,
		action_on_exceed TEXT DEFAULT 'notify_only',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1
	);
CREATE TABLE office_causation_refusal (
		id               TEXT      PRIMARY KEY,
		workspace_id     TEXT      NOT NULL,
		gate             TEXT      NOT NULL,
		agent_profile_id TEXT      NOT NULL,
		causation_id     TEXT      NOT NULL DEFAULT '',
		causation_depth  INTEGER   NOT NULL DEFAULT 0,
		reason           TEXT      NOT NULL DEFAULT '',
		refused_at       TIMESTAMP NOT NULL
	);
CREATE TABLE office_channels (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		platform TEXT NOT NULL,
		config TEXT DEFAULT '{}',
		webhook_secret TEXT NOT NULL DEFAULT '',
		status TEXT DEFAULT 'active',
		task_id TEXT DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_config_sync_configs (
		workspace_id TEXT PRIMARY KEY,
		provider TEXT NOT NULL DEFAULT 'github',
		repo_owner TEXT NOT NULL DEFAULT '',
		repo_name TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL DEFAULT '',
		branch TEXT NOT NULL DEFAULT 'main',
		path TEXT NOT NULL DEFAULT '',
		interval_seconds INTEGER NOT NULL DEFAULT 300,
		poll_enabled INTEGER NOT NULL DEFAULT 1,
		last_synced_at TIMESTAMP,
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		last_warnings TEXT NOT NULL DEFAULT '[]',
		last_hash TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_config_sync_manifest (
		workspace_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		entity_key TEXT NOT NULL,
		entity_id TEXT NOT NULL,
		source_path TEXT NOT NULL DEFAULT '',
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (workspace_id, kind, entity_key)
	);
CREATE TABLE office_cost_events (
		id TEXT PRIMARY KEY,
		session_id TEXT DEFAULT '',
		task_id TEXT DEFAULT '',
		agent_profile_id TEXT DEFAULT '',
		project_id TEXT DEFAULT '',
		model TEXT DEFAULT '',
		provider TEXT DEFAULT '',
		tokens_in INTEGER DEFAULT 0,
		tokens_cached_in INTEGER DEFAULT 0,
		tokens_cached_read INTEGER,
		tokens_cached_write INTEGER,
		tokens_out INTEGER DEFAULT 0,
		cost_subcents INTEGER NOT NULL DEFAULT 0,
		estimated INTEGER NOT NULL DEFAULT 0,
		turn_id TEXT,
		usage_event_id TEXT,
		cost_source TEXT,
		rate_input_per_million INTEGER,
		rate_cached_read_per_million INTEGER,
		rate_cached_write_per_million INTEGER,
		rate_output_per_million INTEGER,
		pricing_catalog_version TEXT,
		cost_contract_version INTEGER,
		occurred_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_deferred_assignments (
		task_id               TEXT PRIMARY KEY,
		workspace_id          TEXT NOT NULL,
		agent_profile_id      TEXT NOT NULL,
		assignment_generation INTEGER NOT NULL DEFAULT 0,
		pause_id              TEXT NOT NULL DEFAULT '',
		actor_type            TEXT NOT NULL DEFAULT '',
		actor_id              TEXT NOT NULL DEFAULT '',
		created_at            TIMESTAMP NOT NULL,
		resolved_at           TIMESTAMP,
		outcome               TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE office_gate_failure_state (
		workspace_id         TEXT      NOT NULL,
		gate                 TEXT      NOT NULL,
		consecutive_failures INTEGER   NOT NULL DEFAULT 0,
		last_escalation_at   TIMESTAMP,
		updated_at           TIMESTAMP NOT NULL,
		PRIMARY KEY (workspace_id, gate)
	);
CREATE TABLE office_handoff_completion_outbox (
		completion_key TEXT PRIMARY KEY,
		comment_id TEXT NOT NULL DEFAULT '',
		source_task_id TEXT NOT NULL,
		source_workspace_id TEXT NOT NULL,
		source_session_id TEXT NOT NULL,
		source_agent_profile_id TEXT NOT NULL,
		source_assignee_agent_profile_id TEXT NOT NULL DEFAULT '',
		delivery_task_id TEXT NOT NULL,
		delivery_workspace_id TEXT NOT NULL,
		delivery_title TEXT NOT NULL,
		delivery_state TEXT NOT NULL,
		comment_event_pending BOOLEAN NOT NULL DEFAULT FALSE,
		wake_pending BOOLEAN NOT NULL DEFAULT FALSE,
		created_at TIMESTAMP NOT NULL,
		last_attempt_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_inbox_dismissals (
		user_id TEXT NOT NULL,
		item_kind TEXT NOT NULL,
		item_id TEXT NOT NULL,
		dismissed_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (user_id, item_kind, item_id)
	);
CREATE TABLE office_labels (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		color TEXT NOT NULL DEFAULT '#6b7280',
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(workspace_id, name)
	);
CREATE TABLE office_launch_ledger (
		id           TEXT      PRIMARY KEY,
		run_id       TEXT      NOT NULL,
		workspace_id TEXT      NOT NULL,
		causation_id TEXT      NOT NULL DEFAULT '',
		routine_id   TEXT      NOT NULL DEFAULT '',
		human_rooted INTEGER   NOT NULL DEFAULT 0,
		claimed_at   TIMESTAMP NOT NULL
	);
CREATE TABLE office_onboarding (
		workspace_id TEXT PRIMARY KEY,
		completed INTEGER NOT NULL DEFAULT 0,
		ceo_agent_id TEXT DEFAULT '',
		first_task_id TEXT DEFAULT '',
		completed_at TIMESTAMP,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE office_projects (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		lead_agent_profile_id TEXT DEFAULT '',
		color TEXT DEFAULT '',
		budget_cents INTEGER DEFAULT 0,
		repositories TEXT DEFAULT '[]',
		executor_config TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_provider_health (
		workspace_id   TEXT NOT NULL,
		provider_id    TEXT NOT NULL,
		scope          TEXT NOT NULL,
		scope_value    TEXT NOT NULL,
		state          TEXT NOT NULL,
		error_code     TEXT,
		retry_at       TIMESTAMP,
		backoff_step   INTEGER NOT NULL DEFAULT 0,
		last_failure   TIMESTAMP,
		last_success   TIMESTAMP,
		raw_excerpt    TEXT,
		updated_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (workspace_id, provider_id, scope, scope_value)
	);
CREATE TABLE office_routine_runs (
		id TEXT PRIMARY KEY,
		routine_id TEXT NOT NULL,
		trigger_id TEXT DEFAULT '',
		source TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'received',
		trigger_payload TEXT DEFAULT '{}',
		linked_task_id TEXT DEFAULT '',
		coalesced_into_run_id TEXT DEFAULT '',
		dispatch_fingerprint TEXT DEFAULT '',
		catch_up_missed_ticks INTEGER,
		catch_up_first_missed_at TIMESTAMP,
		catch_up_truncated INTEGER NOT NULL DEFAULT 0,
		started_at TIMESTAMP,
		completed_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		skip_reason TEXT NOT NULL DEFAULT '',
		pause_id TEXT NOT NULL DEFAULT '',
		causation_id TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (routine_id) REFERENCES office_routines(id) ON DELETE CASCADE
	);
CREATE TABLE office_routine_triggers (
		id TEXT PRIMARY KEY,
		routine_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		cron_expression TEXT DEFAULT '',
		timezone TEXT DEFAULT 'UTC',
		public_id TEXT DEFAULT '',
		signing_mode TEXT DEFAULT '',
		secret TEXT DEFAULT '',
		next_run_at TIMESTAMP,
		last_fired_at TIMESTAMP,
		enabled INTEGER DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (routine_id) REFERENCES office_routines(id) ON DELETE CASCADE
	);
CREATE TABLE office_routines (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		task_template TEXT NOT NULL DEFAULT '{}',
		assignee_agent_profile_id TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		concurrency_policy TEXT DEFAULT 'skip_if_active',
		catch_up_policy TEXT NOT NULL DEFAULT 'summarize_missed',
		catch_up_max INTEGER NOT NULL DEFAULT 25,
		variables TEXT DEFAULT '{}',
		last_run_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE office_run_route_attempts (
		run_id           TEXT NOT NULL,
		seq              INTEGER NOT NULL,
		execution_profile_id TEXT NOT NULL DEFAULT '',
		provider_id      TEXT NOT NULL,
		model            TEXT NOT NULL,
		tier             TEXT NOT NULL,
		tier_source      TEXT NOT NULL DEFAULT '',
		outcome          TEXT NOT NULL,
		error_code       TEXT,
		error_confidence TEXT,
		adapter_phase    TEXT,
		classifier_rule  TEXT,
		exit_code        INTEGER,
		raw_excerpt      TEXT,
		reset_hint       TIMESTAMP,
		started_at       TIMESTAMP NOT NULL,
		finished_at      TIMESTAMP,
		PRIMARY KEY (run_id, seq),
		FOREIGN KEY (run_id) REFERENCES runs(id) ON DELETE CASCADE
	);
CREATE TABLE office_run_sessions (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		run_id TEXT NOT NULL,
		attempt INTEGER NOT NULL,
		state TEXT NOT NULL,
		execution_id TEXT NOT NULL DEFAULT '',
		execution_profile_id TEXT NOT NULL DEFAULT '',
		adapter TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		acp_session_id TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		cancel_requested_at TIMESTAMP,
		error_message TEXT NOT NULL DEFAULT '',
		version INTEGER NOT NULL DEFAULT 1,
		UNIQUE (run_id, attempt)
	);
CREATE TABLE office_run_skills (
		run_id TEXT NOT NULL,
		skill_id TEXT NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		slug TEXT NOT NULL DEFAULT '',
		label_source TEXT NOT NULL DEFAULT '',
		version TEXT NOT NULL,
		content_hash TEXT NOT NULL,
		materialized_path TEXT NOT NULL,
		PRIMARY KEY (run_id, skill_id)
	);
CREATE TABLE office_skills (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		slug TEXT NOT NULL,
		description TEXT DEFAULT '',
		source_type TEXT NOT NULL DEFAULT 'inline',
		source_locator TEXT DEFAULT '',
		content TEXT DEFAULT '',
		file_inventory TEXT DEFAULT '[]',
		version TEXT NOT NULL DEFAULT '',
		content_hash TEXT NOT NULL DEFAULT '',
		approval_state TEXT NOT NULL DEFAULT 'approved',
		created_by_agent_profile_id TEXT DEFAULT '',
		is_system INTEGER NOT NULL DEFAULT 0,
		system_version TEXT NOT NULL DEFAULT '',
		default_for_roles TEXT NOT NULL DEFAULT '[]',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		UNIQUE(workspace_id, slug)
	);
CREATE TABLE office_task_labels (
		task_id TEXT NOT NULL,
		label_id TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (task_id, label_id),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (label_id) REFERENCES office_labels(id) ON DELETE CASCADE
	);
CREATE TABLE office_task_tree_hold_members (
		hold_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		depth INTEGER NOT NULL,
		task_status TEXT NOT NULL DEFAULT '',
		skip_reason TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (hold_id, task_id),
		FOREIGN KEY (hold_id) REFERENCES office_task_tree_holds(id) ON DELETE CASCADE,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE office_task_tree_holds (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		root_task_id TEXT NOT NULL,
		mode TEXT NOT NULL,
		release_policy TEXT NOT NULL DEFAULT '{"strategy":"manual"}',
		released_at TIMESTAMP,
		released_by TEXT DEFAULT '',
		released_reason TEXT DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (root_task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE office_workspace_governance (
		workspace_id TEXT NOT NULL,
		key          TEXT NOT NULL,
		value        INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (workspace_id, key)
	);
CREATE TABLE office_workspace_pauses (
		id                TEXT PRIMARY KEY,
		workspace_id      TEXT NOT NULL,
		reason            TEXT NOT NULL,
		created_by        TEXT NOT NULL,
		created_by_kind   TEXT NOT NULL,
		created_at        TIMESTAMP NOT NULL,
		released_at       TIMESTAMP,
		released_by       TEXT NOT NULL DEFAULT '',
		released_reason   TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE office_workspace_routing (
		workspace_id      TEXT PRIMARY KEY,
		enabled           INTEGER NOT NULL DEFAULT 0,
		default_tier      TEXT    NOT NULL DEFAULT 'balanced',
		provider_order    TEXT    NOT NULL DEFAULT '[]',
		provider_profiles TEXT    NOT NULL DEFAULT '{}',
		tier_per_reason   TEXT    NOT NULL DEFAULT '{}',
		role_tiers        TEXT    NOT NULL DEFAULT '{}',
		updated_at        TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE office_workspace_settings (
		workspace_id TEXT PRIMARY KEY,
		agent_failure_threshold INTEGER NOT NULL DEFAULT 3,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE org_secret_workspaces (secret_id TEXT NOT NULL, workspace_id TEXT NOT NULL, PRIMARY KEY (secret_id, workspace_id));
CREATE TABLE org_units (
			id TEXT PRIMARY KEY,
			org_id TEXT NOT NULL,
			parent_id TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'standard',
			owner_user_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL,
			path TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		);
CREATE TABLE orgs (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL DEFAULT 'active',
			is_default INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL
		);
CREATE TABLE parent_child_wake_receipts (
		parent_task_id        TEXT PRIMARY KEY,
		child_set_key         TEXT NOT NULL,
		delivered_run_id      TEXT NOT NULL DEFAULT '',
		delivery_operation_id TEXT NOT NULL DEFAULT '',
		delivered_at          TIMESTAMP NOT NULL,
		child_generation      TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE plugin_artifact_cleanup_jobs (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL DEFAULT '',
  instance_id TEXT NOT NULL DEFAULT '',
  artifact_path TEXT NOT NULL,
  status TEXT NOT NULL,
  attempts INTEGER NOT NULL DEFAULT 0,
  last_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  next_attempt_at TEXT NOT NULL
);
CREATE TABLE plugin_delegated_human_responses (
			receipt_id TEXT PRIMARY KEY,
			installation_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			link_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			user_display_name TEXT NOT NULL DEFAULT '',
			provider TEXT NOT NULL,
			subject TEXT NOT NULL,
			kind TEXT NOT NULL,
			target_id TEXT NOT NULL,
			target_version TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			issued_at TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			consumed_at TEXT NOT NULL DEFAULT '',
			claimed_at TEXT NOT NULL DEFAULT ''
		);
CREATE TABLE plugin_host_command_intents (
			operation_id TEXT PRIMARY KEY,
			installation_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			request_id TEXT NOT NULL,
			idempotency_key TEXT NOT NULL,
			method TEXT NOT NULL,
			capability_id TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			target_id TEXT NOT NULL,
			expected_resource_version TEXT NOT NULL,
			approval_revision BIGINT NOT NULL,
			manifest_digest TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (installation_id, workspace_id, method, idempotency_key)
		);
CREATE TABLE plugin_host_command_receipts (
			receipt_id TEXT PRIMARY KEY,
			operation_id TEXT NOT NULL UNIQUE,
			state TEXT NOT NULL,
			result_status TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			target_id TEXT NOT NULL,
			resource_version TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
CREATE TABLE plugin_host_command_result_data (
			operation_id TEXT PRIMARY KEY,
			result_data TEXT NOT NULL
		);
CREATE TABLE plugin_host_source_writeback_receipts (
			operation_id TEXT PRIMARY KEY,
			receipt_id TEXT NOT NULL UNIQUE,
			installation_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			source_id TEXT NOT NULL,
			operation TEXT NOT NULL,
			expected_source_version TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			state TEXT NOT NULL,
			result_status TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			provider_receipt_id TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);
CREATE TABLE plugin_host_task_directives (
			directive_id TEXT PRIMARY KEY,
			operation_id TEXT NOT NULL UNIQUE,
			installation_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			session_id TEXT NOT NULL,
			idempotency_key TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			capability_class TEXT NOT NULL,
			instruction_digest TEXT NOT NULL,
			expected_task_resource_version TEXT NOT NULL,
			expected_session_resource_version TEXT NOT NULL,
			approval_revision BIGINT NOT NULL,
			state TEXT NOT NULL,
			expires_at TEXT NOT NULL,
			resolution TEXT NOT NULL DEFAULT '',
			resolution_digest TEXT NOT NULL DEFAULT '',
			resolution_operation_id TEXT NOT NULL DEFAULT '',
			audit_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (installation_id, workspace_id, idempotency_key)
		);
CREATE TABLE plugin_identity_links (
			link_id TEXT PRIMARY KEY,
			installation_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			subject TEXT NOT NULL,
			display_name TEXT NOT NULL DEFAULT '',
			user_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			UNIQUE (installation_id, provider, subject),
			UNIQUE (installation_id, provider, user_id)
		);
CREATE TABLE plugin_instance_grants (
  plugin_instance_id TEXT NOT NULL,
  permission_kind TEXT NOT NULL,
  resource TEXT NOT NULL,
  network_origin TEXT NOT NULL DEFAULT '',
  scope_ceiling TEXT NOT NULL,
  approved_by TEXT NOT NULL,
  approved_at TEXT NOT NULL,
  PRIMARY KEY (plugin_instance_id, permission_kind, resource, network_origin)
);
CREATE TABLE plugin_instance_state (
			id TEXT PRIMARY KEY,
			plugin_instance_id TEXT NOT NULL,
			state_key TEXT NOT NULL,
			value_json TEXT NOT NULL,
			revision INTEGER NOT NULL,
			writer_kind TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			deleted INTEGER NOT NULL DEFAULT 0,
			UNIQUE (plugin_instance_id, state_key)
		);
CREATE TABLE plugin_instances (
  id TEXT PRIMARY KEY,
  plugin_id TEXT NOT NULL,
  source_kind TEXT NOT NULL,
  scope_kind TEXT NOT NULL,
  data_scope_kind TEXT,
  workspace_id TEXT NOT NULL DEFAULT '',
  task_id TEXT NOT NULL DEFAULT '',
  session_id TEXT NOT NULL DEFAULT '',
  repository_id TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  active_release_id TEXT NOT NULL DEFAULT '',
  grant_generation INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE plugin_marketplace_source (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			url TEXT NOT NULL UNIQUE,
			enabled INTEGER NOT NULL DEFAULT 1,
			builtin INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);
CREATE TABLE plugin_releases (
  id TEXT PRIMARY KEY,
  plugin_id TEXT NOT NULL,
  instance_id TEXT NOT NULL,
  package_digest TEXT NOT NULL,
  source_kind TEXT NOT NULL,
  source_actor_kind TEXT NOT NULL,
  source_user_id TEXT NOT NULL DEFAULT '',
  source_task_id TEXT NOT NULL DEFAULT '',
  source_session_id TEXT NOT NULL DEFAULT '',
  manifest_json TEXT NOT NULL,
  declared_permissions_json TEXT NOT NULL,
  artifact_path TEXT NOT NULL,
  artifact_bytes INTEGER NOT NULL DEFAULT 0,
  protocol_version INTEGER NOT NULL DEFAULT 1,
  validation_status TEXT NOT NULL,
  validation_error TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE plugin_settings (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			auto_update_default INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		);
CREATE TABLE plugin_state (
			id TEXT PRIMARY KEY,
			plugin_id TEXT NOT NULL,
			scope TEXT NOT NULL DEFAULT 'instance',
			scope_id TEXT NOT NULL DEFAULT '',
			state_key TEXT NOT NULL,
			value_json TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (plugin_id, scope, scope_id, state_key)
		);
CREATE TABLE plugin_storage_reservations (
  id TEXT PRIMARY KEY,
  workspace_id TEXT NOT NULL DEFAULT '',
  bytes INTEGER NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
);
CREATE TABLE plugin_task_source_issue_links (
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			installation_id TEXT NOT NULL,
			source_id TEXT NOT NULL,
			source_url TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY (workspace_id, task_id),
			FOREIGN KEY (task_id) REFERENCES tasks (id) ON DELETE CASCADE
		);
CREATE TABLE plugin_user_state (
			id TEXT PRIMARY KEY,
			plugin_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			scope TEXT NOT NULL DEFAULT 'instance',
			scope_id TEXT NOT NULL DEFAULT '',
			state_key TEXT NOT NULL,
			value_json TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (plugin_id, user_id, scope, scope_id, state_key)
		);
CREATE TABLE prompt_sync_config (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		provider TEXT NOT NULL,
		github_host TEXT NOT NULL DEFAULT '',
		repo_owner TEXT NOT NULL DEFAULT '',
		repo_name TEXT NOT NULL DEFAULT '',
		project_path TEXT NOT NULL DEFAULT '',
		branch TEXT NOT NULL,
		path TEXT NOT NULL,
		interval_seconds INTEGER NOT NULL,
		poll_enabled INTEGER NOT NULL DEFAULT TRUE,
		last_synced_at DATETIME,
		last_ok INTEGER NOT NULL DEFAULT FALSE,
		last_error TEXT NOT NULL DEFAULT '',
		last_warnings TEXT NOT NULL DEFAULT '[]',
		last_hash TEXT NOT NULL DEFAULT '',
		failure_class TEXT NOT NULL DEFAULT '',
		consecutive_failures INTEGER NOT NULL DEFAULT 0,
		next_attempt_at DATETIME,
		last_error_class TEXT NOT NULL DEFAULT '',
		poll_suspended INTEGER NOT NULL DEFAULT FALSE,
		poll_suspension_reason TEXT NOT NULL DEFAULT '',
		credential_fingerprint TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL
	);
CREATE TABLE quick_terminal_tabs (
			tab_id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			session_id TEXT,
			sequence INTEGER NOT NULL,
			status TEXT NOT NULL DEFAULT 'connecting',
			exit_code INTEGER,
			error TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(user_id, workspace_id, sequence)
		);
CREATE TABLE quick_terminal_workspace_sequences (
			user_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			next_sequence INTEGER NOT NULL,
			PRIMARY KEY(user_id, workspace_id)
		);
CREATE TABLE repositories (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		source_type TEXT NOT NULL DEFAULT 'local',
		local_path TEXT DEFAULT '',
		provider TEXT DEFAULT '',
		provider_repo_id TEXT DEFAULT '',
		provider_host TEXT DEFAULT '',
		provider_scope TEXT DEFAULT '',
		provider_owner TEXT DEFAULT '',
		provider_name TEXT DEFAULT '',
		remote_url TEXT DEFAULT '',
		default_branch TEXT DEFAULT '',
		worktree_branch_prefix TEXT DEFAULT 'feature/',
		worktree_branch_template TEXT DEFAULT 'feature/{title}-{suffix}',
		pull_before_worktree INTEGER NOT NULL DEFAULT 1,
		setup_script TEXT DEFAULT '',
		cleanup_script TEXT DEFAULT '',
		dev_script TEXT DEFAULT '',
		copy_files TEXT DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		deleted_at TIMESTAMP,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE repository_branch_policies (
		id TEXT PRIMARY KEY,
		repository_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL,
		branch_template TEXT NOT NULL,
		pull_request_target TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE
	);
CREATE TABLE repository_mcp_selections (
		repository_id TEXT NOT NULL,
		mcp_server_id TEXT NOT NULL,
		PRIMARY KEY (repository_id, mcp_server_id),
		FOREIGN KEY (mcp_server_id) REFERENCES mcp_server_definitions(id) ON DELETE CASCADE
	);
CREATE TABLE repository_scripts (
		id TEXT PRIMARY KEY,
		repository_id TEXT NOT NULL,
		name TEXT NOT NULL,
		command TEXT NOT NULL,
		position INTEGER DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE
	);
CREATE TABLE repository_secret_bindings (
		repository_id TEXT NOT NULL,
		key TEXT NOT NULL,
		secret_id TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (repository_id, key),
		FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE
	);
CREATE TABLE repository_set_items (
		id TEXT PRIMARY KEY,
		repository_set_id TEXT NOT NULL,
		repository_id TEXT NOT NULL,
		position INTEGER NOT NULL DEFAULT 0,
		base_branch TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (repository_set_id) REFERENCES repository_sets(id) ON DELETE CASCADE,
		FOREIGN KEY (repository_id) REFERENCES repositories(id) ON DELETE CASCADE,
		UNIQUE(repository_set_id, repository_id)
	);
CREATE TABLE repository_sets (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		UNIQUE(workspace_id, name)
	);
CREATE TABLE run_events (
		run_id TEXT NOT NULL,
		seq INTEGER NOT NULL,
		event_type TEXT NOT NULL,
		level TEXT NOT NULL DEFAULT 'info',
		payload TEXT NOT NULL DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		PRIMARY KEY (run_id, seq)
	);
CREATE TABLE runs (
		id TEXT PRIMARY KEY,
		agent_profile_id TEXT NOT NULL,
		reason TEXT NOT NULL,
		payload TEXT DEFAULT '{}',
		status TEXT NOT NULL DEFAULT 'queued',
		coalesced_count INTEGER DEFAULT 1,
		idempotency_key TEXT,
		context_snapshot TEXT DEFAULT '{}',
		capabilities TEXT NOT NULL DEFAULT '{}',
		input_snapshot TEXT NOT NULL DEFAULT '{}',
		output_summary TEXT NOT NULL DEFAULT '',
		failure_reason TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		retry_count INTEGER DEFAULT 0,
		scheduled_retry_at TIMESTAMP,
		error_message TEXT NOT NULL DEFAULT '',
		cancel_reason TEXT,
		-- outcome (task-delivery-ledger): nullable, one of the eight
		-- Office run outcome values on the finished path, NULL on failed
		-- and on every pre-activation row. See migrateRunOutcome for the
		-- ADD COLUMN that converges existing databases.
		outcome TEXT,
		-- Provider routing (office-provider-routing).
		logical_provider_order TEXT,
		requested_tier TEXT,
		resolved_execution_profile_id TEXT,
		resolved_provider_id TEXT,
		resolved_model TEXT,
		current_route_attempt_seq INTEGER NOT NULL DEFAULT 0,
		routing_blocked_status TEXT,
		session_recovery_block_id TEXT,
		session_recovery_reason TEXT,
		earliest_retry_at TIMESTAMP,
		-- route_cycle_baseline_seq marks the floor at which the current
		-- retry cycle began. excludedFromAttempts filters prior attempt
		-- rows with seq <= baseline so a parked-then-lifted run gets a
		-- fresh exclusion list instead of re-inheriting every provider
		-- that failed in the previous cycle.
		route_cycle_baseline_seq INTEGER NOT NULL DEFAULT 0,
		-- Heartbeat-rework run inspection columns: structured adapter
		-- output, the assembled prompt the agent received, and the
		-- continuation summary that was prepended (if any).
		result_json TEXT NOT NULL DEFAULT '{}',
		assembled_prompt TEXT NOT NULL DEFAULT '',
		summary_injected TEXT NOT NULL DEFAULT '',
		-- continuation_scope is the continuation-summary scope key
		-- (models.ContinuationScopeForRun) decided once at run creation
		-- and persisted so every later reader/writer of this run's
		-- continuation summary uses the same value instead of
		-- re-deriving it against a context_snapshot a coalesced wakeup
		-- may have since patched.
		continuation_scope TEXT NOT NULL DEFAULT '',
		-- Completion-wave identity (parent-wake-wave-identity): both
		-- columns are set together, only for task_children_completed
		-- runs, from one derivation per queued run. wake_wave_key is
		-- the digest idx_run_wake_wave indexes; wake_wave_string is the
		-- plain string the backstop's candidate query compares.
		wake_wave_key TEXT NOT NULL DEFAULT '',
		wake_wave_string TEXT NOT NULL DEFAULT '',
		-- causation_id (office-loop-liveness): copied from the wakeup
		-- request that created this run. '' means uncorrelated.
		causation_id TEXT NOT NULL DEFAULT '',
		requested_at TIMESTAMP NOT NULL,
		claimed_at TIMESTAMP,
		finished_at TIMESTAMP,
		-- Causation chain identity, priority class, actor and workspace
		-- (docs/specs/office/requirements/run-causation-chain.md,
		-- launch-backpressure.md). Kept byte-identical to
		-- migrateLaunchSafetyColumns's ADD COLUMN set so a fresh database
		-- and a migrated one converge on the same shape. Named
		-- chain_causation_id, not causation_id, to stay distinct from the
		-- office-loop-liveness causation_id column above.
		chain_causation_id TEXT NOT NULL DEFAULT '',
		parent_run_id TEXT NOT NULL DEFAULT '',
		causation_depth INTEGER NOT NULL DEFAULT 0,
		priority_class INTEGER NOT NULL DEFAULT 2,
		human_rooted INTEGER NOT NULL DEFAULT 0,
		routine_id TEXT NOT NULL DEFAULT '',
		actor_kind TEXT NOT NULL DEFAULT 'system',
		actor_id TEXT NOT NULL DEFAULT '',
		workspace_id TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE runtime_flag_overrides (
		key TEXT PRIMARY KEY,
		value INTEGER NOT NULL CHECK (value IN (0, 1)),
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
CREATE TABLE secrets (
		id              TEXT PRIMARY KEY,
		name            TEXT NOT NULL,
		user_id         TEXT NOT NULL DEFAULT '',
		scope           TEXT NOT NULL DEFAULT 'global',
		workspace_id    TEXT NOT NULL DEFAULT '',
		encrypted_value BLOB NOT NULL,
		nonce           BLOB NOT NULL,
		created_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	, owner_kind TEXT NOT NULL DEFAULT 'user', team_managed BOOLEAN NOT NULL DEFAULT FALSE, use_policy TEXT NOT NULL DEFAULT 'owner', org_id TEXT NOT NULL DEFAULT '', access_policy TEXT NOT NULL DEFAULT 'admins_only');
CREATE TABLE sentry_configs (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		name TEXT NOT NULL,
		auth_method TEXT NOT NULL,
		url TEXT NOT NULL DEFAULT 'https://sentry.io',
		last_checked_at DATETIME,
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL, team_managed BOOLEAN NOT NULL DEFAULT FALSE,
		UNIQUE(workspace_id, name)
	);
CREATE TABLE sentry_issue_watch_tasks (
		id TEXT PRIMARY KEY,
		issue_watch_id TEXT NOT NULL,
		issue_short_id TEXT NOT NULL,
		issue_url TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		UNIQUE(issue_watch_id, issue_short_id),
		FOREIGN KEY(issue_watch_id) REFERENCES sentry_issue_watches(id) ON DELETE CASCADE
	);
CREATE TABLE sentry_issue_watches (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		-- Bound Sentry instance. NULL = legacy unbound watch (created before a
		-- workspace had an instance, or migrated from the single-config model);
		-- the poller resolves an unbound watch to the workspace's sole instance
		-- at poll time. ON DELETE RESTRICT so an in-use instance cannot be
		-- deleted out from under a watch.
		sentry_instance_id TEXT,
		workflow_id TEXT NOT NULL,
		workflow_step_id TEXT NOT NULL,
		-- Optional repository binding. Empty = unbound (repo-less task, the
		-- historical behaviour). When set, watcher-created tasks launch in an
		-- isolated worktree of this repo cut from base_branch.
		repository_id TEXT NOT NULL DEFAULT '',
		base_branch TEXT NOT NULL DEFAULT '',
		filter_json TEXT NOT NULL DEFAULT '{}',
		agent_profile_id TEXT NOT NULL DEFAULT '',
		executor_profile_id TEXT NOT NULL DEFAULT '',
		prompt TEXT NOT NULL DEFAULT '',
		enabled BOOLEAN NOT NULL DEFAULT 1,
		poll_interval_seconds INTEGER NOT NULL DEFAULT 300,
		max_inflight_tasks INTEGER DEFAULT 5,
		last_polled_at DATETIME,
		last_error TEXT NOT NULL DEFAULT '',
		last_error_at DATETIME,
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL, created_by_user_id TEXT NOT NULL DEFAULT '',
		FOREIGN KEY(sentry_instance_id) REFERENCES sentry_configs(id) ON DELETE RESTRICT
	);
CREATE TABLE session_continuation_snapshots (
			id TEXT PRIMARY KEY,
			attempt_id TEXT NOT NULL,
			session_id TEXT NOT NULL,
			target_generation BIGINT NOT NULL DEFAULT 0,
			submission_id TEXT NOT NULL DEFAULT '',
			authorized_blocks_json TEXT NOT NULL DEFAULT 'null',
			source_message_id TEXT NOT NULL DEFAULT '',
			content TEXT NOT NULL,
			byte_count INTEGER NOT NULL,
			omitted_messages INTEGER NOT NULL DEFAULT 0,
			truncated INTEGER NOT NULL DEFAULT 0,
			content_hash TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			resolved_at TIMESTAMP,
			UNIQUE (attempt_id),
			FOREIGN KEY (attempt_id) REFERENCES session_restore_attempts(id) ON DELETE CASCADE,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE session_file_reviews (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		file_path TEXT NOT NULL,
		reviewed INTEGER NOT NULL DEFAULT 0,
		diff_hash TEXT NOT NULL DEFAULT '',
		reviewed_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE,
		UNIQUE(session_id, file_path)
	);
CREATE TABLE session_recovery_blocks (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			expected_generation BIGINT NOT NULL,
			reason TEXT NOT NULL,
			state TEXT NOT NULL,
			consumer_reference TEXT NOT NULL DEFAULT '',
			delivery_submission_id TEXT NOT NULL DEFAULT '',
			delivery_stream_id TEXT NOT NULL DEFAULT '',
			delivery_sequence BIGINT NOT NULL DEFAULT 0,
			delivery_turn_id TEXT NOT NULL DEFAULT '',
			delivery_outcome TEXT NOT NULL DEFAULT '',
			authorized_action TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			resolved_at TIMESTAMP,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE session_restore_attempts (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL,
			expected_generation BIGINT NOT NULL,
			action TEXT NOT NULL,
			outcome TEXT NOT NULL,
			reason TEXT NOT NULL DEFAULT '',
			target_workspace TEXT NOT NULL DEFAULT '',
			authorized INTEGER NOT NULL DEFAULT 0,
			checkpoint_json TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE session_step_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		from_step_id TEXT,
		to_step_id TEXT NOT NULL,
		trigger TEXT NOT NULL,
		actor_id TEXT,
		metadata TEXT,
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE session_usage_buckets (
	 id TEXT PRIMARY KEY,
	 workspace_id TEXT NOT NULL,
 task_id TEXT NOT NULL,
 session_id TEXT,
	 scope_id TEXT NOT NULL DEFAULT '',
	 subject_id TEXT NOT NULL DEFAULT '',
	 usage_binding_id TEXT NOT NULL DEFAULT '',
	 actor_id TEXT NOT NULL DEFAULT '',
	 actor_status TEXT NOT NULL DEFAULT 'unknown',
	 actor_kind TEXT NOT NULL DEFAULT 'unknown',
	 transcript_id TEXT NOT NULL DEFAULT '',
	 source TEXT NOT NULL,
	 source_record_id TEXT NOT NULL,
	 usage_identity TEXT NOT NULL,
	 model TEXT NOT NULL DEFAULT '',
	 provider TEXT NOT NULL DEFAULT '',
	 agent_client TEXT NOT NULL DEFAULT '',
	 source_version TEXT NOT NULL DEFAULT '',
	 native_scope TEXT NOT NULL DEFAULT '',
	 measurement_source TEXT NOT NULL DEFAULT '',
	 usage_completeness TEXT NOT NULL DEFAULT '',
	 usage_schema_version INTEGER NOT NULL DEFAULT 0,
	 pricing_catalog_version TEXT NOT NULL DEFAULT '',
	 revision BIGINT NOT NULL DEFAULT 0,
	 payload_digest TEXT NOT NULL DEFAULT '',
	 observed_at TIMESTAMP NOT NULL,
	 collected_at TIMESTAMP NOT NULL,
	 input_tokens BIGINT,
	 output_tokens BIGINT,
	 cache_read_tokens BIGINT,
	 cache_write_tokens BIGINT,
	reasoning_tokens BIGINT,
	reasoning_output_tokens BIGINT,
	total_tokens BIGINT,
	 source_total_tokens BIGINT,
	 reported_cache_write_tokens BIGINT,
	 token_semantics_version INTEGER NOT NULL DEFAULT 0,
	 reasoning_inside_output INTEGER NOT NULL DEFAULT 0,
	 cache_read_inside_input INTEGER NOT NULL DEFAULT 0,
	turns BIGINT,
	cost_subcents BIGINT,
	 currency TEXT NOT NULL DEFAULT '',
	 cost_basis TEXT NOT NULL DEFAULT 'unknown',
	 cost_coverage TEXT NOT NULL DEFAULT 'missing',
	 coverage TEXT NOT NULL DEFAULT 'complete',
	 source_timezone TEXT NOT NULL DEFAULT '',
	 attribution_status TEXT NOT NULL DEFAULT 'attributed',
	 coverage_start TIMESTAMP,
	 coverage_end TIMESTAMP,
	 source_date TEXT NOT NULL DEFAULT '',
	 coverage_key TEXT NOT NULL,
	 estimated INTEGER NOT NULL DEFAULT 0,
	 stale INTEGER NOT NULL DEFAULT 0, selection_version BIGINT NOT NULL DEFAULT 0, work_event_id TEXT NOT NULL DEFAULT '', item_id TEXT NOT NULL DEFAULT '', selection_partition TEXT NOT NULL DEFAULT '', selection_coverage TEXT NOT NULL DEFAULT '', work_status TEXT NOT NULL DEFAULT 'unproven', retired INTEGER NOT NULL DEFAULT 0, observation_metadata TEXT NOT NULL DEFAULT '', selection_bundle TEXT NOT NULL DEFAULT '', selection_segment TEXT NOT NULL DEFAULT '', selection_group TEXT NOT NULL DEFAULT '', selection_layout INTEGER NOT NULL DEFAULT 0, selection_token_bundle TEXT NOT NULL DEFAULT '', selection_cost_bundle TEXT NOT NULL DEFAULT '', selection_scan_key TEXT NOT NULL DEFAULT '', selection_span_seconds BIGINT NOT NULL DEFAULT 0, native_accounting_version INTEGER NOT NULL DEFAULT 0,
 UNIQUE(workspace_id, source, source_record_id, usage_identity, model, provider, coverage_key)
);
CREATE TABLE session_usage_measurements (
	 id TEXT PRIMARY KEY,
	 workspace_id TEXT NOT NULL,
 task_id TEXT NOT NULL,
 session_id TEXT,
	 scope_id TEXT NOT NULL DEFAULT '',
	 subject_id TEXT NOT NULL DEFAULT '',
	 usage_binding_id TEXT NOT NULL DEFAULT '',
	 actor_id TEXT NOT NULL DEFAULT '',
	 actor_status TEXT NOT NULL DEFAULT 'unknown',
	 actor_kind TEXT NOT NULL DEFAULT 'unknown',
	 transcript_id TEXT NOT NULL DEFAULT '',
	 source TEXT NOT NULL,
	 source_record_id TEXT NOT NULL,
	 usage_identity TEXT NOT NULL,
	 model TEXT NOT NULL DEFAULT '',
	 provider TEXT NOT NULL DEFAULT '',
	 agent_client TEXT NOT NULL DEFAULT '',
	 source_version TEXT NOT NULL DEFAULT '',
	 native_scope TEXT NOT NULL DEFAULT '',
	 measurement_source TEXT NOT NULL DEFAULT '',
	 usage_completeness TEXT NOT NULL DEFAULT '',
	 usage_schema_version INTEGER NOT NULL DEFAULT 0,
	 pricing_catalog_version TEXT NOT NULL DEFAULT '',
	 revision BIGINT NOT NULL DEFAULT 0,
	 payload_digest TEXT NOT NULL DEFAULT '',
	 observed_at TIMESTAMP NOT NULL,
	 collected_at TIMESTAMP NOT NULL,
	 input_tokens BIGINT,
	 output_tokens BIGINT,
	 cache_read_tokens BIGINT,
	 cache_write_tokens BIGINT,
	reasoning_tokens BIGINT,
	reasoning_output_tokens BIGINT,
	total_tokens BIGINT,
	 source_total_tokens BIGINT,
	 reported_cache_write_tokens BIGINT,
	 token_semantics_version INTEGER NOT NULL DEFAULT 0,
	 reasoning_inside_output INTEGER NOT NULL DEFAULT 0,
	 cache_read_inside_input INTEGER NOT NULL DEFAULT 0,
	turns BIGINT,
	cost_subcents BIGINT,
	 currency TEXT NOT NULL DEFAULT '',
	 cost_basis TEXT NOT NULL DEFAULT 'unknown',
	 cost_coverage TEXT NOT NULL DEFAULT 'missing',
	 coverage TEXT NOT NULL DEFAULT 'complete',
	 source_timezone TEXT NOT NULL DEFAULT '',
	 attribution_status TEXT NOT NULL DEFAULT 'attributed',
	 coverage_start TIMESTAMP,
	 coverage_end TIMESTAMP,
	 source_date TEXT NOT NULL DEFAULT '',
	 coverage_key TEXT NOT NULL DEFAULT '',
	 estimated INTEGER NOT NULL DEFAULT 0,
	 stale INTEGER NOT NULL DEFAULT 0, selection_version BIGINT NOT NULL DEFAULT 0, work_event_id TEXT NOT NULL DEFAULT '', item_id TEXT NOT NULL DEFAULT '', selection_partition TEXT NOT NULL DEFAULT '', selection_coverage TEXT NOT NULL DEFAULT '', work_status TEXT NOT NULL DEFAULT 'unproven', retired INTEGER NOT NULL DEFAULT 0, observation_metadata TEXT NOT NULL DEFAULT '', selection_bundle TEXT NOT NULL DEFAULT '', selection_segment TEXT NOT NULL DEFAULT '', selection_group TEXT NOT NULL DEFAULT '', selection_layout INTEGER NOT NULL DEFAULT 0, selection_token_bundle TEXT NOT NULL DEFAULT '', selection_cost_bundle TEXT NOT NULL DEFAULT '', selection_scan_key TEXT NOT NULL DEFAULT '', selection_span_seconds BIGINT NOT NULL DEFAULT 0, native_accounting_version INTEGER NOT NULL DEFAULT 0,
 UNIQUE(workspace_id, source, source_record_id, usage_identity, model, provider)
);
CREATE TABLE settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE shared_secret_uses (
		id                TEXT PRIMARY KEY,
		secret_id         TEXT NOT NULL,
		workspace_id      TEXT NOT NULL,
		task_id           TEXT NOT NULL DEFAULT '',
		session_id        TEXT NOT NULL DEFAULT '',
		automation_run_id TEXT NOT NULL DEFAULT '',
		actor_user_id     TEXT NOT NULL DEFAULT '',
		env_key           TEXT NOT NULL DEFAULT '',
		grant_authorized  BOOLEAN NOT NULL DEFAULT FALSE,
		used_at           TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	, org_id TEXT NOT NULL DEFAULT '', owner_kind TEXT NOT NULL DEFAULT 'workspace');
CREATE TABLE ssh_connection_audit (id TEXT PRIMARY KEY, actor TEXT NOT NULL, entity_id TEXT NOT NULL, operation TEXT NOT NULL, result TEXT NOT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE ssh_connection_lock (id INTEGER PRIMARY KEY, revision BIGINT NOT NULL);
CREATE TABLE ssh_connection_refs (owner_type TEXT NOT NULL, owner_id TEXT NOT NULL, connection_id TEXT NOT NULL, route_stamp TEXT NOT NULL, PRIMARY KEY (owner_type,owner_id));
CREATE TABLE ssh_connection_requests (actor TEXT NOT NULL, request_id TEXT NOT NULL, digest TEXT NOT NULL, connection_id TEXT NOT NULL, PRIMARY KEY(actor,request_id));
CREATE TABLE ssh_connections (id TEXT PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE ssh_enrollments (actor TEXT NOT NULL,request_id TEXT NOT NULL,connection_id TEXT NOT NULL,digest TEXT NOT NULL,data TEXT NOT NULL,PRIMARY KEY(actor,request_id));
CREATE TABLE ssh_identities (id TEXT PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE ssh_identity_requests (actor TEXT NOT NULL, request_id TEXT NOT NULL, digest TEXT NOT NULL, identity_id TEXT NOT NULL, PRIMARY KEY(actor,request_id));
CREATE TABLE ssh_migrations (executor_id TEXT PRIMARY KEY, data TEXT NOT NULL);
CREATE TABLE task_blockers (
		task_id TEXT NOT NULL,
		blocker_task_id TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		PRIMARY KEY (task_id, blocker_task_id),
		CHECK (task_id != blocker_task_id)
	);
CREATE TABLE task_builtin_mcp_preferences (
			task_id TEXT PRIMARY KEY REFERENCES tasks(id) ON DELETE CASCADE,
			workspace_id TEXT NOT NULL,
			schema_version INTEGER NOT NULL,
			revision BIGINT NOT NULL CHECK (revision > 0),
			packages_json TEXT NOT NULL,
			updated_by TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE task_comments (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		author_type TEXT NOT NULL,
		author_id TEXT NOT NULL,
		body TEXT NOT NULL,
		source TEXT NOT NULL DEFAULT 'user',
		reply_channel_id TEXT DEFAULT '',
		target_agent_profile_id TEXT NOT NULL DEFAULT '',
		target_session_id TEXT NOT NULL DEFAULT '',
		dispatch_state TEXT NOT NULL DEFAULT 'dispatched',
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE task_completion_criteria (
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
		);
CREATE TABLE task_completion_gate_history (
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
		);
CREATE TABLE task_completion_gate_operations (
			operation_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			action TEXT NOT NULL,
			payload_digest TEXT NOT NULL,
			result_json TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE task_completion_sets (
			task_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			revision BIGINT NOT NULL DEFAULT 0 CHECK (revision >= 0),
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		);
CREATE TABLE task_conversation_dirty (
   message_id TEXT PRIMARY KEY, token TEXT NOT NULL, origin TEXT NOT NULL,
   queued_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE task_conversation_documents (
   document_id INTEGER PRIMARY KEY, message_id TEXT NOT NULL UNIQUE, session_id TEXT NOT NULL,
   body TEXT NOT NULL, search_text TEXT NOT NULL, token TEXT NOT NULL,
   created_at TIMESTAMP NOT NULL);
CREATE VIRTUAL TABLE task_conversation_fts USING fts5(search_text, content='task_conversation_documents', content_rowid='document_id', tokenize='trigram case_sensitive 1');
CREATE TABLE task_conversation_index_state (
   id INTEGER PRIMARY KEY, upper_id TEXT NOT NULL, cursor_id TEXT NOT NULL DEFAULT '', complete INTEGER NOT NULL DEFAULT 0);
CREATE TABLE task_creation_attachments (
		task_id TEXT NOT NULL,
		attachment_id TEXT NOT NULL,
		position INTEGER NOT NULL,
		PRIMARY KEY (task_id, attachment_id),
		UNIQUE (task_id, position),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (attachment_id) REFERENCES task_message_attachments(id)
	);
CREATE TABLE task_creation_authorizations (
  kind TEXT NOT NULL,
  creation_id TEXT NOT NULL,
  task_id TEXT NOT NULL,
  PRIMARY KEY(kind,creation_id)
 );
CREATE TABLE task_detached_worktrees (
		task_id TEXT NOT NULL,
		worktree_path TEXT NOT NULL,
		detached_at TIMESTAMP NOT NULL,
		PRIMARY KEY (task_id, worktree_path),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_document_revisions (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		document_key TEXT NOT NULL DEFAULT 'plan',
		revision_number INTEGER NOT NULL,
		title TEXT NOT NULL DEFAULT 'Plan',
		content TEXT NOT NULL DEFAULT '',
		author_kind TEXT NOT NULL DEFAULT 'agent',
		author_name TEXT NOT NULL DEFAULT '',
		revert_of_revision_id TEXT,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		UNIQUE (task_id, document_key, revision_number)
	);
CREATE TABLE task_documents (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		key TEXT NOT NULL DEFAULT 'plan',
		type TEXT NOT NULL DEFAULT 'plan',
		title TEXT NOT NULL DEFAULT 'Plan',
		content TEXT NOT NULL DEFAULT '',
		author_kind TEXT NOT NULL DEFAULT 'agent',
		author_name TEXT NOT NULL DEFAULT '',
		filename TEXT NOT NULL DEFAULT '',
		mime_type TEXT NOT NULL DEFAULT '',
		size_bytes INTEGER NOT NULL DEFAULT 0,
		disk_path TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		UNIQUE(task_id, key)
	);
CREATE TABLE task_environment_checkout_adoptions (
 operation_id TEXT PRIMARY KEY, task_environment_id TEXT NOT NULL, slot_id TEXT NOT NULL,
 receipt_json TEXT NOT NULL, created_at TIMESTAMP NOT NULL,
 UNIQUE(task_environment_id, slot_id),
 FOREIGN KEY(task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE
 );
CREATE TABLE task_environment_kubernetes (
 environment_id TEXT PRIMARY KEY,
 task_id TEXT NOT NULL UNIQUE,
 ownership_generation BIGINT NOT NULL,
 revision BIGINT NOT NULL DEFAULT 1,
 operation_id TEXT NOT NULL DEFAULT '',
 storage_layout TEXT NOT NULL DEFAULT '',
 metadata TEXT NOT NULL DEFAULT '{}',
 control_secret_id TEXT NOT NULL DEFAULT '',
 bootstrap_secret_id TEXT NOT NULL DEFAULT ''
);
CREATE TABLE task_environment_recovery_artifacts (
			task_environment_id TEXT NOT NULL,
			operation_id TEXT NOT NULL,
			worktree_id TEXT NOT NULL,
			owner_task_id TEXT NOT NULL,
			ownership_generation BIGINT NOT NULL,
			session_id TEXT NOT NULL,
			executor_type TEXT NOT NULL,
			repository_id TEXT NOT NULL,
			original_path TEXT NOT NULL,
			replacement_id TEXT NOT NULL,
			replacement_path TEXT NOT NULL,
			layout_version INTEGER NOT NULL,
			provenance TEXT NOT NULL,
			artifact_paths_json TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL, artifact_identities_json TEXT NOT NULL DEFAULT '{}',
			PRIMARY KEY (task_environment_id, operation_id, worktree_id),
			FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE
		);
CREATE TABLE task_environment_recovery_claims (
			task_environment_id TEXT PRIMARY KEY,
			owner_task_id TEXT NOT NULL,
			ownership_generation BIGINT NOT NULL,
			session_id TEXT NOT NULL,
			operation_id TEXT NOT NULL,
			executor_type TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE
		);
CREATE TABLE task_environment_recovery_operations (
			task_environment_id TEXT PRIMARY KEY,
			owner_task_id TEXT NOT NULL,
			ownership_generation BIGINT NOT NULL,
			session_id TEXT NOT NULL,
			operation_id TEXT NOT NULL,
			attempt_id TEXT NOT NULL,
			error_stamp TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL,
			revision BIGINT NOT NULL,
			runner_instance_id TEXT NOT NULL,
			state TEXT NOT NULL,
			phase TEXT NOT NULL,
			repository_id TEXT NOT NULL DEFAULT '',
			repository_position INTEGER NOT NULL DEFAULT 0,
			repository_total INTEGER NOT NULL DEFAULT 0,
			completed_slots INTEGER NOT NULL DEFAULT 0,
			workspace_complete BOOLEAN NOT NULL DEFAULT FALSE,
			agent_ready BOOLEAN NOT NULL DEFAULT FALSE,
			selected_repository_ids_json TEXT NOT NULL,
			started_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			ended_at TIMESTAMP,
			reason_code TEXT NOT NULL DEFAULT '',
			FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE
		);
CREATE TABLE task_environment_repos (
		id TEXT PRIMARY KEY,
		task_environment_id TEXT NOT NULL,
		repository_id TEXT NOT NULL,
		workspace_relative_path TEXT NOT NULL DEFAULT '',
		branch_slug TEXT NOT NULL DEFAULT '',
		worktree_id TEXT DEFAULT '',
		worktree_path TEXT DEFAULT '',
		worktree_branch TEXT DEFAULT '',
		worktree_branch_owner TEXT NOT NULL DEFAULT 'unknown',
		worktree_integration_ref TEXT NOT NULL DEFAULT '',
		worktree_recovery_head_sha TEXT NOT NULL DEFAULT '',
		worktree_source_clone_path TEXT NOT NULL DEFAULT '',
		worktree_source_common_dir TEXT NOT NULL DEFAULT '',
		worktree_branch_compacted_at TIMESTAMP,
		worktree_origin TEXT NOT NULL DEFAULT 'kandev',
		position INTEGER DEFAULT 0,
		error_message TEXT DEFAULT '',
		status TEXT NOT NULL DEFAULT 'active',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		merged_at TIMESTAMP,
		deleted_at TIMESTAMP,
		FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE,
		UNIQUE(task_environment_id, repository_id, branch_slug)
	);
CREATE TABLE task_environments (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		ownership_generation INTEGER NOT NULL DEFAULT 1,
		executor_type TEXT NOT NULL DEFAULT '',
		executor_id TEXT DEFAULT '',
		executor_profile_id TEXT DEFAULT '',
		control_port INTEGER DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'creating',
		materialization_session_id TEXT DEFAULT '',
		worktree_preparation_root TEXT,
		workspace_path TEXT DEFAULT '',
		workspace_layout TEXT NOT NULL DEFAULT '',
		container_id TEXT DEFAULT '',
		container_bootstrap_nonce_secret_id TEXT DEFAULT '',
		container_control_auth_token_secret_id TEXT DEFAULT '',
		sandbox_id TEXT DEFAULT '',
		task_dir_name TEXT DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL, retired_at TIMESTAMP,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_management_claim_history (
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
		);
CREATE TABLE task_management_claims (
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
		);
CREATE TABLE task_mcp_selections (
		task_id TEXT NOT NULL,
		mcp_server_id TEXT NOT NULL,
		PRIMARY KEY (task_id, mcp_server_id),
		FOREIGN KEY (mcp_server_id) REFERENCES mcp_server_definitions(id) ON DELETE CASCADE
	);
CREATE TABLE task_message_attachments (
		id TEXT PRIMARY KEY,
		owner_id TEXT NOT NULL DEFAULT '',
		workspace_id TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		message_id TEXT NOT NULL DEFAULT '',
		queue_id TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		mime_type TEXT NOT NULL DEFAULT 'application/octet-stream',
		kind TEXT NOT NULL DEFAULT 'resource',
		delivery_mode TEXT NOT NULL DEFAULT 'prompt',
		size_bytes INTEGER NOT NULL,
		storage_key TEXT NOT NULL UNIQUE,
		state TEXT NOT NULL DEFAULT 'staged',
		expires_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
	);
CREATE TABLE task_message_payloads (
			digest TEXT PRIMARY KEY,
			compressed_content BLOB NOT NULL,
			uncompressed_size INTEGER NOT NULL,
			compressed_size INTEGER NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE task_message_send_operations (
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
			state TEXT NOT NULL CHECK (state IN ('pending', 'committed', 'failed')),
			delivery_status TEXT NOT NULL DEFAULT '',
			message_id TEXT NOT NULL DEFAULT '',
			queued_entry_id TEXT NOT NULL DEFAULT '',
			failure_code TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			settled_at TIMESTAMP
		);
CREATE TABLE task_message_shell_output (
  message_id TEXT PRIMARY KEY REFERENCES task_session_messages(id) ON DELETE CASCADE,
  identity TEXT NOT NULL,
  header TEXT NOT NULL,
  stdout_start BIGINT NOT NULL,
  stdout_end BIGINT NOT NULL,
  stderr_start BIGINT NOT NULL,
  stderr_end BIGINT NOT NULL,
  last_sequence BIGINT NOT NULL
 );
CREATE TABLE task_message_shell_output_chunks (
  message_id TEXT NOT NULL REFERENCES task_message_shell_output(message_id) ON DELETE CASCADE,
  field TEXT NOT NULL,
  ordinal BIGINT NOT NULL,
  content BLOB NOT NULL,
  PRIMARY KEY(message_id,field,ordinal)
 );
CREATE TABLE task_plan_comment_admissions (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		plan_id TEXT NOT NULL,
		request_fingerprint TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (plan_id, task_id) REFERENCES task_plans(id, task_id) ON DELETE CASCADE
	);
CREATE TABLE task_plan_comment_attachments (
		comment_id TEXT NOT NULL REFERENCES task_plan_comments(id) ON DELETE CASCADE,
		attachment_id TEXT NOT NULL UNIQUE REFERENCES task_message_attachments(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		PRIMARY KEY (comment_id, position)
	);
CREATE TABLE task_plan_comments (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		plan_id TEXT NOT NULL,
		body TEXT NOT NULL,
		selected_text TEXT NOT NULL,
		anchor_from INTEGER NOT NULL,
		anchor_to INTEGER NOT NULL,
		version INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (plan_id, task_id) REFERENCES task_plans(id, task_id) ON DELETE CASCADE
	);
CREATE TABLE task_plan_revisions (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		revision_number INTEGER NOT NULL,
		title TEXT NOT NULL DEFAULT 'Plan',
		content TEXT NOT NULL DEFAULT '',
		author_kind TEXT NOT NULL DEFAULT 'agent',
		author_name TEXT NOT NULL DEFAULT '',
		revert_of_revision_id TEXT,
		workflow_step_id TEXT NOT NULL DEFAULT '',
		workflow_step_name TEXT NOT NULL DEFAULT '',
		workflow_step_color TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		UNIQUE (task_id, revision_number)
	);
CREATE TABLE task_plans (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL DEFAULT 'Plan',
		content TEXT NOT NULL DEFAULT '',
		created_by TEXT NOT NULL DEFAULT 'agent',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		write_version TEXT NOT NULL DEFAULT '',
		comments_revision INTEGER NOT NULL DEFAULT 0,
		implementation_started_at TIMESTAMP,
		implementation_started_session_id TEXT,
		implementation_started_by TEXT,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_preview_feedback (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		kind TEXT NOT NULL CHECK (kind IN ('text', 'element', 'screenshot')),
		comment TEXT NOT NULL,
		source_kind TEXT NOT NULL CHECK (source_kind IN ('browser', 'html_file')),
		source_session_id TEXT,
		source_label TEXT NOT NULL,
		source_path TEXT,
		page_route TEXT NOT NULL,
		page_title TEXT NOT NULL,
		selected_text TEXT,
		text_anchor_json TEXT,
		element_snapshot_json TEXT,
		capture_rect_json TEXT,
		screenshot_attachment_id TEXT UNIQUE,
		version INTEGER NOT NULL DEFAULT 1,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (screenshot_attachment_id) REFERENCES task_message_attachments(id),
		CHECK (
			(kind = 'text' AND selected_text IS NOT NULL AND text_anchor_json IS NOT NULL
				AND element_snapshot_json IS NULL AND screenshot_attachment_id IS NULL)
			OR (kind = 'element' AND selected_text IS NULL AND text_anchor_json IS NULL
				AND element_snapshot_json IS NOT NULL AND screenshot_attachment_id IS NULL)
			OR (kind = 'screenshot' AND selected_text IS NULL AND text_anchor_json IS NULL
				AND element_snapshot_json IS NULL AND capture_rect_json IS NOT NULL
				AND screenshot_attachment_id IS NOT NULL)
		)
	);
CREATE TABLE task_preview_feedback_admissions (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		request_fingerprint TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_preview_feedback_collections (
		task_id TEXT PRIMARY KEY,
		revision INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_relations (
		task_id_low TEXT NOT NULL,
		task_id_high TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (task_id_low, task_id_high),
		CHECK (task_id_low < task_id_high)
	);
CREATE TABLE task_repositories (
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
	);
CREATE TABLE task_resource_cleanup_jobs (
		id TEXT PRIMARY KEY,
		operation_id TEXT NOT NULL UNIQUE,
		task_id TEXT NOT NULL,
		trigger TEXT NOT NULL,
		state TEXT NOT NULL DEFAULT 'pending',
		resource_snapshot TEXT NOT NULL DEFAULT '{}',
		attempts INTEGER NOT NULL DEFAULT 0,
		next_attempt_at TIMESTAMP,
		last_error TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		completed_at TIMESTAMP
	, workspace_protection TEXT NOT NULL DEFAULT 'unclassified');
CREATE TABLE task_review_findings (
		id TEXT PRIMARY KEY,
		run_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		repository_id TEXT NOT NULL DEFAULT '',
		repository_name TEXT NOT NULL DEFAULT '',
		file_path TEXT NOT NULL,
		start_line INTEGER NOT NULL,
		end_line INTEGER NOT NULL,
		side TEXT NOT NULL DEFAULT 'additions',
		severity TEXT NOT NULL DEFAULT 'minor',
		category TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL,
		body TEXT NOT NULL DEFAULT '',
		suggestion TEXT NOT NULL DEFAULT '',
		anchor_text TEXT NOT NULL DEFAULT '',
		file_diff_hash TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'open',
		resolved_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (run_id) REFERENCES task_review_runs(id) ON DELETE CASCADE,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_review_runs (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL DEFAULT '',
		trigger TEXT NOT NULL DEFAULT 'manual',
		workflow_step_id TEXT NOT NULL DEFAULT '',
		agent_id TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'pending',
		error_code TEXT NOT NULL DEFAULT '',
		error_message TEXT NOT NULL DEFAULT '',
		summary TEXT NOT NULL DEFAULT '',
		finding_count INTEGER NOT NULL DEFAULT 0,
		file_count INTEGER NOT NULL DEFAULT 0,
		repository_count INTEGER NOT NULL DEFAULT 0,
		prompt_tokens INTEGER NOT NULL DEFAULT 0,
		response_tokens INTEGER NOT NULL DEFAULT 0,
		duration_ms INTEGER NOT NULL DEFAULT 0,
		entry_id TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		completed_at TIMESTAMP,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_background_action_receipts (
		id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		run_id TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL,
		operation_id TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT '',
		error TEXT NOT NULL DEFAULT '',
		uncertain INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_background_runs (
		id TEXT NOT NULL,
		workload_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		provider_run_key TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'unknown',
		exit_code INTEGER,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_background_work (
		id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT 'unknown',
		title TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT 'unknown',
		parent_work_id TEXT,
		origin_turn_id TEXT NOT NULL DEFAULT '',
		source_message_id TEXT NOT NULL DEFAULT '',
		source_call_id TEXT NOT NULL DEFAULT '',
		capabilities TEXT NOT NULL DEFAULT '',
		exit_code INTEGER,
		output TEXT NOT NULL DEFAULT '',
		output_truncated INTEGER NOT NULL DEFAULT 0,
		output_offset INTEGER NOT NULL DEFAULT 0,
		started_at TIMESTAMP,
		finished_at TIMESTAMP,
		revision INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (session_id, id),
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_commits (
		id TEXT PRIMARY KEY,
		session_id TEXT NOT NULL,
		commit_sha TEXT NOT NULL,
		parent_sha TEXT DEFAULT '',
		author_name TEXT DEFAULT '',
		author_email TEXT DEFAULT '',
		commit_message TEXT DEFAULT '',
		committed_at TIMESTAMP NOT NULL,
		pre_commit_snapshot_id TEXT DEFAULT '',
		post_commit_snapshot_id TEXT DEFAULT '',
		files_changed INTEGER DEFAULT 0,
		insertions INTEGER DEFAULT 0,
		deletions INTEGER DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_compactions (
			session_id TEXT NOT NULL,
			provider TEXT NOT NULL,
			native_session_id TEXT NOT NULL,
			compaction_attempt_id TEXT NOT NULL,
			incarnation_id TEXT NOT NULL DEFAULT '',
			harness_generation BIGINT NOT NULL,
			delivery_stream_id TEXT NOT NULL,
			delivery_sequence BIGINT NOT NULL,
			observed_at TIMESTAMP NOT NULL,
			created_at TIMESTAMP NOT NULL,
			PRIMARY KEY (session_id, provider, native_session_id, compaction_attempt_id),
			FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
		);
CREATE TABLE task_session_git_snapshots (
		id TEXT PRIMARY KEY,
		task_environment_id TEXT NOT NULL,
		session_id TEXT,
		snapshot_type TEXT NOT NULL,
		branch TEXT NOT NULL,
		remote_branch TEXT DEFAULT '',
		head_commit TEXT DEFAULT '',
		base_commit TEXT DEFAULT '',
		ahead INTEGER DEFAULT 0,
		behind INTEGER DEFAULT 0,
		files TEXT DEFAULT '{}',
		triggered_by TEXT DEFAULT '',
		metadata TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL, content_digest TEXT NOT NULL DEFAULT '',
		FOREIGN KEY (task_environment_id) REFERENCES task_environments(id) ON DELETE CASCADE,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE SET NULL
	);
CREATE TABLE task_session_mcp_exclusions (
		workspace_id TEXT NOT NULL,
		task_session_id TEXT NOT NULL,
		mcp_server_id TEXT NOT NULL REFERENCES mcp_server_definitions(id) ON DELETE CASCADE,
		PRIMARY KEY (workspace_id, task_session_id, mcp_server_id)
	);
CREATE TABLE task_session_mcp_selections (
		task_session_id TEXT NOT NULL,
		mcp_server_id TEXT NOT NULL,
		PRIMARY KEY (task_session_id, mcp_server_id),
		FOREIGN KEY (mcp_server_id) REFERENCES mcp_server_definitions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_messages (
		id TEXT PRIMARY KEY,
		task_session_id TEXT NOT NULL,
		task_id TEXT DEFAULT '',
		turn_id TEXT NOT NULL,
		author_type TEXT NOT NULL DEFAULT 'user',
		author_id TEXT DEFAULT '',
		content TEXT NOT NULL,
		requests_input INTEGER DEFAULT 0,
		type TEXT NOT NULL DEFAULT 'message',
		metadata TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, prompt_seq INTEGER NOT NULL DEFAULT 0, payload_digest TEXT NOT NULL DEFAULT '', payload_size INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY (task_session_id) REFERENCES task_sessions(id) ON DELETE CASCADE,
		FOREIGN KEY (turn_id) REFERENCES task_session_turns(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_notices (
			session_id TEXT NOT NULL REFERENCES task_sessions(id) ON DELETE CASCADE,
			notice_key TEXT NOT NULL,
			agent_type TEXT NOT NULL,
			condition TEXT NOT NULL,
			severity TEXT NOT NULL,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			first_at TIMESTAMP NOT NULL,
			revision BIGINT NOT NULL DEFAULT 0,
			visibility TEXT NOT NULL DEFAULT 'visible',
			pending_attempt TEXT NOT NULL DEFAULT '',
			pending_recorded_model TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (session_id, notice_key)
		);
CREATE TABLE task_session_prompt_seq (
			task_session_id TEXT PRIMARY KEY,
			last_seq INTEGER NOT NULL
		);
CREATE TABLE task_session_subagents (
		id                  TEXT PRIMARY KEY,
		task_session_id     TEXT NOT NULL,
		task_id             TEXT NOT NULL,
		turn_id             TEXT,
		tool_call_id        TEXT NOT NULL,
		agent_execution_id  TEXT NOT NULL DEFAULT 'unknown',
		parent_tool_call_id TEXT,
		subagent_type       TEXT,
		description         TEXT,
		agent_id            TEXT,
		child_session_id    TEXT,
		model               TEXT,
		agent_status        TEXT,
		tool_status         TEXT,
		is_async            INTEGER NOT NULL DEFAULT 0,
		total_tokens        INTEGER,
		tool_use_count      INTEGER,
		duration_ms         INTEGER,
		source              TEXT NOT NULL DEFAULT 'live',
		observed_at         TIMESTAMP NOT NULL,
		settled_at          TIMESTAMP,
		updated_at          TIMESTAMP NOT NULL,
		UNIQUE (task_session_id, agent_execution_id, tool_call_id),
		FOREIGN KEY (task_session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE task_session_turns (
		id TEXT PRIMARY KEY,
		task_session_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		started_at TIMESTAMP NOT NULL,
		completed_at TIMESTAMP,
		execution_profile_id TEXT NOT NULL DEFAULT '',
		route_generation BIGINT NOT NULL DEFAULT 0,
		usage_binding_id TEXT NOT NULL DEFAULT '',
		metadata TEXT DEFAULT '{}',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_session_id) REFERENCES task_sessions(id) ON DELETE CASCADE
	);
CREATE TABLE "task_sessions" (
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
			state_layout TEXT, workspace_path TEXT DEFAULT '', name TEXT DEFAULT '', last_read_message_id TEXT DEFAULT '', copilot_managed_plugins_warning_at TIMESTAMP, queue_incarnation_id TEXT NOT NULL DEFAULT '',
			FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
		);
CREATE TABLE task_shares (
	id                  TEXT PRIMARY KEY,
	task_session_id     TEXT NOT NULL,
	backend             TEXT NOT NULL,
	external_id         TEXT NOT NULL,
	external_url        TEXT NOT NULL,
	snapshot_size_bytes INTEGER NOT NULL,
	created_at          DATETIME NOT NULL,
	revoked_at          DATETIME NULL,
	view_count          INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE task_status_summaries (
		task_id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 0,
		summary TEXT NOT NULL DEFAULT '{}',
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_step_transitions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		session_id TEXT REFERENCES task_sessions(id) ON DELETE SET NULL,
		from_workflow_id TEXT,
		from_workflow_step_id TEXT,
		to_workflow_id TEXT,
		to_workflow_step_id TEXT,
		trigger TEXT NOT NULL,
		actor_kind TEXT NOT NULL,
		actor_id TEXT,
		causing_run_id TEXT,
		contract_version INTEGER NOT NULL,
		occurred_at TIMESTAMP NOT NULL
	);
CREATE TABLE task_transfer_audit (
		id TEXT PRIMARY KEY,
		operation_id TEXT NOT NULL,
		actor_kind TEXT NOT NULL,
		actor_id TEXT NOT NULL DEFAULT '',
		actor_session_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL,
		source_workspace_id TEXT NOT NULL,
		source_workflow_id TEXT NOT NULL,
		source_step_id TEXT NOT NULL,
		destination_workspace_id TEXT NOT NULL,
		destination_workflow_id TEXT NOT NULL,
		destination_step_id TEXT NOT NULL,
		task_generation TIMESTAMP NOT NULL,
		session_census_json TEXT NOT NULL,
		preservation_digest TEXT NOT NULL,
		idempotency_key TEXT NOT NULL,
		preservation_policy TEXT NOT NULL,
		result TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE task_transfer_operations (
		id TEXT PRIMARY KEY,
		source_workspace_id TEXT NOT NULL,
		idempotency_key TEXT NOT NULL,
		request_digest TEXT NOT NULL,
		actor_kind TEXT NOT NULL,
		actor_id TEXT NOT NULL,
		actor_session_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL,
		receipt_json TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE task_transfer_serialization (
		id INTEGER PRIMARY KEY,
		version INTEGER NOT NULL DEFAULT 0
	);
CREATE TABLE task_usage_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		usage_event_id TEXT NOT NULL,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		session_id TEXT REFERENCES task_sessions(id) ON DELETE SET NULL,
		turn_id TEXT,
		usage_binding_id TEXT NOT NULL DEFAULT '',
		agent_profile_id TEXT NOT NULL DEFAULT '',
		agent_type TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		provider TEXT NOT NULL DEFAULT '',
		provider_thread_id TEXT NOT NULL DEFAULT '',
		provider_turn_id TEXT NOT NULL DEFAULT '',
		provider_response_id TEXT NOT NULL DEFAULT '',
		native_scope TEXT NOT NULL DEFAULT '',
		measurement_source TEXT NOT NULL DEFAULT '',
		usage_completeness TEXT NOT NULL DEFAULT '',
		usage_schema_version INTEGER NOT NULL DEFAULT 0,
		tokens_in BIGINT NOT NULL DEFAULT 0,
		tokens_cached_read BIGINT,
		tokens_cached_write BIGINT,
		tokens_out BIGINT,
		tokens_thought BIGINT,
		reasoning_output_tokens BIGINT,
		reported_cache_write_tokens BIGINT,
		reported_total_tokens BIGINT,
		tokens_total BIGINT NOT NULL DEFAULT 0,
		cost_subcents BIGINT NOT NULL DEFAULT 0,
		cost_source TEXT NOT NULL,
		estimated INTEGER NOT NULL DEFAULT 0,
		rate_input_per_million BIGINT,
		rate_cached_read_per_million BIGINT,
		rate_cached_write_per_million BIGINT,
		rate_output_per_million BIGINT,
		pricing_catalog_version TEXT,
		contract_version INTEGER NOT NULL,
		occurred_at TIMESTAMP NOT NULL,
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE task_walkthroughs (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL DEFAULT 'Walkthrough',
		steps TEXT NOT NULL DEFAULT '[]',
		created_by TEXT NOT NULL DEFAULT 'agent',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE task_workflow_session_bindings (
		task_id TEXT NOT NULL,
		target_key TEXT NOT NULL,
		workflow_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		session_id TEXT,
		operation_id TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (task_id, target_key),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		FOREIGN KEY (session_id) REFERENCES task_sessions(id) ON DELETE SET NULL
	);
CREATE TABLE task_workspace_folders (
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
CREATE TABLE task_workspace_group_members (
		workspace_group_id TEXT NOT NULL,
		task_id TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'member',
		released_at TIMESTAMP,
		release_reason TEXT NOT NULL DEFAULT '',
		released_by_cascade_id TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		PRIMARY KEY (workspace_group_id, task_id),
		FOREIGN KEY (workspace_group_id) REFERENCES task_workspace_groups(id) ON DELETE CASCADE
	);
CREATE TABLE task_workspace_groups (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL,
		owner_task_id TEXT NOT NULL,
		ownership_generation INTEGER NOT NULL DEFAULT 1,
		materialized_path TEXT NOT NULL DEFAULT '',
		materialized_environment_id TEXT NOT NULL DEFAULT '',
		materialized_kind TEXT NOT NULL,
		owned_by_kandev INTEGER NOT NULL DEFAULT 0,
		cleanup_policy TEXT NOT NULL DEFAULT 'never_delete',
		cleanup_status TEXT NOT NULL DEFAULT 'active',
		cleaned_at TIMESTAMP,
		cleanup_error TEXT NOT NULL DEFAULT '',
		restore_status TEXT NOT NULL DEFAULT 'not_needed',
		restore_error TEXT NOT NULL DEFAULT '',
		restore_config_json TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE "tasks" (
			id TEXT PRIMARY KEY,
 executor_actor_user_id TEXT NOT NULL DEFAULT '',
			workspace_id TEXT NOT NULL DEFAULT '',
			initial_workspace_layout TEXT NOT NULL DEFAULT '',
			workflow_id TEXT NOT NULL DEFAULT '',
			workflow_step_id TEXT NOT NULL DEFAULT '',
			workflow_agent_overrides TEXT,
			title TEXT NOT NULL,
			description TEXT DEFAULT '',
			flag_note TEXT NOT NULL DEFAULT '',
			state TEXT DEFAULT 'TODO',
			priority TEXT NOT NULL DEFAULT 'medium'
				CHECK (priority IN ('critical','high','medium','low')),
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
			archived_by_cascade_id TEXT DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			origin TEXT DEFAULT 'manual',
			project_id TEXT DEFAULT '',
			labels TEXT DEFAULT '[]',
			identifier TEXT,
			checkout_agent_id TEXT,
			checkout_at TIMESTAMP,
			checkout_run_id TEXT,
			external_id TEXT COLLATE BINARY,
			external_id_settled_at TIMESTAMP,
			assignee_user_id TEXT NOT NULL DEFAULT '',
			assignment_generation INTEGER NOT NULL DEFAULT 0
		);
CREATE VIRTUAL TABLE tasks_fts USING fts5(
			title, description, identifier
		);
CREATE TABLE telemetry_activations (
			contract_key     TEXT      NOT NULL,
			contract_version INTEGER   NOT NULL,
			activated_at     TIMESTAMP NOT NULL,
			PRIMARY KEY (contract_key, contract_version)
		);
CREATE TABLE turn_change_content_leases (
	id TEXT PRIMARY KEY,
	change_set_id TEXT NOT NULL REFERENCES turn_change_sets(id) ON DELETE CASCADE,
	expires_at TIMESTAMP NOT NULL,
	created_at TIMESTAMP NOT NULL
);
CREATE TABLE turn_change_content_links (
	file_change_id TEXT NOT NULL REFERENCES turn_file_changes(id) ON DELETE CASCADE,
	variant TEXT NOT NULL CHECK (variant IN ('canonical_patch', 'filtered_patch', 'old_rendering', 'new_rendering')),
	content_id TEXT NOT NULL REFERENCES turn_change_contents(id) ON DELETE RESTRICT,
	created_at TIMESTAMP NOT NULL,
	PRIMARY KEY (file_change_id, variant)
);
CREATE TABLE turn_change_contents (
	id TEXT PRIMARY KEY,
	digest TEXT NOT NULL UNIQUE,
	codec TEXT NOT NULL,
	uncompressed_bytes BIGINT NOT NULL CHECK (uncompressed_bytes >= 0),
	payload_bytes BLOB NOT NULL,
	created_at TIMESTAMP NOT NULL
);
CREATE TABLE turn_change_sets (
	id TEXT PRIMARY KEY,
	task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	session_id TEXT NOT NULL REFERENCES task_sessions(id) ON DELETE CASCADE,
	turn_id TEXT NOT NULL REFERENCES task_session_turns(id) ON DELETE CASCADE,
	task_environment_id TEXT NOT NULL,
	revision BIGINT NOT NULL DEFAULT 1 CHECK (revision > 0),
	runtime_execution_id TEXT NOT NULL DEFAULT '',
	startup_attempt_id TEXT NOT NULL DEFAULT '',
	prompt_generation BIGINT NOT NULL DEFAULT 0,
	execution_profile_id TEXT NOT NULL DEFAULT '',
	route_generation BIGINT NOT NULL DEFAULT 0,
	capture_enabled BOOLEAN NOT NULL DEFAULT FALSE,
	start_accepted BOOLEAN NOT NULL DEFAULT FALSE,
	complete BOOLEAN NOT NULL DEFAULT FALSE,
	summary_complete BOOLEAN NOT NULL DEFAULT FALSE,
	content_complete BOOLEAN NOT NULL DEFAULT FALSE,
	settings_user_id TEXT NOT NULL DEFAULT '',
	actor_id TEXT NOT NULL DEFAULT '',
	settings_revision BIGINT NOT NULL DEFAULT 0,
	resolution_kind TEXT NOT NULL DEFAULT '',
	availability TEXT NOT NULL DEFAULT 'pending'
		CHECK (availability IN ('pending', 'ready', 'unavailable', 'failed', 'expired')),
	reason TEXT NOT NULL DEFAULT '',
	turn_ordinal BIGINT NOT NULL DEFAULT 0,
	terminal_at TIMESTAMP,
	terminal_outcome TEXT NOT NULL DEFAULT '',
	final_assistant_message_id TEXT NOT NULL DEFAULT '',
	terminal_capture_started_at TIMESTAMP,
	terminal_capture_execution_id TEXT NOT NULL DEFAULT '',
	terminal_capture_startup_attempt_id TEXT NOT NULL DEFAULT '',
	terminal_capture_prompt_generation BIGINT NOT NULL DEFAULT 0,
	terminal_capture_environment_id TEXT NOT NULL DEFAULT '',
	terminal_capture_outcome TEXT NOT NULL DEFAULT '',
	terminal_capture_final_message_id TEXT NOT NULL DEFAULT '',
	fallback_anchor TEXT NOT NULL DEFAULT '',
	file_count BIGINT NOT NULL DEFAULT 0,
	added_lines BIGINT,
	deleted_lines BIGINT,
	binary_file_count BIGINT NOT NULL DEFAULT 0,
	unknown_count_file_count BIGINT NOT NULL DEFAULT 0,
	repository_count BIGINT NOT NULL DEFAULT 0,
	retain_until TIMESTAMP,
	expiry_reason TEXT NOT NULL DEFAULT '',
	content_bytes BIGINT NOT NULL DEFAULT 0,
	overlap_intervals_json TEXT NOT NULL DEFAULT '[]',
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL,
	UNIQUE (task_id, session_id, turn_id)
);
CREATE TABLE turn_file_changes (
	id TEXT PRIMARY KEY,
	repository_change_id TEXT NOT NULL REFERENCES turn_repository_changes(id) ON DELETE CASCADE,
	checkout_id TEXT NOT NULL,
	path TEXT NOT NULL DEFAULT '',
	path_bytes BLOB NOT NULL,
	old_path TEXT,
	old_path_bytes BLOB,
	kind TEXT NOT NULL CHECK (kind IN ('added', 'deleted', 'modified', 'renamed', 'copied', 'mode_changed', 'type_changed')),
	old_blob_oid TEXT NOT NULL DEFAULT '',
	new_blob_oid TEXT NOT NULL DEFAULT '',
	old_mode TEXT NOT NULL DEFAULT '',
	new_mode TEXT NOT NULL DEFAULT '',
	submodule BOOLEAN NOT NULL DEFAULT FALSE,
	is_binary BOOLEAN NOT NULL DEFAULT FALSE,
	added_lines BIGINT,
	deleted_lines BIGINT,
	canonical_content_id TEXT NOT NULL DEFAULT '',
	filtered_content_id TEXT NOT NULL DEFAULT '',
	old_content_id TEXT NOT NULL DEFAULT '',
	new_content_id TEXT NOT NULL DEFAULT '',
	content_availability TEXT NOT NULL DEFAULT 'pending'
		CHECK (content_availability IN ('pending', 'ready', 'unavailable', 'failed', 'expired')),
	content_reason TEXT NOT NULL DEFAULT '',
	content_truncated BOOLEAN NOT NULL DEFAULT FALSE,
	canonical_content_bytes BIGINT NOT NULL DEFAULT 0,
	created_at TIMESTAMP NOT NULL,
	UNIQUE (repository_change_id, path_bytes)
);
CREATE TABLE turn_history_cleanup_intents (
			id TEXT PRIMARY KEY,
			source_id TEXT NOT NULL DEFAULT '',
			start_ref TEXT NOT NULL DEFAULT '',
			end_ref TEXT NOT NULL DEFAULT '',
			start_commit_oid TEXT NOT NULL DEFAULT '',
			end_commit_oid TEXT NOT NULL DEFAULT '',
			change_set_id TEXT NOT NULL DEFAULT '',
			checkout_id TEXT NOT NULL DEFAULT '',
			repository_id TEXT NOT NULL DEFAULT '',
			source_git_dir TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE turn_repository_changes (
	id TEXT PRIMARY KEY,
	change_set_id TEXT NOT NULL REFERENCES turn_change_sets(id) ON DELETE CASCADE,
	checkout_id TEXT NOT NULL,
	environment_repo_id TEXT NOT NULL DEFAULT '',
	task_repository_id TEXT NOT NULL DEFAULT '',
	repository_id TEXT NOT NULL DEFAULT '',
	worktree_id TEXT NOT NULL DEFAULT '',
	display_name TEXT NOT NULL DEFAULT '',
	repository_subpath TEXT NOT NULL DEFAULT '',
	start_commit_oid TEXT NOT NULL DEFAULT '',
	start_tree_oid TEXT NOT NULL DEFAULT '',
	end_commit_oid TEXT NOT NULL DEFAULT '',
	end_tree_oid TEXT NOT NULL DEFAULT '',
	hash_algorithm TEXT NOT NULL DEFAULT '',
	start_captured_at TIMESTAMP,
	end_captured_at TIMESTAMP,
	start_ref TEXT NOT NULL DEFAULT '',
	end_ref TEXT NOT NULL DEFAULT '',
	availability TEXT NOT NULL DEFAULT 'pending'
		CHECK (availability IN ('pending', 'ready', 'unavailable', 'failed', 'expired')),
	reason TEXT NOT NULL DEFAULT '',
	cleanup_pending BOOLEAN NOT NULL DEFAULT FALSE,
	content_source TEXT NOT NULL DEFAULT '',
	source_git_dir TEXT NOT NULL DEFAULT '',
	preservation_state TEXT NOT NULL DEFAULT '',
	preservation_reason TEXT NOT NULL DEFAULT '',
	preservation_attempts BIGINT NOT NULL DEFAULT 0,
	preservation_bytes BIGINT NOT NULL DEFAULT 0,
	preservation_receipt TEXT NOT NULL DEFAULT '',
	enumeration_complete BOOLEAN NOT NULL DEFAULT FALSE,
	comparison_complete BOOLEAN NOT NULL DEFAULT FALSE,
	content_complete BOOLEAN NOT NULL DEFAULT FALSE,
	start_provenance_json TEXT NOT NULL DEFAULT '',
	end_provenance_json TEXT NOT NULL DEFAULT '',
	comparison_version BIGINT NOT NULL DEFAULT 0,
	comparison_basis TEXT NOT NULL DEFAULT '',
	comparison_reason TEXT NOT NULL DEFAULT '',
	effective_start_commit_oid TEXT NOT NULL DEFAULT '',
	effective_start_tree_oid TEXT NOT NULL DEFAULT '',
	effective_end_commit_oid TEXT NOT NULL DEFAULT '',
	effective_end_tree_oid TEXT NOT NULL DEFAULT '',
	comparison_ref TEXT NOT NULL DEFAULT '',
	export_state TEXT NOT NULL DEFAULT '',
	export_cursor BIGINT NOT NULL DEFAULT 0,
	export_attempts BIGINT NOT NULL DEFAULT 0,
	export_next_attempt_at TIMESTAMP,
	export_bytes BIGINT NOT NULL DEFAULT 0,
	export_reason TEXT NOT NULL DEFAULT '',
	export_claim_owner TEXT NOT NULL DEFAULT '',
	export_claim_token BIGINT NOT NULL DEFAULT 0,
	export_claim_expires_at TIMESTAMP,
	export_fingerprint TEXT NOT NULL DEFAULT '',
	overlap_intervals_json TEXT NOT NULL DEFAULT '[]',
	created_at TIMESTAMP NOT NULL,
	updated_at TIMESTAMP NOT NULL, preservation_deadline TIMESTAMP,
	UNIQUE (change_set_id, checkout_id)
);
CREATE TABLE unit_members (
			unit_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			added_by TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL,
			PRIMARY KEY (unit_id, user_id)
		);
CREATE TABLE usage_canonical_facts (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, build_id TEXT NOT NULL, fact_key TEXT NOT NULL,
		work_key TEXT NOT NULL, subject_id TEXT NOT NULL, task_id TEXT NOT NULL, session_id TEXT NOT NULL,
		coverage_kind TEXT NOT NULL, coverage_start TIMESTAMP, coverage_end TIMESTAMP,
		source_date TEXT NOT NULL, calendar TEXT NOT NULL, model TEXT NOT NULL, provider TEXT NOT NULL,
		token_source TEXT NOT NULL, cost_source TEXT NOT NULL, payload TEXT NOT NULL, collected_at TIMESTAMP, segment_key TEXT NOT NULL DEFAULT '', bundle_key TEXT NOT NULL DEFAULT '',
		PRIMARY KEY(scope_id, generation, build_id, fact_key));
CREATE TABLE usage_collection_bindings (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT, binding_id TEXT NOT NULL UNIQUE, scope_id TEXT NOT NULL, subject_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL, task_id TEXT NOT NULL, session_id TEXT NOT NULL, task_incarnation_id TEXT NOT NULL,
			session_incarnation_id TEXT NOT NULL, external_session_id TEXT NOT NULL, session_started_at TEXT,
			session_ended_at TEXT, coverage_start TEXT, coverage_end TEXT, actor_id TEXT NOT NULL,
			actor_status TEXT NOT NULL, actor_kind TEXT NOT NULL, fingerprint TEXT NOT NULL, source_scope_status TEXT NOT NULL DEFAULT 'unknown',
			UNIQUE(subject_id, fingerprint));
CREATE TABLE usage_collection_contexts (context_id TEXT PRIMARY KEY, scope_id TEXT NOT NULL, workspace_id TEXT NOT NULL, trusted INTEGER NOT NULL, mixed INTEGER NOT NULL, evidence TEXT NOT NULL DEFAULT 'creation');
CREATE TABLE usage_collection_current_targets (
			scope_id TEXT NOT NULL,subject_id TEXT NOT NULL,binding_id TEXT NOT NULL,
			task_id TEXT NOT NULL,session_id TEXT NOT NULL,external_session_id TEXT NOT NULL,PRIMARY KEY(scope_id,subject_id));
CREATE TABLE usage_collection_grants (source TEXT NOT NULL, binding_id TEXT NOT NULL, scope_id TEXT NOT NULL,
			PRIMARY KEY(source, binding_id));
CREATE TABLE usage_collection_guard_erasure (scope_id TEXT PRIMARY KEY,last_sequence BIGINT NOT NULL DEFAULT 0,complete INTEGER NOT NULL DEFAULT 0);
CREATE TABLE usage_collection_guard_workspaces (workspace_hash TEXT NOT NULL,source_hash TEXT NOT NULL,PRIMARY KEY(workspace_hash,source_hash));
CREATE TABLE usage_collection_preparation (scope_id TEXT PRIMARY KEY, last_key TEXT NOT NULL);
CREATE TABLE usage_collection_snapshots (snapshot_id TEXT PRIMARY KEY, source TEXT NOT NULL,
			workspace_id TEXT NOT NULL, scope_id TEXT NOT NULL, upper_bound BIGINT NOT NULL);
CREATE TABLE usage_collection_source_guards (
			source_hash TEXT PRIMARY KEY,scope_hash TEXT NOT NULL,mixed INTEGER NOT NULL DEFAULT 0,erased INTEGER NOT NULL DEFAULT 0);
CREATE TABLE usage_daily_summaries (scope_id TEXT NOT NULL, generation TEXT NOT NULL, summary_key TEXT NOT NULL,
	metric_kind TEXT NOT NULL, actor_id TEXT NOT NULL, actor_status TEXT NOT NULL,
	actor_kind TEXT NOT NULL, source TEXT NOT NULL, model TEXT NOT NULL, provider TEXT NOT NULL,
	agent_client TEXT NOT NULL, semantics TEXT NOT NULL, currency TEXT NOT NULL, calendar TEXT NOT NULL, usage_date TEXT NOT NULL, input_tokens BIGINT, output_tokens BIGINT, cache_read_tokens BIGINT,
	cache_write_tokens BIGINT, reasoning_tokens BIGINT, total_tokens BIGINT, source_total_tokens BIGINT,
	turns BIGINT, cost_subcents BIGINT, rate_tokens BIGINT,
	input_missing BIGINT NOT NULL, output_missing BIGINT NOT NULL, cache_read_missing BIGINT NOT NULL,
	cache_write_missing BIGINT NOT NULL, reasoning_missing BIGINT NOT NULL, total_missing BIGINT NOT NULL,
	source_total_missing BIGINT NOT NULL, turns_missing BIGINT NOT NULL, cost_missing BIGINT NOT NULL,
	rate_missing BIGINT NOT NULL, token_count BIGINT NOT NULL, cost_count BIGINT NOT NULL,
	partial_count BIGINT NOT NULL, estimated_count BIGINT NOT NULL, stale_count BIGINT NOT NULL,
	cost_basis TEXT NOT NULL, PRIMARY KEY(scope_id, generation, summary_key));
CREATE TABLE usage_dirty_partitions (
			scope_id TEXT NOT NULL,
			subject_id TEXT NOT NULL,
			partition_key TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY(scope_id, subject_id, partition_key)
		);
CREATE TABLE usage_execution_bindings (
			binding_id TEXT PRIMARY KEY,
			binding_kind TEXT NOT NULL,
			scope_id TEXT NOT NULL,
			subject_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			task_incarnation_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL,
			session_incarnation_id TEXT NOT NULL,
			turn_id TEXT NOT NULL DEFAULT '',
			execution_id TEXT NOT NULL DEFAULT '',
			parent_binding_id TEXT NOT NULL DEFAULT '',
			actor_id TEXT NOT NULL DEFAULT '',
			actor_status TEXT NOT NULL,
			actor_kind TEXT NOT NULL,
			actor_source TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL
		);
CREATE TABLE usage_history_migration_gaps (
			source_key TEXT NOT NULL,
			record_key TEXT NOT NULL,
			task_id TEXT NOT NULL DEFAULT '',
			workspace_id TEXT NOT NULL DEFAULT '',
			organization_id TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL,
			detected_at TIMESTAMP NOT NULL,
			PRIMARY KEY(source_key, record_key)
		);
CREATE TABLE usage_history_migration_state (
			source_key TEXT PRIMARY KEY,
			high_water TEXT NOT NULL,
			last_key TEXT NOT NULL DEFAULT '',
			complete INTEGER NOT NULL DEFAULT 0,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE usage_history_schema_version (
			version_key TEXT PRIMARY KEY,
			version BIGINT NOT NULL
		);
CREATE TABLE usage_legacy_adoptions (scope_id TEXT NOT NULL, workspace_id TEXT NOT NULL, task_id TEXT NOT NULL, task_created_at TIMESTAMP NOT NULL, session_id TEXT NOT NULL, native_upper_bound BIGINT NOT NULL, PRIMARY KEY(task_id,task_created_at,session_id));
CREATE TABLE usage_lifetime_summaries (scope_id TEXT NOT NULL, generation TEXT NOT NULL, summary_key TEXT NOT NULL,
	metric_kind TEXT NOT NULL, actor_id TEXT NOT NULL, actor_status TEXT NOT NULL,
	actor_kind TEXT NOT NULL, source TEXT NOT NULL, model TEXT NOT NULL, provider TEXT NOT NULL,
	agent_client TEXT NOT NULL, semantics TEXT NOT NULL, currency TEXT NOT NULL, calendar TEXT NOT NULL, usage_date TEXT NOT NULL, input_tokens BIGINT, output_tokens BIGINT, cache_read_tokens BIGINT,
	cache_write_tokens BIGINT, reasoning_tokens BIGINT, total_tokens BIGINT, source_total_tokens BIGINT,
	turns BIGINT, cost_subcents BIGINT, rate_tokens BIGINT,
	input_missing BIGINT NOT NULL, output_missing BIGINT NOT NULL, cache_read_missing BIGINT NOT NULL,
	cache_write_missing BIGINT NOT NULL, reasoning_missing BIGINT NOT NULL, total_missing BIGINT NOT NULL,
	source_total_missing BIGINT NOT NULL, turns_missing BIGINT NOT NULL, cost_missing BIGINT NOT NULL,
	rate_missing BIGINT NOT NULL, token_count BIGINT NOT NULL, cost_count BIGINT NOT NULL,
	partial_count BIGINT NOT NULL, estimated_count BIGINT NOT NULL, stale_count BIGINT NOT NULL,
	cost_basis TEXT NOT NULL, PRIMARY KEY(scope_id, generation, summary_key));
CREATE TABLE usage_live_links (
			source_table TEXT NOT NULL,
			observation_id TEXT NOT NULL,
			scope_id TEXT NOT NULL,
			subject_id TEXT NOT NULL,
			live_task_id TEXT,
			live_session_id TEXT,
			PRIMARY KEY(source_table, observation_id)
		);
CREATE TABLE usage_observation_items (source TEXT NOT NULL, item_id TEXT NOT NULL, scope_id TEXT NOT NULL,
			subject_id TEXT NOT NULL, binding_id TEXT NOT NULL, source_table TEXT NOT NULL DEFAULT '', observation_id TEXT NOT NULL,
			revision BIGINT NOT NULL DEFAULT 0, payload_digest TEXT NOT NULL DEFAULT '', retired INTEGER NOT NULL DEFAULT 0,
			set_id TEXT NOT NULL DEFAULT '', set_revision BIGINT NOT NULL DEFAULT 0, PRIMARY KEY(source, item_id));
CREATE TABLE usage_observation_sets (source TEXT NOT NULL, binding_id TEXT NOT NULL, scope_id TEXT NOT NULL,
			set_id TEXT NOT NULL, revision BIGINT NOT NULL, payload_digest TEXT NOT NULL, PRIMARY KEY(source, binding_id, set_id));
CREATE TABLE usage_preservation_cursors (
			fence_id TEXT NOT NULL,
			source_key TEXT NOT NULL,
			high_water TEXT NOT NULL,
			last_key TEXT NOT NULL DEFAULT '',
			complete INTEGER NOT NULL DEFAULT 0,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY(fence_id, source_key)
		);
CREATE TABLE usage_preservation_fences (
			fence_id TEXT PRIMARY KEY,
			fence_kind TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			organization_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL,
			task_created_at TIMESTAMP NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			session_incarnation_id TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE usage_projection_applied (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL, build_id TEXT NOT NULL,
		commit_sequence BIGINT NOT NULL, PRIMARY KEY(scope_id, generation, work_key));
CREATE TABLE usage_projection_builds (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL, build_id TEXT NOT NULL,
		state TEXT NOT NULL, PRIMARY KEY(scope_id, generation, build_id));
CREATE TABLE usage_projection_checkpoints (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, source_table TEXT NOT NULL,
		upper_bound TEXT NOT NULL, last_key TEXT NOT NULL DEFAULT '', complete INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(scope_id, generation, source_table));
CREATE TABLE usage_projection_contributions (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, build_id TEXT NOT NULL, fact_key TEXT NOT NULL,
		work_key TEXT NOT NULL, summary_key TEXT NOT NULL, coverage_kind TEXT NOT NULL,
		coverage_start TIMESTAMP, coverage_end TIMESTAMP, metric_kind TEXT NOT NULL, actor_id TEXT NOT NULL, actor_status TEXT NOT NULL,
	actor_kind TEXT NOT NULL, source TEXT NOT NULL, model TEXT NOT NULL, provider TEXT NOT NULL,
	agent_client TEXT NOT NULL, semantics TEXT NOT NULL, currency TEXT NOT NULL, calendar TEXT NOT NULL, usage_date TEXT NOT NULL,
		input_tokens BIGINT, output_tokens BIGINT, cache_read_tokens BIGINT,
	cache_write_tokens BIGINT, reasoning_tokens BIGINT, total_tokens BIGINT, source_total_tokens BIGINT,
	turns BIGINT, cost_subcents BIGINT, rate_tokens BIGINT, partial INTEGER NOT NULL, estimated INTEGER NOT NULL, stale INTEGER NOT NULL,
		cost_basis TEXT NOT NULL,
		PRIMARY KEY(scope_id, generation, build_id, fact_key, metric_kind, calendar, usage_date));
CREATE TABLE usage_projection_generations (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, state TEXT NOT NULL,
		start_sequence BIGINT NOT NULL, replay_sequence BIGINT NOT NULL,
		revision BIGINT NOT NULL DEFAULT 0, fact_count BIGINT NOT NULL DEFAULT 0,
		dated_count BIGINT NOT NULL DEFAULT 0, lifetime_count BIGINT NOT NULL DEFAULT 0,
		interval_count BIGINT NOT NULL DEFAULT 0, native_count BIGINT NOT NULL DEFAULT 0,
		earliest TIMESTAMP, latest TIMESTAMP, created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL, work_version BIGINT NOT NULL DEFAULT 0, collected_at TIMESTAMP,
		PRIMARY KEY(scope_id, generation));
CREATE TABLE usage_projection_history (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL,
		fact_count BIGINT NOT NULL, dated_count BIGINT NOT NULL, lifetime_count BIGINT NOT NULL,
		interval_count BIGINT NOT NULL, native_count BIGINT NOT NULL, earliest TIMESTAMP, latest TIMESTAMP,
		provider_options_ready INTEGER NOT NULL DEFAULT 0, provider_options_version INTEGER NOT NULL DEFAULT 0,
		provider_options_build_id TEXT NOT NULL DEFAULT '', provider_options_cursor TEXT NOT NULL DEFAULT '',
		provider_options_phase TEXT NOT NULL DEFAULT 'clear', collected_at TIMESTAMP,
		PRIMARY KEY(scope_id, generation, work_key));
CREATE TABLE usage_projection_items (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, source_table TEXT NOT NULL, source_id TEXT NOT NULL,
		commit_sequence BIGINT NOT NULL, tombstone INTEGER NOT NULL,
		PRIMARY KEY(scope_id, generation, source_table, source_id));
CREATE TABLE usage_projection_log (
		scope_id TEXT NOT NULL, commit_sequence BIGINT NOT NULL, payload TEXT NOT NULL, publication_group TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL, PRIMARY KEY(scope_id, commit_sequence));
CREATE TABLE usage_projection_partitions (
		scope_id TEXT NOT NULL, work_key TEXT NOT NULL, subject_id TEXT NOT NULL,
		commit_sequence BIGINT NOT NULL, PRIMARY KEY(scope_id, work_key));
CREATE TABLE usage_projection_provider_options (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL,
		model TEXT NOT NULL, source TEXT NOT NULL, provider TEXT NOT NULL,
		PRIMARY KEY(scope_id, generation, work_key, model, source, provider));
CREATE TABLE usage_projection_replay_groups (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, group_id TEXT NOT NULL, work_key TEXT NOT NULL,
		PRIMARY KEY(scope_id, generation, group_id));
CREATE TABLE usage_projection_resolutions (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL, payload TEXT NOT NULL,
		PRIMARY KEY(scope_id, generation, work_key));
CREATE TABLE usage_projection_scopes (
		scope_id TEXT PRIMARY KEY, commit_sequence BIGINT NOT NULL DEFAULT 0,
		active_generation TEXT NOT NULL DEFAULT '', revision BIGINT NOT NULL DEFAULT 0,
		native_accounting_source_version INTEGER NOT NULL DEFAULT 0,
		native_accounting_required_sequence BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL);
CREATE TABLE usage_projection_source_versions (
		scope_id TEXT NOT NULL, source_table TEXT NOT NULL, source_id TEXT NOT NULL,
		commit_sequence BIGINT NOT NULL, tombstone INTEGER NOT NULL,
		PRIMARY KEY(scope_id, source_table, source_id));
CREATE TABLE usage_projection_summary_queue (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, summary_key TEXT NOT NULL,
		PRIMARY KEY(scope_id, generation, summary_key));
CREATE TABLE usage_projection_work (
		scope_id TEXT NOT NULL, generation TEXT NOT NULL, work_key TEXT NOT NULL, subject_id TEXT NOT NULL,
		requested_sequence BIGINT NOT NULL, selection_sequence BIGINT NOT NULL DEFAULT -1,
		cursor TEXT NOT NULL DEFAULT '', build_id TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT 'pending', publish_group TEXT NOT NULL DEFAULT '',
		PRIMARY KEY(scope_id, generation, work_key));
CREATE TABLE usage_scope_fences (
			fence_kind TEXT NOT NULL,
			fence_id TEXT NOT NULL,
			state TEXT NOT NULL,
			generation BIGINT NOT NULL,
			updated_at TIMESTAMP NOT NULL,
			PRIMARY KEY(fence_kind, fence_id)
		);
CREATE TABLE usage_scopes (
			scope_id TEXT PRIMARY KEY,
			workspace_id TEXT NOT NULL,
			organization_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL, work_version BIGINT NOT NULL DEFAULT 1, work_pending INTEGER NOT NULL DEFAULT 1, segment_version INTEGER NOT NULL DEFAULT 0, projection_registered INTEGER NOT NULL DEFAULT 0,
			UNIQUE(workspace_id, organization_id)
		);
CREATE TABLE "usage_subjects" (
			subject_id TEXT PRIMARY KEY,
			scope_id TEXT NOT NULL,
			task_id TEXT NOT NULL,
			task_incarnation_id TEXT NOT NULL DEFAULT '',
			session_id TEXT NOT NULL DEFAULT '',
			session_incarnation_id TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL, work_repair_pending INTEGER NOT NULL DEFAULT 0, work_repair_after_table TEXT NOT NULL DEFAULT '', work_repair_after_id TEXT NOT NULL DEFAULT '', work_repair_new_work TEXT NOT NULL DEFAULT '',
			UNIQUE(scope_id, task_id, task_incarnation_id, session_id, session_incarnation_id)
		);
CREATE TABLE usage_work_identities (scope_id TEXT NOT NULL, subject_id TEXT NOT NULL, scheme TEXT NOT NULL, authority TEXT NOT NULL, external_id TEXT NOT NULL, event_id TEXT NOT NULL, PRIMARY KEY(scope_id, subject_id, scheme, authority, external_id));
CREATE TABLE user_agent_profile_recent_use (
		user_id TEXT NOT NULL,
		context TEXT NOT NULL,
		profile_ids TEXT NOT NULL DEFAULT '[]',
		revision BIGINT NOT NULL DEFAULT 0,
		updated_at TIMESTAMP NOT NULL,
		PRIMARY KEY (user_id, context),
		FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
	);
CREATE TABLE user_terminals (
			id              TEXT PRIMARY KEY,
			task_id         TEXT NOT NULL,
			environment_id  TEXT NOT NULL,
			seq             INTEGER NOT NULL,
			custom_name     TEXT,
			state           TEXT NOT NULL DEFAULT 'open',
			initial_command TEXT NOT NULL DEFAULT '',
			working_dir     TEXT NOT NULL DEFAULT '',
			initial_command_once BOOLEAN NOT NULL DEFAULT FALSE,
			initial_command_consumed BOOLEAN NOT NULL DEFAULT FALSE,
			created_at      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(task_id, seq)
		);
CREATE TABLE users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT 'admin',
		org_id TEXT NOT NULL DEFAULT '',
		is_operator INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'active',
		settings TEXT NOT NULL DEFAULT '{}',
		settings_revision BIGINT NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE utility_agent_calls (
			id TEXT PRIMARY KEY,
			utility_id TEXT NOT NULL,
			session_id TEXT NOT NULL DEFAULT '',
			resolved_prompt TEXT NOT NULL DEFAULT '',
			response TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			agent_profile_id TEXT NOT NULL DEFAULT '',
			execution_profile_id TEXT NOT NULL DEFAULT '',
			prompt_tokens INTEGER NOT NULL DEFAULT 0,
			response_tokens INTEGER NOT NULL DEFAULT 0,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'pending',
			error_message TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL,
			completed_at TIMESTAMP,
			FOREIGN KEY (utility_id) REFERENCES utility_agents(id) ON DELETE CASCADE
		);
CREATE TABLE utility_agents (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			prompt TEXT NOT NULL,
			agent_id TEXT NOT NULL DEFAULT 'claude-acp',
			model TEXT NOT NULL DEFAULT '',
			agent_profile_id TEXT NOT NULL DEFAULT '',
			profile_binding_state TEXT NOT NULL DEFAULT 'explicit',
			builtin INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);
CREATE TABLE webpush_subscriptions (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		endpoint TEXT NOT NULL UNIQUE,
		p256dh TEXT NOT NULL,
		auth TEXT NOT NULL,
		user_agent TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		last_used_at TIMESTAMP
	);
CREATE TABLE webpush_vapid_keys (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		private_key TEXT NOT NULL,
		public_key TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL
	);
CREATE TABLE workflow_step_decisions (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		step_id TEXT NOT NULL,
		participant_id TEXT NOT NULL,
		decision TEXT NOT NULL,
		note TEXT DEFAULT '',
		decided_at TIMESTAMP NOT NULL,
		superseded_at TIMESTAMP NULL,
		decider_type TEXT NOT NULL DEFAULT '',
		decider_id TEXT NOT NULL DEFAULT '',
		role TEXT NOT NULL DEFAULT '',
		comment TEXT NOT NULL DEFAULT ''
	);
CREATE TABLE workflow_step_entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		task_id TEXT NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
		step_id TEXT NOT NULL,
		entry_seq INTEGER NOT NULL,
		digest TEXT NOT NULL,
		marker_positions TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		UNIQUE(task_id, step_id, entry_seq)
	);
CREATE TABLE workflow_step_entry_markers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		entry_id INTEGER NOT NULL REFERENCES workflow_step_entries(id) ON DELETE CASCADE,
		position INTEGER NOT NULL,
		kind TEXT NOT NULL,
		state TEXT NOT NULL,
		operation_id TEXT,
		error TEXT,
		claimed_at TIMESTAMP,
		completed_at TIMESTAMP,
		CONSTRAINT uniq_workflow_step_entry_markers_entry_position UNIQUE(entry_id, position)
	);
CREATE TABLE workflow_step_participants (
			id TEXT PRIMARY KEY,
			step_id TEXT NOT NULL DEFAULT '',
			task_id TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT '',
			agent_profile_id TEXT NOT NULL DEFAULT '',
			decision_required INTEGER NOT NULL DEFAULT 0,
			position INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT '1970-01-01 00:00:00',
			provenance TEXT NOT NULL DEFAULT 'manual'
		);
CREATE TABLE workflow_steps (
			id TEXT PRIMARY KEY,
			workflow_id TEXT NOT NULL DEFAULT '',
			name TEXT NOT NULL DEFAULT '',
			position INTEGER NOT NULL DEFAULT 0,
			color TEXT,
			prompt TEXT,
			events TEXT,
			allow_manual_move INTEGER DEFAULT 1,
			is_start_step INTEGER DEFAULT 0,
			show_in_command_panel INTEGER DEFAULT 1,
			auto_archive_after_hours INTEGER DEFAULT 0,
			agent_profile_id TEXT NOT NULL DEFAULT '',
		profile_session_start_policy TEXT NOT NULL DEFAULT 'reuse',
		profile_session_end_policy TEXT NOT NULL DEFAULT 'park',
		disable_unclassified_fallback INTEGER NOT NULL DEFAULT 0,
		stage_type TEXT NOT NULL DEFAULT 'custom',
		session_target TEXT,
		auto_advance_requires_signal INTEGER NOT NULL DEFAULT 0,
			cancel_triggers_turn_complete INTEGER NOT NULL DEFAULT 0,
			wip_limit INTEGER NOT NULL DEFAULT 0,
			pull_from_step_id TEXT NOT NULL DEFAULT '',
			complete_task_on_enter INTEGER NOT NULL DEFAULT 0,
			order_revision INTEGER NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		);
CREATE TABLE workflow_sync_configs (
		workspace_id TEXT PRIMARY KEY,
		repo_owner TEXT NOT NULL,
		repo_name TEXT NOT NULL,
		branch TEXT NOT NULL DEFAULT 'main',
		path TEXT NOT NULL DEFAULT '',
		interval_seconds INTEGER NOT NULL DEFAULT 300,
		poll_enabled INTEGER NOT NULL DEFAULT 1,
		last_synced_at DATETIME,
		last_ok INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		last_warnings TEXT NOT NULL DEFAULT '[]',
		last_blocked_workflows TEXT NOT NULL DEFAULT '[]',
		last_hash TEXT NOT NULL DEFAULT '',
		consecutive_failures INTEGER NOT NULL DEFAULT 0,
		last_error_class TEXT NOT NULL DEFAULT '',
		poll_suspended INTEGER NOT NULL DEFAULT FALSE,
		poll_suspension_reason TEXT NOT NULL DEFAULT '',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		provider TEXT NOT NULL DEFAULT 'github',
		project_path TEXT NOT NULL DEFAULT ''
	, github_host TEXT NOT NULL DEFAULT 'github.com', failure_class TEXT NOT NULL DEFAULT '', next_retry_at DATETIME, config_fingerprint TEXT NOT NULL DEFAULT '', credential_fingerprint TEXT NOT NULL DEFAULT '');
CREATE TABLE workflow_templates (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT,
		is_system INTEGER DEFAULT 0,
		steps TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE workflows (
		id TEXT PRIMARY KEY,
		workspace_id TEXT NOT NULL DEFAULT '',
		workflow_template_id TEXT DEFAULT '',
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		prompt TEXT NOT NULL DEFAULT '',
		hidden INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	, sort_order INTEGER NOT NULL DEFAULT 0, agent_profile_id TEXT DEFAULT '', is_system INTEGER DEFAULT 0, style TEXT NOT NULL DEFAULT 'kanban', source TEXT NOT NULL DEFAULT 'manual', source_path TEXT NOT NULL DEFAULT '', auto_approve_fork_ci BOOLEAN NOT NULL DEFAULT FALSE, created_by_user_id TEXT NOT NULL DEFAULT '');
CREATE TABLE workspace_agent_profile_mcp_selections (
		workspace_id TEXT NOT NULL,
		profile_id TEXT NOT NULL,
		mcp_server_id TEXT NOT NULL,
		PRIMARY KEY (workspace_id, profile_id, mcp_server_id),
		FOREIGN KEY (profile_id) REFERENCES agent_profiles(id) ON DELETE CASCADE,
		FOREIGN KEY (mcp_server_id) REFERENCES mcp_server_definitions(id) ON DELETE CASCADE
	);
CREATE TABLE workspace_builtin_mcp_policies (
		workspace_id TEXT PRIMARY KEY,
		schema_version INTEGER NOT NULL,
		revision BIGINT NOT NULL CHECK (revision > 0),
		packages_json TEXT NOT NULL,
		updated_by TEXT NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);
CREATE TABLE workspace_collaboration_grants (
		    caller_task_id TEXT NOT NULL,
		    source_workspace_id TEXT NOT NULL,
		    target_workspace_id TEXT NOT NULL,
		    can_read INTEGER NOT NULL DEFAULT 0,
		    can_report INTEGER NOT NULL DEFAULT 0,
		    can_prompt INTEGER NOT NULL DEFAULT 0,
		    can_control INTEGER NOT NULL DEFAULT 0,
		    updated_by TEXT NOT NULL,
		    updated_at TIMESTAMP NOT NULL,
		    PRIMARY KEY (caller_task_id, source_workspace_id, target_workspace_id),
		    FOREIGN KEY (caller_task_id) REFERENCES tasks(id) ON DELETE CASCADE,
		    FOREIGN KEY (source_workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE,
		    FOREIGN KEY (target_workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
		);
CREATE TABLE workspace_inventory_recovery_receipts (
		id TEXT PRIMARY KEY,
		task_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL,
		session_id TEXT NOT NULL,
		task_environment_id TEXT NOT NULL,
		task_repository_id TEXT NOT NULL,
		environment_repo_id TEXT NOT NULL,
		repository_id TEXT NOT NULL,
		idempotency_key TEXT NOT NULL,
		request_hash TEXT NOT NULL,
		result_code TEXT NOT NULL,
		receipt_json TEXT NOT NULL,
		post_repair_matched BOOLEAN NOT NULL DEFAULT FALSE,
		post_repair_verified_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		UNIQUE(task_id, idempotency_key),
		FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE
	);
CREATE TABLE workspace_members (
		workspace_id TEXT NOT NULL,
		user_id TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT 'collaborator',
		added_by TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		PRIMARY KEY (workspace_id, user_id),
		FOREIGN KEY (workspace_id) REFERENCES workspaces(id) ON DELETE CASCADE
		-- No foreign key to users: that table belongs to internal/user/store,
		-- which initializes independently of this repository, so a reference
		-- here fails schema init whenever the task repository is created
		-- first. Account removal clears membership through
		-- DeleteWorkspaceMembersByUser instead, matching how this codebase
		-- handles every other cross-store side table.
	);
CREATE TABLE workspace_profile_secret_bindings (
 workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 slot_id TEXT NOT NULL,
 profile_kind TEXT NOT NULL CHECK (profile_kind IN ('agent', 'executor')),
 profile_id TEXT NOT NULL,
 secret_id TEXT NOT NULL DEFAULT '',
 revision BIGINT NOT NULL CHECK (revision > 0),
 created_at TIMESTAMP NOT NULL,
 updated_at TIMESTAMP NOT NULL,
 PRIMARY KEY (workspace_id, slot_id)
 );
CREATE TABLE workspaces (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		description TEXT DEFAULT '',
		owner_id TEXT DEFAULT '',
		ownership_revision BIGINT NOT NULL DEFAULT 1,
		org_id TEXT NOT NULL DEFAULT '',
		default_executor_id TEXT DEFAULT '',
		default_environment_id TEXT DEFAULT '',
		default_agent_profile_id TEXT DEFAULT '',
		default_config_agent_profile_id TEXT DEFAULT '',
		acp_idle_suspension_enabled BOOLEAN NOT NULL DEFAULT FALSE,
		acp_idle_timeout_minutes INTEGER NOT NULL DEFAULT 120 CHECK (acp_idle_timeout_minutes > 0),
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	, unit_id TEXT NOT NULL DEFAULT '', task_prefix TEXT DEFAULT 'KAN', task_sequence INTEGER DEFAULT 0, office_workflow_id TEXT DEFAULT '');
CREATE INDEX automation_webhook_receipts_due ON automation_webhook_receipts(state,next_attempt_at,created_at,id);
CREATE INDEX automation_webhook_receipts_pending ON automation_webhook_receipts(state,created_at);
CREATE UNIQUE INDEX coordinator_proposals_open_target ON coordinator_proposals(coordinator_id, kind, target_task_id)
		WHERE kind <> 'create_task' AND status IN ('pending','approving','failed');
CREATE INDEX idx_activity_run_id ON office_activity_log(run_id) WHERE run_id != '';
CREATE INDEX idx_activity_session_id ON office_activity_log(session_id) WHERE session_id != '';
CREATE INDEX idx_activity_workspace_created ON office_activity_log(workspace_id, created_at DESC);
CREATE INDEX idx_agent_delivery_cleanup_jobs_fair
			ON agent_delivery_cleanup_jobs(updated_at, session_id, incarnation_id);
CREATE INDEX idx_agent_delivery_cleanup_jobs_phase
			ON agent_delivery_cleanup_jobs(phase, session_id, incarnation_id);
CREATE INDEX idx_agent_delivery_cursors_retirement ON agent_delivery_cursors(session_id, incarnation_id, stream_id);
CREATE INDEX idx_agent_delivery_cursors_session_stream ON agent_delivery_cursors(session_id, stream_id);
CREATE INDEX idx_agent_delivery_effects_owned_retirement
	ON agent_delivery_effects(session_id, effect_key) WHERE session_id <> '';
CREATE INDEX idx_agent_delivery_effects_retirement
	ON agent_delivery_effects(session_id, incarnation_id) WHERE session_id <> '';
CREATE INDEX idx_agent_delivery_effects_stream_state
			ON agent_delivery_effects(stream_id, sequence, state);
CREATE INDEX idx_agent_delivery_effects_unbound_workflow ON agent_delivery_effects(effect_key)
            WHERE effect_type = 'workflow.on_turn_complete' AND (session_id = '' OR incarnation_id = '');
CREATE INDEX idx_agent_delivery_inbox_retention_eligible
	ON agent_delivery_inbox(projected_at, stream_id, sequence)
	WHERE payload_pruned_at IS NULL AND projected_at IS NOT NULL;
CREATE INDEX idx_agent_delivery_inbox_retention_receipts
			ON agent_delivery_inbox(stream_id, sequence) WHERE payload_pruned_at IS NOT NULL;
CREATE INDEX idx_agent_delivery_inbox_retirement
			ON agent_delivery_inbox(session_id, incarnation_id, stream_id, sequence);
CREATE INDEX idx_agent_delivery_inbox_submission_terminal
			ON agent_delivery_inbox(submission_id, stream_id) WHERE terminal <> 0;
CREATE INDEX idx_agent_delivery_inbox_terminal_sequence
			ON agent_delivery_inbox(stream_id, sequence) WHERE terminal <> 0;
CREATE INDEX idx_agent_delivery_inbox_unprojected
	ON agent_delivery_inbox(stream_id, projected_at, sequence) WHERE projected_at IS NULL;
CREATE INDEX idx_agent_delivery_submissions_retention_eligible
			ON agent_delivery_submissions(fully_settled_at, id)
			WHERE payload_pruned_at IS NULL;
CREATE INDEX idx_agent_delivery_submissions_retirement
			ON agent_delivery_submissions(session_id, incarnation_id, id);
CREATE INDEX idx_agent_delivery_submissions_session
			ON agent_delivery_submissions(session_id, created_at DESC);
CREATE INDEX idx_agent_delivery_terminal_lookup
			ON agent_delivery_effects(effect_type, submission_id, stream_id, sequence);
CREATE INDEX idx_agent_profiles_agent_id ON agent_profiles(agent_id);
CREATE INDEX idx_agent_profiles_reports_to ON agent_profiles(reports_to) WHERE reports_to != '';
CREATE INDEX idx_agent_profiles_role ON agent_profiles(workspace_id, role) WHERE role != '';
CREATE INDEX idx_agent_profiles_workspace ON agent_profiles(workspace_id);
CREATE INDEX idx_agent_wakeup_requests_causation_id
			ON agent_wakeup_requests(causation_id) WHERE causation_id != '';
CREATE UNIQUE INDEX idx_agents_name ON agents(name);
CREATE INDEX idx_auth_api_tokens_user ON auth_api_tokens(user_id);
CREATE INDEX idx_auth_sessions_user ON auth_sessions(user_id);
CREATE INDEX idx_automation_credential_choices_task
		ON automation_credential_choices(automation_id, kind, state);
CREATE INDEX idx_automation_repositories_automation ON automation_repositories(automation_id);
CREATE INDEX idx_automation_retry_groups_automation
		ON automation_retry_groups(automation_id, state);
CREATE INDEX idx_automation_retry_launches_owner ON automation_retry_launches(automation_id, state);
CREATE INDEX idx_automation_retry_operations_state ON automation_run_operations(state, lease_expires_at);
CREATE INDEX idx_automation_retry_outbox_pending ON automation_retry_outbox(state, enqueued_at);
CREATE INDEX idx_automation_retry_outbox_state ON automation_retry_outbox(state, lease_expires_at);
CREATE UNIQUE INDEX idx_automation_run_intents_run ON automation_run_task_intents(run_id);
CREATE INDEX idx_automation_runs_automation ON automation_runs(automation_id);
CREATE INDEX idx_automation_runs_automation_created ON automation_runs(automation_id, created_at DESC, id DESC);
CREATE INDEX idx_automation_runs_created_at ON automation_runs(created_at DESC);
CREATE INDEX idx_automation_runs_dedup ON automation_runs(automation_id, dedup_key);
CREATE UNIQUE INDEX idx_automation_runs_dedup_unique
	ON automation_runs(automation_id, dedup_key) WHERE dedup_key != '';
CREATE INDEX idx_automation_runs_retry_due ON automation_runs(retry_state, retry_scheduled_at, retry_group_generation);
CREATE UNIQUE INDEX idx_automation_runs_retry_group_attempt ON automation_runs(retry_group_id, attempt_number) WHERE retry_group_id <> '';
CREATE INDEX idx_automation_runs_task_creator ON automation_runs(task_id, protected_creator_user_id, created_at DESC);
CREATE INDEX idx_automation_task_cleanup_jobs_due
		ON automation_task_cleanup_jobs(updated_at, created_at);
CREATE INDEX idx_automation_triggers_automation ON automation_triggers(automation_id);
CREATE INDEX idx_background_action_receipts_session ON task_session_background_action_receipts(session_id);
CREATE UNIQUE INDEX idx_background_action_receipts_session_op ON task_session_background_action_receipts(session_id, operation_id);
CREATE INDEX idx_background_runs_session ON task_session_background_runs(session_id);
CREATE INDEX idx_background_runs_workload ON task_session_background_runs(session_id, workload_id);
CREATE INDEX idx_background_work_session ON task_session_background_work(session_id);
CREATE INDEX idx_background_work_task ON task_session_background_work(task_id);
CREATE INDEX idx_canvas_creation_authority_owner
  ON canvas_creation_authority(owner_user_id, consumed_at);
CREATE INDEX idx_canvas_install_receipts_workspace
  ON canvas_install_receipts(workspace_id, created_at, preparation_id);
CREATE INDEX idx_canvas_lifecycle_task
  ON canvas_lifecycle_metadata(task_id, updated_at, id);
CREATE INDEX idx_canvas_lifecycle_workspace
  ON canvas_lifecycle_metadata(workspace_id, updated_at, id);
CREATE INDEX idx_causation_refusal_agent_time ON office_causation_refusal(agent_profile_id, refused_at);
CREATE INDEX idx_causation_refusal_ws_time ON office_causation_refusal(workspace_id, refused_at);
CREATE INDEX idx_chat_handoffs_pending ON office_agent_chat_handoffs(queued) WHERE queued=FALSE;
CREATE INDEX idx_commits_session_time
			ON task_session_commits(session_id, committed_at);
CREATE INDEX idx_continuation_snapshots_session
			ON session_continuation_snapshots(session_id, created_at DESC);
CREATE INDEX idx_coordinator_activity_class ON coordinator_activity(coordinator_id, action_class, created_at);
CREATE INDEX idx_coordinator_activity_created ON coordinator_activity(created_at);
CREATE INDEX idx_coordinator_activity_list ON coordinator_activity(coordinator_id, created_at DESC, id DESC);
CREATE INDEX idx_coordinator_activity_target_task ON coordinator_activity(target_task_id);
CREATE INDEX idx_coordinator_activity_turn ON coordinator_activity(turn_id);
CREATE INDEX idx_coordinator_activity_workspace ON coordinator_activity(workspace_id);
CREATE INDEX idx_coordinator_class_changes_class ON coordinator_class_changes(coordinator_id, class, changed_at DESC);
CREATE INDEX idx_coordinator_class_reviews_class ON coordinator_class_reviews(coordinator_id, class, reviewed_at);
CREATE UNIQUE INDEX idx_coordinator_dream_items_pos ON coordinator_dream_items(dream_id, position);
CREATE INDEX idx_coordinator_dreams_list ON coordinator_dreams(coordinator_id, started_at, id);
CREATE UNIQUE INDEX idx_coordinator_dreams_running ON coordinator_dreams(coordinator_id) WHERE status = 'running';
CREATE UNIQUE INDEX idx_coordinator_dreams_skipped ON coordinator_dreams(coordinator_id, input_hash) WHERE status = 'skipped';
CREATE INDEX idx_coordinator_feedback_created ON coordinator_feedback(coordinator_id, created_at);
CREATE UNIQUE INDEX idx_coordinator_feedback_unique ON coordinator_feedback(proposal_id, kind, transition_key);
CREATE UNIQUE INDEX idx_coordinator_goals_active ON coordinator_goals(coordinator_id) WHERE status = 'active';
CREATE INDEX idx_coordinator_goals_history ON coordinator_goals(coordinator_id, created_at, id);
CREATE INDEX idx_coordinator_goals_workspace ON coordinator_goals(workspace_id);
CREATE INDEX idx_coordinator_moveback_seen_at ON coordinator_moveback_seen(seen_at);
CREATE INDEX idx_coordinator_outcomes_decided ON coordinator_outcomes(coordinator_id, decided_at, proposal_id);
CREATE INDEX idx_coordinator_outcomes_final ON coordinator_outcomes(final, graded_at);
CREATE INDEX idx_coordinator_outcomes_task ON coordinator_outcomes(task_id);
CREATE INDEX idx_coordinator_pending_changes_status ON coordinator_pending_changes(coordinator_id, status, created_at);
CREATE INDEX idx_coordinator_proposals_coordinator ON coordinator_proposals(coordinator_id, status, created_at, id);
CREATE INDEX idx_coordinator_proposals_task ON coordinator_proposals(task_id);
CREATE INDEX idx_coordinator_proposals_turn ON coordinator_proposals(turn_id);
CREATE INDEX idx_coordinator_replay_results_coord ON coordinator_replay_results(coordinator_id, created_at, id);
CREATE UNIQUE INDEX idx_coordinator_replay_results_item ON coordinator_replay_results(dream_id, item_id) WHERE dream_id IS NOT NULL AND item_id IS NOT NULL;
CREATE INDEX idx_coordinator_replay_results_status ON coordinator_replay_results(status, created_at);
CREATE INDEX idx_coordinator_stalls_workspace ON coordinator_stalls(workspace_id);
CREATE INDEX idx_coordinator_standing_orders_active ON coordinator_standing_orders(coordinator_id, retired_at, created_at, id);
CREATE INDEX idx_coordinator_standing_orders_workspace ON coordinator_standing_orders(workspace_id);
CREATE INDEX idx_coordinator_turn_calls_turn ON coordinator_turn_calls(turn_id, id);
CREATE INDEX idx_coordinator_turns_list ON coordinator_turns(coordinator_id, started_at, id);
CREATE UNIQUE INDEX idx_coordinator_turns_session_turn ON coordinator_turns(session_id, session_turn_id);
CREATE UNIQUE INDEX idx_coordinator_unattended_turns_ledger ON coordinator_unattended_turns(ledger_turn_id) WHERE ledger_turn_id IS NOT NULL;
CREATE UNIQUE INDEX idx_coordinator_unattended_turns_open ON coordinator_unattended_turns(coordinator_id) WHERE outcome IS NULL;
CREATE INDEX idx_coordinator_unattended_turns_started ON coordinator_unattended_turns(coordinator_id, started_at, id);
CREATE UNIQUE INDEX idx_coordinator_wakes_episode ON coordinator_wakes(coordinator_id, task_id, kind, episode_key);
CREATE INDEX idx_coordinator_wakes_status ON coordinator_wakes(coordinator_id, status, created_at, id);
CREATE INDEX idx_coordinator_watch_projects_entry ON coordinator_watch_projects(entry_kind, entry_id);
CREATE INDEX idx_coordinator_watches_workflow ON coordinator_watches(workflow_id);
CREATE INDEX idx_coordinator_watches_workspace ON coordinator_watches(workspace_id);
CREATE INDEX idx_coordinators_workspace_created ON coordinators(workspace_id, created_at, id);
CREATE INDEX idx_desktop_discovery_roots_state
		ON desktop_discovery_roots(state);
CREATE INDEX idx_dynamic_agent_routes_execution_profile
		ON dynamic_agent_routes(execution_profile_id);
CREATE INDEX idx_dynamic_route_attempts_history_ordinal ON dynamic_route_attempts ((COALESCE(history_profile_id, logical_profile_id)), selection_ordinal);
CREATE UNIQUE INDEX idx_dynamic_route_attempts_owner_generation ON dynamic_route_attempts ((COALESCE(route_id, session_id)), route_generation);
CREATE INDEX idx_dynamic_route_attempts_session ON dynamic_route_attempts(session_id, route_generation);
CREATE UNIQUE INDEX idx_dynamic_route_states_owner ON dynamic_route_states ((COALESCE(route_id, session_id)));
CREATE UNIQUE INDEX idx_dynamic_route_states_session ON dynamic_route_states(session_id);
CREATE INDEX idx_exact_task_command_operations_task
			ON exact_task_command_operations(workspace_id, task_id, created_at);
CREATE INDEX idx_git_snapshots_environment ON task_session_git_snapshots(task_environment_id, created_at DESC);
CREATE INDEX idx_git_snapshots_environment_type ON task_session_git_snapshots(task_environment_id, snapshot_type, created_at DESC);
CREATE INDEX idx_git_snapshots_session ON task_session_git_snapshots(session_id, created_at DESC);
CREATE INDEX idx_git_snapshots_session_digest ON task_session_git_snapshots(session_id, content_digest);
CREATE INDEX idx_git_snapshots_type ON task_session_git_snapshots(session_id, snapshot_type);
CREATE UNIQUE INDEX idx_github_pr_watches_discovered
			ON github_pr_watches (task_id, repository_id, pr_number) WHERE pr_number != 0;
CREATE UNIQUE INDEX idx_github_pr_watches_searching
			ON github_pr_watches (task_id, repository_id, branch) WHERE pr_number = 0;
CREATE INDEX idx_github_pr_watches_workspace ON github_pr_watches (workspace_id);
CREATE INDEX idx_github_task_ci_pr_state_task ON github_task_ci_pr_state (task_id);
CREATE INDEX idx_github_task_prs_pr_number ON github_task_prs (pr_number);
CREATE INDEX idx_github_task_prs_workspace ON github_task_prs (workspace_id);
CREATE INDEX idx_gitlab_issue_watches_workspace_id ON gitlab_issue_watches(workspace_id);
CREATE INDEX idx_gitlab_mr_watches_task_id ON gitlab_mr_watches(task_id);
CREATE INDEX idx_gitlab_review_watches_workspace_id ON gitlab_review_watches(workspace_id);
CREATE INDEX idx_gitlab_task_mrs_task_id ON gitlab_task_mrs(task_id);
CREATE INDEX idx_handoff_completion_outbox_pending
		ON office_handoff_completion_outbox(comment_event_pending, wake_pending, last_attempt_at, created_at);
CREATE INDEX idx_harness_generations_current
			ON harness_session_generations(session_id, incarnation_id, generation DESC);
CREATE INDEX idx_harness_native_rebinds_session
			ON harness_native_session_rebinds(session_id, incarnation_id, generation);
CREATE INDEX idx_jira_issue_watches_workspace
		ON jira_issue_watches(workspace_id);
CREATE INDEX idx_launch_ledger_routine_time ON office_launch_ledger(routine_id, claimed_at);
CREATE INDEX idx_launch_ledger_ws_time ON office_launch_ledger(workspace_id, claimed_at);
CREATE INDEX idx_linear_issue_watches_workspace
		ON linear_issue_watches(workspace_id);
CREATE INDEX idx_llm_proxy_handles_workspace
		ON llm_proxy_secret_handles (workspace_id, created_at DESC);
CREATE INDEX idx_mcp_registry_entries_name
		ON mcp_registry_entries(name);
CREATE INDEX idx_mcp_server_definitions_workspace
		ON mcp_server_definitions(workspace_id);
CREATE INDEX idx_messages_author_type
			ON task_session_messages(task_session_id, author_type, type);
CREATE INDEX idx_messages_clarification_bundle
		ON task_session_messages((json_extract(metadata, '$.pending_id')), task_session_id)
		WHERE type = 'clarification_request';
CREATE INDEX idx_messages_created_at ON task_session_messages(created_at);
CREATE INDEX idx_messages_metadata_pending_id ON task_session_messages(task_session_id, (json_extract(metadata, '$.pending_id')));
CREATE INDEX idx_messages_metadata_pending_id_lookup ON task_session_messages((json_extract(metadata, '$.pending_id')));
CREATE INDEX idx_messages_metadata_pending_id_lookup_ordered ON task_session_messages((json_extract(metadata, '$.pending_id')), created_at, id) WHERE json_extract(metadata, '$.pending_id') IS NOT NULL;
CREATE INDEX idx_messages_metadata_tool_call_id ON task_session_messages(task_session_id, (json_extract(metadata, '$.tool_call_id')));
CREATE INDEX idx_messages_payload_digest ON task_session_messages(payload_digest);
CREATE INDEX idx_messages_pending_prompt_seq
		ON task_session_messages(task_session_id) WHERE author_type = 'user' AND prompt_seq = 0;
CREATE INDEX idx_messages_prompt_order ON task_session_messages(task_session_id, (substr(datetime(created_at), 1, 19) || '.' || substr((CASE WHEN substr(created_at, 20, 1) = '.' THEN CASE WHEN instr(substr(created_at, 21), '+') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), '+') - 1) WHEN instr(substr(created_at, 21), '-') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), '-') - 1) WHEN instr(substr(created_at, 21), 'Z') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), 'Z') - 1) ELSE substr(created_at, 21) END ELSE '' END) || '000000000', 1, 6)), id);
CREATE INDEX idx_messages_prompt_user_order ON task_session_messages(task_session_id, author_type, (substr(datetime(created_at), 1, 19) || '.' || substr((CASE WHEN substr(created_at, 20, 1) = '.' THEN CASE WHEN instr(substr(created_at, 21), '+') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), '+') - 1) WHEN instr(substr(created_at, 21), '-') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), '-') - 1) WHEN instr(substr(created_at, 21), 'Z') > 0 THEN substr(created_at, 21, instr(substr(created_at, 21), 'Z') - 1) ELSE substr(created_at, 21) END ELSE '' END) || '000000000', 1, 6)), id);
CREATE INDEX idx_messages_session_created ON task_session_messages(task_session_id, created_at);
CREATE INDEX idx_messages_session_id ON task_session_messages(task_session_id);
CREATE INDEX idx_messages_session_updated ON task_session_messages(task_session_id, updated_at);
CREATE INDEX idx_messages_task_author_created
		ON task_session_messages(task_id, author_type, type, created_at DESC);
CREATE INDEX idx_messages_turn
			ON task_session_messages(turn_id);
CREATE INDEX idx_messages_turn_id ON task_session_messages(turn_id);
CREATE INDEX idx_notification_deliveries_session_id ON notification_deliveries(task_session_id);
CREATE INDEX idx_notification_providers_user_id ON notification_providers(user_id);
CREATE INDEX idx_notification_subscriptions_provider_id ON notification_subscriptions(provider_id);
CREATE INDEX idx_notification_subscriptions_user_id ON notification_subscriptions(user_id);
CREATE INDEX idx_office_agent_pause_recoveries_agent ON office_agent_pause_recoveries(agent_id);
CREATE INDEX idx_office_agent_pause_recoveries_failed_run ON office_agent_pause_recoveries(failed_run_id);
CREATE INDEX idx_office_config_sync_manifest_entity
		ON office_config_sync_manifest (workspace_id, entity_id);
CREATE INDEX idx_office_cost_agent ON office_cost_events(agent_profile_id);
CREATE INDEX idx_office_cost_occurred ON office_cost_events(occurred_at DESC);
CREATE INDEX idx_office_cost_task ON office_cost_events(task_id);
CREATE INDEX idx_office_deferred_assignment_workspace
		ON office_deferred_assignments(workspace_id);
CREATE INDEX idx_office_inbox_dismissals_kind ON office_inbox_dismissals(item_kind, item_id);
CREATE INDEX idx_office_labels_workspace ON office_labels(workspace_id);
CREATE UNIQUE INDEX idx_office_routine_run_pause_once
			ON office_routine_runs(routine_id, pause_id) WHERE pause_id != '';
CREATE INDEX idx_office_routine_runs_active_fingerprint
		ON office_routine_runs(routine_id, dispatch_fingerprint, created_at DESC)
		WHERE status = 'task_created';
CREATE INDEX idx_office_routine_runs_causation_id
			ON office_routine_runs(causation_id) WHERE causation_id != '';
CREATE INDEX idx_office_routine_runs_linked_task
		ON office_routine_runs(linked_task_id, created_at DESC)
		WHERE linked_task_id != '';
CREATE INDEX idx_office_routine_runs_retention
			ON office_routine_runs(routine_id, status, (COALESCE(completed_at, created_at)) DESC, id DESC);
CREATE INDEX idx_office_run_sessions_capacity ON office_run_sessions(state, agent_profile_id, id);
CREATE INDEX idx_office_run_sessions_live ON office_run_sessions(workspace_id, state);
CREATE INDEX idx_office_run_sessions_run ON office_run_sessions(run_id, attempt);
CREATE INDEX idx_office_task_labels_label ON office_task_labels(label_id);
CREATE UNIQUE INDEX idx_office_workspace_pause_active
		ON office_workspace_pauses(workspace_id) WHERE released_at IS NULL;
CREATE INDEX idx_office_workspace_pause_history
		ON office_workspace_pauses(workspace_id, created_at DESC);
CREATE INDEX idx_org_secret_workspaces_workspace ON org_secret_workspaces (workspace_id);
CREATE INDEX idx_org_units_org_parent ON org_units(org_id, parent_id);
CREATE INDEX idx_org_units_path ON org_units(path);
CREATE INDEX idx_orgs_status ON orgs(status);
CREATE INDEX idx_plugin_artifact_cleanup_jobs_due ON plugin_artifact_cleanup_jobs(status, next_attempt_at);
CREATE INDEX idx_plugin_delegated_human_responses_target
			ON plugin_delegated_human_responses(target_id, consumed_at);
CREATE INDEX idx_plugin_host_command_intents_target
			ON plugin_host_command_intents(installation_id, workspace_id, target_id, created_at);
CREATE INDEX idx_plugin_instances_task ON plugin_instances(task_id, status);
CREATE INDEX idx_plugin_instances_workspace ON plugin_instances(workspace_id, status);
CREATE INDEX idx_plugin_releases_instance ON plugin_releases(instance_id, created_at);
CREATE INDEX idx_plugin_storage_reservations_scope ON plugin_storage_reservations(workspace_id, status);
CREATE INDEX idx_quick_terminal_tabs_session
			ON quick_terminal_tabs(session_id);
CREATE INDEX idx_quick_terminal_tabs_workspace
			ON quick_terminal_tabs(user_id, workspace_id, sequence);
CREATE INDEX idx_repos_workspace
			ON repositories(workspace_id)
			WHERE deleted_at IS NULL;
CREATE INDEX idx_repositories_workspace_id ON repositories(workspace_id);
CREATE INDEX idx_repository_branch_policies_repository_id
		ON repository_branch_policies(repository_id);
CREATE INDEX idx_repository_mcp_selections_definition
		ON repository_mcp_selections(mcp_server_id);
CREATE INDEX idx_repository_scripts_repo_id ON repository_scripts(repository_id);
CREATE INDEX idx_repository_secret_bindings_repository
		ON repository_secret_bindings(repository_id);
CREATE INDEX idx_repository_set_items_repository_id
		ON repository_set_items(repository_id);
CREATE INDEX idx_repository_set_items_set_position
		ON repository_set_items(repository_set_id, position);
CREATE INDEX idx_repository_sets_workspace_id
		ON repository_sets(workspace_id);
CREATE INDEX idx_restore_attempts_session
			ON session_restore_attempts(session_id, incarnation_id, created_at DESC);
CREATE INDEX idx_run_chain_causation_id ON runs(chain_causation_id);
CREATE INDEX idx_run_claim_order ON runs(status, priority_class, requested_at, id);
CREATE INDEX idx_run_events_run_created ON run_events(run_id, created_at);
CREATE INDEX idx_run_failure_scope_status ON runs(agent_profile_id, continuation_scope, status);
CREATE UNIQUE INDEX idx_run_idempotency ON runs(idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX idx_run_payload_comment_id ON runs((json_extract(payload, '$.comment_id')));
CREATE INDEX idx_run_self_trigger_total_window ON runs(agent_profile_id, actor_id, requested_at);
CREATE INDEX idx_run_self_trigger_window ON runs(agent_profile_id, reason, actor_id, requested_at);
CREATE INDEX idx_run_status_requested ON runs(status, requested_at);
CREATE UNIQUE INDEX idx_run_wake_wave
			ON runs(wake_wave_key, agent_profile_id) WHERE wake_wave_key <> '';
CREATE INDEX idx_runs_assignment_rate_reason_requested ON runs(reason, requested_at);
CREATE INDEX idx_runs_causation_id
			ON runs(causation_id) WHERE causation_id != '';
CREATE INDEX idx_runs_retention
			ON runs(agent_profile_id, status, (COALESCE(finished_at, requested_at)) DESC, id DESC);
CREATE INDEX idx_runs_session_claimed
			ON runs(session_id, claimed_at DESC) WHERE session_id != '';
CREATE INDEX idx_runs_session_recovery_block ON runs(session_recovery_block_id) WHERE session_recovery_block_id IS NOT NULL;
CREATE INDEX idx_sentry_configs_workspace
		ON sentry_configs(workspace_id);
CREATE INDEX idx_sentry_issue_watches_instance
		ON sentry_issue_watches(sentry_instance_id);
CREATE INDEX idx_sentry_issue_watches_workspace
		ON sentry_issue_watches(workspace_id);
CREATE INDEX idx_session_commits_session ON task_session_commits(session_id, committed_at DESC);
CREATE INDEX idx_session_commits_sha ON task_session_commits(commit_sha);
CREATE INDEX idx_session_file_reviews_session ON session_file_reviews(session_id);
CREATE INDEX idx_session_recovery_blocks_open
			ON session_recovery_blocks(session_id, incarnation_id, state);
CREATE UNIQUE INDEX idx_session_recovery_blocks_open_reason
			ON session_recovery_blocks(session_id, incarnation_id, expected_generation, reason)
			WHERE state = 'open';
CREATE INDEX idx_session_step_history_session ON session_step_history(session_id);
CREATE INDEX idx_session_usage_buckets_coarse_interval_end ON session_usage_buckets(scope_id, selection_partition, retired, coverage_end, coverage_start) WHERE source <> 'native' AND coverage_key NOT LIKE 'point:%';
CREATE INDEX idx_session_usage_buckets_dimensions ON session_usage_buckets(scope_id, selection_partition, model, provider, token_semantics_version);
CREATE INDEX idx_session_usage_buckets_interval ON session_usage_buckets(scope_id, selection_partition, retired, coverage_start, coverage_end);
CREATE INDEX idx_session_usage_buckets_native_accounting_pending_v1 ON session_usage_buckets(scope_id, id) WHERE source='native' AND (turns IS NOT NULL OR native_accounting_version < 1);
CREATE INDEX idx_session_usage_buckets_segment_cost ON session_usage_buckets(scope_id,selection_partition,retired,selection_cost_bundle,selection_group,id);
CREATE INDEX idx_session_usage_buckets_segment_cost_range ON session_usage_buckets(scope_id,selection_partition,retired,selection_cost_bundle,model,coverage_end,coverage_start);
CREATE INDEX idx_session_usage_buckets_segment_dated_tokens ON session_usage_buckets(scope_id,selection_partition,retired,selection_bundle,selection_segment,id) WHERE coverage_start IS NOT NULL AND (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR cache_read_tokens IS NOT NULL OR cache_write_tokens IS NOT NULL OR reasoning_tokens IS NOT NULL OR total_tokens IS NOT NULL);
CREATE INDEX idx_session_usage_buckets_segment_group ON session_usage_buckets(scope_id,selection_partition,retired,selection_group,id);
CREATE INDEX idx_session_usage_buckets_segment_layout ON session_usage_buckets(scope_id,selection_partition,retired,selection_layout,selection_segment);
CREATE INDEX idx_session_usage_buckets_segment_pending ON session_usage_buckets(scope_id,id) WHERE selection_bundle='' AND scope_id<>'';
CREATE INDEX idx_session_usage_buckets_segment_priced ON session_usage_buckets(scope_id,selection_partition,retired,selection_segment,selection_bundle,coverage_start,id) WHERE cost_subcents IS NOT NULL;
CREATE INDEX idx_session_usage_buckets_segment_scan ON session_usage_buckets(scope_id,selection_partition,retired,selection_scan_key,id);
CREATE INDEX idx_session_usage_buckets_segment_scan_pending ON session_usage_buckets(scope_id,id) WHERE selection_scan_key='' AND scope_id<>'';
CREATE INDEX idx_session_usage_buckets_segment_span ON session_usage_buckets(scope_id,selection_partition,retired,selection_span_seconds);
CREATE INDEX idx_session_usage_buckets_segment_token_range ON session_usage_buckets(scope_id,selection_partition,retired,selection_token_bundle,model,coverage_end,coverage_start);
CREATE INDEX idx_session_usage_buckets_segment_tokens ON session_usage_buckets(scope_id,selection_partition,retired,selection_token_bundle,selection_group,id);
CREATE INDEX idx_session_usage_buckets_segment_unknown_tokens ON session_usage_buckets(scope_id,selection_partition,retired,selection_bundle,selection_segment,id) WHERE coverage_start IS NULL AND NOT (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR cache_read_tokens IS NOT NULL OR cache_write_tokens IS NOT NULL OR reasoning_tokens IS NOT NULL OR total_tokens IS NOT NULL) AND selection_token_bundle<>'';
CREATE INDEX idx_session_usage_buckets_segment_unpriced ON session_usage_buckets(scope_id,selection_partition,retired,selection_segment,selection_bundle,coverage_start,id) WHERE cost_subcents IS NULL AND selection_cost_bundle<>'';
CREATE INDEX idx_session_usage_buckets_selection ON session_usage_buckets(scope_id, selection_partition, retired, selection_coverage, id);
CREATE INDEX idx_session_usage_buckets_session
	ON session_usage_buckets(workspace_id, session_id, coverage_start);
CREATE INDEX idx_session_usage_buckets_source_key ON session_usage_buckets(scope_id, id);
CREATE INDEX idx_session_usage_buckets_subject_source ON session_usage_buckets(scope_id,subject_id,id);
CREATE INDEX idx_session_usage_buckets_work_version ON session_usage_buckets(scope_id, selection_version, id);
CREATE INDEX idx_session_usage_buckets_workspace_date
	ON session_usage_buckets(workspace_id, coverage_start, source_date);
CREATE INDEX idx_session_usage_measurements_coarse_interval_end ON session_usage_measurements(scope_id, selection_partition, retired, coverage_end, coverage_start) WHERE source <> 'native' AND coverage_key NOT LIKE 'point:%';
CREATE INDEX idx_session_usage_measurements_dimensions ON session_usage_measurements(scope_id, selection_partition, model, provider, token_semantics_version);
CREATE INDEX idx_session_usage_measurements_interval ON session_usage_measurements(scope_id, selection_partition, retired, coverage_start, coverage_end);
CREATE INDEX idx_session_usage_measurements_native_accounting_pending_v1 ON session_usage_measurements(scope_id, id) WHERE source='native' AND (turns IS NOT NULL OR native_accounting_version < 1);
CREATE INDEX idx_session_usage_measurements_segment_cost ON session_usage_measurements(scope_id,selection_partition,retired,selection_cost_bundle,selection_group,id);
CREATE INDEX idx_session_usage_measurements_segment_cost_range ON session_usage_measurements(scope_id,selection_partition,retired,selection_cost_bundle,model,coverage_end,coverage_start);
CREATE INDEX idx_session_usage_measurements_segment_dated_tokens ON session_usage_measurements(scope_id,selection_partition,retired,selection_bundle,selection_segment,id) WHERE coverage_start IS NOT NULL AND (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR cache_read_tokens IS NOT NULL OR cache_write_tokens IS NOT NULL OR reasoning_tokens IS NOT NULL OR total_tokens IS NOT NULL);
CREATE INDEX idx_session_usage_measurements_segment_group ON session_usage_measurements(scope_id,selection_partition,retired,selection_group,id);
CREATE INDEX idx_session_usage_measurements_segment_layout ON session_usage_measurements(scope_id,selection_partition,retired,selection_layout,selection_segment);
CREATE INDEX idx_session_usage_measurements_segment_pending ON session_usage_measurements(scope_id,id) WHERE selection_bundle='' AND scope_id<>'';
CREATE INDEX idx_session_usage_measurements_segment_priced ON session_usage_measurements(scope_id,selection_partition,retired,selection_segment,selection_bundle,coverage_start,id) WHERE cost_subcents IS NOT NULL;
CREATE INDEX idx_session_usage_measurements_segment_scan ON session_usage_measurements(scope_id,selection_partition,retired,selection_scan_key,id);
CREATE INDEX idx_session_usage_measurements_segment_scan_pending ON session_usage_measurements(scope_id,id) WHERE selection_scan_key='' AND scope_id<>'';
CREATE INDEX idx_session_usage_measurements_segment_span ON session_usage_measurements(scope_id,selection_partition,retired,selection_span_seconds);
CREATE INDEX idx_session_usage_measurements_segment_token_range ON session_usage_measurements(scope_id,selection_partition,retired,selection_token_bundle,model,coverage_end,coverage_start);
CREATE INDEX idx_session_usage_measurements_segment_tokens ON session_usage_measurements(scope_id,selection_partition,retired,selection_token_bundle,selection_group,id);
CREATE INDEX idx_session_usage_measurements_segment_unknown_tokens ON session_usage_measurements(scope_id,selection_partition,retired,selection_bundle,selection_segment,id) WHERE coverage_start IS NULL AND NOT (input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR cache_read_tokens IS NOT NULL OR cache_write_tokens IS NOT NULL OR reasoning_tokens IS NOT NULL OR total_tokens IS NOT NULL) AND selection_token_bundle<>'';
CREATE INDEX idx_session_usage_measurements_segment_unpriced ON session_usage_measurements(scope_id,selection_partition,retired,selection_segment,selection_bundle,coverage_start,id) WHERE cost_subcents IS NULL AND selection_cost_bundle<>'';
CREATE INDEX idx_session_usage_measurements_selection ON session_usage_measurements(scope_id, selection_partition, retired, selection_coverage, id);
CREATE INDEX idx_session_usage_measurements_session
	ON session_usage_measurements(workspace_id, session_id, model);
CREATE INDEX idx_session_usage_measurements_source_key ON session_usage_measurements(scope_id, id);
CREATE INDEX idx_session_usage_measurements_subject_source ON session_usage_measurements(scope_id,subject_id,id);
CREATE INDEX idx_session_usage_measurements_task
	ON session_usage_measurements(workspace_id, task_id, model);
CREATE INDEX idx_session_usage_measurements_work_version ON session_usage_measurements(scope_id, selection_version, id);
CREATE INDEX idx_session_usage_measurements_workspace
	ON session_usage_measurements(workspace_id, collected_at);
CREATE INDEX idx_sessions_agent_started
			ON task_sessions(agent_profile_id, started_at);
CREATE INDEX idx_sessions_repo
			ON task_sessions(repository_id);
CREATE INDEX idx_sessions_task_started
			ON task_sessions(task_id, started_at);
CREATE INDEX idx_shared_secret_uses_secret_time ON shared_secret_uses (secret_id, used_at DESC);
CREATE INDEX idx_shared_secret_uses_task ON shared_secret_uses (task_id);
CREATE INDEX idx_subagents_session_id ON task_session_subagents(task_session_id);
CREATE INDEX idx_subagents_task_id    ON task_session_subagents(task_id);
CREATE INDEX idx_subagents_turn_id    ON task_session_subagents(turn_id);
CREATE INDEX idx_task_cleanup_workspace_protection ON task_resource_cleanup_jobs(workspace_protection,task_id);
CREATE INDEX idx_task_comments_task_created ON task_comments(task_id, created_at);
CREATE INDEX idx_task_completion_gate_history_task
			ON task_completion_gate_history(workspace_id, task_id, created_at, id);
CREATE INDEX idx_task_completion_gate_operations_task
			ON task_completion_gate_operations(workspace_id, task_id, created_at);
CREATE INDEX idx_task_creation_attachments_order
		ON task_creation_attachments(task_id, position);
CREATE INDEX idx_task_document_revisions_task_key
		ON task_document_revisions(task_id, document_key, revision_number DESC);
CREATE INDEX idx_task_documents_task_id ON task_documents(task_id);
CREATE INDEX idx_task_environment_recovery_artifacts_owner
			ON task_environment_recovery_artifacts(owner_task_id, ownership_generation, task_environment_id);
CREATE INDEX idx_task_environment_recovery_claims_operation
			ON task_environment_recovery_claims(operation_id);
CREATE INDEX idx_task_environment_recovery_operations_runner
			ON task_environment_recovery_operations(state, runner_instance_id, task_environment_id);
CREATE INDEX idx_task_environment_repos_archived_branch_candidates
		ON task_environment_repos(
			worktree_branch_owner,
			worktree_branch_compacted_at,
			status,
			deleted_at,
			updated_at,
			worktree_id,
			task_environment_id
		);
CREATE INDEX idx_task_environment_repos_env_id ON task_environment_repos(task_environment_id);
CREATE INDEX idx_task_environment_repos_repository_id ON task_environment_repos(repository_id);
CREATE INDEX idx_task_environments_status ON task_environments(status);
CREATE INDEX idx_task_environments_task_id ON task_environments(task_id);
CREATE INDEX idx_task_management_claim_history_task
			ON task_management_claim_history(workspace_id, task_id, created_at, id);
CREATE INDEX idx_task_management_claims_workspace
			ON task_management_claims(workspace_id, task_id);
CREATE INDEX idx_task_mcp_selections_definition
		ON task_mcp_selections(mcp_server_id);
CREATE INDEX idx_task_message_attachments_owner_state
		ON task_message_attachments(owner_id, state, expires_at);
CREATE INDEX idx_task_message_attachments_scope
		ON task_message_attachments(workspace_id, task_id, session_id, state);
CREATE INDEX idx_task_message_send_operations_retention
			ON task_message_send_operations(created_at);
CREATE INDEX idx_task_plan_comment_admissions_task
		ON task_plan_comment_admissions(task_id, plan_id);
CREATE INDEX idx_task_plan_comments_task_order
		ON task_plan_comments(task_id, created_at, id);
CREATE INDEX idx_task_plan_revisions_task_created
		ON task_plan_revisions(task_id, created_at DESC);
CREATE INDEX idx_task_plan_revisions_task_number
		ON task_plan_revisions(task_id, revision_number DESC);
CREATE UNIQUE INDEX idx_task_plans_id_task_id ON task_plans(id, task_id);
CREATE INDEX idx_task_plans_task_id ON task_plans(task_id);
CREATE INDEX idx_task_preview_feedback_admissions_task
		ON task_preview_feedback_admissions(task_id);
CREATE INDEX idx_task_preview_feedback_order
		ON task_preview_feedback(task_id, created_at, id);
CREATE INDEX idx_task_repos_repo
			ON task_repositories(repository_id, task_id);
CREATE INDEX idx_task_repos_task
			ON task_repositories(task_id, repository_id);
CREATE INDEX idx_task_repositories_repository_id ON task_repositories(repository_id);
CREATE INDEX idx_task_repositories_task_id ON task_repositories(task_id);
CREATE INDEX idx_task_resource_cleanup_jobs_due
		ON task_resource_cleanup_jobs(state, next_attempt_at, created_at);
CREATE INDEX idx_task_resource_cleanup_jobs_state_id
		ON task_resource_cleanup_jobs(state, id);
CREATE INDEX idx_task_resource_cleanup_jobs_task_id
		ON task_resource_cleanup_jobs(task_id);
CREATE INDEX idx_task_review_findings_anchor ON task_review_findings(task_id, repository_name, file_path);
CREATE INDEX idx_task_review_findings_run ON task_review_findings(run_id);
CREATE INDEX idx_task_review_findings_task_status ON task_review_findings(task_id, status);
CREATE UNIQUE INDEX idx_task_review_runs_entry_id ON task_review_runs(entry_id) WHERE entry_id != '';
CREATE INDEX idx_task_review_runs_task ON task_review_runs(task_id, created_at);
CREATE INDEX idx_task_session_mcp_exclusions_definition
		ON task_session_mcp_exclusions(mcp_server_id);
CREATE INDEX idx_task_session_mcp_selections_definition
		ON task_session_mcp_selections(mcp_server_id);
CREATE INDEX idx_task_session_notices_time
			ON task_session_notices(session_id, first_at, notice_key);
CREATE INDEX idx_task_sessions_environment_task
		ON task_sessions(task_environment_id, task_id);
CREATE INDEX idx_task_sessions_state ON task_sessions(state);
CREATE INDEX idx_task_sessions_task_id ON task_sessions(task_id);
CREATE INDEX idx_task_sessions_task_state ON task_sessions(task_id, state);
CREATE INDEX idx_task_shares_session ON task_shares(task_session_id);
CREATE INDEX idx_task_status_summaries_workspace
		ON task_status_summaries(workspace_id);
CREATE INDEX idx_task_step_transitions_from_workflow
		ON task_step_transitions(from_workflow_id, task_id);
CREATE INDEX idx_task_step_transitions_occurred
		ON task_step_transitions(occurred_at);
CREATE INDEX idx_task_step_transitions_task
		ON task_step_transitions(task_id, occurred_at, id);
CREATE INDEX idx_task_step_transitions_task_id
		ON task_step_transitions(task_id, id);
CREATE INDEX idx_task_step_transitions_to_workflow
		ON task_step_transitions(to_workflow_id, task_id);
CREATE INDEX idx_task_transfer_audit_task
		ON task_transfer_audit(task_id, created_at);
CREATE UNIQUE INDEX idx_task_transfer_operations_idempotency
		ON task_transfer_operations(source_workspace_id, idempotency_key);
CREATE INDEX idx_task_transfer_operations_task
		ON task_transfer_operations(task_id, created_at);
CREATE INDEX idx_task_usage_events_session_turn
		ON task_usage_events(session_id, turn_id);
CREATE INDEX idx_task_usage_events_task
		ON task_usage_events(task_id, occurred_at, id);
CREATE INDEX idx_task_walkthroughs_task_id ON task_walkthroughs(task_id);
CREATE INDEX idx_task_workflow_session_bindings_session
		ON task_workflow_session_bindings(session_id);
CREATE INDEX idx_task_workflow_session_bindings_workflow
		ON task_workflow_session_bindings(workflow_id, target_key);
CREATE INDEX idx_task_workspace_folders_task_position ON task_workspace_folders(task_id, position);
CREATE INDEX idx_task_workspace_group_members_cascade
		ON task_workspace_group_members(released_by_cascade_id);
CREATE INDEX idx_task_workspace_group_members_task
		ON task_workspace_group_members(task_id);
CREATE INDEX idx_task_workspace_groups_owner
		ON task_workspace_groups(owner_task_id);
CREATE INDEX idx_task_workspace_groups_workspace
		ON task_workspace_groups(workspace_id);
CREATE INDEX idx_tasks_archived_at ON tasks(archived_at);
CREATE INDEX idx_tasks_parent_id ON tasks(parent_id);
CREATE INDEX idx_tasks_project_id ON tasks(project_id);
CREATE INDEX idx_tasks_workflow_id ON tasks(workflow_id);
CREATE INDEX idx_tasks_workflow_step_id ON tasks(workflow_step_id);
CREATE INDEX idx_tasks_workspace_archived ON tasks(workspace_id, archived_at);
CREATE INDEX idx_tasks_workspace_id ON tasks(workspace_id);
CREATE INDEX idx_tree_hold_members_task ON office_task_tree_hold_members(task_id);
CREATE INDEX idx_tree_holds_root_mode ON office_task_tree_holds(root_task_id, mode, released_at);
CREATE INDEX idx_turn_change_content_leases_expiry ON turn_change_content_leases(change_set_id, expires_at);
CREATE INDEX idx_turn_change_content_links_content ON turn_change_content_links(content_id);
CREATE INDEX idx_turn_change_sets_history ON turn_change_sets(task_id, session_id, turn_ordinal, id);
CREATE INDEX idx_turn_change_sets_retention ON turn_change_sets(terminal_at, retain_until);
CREATE INDEX idx_turn_file_changes_catalog ON turn_file_changes(repository_change_id, id);
CREATE INDEX idx_turn_repository_changes_checkout ON turn_repository_changes(checkout_id, created_at);
CREATE INDEX idx_turn_repository_changes_export ON turn_repository_changes(export_state, export_next_attempt_at);
CREATE INDEX idx_turns_session_id ON task_session_turns(task_session_id);
CREATE INDEX idx_turns_session_started ON task_session_turns(task_session_id, started_at);
CREATE INDEX idx_turns_session_times
			ON task_session_turns(task_session_id, started_at, completed_at);
CREATE INDEX idx_turns_task
			ON task_session_turns(task_id);
CREATE INDEX idx_turns_task_id ON task_session_turns(task_id);
CREATE INDEX idx_unit_members_user ON unit_members(user_id);
CREATE INDEX idx_usage_bucket_source_end ON session_usage_buckets(scope_id, source, retired, coverage_end, coverage_start, id);
CREATE INDEX idx_usage_bucket_source_page ON session_usage_buckets(scope_id, source, retired, id);
CREATE INDEX idx_usage_bucket_source_start ON session_usage_buckets(scope_id, source, retired, coverage_start, coverage_end, id);
CREATE INDEX idx_usage_bucket_subject_coverage ON session_usage_buckets(scope_id,subject_id,retired,coverage_start,coverage_end);
CREATE INDEX idx_usage_bucket_unindexed ON session_usage_buckets(scope_id,id) WHERE selection_partition='' AND scope_id<>'';
CREATE INDEX idx_usage_bucket_unproven ON session_usage_buckets(scope_id,subject_id,id) WHERE work_status='unproven' AND source<>'native';
CREATE INDEX idx_usage_canonical_lifetime ON usage_canonical_facts(scope_id, generation, work_key, model, provider, subject_id, build_id) WHERE coverage_kind='lifetime';
CREATE INDEX idx_usage_canonical_lifetime_work ON usage_canonical_facts(scope_id, generation, work_key, build_id) WHERE coverage_kind='lifetime';
CREATE INDEX idx_usage_canonical_segment_lifetime ON usage_canonical_facts(scope_id,generation,work_key,segment_key,build_id) WHERE coverage_kind='lifetime';
CREATE INDEX idx_usage_canonical_subject ON usage_canonical_facts(scope_id, generation, subject_id, coverage_start);
CREATE INDEX idx_usage_canonical_time ON usage_canonical_facts(scope_id, generation, coverage_start, coverage_end);
CREATE INDEX idx_usage_canonical_work ON usage_canonical_facts(scope_id, generation, work_key, build_id);
CREATE INDEX idx_usage_collection_context_scope ON usage_collection_contexts(scope_id);
CREATE INDEX idx_usage_collection_sequence ON usage_collection_bindings(scope_id, sequence);
CREATE INDEX idx_usage_collection_session ON usage_collection_bindings(task_id,task_incarnation_id,session_id,source_scope_status,sequence);
CREATE INDEX idx_usage_collection_subject ON usage_collection_bindings(scope_id, subject_id, sequence);
CREATE INDEX idx_usage_collection_subject_version ON usage_collection_bindings(subject_id,sequence);
CREATE INDEX idx_usage_contribution_coarse_range ON usage_projection_contributions(scope_id, generation, coverage_end, coverage_start) WHERE coverage_kind IN ('calendar','interval');
CREATE INDEX idx_usage_contribution_model_provider_points ON usage_projection_contributions(scope_id, generation, model, provider, calendar, coverage_kind, coverage_start) WHERE calendar='UTC' AND coverage_kind='point';
CREATE INDEX idx_usage_contribution_overlap ON usage_projection_contributions(scope_id, generation, coverage_kind, coverage_end, coverage_start);
CREATE INDEX idx_usage_contribution_points ON usage_projection_contributions(scope_id, generation, calendar, coverage_kind, coverage_start);
CREATE INDEX idx_usage_contribution_provider_points ON usage_projection_contributions(scope_id, generation, provider, calendar, coverage_kind, coverage_start, coverage_end);
CREATE INDEX idx_usage_contribution_summary ON usage_projection_contributions(scope_id, generation, summary_key, build_id);
CREATE INDEX idx_usage_contribution_time ON usage_projection_contributions(scope_id, generation, coverage_start, coverage_end);
CREATE INDEX idx_usage_contribution_undated_interval_options ON usage_projection_contributions(scope_id, generation, model, source, provider, work_key, build_id) WHERE coverage_kind='interval' AND usage_date='';
CREATE INDEX idx_usage_contribution_work ON usage_projection_contributions(scope_id, generation, work_key, build_id);
CREATE INDEX idx_usage_current_task ON usage_collection_current_targets(scope_id,task_id,session_id);
CREATE INDEX idx_usage_current_transcript ON usage_collection_current_targets(scope_id,external_session_id,subject_id);
CREATE INDEX idx_usage_daily_date ON usage_daily_summaries(scope_id, generation, calendar, usage_date, provider);
CREATE INDEX idx_usage_execution_bindings_subject
			ON usage_execution_bindings(scope_id, subject_id);
CREATE INDEX idx_usage_execution_bindings_turn
			ON usage_execution_bindings(session_id, turn_id);
CREATE INDEX idx_usage_items_scope ON usage_observation_items(scope_id, subject_id);
CREATE INDEX idx_usage_items_set ON usage_observation_items(source, binding_id, set_id, retired, item_id);
CREATE INDEX idx_usage_legacy_adoption_scope ON usage_legacy_adoptions(scope_id,task_id,native_upper_bound);
CREATE INDEX idx_usage_live_links_session ON usage_live_links(live_session_id);
CREATE INDEX idx_usage_live_links_task ON usage_live_links(live_task_id);
CREATE INDEX idx_usage_live_resume ON executors_running(resume_token,session_id);
CREATE INDEX idx_usage_live_transcript ON task_sessions ((CASE WHEN json_valid(metadata) THEN json_extract(metadata, '$.acp.session_id') END));
CREATE INDEX idx_usage_measurement_source_end ON session_usage_measurements(scope_id, source, retired, coverage_end, coverage_start, id);
CREATE INDEX idx_usage_measurement_source_page ON session_usage_measurements(scope_id, source, retired, id);
CREATE INDEX idx_usage_measurement_source_start ON session_usage_measurements(scope_id, source, retired, coverage_start, coverage_end, id);
CREATE INDEX idx_usage_measurement_unindexed ON session_usage_measurements(scope_id,id) WHERE selection_partition='' AND scope_id<>'';
CREATE INDEX idx_usage_measurement_unproven ON session_usage_measurements(scope_id,subject_id,id) WHERE work_status='unproven' AND source<>'native';
CREATE INDEX idx_usage_migration_gap_scope ON usage_history_migration_gaps(workspace_id, organization_id);
CREATE INDEX idx_usage_native_accounting_state ON usage_projection_scopes(native_accounting_source_version,scope_id);
CREATE UNIQUE INDEX idx_usage_native_event
			ON session_usage_buckets(source_record_id) WHERE source = 'native';
CREATE INDEX idx_usage_preservation_task ON usage_preservation_fences(task_id, task_created_at, state);
CREATE INDEX idx_usage_projection_build_gc ON usage_projection_builds(state, scope_id, generation, build_id);
CREATE INDEX idx_usage_projection_collected ON usage_projection_history(scope_id, generation, collected_at);
CREATE INDEX idx_usage_projection_earliest ON usage_projection_history(scope_id, generation, earliest);
CREATE INDEX idx_usage_projection_generation_work ON usage_projection_generations(state, updated_at);
CREATE INDEX idx_usage_projection_history_mixed_coverage ON usage_projection_history(scope_id, generation) WHERE lifetime_count > 0 AND dated_count > 0;
CREATE INDEX idx_usage_projection_latest ON usage_projection_history(scope_id, generation, latest);
CREATE INDEX idx_usage_projection_provider_options_pending ON usage_projection_history(scope_id, generation, work_key) WHERE provider_options_ready=0 OR provider_options_version=0;
CREATE INDEX idx_usage_projection_provider_options_report ON usage_projection_provider_options(scope_id, generation, model, source, provider, work_key);
CREATE INDEX idx_usage_projection_provider_options_work ON usage_projection_provider_options(scope_id, generation, work_key, model, source, provider);
CREATE INDEX idx_usage_projection_publication_group ON usage_projection_work(scope_id, generation, publish_group, state);
CREATE INDEX idx_usage_projection_scope_active ON usage_projection_scopes(active_generation, updated_at);
CREATE INDEX idx_usage_projection_unindexed_buckets ON session_usage_buckets(id) WHERE selection_partition = '' AND scope_id <> '' AND subject_id <> '';
CREATE INDEX idx_usage_projection_unindexed_measurements ON session_usage_measurements(id) WHERE selection_partition = '' AND scope_id <> '' AND subject_id <> '';
CREATE INDEX idx_usage_scope_projection_registration ON usage_scopes(projection_registered, scope_id);
CREATE INDEX idx_usage_scope_segment_repair ON usage_scopes(segment_version,scope_id);
CREATE INDEX idx_usage_source_binding_transcript ON usage_collection_bindings(external_session_id,scope_id);
CREATE INDEX idx_usage_source_guard_membership ON usage_collection_guard_workspaces(source_hash,workspace_hash);
CREATE INDEX idx_usage_source_guard_scope ON usage_collection_source_guards(scope_hash);
CREATE INDEX idx_usage_source_subject_identity ON usage_subjects(task_id,task_incarnation_id,session_id,session_incarnation_id,scope_id);
CREATE INDEX idx_usage_subject_work_repair ON usage_subjects(work_repair_pending,scope_id,subject_id);
CREATE INDEX idx_usage_subject_work_target ON usage_subjects(scope_id,work_repair_pending,work_repair_new_work,subject_id);
CREATE INDEX idx_usage_work_pending ON usage_scopes(work_pending, scope_id);
CREATE INDEX idx_user_terminals_env ON user_terminals(environment_id);
CREATE INDEX idx_user_terminals_task ON user_terminals(task_id);
CREATE UNIQUE INDEX idx_users_email ON users(email);
CREATE INDEX idx_users_org ON users(org_id);
CREATE INDEX idx_utility_calls_created_at ON utility_agent_calls(created_at);
CREATE INDEX idx_utility_calls_session_id ON utility_agent_calls(session_id);
CREATE INDEX idx_utility_calls_utility_id ON utility_agent_calls(utility_id);
CREATE INDEX idx_wakeup_agent_status ON agent_wakeup_requests(agent_profile_id, status);
CREATE UNIQUE INDEX idx_wakeup_idempotency ON agent_wakeup_requests(idempotency_key)
		WHERE idempotency_key IS NOT NULL AND idempotency_key != '';
CREATE INDEX idx_webpush_subscriptions_user_id ON webpush_subscriptions(user_id);
CREATE INDEX idx_workflow_step_decisions_active
		ON workflow_step_decisions(task_id, role) WHERE superseded_at IS NULL;
CREATE INDEX idx_workflow_step_decisions_participant ON workflow_step_decisions(participant_id);
CREATE INDEX idx_workflow_step_decisions_task_step ON workflow_step_decisions(task_id, step_id);
CREATE INDEX idx_workflow_step_entries_task_step
		ON workflow_step_entries(task_id, step_id);
CREATE INDEX idx_workflow_step_entry_markers_entry
		ON workflow_step_entry_markers(entry_id);
CREATE UNIQUE INDEX idx_workflow_step_participants_natural_key
		ON workflow_step_participants(step_id, task_id, role, agent_profile_id);
CREATE INDEX idx_workflow_step_participants_role ON workflow_step_participants(step_id, role);
CREATE INDEX idx_workflow_step_participants_step ON workflow_step_participants(step_id);
CREATE INDEX idx_workflow_step_participants_task ON workflow_step_participants(task_id) WHERE task_id != '';
CREATE INDEX idx_workflow_step_participants_task_role ON workflow_step_participants(task_id, role) WHERE task_id != '';
CREATE INDEX idx_workflow_steps_pull_from
		ON workflow_steps(pull_from_step_id);
CREATE UNIQUE INDEX idx_workflow_steps_single_start
		ON workflow_steps(workflow_id)
		WHERE is_start_step = 1;
CREATE INDEX idx_workflow_steps_workflow ON workflow_steps(workflow_id);
CREATE INDEX idx_workflows_workspace_id ON workflows(workspace_id);
CREATE INDEX idx_workspace_agent_profile_mcp_selections_definition
		ON workspace_agent_profile_mcp_selections(mcp_server_id);
CREATE INDEX idx_workspace_inventory_recovery_environment
		ON workspace_inventory_recovery_receipts(task_environment_id, created_at);
CREATE INDEX idx_workspace_inventory_recovery_environment_repo
		ON workspace_inventory_recovery_receipts(task_id, environment_repo_id, created_at);
CREATE INDEX idx_workspace_members_user ON workspace_members(user_id);
CREATE INDEX idx_workspace_profile_secret_bindings_owner ON workspace_profile_secret_bindings(profile_kind, profile_id);
CREATE INDEX idx_workspaces_org ON workspaces(org_id);
CREATE INDEX idx_workspaces_unit ON workspaces(unit_id);
CREATE INDEX task_conversation_dirty_order ON task_conversation_dirty(origin,queued_at,message_id);
CREATE INDEX task_conversation_documents_session ON task_conversation_documents(session_id);
CREATE UNIQUE INDEX uniq_improve_kandev_workflows
		ON workflows(workspace_id, workflow_template_id, hidden)
		WHERE workflow_template_id IN ('improve-kandev', 'report-kandev-issue');
CREATE UNIQUE INDEX uniq_office_cost_usage_event
			ON office_cost_events(usage_event_id) WHERE usage_event_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_org_units_personal ON org_units(owner_user_id) WHERE kind = 'personal';
CREATE UNIQUE INDEX uniq_org_units_root ON org_units(org_id) WHERE kind = 'root';
CREATE UNIQUE INDEX uniq_repository_branch_policies_repository_lower_name
		ON repository_branch_policies(repository_id, LOWER(name));
CREATE UNIQUE INDEX uniq_repository_sets_workspace_lower_name
		ON repository_sets(workspace_id, LOWER(name));
CREATE UNIQUE INDEX uniq_session_commits_session_sha ON task_session_commits(session_id, commit_sha);
CREATE UNIQUE INDEX uniq_task_environments_task_id
  ON task_environments(task_id) WHERE retired_at IS NULL;
CREATE UNIQUE INDEX uniq_task_environments_worktree_preparation_root
		ON task_environments (LOWER(worktree_preparation_root))
		WHERE worktree_preparation_root IS NOT NULL;
CREATE UNIQUE INDEX uniq_task_message_send_operations_identity
				ON task_message_send_operations(sender_task_id, sender_session_id, operation_id COLLATE BINARY);
CREATE UNIQUE INDEX uniq_task_usage_events_usage_event_id
		ON task_usage_events(usage_event_id);
CREATE UNIQUE INDEX uniq_tasks_external_id ON tasks(workspace_id, external_id) WHERE external_id IS NOT NULL;
CREATE UNIQUE INDEX uniq_workflow_step_decisions_active_decider
		ON workflow_step_decisions(task_id, step_id, decider_id, role)
		WHERE superseded_at IS NULL AND decider_id != '' AND role != '';
CREATE TRIGGER automation_retry_admission_owner_delete BEFORE DELETE ON automation_runs BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) SELECT OLD.id,COALESCE(OLD.task_id,''),0 WHERE OLD.retry_group_id <> ''
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; END;
CREATE TRIGGER automation_retry_admission_owner_insert AFTER INSERT ON automation_runs BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) SELECT NEW.id,COALESCE(NEW.task_id,''),0 WHERE NEW.retry_group_id <> ''
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; END;
CREATE TRIGGER automation_retry_admission_owner_update AFTER UPDATE OF task_id ON automation_runs BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) SELECT NEW.id,COALESCE(NEW.task_id,''),0 WHERE NEW.retry_group_id <> ''
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; END;
CREATE TRIGGER automation_retry_legacy_quarantine_insert AFTER INSERT ON automation_runs BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = json_extract(t.metadata, '$.automation_run_id') OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.id
 ON CONFLICT DO NOTHING;
 END;
CREATE TRIGGER automation_retry_legacy_quarantine_update AFTER UPDATE OF task_id, session_id, status ON automation_runs BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = json_extract(t.metadata, '$.automation_run_id') OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.id
 ON CONFLICT DO NOTHING;
 END;
CREATE TRIGGER automation_retry_operation_owner_insert AFTER INSERT ON automation_run_operations BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version)
 SELECT ar.id,o.external_task_id,0 FROM automation_runs ar JOIN automation_run_operations o
 ON o.run_id=ar.id AND o.group_generation=ar.retry_group_generation
 WHERE ar.retry_group_id<>'' AND o.external_task_id<>'' AND o.operation_id=NEW.operation_id
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; END;
CREATE TRIGGER automation_retry_operation_owner_update AFTER UPDATE OF external_task_id ON automation_run_operations BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version)
 SELECT ar.id,o.external_task_id,0 FROM automation_runs ar JOIN automation_run_operations o
 ON o.run_id=ar.id AND o.group_generation=ar.retry_group_generation
 WHERE ar.retry_group_id<>'' AND o.external_task_id<>'' AND o.operation_id=NEW.operation_id
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; END;
CREATE TRIGGER automation_retry_operation_quarantine_insert AFTER INSERT ON automation_run_operations BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = json_extract(t.metadata, '$.automation_run_id') OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.run_id
 ON CONFLICT DO NOTHING;
 END;
CREATE TRIGGER automation_retry_operation_quarantine_update AFTER UPDATE OF external_task_id ON automation_run_operations BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = json_extract(t.metadata, '$.automation_run_id') OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.run_id
 ON CONFLICT DO NOTHING;
 END;
CREATE TRIGGER automation_retry_retired_session_identity BEFORE INSERT ON task_sessions WHEN
 EXISTS (SELECT 1 FROM automation_retry_launch_protocols p
  WHERE p.task_id = NEW.task_id OR p.run_id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)
   OR EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id=p.run_id AND l.task_id=NEW.task_id))
 AND NOT EXISTS (
  SELECT 1 FROM automation_retry_launches l
  JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id AND p.version = 1
  JOIN automation_runs ar ON ar.id = l.run_id AND ar.status IN ('triggered', 'task_created')
  JOIN automation_retry_groups rg ON rg.id = ar.retry_group_id AND rg.generation = l.group_generation AND rg.state = 'live'
  JOIN automations a ON a.id = ar.automation_id AND a.enabled = TRUE
  WHERE l.task_id = NEW.task_id AND l.session_id = NEW.id AND l.state = 'preparing' AND l.cancel_requested = FALSE)
 AND NOT (
  EXISTS (SELECT 1 FROM task_creation_authorizations mc WHERE mc.kind = 'session' AND mc.creation_id=NEW.id AND mc.task_id=NEW.task_id)
  AND NOT EXISTS (SELECT 1 FROM automation_runs ar WHERE ar.retry_group_id <> ''
   AND (ar.task_id = NEW.task_id OR ar.id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created'))
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l WHERE
   (l.task_id = NEW.task_id OR l.run_id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND l.state <> 'stopped')) BEGIN SELECT RAISE(ABORT, 'retry admission is retired or identity is not reserved'); END;
CREATE TRIGGER automation_retry_retired_turn_identity BEFORE INSERT ON task_session_turns WHEN
 EXISTS (SELECT 1 FROM automation_retry_launch_protocols p
  WHERE p.task_id = NEW.task_id OR p.run_id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)
   OR EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id=p.run_id AND l.task_id=NEW.task_id))
 AND NOT EXISTS (
  SELECT 1 FROM automation_retry_launches l
  JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id AND p.version = 1
  JOIN automation_runs ar ON ar.id = l.run_id AND ar.status IN ('triggered', 'task_created')
  JOIN automation_retry_groups rg ON rg.id = ar.retry_group_id AND rg.generation = l.group_generation AND rg.state = 'live'
  JOIN automations a ON a.id = ar.automation_id AND a.enabled = TRUE
  WHERE l.task_id = NEW.task_id AND l.session_id = NEW.task_session_id AND l.turn_id = NEW.id AND l.state = 'preparing' AND l.cancel_requested = FALSE)
 AND NOT (
  EXISTS (SELECT 1 FROM task_creation_authorizations mc WHERE mc.kind = 'turn' AND mc.creation_id=NEW.id AND mc.task_id=NEW.task_id)
  AND NOT EXISTS (SELECT 1 FROM automation_runs ar WHERE ar.retry_group_id <> ''
   AND (ar.task_id = NEW.task_id OR ar.id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created'))
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l WHERE
   (l.task_id = NEW.task_id OR l.run_id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND l.state <> 'stopped')) BEGIN SELECT RAISE(ABORT, 'retry admission is retired or identity is not reserved'); END;
CREATE TRIGGER automation_retry_run_identity BEFORE UPDATE ON automation_runs
WHEN OLD.retry_group_id <> '' AND (
 (COALESCE(OLD.task_id, '') <> '' AND COALESCE(NEW.task_id, '') <> OLD.task_id)
 OR (COALESCE(OLD.session_id, '') <> '' AND COALESCE(NEW.session_id, '') <> OLD.session_id)
 OR (COALESCE(OLD.turn_id, '') <> '' AND COALESCE(NEW.turn_id, '') <> OLD.turn_id)
 OR (COALESCE(OLD.session_id, '') <> '' AND COALESCE(OLD.turn_id, '') <> ''
  AND (COALESCE(NEW.thread_action, '') <> COALESCE(OLD.thread_action, '') OR COALESCE(NEW.thread_reason, '') <> COALESCE(OLD.thread_reason, '')))
)
BEGIN SELECT RAISE(ABORT, 'retry binding identity is immutable'); END;
CREATE TRIGGER automation_retry_run_retention BEFORE DELETE ON automation_runs
WHEN OLD.retry_group_id <> '' AND (
 EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id = OLD.id AND l.state <> 'stopped')
 OR (OLD.status IN ('triggered', 'task_created') AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = OLD.id AND p.version IN (1, -1)))
)
BEGIN SELECT RAISE(ABORT, 'retry launch ownership is unresolved'); END;
CREATE TRIGGER automation_retry_run_terminal BEFORE UPDATE OF status ON automation_runs
WHEN OLD.retry_group_id <> '' AND NEW.status NOT IN ('triggered', 'task_created') AND (
 EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id = OLD.id AND l.state <> 'stopped')
 OR (OLD.status IN ('triggered', 'task_created') AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = OLD.id AND p.version IN (1, -1)))
)
BEGIN SELECT RAISE(ABORT, 'retry launch ownership is unresolved'); END;
CREATE TRIGGER automation_retry_session_identity BEFORE INSERT ON task_sessions
WHEN EXISTS (
 SELECT 1 FROM automation_runs ar
 WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id WHERE p.version = 1 AND l.run_id = ar.id
  AND l.task_id = NEW.task_id AND l.session_id = NEW.id AND l.state = 'preparing' AND l.cancel_requested = FALSE)
)
BEGIN SELECT RAISE(ABORT, 'retry session identity is not reserved'); END;
CREATE TRIGGER automation_retry_turn_identity BEFORE INSERT ON task_session_turns
WHEN EXISTS (
 SELECT 1 FROM automation_runs ar
 WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT json_extract(metadata, '$.automation_run_id') FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id WHERE p.version = 1 AND l.run_id = ar.id
  AND l.task_id = NEW.task_id AND l.session_id = NEW.task_session_id AND l.turn_id = NEW.id
  AND l.state = 'preparing' AND l.cancel_requested = FALSE)
)
BEGIN SELECT RAISE(ABORT, 'retry turn identity is not reserved'); END;
CREATE TRIGGER conversation_source_message_delete
AFTER DELETE ON task_session_messages
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT OLD.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = OLD.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER conversation_source_message_insert
AFTER INSERT ON task_session_messages
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT NEW.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = NEW.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER conversation_source_message_update
AFTER UPDATE ON task_session_messages
WHEN OLD.task_session_id IS NOT NEW.task_session_id
  OR OLD.task_id IS NOT NEW.task_id
  OR OLD.turn_id IS NOT NEW.turn_id
  OR OLD.author_type IS NOT NEW.author_type
  OR OLD.author_id IS NOT NEW.author_id
  OR OLD.content IS NOT NEW.content
  OR OLD.requests_input IS NOT NEW.requests_input
  OR OLD.type IS NOT NEW.type
  OR OLD.metadata IS NOT NEW.metadata
  OR OLD.created_at IS NOT NEW.created_at
  OR OLD.updated_at IS NOT NEW.updated_at
  OR OLD.prompt_seq IS NOT NEW.prompt_seq
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT OLD.task_session_id, 1
	WHERE OLD.task_session_id != NEW.task_session_id
	  AND EXISTS (SELECT 1 FROM task_sessions WHERE id = OLD.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT NEW.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = NEW.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER conversation_source_turn_delete
AFTER DELETE ON task_session_turns
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT OLD.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = OLD.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER conversation_source_turn_insert
AFTER INSERT ON task_session_turns
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT NEW.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = NEW.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER conversation_source_turn_update
AFTER UPDATE ON task_session_turns
WHEN OLD.task_session_id IS NOT NEW.task_session_id
  OR OLD.task_id IS NOT NEW.task_id
  OR OLD.execution_profile_id IS NOT NEW.execution_profile_id
  OR OLD.route_generation IS NOT NEW.route_generation
  OR OLD.started_at IS NOT NEW.started_at
  OR OLD.completed_at IS NOT NEW.completed_at
  OR OLD.metadata IS NOT NEW.metadata
  OR OLD.created_at IS NOT NEW.created_at
  OR OLD.updated_at IS NOT NEW.updated_at
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT OLD.task_session_id, 1
	WHERE OLD.task_session_id != NEW.task_session_id
	  AND EXISTS (SELECT 1 FROM task_sessions WHERE id = OLD.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT NEW.task_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = NEW.task_session_id)
	ON CONFLICT(session_id) DO UPDATE SET revision = conversation_session_revisions.revision + 1;
END;
CREATE TRIGGER github_user_connections_registration_insert
	BEFORE INSERT ON github_user_connections
	BEGIN
		SELECT CASE WHEN NOT EXISTS (
			SELECT 1 FROM github_workspace_connections workspace
			WHERE workspace.workspace_id = NEW.workspace_id
				AND workspace.source = 'github_app_installation'
				AND workspace.app_registration_id = NEW.app_registration_id
		) THEN RAISE(ABORT, 'personal GitHub App registration must match workspace') END;
	END;
CREATE TRIGGER github_user_connections_registration_update
	BEFORE UPDATE OF workspace_id, app_registration_id ON github_user_connections
	BEGIN
		SELECT CASE WHEN NOT EXISTS (
			SELECT 1 FROM github_workspace_connections workspace
			WHERE workspace.workspace_id = NEW.workspace_id
				AND workspace.source = 'github_app_installation'
				AND workspace.app_registration_id = NEW.app_registration_id
		) THEN RAISE(ABORT, 'personal GitHub App registration must match workspace') END;
	END;
CREATE TRIGGER github_workspace_connections_registration_delete
	BEFORE DELETE ON github_workspace_connections
	BEGIN
		SELECT CASE WHEN EXISTS (
			SELECT 1 FROM github_user_connections personal
			WHERE personal.workspace_id = OLD.workspace_id
		) THEN RAISE(ABORT, 'workspace GitHub App connection still has personal connections') END;
	END;
CREATE TRIGGER github_workspace_connections_registration_update
	BEFORE UPDATE OF source, app_registration_id ON github_workspace_connections
	BEGIN
		SELECT CASE WHEN EXISTS (
			SELECT 1 FROM github_user_connections personal
			WHERE personal.workspace_id = OLD.workspace_id
				AND (
					NEW.source <> 'github_app_installation' OR
					NEW.app_registration_id IS NULL OR
					personal.app_registration_id <> NEW.app_registration_id
				)
		) THEN RAISE(ABORT, 'workspace GitHub App registration must match personal connections') END;
	END;
CREATE TRIGGER task_conversation_doc_delete AFTER DELETE ON task_conversation_documents BEGIN
    INSERT INTO task_conversation_fts(task_conversation_fts,rowid,search_text) VALUES('delete',old.document_id,old.search_text); END;
CREATE TRIGGER task_conversation_doc_insert AFTER INSERT ON task_conversation_documents BEGIN
    INSERT INTO task_conversation_fts(rowid,search_text) VALUES(new.document_id,new.search_text); END;
CREATE TRIGGER task_conversation_doc_update AFTER UPDATE ON task_conversation_documents BEGIN
    INSERT INTO task_conversation_fts(task_conversation_fts,rowid,search_text) VALUES('delete',old.document_id,old.search_text);
    INSERT INTO task_conversation_fts(rowid,search_text) VALUES(new.document_id,new.search_text); END;
CREATE TRIGGER task_conversation_message_delete AFTER DELETE ON task_session_messages WHEN 1 BEGIN
   INSERT INTO task_conversation_dirty(message_id,token,origin) VALUES(old.id,lower(hex(randomblob(16))),'live')
   ON CONFLICT(message_id) DO UPDATE SET token=excluded.token,origin='live'; DELETE FROM task_conversation_documents WHERE message_id=old.id; END;
CREATE TRIGGER task_conversation_message_insert AFTER INSERT ON task_session_messages WHEN new.type='message' AND new.author_type IN ('user','agent') BEGIN
   INSERT INTO task_conversation_dirty(message_id,token,origin) VALUES(new.id,lower(hex(randomblob(16))),'live')
   ON CONFLICT(message_id) DO UPDATE SET token=excluded.token,origin='live';  END;
CREATE TRIGGER task_conversation_message_update AFTER UPDATE OF content,type,author_type,task_session_id ON task_session_messages WHEN (new.type='message' AND new.author_type IN ('user','agent')) OR (old.type='message' AND old.author_type IN ('user','agent')) BEGIN
   INSERT INTO task_conversation_dirty(message_id,token,origin) VALUES(new.id,lower(hex(randomblob(16))),'live')
   ON CONFLICT(message_id) DO UPDATE SET token=excluded.token,origin='live';  END;
CREATE TRIGGER tasks_fts_delete AFTER DELETE ON tasks BEGIN
		DELETE FROM tasks_fts WHERE rowid = old.rowid;
	END;
CREATE TRIGGER tasks_fts_insert AFTER INSERT ON tasks BEGIN
		INSERT INTO tasks_fts(rowid, title, description, identifier)
		VALUES (new.rowid, new.title, COALESCE(new.description,''), COALESCE(new.identifier,''));
	END;
CREATE TRIGGER tasks_fts_update AFTER UPDATE ON tasks BEGIN
		DELETE FROM tasks_fts WHERE rowid = old.rowid;
		INSERT INTO tasks_fts(rowid, title, description, identifier)
		VALUES (new.rowid, new.title, COALESCE(new.description,''), COALESCE(new.identifier,''));
	END;
