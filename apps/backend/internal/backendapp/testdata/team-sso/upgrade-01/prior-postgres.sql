--
-- PostgreSQL database dump
--

\restrict N4VVYWxmlO7gfTBbf1o3ullPOaVVID7y2UUe1o9Jbr9TAf5808Xre4UB3IhG444

-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: pg_trgm; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;


--
-- Name: EXTENSION pg_trgm; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pg_trgm IS 'text similarity measurement and index searching based on trigrams';


--
-- Name: automation_retry_admission_owner_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_admission_owner_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN IF TG_OP='DELETE' THEN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) SELECT OLD.id,COALESCE(OLD.task_id,''),0 WHERE OLD.retry_group_id <> ''
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; RETURN OLD; END IF; INSERT INTO automation_retry_launch_protocols(run_id,task_id,version) SELECT NEW.id,COALESCE(NEW.task_id,''),0 WHERE NEW.retry_group_id <> ''
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; RETURN NEW; END; $$;


--
-- Name: automation_retry_legacy_quarantine_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_legacy_quarantine_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = t.metadata::jsonb->>'automation_run_id' OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.id
 ON CONFLICT DO NOTHING;
 RETURN NEW; END; $$;


--
-- Name: automation_retry_operation_owner_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_operation_owner_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN INSERT INTO automation_retry_launch_protocols(run_id,task_id,version)
 SELECT ar.id,o.external_task_id,0 FROM automation_runs ar JOIN automation_run_operations o
 ON o.run_id=ar.id AND o.group_generation=ar.retry_group_generation
 WHERE ar.retry_group_id<>'' AND o.external_task_id<>'' AND o.operation_id=NEW.operation_id
 ON CONFLICT(run_id) DO UPDATE SET task_id=excluded.task_id WHERE automation_retry_launch_protocols.task_id='' AND excluded.task_id<>''; RETURN NEW; END; $$;


--
-- Name: automation_retry_operation_quarantine_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_operation_quarantine_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN
 INSERT INTO session_recovery_blocks
 (id, session_id, incarnation_id, expected_generation, reason, state, consumer_reference, created_at, updated_at)
 SELECT 'automation-retry:' || ar.id || ':' || ts.id || ':' || CAST(COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0) AS TEXT),
 ts.id, COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id),
 COALESCE((SELECT MAX(hg.generation) FROM harness_session_generations hg WHERE hg.session_id = ts.id AND hg.incarnation_id = COALESCE(NULLIF(ts.queue_incarnation_id, ''), ts.id)), 0),
 'automation_retry_acceptance_unresolved', 'open', 'automation_retry:' || ar.id, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
 FROM automation_runs ar JOIN tasks t ON (t.id = ar.task_id OR ar.id = t.metadata::jsonb->>'automation_run_id' OR EXISTS (SELECT 1 FROM automation_run_operations o WHERE o.run_id=ar.id AND o.group_generation=ar.retry_group_generation AND o.external_task_id=t.id))
 JOIN task_sessions ts ON ts.task_id = t.id
 WHERE ar.retry_group_id <> '' AND ar.status IN ('triggered', 'task_created')
 AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = ar.id AND p.version IN (1, -1))
 AND ar.id = NEW.run_id
 ON CONFLICT DO NOTHING;
 RETURN NEW; END; $$;


--
-- Name: automation_retry_retired_session_identity_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_retired_session_identity_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN IF
 EXISTS (SELECT 1 FROM automation_retry_launch_protocols p
  WHERE p.task_id = NEW.task_id OR p.run_id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)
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
   AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created'))
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l WHERE
   (l.task_id = NEW.task_id OR l.run_id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND l.state <> 'stopped')) THEN RAISE EXCEPTION 'retry admission is retired or identity is not reserved'; END IF; RETURN NEW; END; $$;


--
-- Name: automation_retry_retired_turn_identity_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_retired_turn_identity_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$ BEGIN IF
 EXISTS (SELECT 1 FROM automation_retry_launch_protocols p
  WHERE p.task_id = NEW.task_id OR p.run_id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)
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
   AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created'))
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l WHERE
   (l.task_id = NEW.task_id OR l.run_id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND l.state <> 'stopped')) THEN RAISE EXCEPTION 'retry admission is retired or identity is not reserved'; END IF; RETURN NEW; END; $$;


--
-- Name: automation_retry_run_identity_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_run_identity_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.retry_group_id <> '' AND (
  (COALESCE(OLD.task_id, '') <> '' AND COALESCE(NEW.task_id, '') <> OLD.task_id)
  OR (COALESCE(OLD.session_id, '') <> '' AND COALESCE(NEW.session_id, '') <> OLD.session_id)
  OR (COALESCE(OLD.turn_id, '') <> '' AND COALESCE(NEW.turn_id, '') <> OLD.turn_id)
  OR (COALESCE(OLD.session_id, '') <> '' AND COALESCE(OLD.turn_id, '') <> ''
   AND (COALESCE(NEW.thread_action, '') <> COALESCE(OLD.thread_action, '') OR COALESCE(NEW.thread_reason, '') <> COALESCE(OLD.thread_reason, '')))
 ) THEN RAISE EXCEPTION 'retry binding identity is immutable'; END IF;
 RETURN NEW;
END; $$;


--
-- Name: automation_retry_run_retention_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_run_retention_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.retry_group_id <> '' AND (
  EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id = OLD.id AND l.state <> 'stopped')
  OR (OLD.status IN ('triggered', 'task_created') AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = OLD.id AND p.version IN (1, -1)))
 ) THEN RAISE EXCEPTION 'retry launch ownership is unresolved'; END IF;
 RETURN OLD;
END; $$;


--
-- Name: automation_retry_run_terminal_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_run_terminal_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.retry_group_id <> '' AND NEW.status NOT IN ('triggered', 'task_created') AND (
  EXISTS (SELECT 1 FROM automation_retry_launches l WHERE l.run_id = OLD.id AND l.state <> 'stopped')
  OR (OLD.status IN ('triggered', 'task_created') AND NOT EXISTS (SELECT 1 FROM automation_retry_launch_protocols p WHERE p.run_id = OLD.id AND p.version IN (1, -1)))
 ) THEN RAISE EXCEPTION 'retry launch ownership is unresolved'; END IF;
 RETURN NEW;
END; $$;


--
-- Name: automation_retry_session_identity_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_session_identity_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 PERFORM a.id FROM automations a JOIN automation_runs ar ON ar.automation_id = a.id
 WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created') FOR UPDATE OF a;
 IF EXISTS (SELECT 1 FROM automation_runs ar
  WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created')
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id WHERE p.version = 1 AND l.run_id = ar.id
   AND l.task_id = NEW.task_id AND l.session_id = NEW.id AND l.state = 'preparing' AND l.cancel_requested = FALSE))
 THEN RAISE EXCEPTION 'retry session identity is not reserved'; END IF;
 RETURN NEW;
END; $$;


--
-- Name: automation_retry_turn_identity_guard(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.automation_retry_turn_identity_guard() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 PERFORM a.id FROM automations a JOIN automation_runs ar ON ar.automation_id = a.id
 WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created') FOR UPDATE OF a;
 IF EXISTS (SELECT 1 FROM automation_runs ar
  WHERE ar.retry_group_id <> '' AND (ar.task_id = NEW.task_id OR ar.id = (SELECT metadata::jsonb->>'automation_run_id' FROM tasks WHERE id = NEW.task_id)) AND ar.status IN ('triggered', 'task_created')
  AND NOT EXISTS (SELECT 1 FROM automation_retry_launches l JOIN automation_retry_launch_protocols p ON p.run_id = l.run_id WHERE p.version = 1 AND l.run_id = ar.id
   AND l.task_id = NEW.task_id AND l.session_id = NEW.task_session_id AND l.turn_id = NEW.id
   AND l.state = 'preparing' AND l.cancel_requested = FALSE))
 THEN RAISE EXCEPTION 'retry turn identity is not reserved'; END IF;
 RETURN NEW;
END; $$;


--
-- Name: conversation_source_bump_revision(text); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.conversation_source_bump_revision(p_session_id text) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
	INSERT INTO conversation_session_revisions(session_id, revision)
	SELECT p_session_id, 1
	WHERE EXISTS (SELECT 1 FROM task_sessions WHERE id = p_session_id)
	ON CONFLICT(session_id) DO UPDATE
	SET revision = conversation_session_revisions.revision + 1;
END;
$$;


--
-- Name: conversation_source_message_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.conversation_source_message_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN
		PERFORM conversation_source_bump_revision(OLD.task_session_id);
		RETURN OLD;
	END IF;
	IF TG_OP = 'UPDATE' AND OLD.task_session_id IS DISTINCT FROM NEW.task_session_id THEN
		PERFORM conversation_source_bump_revision(OLD.task_session_id);
	END IF;
	PERFORM conversation_source_bump_revision(NEW.task_session_id);
	RETURN NEW;
END;
$$;


--
-- Name: conversation_source_turn_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.conversation_source_turn_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN
		PERFORM conversation_source_bump_revision(OLD.task_session_id);
		RETURN OLD;
	END IF;
	IF TG_OP = 'UPDATE' AND OLD.task_session_id IS DISTINCT FROM NEW.task_session_id THEN
		PERFORM conversation_source_bump_revision(OLD.task_session_id);
	END IF;
	PERFORM conversation_source_bump_revision(NEW.task_session_id);
	RETURN NEW;
END;
$$;


--
-- Name: github_validate_user_connection_registration(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.github_validate_user_connection_registration() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
	IF NOT EXISTS (
		SELECT 1 FROM github_workspace_connections workspace
		WHERE workspace.workspace_id = NEW.workspace_id
			AND workspace.source = 'github_app_installation'
			AND workspace.app_registration_id = NEW.app_registration_id
	) THEN
		RAISE EXCEPTION 'personal GitHub App registration must match workspace';
	END IF;
	RETURN NEW;
END;
$$;


--
-- Name: github_validate_workspace_connection_registration(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.github_validate_workspace_connection_registration() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
	IF TG_OP = 'DELETE' THEN
		IF EXISTS (
			SELECT 1 FROM github_user_connections personal
			WHERE personal.workspace_id = OLD.workspace_id
		) THEN
			RAISE EXCEPTION 'workspace GitHub App connection still has personal connections';
		END IF;
		RETURN OLD;
	END IF;

	IF EXISTS (
		SELECT 1 FROM github_user_connections personal
		WHERE personal.workspace_id = OLD.workspace_id
			AND (
				NEW.source <> 'github_app_installation'
				OR NEW.app_registration_id IS NULL
				OR personal.app_registration_id <> NEW.app_registration_id
			)
	) THEN
		RAISE EXCEPTION 'workspace GitHub App registration must match personal connections';
	END IF;
	RETURN NEW;
END;
$$;


--
-- Name: task_conversation_track(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.task_conversation_track() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
   DECLARE target TEXT; eligible BOOLEAN;
   BEGIN
    IF TG_OP='DELETE' THEN target:=OLD.id; eligible:=TRUE;
    ELSIF TG_OP='INSERT' THEN target:=NEW.id; eligible:=NEW.type='message' AND NEW.author_type IN ('user','agent');
    ELSE target:=NEW.id; eligible:=(NEW.type='message' AND NEW.author_type IN ('user','agent')) OR (OLD.type='message' AND OLD.author_type IN ('user','agent')); END IF;
    IF eligible THEN
     INSERT INTO task_conversation_dirty(message_id,token,origin) VALUES(target,gen_random_uuid()::text,'live')
     ON CONFLICT(message_id) DO UPDATE SET token=EXCLUDED.token,origin='live';
    END IF;
    IF TG_OP='DELETE' THEN DELETE FROM task_conversation_documents WHERE message_id=target; RETURN OLD; END IF;
    RETURN NEW;
   END $$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: agent_continuation_summaries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_continuation_summaries (
    agent_profile_id text NOT NULL,
    scope text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    content_tokens integer DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_by_run_id text DEFAULT ''::text NOT NULL
);


--
-- Name: agent_delivery_cleanup_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_cleanup_jobs (
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    retired_at timestamp without time zone NOT NULL,
    phase text NOT NULL,
    last_stream_id text DEFAULT ''::text NOT NULL,
    last_sequence bigint DEFAULT 0 NOT NULL,
    last_submission_id text DEFAULT ''::text NOT NULL,
    last_effect_key text DEFAULT ''::text NOT NULL,
    error_code text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: agent_delivery_cursors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_cursors (
    stream_id text NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    harness_generation bigint NOT NULL,
    received_sequence bigint DEFAULT 0 NOT NULL,
    projected_sequence bigint DEFAULT 0 NOT NULL,
    message_segment_boundary_sequence bigint,
    remote_high_water bigint DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    retired_sequence bigint DEFAULT 0 NOT NULL,
    CONSTRAINT agent_delivery_cursors_message_segment_boundary_sequence_check CHECK (((message_segment_boundary_sequence IS NULL) OR (message_segment_boundary_sequence >= 0))),
    CONSTRAINT agent_delivery_cursors_retired_sequence_check CHECK ((retired_sequence >= 0))
);


--
-- Name: agent_delivery_effects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_effects (
    effect_key text NOT NULL,
    stream_id text NOT NULL,
    sequence bigint NOT NULL,
    effect_type text NOT NULL,
    state text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone,
    session_id text DEFAULT ''::text NOT NULL,
    incarnation_id text DEFAULT ''::text NOT NULL,
    harness_generation bigint DEFAULT 0 NOT NULL,
    submission_id text DEFAULT ''::text NOT NULL,
    turn_id text DEFAULT ''::text NOT NULL,
    outcome text DEFAULT ''::text NOT NULL
);


--
-- Name: agent_delivery_inbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_inbox (
    stream_id text NOT NULL,
    sequence bigint NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    harness_generation bigint NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    execution_id text DEFAULT ''::text NOT NULL,
    session_notice_key text DEFAULT ''::text NOT NULL,
    submission_id text DEFAULT ''::text NOT NULL,
    event_type text NOT NULL,
    payload bytea NOT NULL,
    terminal integer DEFAULT 0 NOT NULL,
    received_at timestamp without time zone NOT NULL,
    projected_at timestamp without time zone,
    canonical_message_id text DEFAULT ''::text NOT NULL,
    content_hash text DEFAULT ''::text NOT NULL,
    hash_version integer DEFAULT 0 NOT NULL,
    payload_pruned_at timestamp without time zone,
    payload_bytes bigint DEFAULT 0 NOT NULL
);


--
-- Name: agent_delivery_retention_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_retention_state (
    id integer NOT NULL,
    format_version integer NOT NULL,
    pruning_started_at timestamp without time zone,
    sweep_phase text DEFAULT ''::text NOT NULL,
    last_session_id text DEFAULT ''::text NOT NULL,
    last_stream_id text DEFAULT ''::text NOT NULL,
    last_sequence bigint DEFAULT 0 NOT NULL,
    last_submission_id text DEFAULT ''::text NOT NULL,
    last_effect_key text DEFAULT ''::text NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    event_sweep_phase text DEFAULT ''::text NOT NULL,
    last_compaction_at timestamp without time zone,
    last_compaction_stream_id text DEFAULT ''::text NOT NULL,
    last_compaction_sequence bigint DEFAULT 0 NOT NULL,
    CONSTRAINT agent_delivery_retention_state_id_check CHECK ((id = 1)),
    CONSTRAINT agent_delivery_retention_state_last_sequence_check CHECK ((last_sequence >= 0))
);


--
-- Name: agent_delivery_submissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_delivery_submissions (
    id text NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    harness_generation bigint NOT NULL,
    owner_generation bigint NOT NULL,
    dispatch_attempt_id text DEFAULT ''::text NOT NULL,
    payload_hash text NOT NULL,
    payload bytea NOT NULL,
    state text NOT NULL,
    outcome text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    payload_pruned_at timestamp without time zone,
    payload_bytes bigint DEFAULT 0 NOT NULL,
    fully_settled_at timestamp without time zone,
    terminal_stream_id text DEFAULT ''::text NOT NULL,
    terminal_sequence bigint DEFAULT 0 NOT NULL,
    terminal_turn_id text DEFAULT ''::text NOT NULL
);


--
-- Name: agent_profile_mcp_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_profile_mcp_configs (
    profile_id text NOT NULL,
    enabled integer DEFAULT 0 NOT NULL,
    servers_json text DEFAULT '{}'::text NOT NULL,
    meta_json text DEFAULT '{}'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: agent_profile_orders; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_profile_orders (
    agent_id text NOT NULL,
    revision integer DEFAULT 0 NOT NULL
);


--
-- Name: agent_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_profiles (
    id text NOT NULL,
    agent_id text NOT NULL,
    name text NOT NULL,
    agent_display_name text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    mode text,
    migrated_from text,
    auto_approve integer DEFAULT 0 NOT NULL,
    dangerously_skip_permissions integer DEFAULT 0 NOT NULL,
    allow_indexing integer DEFAULT 1 NOT NULL,
    cli_passthrough integer DEFAULT 0 NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    user_modified integer DEFAULT 0 NOT NULL,
    plan text DEFAULT ''::text,
    cli_flags text,
    env_vars text DEFAULT '[]'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    deleted_at timestamp without time zone,
    workspace_id text DEFAULT ''::text NOT NULL,
    role text DEFAULT ''::text NOT NULL,
    icon text DEFAULT ''::text NOT NULL,
    reports_to text DEFAULT ''::text NOT NULL,
    skill_ids text DEFAULT '[]'::text NOT NULL,
    desired_skills text DEFAULT '[]'::text NOT NULL,
    custom_prompt text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'idle'::text NOT NULL,
    pause_reason text DEFAULT ''::text NOT NULL,
    working_run_id text DEFAULT ''::text NOT NULL,
    last_run_finished_at timestamp without time zone,
    max_concurrent_sessions integer DEFAULT 1 NOT NULL,
    cooldown_sec integer DEFAULT 0 NOT NULL,
    skip_idle_runs integer DEFAULT 0 NOT NULL,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    failure_threshold integer DEFAULT 3 NOT NULL,
    executor_preference text DEFAULT ''::text NOT NULL,
    execution_agent_profile_id text DEFAULT ''::text NOT NULL,
    execution_grade text DEFAULT ''::text NOT NULL,
    budget_monthly_cents integer DEFAULT 0 NOT NULL,
    settings text DEFAULT '{}'::text NOT NULL,
    permissions text DEFAULT '{}'::text NOT NULL,
    command_prefix text DEFAULT ''::text NOT NULL,
    provider_kind text DEFAULT ''::text NOT NULL,
    provider_base_url text DEFAULT ''::text NOT NULL,
    provider_api_key_secret_id text DEFAULT ''::text NOT NULL,
    provider_api_key_workspace_slot_id text DEFAULT ''::text NOT NULL,
    cursor_mcp_auth_enabled integer DEFAULT 1 NOT NULL,
    cursor_plugins_mcp_enabled integer DEFAULT 1 NOT NULL,
    mcp_selection_mode text DEFAULT 'inherit'::text NOT NULL,
    mcp_selected_servers text DEFAULT '[]'::text NOT NULL,
    copilot_selected_plugins text DEFAULT '[]'::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    fallback_model text DEFAULT ''::text NOT NULL,
    auto_fallback integer DEFAULT 0 NOT NULL,
    require_exact_model integer DEFAULT 0 NOT NULL,
    CONSTRAINT agent_profiles_status_check CHECK ((status = ANY (ARRAY['idle'::text, 'working'::text, 'paused'::text, 'stopped'::text, 'pending_approval'::text])))
);


--
-- Name: agent_wakeup_requests; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agent_wakeup_requests (
    id text NOT NULL,
    agent_profile_id text NOT NULL,
    source text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    payload text DEFAULT '{}'::text NOT NULL,
    status text NOT NULL,
    coalesced_count integer DEFAULT 1 NOT NULL,
    idempotency_key text,
    run_id text DEFAULT ''::text NOT NULL,
    requested_at timestamp without time zone NOT NULL,
    claimed_at timestamp without time zone,
    finished_at timestamp without time zone,
    causation_id text DEFAULT ''::text NOT NULL
);


--
-- Name: agents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.agents (
    id text NOT NULL,
    name text NOT NULL,
    workspace_id text,
    supports_mcp integer DEFAULT 0 NOT NULL,
    mcp_config_path text DEFAULT ''::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    tui_config text
);


--
-- Name: auth_api_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_api_tokens (
    id text NOT NULL,
    user_id text NOT NULL,
    name text NOT NULL,
    prefix text NOT NULL,
    token_sha256 text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    last_used_at timestamp with time zone,
    expires_at timestamp with time zone
);


--
-- Name: auth_external_agent_grants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_external_agent_grants (
    token_id text NOT NULL,
    workspace_mode text NOT NULL,
    access text NOT NULL,
    workspace_ids_json text NOT NULL,
    management_grants_json text NOT NULL
);


--
-- Name: auth_hostname_cache; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_hostname_cache (
    ip text NOT NULL,
    hostname text DEFAULT ''::text NOT NULL,
    resolved_at text NOT NULL
);


--
-- Name: auth_identities; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_identities (
    id text NOT NULL,
    user_id text NOT NULL,
    provider text DEFAULT 'local'::text NOT NULL,
    subject text DEFAULT ''::text NOT NULL,
    password_hash text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: auth_invites; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_invites (
    id text NOT NULL,
    token_sha256 text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    role text DEFAULT 'member'::text NOT NULL,
    created_by text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    used_by text,
    used_at timestamp with time zone,
    org_id text DEFAULT ''::text NOT NULL
);


--
-- Name: auth_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.auth_sessions (
    id text NOT NULL,
    user_id text NOT NULL,
    token_sha256 text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    ip text DEFAULT ''::text NOT NULL
);


--
-- Name: automation_credential_choices; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_credential_choices (
    automation_id text NOT NULL,
    kind text NOT NULL,
    profile_id text DEFAULT ''::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    env_key text NOT NULL,
    secret_id text NOT NULL,
    source_secret_id text DEFAULT ''::text NOT NULL,
    source_updated_at timestamp with time zone,
    workspace_owner_updated_at timestamp with time zone,
    workspace_owner_revision bigint DEFAULT 0 NOT NULL,
    creator_user_id text DEFAULT ''::text NOT NULL,
    grantor_user_id text DEFAULT ''::text NOT NULL,
    state text NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    secret_name text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_managed_schedule_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_managed_schedule_operations (
    operation_id text NOT NULL,
    payload_digest text NOT NULL,
    automation_id text NOT NULL,
    operation text NOT NULL,
    resource_revision integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: automation_pr_continuations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_pr_continuations (
    automation_id text NOT NULL,
    pr_subject text NOT NULL,
    repo_owner text NOT NULL,
    repo_name text NOT NULL,
    pr_number integer NOT NULL,
    task_id text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_pr_observations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_pr_observations (
    trigger_id text NOT NULL,
    repo_owner text NOT NULL,
    repo_name text NOT NULL,
    pr_number integer NOT NULL,
    head_sha text NOT NULL,
    requested text DEFAULT '[]'::text NOT NULL,
    review_generation bigint DEFAULT 0 NOT NULL,
    pending_review_generation bigint DEFAULT 0 NOT NULL,
    pending_review_reviewers text DEFAULT '[]'::text NOT NULL,
    pending_head_sha text DEFAULT ''::text NOT NULL,
    pending_since timestamp with time zone,
    tracked_events text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_repositories; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_repositories (
    id text NOT NULL,
    automation_id text NOT NULL,
    repository_id text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: automation_retry_event_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_retry_event_receipts (
    event_id text NOT NULL,
    run_id text,
    snapshot_version bigint DEFAULT 1 NOT NULL,
    accepted_at timestamp with time zone NOT NULL
);


--
-- Name: automation_retry_groups; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_retry_groups (
    id text NOT NULL,
    automation_id text NOT NULL,
    trigger_id text DEFAULT ''::text NOT NULL,
    trigger_ids text DEFAULT '[]'::text NOT NULL,
    generation bigint DEFAULT 1 NOT NULL,
    state text DEFAULT 'live'::text NOT NULL,
    superseded_by_run_id text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_retry_launch_protocols; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_retry_launch_protocols (
    run_id text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    version integer NOT NULL
);


--
-- Name: automation_retry_launches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_retry_launches (
    run_id text NOT NULL,
    automation_id text NOT NULL,
    group_generation bigint NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    turn_id text NOT NULL,
    submission_id text NOT NULL,
    state text NOT NULL,
    token text DEFAULT ''::text NOT NULL,
    execution_id text DEFAULT ''::text NOT NULL,
    cancel_requested boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_retry_outbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_retry_outbox (
    event_id text NOT NULL,
    run_id text,
    snapshot_version bigint DEFAULT 1 NOT NULL,
    payload_hash text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'pending'::text NOT NULL,
    lease_token text DEFAULT ''::text NOT NULL,
    lease_expires_at timestamp with time zone,
    enqueued_at timestamp with time zone,
    acknowledged_at timestamp with time zone,
    attempts integer DEFAULT 0 NOT NULL,
    safe_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_run_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_run_operations (
    operation_id text NOT NULL,
    intent_id text NOT NULL,
    run_id text,
    group_generation bigint DEFAULT 0 NOT NULL,
    operation_kind text NOT NULL,
    state text NOT NULL,
    lease_token text DEFAULT ''::text NOT NULL,
    lease_expires_at timestamp with time zone,
    external_task_id text DEFAULT ''::text NOT NULL,
    external_session_id text DEFAULT ''::text NOT NULL,
    external_turn_id text DEFAULT ''::text NOT NULL,
    result_json text DEFAULT '{}'::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_run_task_intents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_run_task_intents (
    intent_id text NOT NULL,
    run_id text,
    task_id text,
    state text NOT NULL,
    group_generation bigint DEFAULT 0 NOT NULL,
    automation_deleted_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_runs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_runs (
    id text NOT NULL,
    automation_id text NOT NULL,
    protected_creator_user_id text DEFAULT ''::text NOT NULL,
    trigger_id text NOT NULL,
    trigger_type text NOT NULL,
    task_id text DEFAULT ''::text,
    managed_conversation_id text DEFAULT ''::text NOT NULL,
    managed_destination_installation_id text DEFAULT ''::text NOT NULL,
    managed_destination_plugin_id text DEFAULT ''::text NOT NULL,
    managed_destination_instance_key text DEFAULT ''::text NOT NULL,
    managed_destination_revision integer DEFAULT 0 NOT NULL,
    status text NOT NULL,
    dedup_key text DEFAULT ''::text,
    trigger_data text DEFAULT '{}'::text NOT NULL,
    error_message text DEFAULT ''::text,
    session_id text DEFAULT ''::text,
    turn_id text DEFAULT ''::text,
    thread_action text DEFAULT ''::text,
    thread_reason text DEFAULT ''::text,
    display_title text DEFAULT ''::text,
    dedup_reason text DEFAULT ''::text,
    repository_reason text DEFAULT ''::text,
    managed_input_id text DEFAULT ''::text NOT NULL,
    delivery_status text DEFAULT ''::text NOT NULL,
    managed_delivery_attempts integer DEFAULT 0 NOT NULL,
    retry_group_id text DEFAULT ''::text NOT NULL,
    retry_parent_run_id text DEFAULT ''::text NOT NULL,
    attempt_number bigint DEFAULT 1 NOT NULL,
    retry_state text DEFAULT 'none'::text NOT NULL,
    retry_scheduled_at timestamp with time zone,
    retry_claimed_at timestamp with time zone,
    retry_claim_expires_at timestamp with time zone,
    retry_claim_token text DEFAULT ''::text NOT NULL,
    retry_group_generation bigint DEFAULT 0 NOT NULL,
    retry_cancelled_at timestamp with time zone,
    retry_base_title text DEFAULT ''::text NOT NULL,
    retry_failure_phase text DEFAULT ''::text NOT NULL,
    retry_failure_class text DEFAULT ''::text NOT NULL,
    retry_task_intent_id text DEFAULT ''::text NOT NULL,
    retry_policy_snapshot text DEFAULT '{}'::text NOT NULL,
    retry_trigger_snapshot text DEFAULT '{}'::text NOT NULL,
    retry_launch_config_snapshot text DEFAULT '{}'::text NOT NULL,
    retry_launch_config_version bigint DEFAULT 1 NOT NULL,
    retry_resolved_prompt text DEFAULT ''::text NOT NULL,
    retry_resolved_title text DEFAULT ''::text NOT NULL,
    retry_resolved_trigger_timestamp timestamp with time zone,
    retry_continuation_snapshot text DEFAULT '{}'::text NOT NULL,
    credential_choices_snapshot text DEFAULT '[]'::text NOT NULL,
    automation_revision bigint DEFAULT 0 NOT NULL,
    trigger_revision bigint DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: automation_task_cleanup_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_task_cleanup_jobs (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    automation_id text NOT NULL,
    protected_creator_user_id text DEFAULT ''::text NOT NULL,
    last_error text DEFAULT ''::text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_triggers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_triggers (
    id text NOT NULL,
    automation_id text NOT NULL,
    type text NOT NULL,
    config text DEFAULT '{}'::text NOT NULL,
    trigger_revision bigint DEFAULT 0 NOT NULL,
    enabled boolean DEFAULT true,
    last_evaluated_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: automation_webhook_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_webhook_bindings (
    id text NOT NULL,
    trigger_id text NOT NULL,
    automation_id text NOT NULL,
    workspace_id text NOT NULL,
    revision text NOT NULL,
    connection_id text NOT NULL,
    connection_revision text NOT NULL,
    secret_id text NOT NULL
);


--
-- Name: automation_webhook_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_webhook_receipts (
    id text NOT NULL,
    binding_id text NOT NULL,
    automation_id text NOT NULL,
    revision text NOT NULL,
    identity text NOT NULL,
    state text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    payload text DEFAULT '{}'::text NOT NULL,
    run_id text DEFAULT ''::text NOT NULL,
    created_at bigint NOT NULL,
    finished_at bigint DEFAULT 0 NOT NULL,
    attempt_count integer DEFAULT 0 NOT NULL,
    next_attempt_at bigint DEFAULT 0 NOT NULL
);


--
-- Name: automation_webhook_secret_cleanup; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automation_webhook_secret_cleanup (
    secret_id text NOT NULL
);


--
-- Name: automations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.automations (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    task_mode text DEFAULT 'automation_run'::text NOT NULL,
    managed_owner_installation_id text DEFAULT ''::text NOT NULL,
    managed_destination_installation_id text DEFAULT ''::text NOT NULL,
    managed_destination_conversation_id text DEFAULT ''::text NOT NULL,
    managed_destination_plugin_id text DEFAULT ''::text NOT NULL,
    managed_destination_instance_key text DEFAULT ''::text NOT NULL,
    managed_destination_revision integer DEFAULT 0 NOT NULL,
    resource_revision integer DEFAULT 1 NOT NULL,
    repository_mode text DEFAULT 'none'::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    prompt text DEFAULT ''::text,
    task_title_template text DEFAULT ''::text,
    execution_mode text DEFAULT 'task'::text NOT NULL,
    enabled boolean DEFAULT true,
    max_concurrent_runs integer DEFAULT 1,
    continuation_policy text DEFAULT 'new_task'::text NOT NULL,
    continuation_task_id text DEFAULT ''::text,
    webhook_secret text DEFAULT ''::text,
    retry_policy text DEFAULT '{}'::text NOT NULL,
    plugin_tools text DEFAULT '[]'::text NOT NULL,
    mcp_selection text DEFAULT 'null'::text NOT NULL,
    mcp_selection_revision bigint DEFAULT 0 NOT NULL,
    automation_revision bigint DEFAULT 0 NOT NULL,
    last_triggered_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    follow_up_prompt text DEFAULT ''::text NOT NULL,
    pr_continuation_step_id text DEFAULT ''::text NOT NULL,
    pr_merged_action text DEFAULT 'keep'::text NOT NULL,
    pr_closed_action text DEFAULT 'keep'::text NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: canvas_creation_authority; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canvas_creation_authority (
    canvas_id text NOT NULL,
    owner_user_id text NOT NULL,
    creating_session_id text NOT NULL,
    policy_version integer NOT NULL,
    consumed_at text DEFAULT ''::text NOT NULL
);


--
-- Name: canvas_install_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canvas_install_receipts (
    preparation_id text NOT NULL,
    user_id text NOT NULL,
    canvas_id text NOT NULL,
    workspace_id text NOT NULL,
    package_id text NOT NULL,
    package_version text NOT NULL,
    package_digest text NOT NULL,
    source_id text DEFAULT ''::text NOT NULL,
    repository_url text DEFAULT ''::text NOT NULL,
    origin_kind text NOT NULL,
    created_at text NOT NULL
);


--
-- Name: canvas_lifecycle_admission; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canvas_lifecycle_admission (
    id integer NOT NULL,
    version integer NOT NULL
);


--
-- Name: canvas_lifecycle_metadata; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.canvas_lifecycle_metadata (
    id text NOT NULL,
    plugin_instance_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    origin_task_id text DEFAULT ''::text NOT NULL,
    title text NOT NULL,
    created_by_session_id text DEFAULT ''::text NOT NULL,
    promoted_by_user_id text DEFAULT ''::text NOT NULL,
    promoted_at text DEFAULT ''::text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: clarification_inbox_sidecar; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.clarification_inbox_sidecar (
    user_id text NOT NULL,
    pending_id text NOT NULL,
    state text NOT NULL,
    snooze_until timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: control_server_records; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.control_server_records (
    id integer NOT NULL,
    endpoint text NOT NULL,
    server_identity text NOT NULL,
    credential_secret_id text NOT NULL,
    capabilities text DEFAULT '[]'::text NOT NULL,
    diagnostic_log_path text NOT NULL,
    process_id integer DEFAULT 0 NOT NULL,
    process_group_id integer DEFAULT 0 NOT NULL,
    process_session_id integer DEFAULT 0 NOT NULL,
    process_birth_token text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT control_server_records_id_check CHECK ((id = 1))
);


--
-- Name: conversation_session_revisions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.conversation_session_revisions (
    session_id text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    CONSTRAINT conversation_session_revisions_revision_check CHECK ((revision >= 0))
);


--
-- Name: coordinator_activity; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_activity (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    workspace_id text NOT NULL,
    action_class text NOT NULL,
    outcome text NOT NULL,
    "authorization" text NOT NULL,
    target_task_id text,
    proposal_id text,
    actor_user_id text,
    reason_code text,
    detail text DEFAULT ''::text NOT NULL,
    refusal_count integer DEFAULT 1 NOT NULL,
    edited boolean DEFAULT false NOT NULL,
    undone_at timestamp with time zone,
    undone_by text,
    undo_of_id text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    unattended_turn_id text,
    turn_id text
);


--
-- Name: coordinator_class_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_class_changes (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    class text NOT NULL,
    from_value text NOT NULL,
    to_value text NOT NULL,
    changed_by text,
    reason text,
    changed_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_class_reviews; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_class_reviews (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    class text NOT NULL,
    reviewed_by text NOT NULL,
    reviewed_at timestamp with time zone NOT NULL,
    window_start timestamp with time zone NOT NULL,
    window_end timestamp with time zone NOT NULL,
    row_count integer NOT NULL
);


--
-- Name: coordinator_dream_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_dream_items (
    id text NOT NULL,
    dream_id text NOT NULL,
    "position" integer NOT NULL,
    kind text NOT NULL,
    text text NOT NULL,
    target_id text DEFAULT ''::text NOT NULL,
    cited_turn_ids text DEFAULT '[]'::text NOT NULL,
    gate text NOT NULL,
    replay_id text,
    replay_verdict text DEFAULT ''::text NOT NULL,
    replay_reason text DEFAULT ''::text NOT NULL
);


--
-- Name: coordinator_dream_ratings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_dream_ratings (
    item_id text NOT NULL,
    user_id text NOT NULL,
    rating text NOT NULL,
    rated_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_dreams; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_dreams (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    status text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    window_start timestamp with time zone NOT NULL,
    window_end timestamp with time zone NOT NULL,
    input_hash text DEFAULT ''::text NOT NULL,
    turn_ids text DEFAULT '[]'::text NOT NULL,
    considered text DEFAULT '[]'::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    cost_subcents integer,
    episode_task_id text,
    episode_session_id text,
    episode_archived_at timestamp with time zone,
    started_at timestamp with time zone NOT NULL,
    refreshed_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone
);


--
-- Name: coordinator_feedback; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_feedback (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    kind text NOT NULL,
    proposal_id text NOT NULL,
    turn_id text,
    user_id text NOT NULL,
    reason_code text DEFAULT 'none'::text NOT NULL,
    proposal_kind text DEFAULT ''::text NOT NULL,
    to_step_id text DEFAULT ''::text NOT NULL,
    transition_key text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_goals; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_goals (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    due_on text,
    status text DEFAULT 'active'::text NOT NULL,
    criteria_json text DEFAULT '[]'::text NOT NULL,
    baseline_json text DEFAULT '{}'::text NOT NULL,
    set_at timestamp with time zone NOT NULL,
    met_at timestamp with time zone,
    met_by text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_moveback_seen; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_moveback_seen (
    history_row_id bigint NOT NULL,
    coordinator_id text NOT NULL,
    seen_at timestamp with time zone NOT NULL,
    state text DEFAULT 'judged'::text NOT NULL
);


--
-- Name: coordinator_outcomes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_outcomes (
    proposal_id text NOT NULL,
    coordinator_id text NOT NULL,
    turn_id text,
    kind text NOT NULL,
    decision text NOT NULL,
    automatic boolean DEFAULT false NOT NULL,
    decided_at timestamp with time zone NOT NULL,
    edited_fields text DEFAULT '[]'::text NOT NULL,
    reason_code text DEFAULT 'none'::text NOT NULL,
    task_id text,
    task_result text,
    cost_subcents integer,
    reopen_count integer DEFAULT 0 NOT NULL,
    approved_at timestamp with time zone,
    merged_at timestamp with time zone,
    last_step_id text DEFAULT ''::text NOT NULL,
    final boolean DEFAULT false NOT NULL,
    graded_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_pending_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_pending_changes (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    proposal_id text NOT NULL,
    field text NOT NULL,
    base_value text NOT NULL,
    new_value text NOT NULL,
    status text NOT NULL,
    decided_by text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_proposals; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_proposals (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    workspace_id text NOT NULL,
    status text NOT NULL,
    spec_json text NOT NULL,
    final_spec_json text,
    claimed_at timestamp with time zone,
    claim_token text,
    task_id text,
    error text,
    reject_reason text,
    decided_by text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    kind text DEFAULT 'create_task'::text NOT NULL,
    target_task_id text,
    standing_order_ids text DEFAULT '[]'::text NOT NULL,
    starts_agent boolean DEFAULT false NOT NULL,
    outcome_json text,
    reply_text text,
    reply_delivered_at timestamp with time zone,
    reply_delivery_claimed_at timestamp with time zone,
    in_reply_to text,
    decided_automatically integer DEFAULT 0 NOT NULL,
    claimed_automatically integer DEFAULT 0 NOT NULL,
    automatic_at timestamp with time zone,
    turn_id text
);


--
-- Name: coordinator_replay_results; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_replay_results (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    status text NOT NULL,
    dream_id text,
    item_id text,
    candidate_hash text DEFAULT ''::text NOT NULL,
    baseline_hash text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    prompt_version text DEFAULT ''::text NOT NULL,
    cases text DEFAULT '[]'::text NOT NULL,
    candidate_score integer,
    baseline_score integer,
    heldout_candidate_score integer,
    heldout_baseline_score integer,
    cases_ran_candidate integer DEFAULT 0 NOT NULL,
    cases_ran_baseline integer DEFAULT 0 NOT NULL,
    cases_compared integer DEFAULT 0 NOT NULL,
    heldout_compared integer DEFAULT 0 NOT NULL,
    cited_turn_ids text DEFAULT '[]'::text NOT NULL,
    flips text DEFAULT '[]'::text NOT NULL,
    unmatched_candidate integer DEFAULT 0 NOT NULL,
    unmatched_baseline integer DEFAULT 0 NOT NULL,
    guard text DEFAULT ''::text NOT NULL,
    verdict text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    cost_subcents integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone
);


--
-- Name: coordinator_stalls; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_stalls (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    stalled_for_ms integer NOT NULL,
    last_event_at timestamp with time zone NOT NULL,
    detected_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_standing_orders; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_standing_orders (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    workspace_id text NOT NULL,
    text text NOT NULL,
    created_by text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    retired_at timestamp with time zone,
    retired_by text,
    source_proposal_id text,
    last_applied_at timestamp with time zone
);


--
-- Name: coordinator_turn_calls; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_turn_calls (
    id bigint NOT NULL,
    turn_id text NOT NULL,
    action text NOT NULL,
    target_task_id text,
    allowed boolean NOT NULL,
    recorded_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_turn_calls_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.coordinator_turn_calls_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: coordinator_turn_calls_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.coordinator_turn_calls_id_seq OWNED BY public.coordinator_turn_calls.id;


--
-- Name: coordinator_turn_snapshots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_turn_snapshots (
    hash text NOT NULL,
    body text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_turns; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_turns (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    session_id text NOT NULL,
    session_turn_id text NOT NULL,
    trigger text NOT NULL,
    wake_kinds text DEFAULT '[]'::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    harness text DEFAULT ''::text NOT NULL,
    config_revision integer DEFAULT 0 NOT NULL,
    policy_revision integer DEFAULT 0 NOT NULL,
    prompt_hash text DEFAULT ''::text NOT NULL,
    snapshot_hash text DEFAULT ''::text NOT NULL,
    watch_scope text DEFAULT 'all'::text NOT NULL,
    watch_ids text DEFAULT '[]'::text NOT NULL,
    started_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone,
    outcome text,
    verdict text,
    calls_truncated boolean DEFAULT false NOT NULL
);


--
-- Name: coordinator_unattended_denials; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_unattended_denials (
    turn_id text NOT NULL,
    pending_id text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_unattended_turns; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_unattended_turns (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    conversation_task_id text NOT NULL,
    session_id text NOT NULL,
    message_id text,
    session_turn_id text,
    wake_count integer NOT NULL,
    denied_permissions integer DEFAULT 0 NOT NULL,
    start_ceiling_subcents bigint NOT NULL,
    stop_requested_at timestamp with time zone,
    outcome text,
    cost_subcents bigint,
    started_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone,
    reserved_turn_id text,
    pause_requested_at timestamp with time zone,
    pause_cancel_at timestamp with time zone,
    ledger_turn_id text
);


--
-- Name: coordinator_wakes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_wakes (
    id text NOT NULL,
    coordinator_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    kind text NOT NULL,
    episode_key text NOT NULL,
    status text NOT NULL,
    turn_id text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_watch_projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_watch_projects (
    coordinator_id text NOT NULL,
    entry_kind text NOT NULL,
    entry_id text NOT NULL,
    workspace_id text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: coordinator_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinator_watches (
    coordinator_id text NOT NULL,
    workflow_id text NOT NULL,
    workspace_id text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: coordinators; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.coordinators (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    context text DEFAULT ''::text NOT NULL,
    conversation_task_id text,
    config_revision integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    policy_json text,
    policy_revision integer DEFAULT 0 NOT NULL,
    watch_scope text DEFAULT 'all'::text NOT NULL,
    project_scope text DEFAULT 'all'::text NOT NULL,
    include_no_repository integer DEFAULT 0 NOT NULL,
    autonomy_enabled integer DEFAULT 0 NOT NULL,
    cost_ceiling_subcents bigint,
    paused_at timestamp with time zone,
    paused_by text,
    task_agent_profile_id text DEFAULT ''::text NOT NULL,
    task_executor_profile_id text DEFAULT ''::text NOT NULL,
    shadow_dream_enabled integer DEFAULT 0 NOT NULL
);


--
-- Name: custom_prompts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.custom_prompts (
    id text NOT NULL,
    name text NOT NULL,
    content text NOT NULL,
    builtin integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    source_path text DEFAULT ''::text NOT NULL,
    alternate_content text DEFAULT ''::text NOT NULL,
    conflict integer DEFAULT 0 NOT NULL
);


--
-- Name: desktop_discovery_migration; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.desktop_discovery_migration (
    id integer NOT NULL,
    home_confirmation_required integer DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: desktop_discovery_roots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.desktop_discovery_roots (
    id text NOT NULL,
    path text NOT NULL,
    display_path text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'connected'::text NOT NULL,
    last_scan_at timestamp without time zone,
    last_failure_at timestamp without time zone,
    last_failure_code text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: dynamic_agent_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_agent_profiles (
    profile_id text NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    midturn_failover_enabled integer DEFAULT 0 NOT NULL,
    tiers_activation text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: dynamic_agent_routes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_agent_routes (
    dynamic_profile_id text NOT NULL,
    "position" integer NOT NULL,
    execution_profile_id text NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    rules_json text DEFAULT '{}'::text NOT NULL
);


--
-- Name: dynamic_installation_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_installation_keys (
    id integer NOT NULL,
    key_bytes bytea NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT dynamic_installation_keys_id_check CHECK ((id = 1))
);


--
-- Name: dynamic_resource_circuits; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_resource_circuits (
    resource_key text NOT NULL,
    state text NOT NULL,
    until_at timestamp without time zone,
    code text DEFAULT ''::text NOT NULL,
    probe_until timestamp without time zone,
    failure_count integer DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: dynamic_route_attempts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_route_attempts (
    id text NOT NULL,
    session_id text,
    logical_profile_id text NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    route_generation bigint NOT NULL,
    profile_version bigint NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    selection_ordinal bigint,
    route_id text,
    history_profile_id text,
    CONSTRAINT dynamic_route_attempts_owner CHECK ((((session_id IS NOT NULL) AND (route_id IS NULL)) OR ((session_id IS NULL) AND (route_id IS NOT NULL) AND (route_id <> ''::text))))
);


--
-- Name: dynamic_route_states; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.dynamic_route_states (
    session_id text,
    logical_profile_id text NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    route_generation bigint DEFAULT 0 NOT NULL,
    profile_version bigint DEFAULT 0 NOT NULL,
    state text DEFAULT 'selecting'::text NOT NULL,
    continuation_json text DEFAULT ''::text NOT NULL,
    policy_state_json text DEFAULT ''::text NOT NULL,
    legacy_active_backfill_applied integer DEFAULT 1 NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    route_id text,
    CONSTRAINT dynamic_route_states_owner CHECK ((((session_id IS NOT NULL) AND (route_id IS NULL)) OR ((session_id IS NULL) AND (route_id IS NOT NULL) AND (route_id <> ''::text))))
);


--
-- Name: editors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.editors (
    id text NOT NULL,
    type text NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    command text NOT NULL,
    scheme text NOT NULL,
    config text,
    installed integer DEFAULT 0 NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: environments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.environments (
    id text NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    is_system integer DEFAULT 0 NOT NULL,
    worktree_root text DEFAULT ''::text,
    image_tag text DEFAULT ''::text,
    dockerfile text DEFAULT ''::text,
    build_config text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    deleted_at timestamp without time zone
);


--
-- Name: exact_task_command_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.exact_task_command_operations (
    operation_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    payload_digest text NOT NULL,
    result_resource_version text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: executor_profiles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.executor_profiles (
    id text NOT NULL,
    executor_id text NOT NULL,
    name text NOT NULL,
    mcp_policy text DEFAULT ''::text,
    config text DEFAULT '{}'::text,
    prepare_script text DEFAULT ''::text,
    cleanup_script text DEFAULT ''::text,
    env_vars text DEFAULT '[]'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    owner_user_id text
);


--
-- Name: executor_reachability; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.executor_reachability (
    executor_id text NOT NULL,
    state text DEFAULT 'unknown'::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    message text DEFAULT ''::text NOT NULL,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    host text DEFAULT ''::text NOT NULL,
    checked_at timestamp without time zone,
    last_success_at timestamp without time zone,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: executors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.executors (
    id text NOT NULL,
    name text NOT NULL,
    type text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    is_system integer DEFAULT 0 NOT NULL,
    resumable integer DEFAULT 1 NOT NULL,
    config text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    deleted_at timestamp without time zone,
    owner_user_id text
);


--
-- Name: executors_running; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.executors_running (
    id text NOT NULL,
    session_id text NOT NULL,
    task_id text NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    executor_id text NOT NULL,
    runtime text DEFAULT ''::text,
    status text DEFAULT 'starting'::text NOT NULL,
    idle_suspension_state text DEFAULT ''::text NOT NULL,
    idle_suspension_policy_updated_at timestamp without time zone,
    resumable integer DEFAULT 0 NOT NULL,
    resume_token text DEFAULT ''::text,
    agent_execution_id text DEFAULT ''::text,
    container_id text DEFAULT ''::text,
    agentctl_url text DEFAULT ''::text,
    agentctl_port integer DEFAULT 0,
    pid integer DEFAULT 0,
    local_pid integer DEFAULT 0,
    worktree_id text DEFAULT ''::text,
    worktree_path text DEFAULT ''::text,
    worktree_branch text DEFAULT ''::text,
    last_seen_at timestamp without time zone,
    error_message text DEFAULT ''::text,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    last_message_uuid text DEFAULT ''::text
);


--
-- Name: github_action_presets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_action_presets (
    workspace_id text NOT NULL,
    pr_presets text DEFAULT '[]'::text NOT NULL,
    issue_presets text DEFAULT '[]'::text NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: github_app_import_preparations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_app_import_preparations (
    registration_id text NOT NULL,
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    public_base_url text NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    consumed_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    CONSTRAINT github_app_import_preparations_public_base_url_check CHECK ((public_base_url <> ''::text)),
    CONSTRAINT github_app_import_preparations_registration_id_check CHECK ((registration_id <> ''::text)),
    CONSTRAINT github_app_import_preparations_user_id_check CHECK ((user_id <> ''::text)),
    CONSTRAINT github_app_import_preparations_workspace_id_check CHECK ((workspace_id <> ''::text))
);


--
-- Name: github_app_registration_flows; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_app_registration_flows (
    state_hash text NOT NULL,
    registration_id text NOT NULL,
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    owner_type text NOT NULL,
    owner_login text NOT NULL,
    display_name text NOT NULL,
    visibility text NOT NULL,
    public_base_url text NOT NULL,
    manifest_revision integer NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    consumed_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    CONSTRAINT github_app_registration_flows_display_name_check CHECK ((display_name <> ''::text)),
    CONSTRAINT github_app_registration_flows_manifest_revision_check CHECK ((manifest_revision > 0)),
    CONSTRAINT github_app_registration_flows_owner_login_check CHECK ((owner_login <> ''::text)),
    CONSTRAINT github_app_registration_flows_owner_type_check CHECK ((owner_type = ANY (ARRAY['User'::text, 'Organization'::text]))),
    CONSTRAINT github_app_registration_flows_public_base_url_check CHECK ((public_base_url <> ''::text)),
    CONSTRAINT github_app_registration_flows_registration_id_check CHECK ((registration_id <> ''::text)),
    CONSTRAINT github_app_registration_flows_user_id_check CHECK ((user_id <> ''::text)),
    CONSTRAINT github_app_registration_flows_visibility_check CHECK ((visibility = ANY (ARRAY['private'::text, 'public'::text]))),
    CONSTRAINT github_app_registration_flows_workspace_id_check CHECK ((workspace_id <> ''::text))
);


--
-- Name: github_app_registrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_app_registrations (
    id text NOT NULL,
    source text NOT NULL,
    display_name text NOT NULL,
    github_host text NOT NULL,
    app_id bigint NOT NULL,
    client_id text NOT NULL,
    slug text NOT NULL,
    owner_login text NOT NULL,
    owner_type text NOT NULL,
    visibility text NOT NULL,
    public_base_url text NOT NULL,
    created_for_workspace_id text,
    credential_generation bigint NOT NULL,
    credential_secret_id text NOT NULL,
    status text NOT NULL,
    webhook_status text NOT NULL,
    last_webhook_at timestamp with time zone,
    last_error text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    CONSTRAINT github_app_registrations_app_id_check CHECK ((app_id > 0)),
    CONSTRAINT github_app_registrations_client_id_check CHECK ((client_id <> ''::text)),
    CONSTRAINT github_app_registrations_credential_generation_check CHECK ((credential_generation > 0)),
    CONSTRAINT github_app_registrations_credential_secret_id_check CHECK ((credential_secret_id <> ''::text)),
    CONSTRAINT github_app_registrations_display_name_check CHECK ((display_name <> ''::text)),
    CONSTRAINT github_app_registrations_github_host_check CHECK ((github_host <> ''::text)),
    CONSTRAINT github_app_registrations_id_check CHECK ((id <> ''::text)),
    CONSTRAINT github_app_registrations_owner_login_check CHECK ((owner_login <> ''::text)),
    CONSTRAINT github_app_registrations_owner_type_check CHECK ((owner_type = ANY (ARRAY['User'::text, 'Organization'::text]))),
    CONSTRAINT github_app_registrations_public_base_url_check CHECK ((public_base_url <> ''::text)),
    CONSTRAINT github_app_registrations_slug_check CHECK ((slug <> ''::text)),
    CONSTRAINT github_app_registrations_source_check CHECK ((source = ANY (ARRAY['managed'::text, 'imported'::text]))),
    CONSTRAINT github_app_registrations_status_check CHECK ((status = ANY (ARRAY['active'::text, 'invalid'::text]))),
    CONSTRAINT github_app_registrations_visibility_check CHECK ((visibility = ANY (ARRAY['private'::text, 'public'::text]))),
    CONSTRAINT github_app_registrations_webhook_status_check CHECK ((webhook_status = ANY (ARRAY['unverified'::text, 'verified'::text, 'failing'::text])))
);


--
-- Name: github_auth_flows; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_auth_flows (
    state_hash text NOT NULL,
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    app_registration_id text NOT NULL,
    kind text NOT NULL,
    pkce_verifier text DEFAULT ''::text NOT NULL,
    expected_workspace_source text DEFAULT ''::text NOT NULL,
    expected_workspace_generation bigint DEFAULT 0 NOT NULL,
    expected_installation_id bigint,
    expected_workspace_app_registration_id text,
    expected_personal_generation bigint DEFAULT 0 NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    consumed_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    team_managed boolean DEFAULT false NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    oauth_policy text DEFAULT 'pkce_s256'::text NOT NULL,
    redirect_uri text DEFAULT ''::text NOT NULL,
    app_credential_generation integer DEFAULT 0 NOT NULL,
    CONSTRAINT github_auth_flows_kind_check CHECK ((kind = ANY (ARRAY['app_installation'::text, 'personal'::text])))
);


--
-- Name: github_fork_ci_approval_claims; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_fork_ci_approval_claims (
    workspace_id text NOT NULL,
    owner text NOT NULL,
    repo text NOT NULL,
    run_id bigint NOT NULL,
    run_attempt integer NOT NULL,
    head_sha text DEFAULT ''::text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    pr_number integer DEFAULT 0 NOT NULL,
    state text DEFAULT 'claimed'::text NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: github_issue_watch_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_issue_watch_tasks (
    id text NOT NULL,
    issue_watch_id text NOT NULL,
    repo_owner text DEFAULT ''::text NOT NULL,
    repo_name text DEFAULT ''::text NOT NULL,
    issue_number integer NOT NULL,
    issue_url text NOT NULL,
    task_id text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL
);


--
-- Name: github_issue_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_issue_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    repos text DEFAULT '[]'::text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    prompt text DEFAULT ''::text,
    labels text DEFAULT '[]'::text NOT NULL,
    custom_query text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true,
    poll_interval_seconds integer DEFAULT 300,
    cleanup_policy text DEFAULT 'auto'::text NOT NULL,
    last_polled_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: github_pr_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_pr_watches (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    owner text NOT NULL,
    repo text NOT NULL,
    pr_number integer NOT NULL,
    branch text NOT NULL,
    last_checked_at timestamp with time zone,
    last_comment_at timestamp with time zone,
    last_check_status text DEFAULT ''::text,
    last_review_state text DEFAULT ''::text,
    retired_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL
);


--
-- Name: github_review_pr_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_review_pr_tasks (
    id text NOT NULL,
    review_watch_id text NOT NULL,
    repo_owner text DEFAULT ''::text NOT NULL,
    repo_name text DEFAULT ''::text NOT NULL,
    pr_number integer NOT NULL,
    pr_url text NOT NULL,
    task_id text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL
);


--
-- Name: github_review_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_review_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    repos text DEFAULT '[]'::text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    prompt text DEFAULT ''::text,
    review_scope text DEFAULT 'user_and_teams'::text NOT NULL,
    custom_query text DEFAULT ''::text NOT NULL,
    target_login text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true,
    poll_interval_seconds integer DEFAULT 300,
    cleanup_policy text DEFAULT 'auto'::text NOT NULL,
    last_polled_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: github_task_ci_options; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_task_ci_options (
    task_id text NOT NULL,
    auto_fix_enabled boolean DEFAULT false NOT NULL,
    auto_merge_enabled boolean DEFAULT false NOT NULL,
    auto_fix_prompt_override text,
    prompt_on_review_requested boolean DEFAULT false NOT NULL,
    prompt_on_merged boolean DEFAULT false NOT NULL,
    prompt_on_closed boolean DEFAULT false NOT NULL,
    review_reviewer_login text DEFAULT ''::text NOT NULL,
    review_prompt_override text,
    merged_prompt_override text,
    closed_prompt_override text,
    pr_scope_migrated_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: github_task_ci_pr_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_task_ci_pr_state (
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    pr_number integer NOT NULL,
    last_fix_signature text DEFAULT ''::text NOT NULL,
    last_fix_checkpoint_json text DEFAULT ''::text NOT NULL,
    last_fix_enqueued_at timestamp with time zone,
    last_fix_session_id text,
    auto_fix_round_count integer DEFAULT 0 NOT NULL,
    auto_fix_exhausted_at timestamp with time zone,
    last_merge_signature text DEFAULT ''::text NOT NULL,
    last_merge_attempt_at timestamp with time zone,
    last_merge_result text DEFAULT ''::text NOT NULL,
    merge_retry_pending boolean DEFAULT false NOT NULL,
    last_queue_attempt_head_sha text DEFAULT ''::text NOT NULL,
    last_queue_fix_event_id text DEFAULT ''::text NOT NULL,
    last_queue_removal_cause text DEFAULT ''::text NOT NULL,
    review_request_initialized boolean DEFAULT false NOT NULL,
    last_review_requested boolean DEFAULT false NOT NULL,
    last_observed_pr_state text DEFAULT ''::text NOT NULL,
    last_lifecycle_event text DEFAULT ''::text NOT NULL,
    last_lifecycle_prompt_at timestamp with time zone,
    last_lifecycle_session_id text,
    last_error text,
    last_error_kind text DEFAULT ''::text NOT NULL,
    fork_ci_approval_run_id bigint DEFAULT 0 NOT NULL,
    fork_ci_approval_run_attempt integer DEFAULT 0 NOT NULL,
    fork_ci_approval_head_sha text DEFAULT ''::text NOT NULL,
    fork_ci_approval_error_code text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_state text DEFAULT 'acknowledged'::text NOT NULL,
    auto_fix_attempt_queue_entry_id text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_session_id text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_turn_id text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_signature text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_provider_generation text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_outcome text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_summary text DEFAULT ''::text NOT NULL,
    auto_fix_attempt_started_at timestamp with time zone,
    auto_fix_attempt_outcome_at timestamp with time zone,
    auto_fix_attempt_progress_deadline timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: github_task_pr_automation_options; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_task_pr_automation_options (
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    pr_number integer NOT NULL,
    auto_fix_enabled boolean DEFAULT false NOT NULL,
    auto_merge_enabled boolean DEFAULT false NOT NULL,
    prompt_on_review_requested boolean DEFAULT false NOT NULL,
    prompt_on_merged boolean DEFAULT false NOT NULL,
    prompt_on_closed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: github_task_prs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_task_prs (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    owner text NOT NULL,
    repo text NOT NULL,
    pr_number integer NOT NULL,
    pr_url text NOT NULL,
    pr_title text NOT NULL,
    head_branch text NOT NULL,
    base_branch text NOT NULL,
    head_sha text DEFAULT ''::text NOT NULL,
    author_login text NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    review_state text DEFAULT ''::text NOT NULL,
    checks_state text DEFAULT ''::text NOT NULL,
    mergeable_state text DEFAULT ''::text NOT NULL,
    has_merge_conflicts boolean,
    merge_queue_state text DEFAULT ''::text NOT NULL,
    merge_queue_position integer,
    merge_queue_entry_id text DEFAULT ''::text NOT NULL,
    merge_queue_entry_head_sha text DEFAULT ''::text NOT NULL,
    merge_queue_estimated_time_to_merge_seconds integer,
    merge_queue_last_removal_id text DEFAULT ''::text NOT NULL,
    merge_queue_last_removed_at timestamp with time zone,
    merge_queue_last_removal_reason text DEFAULT ''::text NOT NULL,
    merge_queue_last_removal_before_sha text DEFAULT ''::text NOT NULL,
    review_count integer DEFAULT 0,
    pending_review_count integer DEFAULT 0,
    required_reviews integer,
    comment_count integer DEFAULT 0,
    unresolved_review_threads integer DEFAULT 0,
    checks_total integer DEFAULT 0,
    checks_passing integer DEFAULT 0,
    additions integer DEFAULT 0,
    deletions integer DEFAULT 0,
    created_at timestamp with time zone NOT NULL,
    merged_at timestamp with time zone,
    closed_at timestamp with time zone,
    last_synced_at timestamp with time zone,
    detached_at timestamp with time zone,
    updated_at timestamp with time zone NOT NULL,
    is_draft boolean,
    changed_files integer,
    merged_by_login text,
    closed_by_login text,
    auto_merge_observed_at timestamp with time zone,
    source text DEFAULT ''::text NOT NULL,
    workflow_attention text DEFAULT ''::text NOT NULL,
    inbox_evidence text DEFAULT ''::text NOT NULL,
    check_summary text DEFAULT ''::text NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL
);


--
-- Name: github_user_connection_versions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_user_connection_versions (
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    credential_generation bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    CONSTRAINT github_user_connection_versions_credential_generation_check CHECK ((credential_generation >= 0))
);


--
-- Name: github_user_connections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_user_connections (
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    app_registration_id text NOT NULL,
    github_user_id bigint NOT NULL,
    login text NOT NULL,
    status text NOT NULL,
    access_expires_at timestamp with time zone NOT NULL,
    refresh_expires_at timestamp with time zone,
    credential_generation bigint DEFAULT 1 NOT NULL,
    last_error text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    CONSTRAINT github_user_connections_credential_generation_check CHECK ((credential_generation > 0)),
    CONSTRAINT github_user_connections_github_user_id_check CHECK ((github_user_id > 0)),
    CONSTRAINT github_user_connections_login_check CHECK ((login <> ''::text)),
    CONSTRAINT github_user_connections_status_check CHECK ((status = ANY (ARRAY['active'::text, 'invalid'::text, 'revoked'::text])))
);


--
-- Name: github_webhook_deliveries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_webhook_deliveries (
    app_registration_id text NOT NULL,
    delivery_id text NOT NULL,
    event text NOT NULL,
    status text NOT NULL,
    result text DEFAULT ''::text NOT NULL,
    received_at timestamp with time zone NOT NULL,
    processed_at timestamp with time zone,
    CONSTRAINT github_webhook_deliveries_status_check CHECK ((status = ANY (ARRAY['received'::text, 'processed'::text, 'ignored'::text, 'failed'::text])))
);


--
-- Name: github_workspace_connections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_workspace_connections (
    workspace_id text NOT NULL,
    source text NOT NULL,
    github_host text NOT NULL,
    login text,
    installation_id bigint,
    installation_account_login text,
    installation_account_type text,
    app_registration_id text,
    status text NOT NULL,
    credential_generation bigint DEFAULT 1 NOT NULL,
    last_error text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    team_managed boolean DEFAULT false NOT NULL,
    CONSTRAINT github_workspace_connections_check CHECK ((((source = 'legacy_shared'::text) AND (login IS NULL) AND (installation_id IS NULL) AND (app_registration_id IS NULL)) OR ((source = ANY (ARRAY['pat'::text, 'gh_cli'::text])) AND (login IS NOT NULL) AND (login <> ''::text) AND (installation_id IS NULL) AND (app_registration_id IS NULL)) OR ((source = 'github_app_installation'::text) AND (installation_id IS NOT NULL) AND (installation_id > 0) AND (installation_account_login IS NOT NULL) AND (installation_account_login <> ''::text) AND (installation_account_type IS NOT NULL) AND (app_registration_id IS NOT NULL)))),
    CONSTRAINT github_workspace_connections_credential_generation_check CHECK ((credential_generation > 0)),
    CONSTRAINT github_workspace_connections_github_host_check CHECK ((github_host <> ''::text)),
    CONSTRAINT github_workspace_connections_installation_account_type_check CHECK (((installation_account_type IS NULL) OR (installation_account_type = ANY (ARRAY['User'::text, 'Organization'::text])))),
    CONSTRAINT github_workspace_connections_source_check CHECK ((source = ANY (ARRAY['legacy_shared'::text, 'pat'::text, 'gh_cli'::text, 'github_app_installation'::text]))),
    CONSTRAINT github_workspace_connections_status_check CHECK ((status = ANY (ARRAY['active'::text, 'invalid'::text, 'suspended'::text, 'revoked'::text])))
);


--
-- Name: github_workspace_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.github_workspace_settings (
    workspace_id text NOT NULL,
    task_git_credentials_mode text DEFAULT 'managed'::text NOT NULL,
    repo_scope_mode text DEFAULT 'all'::text NOT NULL,
    repo_scope_orgs text DEFAULT '[]'::text NOT NULL,
    repo_scope_repos text DEFAULT '[]'::text NOT NULL,
    saved_presets text DEFAULT '[]'::text NOT NULL,
    default_query_presets text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL
);


--
-- Name: gitlab_action_presets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_action_presets (
    workspace_id text NOT NULL,
    mr_presets text DEFAULT '[]'::text NOT NULL,
    issue_presets text DEFAULT '[]'::text NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_configs (
    workspace_id text NOT NULL,
    host text NOT NULL,
    auth_method text NOT NULL,
    username text DEFAULT ''::text NOT NULL,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_checked_at timestamp with time zone,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    team_managed boolean DEFAULT false NOT NULL
);


--
-- Name: gitlab_issue_watch_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_issue_watch_tasks (
    id text NOT NULL,
    issue_watch_id text NOT NULL,
    project_path text DEFAULT ''::text NOT NULL,
    issue_iid integer NOT NULL,
    issue_url text NOT NULL,
    task_id text NOT NULL,
    generation integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_issue_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_issue_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    projects text DEFAULT '[]'::text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    prompt text DEFAULT ''::text,
    repository_id text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    labels text DEFAULT '[]'::text NOT NULL,
    custom_query text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true,
    poll_interval_seconds integer DEFAULT 300,
    cleanup_policy text DEFAULT 'auto'::text NOT NULL,
    max_inflight_tasks integer,
    generation integer DEFAULT 1 NOT NULL,
    deleting boolean DEFAULT false NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    last_polled_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: gitlab_mention_scopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_mention_scopes (
    workspace_id text NOT NULL,
    host text NOT NULL,
    projects_json text DEFAULT '[]'::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_mr_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_mr_watches (
    id text NOT NULL,
    session_id text NOT NULL,
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    project_path text NOT NULL,
    mr_iid integer NOT NULL,
    branch text NOT NULL,
    last_checked_at timestamp with time zone,
    last_note_at timestamp with time zone,
    last_pipeline_state text DEFAULT ''::text,
    last_approval_state text DEFAULT ''::text,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_review_mr_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_review_mr_tasks (
    id text NOT NULL,
    review_watch_id text NOT NULL,
    project_path text DEFAULT ''::text NOT NULL,
    mr_iid integer NOT NULL,
    mr_url text NOT NULL,
    task_id text NOT NULL,
    generation integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_review_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_review_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    projects text DEFAULT '[]'::text NOT NULL,
    agent_profile_id text NOT NULL,
    executor_profile_id text NOT NULL,
    prompt text DEFAULT ''::text,
    repository_id text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    review_scope text DEFAULT 'user_and_teams'::text NOT NULL,
    custom_query text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true,
    poll_interval_seconds integer DEFAULT 300,
    cleanup_policy text DEFAULT 'auto'::text NOT NULL,
    max_inflight_tasks integer,
    generation integer DEFAULT 1 NOT NULL,
    deleting boolean DEFAULT false NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    last_polled_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: gitlab_task_mr_automation_options; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_task_mr_automation_options (
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    project_path text NOT NULL,
    mr_iid integer NOT NULL,
    auto_fix_enabled boolean DEFAULT false NOT NULL,
    auto_merge_enabled boolean DEFAULT false NOT NULL,
    prompt_on_review_requested boolean DEFAULT false NOT NULL,
    prompt_on_merged boolean DEFAULT false NOT NULL,
    prompt_on_closed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_task_mr_options; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_task_mr_options (
    task_id text NOT NULL,
    auto_fix_enabled boolean DEFAULT false NOT NULL,
    auto_merge_enabled boolean DEFAULT false NOT NULL,
    auto_fix_prompt_override text,
    prompt_on_review_requested boolean DEFAULT false NOT NULL,
    prompt_on_merged boolean DEFAULT false NOT NULL,
    prompt_on_closed boolean DEFAULT false NOT NULL,
    review_reviewer_username text DEFAULT ''::text NOT NULL,
    automation_revision integer DEFAULT 0 NOT NULL,
    mr_scope_migrated_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_task_mr_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_task_mr_state (
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    project_path text NOT NULL,
    mr_iid integer NOT NULL,
    review_request_initialized boolean DEFAULT false NOT NULL,
    last_review_requested boolean DEFAULT false NOT NULL,
    last_observed_state text DEFAULT ''::text NOT NULL,
    last_lifecycle_event text DEFAULT ''::text NOT NULL,
    last_lifecycle_prompt_at timestamp with time zone,
    last_lifecycle_session_id text,
    last_error text,
    last_sync_error text,
    last_fix_signature text DEFAULT ''::text NOT NULL,
    last_fix_checkpoint_json text DEFAULT ''::text NOT NULL,
    last_fix_enqueued_at timestamp with time zone,
    last_fix_session_id text,
    auto_fix_round_count integer DEFAULT 0 NOT NULL,
    auto_fix_exhausted_at timestamp with time zone,
    last_merge_signature text DEFAULT ''::text NOT NULL,
    last_merge_attempt_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: gitlab_task_mrs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.gitlab_task_mrs (
    id text NOT NULL,
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    host text DEFAULT ''::text NOT NULL,
    project_path text NOT NULL,
    mr_iid integer NOT NULL,
    mr_url text NOT NULL,
    mr_title text NOT NULL,
    head_branch text NOT NULL,
    head_sha text DEFAULT ''::text NOT NULL,
    base_branch text NOT NULL,
    base_sha text DEFAULT ''::text NOT NULL,
    author_username text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'open'::text NOT NULL,
    approval_state text DEFAULT ''::text NOT NULL,
    pipeline_state text DEFAULT ''::text NOT NULL,
    merge_status text DEFAULT ''::text NOT NULL,
    draft integer DEFAULT 0 NOT NULL,
    approval_count integer DEFAULT 0,
    required_approvals integer DEFAULT 0,
    pipeline_jobs_total integer DEFAULT 0,
    pipeline_jobs_pass integer DEFAULT 0,
    detailed_merge_status text DEFAULT ''::text NOT NULL,
    reviewer_count integer DEFAULT 0 NOT NULL,
    unapproved_reviewers integer DEFAULT 0 NOT NULL,
    unresolved_discussions integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL,
    merged_at timestamp with time zone,
    closed_at timestamp with time zone,
    last_synced_at timestamp with time zone,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: harness_native_session_rebinds; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.harness_native_session_rebinds (
    id text NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    generation bigint NOT NULL,
    previous_native_session_id text NOT NULL,
    native_session_id text NOT NULL,
    execution_id text NOT NULL,
    rebound_at timestamp without time zone NOT NULL
);


--
-- Name: harness_session_generations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.harness_session_generations (
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    generation bigint NOT NULL,
    predecessor_generation bigint DEFAULT 0 NOT NULL,
    native_session_id text NOT NULL,
    agent_type text DEFAULT ''::text NOT NULL,
    adapter_version text DEFAULT ''::text NOT NULL,
    original_workspace text DEFAULT ''::text NOT NULL,
    current_workspace text DEFAULT ''::text NOT NULL,
    native_state_reference text DEFAULT ''::text NOT NULL,
    history_continuation_snapshot_id text DEFAULT ''::text NOT NULL,
    creation_reason text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    committed_at timestamp without time zone NOT NULL
);


--
-- Name: jira_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.jira_configs (
    workspace_id text NOT NULL,
    site_url text NOT NULL,
    email text DEFAULT ''::text NOT NULL,
    auth_method text NOT NULL,
    instance_type text DEFAULT 'cloud'::text NOT NULL,
    default_project_key text DEFAULT ''::text NOT NULL,
    last_checked_at timestamp with time zone,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    client_id text DEFAULT ''::text NOT NULL,
    cloud_id text DEFAULT ''::text NOT NULL,
    token_expires_at timestamp with time zone,
    team_managed boolean DEFAULT false NOT NULL
);


--
-- Name: jira_issue_watch_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.jira_issue_watch_tasks (
    id text NOT NULL,
    issue_watch_id text NOT NULL,
    issue_key text NOT NULL,
    issue_url text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: jira_issue_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.jira_issue_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    jql text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    executor_profile_id text DEFAULT ''::text NOT NULL,
    prompt text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    poll_interval_seconds integer DEFAULT 300 NOT NULL,
    max_inflight_tasks integer DEFAULT 5,
    last_polled_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: kandev_meta; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.kandev_meta (
    key text NOT NULL,
    value text DEFAULT ''::text NOT NULL
);


--
-- Name: linear_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.linear_configs (
    workspace_id text NOT NULL,
    auth_method text NOT NULL,
    default_team_key text DEFAULT ''::text NOT NULL,
    org_slug text DEFAULT ''::text NOT NULL,
    last_checked_at timestamp with time zone,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    team_managed boolean DEFAULT false NOT NULL
);


--
-- Name: linear_issue_watch_pending_issues; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.linear_issue_watch_pending_issues (
    issue_watch_id text NOT NULL,
    issue_id text NOT NULL
);


--
-- Name: linear_issue_watch_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.linear_issue_watch_tasks (
    id text NOT NULL,
    issue_watch_id text NOT NULL,
    issue_identifier text NOT NULL,
    issue_url text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: linear_issue_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.linear_issue_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    filter_json text DEFAULT '{}'::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    executor_profile_id text DEFAULT ''::text NOT NULL,
    prompt text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    poll_interval_seconds integer DEFAULT 300 NOT NULL,
    max_inflight_tasks integer DEFAULT 5,
    sort_by text DEFAULT ''::text NOT NULL,
    last_polled_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    poll_revision bigint DEFAULT 1 NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: llm_proxy_secret_handles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.llm_proxy_secret_handles (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    route_id text NOT NULL,
    auth_kind text NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL,
    encrypted_value bytea NOT NULL,
    nonce bytea NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: mcp_legacy_import_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_legacy_import_state (
    workspace_id text NOT NULL,
    profile_id text NOT NULL,
    status text NOT NULL,
    failure_code text DEFAULT ''::text NOT NULL,
    failure_reason text DEFAULT ''::text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: mcp_registry_entries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_registry_entries (
    identity text NOT NULL,
    name text NOT NULL,
    version text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    status_message text DEFAULT ''::text NOT NULL,
    payload_json text NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    synced_at timestamp without time zone NOT NULL
);


--
-- Name: mcp_registry_sync_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_registry_sync_state (
    id integer NOT NULL,
    last_successful_at timestamp without time zone,
    last_attempt_at timestamp without time zone,
    updated_since timestamp without time zone,
    degraded integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL
);


--
-- Name: mcp_server_definitions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_server_definitions (
    id text NOT NULL,
    workspace_id text NOT NULL,
    runtime_name text NOT NULL,
    normalized_runtime_name text NOT NULL,
    display_name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    execution_mode text NOT NULL,
    transport text NOT NULL,
    configuration_json text DEFAULT '{}'::text NOT NULL,
    secret_bindings_json text DEFAULT '[]'::text NOT NULL,
    source text NOT NULL,
    source_identity text DEFAULT ''::text NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    team_managed integer DEFAULT 0 NOT NULL
);


--
-- Name: mcp_task_session_apply_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mcp_task_session_apply_state (
    task_session_id text NOT NULL,
    desired_revision integer DEFAULT 0 NOT NULL,
    applied_revision integer DEFAULT 0 NOT NULL,
    apply_state text DEFAULT ''::text NOT NULL,
    failure_code text DEFAULT ''::text NOT NULL,
    failure_summary text DEFAULT ''::text NOT NULL,
    attachment_attempt_id text DEFAULT ''::text NOT NULL,
    accepted_setup_json text,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: notification_deliveries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_deliveries (
    id text NOT NULL,
    user_id text NOT NULL,
    provider_id text NOT NULL,
    event_type text NOT NULL,
    task_session_id text NOT NULL,
    occurrence_id text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: notification_formatter_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_formatter_bindings (
    provider_id text NOT NULL,
    provider_type text NOT NULL,
    plugin_id text NOT NULL,
    installation_id text NOT NULL,
    formatter_key text NOT NULL,
    configuration_revision text NOT NULL,
    digest text NOT NULL,
    revision text NOT NULL
);


--
-- Name: notification_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_migrations (
    name text NOT NULL,
    completed_at timestamp without time zone NOT NULL
);


--
-- Name: notification_providers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_providers (
    id text NOT NULL,
    user_id text NOT NULL,
    name text NOT NULL,
    type text NOT NULL,
    config text DEFAULT '{}'::text,
    enabled integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: notification_subscriptions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_subscriptions (
    id text NOT NULL,
    user_id text NOT NULL,
    provider_id text NOT NULL,
    event_type text NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_activity_log; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_activity_log (
    id text NOT NULL,
    workspace_id text NOT NULL,
    actor_type text NOT NULL,
    actor_id text NOT NULL,
    action text NOT NULL,
    target_type text DEFAULT ''::text,
    target_id text DEFAULT ''::text,
    details text DEFAULT '{}'::text,
    run_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: office_agent_chat_deliveries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_chat_deliveries (
    comment_id text NOT NULL
);


--
-- Name: office_agent_chat_handoffs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_chat_handoffs (
    comment_id text NOT NULL,
    source_run_id text NOT NULL,
    chat_id text NOT NULL,
    project_id text NOT NULL,
    worker_id text NOT NULL,
    queued boolean DEFAULT false NOT NULL
);


--
-- Name: office_agent_chat_message_projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_chat_message_projects (
    comment_id text NOT NULL,
    project_id text NOT NULL
);


--
-- Name: office_agent_chat_project_access; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_chat_project_access (
    project_id text NOT NULL,
    agent_profile_id text NOT NULL
);


--
-- Name: office_agent_chats; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_chats (
    workspace_id text NOT NULL,
    agent_profile_id text NOT NULL,
    task_id text NOT NULL
);


--
-- Name: office_agent_instructions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_instructions (
    id text NOT NULL,
    agent_profile_id text NOT NULL,
    filename text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    is_entry integer DEFAULT 0,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP
);


--
-- Name: office_agent_memory; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_memory (
    id text NOT NULL,
    agent_profile_id text NOT NULL,
    layer text NOT NULL,
    key text NOT NULL,
    content text DEFAULT ''::text,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_agent_pause_recoveries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_pause_recoveries (
    agent_id text NOT NULL,
    task_id text NOT NULL,
    failed_run_id text NOT NULL,
    captured_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_agent_runtime; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_agent_runtime (
    agent_id text NOT NULL,
    status text DEFAULT 'idle'::text NOT NULL,
    pause_reason text DEFAULT ''::text,
    last_run_finished_at timestamp without time zone,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP
);


--
-- Name: office_approvals; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_approvals (
    id text NOT NULL,
    workspace_id text NOT NULL,
    type text NOT NULL,
    requested_by_agent_profile_id text DEFAULT ''::text,
    status text DEFAULT 'pending'::text NOT NULL,
    payload text DEFAULT '{}'::text,
    decision_note text DEFAULT ''::text,
    decided_by text DEFAULT ''::text,
    decided_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_budget_claims; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_budget_claims (
    policy_id text NOT NULL,
    period_key text NOT NULL,
    level text NOT NULL,
    revision integer NOT NULL,
    claimed_at timestamp without time zone NOT NULL
);


--
-- Name: office_budget_default_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_budget_default_settings (
    workspace_id text NOT NULL,
    limit_subcents integer NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_budget_policies; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_budget_policies (
    id text NOT NULL,
    workspace_id text NOT NULL,
    scope_type text NOT NULL,
    scope_id text NOT NULL,
    limit_subcents integer NOT NULL,
    period text NOT NULL,
    alert_threshold_pct integer DEFAULT 80,
    action_on_exceed text DEFAULT 'notify_only'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    revision integer DEFAULT 1 NOT NULL
);


--
-- Name: office_causation_refusal; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_causation_refusal (
    id text NOT NULL,
    workspace_id text NOT NULL,
    gate text NOT NULL,
    agent_profile_id text NOT NULL,
    causation_id text DEFAULT ''::text NOT NULL,
    causation_depth integer DEFAULT 0 NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    refused_at timestamp without time zone NOT NULL
);


--
-- Name: office_channels; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_channels (
    id text NOT NULL,
    workspace_id text NOT NULL,
    agent_profile_id text NOT NULL,
    platform text NOT NULL,
    config text DEFAULT '{}'::text,
    webhook_secret text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'active'::text,
    task_id text DEFAULT ''::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_config_sync_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_config_sync_configs (
    workspace_id text NOT NULL,
    provider text DEFAULT 'github'::text NOT NULL,
    repo_owner text DEFAULT ''::text NOT NULL,
    repo_name text DEFAULT ''::text NOT NULL,
    project_path text DEFAULT ''::text NOT NULL,
    branch text DEFAULT 'main'::text NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    interval_seconds integer DEFAULT 300 NOT NULL,
    poll_enabled integer DEFAULT 1 NOT NULL,
    last_synced_at timestamp without time zone,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_warnings text DEFAULT '[]'::text NOT NULL,
    last_hash text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_config_sync_manifest; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_config_sync_manifest (
    workspace_id text NOT NULL,
    kind text NOT NULL,
    entity_key text NOT NULL,
    entity_id text NOT NULL,
    source_path text DEFAULT ''::text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_cost_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_cost_events (
    id text NOT NULL,
    session_id text DEFAULT ''::text,
    task_id text DEFAULT ''::text,
    agent_profile_id text DEFAULT ''::text,
    project_id text DEFAULT ''::text,
    model text DEFAULT ''::text,
    provider text DEFAULT ''::text,
    tokens_in integer DEFAULT 0,
    tokens_cached_in integer DEFAULT 0,
    tokens_cached_read integer,
    tokens_cached_write integer,
    tokens_out integer DEFAULT 0,
    cost_subcents integer DEFAULT 0 NOT NULL,
    estimated integer DEFAULT 0 NOT NULL,
    turn_id text,
    usage_event_id text,
    cost_source text,
    rate_input_per_million integer,
    rate_cached_read_per_million integer,
    rate_cached_write_per_million integer,
    rate_output_per_million integer,
    pricing_catalog_version text,
    cost_contract_version integer,
    occurred_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: office_deferred_assignments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_deferred_assignments (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    agent_profile_id text NOT NULL,
    assignment_generation integer DEFAULT 0 NOT NULL,
    pause_id text DEFAULT ''::text NOT NULL,
    actor_type text DEFAULT ''::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    resolved_at timestamp without time zone,
    outcome text DEFAULT ''::text NOT NULL
);


--
-- Name: office_gate_failure_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_gate_failure_state (
    workspace_id text NOT NULL,
    gate text NOT NULL,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    last_escalation_at timestamp without time zone,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_handoff_completion_outbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_handoff_completion_outbox (
    completion_key text NOT NULL,
    comment_id text DEFAULT ''::text NOT NULL,
    source_task_id text NOT NULL,
    source_workspace_id text NOT NULL,
    source_session_id text NOT NULL,
    source_agent_profile_id text NOT NULL,
    source_assignee_agent_profile_id text DEFAULT ''::text NOT NULL,
    delivery_task_id text NOT NULL,
    delivery_workspace_id text NOT NULL,
    delivery_title text NOT NULL,
    delivery_state text NOT NULL,
    comment_event_pending boolean DEFAULT false NOT NULL,
    wake_pending boolean DEFAULT false NOT NULL,
    created_at timestamp without time zone NOT NULL,
    last_attempt_at timestamp without time zone NOT NULL
);


--
-- Name: office_inbox_dismissals; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_inbox_dismissals (
    user_id text NOT NULL,
    item_kind text NOT NULL,
    item_id text NOT NULL,
    dismissed_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_labels; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_labels (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    color text DEFAULT '#6b7280'::text NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_launch_ledger; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_launch_ledger (
    id text NOT NULL,
    run_id text NOT NULL,
    workspace_id text NOT NULL,
    causation_id text DEFAULT ''::text NOT NULL,
    routine_id text DEFAULT ''::text NOT NULL,
    human_rooted integer DEFAULT 0 NOT NULL,
    claimed_at timestamp without time zone NOT NULL
);


--
-- Name: office_onboarding; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_onboarding (
    workspace_id text NOT NULL,
    completed integer DEFAULT 0 NOT NULL,
    ceo_agent_id text DEFAULT ''::text,
    first_task_id text DEFAULT ''::text,
    completed_at timestamp without time zone,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP
);


--
-- Name: office_projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_projects (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text,
    status text DEFAULT 'active'::text NOT NULL,
    lead_agent_profile_id text DEFAULT ''::text,
    color text DEFAULT ''::text,
    budget_cents integer DEFAULT 0,
    repositories text DEFAULT '[]'::text,
    executor_config text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_provider_health; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_provider_health (
    workspace_id text NOT NULL,
    provider_id text NOT NULL,
    scope text NOT NULL,
    scope_value text NOT NULL,
    state text NOT NULL,
    error_code text,
    retry_at timestamp without time zone,
    backoff_step integer DEFAULT 0 NOT NULL,
    last_failure timestamp without time zone,
    last_success timestamp without time zone,
    raw_excerpt text,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_routine_runs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_routine_runs (
    id text NOT NULL,
    routine_id text NOT NULL,
    trigger_id text DEFAULT ''::text,
    source text NOT NULL,
    status text DEFAULT 'received'::text NOT NULL,
    trigger_payload text DEFAULT '{}'::text,
    linked_task_id text DEFAULT ''::text,
    coalesced_into_run_id text DEFAULT ''::text,
    dispatch_fingerprint text DEFAULT ''::text,
    catch_up_missed_ticks integer,
    catch_up_first_missed_at timestamp without time zone,
    catch_up_truncated integer DEFAULT 0 NOT NULL,
    started_at timestamp without time zone,
    completed_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    skip_reason text DEFAULT ''::text NOT NULL,
    pause_id text DEFAULT ''::text NOT NULL,
    causation_id text DEFAULT ''::text NOT NULL
);


--
-- Name: office_routine_triggers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_routine_triggers (
    id text NOT NULL,
    routine_id text NOT NULL,
    kind text NOT NULL,
    cron_expression text DEFAULT ''::text,
    timezone text DEFAULT 'UTC'::text,
    public_id text DEFAULT ''::text,
    signing_mode text DEFAULT ''::text,
    secret text DEFAULT ''::text,
    next_run_at timestamp without time zone,
    last_fired_at timestamp without time zone,
    enabled integer DEFAULT 1,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_routines; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_routines (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text,
    task_template text DEFAULT '{}'::text NOT NULL,
    assignee_agent_profile_id text DEFAULT ''::text,
    status text DEFAULT 'active'::text NOT NULL,
    concurrency_policy text DEFAULT 'skip_if_active'::text,
    catch_up_policy text DEFAULT 'summarize_missed'::text NOT NULL,
    catch_up_max integer DEFAULT 25 NOT NULL,
    variables text DEFAULT '{}'::text,
    last_run_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_run_route_attempts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_run_route_attempts (
    run_id text NOT NULL,
    seq integer NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    provider_id text NOT NULL,
    model text NOT NULL,
    tier text NOT NULL,
    tier_source text DEFAULT ''::text NOT NULL,
    outcome text NOT NULL,
    error_code text,
    error_confidence text,
    adapter_phase text,
    classifier_rule text,
    exit_code integer,
    raw_excerpt text,
    reset_hint timestamp without time zone,
    started_at timestamp without time zone NOT NULL,
    finished_at timestamp without time zone
);


--
-- Name: office_run_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_run_sessions (
    id text NOT NULL,
    workspace_id text NOT NULL,
    agent_profile_id text NOT NULL,
    run_id text NOT NULL,
    attempt integer NOT NULL,
    state text NOT NULL,
    execution_id text DEFAULT ''::text NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    adapter text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    acp_session_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    started_at timestamp without time zone,
    finished_at timestamp without time zone,
    cancel_requested_at timestamp without time zone,
    error_message text DEFAULT ''::text NOT NULL,
    version integer DEFAULT 1 NOT NULL
);


--
-- Name: office_run_skills; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_run_skills (
    run_id text NOT NULL,
    skill_id text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    slug text DEFAULT ''::text NOT NULL,
    label_source text DEFAULT ''::text NOT NULL,
    version text NOT NULL,
    content_hash text NOT NULL,
    materialized_path text NOT NULL
);


--
-- Name: office_skills; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_skills (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    slug text NOT NULL,
    description text DEFAULT ''::text,
    source_type text DEFAULT 'inline'::text NOT NULL,
    source_locator text DEFAULT ''::text,
    content text DEFAULT ''::text,
    file_inventory text DEFAULT '[]'::text,
    version text DEFAULT ''::text NOT NULL,
    content_hash text DEFAULT ''::text NOT NULL,
    approval_state text DEFAULT 'approved'::text NOT NULL,
    created_by_agent_profile_id text DEFAULT ''::text,
    is_system integer DEFAULT 0 NOT NULL,
    system_version text DEFAULT ''::text NOT NULL,
    default_for_roles text DEFAULT '[]'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: office_task_labels; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_task_labels (
    task_id text NOT NULL,
    label_id text NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_task_tree_hold_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_task_tree_hold_members (
    hold_id text NOT NULL,
    task_id text NOT NULL,
    depth integer NOT NULL,
    task_status text DEFAULT ''::text NOT NULL,
    skip_reason text DEFAULT ''::text NOT NULL
);


--
-- Name: office_task_tree_holds; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_task_tree_holds (
    id text NOT NULL,
    workspace_id text NOT NULL,
    root_task_id text NOT NULL,
    mode text NOT NULL,
    release_policy text DEFAULT '{"strategy":"manual"}'::text NOT NULL,
    released_at timestamp without time zone,
    released_by text DEFAULT ''::text,
    released_reason text DEFAULT ''::text,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: office_workspace_governance; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_workspace_governance (
    workspace_id text NOT NULL,
    key text NOT NULL,
    value integer DEFAULT 0 NOT NULL
);


--
-- Name: office_workspace_pauses; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_workspace_pauses (
    id text NOT NULL,
    workspace_id text NOT NULL,
    reason text NOT NULL,
    created_by text NOT NULL,
    created_by_kind text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    released_at timestamp without time zone,
    released_by text DEFAULT ''::text NOT NULL,
    released_reason text DEFAULT ''::text NOT NULL
);


--
-- Name: office_workspace_routing; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_workspace_routing (
    workspace_id text NOT NULL,
    enabled integer DEFAULT 0 NOT NULL,
    default_tier text DEFAULT 'balanced'::text NOT NULL,
    provider_order text DEFAULT '[]'::text NOT NULL,
    provider_profiles text DEFAULT '{}'::text NOT NULL,
    tier_per_reason text DEFAULT '{}'::text NOT NULL,
    role_tiers text DEFAULT '{}'::text NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: office_workspace_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_workspace_settings (
    workspace_id text NOT NULL,
    agent_failure_threshold integer DEFAULT 3 NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: org_secret_workspaces; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.org_secret_workspaces (
    secret_id text NOT NULL,
    workspace_id text NOT NULL
);


--
-- Name: org_units; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.org_units (
    id text NOT NULL,
    org_id text NOT NULL,
    parent_id text DEFAULT ''::text NOT NULL,
    kind text DEFAULT 'standard'::text NOT NULL,
    owner_user_id text DEFAULT ''::text NOT NULL,
    name text NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: orgs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.orgs (
    id text NOT NULL,
    name text NOT NULL,
    slug text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    is_default integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: parent_child_wake_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.parent_child_wake_receipts (
    parent_task_id text NOT NULL,
    child_set_key text NOT NULL,
    delivered_run_id text DEFAULT ''::text NOT NULL,
    delivery_operation_id text DEFAULT ''::text NOT NULL,
    delivered_at timestamp without time zone NOT NULL,
    child_generation text DEFAULT ''::text NOT NULL
);


--
-- Name: plugin_artifact_cleanup_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_artifact_cleanup_jobs (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    instance_id text DEFAULT ''::text NOT NULL,
    artifact_path text NOT NULL,
    status text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    created_at text NOT NULL,
    next_attempt_at text NOT NULL
);


--
-- Name: plugin_delegated_human_responses; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_delegated_human_responses (
    receipt_id text NOT NULL,
    installation_id text NOT NULL,
    workspace_id text NOT NULL,
    link_id text NOT NULL,
    user_id text NOT NULL,
    user_display_name text DEFAULT ''::text NOT NULL,
    provider text NOT NULL,
    subject text NOT NULL,
    kind text NOT NULL,
    target_id text NOT NULL,
    target_version text NOT NULL,
    payload_digest text NOT NULL,
    issued_at text NOT NULL,
    expires_at text NOT NULL,
    consumed_at text DEFAULT ''::text NOT NULL,
    claimed_at text DEFAULT ''::text NOT NULL
);


--
-- Name: plugin_host_command_intents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_host_command_intents (
    operation_id text NOT NULL,
    installation_id text NOT NULL,
    workspace_id text NOT NULL,
    request_id text NOT NULL,
    idempotency_key text NOT NULL,
    method text NOT NULL,
    capability_id text NOT NULL,
    payload_digest text NOT NULL,
    target_id text NOT NULL,
    expected_resource_version text NOT NULL,
    approval_revision bigint NOT NULL,
    manifest_digest text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_host_command_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_host_command_receipts (
    receipt_id text NOT NULL,
    operation_id text NOT NULL,
    state text NOT NULL,
    result_status text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    target_id text NOT NULL,
    resource_version text DEFAULT ''::text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_host_command_result_data; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_host_command_result_data (
    operation_id text NOT NULL,
    result_data text NOT NULL
);


--
-- Name: plugin_host_source_writeback_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_host_source_writeback_receipts (
    operation_id text NOT NULL,
    receipt_id text NOT NULL,
    installation_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    provider text NOT NULL,
    source_id text NOT NULL,
    operation text NOT NULL,
    expected_source_version text NOT NULL,
    payload_digest text NOT NULL,
    state text NOT NULL,
    result_status text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    provider_receipt_id text DEFAULT ''::text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_host_task_directives; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_host_task_directives (
    directive_id text NOT NULL,
    operation_id text NOT NULL,
    installation_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    idempotency_key text NOT NULL,
    payload_digest text NOT NULL,
    capability_class text NOT NULL,
    instruction_digest text NOT NULL,
    expected_task_resource_version text NOT NULL,
    expected_session_resource_version text NOT NULL,
    approval_revision bigint NOT NULL,
    state text NOT NULL,
    expires_at text NOT NULL,
    resolution text DEFAULT ''::text NOT NULL,
    resolution_digest text DEFAULT ''::text NOT NULL,
    resolution_operation_id text DEFAULT ''::text NOT NULL,
    audit_id text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_identity_links; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_identity_links (
    link_id text NOT NULL,
    installation_id text NOT NULL,
    provider text NOT NULL,
    subject text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    user_id text NOT NULL,
    created_at text NOT NULL
);


--
-- Name: plugin_instance_grants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_instance_grants (
    plugin_instance_id text NOT NULL,
    permission_kind text NOT NULL,
    resource text NOT NULL,
    network_origin text DEFAULT ''::text NOT NULL,
    scope_ceiling text NOT NULL,
    approved_by text NOT NULL,
    approved_at text NOT NULL
);


--
-- Name: plugin_instance_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_instance_state (
    id text NOT NULL,
    plugin_instance_id text NOT NULL,
    state_key text NOT NULL,
    value_json text NOT NULL,
    revision integer NOT NULL,
    writer_kind text NOT NULL,
    updated_at text NOT NULL,
    deleted integer DEFAULT 0 NOT NULL
);


--
-- Name: plugin_instances; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_instances (
    id text NOT NULL,
    plugin_id text NOT NULL,
    source_kind text NOT NULL,
    scope_kind text NOT NULL,
    data_scope_kind text,
    workspace_id text DEFAULT ''::text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    status text NOT NULL,
    active_release_id text DEFAULT ''::text NOT NULL,
    grant_generation integer DEFAULT 0 NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_marketplace_source; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_marketplace_source (
    id text NOT NULL,
    name text NOT NULL,
    url text NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    builtin integer DEFAULT 0 NOT NULL,
    created_at text NOT NULL
);


--
-- Name: plugin_releases; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_releases (
    id text NOT NULL,
    plugin_id text NOT NULL,
    instance_id text NOT NULL,
    package_digest text NOT NULL,
    source_kind text NOT NULL,
    source_actor_kind text NOT NULL,
    source_user_id text DEFAULT ''::text NOT NULL,
    source_task_id text DEFAULT ''::text NOT NULL,
    source_session_id text DEFAULT ''::text NOT NULL,
    manifest_json text NOT NULL,
    declared_permissions_json text NOT NULL,
    artifact_path text NOT NULL,
    artifact_bytes integer DEFAULT 0 NOT NULL,
    protocol_version integer DEFAULT 1 NOT NULL,
    validation_status text NOT NULL,
    validation_error text DEFAULT ''::text NOT NULL,
    created_at text NOT NULL
);


--
-- Name: plugin_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_settings (
    id integer NOT NULL,
    auto_update_default integer DEFAULT 0 NOT NULL,
    updated_at text NOT NULL,
    CONSTRAINT plugin_settings_id_check CHECK ((id = 1))
);


--
-- Name: plugin_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_state (
    id text NOT NULL,
    plugin_id text NOT NULL,
    scope text DEFAULT 'instance'::text NOT NULL,
    scope_id text DEFAULT ''::text NOT NULL,
    state_key text NOT NULL,
    value_json text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_storage_reservations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_storage_reservations (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    bytes integer NOT NULL,
    status text NOT NULL,
    created_at text NOT NULL,
    expires_at text NOT NULL
);


--
-- Name: plugin_task_source_issue_links; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_task_source_issue_links (
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    provider text NOT NULL,
    installation_id text NOT NULL,
    source_id text NOT NULL,
    source_url text NOT NULL,
    created_at text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: plugin_user_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.plugin_user_state (
    id text NOT NULL,
    plugin_id text NOT NULL,
    user_id text NOT NULL,
    scope text DEFAULT 'instance'::text NOT NULL,
    scope_id text DEFAULT ''::text NOT NULL,
    state_key text NOT NULL,
    value_json text NOT NULL,
    updated_at text NOT NULL
);


--
-- Name: prompt_sync_config; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.prompt_sync_config (
    id text NOT NULL,
    workspace_id text NOT NULL,
    provider text NOT NULL,
    github_host text DEFAULT ''::text NOT NULL,
    repo_owner text DEFAULT ''::text NOT NULL,
    repo_name text DEFAULT ''::text NOT NULL,
    project_path text DEFAULT ''::text NOT NULL,
    branch text NOT NULL,
    path text NOT NULL,
    interval_seconds integer NOT NULL,
    poll_enabled boolean DEFAULT true NOT NULL,
    last_synced_at timestamp with time zone,
    last_ok boolean DEFAULT false NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_warnings text DEFAULT '[]'::text NOT NULL,
    last_hash text DEFAULT ''::text NOT NULL,
    failure_class text DEFAULT ''::text NOT NULL,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone,
    last_error_class text DEFAULT ''::text NOT NULL,
    poll_suspended boolean DEFAULT false NOT NULL,
    poll_suspension_reason text DEFAULT ''::text NOT NULL,
    credential_fingerprint text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL
);


--
-- Name: quick_terminal_tabs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.quick_terminal_tabs (
    tab_id text NOT NULL,
    user_id text NOT NULL,
    workspace_id text NOT NULL,
    session_id text,
    sequence integer NOT NULL,
    status text DEFAULT 'connecting'::text NOT NULL,
    exit_code integer,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: quick_terminal_workspace_sequences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.quick_terminal_workspace_sequences (
    user_id text NOT NULL,
    workspace_id text NOT NULL,
    next_sequence integer NOT NULL
);


--
-- Name: repositories; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repositories (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    source_type text DEFAULT 'local'::text NOT NULL,
    local_path text DEFAULT ''::text,
    provider text DEFAULT ''::text,
    provider_repo_id text DEFAULT ''::text,
    provider_host text DEFAULT ''::text,
    provider_scope text DEFAULT ''::text,
    provider_owner text DEFAULT ''::text,
    provider_name text DEFAULT ''::text,
    remote_url text DEFAULT ''::text,
    default_branch text DEFAULT ''::text,
    worktree_branch_prefix text DEFAULT 'feature/'::text,
    worktree_branch_template text DEFAULT 'feature/{title}-{suffix}'::text,
    pull_before_worktree integer DEFAULT 1 NOT NULL,
    setup_script text DEFAULT ''::text,
    cleanup_script text DEFAULT ''::text,
    dev_script text DEFAULT ''::text,
    copy_files text DEFAULT ''::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    deleted_at timestamp without time zone
);


--
-- Name: repository_branch_policies; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_branch_policies (
    id text NOT NULL,
    repository_id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    base_branch text NOT NULL,
    branch_template text NOT NULL,
    pull_request_target text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: repository_mcp_selections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_mcp_selections (
    repository_id text NOT NULL,
    mcp_server_id text NOT NULL
);


--
-- Name: repository_scripts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_scripts (
    id text NOT NULL,
    repository_id text NOT NULL,
    name text NOT NULL,
    command text NOT NULL,
    "position" integer DEFAULT 0,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: repository_secret_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_secret_bindings (
    repository_id text NOT NULL,
    key text NOT NULL,
    secret_id text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: repository_set_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_set_items (
    id text NOT NULL,
    repository_set_id text NOT NULL,
    repository_id text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: repository_sets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.repository_sets (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: run_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.run_events (
    run_id text NOT NULL,
    seq integer NOT NULL,
    event_type text NOT NULL,
    level text DEFAULT 'info'::text NOT NULL,
    payload text DEFAULT '{}'::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: runs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.runs (
    id text NOT NULL,
    agent_profile_id text NOT NULL,
    reason text NOT NULL,
    payload text DEFAULT '{}'::text,
    status text DEFAULT 'queued'::text NOT NULL,
    coalesced_count integer DEFAULT 1,
    idempotency_key text,
    context_snapshot text DEFAULT '{}'::text,
    capabilities text DEFAULT '{}'::text NOT NULL,
    input_snapshot text DEFAULT '{}'::text NOT NULL,
    output_summary text DEFAULT ''::text NOT NULL,
    failure_reason text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    retry_count integer DEFAULT 0,
    scheduled_retry_at timestamp without time zone,
    error_message text DEFAULT ''::text NOT NULL,
    cancel_reason text,
    outcome text,
    logical_provider_order text,
    requested_tier text,
    resolved_execution_profile_id text,
    resolved_provider_id text,
    resolved_model text,
    current_route_attempt_seq integer DEFAULT 0 NOT NULL,
    routing_blocked_status text,
    session_recovery_block_id text,
    session_recovery_reason text,
    earliest_retry_at timestamp without time zone,
    route_cycle_baseline_seq integer DEFAULT 0 NOT NULL,
    result_json text DEFAULT '{}'::text NOT NULL,
    assembled_prompt text DEFAULT ''::text NOT NULL,
    summary_injected text DEFAULT ''::text NOT NULL,
    continuation_scope text DEFAULT ''::text NOT NULL,
    wake_wave_key text DEFAULT ''::text NOT NULL,
    wake_wave_string text DEFAULT ''::text NOT NULL,
    causation_id text DEFAULT ''::text NOT NULL,
    requested_at timestamp without time zone NOT NULL,
    claimed_at timestamp without time zone,
    finished_at timestamp without time zone,
    chain_causation_id text DEFAULT ''::text NOT NULL,
    parent_run_id text DEFAULT ''::text NOT NULL,
    causation_depth integer DEFAULT 0 NOT NULL,
    priority_class integer DEFAULT 2 NOT NULL,
    human_rooted integer DEFAULT 0 NOT NULL,
    routine_id text DEFAULT ''::text NOT NULL,
    actor_kind text DEFAULT 'system'::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL
);


--
-- Name: runtime_flag_overrides; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.runtime_flag_overrides (
    key text NOT NULL,
    value integer NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT runtime_flag_overrides_value_check CHECK ((value = ANY (ARRAY[0, 1])))
);


--
-- Name: secrets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.secrets (
    id text NOT NULL,
    name text NOT NULL,
    user_id text DEFAULT ''::text NOT NULL,
    scope text DEFAULT 'global'::text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    encrypted_value bytea NOT NULL,
    nonce bytea NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    owner_kind text DEFAULT 'user'::text NOT NULL,
    team_managed boolean DEFAULT false NOT NULL,
    use_policy text DEFAULT 'owner'::text NOT NULL,
    org_id text DEFAULT ''::text NOT NULL,
    access_policy text DEFAULT 'admins_only'::text NOT NULL
);


--
-- Name: sentry_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sentry_configs (
    id text NOT NULL,
    workspace_id text NOT NULL,
    name text NOT NULL,
    auth_method text NOT NULL,
    url text DEFAULT 'https://sentry.io'::text NOT NULL,
    last_checked_at timestamp with time zone,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    team_managed boolean DEFAULT false NOT NULL
);


--
-- Name: sentry_issue_watch_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sentry_issue_watch_tasks (
    id text NOT NULL,
    issue_watch_id text NOT NULL,
    issue_short_id text NOT NULL,
    issue_url text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: sentry_issue_watches; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sentry_issue_watches (
    id text NOT NULL,
    workspace_id text NOT NULL,
    sentry_instance_id text,
    workflow_id text NOT NULL,
    workflow_step_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text NOT NULL,
    filter_json text DEFAULT '{}'::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    executor_profile_id text DEFAULT ''::text NOT NULL,
    prompt text DEFAULT ''::text NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    poll_interval_seconds integer DEFAULT 300 NOT NULL,
    max_inflight_tasks integer DEFAULT 5,
    last_polled_at timestamp with time zone,
    last_error text DEFAULT ''::text NOT NULL,
    last_error_at timestamp with time zone,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: session_continuation_snapshots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_continuation_snapshots (
    id text NOT NULL,
    attempt_id text NOT NULL,
    session_id text NOT NULL,
    target_generation bigint DEFAULT 0 NOT NULL,
    submission_id text DEFAULT ''::text NOT NULL,
    authorized_blocks_json text DEFAULT 'null'::text NOT NULL,
    source_message_id text DEFAULT ''::text NOT NULL,
    content text NOT NULL,
    byte_count integer NOT NULL,
    omitted_messages integer DEFAULT 0 NOT NULL,
    truncated integer DEFAULT 0 NOT NULL,
    content_hash text NOT NULL,
    status text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    resolved_at timestamp without time zone
);


--
-- Name: session_file_reviews; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_file_reviews (
    id text NOT NULL,
    session_id text NOT NULL,
    file_path text NOT NULL,
    reviewed integer DEFAULT 0 NOT NULL,
    diff_hash text DEFAULT ''::text NOT NULL,
    reviewed_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: session_recovery_blocks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_recovery_blocks (
    id text NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    expected_generation bigint NOT NULL,
    reason text NOT NULL,
    state text NOT NULL,
    consumer_reference text DEFAULT ''::text NOT NULL,
    delivery_submission_id text DEFAULT ''::text NOT NULL,
    delivery_stream_id text DEFAULT ''::text NOT NULL,
    delivery_sequence bigint DEFAULT 0 NOT NULL,
    delivery_turn_id text DEFAULT ''::text NOT NULL,
    delivery_outcome text DEFAULT ''::text NOT NULL,
    authorized_action text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    resolved_at timestamp without time zone
);


--
-- Name: session_restore_attempts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_restore_attempts (
    id text NOT NULL,
    session_id text NOT NULL,
    incarnation_id text NOT NULL,
    expected_generation bigint NOT NULL,
    action text NOT NULL,
    outcome text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    target_workspace text DEFAULT ''::text NOT NULL,
    authorized integer DEFAULT 0 NOT NULL,
    checkpoint_json text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone
);


--
-- Name: session_step_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_step_history (
    id bigint NOT NULL,
    session_id text NOT NULL,
    from_step_id text,
    to_step_id text NOT NULL,
    trigger text NOT NULL,
    actor_id text,
    metadata text,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: session_step_history_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.session_step_history_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: session_step_history_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.session_step_history_id_seq OWNED BY public.session_step_history.id;


--
-- Name: session_usage_buckets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_usage_buckets (
    id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    session_id text,
    scope_id text DEFAULT ''::text NOT NULL,
    subject_id text DEFAULT ''::text NOT NULL,
    usage_binding_id text DEFAULT ''::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    actor_status text DEFAULT 'unknown'::text NOT NULL,
    actor_kind text DEFAULT 'unknown'::text NOT NULL,
    transcript_id text DEFAULT ''::text NOT NULL,
    source text NOT NULL,
    source_record_id text NOT NULL,
    usage_identity text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    provider text DEFAULT ''::text NOT NULL,
    agent_client text DEFAULT ''::text NOT NULL,
    source_version text DEFAULT ''::text NOT NULL,
    native_scope text DEFAULT ''::text NOT NULL,
    measurement_source text DEFAULT ''::text NOT NULL,
    usage_completeness text DEFAULT ''::text NOT NULL,
    usage_schema_version integer DEFAULT 0 NOT NULL,
    pricing_catalog_version text DEFAULT ''::text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    payload_digest text DEFAULT ''::text NOT NULL,
    observed_at timestamp without time zone NOT NULL,
    collected_at timestamp without time zone NOT NULL,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    reasoning_output_tokens bigint,
    total_tokens bigint,
    source_total_tokens bigint,
    reported_cache_write_tokens bigint,
    token_semantics_version integer DEFAULT 0 NOT NULL,
    reasoning_inside_output integer DEFAULT 0 NOT NULL,
    cache_read_inside_input integer DEFAULT 0 NOT NULL,
    turns bigint,
    cost_subcents bigint,
    currency text DEFAULT ''::text NOT NULL,
    cost_basis text DEFAULT 'unknown'::text NOT NULL,
    cost_coverage text DEFAULT 'missing'::text NOT NULL,
    coverage text DEFAULT 'complete'::text NOT NULL,
    source_timezone text DEFAULT ''::text NOT NULL,
    attribution_status text DEFAULT 'attributed'::text NOT NULL,
    coverage_start timestamp without time zone,
    coverage_end timestamp without time zone,
    source_date text DEFAULT ''::text NOT NULL,
    coverage_key text NOT NULL,
    estimated integer DEFAULT 0 NOT NULL,
    stale integer DEFAULT 0 NOT NULL,
    selection_version bigint DEFAULT 0 NOT NULL,
    work_event_id text DEFAULT ''::text NOT NULL,
    item_id text DEFAULT ''::text NOT NULL,
    selection_partition text DEFAULT ''::text NOT NULL,
    selection_coverage text DEFAULT ''::text NOT NULL,
    work_status text DEFAULT 'unproven'::text NOT NULL,
    retired integer DEFAULT 0 NOT NULL,
    observation_metadata text DEFAULT ''::text NOT NULL,
    selection_bundle text DEFAULT ''::text NOT NULL,
    selection_segment text DEFAULT ''::text NOT NULL,
    selection_group text DEFAULT ''::text NOT NULL,
    selection_layout integer DEFAULT 0 NOT NULL,
    selection_token_bundle text DEFAULT ''::text NOT NULL,
    selection_cost_bundle text DEFAULT ''::text NOT NULL,
    selection_scan_key text DEFAULT ''::text NOT NULL,
    selection_span_seconds bigint DEFAULT 0 NOT NULL,
    native_accounting_version integer DEFAULT 0 NOT NULL
);


--
-- Name: session_usage_measurements; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.session_usage_measurements (
    id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    session_id text,
    scope_id text DEFAULT ''::text NOT NULL,
    subject_id text DEFAULT ''::text NOT NULL,
    usage_binding_id text DEFAULT ''::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    actor_status text DEFAULT 'unknown'::text NOT NULL,
    actor_kind text DEFAULT 'unknown'::text NOT NULL,
    transcript_id text DEFAULT ''::text NOT NULL,
    source text NOT NULL,
    source_record_id text NOT NULL,
    usage_identity text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    provider text DEFAULT ''::text NOT NULL,
    agent_client text DEFAULT ''::text NOT NULL,
    source_version text DEFAULT ''::text NOT NULL,
    native_scope text DEFAULT ''::text NOT NULL,
    measurement_source text DEFAULT ''::text NOT NULL,
    usage_completeness text DEFAULT ''::text NOT NULL,
    usage_schema_version integer DEFAULT 0 NOT NULL,
    pricing_catalog_version text DEFAULT ''::text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    payload_digest text DEFAULT ''::text NOT NULL,
    observed_at timestamp without time zone NOT NULL,
    collected_at timestamp without time zone NOT NULL,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    reasoning_output_tokens bigint,
    total_tokens bigint,
    source_total_tokens bigint,
    reported_cache_write_tokens bigint,
    token_semantics_version integer DEFAULT 0 NOT NULL,
    reasoning_inside_output integer DEFAULT 0 NOT NULL,
    cache_read_inside_input integer DEFAULT 0 NOT NULL,
    turns bigint,
    cost_subcents bigint,
    currency text DEFAULT ''::text NOT NULL,
    cost_basis text DEFAULT 'unknown'::text NOT NULL,
    cost_coverage text DEFAULT 'missing'::text NOT NULL,
    coverage text DEFAULT 'complete'::text NOT NULL,
    source_timezone text DEFAULT ''::text NOT NULL,
    attribution_status text DEFAULT 'attributed'::text NOT NULL,
    coverage_start timestamp without time zone,
    coverage_end timestamp without time zone,
    source_date text DEFAULT ''::text NOT NULL,
    coverage_key text DEFAULT ''::text NOT NULL,
    estimated integer DEFAULT 0 NOT NULL,
    stale integer DEFAULT 0 NOT NULL,
    selection_version bigint DEFAULT 0 NOT NULL,
    work_event_id text DEFAULT ''::text NOT NULL,
    item_id text DEFAULT ''::text NOT NULL,
    selection_partition text DEFAULT ''::text NOT NULL,
    selection_coverage text DEFAULT ''::text NOT NULL,
    work_status text DEFAULT 'unproven'::text NOT NULL,
    retired integer DEFAULT 0 NOT NULL,
    observation_metadata text DEFAULT ''::text NOT NULL,
    selection_bundle text DEFAULT ''::text NOT NULL,
    selection_segment text DEFAULT ''::text NOT NULL,
    selection_group text DEFAULT ''::text NOT NULL,
    selection_layout integer DEFAULT 0 NOT NULL,
    selection_token_bundle text DEFAULT ''::text NOT NULL,
    selection_cost_bundle text DEFAULT ''::text NOT NULL,
    selection_scan_key text DEFAULT ''::text NOT NULL,
    selection_span_seconds bigint DEFAULT 0 NOT NULL,
    native_accounting_version integer DEFAULT 0 NOT NULL
);


--
-- Name: settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.settings (
    key text NOT NULL,
    value text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: shared_secret_uses; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.shared_secret_uses (
    id text NOT NULL,
    secret_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    automation_run_id text DEFAULT ''::text NOT NULL,
    actor_user_id text DEFAULT ''::text NOT NULL,
    env_key text DEFAULT ''::text NOT NULL,
    grant_authorized boolean DEFAULT false NOT NULL,
    used_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    org_id text DEFAULT ''::text NOT NULL,
    owner_kind text DEFAULT 'workspace'::text NOT NULL
);


--
-- Name: ssh_connection_audit; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_connection_audit (
    id text NOT NULL,
    actor text NOT NULL,
    entity_id text NOT NULL,
    operation text NOT NULL,
    result text NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: ssh_connection_lock; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_connection_lock (
    id integer NOT NULL,
    revision bigint NOT NULL
);


--
-- Name: ssh_connection_refs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_connection_refs (
    owner_type text NOT NULL,
    owner_id text NOT NULL,
    connection_id text NOT NULL,
    route_stamp text NOT NULL
);


--
-- Name: ssh_connection_requests; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_connection_requests (
    actor text NOT NULL,
    request_id text NOT NULL,
    digest text NOT NULL,
    connection_id text NOT NULL
);


--
-- Name: ssh_connections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_connections (
    id text NOT NULL,
    data text NOT NULL
);


--
-- Name: ssh_enrollments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_enrollments (
    actor text NOT NULL,
    request_id text NOT NULL,
    connection_id text NOT NULL,
    digest text NOT NULL,
    data text NOT NULL
);


--
-- Name: ssh_identities; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_identities (
    id text NOT NULL,
    data text NOT NULL
);


--
-- Name: ssh_identity_requests; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_identity_requests (
    actor text NOT NULL,
    request_id text NOT NULL,
    digest text NOT NULL,
    identity_id text NOT NULL
);


--
-- Name: ssh_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_migrations (
    executor_id text NOT NULL,
    data text NOT NULL
);


--
-- Name: task_blockers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_blockers (
    task_id text NOT NULL,
    blocker_task_id text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT task_blockers_check CHECK ((task_id <> blocker_task_id))
);


--
-- Name: task_builtin_mcp_preferences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_builtin_mcp_preferences (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    schema_version integer NOT NULL,
    revision bigint NOT NULL,
    packages_json text NOT NULL,
    updated_by text NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT task_builtin_mcp_preferences_revision_check CHECK ((revision > 0))
);


--
-- Name: task_comments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_comments (
    id text NOT NULL,
    task_id text NOT NULL,
    author_type text NOT NULL,
    author_id text NOT NULL,
    body text NOT NULL,
    source text DEFAULT 'user'::text NOT NULL,
    reply_channel_id text DEFAULT ''::text,
    target_agent_profile_id text DEFAULT ''::text NOT NULL,
    target_session_id text DEFAULT ''::text NOT NULL,
    dispatch_state text DEFAULT 'dispatched'::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_completion_criteria; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_completion_criteria (
    task_id text NOT NULL,
    criterion_id text NOT NULL,
    description text NOT NULL,
    criterion_revision bigint NOT NULL,
    subject_kind text NOT NULL,
    subject_id text NOT NULL,
    verified_revision bigint DEFAULT 0 NOT NULL,
    evidence_kind text DEFAULT ''::text NOT NULL,
    evidence_id text DEFAULT ''::text NOT NULL,
    evidence_revision text DEFAULT ''::text NOT NULL,
    evidence_summary text DEFAULT ''::text NOT NULL,
    evidence_reference text DEFAULT ''::text NOT NULL,
    verifier_kind text DEFAULT ''::text NOT NULL,
    verifier_id text DEFAULT ''::text NOT NULL,
    verified_at timestamp without time zone,
    CONSTRAINT task_completion_criteria_criterion_revision_check CHECK ((criterion_revision > 0))
);


--
-- Name: task_completion_gate_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_completion_gate_history (
    id text NOT NULL,
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    revision bigint NOT NULL,
    action text NOT NULL,
    actor_kind text NOT NULL,
    actor_id text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    details text DEFAULT '{}'::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_completion_gate_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_completion_gate_operations (
    operation_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    action text NOT NULL,
    payload_digest text NOT NULL,
    result_json text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_completion_sets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_completion_sets (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT task_completion_sets_revision_check CHECK ((revision >= 0))
);


--
-- Name: task_conversation_dirty; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_conversation_dirty (
    message_id text NOT NULL,
    token text NOT NULL,
    origin text NOT NULL,
    queued_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: task_conversation_documents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_conversation_documents (
    document_id bigint NOT NULL,
    message_id text NOT NULL,
    session_id text NOT NULL,
    body text NOT NULL,
    search_text text NOT NULL,
    token text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    index_text text DEFAULT ''::text NOT NULL
);


--
-- Name: task_conversation_documents_document_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.task_conversation_documents_document_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: task_conversation_documents_document_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.task_conversation_documents_document_id_seq OWNED BY public.task_conversation_documents.document_id;


--
-- Name: task_conversation_index_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_conversation_index_state (
    id integer NOT NULL,
    upper_id text NOT NULL,
    cursor_id text DEFAULT ''::text NOT NULL,
    complete integer DEFAULT 0 NOT NULL
);


--
-- Name: task_creation_attachments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_creation_attachments (
    task_id text NOT NULL,
    attachment_id text NOT NULL,
    "position" integer NOT NULL
);


--
-- Name: task_creation_authorizations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_creation_authorizations (
    kind text NOT NULL,
    creation_id text NOT NULL,
    task_id text NOT NULL
);


--
-- Name: task_detached_worktrees; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_detached_worktrees (
    task_id text NOT NULL,
    worktree_path text NOT NULL,
    detached_at timestamp without time zone NOT NULL
);


--
-- Name: task_document_revisions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_document_revisions (
    id text NOT NULL,
    task_id text NOT NULL,
    document_key text DEFAULT 'plan'::text NOT NULL,
    revision_number integer NOT NULL,
    title text DEFAULT 'Plan'::text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    author_kind text DEFAULT 'agent'::text NOT NULL,
    author_name text DEFAULT ''::text NOT NULL,
    revert_of_revision_id text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_documents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_documents (
    id text NOT NULL,
    task_id text NOT NULL,
    key text DEFAULT 'plan'::text NOT NULL,
    type text DEFAULT 'plan'::text NOT NULL,
    title text DEFAULT 'Plan'::text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    author_kind text DEFAULT 'agent'::text NOT NULL,
    author_name text DEFAULT ''::text NOT NULL,
    filename text DEFAULT ''::text NOT NULL,
    mime_type text DEFAULT ''::text NOT NULL,
    size_bytes integer DEFAULT 0 NOT NULL,
    disk_path text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_environment_checkout_adoptions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_checkout_adoptions (
    operation_id text NOT NULL,
    task_environment_id text NOT NULL,
    slot_id text NOT NULL,
    receipt_json text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_environment_kubernetes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_kubernetes (
    environment_id text NOT NULL,
    task_id text NOT NULL,
    ownership_generation bigint NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    operation_id text DEFAULT ''::text NOT NULL,
    storage_layout text DEFAULT ''::text NOT NULL,
    metadata text DEFAULT '{}'::text NOT NULL,
    control_secret_id text DEFAULT ''::text NOT NULL,
    bootstrap_secret_id text DEFAULT ''::text NOT NULL
);


--
-- Name: task_environment_recovery_artifacts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_recovery_artifacts (
    task_environment_id text NOT NULL,
    operation_id text NOT NULL,
    worktree_id text NOT NULL,
    owner_task_id text NOT NULL,
    ownership_generation bigint NOT NULL,
    session_id text NOT NULL,
    executor_type text NOT NULL,
    repository_id text NOT NULL,
    original_path text NOT NULL,
    replacement_id text NOT NULL,
    replacement_path text NOT NULL,
    layout_version integer NOT NULL,
    provenance text NOT NULL,
    artifact_paths_json text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    artifact_identities_json text DEFAULT '{}'::text NOT NULL
);


--
-- Name: task_environment_recovery_claims; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_recovery_claims (
    task_environment_id text NOT NULL,
    owner_task_id text NOT NULL,
    ownership_generation bigint NOT NULL,
    session_id text NOT NULL,
    operation_id text NOT NULL,
    executor_type text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_environment_recovery_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_recovery_operations (
    task_environment_id text NOT NULL,
    owner_task_id text NOT NULL,
    ownership_generation bigint NOT NULL,
    session_id text NOT NULL,
    operation_id text NOT NULL,
    attempt_id text NOT NULL,
    error_stamp text DEFAULT ''::text NOT NULL,
    kind text NOT NULL,
    revision bigint NOT NULL,
    runner_instance_id text NOT NULL,
    state text NOT NULL,
    phase text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    repository_position integer DEFAULT 0 NOT NULL,
    repository_total integer DEFAULT 0 NOT NULL,
    completed_slots integer DEFAULT 0 NOT NULL,
    workspace_complete boolean DEFAULT false NOT NULL,
    agent_ready boolean DEFAULT false NOT NULL,
    selected_repository_ids_json text NOT NULL,
    started_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    ended_at timestamp without time zone,
    reason_code text DEFAULT ''::text NOT NULL
);


--
-- Name: task_environment_repos; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environment_repos (
    id text NOT NULL,
    task_environment_id text NOT NULL,
    repository_id text NOT NULL,
    workspace_relative_path text DEFAULT ''::text NOT NULL,
    branch_slug text DEFAULT ''::text NOT NULL,
    worktree_id text DEFAULT ''::text,
    worktree_path text DEFAULT ''::text,
    worktree_branch text DEFAULT ''::text,
    worktree_branch_owner text DEFAULT 'unknown'::text NOT NULL,
    worktree_integration_ref text DEFAULT ''::text NOT NULL,
    worktree_recovery_head_sha text DEFAULT ''::text NOT NULL,
    worktree_source_clone_path text DEFAULT ''::text NOT NULL,
    worktree_source_common_dir text DEFAULT ''::text NOT NULL,
    worktree_branch_compacted_at timestamp without time zone,
    worktree_origin text DEFAULT 'kandev'::text NOT NULL,
    "position" integer DEFAULT 0,
    error_message text DEFAULT ''::text,
    status text DEFAULT 'active'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    merged_at timestamp without time zone,
    deleted_at timestamp without time zone
);


--
-- Name: task_environments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_environments (
    id text NOT NULL,
    task_id text NOT NULL,
    ownership_generation integer DEFAULT 1 NOT NULL,
    executor_type text DEFAULT ''::text NOT NULL,
    executor_id text DEFAULT ''::text,
    executor_profile_id text DEFAULT ''::text,
    control_port integer DEFAULT 0,
    status text DEFAULT 'creating'::text NOT NULL,
    materialization_session_id text DEFAULT ''::text,
    worktree_preparation_root text,
    workspace_path text DEFAULT ''::text,
    workspace_layout text DEFAULT ''::text NOT NULL,
    container_id text DEFAULT ''::text,
    container_bootstrap_nonce_secret_id text DEFAULT ''::text,
    container_control_auth_token_secret_id text DEFAULT ''::text,
    sandbox_id text DEFAULT ''::text,
    task_dir_name text DEFAULT ''::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    retired_at timestamp without time zone
);


--
-- Name: task_management_claim_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_management_claim_history (
    id text NOT NULL,
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    action text NOT NULL,
    previous_owner_kind text DEFAULT ''::text NOT NULL,
    previous_owner_actor_id text DEFAULT ''::text NOT NULL,
    previous_installation_id text DEFAULT ''::text NOT NULL,
    previous_instance_key text DEFAULT ''::text NOT NULL,
    installation_id text DEFAULT ''::text NOT NULL,
    instance_key text DEFAULT ''::text NOT NULL,
    owner_kind text DEFAULT ''::text NOT NULL,
    owner_actor_id text DEFAULT ''::text NOT NULL,
    generation integer NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    resource_version text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT task_management_claim_history_action_check CHECK ((action = ANY (ARRAY['acquired'::text, 'released'::text, 'transferred'::text, 'human_superseded'::text]))),
    CONSTRAINT task_management_claim_history_generation_check CHECK ((generation >= 0)),
    CONSTRAINT task_management_claim_history_owner_kind_check CHECK ((owner_kind = ANY (ARRAY[''::text, 'plugin'::text, 'human'::text])))
);


--
-- Name: task_management_claims; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_management_claims (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    owner_kind text DEFAULT ''::text NOT NULL,
    owner_actor_id text DEFAULT ''::text NOT NULL,
    installation_id text DEFAULT ''::text NOT NULL,
    instance_key text DEFAULT ''::text NOT NULL,
    generation integer DEFAULT 0 NOT NULL,
    resource_version text NOT NULL,
    acquired_at timestamp without time zone,
    updated_at timestamp without time zone NOT NULL,
    updated_by_actor text DEFAULT ''::text NOT NULL,
    CONSTRAINT task_management_claims_check CHECK ((((owner_kind = ''::text) AND (owner_actor_id = ''::text) AND (installation_id = ''::text) AND (instance_key = ''::text) AND (acquired_at IS NULL)) OR ((owner_kind = 'plugin'::text) AND (owner_actor_id = ''::text) AND (installation_id <> ''::text) AND (instance_key <> ''::text) AND (acquired_at IS NOT NULL)) OR ((owner_kind = 'human'::text) AND (owner_actor_id <> ''::text) AND (installation_id = ''::text) AND (instance_key = ''::text) AND (acquired_at IS NOT NULL)))),
    CONSTRAINT task_management_claims_generation_check CHECK ((generation >= 0)),
    CONSTRAINT task_management_claims_owner_kind_check CHECK ((owner_kind = ANY (ARRAY[''::text, 'plugin'::text, 'human'::text])))
);


--
-- Name: task_mcp_selections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_mcp_selections (
    task_id text NOT NULL,
    mcp_server_id text NOT NULL
);


--
-- Name: task_message_attachments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_message_attachments (
    id text NOT NULL,
    owner_id text DEFAULT ''::text NOT NULL,
    workspace_id text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    message_id text DEFAULT ''::text NOT NULL,
    queue_id text DEFAULT ''::text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    mime_type text DEFAULT 'application/octet-stream'::text NOT NULL,
    kind text DEFAULT 'resource'::text NOT NULL,
    delivery_mode text DEFAULT 'prompt'::text NOT NULL,
    size_bytes integer NOT NULL,
    storage_key text NOT NULL,
    state text DEFAULT 'staged'::text NOT NULL,
    expires_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_message_payloads; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_message_payloads (
    digest text NOT NULL,
    compressed_content bytea NOT NULL,
    uncompressed_size integer NOT NULL,
    compressed_size integer NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_message_send_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_message_send_operations (
    id text NOT NULL,
    operation_id text NOT NULL,
    sender_task_id text NOT NULL,
    sender_session_id text NOT NULL,
    target_task_id text DEFAULT ''::text NOT NULL,
    target_session_id text DEFAULT ''::text NOT NULL,
    requested_prompt text DEFAULT ''::text NOT NULL,
    requested_delivery_mode text DEFAULT ''::text NOT NULL,
    requested_session_id text DEFAULT ''::text NOT NULL,
    requested_question_id text DEFAULT ''::text NOT NULL,
    state text NOT NULL,
    delivery_status text DEFAULT ''::text NOT NULL,
    message_id text DEFAULT ''::text NOT NULL,
    queued_entry_id text DEFAULT ''::text NOT NULL,
    failure_code text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    settled_at timestamp without time zone,
    CONSTRAINT task_message_send_operations_state_check CHECK ((state = ANY (ARRAY['pending'::text, 'committed'::text, 'failed'::text])))
);


--
-- Name: task_message_shell_output; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_message_shell_output (
    message_id text NOT NULL,
    identity text NOT NULL,
    header text NOT NULL,
    stdout_start bigint NOT NULL,
    stdout_end bigint NOT NULL,
    stderr_start bigint NOT NULL,
    stderr_end bigint NOT NULL,
    last_sequence bigint NOT NULL
);


--
-- Name: task_message_shell_output_chunks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_message_shell_output_chunks (
    message_id text NOT NULL,
    field text NOT NULL,
    ordinal bigint NOT NULL,
    content bytea NOT NULL
);


--
-- Name: task_plan_comment_admissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_plan_comment_admissions (
    id text NOT NULL,
    task_id text NOT NULL,
    plan_id text NOT NULL,
    request_fingerprint text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_plan_comment_attachments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_plan_comment_attachments (
    comment_id text NOT NULL,
    attachment_id text NOT NULL,
    "position" integer NOT NULL
);


--
-- Name: task_plan_comments; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_plan_comments (
    id text NOT NULL,
    task_id text NOT NULL,
    plan_id text NOT NULL,
    body text NOT NULL,
    selected_text text NOT NULL,
    anchor_from integer NOT NULL,
    anchor_to integer NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_plan_revisions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_plan_revisions (
    id text NOT NULL,
    task_id text NOT NULL,
    revision_number integer NOT NULL,
    title text DEFAULT 'Plan'::text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    author_kind text DEFAULT 'agent'::text NOT NULL,
    author_name text DEFAULT ''::text NOT NULL,
    revert_of_revision_id text,
    workflow_step_id text DEFAULT ''::text NOT NULL,
    workflow_step_name text DEFAULT ''::text NOT NULL,
    workflow_step_color text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_plans; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_plans (
    id text NOT NULL,
    task_id text NOT NULL,
    title text DEFAULT 'Plan'::text NOT NULL,
    content text DEFAULT ''::text NOT NULL,
    created_by text DEFAULT 'agent'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    write_version text DEFAULT ''::text NOT NULL,
    comments_revision integer DEFAULT 0 NOT NULL,
    implementation_started_at timestamp without time zone,
    implementation_started_session_id text,
    implementation_started_by text
);


--
-- Name: task_preview_feedback; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_preview_feedback (
    id text NOT NULL,
    task_id text NOT NULL,
    kind text NOT NULL,
    comment text NOT NULL,
    source_kind text NOT NULL,
    source_session_id text,
    source_label text NOT NULL,
    source_path text,
    page_route text NOT NULL,
    page_title text NOT NULL,
    selected_text text,
    text_anchor_json text,
    element_snapshot_json text,
    capture_rect_json text,
    screenshot_attachment_id text,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT task_preview_feedback_check CHECK ((((kind = 'text'::text) AND (selected_text IS NOT NULL) AND (text_anchor_json IS NOT NULL) AND (element_snapshot_json IS NULL) AND (screenshot_attachment_id IS NULL)) OR ((kind = 'element'::text) AND (selected_text IS NULL) AND (text_anchor_json IS NULL) AND (element_snapshot_json IS NOT NULL) AND (screenshot_attachment_id IS NULL)) OR ((kind = 'screenshot'::text) AND (selected_text IS NULL) AND (text_anchor_json IS NULL) AND (element_snapshot_json IS NULL) AND (capture_rect_json IS NOT NULL) AND (screenshot_attachment_id IS NOT NULL)))),
    CONSTRAINT task_preview_feedback_kind_check CHECK ((kind = ANY (ARRAY['text'::text, 'element'::text, 'screenshot'::text]))),
    CONSTRAINT task_preview_feedback_source_kind_check CHECK ((source_kind = ANY (ARRAY['browser'::text, 'html_file'::text])))
);


--
-- Name: task_preview_feedback_admissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_preview_feedback_admissions (
    id text NOT NULL,
    task_id text NOT NULL,
    request_fingerprint text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_preview_feedback_collections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_preview_feedback_collections (
    task_id text NOT NULL,
    revision integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_relations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_relations (
    task_id_low text NOT NULL,
    task_id_high text NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT task_relations_check CHECK ((task_id_low < task_id_high))
);


--
-- Name: task_repositories; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_repositories (
    id text NOT NULL,
    task_id text NOT NULL,
    repository_id text NOT NULL,
    workspace_relative_path text DEFAULT ''::text NOT NULL,
    base_branch text DEFAULT ''::text,
    checkout_branch text DEFAULT ''::text,
    branch_policy_id text DEFAULT ''::text,
    branch_policy_name text DEFAULT ''::text,
    branch_policy_base_branch text DEFAULT ''::text,
    branch_policy_branch_template text DEFAULT ''::text,
    branch_policy_pull_request_target text DEFAULT ''::text,
    "position" integer DEFAULT 0,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_resource_cleanup_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_resource_cleanup_jobs (
    id text NOT NULL,
    operation_id text NOT NULL,
    task_id text NOT NULL,
    trigger text NOT NULL,
    state text DEFAULT 'pending'::text NOT NULL,
    resource_snapshot text DEFAULT '{}'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp without time zone,
    last_error text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone,
    workspace_protection text DEFAULT 'unclassified'::text NOT NULL
);


--
-- Name: task_review_findings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_review_findings (
    id text NOT NULL,
    run_id text NOT NULL,
    task_id text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    repository_name text DEFAULT ''::text NOT NULL,
    file_path text NOT NULL,
    start_line integer NOT NULL,
    end_line integer NOT NULL,
    side text DEFAULT 'additions'::text NOT NULL,
    severity text DEFAULT 'minor'::text NOT NULL,
    category text DEFAULT ''::text NOT NULL,
    title text NOT NULL,
    body text DEFAULT ''::text NOT NULL,
    suggestion text DEFAULT ''::text NOT NULL,
    anchor_text text DEFAULT ''::text NOT NULL,
    file_diff_hash text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'open'::text NOT NULL,
    resolved_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_review_runs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_review_runs (
    id text NOT NULL,
    task_id text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    trigger text DEFAULT 'manual'::text NOT NULL,
    workflow_step_id text DEFAULT ''::text NOT NULL,
    agent_id text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    error_code text DEFAULT ''::text NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    finding_count integer DEFAULT 0 NOT NULL,
    file_count integer DEFAULT 0 NOT NULL,
    repository_count integer DEFAULT 0 NOT NULL,
    prompt_tokens integer DEFAULT 0 NOT NULL,
    response_tokens integer DEFAULT 0 NOT NULL,
    duration_ms integer DEFAULT 0 NOT NULL,
    entry_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone
);


--
-- Name: task_session_background_action_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_background_action_receipts (
    id text NOT NULL,
    session_id text NOT NULL,
    workload_id text NOT NULL,
    run_id text DEFAULT ''::text NOT NULL,
    action text NOT NULL,
    operation_id text NOT NULL,
    status text DEFAULT ''::text NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    uncertain boolean DEFAULT false NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: task_session_background_runs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_background_runs (
    id text NOT NULL,
    workload_id text NOT NULL,
    session_id text NOT NULL,
    provider_run_key text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'unknown'::text NOT NULL,
    exit_code integer,
    started_at timestamp without time zone,
    finished_at timestamp without time zone,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: task_session_background_work; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_background_work (
    id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    kind text DEFAULT 'unknown'::text NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'unknown'::text NOT NULL,
    parent_work_id text,
    origin_turn_id text DEFAULT ''::text NOT NULL,
    source_message_id text DEFAULT ''::text NOT NULL,
    source_call_id text DEFAULT ''::text NOT NULL,
    capabilities text DEFAULT ''::text NOT NULL,
    exit_code integer,
    output text DEFAULT ''::text NOT NULL,
    output_offset bigint DEFAULT 0 NOT NULL,
    started_at timestamp without time zone,
    finished_at timestamp without time zone,
    revision bigint DEFAULT 0 NOT NULL,
    output_truncated boolean DEFAULT false NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: task_session_commits; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_commits (
    id text NOT NULL,
    session_id text NOT NULL,
    commit_sha text NOT NULL,
    parent_sha text DEFAULT ''::text,
    author_name text DEFAULT ''::text,
    author_email text DEFAULT ''::text,
    commit_message text DEFAULT ''::text,
    committed_at timestamp without time zone NOT NULL,
    pre_commit_snapshot_id text DEFAULT ''::text,
    post_commit_snapshot_id text DEFAULT ''::text,
    files_changed integer DEFAULT 0,
    insertions integer DEFAULT 0,
    deletions integer DEFAULT 0,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_session_compactions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_compactions (
    session_id text NOT NULL,
    provider text NOT NULL,
    native_session_id text NOT NULL,
    compaction_attempt_id text NOT NULL,
    incarnation_id text DEFAULT ''::text NOT NULL,
    harness_generation bigint NOT NULL,
    delivery_stream_id text NOT NULL,
    delivery_sequence bigint NOT NULL,
    observed_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_session_git_snapshots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_git_snapshots (
    id text NOT NULL,
    task_environment_id text NOT NULL,
    session_id text,
    snapshot_type text NOT NULL,
    branch text NOT NULL,
    remote_branch text DEFAULT ''::text,
    head_commit text DEFAULT ''::text,
    base_commit text DEFAULT ''::text,
    ahead integer DEFAULT 0,
    behind integer DEFAULT 0,
    files text DEFAULT '{}'::text,
    triggered_by text DEFAULT ''::text,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    content_digest text DEFAULT ''::text NOT NULL
);


--
-- Name: task_session_mcp_exclusions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_mcp_exclusions (
    workspace_id text NOT NULL,
    task_session_id text NOT NULL,
    mcp_server_id text NOT NULL
);


--
-- Name: task_session_mcp_selections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_mcp_selections (
    task_session_id text NOT NULL,
    mcp_server_id text NOT NULL
);


--
-- Name: task_session_messages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_messages (
    id text NOT NULL,
    task_session_id text NOT NULL,
    task_id text DEFAULT ''::text,
    turn_id text NOT NULL,
    author_type text DEFAULT 'user'::text NOT NULL,
    author_id text DEFAULT ''::text,
    content text NOT NULL,
    requests_input integer DEFAULT 0,
    type text DEFAULT 'message'::text NOT NULL,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    prompt_seq integer DEFAULT 0 NOT NULL,
    payload_digest text DEFAULT ''::text NOT NULL,
    payload_size integer DEFAULT 0 NOT NULL
);


--
-- Name: task_session_notices; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_notices (
    session_id text NOT NULL,
    notice_key text NOT NULL,
    agent_type text NOT NULL,
    condition text NOT NULL,
    severity text NOT NULL,
    title text NOT NULL,
    description text NOT NULL,
    first_at timestamp without time zone NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    visibility text DEFAULT 'visible'::text NOT NULL,
    pending_attempt text DEFAULT ''::text NOT NULL,
    pending_recorded_model text DEFAULT ''::text NOT NULL
);


--
-- Name: task_session_prompt_seq; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_prompt_seq (
    task_session_id text NOT NULL,
    last_seq integer NOT NULL
);


--
-- Name: task_session_subagents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_subagents (
    id text NOT NULL,
    task_session_id text NOT NULL,
    task_id text NOT NULL,
    turn_id text,
    tool_call_id text NOT NULL,
    agent_execution_id text DEFAULT 'unknown'::text NOT NULL,
    parent_tool_call_id text,
    subagent_type text,
    description text,
    agent_id text,
    child_session_id text,
    model text,
    agent_status text,
    tool_status text,
    is_async integer DEFAULT 0 NOT NULL,
    total_tokens integer,
    tool_use_count integer,
    duration_ms integer,
    source text DEFAULT 'live'::text NOT NULL,
    observed_at timestamp without time zone NOT NULL,
    settled_at timestamp without time zone,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_session_turns; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_session_turns (
    id text NOT NULL,
    task_session_id text NOT NULL,
    task_id text NOT NULL,
    started_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    route_generation bigint DEFAULT 0 NOT NULL,
    usage_binding_id text DEFAULT ''::text NOT NULL,
    metadata text DEFAULT '{}'::text,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_sessions (
    id text NOT NULL,
    task_id text NOT NULL,
    queue_incarnation_id text DEFAULT ''::text NOT NULL,
    agent_execution_id text DEFAULT ''::text NOT NULL,
    container_id text DEFAULT ''::text NOT NULL,
    agent_profile_id text,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    admitted_execution_grade text DEFAULT ''::text NOT NULL,
    admitted_execution_grade_known integer DEFAULT 0 NOT NULL,
    route_generation integer DEFAULT 0 NOT NULL,
    route_state text DEFAULT ''::text NOT NULL,
    route_reason text DEFAULT ''::text NOT NULL,
    downstream_acp_session_id text DEFAULT ''::text NOT NULL,
    state_layout text,
    executor_id text DEFAULT ''::text,
    executor_profile_id text DEFAULT ''::text,
    environment_id text DEFAULT ''::text,
    repository_id text DEFAULT ''::text,
    base_branch text DEFAULT ''::text,
    agent_profile_snapshot text DEFAULT '{}'::text,
    executor_snapshot text DEFAULT '{}'::text,
    environment_snapshot text DEFAULT '{}'::text,
    repository_snapshot text DEFAULT '{}'::text,
    state text DEFAULT 'CREATED'::text NOT NULL,
    error_message text DEFAULT ''::text,
    metadata text DEFAULT '{}'::text,
    started_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone,
    updated_at timestamp without time zone NOT NULL,
    is_primary integer DEFAULT 0,
    is_passthrough integer DEFAULT 0,
    review_status text DEFAULT ''::text,
    copilot_managed_plugins_warning_at timestamp without time zone,
    base_commit_sha text DEFAULT ''::text,
    task_environment_id text DEFAULT ''::text,
    cost_subcents bigint DEFAULT 0 NOT NULL,
    tokens_in bigint DEFAULT 0 NOT NULL,
    tokens_cached_in bigint DEFAULT 0 NOT NULL,
    tokens_out bigint DEFAULT 0 NOT NULL,
    usage_execution_binding_id text DEFAULT ''::text NOT NULL,
    executor_actor_user_id text DEFAULT ''::text NOT NULL,
    workspace_path text DEFAULT ''::text,
    name text DEFAULT ''::text,
    last_read_message_id text DEFAULT ''::text
);


--
-- Name: task_shares; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_shares (
    id text NOT NULL,
    task_session_id text NOT NULL,
    backend text NOT NULL,
    external_id text NOT NULL,
    external_url text NOT NULL,
    snapshot_size_bytes integer NOT NULL,
    created_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    view_count integer DEFAULT 0 NOT NULL
);


--
-- Name: task_status_summaries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_status_summaries (
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    revision integer DEFAULT 0 NOT NULL,
    summary text DEFAULT '{}'::text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_step_transitions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_step_transitions (
    id bigint NOT NULL,
    task_id text NOT NULL,
    session_id text,
    from_workflow_id text,
    from_workflow_step_id text,
    to_workflow_id text,
    to_workflow_step_id text,
    trigger text NOT NULL,
    actor_kind text NOT NULL,
    actor_id text,
    causing_run_id text,
    contract_version integer NOT NULL,
    occurred_at timestamp without time zone NOT NULL
);


--
-- Name: task_step_transitions_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.task_step_transitions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: task_step_transitions_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.task_step_transitions_id_seq OWNED BY public.task_step_transitions.id;


--
-- Name: task_transfer_audit; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_transfer_audit (
    id text NOT NULL,
    operation_id text NOT NULL,
    actor_kind text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    actor_session_id text DEFAULT ''::text NOT NULL,
    task_id text NOT NULL,
    source_workspace_id text NOT NULL,
    source_workflow_id text NOT NULL,
    source_step_id text NOT NULL,
    destination_workspace_id text NOT NULL,
    destination_workflow_id text NOT NULL,
    destination_step_id text NOT NULL,
    task_generation timestamp without time zone NOT NULL,
    session_census_json text NOT NULL,
    preservation_digest text NOT NULL,
    idempotency_key text NOT NULL,
    preservation_policy text NOT NULL,
    result text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_transfer_operations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_transfer_operations (
    id text NOT NULL,
    source_workspace_id text NOT NULL,
    idempotency_key text NOT NULL,
    request_digest text NOT NULL,
    actor_kind text NOT NULL,
    actor_id text NOT NULL,
    actor_session_id text DEFAULT ''::text NOT NULL,
    task_id text NOT NULL,
    receipt_json text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_transfer_serialization; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_transfer_serialization (
    id integer NOT NULL,
    version integer DEFAULT 0 NOT NULL
);


--
-- Name: task_usage_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_usage_events (
    id bigint NOT NULL,
    usage_event_id text NOT NULL,
    task_id text NOT NULL,
    session_id text,
    turn_id text,
    usage_binding_id text DEFAULT ''::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    agent_type text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    provider text DEFAULT ''::text NOT NULL,
    provider_thread_id text DEFAULT ''::text NOT NULL,
    provider_turn_id text DEFAULT ''::text NOT NULL,
    provider_response_id text DEFAULT ''::text NOT NULL,
    native_scope text DEFAULT ''::text NOT NULL,
    measurement_source text DEFAULT ''::text NOT NULL,
    usage_completeness text DEFAULT ''::text NOT NULL,
    usage_schema_version integer DEFAULT 0 NOT NULL,
    tokens_in bigint DEFAULT 0 NOT NULL,
    tokens_cached_read bigint,
    tokens_cached_write bigint,
    tokens_out bigint,
    tokens_thought bigint,
    reasoning_output_tokens bigint,
    reported_cache_write_tokens bigint,
    reported_total_tokens bigint,
    tokens_total bigint DEFAULT 0 NOT NULL,
    cost_subcents bigint DEFAULT 0 NOT NULL,
    cost_source text NOT NULL,
    estimated integer DEFAULT 0 NOT NULL,
    rate_input_per_million bigint,
    rate_cached_read_per_million bigint,
    rate_cached_write_per_million bigint,
    rate_output_per_million bigint,
    pricing_catalog_version text,
    contract_version integer NOT NULL,
    occurred_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_usage_events_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.task_usage_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: task_usage_events_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.task_usage_events_id_seq OWNED BY public.task_usage_events.id;


--
-- Name: task_walkthroughs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_walkthroughs (
    id text NOT NULL,
    task_id text NOT NULL,
    title text DEFAULT 'Walkthrough'::text NOT NULL,
    steps text DEFAULT '[]'::text NOT NULL,
    created_by text DEFAULT 'agent'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_workflow_session_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_workflow_session_bindings (
    task_id text NOT NULL,
    target_key text NOT NULL,
    workflow_id text NOT NULL,
    agent_profile_id text NOT NULL,
    session_id text,
    operation_id text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_workspace_folders; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_workspace_folders (
    id text NOT NULL,
    task_id text NOT NULL,
    local_path text NOT NULL,
    display_name text NOT NULL,
    workspace_relative_path text DEFAULT ''::text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: task_workspace_group_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_workspace_group_members (
    workspace_group_id text NOT NULL,
    task_id text NOT NULL,
    role text DEFAULT 'member'::text NOT NULL,
    released_at timestamp without time zone,
    release_reason text DEFAULT ''::text NOT NULL,
    released_by_cascade_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: task_workspace_groups; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.task_workspace_groups (
    id text NOT NULL,
    workspace_id text NOT NULL,
    owner_task_id text NOT NULL,
    ownership_generation integer DEFAULT 1 NOT NULL,
    materialized_path text DEFAULT ''::text NOT NULL,
    materialized_environment_id text DEFAULT ''::text NOT NULL,
    materialized_kind text NOT NULL,
    owned_by_kandev integer DEFAULT 0 NOT NULL,
    cleanup_policy text DEFAULT 'never_delete'::text NOT NULL,
    cleanup_status text DEFAULT 'active'::text NOT NULL,
    cleaned_at timestamp without time zone,
    cleanup_error text DEFAULT ''::text NOT NULL,
    restore_status text DEFAULT 'not_needed'::text NOT NULL,
    restore_error text DEFAULT ''::text NOT NULL,
    restore_config_json text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tasks (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    initial_workspace_layout text DEFAULT ''::text NOT NULL,
    workflow_id text DEFAULT ''::text NOT NULL,
    workflow_step_id text DEFAULT ''::text NOT NULL,
    workflow_agent_overrides text,
    title text NOT NULL,
    description text DEFAULT ''::text,
    state text DEFAULT 'TODO'::text,
    priority text DEFAULT 'medium'::text NOT NULL,
    execution_grade text DEFAULT ''::text NOT NULL,
    "position" integer DEFAULT 0,
    wip_admitted integer DEFAULT 1 NOT NULL,
    queued_for_step_id text DEFAULT ''::text NOT NULL,
    queued_at timestamp without time zone,
    metadata text DEFAULT '{}'::text,
    autopilot_enabled integer DEFAULT 0 NOT NULL,
    archived_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    assignee_user_id text DEFAULT ''::text NOT NULL,
    is_ephemeral integer DEFAULT 0 NOT NULL,
    parent_id text DEFAULT ''::text,
    flag_note text DEFAULT ''::text NOT NULL,
    executor_actor_user_id text DEFAULT ''::text NOT NULL,
    assignment_generation integer DEFAULT 0 NOT NULL,
    origin text DEFAULT 'manual'::text,
    project_id text DEFAULT ''::text,
    labels text DEFAULT '[]'::text,
    identifier text,
    archived_by_cascade_id text DEFAULT ''::text,
    external_id text COLLATE pg_catalog."C",
    external_id_settled_at timestamp without time zone,
    checkout_agent_id text,
    checkout_at timestamp without time zone,
    checkout_run_id text,
    CONSTRAINT tasks_priority_check CHECK ((priority = ANY (ARRAY['critical'::text, 'high'::text, 'medium'::text, 'low'::text])))
);


--
-- Name: telemetry_activations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.telemetry_activations (
    contract_key text NOT NULL,
    contract_version integer NOT NULL,
    activated_at timestamp without time zone NOT NULL
);


--
-- Name: turn_change_content_leases; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_change_content_leases (
    id text NOT NULL,
    change_set_id text NOT NULL,
    expires_at timestamp without time zone NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: turn_change_content_links; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_change_content_links (
    file_change_id text NOT NULL,
    variant text NOT NULL,
    content_id text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT turn_change_content_links_variant_check CHECK ((variant = ANY (ARRAY['canonical_patch'::text, 'filtered_patch'::text, 'old_rendering'::text, 'new_rendering'::text])))
);


--
-- Name: turn_change_contents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_change_contents (
    id text NOT NULL,
    digest text NOT NULL,
    codec text NOT NULL,
    uncompressed_bytes bigint NOT NULL,
    payload_bytes bytea NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT turn_change_contents_uncompressed_bytes_check CHECK ((uncompressed_bytes >= 0))
);


--
-- Name: turn_change_sets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_change_sets (
    id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    turn_id text NOT NULL,
    task_environment_id text NOT NULL,
    revision bigint DEFAULT 1 NOT NULL,
    runtime_execution_id text DEFAULT ''::text NOT NULL,
    startup_attempt_id text DEFAULT ''::text NOT NULL,
    prompt_generation bigint DEFAULT 0 NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    route_generation bigint DEFAULT 0 NOT NULL,
    capture_enabled boolean DEFAULT false NOT NULL,
    start_accepted boolean DEFAULT false NOT NULL,
    complete boolean DEFAULT false NOT NULL,
    summary_complete boolean DEFAULT false NOT NULL,
    content_complete boolean DEFAULT false NOT NULL,
    settings_user_id text DEFAULT ''::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    settings_revision bigint DEFAULT 0 NOT NULL,
    resolution_kind text DEFAULT ''::text NOT NULL,
    availability text DEFAULT 'pending'::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    turn_ordinal bigint DEFAULT 0 NOT NULL,
    terminal_at timestamp without time zone,
    terminal_outcome text DEFAULT ''::text NOT NULL,
    final_assistant_message_id text DEFAULT ''::text NOT NULL,
    terminal_capture_started_at timestamp without time zone,
    terminal_capture_execution_id text DEFAULT ''::text NOT NULL,
    terminal_capture_startup_attempt_id text DEFAULT ''::text NOT NULL,
    terminal_capture_prompt_generation bigint DEFAULT 0 NOT NULL,
    terminal_capture_environment_id text DEFAULT ''::text NOT NULL,
    terminal_capture_outcome text DEFAULT ''::text NOT NULL,
    terminal_capture_final_message_id text DEFAULT ''::text NOT NULL,
    fallback_anchor text DEFAULT ''::text NOT NULL,
    file_count bigint DEFAULT 0 NOT NULL,
    added_lines bigint,
    deleted_lines bigint,
    binary_file_count bigint DEFAULT 0 NOT NULL,
    unknown_count_file_count bigint DEFAULT 0 NOT NULL,
    repository_count bigint DEFAULT 0 NOT NULL,
    retain_until timestamp without time zone,
    expiry_reason text DEFAULT ''::text NOT NULL,
    content_bytes bigint DEFAULT 0 NOT NULL,
    overlap_intervals_json text DEFAULT '[]'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT turn_change_sets_availability_check CHECK ((availability = ANY (ARRAY['pending'::text, 'ready'::text, 'unavailable'::text, 'failed'::text, 'expired'::text]))),
    CONSTRAINT turn_change_sets_revision_check CHECK ((revision > 0))
);


--
-- Name: turn_file_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_file_changes (
    id text NOT NULL,
    repository_change_id text NOT NULL,
    checkout_id text NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    path_bytes bytea NOT NULL,
    old_path text,
    old_path_bytes bytea,
    kind text NOT NULL,
    old_blob_oid text DEFAULT ''::text NOT NULL,
    new_blob_oid text DEFAULT ''::text NOT NULL,
    old_mode text DEFAULT ''::text NOT NULL,
    new_mode text DEFAULT ''::text NOT NULL,
    submodule boolean DEFAULT false NOT NULL,
    is_binary boolean DEFAULT false NOT NULL,
    added_lines bigint,
    deleted_lines bigint,
    canonical_content_id text DEFAULT ''::text NOT NULL,
    filtered_content_id text DEFAULT ''::text NOT NULL,
    old_content_id text DEFAULT ''::text NOT NULL,
    new_content_id text DEFAULT ''::text NOT NULL,
    content_availability text DEFAULT 'pending'::text NOT NULL,
    content_reason text DEFAULT ''::text NOT NULL,
    content_truncated boolean DEFAULT false NOT NULL,
    canonical_content_bytes bigint DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT turn_file_changes_content_availability_check CHECK ((content_availability = ANY (ARRAY['pending'::text, 'ready'::text, 'unavailable'::text, 'failed'::text, 'expired'::text]))),
    CONSTRAINT turn_file_changes_kind_check CHECK ((kind = ANY (ARRAY['added'::text, 'deleted'::text, 'modified'::text, 'renamed'::text, 'copied'::text, 'mode_changed'::text, 'type_changed'::text])))
);


--
-- Name: turn_history_cleanup_intents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_history_cleanup_intents (
    id text NOT NULL,
    source_id text DEFAULT ''::text NOT NULL,
    start_ref text DEFAULT ''::text NOT NULL,
    end_ref text DEFAULT ''::text NOT NULL,
    start_commit_oid text DEFAULT ''::text NOT NULL,
    end_commit_oid text DEFAULT ''::text NOT NULL,
    change_set_id text DEFAULT ''::text NOT NULL,
    checkout_id text DEFAULT ''::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    source_git_dir text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: turn_repository_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.turn_repository_changes (
    id text NOT NULL,
    change_set_id text NOT NULL,
    checkout_id text NOT NULL,
    environment_repo_id text DEFAULT ''::text NOT NULL,
    task_repository_id text DEFAULT ''::text NOT NULL,
    repository_id text DEFAULT ''::text NOT NULL,
    worktree_id text DEFAULT ''::text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    repository_subpath text DEFAULT ''::text NOT NULL,
    start_commit_oid text DEFAULT ''::text NOT NULL,
    start_tree_oid text DEFAULT ''::text NOT NULL,
    end_commit_oid text DEFAULT ''::text NOT NULL,
    end_tree_oid text DEFAULT ''::text NOT NULL,
    hash_algorithm text DEFAULT ''::text NOT NULL,
    start_captured_at timestamp without time zone,
    end_captured_at timestamp without time zone,
    start_ref text DEFAULT ''::text NOT NULL,
    end_ref text DEFAULT ''::text NOT NULL,
    availability text DEFAULT 'pending'::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    cleanup_pending boolean DEFAULT false NOT NULL,
    content_source text DEFAULT ''::text NOT NULL,
    source_git_dir text DEFAULT ''::text NOT NULL,
    preservation_state text DEFAULT ''::text NOT NULL,
    preservation_reason text DEFAULT ''::text NOT NULL,
    preservation_attempts bigint DEFAULT 0 NOT NULL,
    preservation_bytes bigint DEFAULT 0 NOT NULL,
    preservation_receipt text DEFAULT ''::text NOT NULL,
    enumeration_complete boolean DEFAULT false NOT NULL,
    comparison_complete boolean DEFAULT false NOT NULL,
    content_complete boolean DEFAULT false NOT NULL,
    start_provenance_json text DEFAULT ''::text NOT NULL,
    end_provenance_json text DEFAULT ''::text NOT NULL,
    comparison_version bigint DEFAULT 0 NOT NULL,
    comparison_basis text DEFAULT ''::text NOT NULL,
    comparison_reason text DEFAULT ''::text NOT NULL,
    effective_start_commit_oid text DEFAULT ''::text NOT NULL,
    effective_start_tree_oid text DEFAULT ''::text NOT NULL,
    effective_end_commit_oid text DEFAULT ''::text NOT NULL,
    effective_end_tree_oid text DEFAULT ''::text NOT NULL,
    comparison_ref text DEFAULT ''::text NOT NULL,
    export_state text DEFAULT ''::text NOT NULL,
    export_cursor bigint DEFAULT 0 NOT NULL,
    export_attempts bigint DEFAULT 0 NOT NULL,
    export_next_attempt_at timestamp without time zone,
    export_bytes bigint DEFAULT 0 NOT NULL,
    export_reason text DEFAULT ''::text NOT NULL,
    export_claim_owner text DEFAULT ''::text NOT NULL,
    export_claim_token bigint DEFAULT 0 NOT NULL,
    export_claim_expires_at timestamp without time zone,
    export_fingerprint text DEFAULT ''::text NOT NULL,
    overlap_intervals_json text DEFAULT '[]'::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    preservation_deadline timestamp without time zone,
    CONSTRAINT turn_repository_changes_availability_check CHECK ((availability = ANY (ARRAY['pending'::text, 'ready'::text, 'unavailable'::text, 'failed'::text, 'expired'::text])))
);


--
-- Name: unit_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.unit_members (
    unit_id text NOT NULL,
    user_id text NOT NULL,
    role text NOT NULL,
    added_by text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL
);


--
-- Name: usage_canonical_facts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_canonical_facts (
    scope_id text NOT NULL,
    generation text NOT NULL,
    build_id text NOT NULL,
    fact_key text NOT NULL,
    work_key text NOT NULL,
    subject_id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    coverage_kind text NOT NULL,
    coverage_start timestamp without time zone,
    coverage_end timestamp without time zone,
    source_date text NOT NULL,
    calendar text NOT NULL,
    model text NOT NULL,
    provider text NOT NULL,
    token_source text NOT NULL,
    cost_source text NOT NULL,
    payload text NOT NULL,
    collected_at timestamp without time zone,
    segment_key text DEFAULT ''::text NOT NULL,
    bundle_key text DEFAULT ''::text NOT NULL
);


--
-- Name: usage_collection_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_bindings (
    sequence bigint NOT NULL,
    binding_id text NOT NULL,
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    task_incarnation_id text NOT NULL,
    session_incarnation_id text NOT NULL,
    external_session_id text NOT NULL,
    session_started_at text,
    session_ended_at text,
    coverage_start text,
    coverage_end text,
    actor_id text NOT NULL,
    actor_status text NOT NULL,
    actor_kind text NOT NULL,
    fingerprint text NOT NULL,
    source_scope_status text DEFAULT 'unknown'::text NOT NULL
);


--
-- Name: usage_collection_bindings_sequence_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.usage_collection_bindings_sequence_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: usage_collection_bindings_sequence_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.usage_collection_bindings_sequence_seq OWNED BY public.usage_collection_bindings.sequence;


--
-- Name: usage_collection_contexts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_contexts (
    context_id text NOT NULL,
    scope_id text NOT NULL,
    workspace_id text NOT NULL,
    trusted integer NOT NULL,
    mixed integer NOT NULL,
    evidence text DEFAULT 'creation'::text NOT NULL
);


--
-- Name: usage_collection_current_targets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_current_targets (
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    binding_id text NOT NULL,
    task_id text NOT NULL,
    session_id text NOT NULL,
    external_session_id text NOT NULL
);


--
-- Name: usage_collection_grants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_grants (
    source text NOT NULL,
    binding_id text NOT NULL,
    scope_id text NOT NULL
);


--
-- Name: usage_collection_guard_erasure; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_guard_erasure (
    scope_id text NOT NULL,
    last_sequence bigint DEFAULT 0 NOT NULL,
    complete integer DEFAULT 0 NOT NULL
);


--
-- Name: usage_collection_guard_workspaces; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_guard_workspaces (
    workspace_hash text NOT NULL,
    source_hash text NOT NULL
);


--
-- Name: usage_collection_preparation; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_preparation (
    scope_id text NOT NULL,
    last_key text NOT NULL
);


--
-- Name: usage_collection_snapshots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_snapshots (
    snapshot_id text NOT NULL,
    source text NOT NULL,
    workspace_id text NOT NULL,
    scope_id text NOT NULL,
    upper_bound bigint NOT NULL
);


--
-- Name: usage_collection_source_guards; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_collection_source_guards (
    source_hash text NOT NULL,
    scope_hash text NOT NULL,
    mixed integer DEFAULT 0 NOT NULL,
    erased integer DEFAULT 0 NOT NULL
);


--
-- Name: usage_daily_summaries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_daily_summaries (
    scope_id text NOT NULL,
    generation text NOT NULL,
    summary_key text NOT NULL,
    metric_kind text NOT NULL,
    actor_id text NOT NULL,
    actor_status text NOT NULL,
    actor_kind text NOT NULL,
    source text NOT NULL,
    model text NOT NULL,
    provider text NOT NULL,
    agent_client text NOT NULL,
    semantics text NOT NULL,
    currency text NOT NULL,
    calendar text NOT NULL,
    usage_date text NOT NULL,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    total_tokens bigint,
    source_total_tokens bigint,
    turns bigint,
    cost_subcents bigint,
    rate_tokens bigint,
    input_missing bigint NOT NULL,
    output_missing bigint NOT NULL,
    cache_read_missing bigint NOT NULL,
    cache_write_missing bigint NOT NULL,
    reasoning_missing bigint NOT NULL,
    total_missing bigint NOT NULL,
    source_total_missing bigint NOT NULL,
    turns_missing bigint NOT NULL,
    cost_missing bigint NOT NULL,
    rate_missing bigint NOT NULL,
    token_count bigint NOT NULL,
    cost_count bigint NOT NULL,
    partial_count bigint NOT NULL,
    estimated_count bigint NOT NULL,
    stale_count bigint NOT NULL,
    cost_basis text NOT NULL
);


--
-- Name: usage_dirty_partitions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_dirty_partitions (
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    partition_key text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_execution_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_execution_bindings (
    binding_id text NOT NULL,
    binding_kind text NOT NULL,
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    task_incarnation_id text DEFAULT ''::text NOT NULL,
    session_id text NOT NULL,
    session_incarnation_id text NOT NULL,
    turn_id text DEFAULT ''::text NOT NULL,
    execution_id text DEFAULT ''::text NOT NULL,
    parent_binding_id text DEFAULT ''::text NOT NULL,
    actor_id text DEFAULT ''::text NOT NULL,
    actor_status text NOT NULL,
    actor_kind text NOT NULL,
    actor_source text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: usage_history_migration_gaps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_history_migration_gaps (
    source_key text NOT NULL,
    record_key text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    organization_id text DEFAULT ''::text NOT NULL,
    reason text NOT NULL,
    detected_at timestamp without time zone NOT NULL
);


--
-- Name: usage_history_migration_state; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_history_migration_state (
    source_key text NOT NULL,
    high_water text NOT NULL,
    last_key text DEFAULT ''::text NOT NULL,
    complete integer DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_history_schema_version; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_history_schema_version (
    version_key text NOT NULL,
    version bigint NOT NULL
);


--
-- Name: usage_legacy_adoptions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_legacy_adoptions (
    scope_id text NOT NULL,
    workspace_id text NOT NULL,
    task_id text NOT NULL,
    task_created_at timestamp without time zone NOT NULL,
    session_id text NOT NULL,
    native_upper_bound bigint NOT NULL
);


--
-- Name: usage_lifetime_summaries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_lifetime_summaries (
    scope_id text NOT NULL,
    generation text NOT NULL,
    summary_key text NOT NULL,
    metric_kind text NOT NULL,
    actor_id text NOT NULL,
    actor_status text NOT NULL,
    actor_kind text NOT NULL,
    source text NOT NULL,
    model text NOT NULL,
    provider text NOT NULL,
    agent_client text NOT NULL,
    semantics text NOT NULL,
    currency text NOT NULL,
    calendar text NOT NULL,
    usage_date text NOT NULL,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    total_tokens bigint,
    source_total_tokens bigint,
    turns bigint,
    cost_subcents bigint,
    rate_tokens bigint,
    input_missing bigint NOT NULL,
    output_missing bigint NOT NULL,
    cache_read_missing bigint NOT NULL,
    cache_write_missing bigint NOT NULL,
    reasoning_missing bigint NOT NULL,
    total_missing bigint NOT NULL,
    source_total_missing bigint NOT NULL,
    turns_missing bigint NOT NULL,
    cost_missing bigint NOT NULL,
    rate_missing bigint NOT NULL,
    token_count bigint NOT NULL,
    cost_count bigint NOT NULL,
    partial_count bigint NOT NULL,
    estimated_count bigint NOT NULL,
    stale_count bigint NOT NULL,
    cost_basis text NOT NULL
);


--
-- Name: usage_live_links; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_live_links (
    source_table text NOT NULL,
    observation_id text NOT NULL,
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    live_task_id text,
    live_session_id text
);


--
-- Name: usage_observation_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_observation_items (
    source text NOT NULL,
    item_id text NOT NULL,
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    binding_id text NOT NULL,
    source_table text DEFAULT ''::text NOT NULL,
    observation_id text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    payload_digest text DEFAULT ''::text NOT NULL,
    retired integer DEFAULT 0 NOT NULL,
    set_id text DEFAULT ''::text NOT NULL,
    set_revision bigint DEFAULT 0 NOT NULL
);


--
-- Name: usage_observation_sets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_observation_sets (
    source text NOT NULL,
    binding_id text NOT NULL,
    scope_id text NOT NULL,
    set_id text NOT NULL,
    revision bigint NOT NULL,
    payload_digest text NOT NULL
);


--
-- Name: usage_preservation_cursors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_preservation_cursors (
    fence_id text NOT NULL,
    source_key text NOT NULL,
    high_water text NOT NULL,
    last_key text DEFAULT ''::text NOT NULL,
    complete integer DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_preservation_fences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_preservation_fences (
    fence_id text NOT NULL,
    fence_kind text NOT NULL,
    workspace_id text NOT NULL,
    organization_id text DEFAULT ''::text NOT NULL,
    task_id text NOT NULL,
    task_created_at timestamp without time zone NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    session_incarnation_id text DEFAULT ''::text NOT NULL,
    state text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_projection_applied; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_applied (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    build_id text NOT NULL,
    commit_sequence bigint NOT NULL
);


--
-- Name: usage_projection_builds; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_builds (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    build_id text NOT NULL,
    state text NOT NULL
);


--
-- Name: usage_projection_checkpoints; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_checkpoints (
    scope_id text NOT NULL,
    generation text NOT NULL,
    source_table text NOT NULL,
    upper_bound text NOT NULL,
    last_key text DEFAULT ''::text NOT NULL,
    complete integer DEFAULT 0 NOT NULL
);


--
-- Name: usage_projection_contributions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_contributions (
    scope_id text NOT NULL,
    generation text NOT NULL,
    build_id text NOT NULL,
    fact_key text NOT NULL,
    work_key text NOT NULL,
    summary_key text NOT NULL,
    coverage_kind text NOT NULL,
    coverage_start timestamp without time zone,
    coverage_end timestamp without time zone,
    metric_kind text NOT NULL,
    actor_id text NOT NULL,
    actor_status text NOT NULL,
    actor_kind text NOT NULL,
    source text NOT NULL,
    model text NOT NULL,
    provider text NOT NULL,
    agent_client text NOT NULL,
    semantics text NOT NULL,
    currency text NOT NULL,
    calendar text NOT NULL,
    usage_date text NOT NULL,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    total_tokens bigint,
    source_total_tokens bigint,
    turns bigint,
    cost_subcents bigint,
    rate_tokens bigint,
    partial integer NOT NULL,
    estimated integer NOT NULL,
    stale integer NOT NULL,
    cost_basis text NOT NULL
);


--
-- Name: usage_projection_generations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_generations (
    scope_id text NOT NULL,
    generation text NOT NULL,
    state text NOT NULL,
    start_sequence bigint NOT NULL,
    replay_sequence bigint NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    fact_count bigint DEFAULT 0 NOT NULL,
    dated_count bigint DEFAULT 0 NOT NULL,
    lifetime_count bigint DEFAULT 0 NOT NULL,
    interval_count bigint DEFAULT 0 NOT NULL,
    native_count bigint DEFAULT 0 NOT NULL,
    earliest timestamp without time zone,
    latest timestamp without time zone,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    work_version bigint DEFAULT 0 NOT NULL,
    collected_at timestamp without time zone
);


--
-- Name: usage_projection_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_history (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    fact_count bigint NOT NULL,
    dated_count bigint NOT NULL,
    lifetime_count bigint NOT NULL,
    interval_count bigint NOT NULL,
    native_count bigint NOT NULL,
    earliest timestamp without time zone,
    latest timestamp without time zone,
    provider_options_ready integer DEFAULT 0 NOT NULL,
    provider_options_version integer DEFAULT 0 NOT NULL,
    provider_options_build_id text DEFAULT ''::text NOT NULL,
    provider_options_cursor text DEFAULT ''::text NOT NULL,
    provider_options_phase text DEFAULT 'clear'::text NOT NULL,
    collected_at timestamp without time zone
);


--
-- Name: usage_projection_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_items (
    scope_id text NOT NULL,
    generation text NOT NULL,
    source_table text NOT NULL,
    source_id text NOT NULL,
    commit_sequence bigint NOT NULL,
    tombstone integer NOT NULL
);


--
-- Name: usage_projection_log; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_log (
    scope_id text NOT NULL,
    commit_sequence bigint NOT NULL,
    payload text NOT NULL,
    publication_group text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: usage_projection_partitions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_partitions (
    scope_id text NOT NULL,
    work_key text NOT NULL,
    subject_id text NOT NULL,
    commit_sequence bigint NOT NULL
);


--
-- Name: usage_projection_provider_options; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_provider_options (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    model text NOT NULL,
    source text NOT NULL,
    provider text NOT NULL
);


--
-- Name: usage_projection_replay_groups; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_replay_groups (
    scope_id text NOT NULL,
    generation text NOT NULL,
    group_id text NOT NULL,
    work_key text NOT NULL
);


--
-- Name: usage_projection_resolutions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_resolutions (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    payload text NOT NULL
);


--
-- Name: usage_projection_scopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_scopes (
    scope_id text NOT NULL,
    commit_sequence bigint DEFAULT 0 NOT NULL,
    active_generation text DEFAULT ''::text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    native_accounting_source_version integer DEFAULT 0 NOT NULL,
    native_accounting_required_sequence bigint DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_projection_source_versions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_source_versions (
    scope_id text NOT NULL,
    source_table text NOT NULL,
    source_id text NOT NULL,
    commit_sequence bigint NOT NULL,
    tombstone integer NOT NULL
);


--
-- Name: usage_projection_summary_queue; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_summary_queue (
    scope_id text NOT NULL,
    generation text NOT NULL,
    summary_key text NOT NULL
);


--
-- Name: usage_projection_work; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_projection_work (
    scope_id text NOT NULL,
    generation text NOT NULL,
    work_key text NOT NULL,
    subject_id text NOT NULL,
    requested_sequence bigint NOT NULL,
    selection_sequence bigint DEFAULT '-1'::integer NOT NULL,
    cursor text DEFAULT ''::text NOT NULL,
    build_id text DEFAULT ''::text NOT NULL,
    state text DEFAULT 'pending'::text NOT NULL,
    publish_group text DEFAULT ''::text NOT NULL
);


--
-- Name: usage_scope_fences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_scope_fences (
    fence_kind text NOT NULL,
    fence_id text NOT NULL,
    state text NOT NULL,
    generation bigint NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: usage_scopes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_scopes (
    scope_id text NOT NULL,
    workspace_id text NOT NULL,
    organization_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    work_version bigint DEFAULT 1 NOT NULL,
    work_pending integer DEFAULT 1 NOT NULL,
    segment_version integer DEFAULT 0 NOT NULL,
    projection_registered integer DEFAULT 0 NOT NULL
);


--
-- Name: usage_subjects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_subjects (
    subject_id text NOT NULL,
    scope_id text NOT NULL,
    task_id text NOT NULL,
    task_incarnation_id text DEFAULT ''::text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    session_incarnation_id text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    work_repair_pending integer DEFAULT 0 NOT NULL,
    work_repair_after_table text DEFAULT ''::text NOT NULL,
    work_repair_after_id text DEFAULT ''::text NOT NULL,
    work_repair_new_work text DEFAULT ''::text NOT NULL
);


--
-- Name: usage_work_identities; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.usage_work_identities (
    scope_id text NOT NULL,
    subject_id text NOT NULL,
    scheme text NOT NULL,
    authority text NOT NULL,
    external_id text NOT NULL,
    event_id text NOT NULL
);


--
-- Name: user_agent_profile_recent_use; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_agent_profile_recent_use (
    user_id text NOT NULL,
    context text NOT NULL,
    profile_ids text DEFAULT '[]'::text NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: user_terminals; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_terminals (
    id text NOT NULL,
    task_id text NOT NULL,
    environment_id text NOT NULL,
    seq integer NOT NULL,
    custom_name text,
    state text DEFAULT 'open'::text NOT NULL,
    initial_command text DEFAULT ''::text NOT NULL,
    working_dir text DEFAULT ''::text NOT NULL,
    initial_command_once boolean DEFAULT false NOT NULL,
    initial_command_consumed boolean DEFAULT false NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id text NOT NULL,
    email text NOT NULL,
    display_name text DEFAULT ''::text NOT NULL,
    role text DEFAULT 'admin'::text NOT NULL,
    org_id text DEFAULT ''::text NOT NULL,
    is_operator integer DEFAULT 0 NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    settings text DEFAULT '{}'::text NOT NULL,
    settings_revision bigint DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: utility_agent_calls; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.utility_agent_calls (
    id text NOT NULL,
    utility_id text NOT NULL,
    session_id text DEFAULT ''::text NOT NULL,
    resolved_prompt text DEFAULT ''::text NOT NULL,
    response text DEFAULT ''::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    execution_profile_id text DEFAULT ''::text NOT NULL,
    prompt_tokens integer DEFAULT 0 NOT NULL,
    response_tokens integer DEFAULT 0 NOT NULL,
    duration_ms integer DEFAULT 0 NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    completed_at timestamp without time zone
);


--
-- Name: utility_agents; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.utility_agents (
    id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    prompt text NOT NULL,
    agent_id text DEFAULT 'claude-acp'::text NOT NULL,
    model text DEFAULT ''::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    profile_binding_state text DEFAULT 'explicit'::text NOT NULL,
    builtin integer DEFAULT 0 NOT NULL,
    enabled integer DEFAULT 1 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: webpush_subscriptions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.webpush_subscriptions (
    id text NOT NULL,
    user_id text NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    last_used_at timestamp without time zone
);


--
-- Name: webpush_vapid_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.webpush_vapid_keys (
    id integer NOT NULL,
    private_key text NOT NULL,
    public_key text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    CONSTRAINT webpush_vapid_keys_id_check CHECK ((id = 1))
);


--
-- Name: workflow_step_decisions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_step_decisions (
    id text NOT NULL,
    task_id text NOT NULL,
    step_id text NOT NULL,
    participant_id text NOT NULL,
    decision text NOT NULL,
    note text DEFAULT ''::text,
    decided_at timestamp without time zone NOT NULL,
    superseded_at timestamp without time zone,
    decider_type text DEFAULT ''::text NOT NULL,
    decider_id text DEFAULT ''::text NOT NULL,
    role text DEFAULT ''::text NOT NULL,
    comment text DEFAULT ''::text NOT NULL
);


--
-- Name: workflow_step_entries; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_step_entries (
    id bigint NOT NULL,
    task_id text NOT NULL,
    step_id text NOT NULL,
    entry_seq integer NOT NULL,
    digest text NOT NULL,
    marker_positions text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: workflow_step_entries_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workflow_step_entries_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workflow_step_entries_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workflow_step_entries_id_seq OWNED BY public.workflow_step_entries.id;


--
-- Name: workflow_step_entry_markers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_step_entry_markers (
    id bigint NOT NULL,
    entry_id integer NOT NULL,
    "position" integer NOT NULL,
    kind text NOT NULL,
    state text NOT NULL,
    operation_id text,
    error text,
    claimed_at timestamp without time zone,
    completed_at timestamp without time zone
);


--
-- Name: workflow_step_entry_markers_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.workflow_step_entry_markers_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: workflow_step_entry_markers_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.workflow_step_entry_markers_id_seq OWNED BY public.workflow_step_entry_markers.id;


--
-- Name: workflow_step_participants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_step_participants (
    id text NOT NULL,
    step_id text DEFAULT ''::text NOT NULL,
    task_id text DEFAULT ''::text NOT NULL,
    role text DEFAULT ''::text NOT NULL,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    decision_required integer DEFAULT 0 NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone DEFAULT '1970-01-01 00:00:00'::timestamp without time zone NOT NULL,
    provenance text DEFAULT 'manual'::text NOT NULL
);


--
-- Name: workflow_steps; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_steps (
    id text NOT NULL,
    workflow_id text DEFAULT ''::text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    "position" integer DEFAULT 0 NOT NULL,
    color text,
    prompt text,
    events text,
    allow_manual_move integer DEFAULT 1,
    is_start_step integer DEFAULT 0,
    show_in_command_panel integer DEFAULT 1,
    auto_archive_after_hours integer DEFAULT 0,
    agent_profile_id text DEFAULT ''::text NOT NULL,
    profile_session_start_policy text DEFAULT 'reuse'::text NOT NULL,
    profile_session_end_policy text DEFAULT 'park'::text NOT NULL,
    disable_unclassified_fallback integer DEFAULT 0 NOT NULL,
    stage_type text DEFAULT 'custom'::text NOT NULL,
    session_target text,
    auto_advance_requires_signal integer DEFAULT 0 NOT NULL,
    cancel_triggers_turn_complete integer DEFAULT 0 NOT NULL,
    wip_limit integer DEFAULT 0 NOT NULL,
    pull_from_step_id text DEFAULT ''::text NOT NULL,
    complete_task_on_enter integer DEFAULT 0 NOT NULL,
    order_revision integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: workflow_sync_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_sync_configs (
    workspace_id text NOT NULL,
    repo_owner text NOT NULL,
    repo_name text NOT NULL,
    branch text DEFAULT 'main'::text NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    interval_seconds integer DEFAULT 300 NOT NULL,
    poll_enabled integer DEFAULT 1 NOT NULL,
    last_synced_at timestamp with time zone,
    last_ok integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    last_warnings text DEFAULT '[]'::text NOT NULL,
    last_blocked_workflows text DEFAULT '[]'::text NOT NULL,
    last_hash text DEFAULT ''::text NOT NULL,
    consecutive_failures integer DEFAULT 0 NOT NULL,
    last_error_class text DEFAULT ''::text NOT NULL,
    poll_suspended boolean DEFAULT false NOT NULL,
    poll_suspension_reason text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    provider text DEFAULT 'github'::text NOT NULL,
    project_path text DEFAULT ''::text NOT NULL,
    github_host text DEFAULT 'github.com'::text NOT NULL,
    failure_class text DEFAULT ''::text NOT NULL,
    next_retry_at timestamp with time zone,
    config_fingerprint text DEFAULT ''::text NOT NULL,
    credential_fingerprint text DEFAULT ''::text NOT NULL
);


--
-- Name: workflow_templates; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflow_templates (
    id text NOT NULL,
    name text NOT NULL,
    description text,
    is_system integer DEFAULT 0,
    steps text NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: workflows; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workflows (
    id text NOT NULL,
    workspace_id text DEFAULT ''::text NOT NULL,
    workflow_template_id text DEFAULT ''::text,
    name text NOT NULL,
    description text DEFAULT ''::text,
    prompt text DEFAULT ''::text NOT NULL,
    hidden integer DEFAULT 0 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    agent_profile_id text DEFAULT ''::text,
    is_system integer DEFAULT 0,
    style text DEFAULT 'kanban'::text NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    source_path text DEFAULT ''::text NOT NULL,
    auto_approve_fork_ci boolean DEFAULT false NOT NULL,
    created_by_user_id text DEFAULT ''::text NOT NULL
);


--
-- Name: workspace_agent_profile_mcp_selections; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_agent_profile_mcp_selections (
    workspace_id text NOT NULL,
    profile_id text NOT NULL,
    mcp_server_id text NOT NULL
);


--
-- Name: workspace_builtin_mcp_policies; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_builtin_mcp_policies (
    workspace_id text NOT NULL,
    schema_version integer NOT NULL,
    revision bigint NOT NULL,
    packages_json text NOT NULL,
    updated_by text NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT workspace_builtin_mcp_policies_revision_check CHECK ((revision > 0))
);


--
-- Name: workspace_collaboration_grants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_collaboration_grants (
    caller_task_id text NOT NULL,
    source_workspace_id text NOT NULL,
    target_workspace_id text NOT NULL,
    can_read integer DEFAULT 0 NOT NULL,
    can_report integer DEFAULT 0 NOT NULL,
    can_prompt integer DEFAULT 0 NOT NULL,
    can_control integer DEFAULT 0 NOT NULL,
    updated_by text NOT NULL,
    updated_at timestamp without time zone NOT NULL
);


--
-- Name: workspace_inventory_recovery_receipts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_inventory_recovery_receipts (
    id text NOT NULL,
    task_id text NOT NULL,
    workspace_id text NOT NULL,
    session_id text NOT NULL,
    task_environment_id text NOT NULL,
    task_repository_id text NOT NULL,
    environment_repo_id text NOT NULL,
    repository_id text NOT NULL,
    idempotency_key text NOT NULL,
    request_hash text NOT NULL,
    result_code text NOT NULL,
    receipt_json text NOT NULL,
    post_repair_matched boolean DEFAULT false NOT NULL,
    post_repair_verified_at timestamp without time zone,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: workspace_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_members (
    workspace_id text NOT NULL,
    user_id text NOT NULL,
    role text DEFAULT 'collaborator'::text NOT NULL,
    added_by text DEFAULT ''::text NOT NULL,
    created_at timestamp without time zone NOT NULL
);


--
-- Name: workspace_profile_secret_bindings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspace_profile_secret_bindings (
    workspace_id text NOT NULL,
    slot_id text NOT NULL,
    profile_kind text NOT NULL,
    profile_id text NOT NULL,
    secret_id text DEFAULT ''::text NOT NULL,
    revision bigint NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT workspace_profile_secret_bindings_profile_kind_check CHECK ((profile_kind = ANY (ARRAY['agent'::text, 'executor'::text]))),
    CONSTRAINT workspace_profile_secret_bindings_revision_check CHECK ((revision > 0))
);


--
-- Name: workspaces; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.workspaces (
    id text NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text,
    owner_id text DEFAULT ''::text,
    ownership_revision bigint DEFAULT 1 NOT NULL,
    org_id text DEFAULT ''::text NOT NULL,
    default_executor_id text DEFAULT ''::text,
    default_environment_id text DEFAULT ''::text,
    default_agent_profile_id text DEFAULT ''::text,
    default_config_agent_profile_id text DEFAULT ''::text,
    acp_idle_suspension_enabled boolean DEFAULT false NOT NULL,
    acp_idle_timeout_minutes integer DEFAULT 120 NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    unit_id text DEFAULT ''::text NOT NULL,
    task_prefix text DEFAULT 'KAN'::text,
    task_sequence integer DEFAULT 0,
    office_workflow_id text DEFAULT ''::text,
    CONSTRAINT workspaces_acp_idle_timeout_minutes_check CHECK ((acp_idle_timeout_minutes > 0))
);


--
-- Name: coordinator_turn_calls id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_turn_calls ALTER COLUMN id SET DEFAULT nextval('public.coordinator_turn_calls_id_seq'::regclass);


--
-- Name: session_step_history id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_step_history ALTER COLUMN id SET DEFAULT nextval('public.session_step_history_id_seq'::regclass);


--
-- Name: task_conversation_documents document_id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_conversation_documents ALTER COLUMN document_id SET DEFAULT nextval('public.task_conversation_documents_document_id_seq'::regclass);


--
-- Name: task_step_transitions id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_step_transitions ALTER COLUMN id SET DEFAULT nextval('public.task_step_transitions_id_seq'::regclass);


--
-- Name: task_usage_events id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_usage_events ALTER COLUMN id SET DEFAULT nextval('public.task_usage_events_id_seq'::regclass);


--
-- Name: usage_collection_bindings sequence; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_bindings ALTER COLUMN sequence SET DEFAULT nextval('public.usage_collection_bindings_sequence_seq'::regclass);


--
-- Name: workflow_step_entries id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entries ALTER COLUMN id SET DEFAULT nextval('public.workflow_step_entries_id_seq'::regclass);


--
-- Name: workflow_step_entry_markers id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entry_markers ALTER COLUMN id SET DEFAULT nextval('public.workflow_step_entry_markers_id_seq'::regclass);


--
-- Name: agent_continuation_summaries agent_continuation_summaries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_continuation_summaries
    ADD CONSTRAINT agent_continuation_summaries_pkey PRIMARY KEY (agent_profile_id, scope);


--
-- Name: agent_delivery_cleanup_jobs agent_delivery_cleanup_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_cleanup_jobs
    ADD CONSTRAINT agent_delivery_cleanup_jobs_pkey PRIMARY KEY (session_id, incarnation_id);


--
-- Name: agent_delivery_cursors agent_delivery_cursors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_cursors
    ADD CONSTRAINT agent_delivery_cursors_pkey PRIMARY KEY (stream_id);


--
-- Name: agent_delivery_effects agent_delivery_effects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_effects
    ADD CONSTRAINT agent_delivery_effects_pkey PRIMARY KEY (effect_key);


--
-- Name: agent_delivery_inbox agent_delivery_inbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_inbox
    ADD CONSTRAINT agent_delivery_inbox_pkey PRIMARY KEY (stream_id, sequence);


--
-- Name: agent_delivery_retention_state agent_delivery_retention_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_retention_state
    ADD CONSTRAINT agent_delivery_retention_state_pkey PRIMARY KEY (id);


--
-- Name: agent_delivery_submissions agent_delivery_submissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_delivery_submissions
    ADD CONSTRAINT agent_delivery_submissions_pkey PRIMARY KEY (id);


--
-- Name: agent_profile_mcp_configs agent_profile_mcp_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profile_mcp_configs
    ADD CONSTRAINT agent_profile_mcp_configs_pkey PRIMARY KEY (profile_id);


--
-- Name: agent_profile_orders agent_profile_orders_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profile_orders
    ADD CONSTRAINT agent_profile_orders_pkey PRIMARY KEY (agent_id);


--
-- Name: agent_profiles agent_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profiles
    ADD CONSTRAINT agent_profiles_pkey PRIMARY KEY (id);


--
-- Name: agent_wakeup_requests agent_wakeup_requests_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_wakeup_requests
    ADD CONSTRAINT agent_wakeup_requests_pkey PRIMARY KEY (id);


--
-- Name: agents agents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agents
    ADD CONSTRAINT agents_pkey PRIMARY KEY (id);


--
-- Name: auth_api_tokens auth_api_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_api_tokens
    ADD CONSTRAINT auth_api_tokens_pkey PRIMARY KEY (id);


--
-- Name: auth_api_tokens auth_api_tokens_token_sha256_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_api_tokens
    ADD CONSTRAINT auth_api_tokens_token_sha256_key UNIQUE (token_sha256);


--
-- Name: auth_external_agent_grants auth_external_agent_grants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_external_agent_grants
    ADD CONSTRAINT auth_external_agent_grants_pkey PRIMARY KEY (token_id);


--
-- Name: auth_hostname_cache auth_hostname_cache_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_hostname_cache
    ADD CONSTRAINT auth_hostname_cache_pkey PRIMARY KEY (ip);


--
-- Name: auth_identities auth_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_pkey PRIMARY KEY (id);


--
-- Name: auth_identities auth_identities_provider_subject_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_provider_subject_key UNIQUE (provider, subject);


--
-- Name: auth_identities auth_identities_user_id_provider_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_user_id_provider_key UNIQUE (user_id, provider);


--
-- Name: auth_invites auth_invites_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_invites
    ADD CONSTRAINT auth_invites_pkey PRIMARY KEY (id);


--
-- Name: auth_invites auth_invites_token_sha256_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_invites
    ADD CONSTRAINT auth_invites_token_sha256_key UNIQUE (token_sha256);


--
-- Name: auth_sessions auth_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_sessions
    ADD CONSTRAINT auth_sessions_pkey PRIMARY KEY (id);


--
-- Name: auth_sessions auth_sessions_token_sha256_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_sessions
    ADD CONSTRAINT auth_sessions_token_sha256_key UNIQUE (token_sha256);


--
-- Name: automation_credential_choices automation_credential_choices_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_credential_choices
    ADD CONSTRAINT automation_credential_choices_pkey PRIMARY KEY (automation_id, kind, profile_id, repository_id, env_key);


--
-- Name: automation_managed_schedule_operations automation_managed_schedule_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_managed_schedule_operations
    ADD CONSTRAINT automation_managed_schedule_operations_pkey PRIMARY KEY (operation_id);


--
-- Name: automation_pr_continuations automation_pr_continuations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_pr_continuations
    ADD CONSTRAINT automation_pr_continuations_pkey PRIMARY KEY (automation_id, pr_subject);


--
-- Name: automation_pr_observations automation_pr_observations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_pr_observations
    ADD CONSTRAINT automation_pr_observations_pkey PRIMARY KEY (trigger_id, repo_owner, repo_name, pr_number);


--
-- Name: automation_repositories automation_repositories_automation_id_repository_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_repositories
    ADD CONSTRAINT automation_repositories_automation_id_repository_id_key UNIQUE (automation_id, repository_id);


--
-- Name: automation_repositories automation_repositories_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_repositories
    ADD CONSTRAINT automation_repositories_pkey PRIMARY KEY (id);


--
-- Name: automation_retry_event_receipts automation_retry_event_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_event_receipts
    ADD CONSTRAINT automation_retry_event_receipts_pkey PRIMARY KEY (event_id);


--
-- Name: automation_retry_groups automation_retry_groups_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_groups
    ADD CONSTRAINT automation_retry_groups_pkey PRIMARY KEY (id);


--
-- Name: automation_retry_launch_protocols automation_retry_launch_protocols_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_launch_protocols
    ADD CONSTRAINT automation_retry_launch_protocols_pkey PRIMARY KEY (run_id);


--
-- Name: automation_retry_launches automation_retry_launches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_launches
    ADD CONSTRAINT automation_retry_launches_pkey PRIMARY KEY (run_id);


--
-- Name: automation_retry_outbox automation_retry_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_outbox
    ADD CONSTRAINT automation_retry_outbox_pkey PRIMARY KEY (event_id);


--
-- Name: automation_run_operations automation_run_operations_intent_id_group_generation_operat_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_operations
    ADD CONSTRAINT automation_run_operations_intent_id_group_generation_operat_key UNIQUE (intent_id, group_generation, operation_kind);


--
-- Name: automation_run_operations automation_run_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_operations
    ADD CONSTRAINT automation_run_operations_pkey PRIMARY KEY (operation_id);


--
-- Name: automation_run_task_intents automation_run_task_intents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_task_intents
    ADD CONSTRAINT automation_run_task_intents_pkey PRIMARY KEY (intent_id);


--
-- Name: automation_runs automation_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_runs
    ADD CONSTRAINT automation_runs_pkey PRIMARY KEY (id);


--
-- Name: automation_task_cleanup_jobs automation_task_cleanup_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_task_cleanup_jobs
    ADD CONSTRAINT automation_task_cleanup_jobs_pkey PRIMARY KEY (task_id);


--
-- Name: automation_triggers automation_triggers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_triggers
    ADD CONSTRAINT automation_triggers_pkey PRIMARY KEY (id);


--
-- Name: automation_webhook_bindings automation_webhook_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_bindings
    ADD CONSTRAINT automation_webhook_bindings_pkey PRIMARY KEY (id);


--
-- Name: automation_webhook_bindings automation_webhook_bindings_trigger_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_bindings
    ADD CONSTRAINT automation_webhook_bindings_trigger_id_key UNIQUE (trigger_id);


--
-- Name: automation_webhook_receipts automation_webhook_receipts_binding_id_identity_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_receipts
    ADD CONSTRAINT automation_webhook_receipts_binding_id_identity_key UNIQUE (binding_id, identity);


--
-- Name: automation_webhook_receipts automation_webhook_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_receipts
    ADD CONSTRAINT automation_webhook_receipts_pkey PRIMARY KEY (id);


--
-- Name: automation_webhook_secret_cleanup automation_webhook_secret_cleanup_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_secret_cleanup
    ADD CONSTRAINT automation_webhook_secret_cleanup_pkey PRIMARY KEY (secret_id);


--
-- Name: automations automations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automations
    ADD CONSTRAINT automations_pkey PRIMARY KEY (id);


--
-- Name: canvas_creation_authority canvas_creation_authority_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_creation_authority
    ADD CONSTRAINT canvas_creation_authority_pkey PRIMARY KEY (canvas_id);


--
-- Name: canvas_install_receipts canvas_install_receipts_canvas_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_install_receipts
    ADD CONSTRAINT canvas_install_receipts_canvas_id_key UNIQUE (canvas_id);


--
-- Name: canvas_install_receipts canvas_install_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_install_receipts
    ADD CONSTRAINT canvas_install_receipts_pkey PRIMARY KEY (preparation_id);


--
-- Name: canvas_lifecycle_admission canvas_lifecycle_admission_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_lifecycle_admission
    ADD CONSTRAINT canvas_lifecycle_admission_pkey PRIMARY KEY (id);


--
-- Name: canvas_lifecycle_metadata canvas_lifecycle_metadata_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_lifecycle_metadata
    ADD CONSTRAINT canvas_lifecycle_metadata_pkey PRIMARY KEY (id);


--
-- Name: canvas_lifecycle_metadata canvas_lifecycle_metadata_plugin_instance_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.canvas_lifecycle_metadata
    ADD CONSTRAINT canvas_lifecycle_metadata_plugin_instance_id_key UNIQUE (plugin_instance_id);


--
-- Name: clarification_inbox_sidecar clarification_inbox_sidecar_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.clarification_inbox_sidecar
    ADD CONSTRAINT clarification_inbox_sidecar_pkey PRIMARY KEY (user_id, pending_id);


--
-- Name: control_server_records control_server_records_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.control_server_records
    ADD CONSTRAINT control_server_records_pkey PRIMARY KEY (id);


--
-- Name: conversation_session_revisions conversation_session_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_session_revisions
    ADD CONSTRAINT conversation_session_revisions_pkey PRIMARY KEY (session_id);


--
-- Name: coordinator_activity coordinator_activity_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_activity
    ADD CONSTRAINT coordinator_activity_pkey PRIMARY KEY (id);


--
-- Name: coordinator_class_changes coordinator_class_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_class_changes
    ADD CONSTRAINT coordinator_class_changes_pkey PRIMARY KEY (id);


--
-- Name: coordinator_class_reviews coordinator_class_reviews_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_class_reviews
    ADD CONSTRAINT coordinator_class_reviews_pkey PRIMARY KEY (id);


--
-- Name: coordinator_dream_items coordinator_dream_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_dream_items
    ADD CONSTRAINT coordinator_dream_items_pkey PRIMARY KEY (id);


--
-- Name: coordinator_dream_ratings coordinator_dream_ratings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_dream_ratings
    ADD CONSTRAINT coordinator_dream_ratings_pkey PRIMARY KEY (item_id, user_id);


--
-- Name: coordinator_dreams coordinator_dreams_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_dreams
    ADD CONSTRAINT coordinator_dreams_pkey PRIMARY KEY (id);


--
-- Name: coordinator_feedback coordinator_feedback_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_feedback
    ADD CONSTRAINT coordinator_feedback_pkey PRIMARY KEY (id);


--
-- Name: coordinator_goals coordinator_goals_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_goals
    ADD CONSTRAINT coordinator_goals_pkey PRIMARY KEY (id);


--
-- Name: coordinator_moveback_seen coordinator_moveback_seen_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_moveback_seen
    ADD CONSTRAINT coordinator_moveback_seen_pkey PRIMARY KEY (history_row_id, coordinator_id);


--
-- Name: coordinator_outcomes coordinator_outcomes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_outcomes
    ADD CONSTRAINT coordinator_outcomes_pkey PRIMARY KEY (proposal_id);


--
-- Name: coordinator_pending_changes coordinator_pending_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_pending_changes
    ADD CONSTRAINT coordinator_pending_changes_pkey PRIMARY KEY (id);


--
-- Name: coordinator_pending_changes coordinator_pending_changes_proposal_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_pending_changes
    ADD CONSTRAINT coordinator_pending_changes_proposal_id_key UNIQUE (proposal_id);


--
-- Name: coordinator_proposals coordinator_proposals_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_proposals
    ADD CONSTRAINT coordinator_proposals_pkey PRIMARY KEY (id);


--
-- Name: coordinator_replay_results coordinator_replay_results_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_replay_results
    ADD CONSTRAINT coordinator_replay_results_pkey PRIMARY KEY (id);


--
-- Name: coordinator_stalls coordinator_stalls_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_stalls
    ADD CONSTRAINT coordinator_stalls_pkey PRIMARY KEY (task_id);


--
-- Name: coordinator_standing_orders coordinator_standing_orders_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_standing_orders
    ADD CONSTRAINT coordinator_standing_orders_pkey PRIMARY KEY (id);


--
-- Name: coordinator_turn_calls coordinator_turn_calls_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_turn_calls
    ADD CONSTRAINT coordinator_turn_calls_pkey PRIMARY KEY (id);


--
-- Name: coordinator_turn_snapshots coordinator_turn_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_turn_snapshots
    ADD CONSTRAINT coordinator_turn_snapshots_pkey PRIMARY KEY (hash);


--
-- Name: coordinator_turns coordinator_turns_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_turns
    ADD CONSTRAINT coordinator_turns_pkey PRIMARY KEY (id);


--
-- Name: coordinator_unattended_denials coordinator_unattended_denials_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_unattended_denials
    ADD CONSTRAINT coordinator_unattended_denials_pkey PRIMARY KEY (turn_id, pending_id);


--
-- Name: coordinator_unattended_turns coordinator_unattended_turns_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_unattended_turns
    ADD CONSTRAINT coordinator_unattended_turns_pkey PRIMARY KEY (id);


--
-- Name: coordinator_wakes coordinator_wakes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_wakes
    ADD CONSTRAINT coordinator_wakes_pkey PRIMARY KEY (id);


--
-- Name: coordinator_watch_projects coordinator_watch_projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_watch_projects
    ADD CONSTRAINT coordinator_watch_projects_pkey PRIMARY KEY (coordinator_id, entry_kind, entry_id);


--
-- Name: coordinator_watches coordinator_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinator_watches
    ADD CONSTRAINT coordinator_watches_pkey PRIMARY KEY (coordinator_id, workflow_id);


--
-- Name: coordinators coordinators_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.coordinators
    ADD CONSTRAINT coordinators_pkey PRIMARY KEY (id);


--
-- Name: custom_prompts custom_prompts_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.custom_prompts
    ADD CONSTRAINT custom_prompts_name_key UNIQUE (name);


--
-- Name: custom_prompts custom_prompts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.custom_prompts
    ADD CONSTRAINT custom_prompts_pkey PRIMARY KEY (id);


--
-- Name: desktop_discovery_migration desktop_discovery_migration_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.desktop_discovery_migration
    ADD CONSTRAINT desktop_discovery_migration_pkey PRIMARY KEY (id);


--
-- Name: desktop_discovery_roots desktop_discovery_roots_path_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.desktop_discovery_roots
    ADD CONSTRAINT desktop_discovery_roots_path_key UNIQUE (path);


--
-- Name: desktop_discovery_roots desktop_discovery_roots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.desktop_discovery_roots
    ADD CONSTRAINT desktop_discovery_roots_pkey PRIMARY KEY (id);


--
-- Name: dynamic_agent_profiles dynamic_agent_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_agent_profiles
    ADD CONSTRAINT dynamic_agent_profiles_pkey PRIMARY KEY (profile_id);


--
-- Name: dynamic_agent_routes dynamic_agent_routes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_agent_routes
    ADD CONSTRAINT dynamic_agent_routes_pkey PRIMARY KEY (dynamic_profile_id, "position");


--
-- Name: dynamic_installation_keys dynamic_installation_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_installation_keys
    ADD CONSTRAINT dynamic_installation_keys_pkey PRIMARY KEY (id);


--
-- Name: dynamic_resource_circuits dynamic_resource_circuits_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_resource_circuits
    ADD CONSTRAINT dynamic_resource_circuits_pkey PRIMARY KEY (resource_key);


--
-- Name: dynamic_route_attempts dynamic_route_attempts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_route_attempts
    ADD CONSTRAINT dynamic_route_attempts_pkey PRIMARY KEY (id);


--
-- Name: dynamic_route_attempts dynamic_route_attempts_session_id_route_generation_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_route_attempts
    ADD CONSTRAINT dynamic_route_attempts_session_id_route_generation_key UNIQUE (session_id, route_generation);


--
-- Name: editors editors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.editors
    ADD CONSTRAINT editors_pkey PRIMARY KEY (id);


--
-- Name: editors editors_type_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.editors
    ADD CONSTRAINT editors_type_key UNIQUE (type);


--
-- Name: environments environments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.environments
    ADD CONSTRAINT environments_pkey PRIMARY KEY (id);


--
-- Name: exact_task_command_operations exact_task_command_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.exact_task_command_operations
    ADD CONSTRAINT exact_task_command_operations_pkey PRIMARY KEY (operation_id);


--
-- Name: executor_profiles executor_profiles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executor_profiles
    ADD CONSTRAINT executor_profiles_pkey PRIMARY KEY (id);


--
-- Name: executor_reachability executor_reachability_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executor_reachability
    ADD CONSTRAINT executor_reachability_pkey PRIMARY KEY (executor_id);


--
-- Name: executors executors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executors
    ADD CONSTRAINT executors_pkey PRIMARY KEY (id);


--
-- Name: executors_running executors_running_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executors_running
    ADD CONSTRAINT executors_running_pkey PRIMARY KEY (id);


--
-- Name: executors_running executors_running_session_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executors_running
    ADD CONSTRAINT executors_running_session_id_key UNIQUE (session_id);


--
-- Name: github_action_presets github_action_presets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_action_presets
    ADD CONSTRAINT github_action_presets_pkey PRIMARY KEY (workspace_id);


--
-- Name: github_app_import_preparations github_app_import_preparations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_import_preparations
    ADD CONSTRAINT github_app_import_preparations_pkey PRIMARY KEY (registration_id);


--
-- Name: github_app_registration_flows github_app_registration_flows_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_registration_flows
    ADD CONSTRAINT github_app_registration_flows_pkey PRIMARY KEY (state_hash);


--
-- Name: github_app_registrations github_app_registrations_github_host_app_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_registrations
    ADD CONSTRAINT github_app_registrations_github_host_app_id_key UNIQUE (github_host, app_id);


--
-- Name: github_app_registrations github_app_registrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_registrations
    ADD CONSTRAINT github_app_registrations_pkey PRIMARY KEY (id);


--
-- Name: github_auth_flows github_auth_flows_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_auth_flows
    ADD CONSTRAINT github_auth_flows_pkey PRIMARY KEY (state_hash);


--
-- Name: github_fork_ci_approval_claims github_fork_ci_approval_claims_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_fork_ci_approval_claims
    ADD CONSTRAINT github_fork_ci_approval_claims_pkey PRIMARY KEY (workspace_id, owner, repo, run_id, run_attempt);


--
-- Name: github_issue_watch_tasks github_issue_watch_tasks_issue_watch_id_repo_owner_repo_nam_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_issue_watch_tasks
    ADD CONSTRAINT github_issue_watch_tasks_issue_watch_id_repo_owner_repo_nam_key UNIQUE (issue_watch_id, repo_owner, repo_name, issue_number);


--
-- Name: github_issue_watch_tasks github_issue_watch_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_issue_watch_tasks
    ADD CONSTRAINT github_issue_watch_tasks_pkey PRIMARY KEY (id);


--
-- Name: github_issue_watches github_issue_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_issue_watches
    ADD CONSTRAINT github_issue_watches_pkey PRIMARY KEY (id);


--
-- Name: github_pr_watches github_pr_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_pr_watches
    ADD CONSTRAINT github_pr_watches_pkey PRIMARY KEY (id);


--
-- Name: github_review_pr_tasks github_review_pr_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_review_pr_tasks
    ADD CONSTRAINT github_review_pr_tasks_pkey PRIMARY KEY (id);


--
-- Name: github_review_pr_tasks github_review_pr_tasks_review_watch_id_repo_owner_repo_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_review_pr_tasks
    ADD CONSTRAINT github_review_pr_tasks_review_watch_id_repo_owner_repo_name_key UNIQUE (review_watch_id, repo_owner, repo_name, pr_number);


--
-- Name: github_review_watches github_review_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_review_watches
    ADD CONSTRAINT github_review_watches_pkey PRIMARY KEY (id);


--
-- Name: github_task_ci_options github_task_ci_options_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_task_ci_options
    ADD CONSTRAINT github_task_ci_options_pkey PRIMARY KEY (task_id);


--
-- Name: github_task_ci_pr_state github_task_ci_pr_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_task_ci_pr_state
    ADD CONSTRAINT github_task_ci_pr_state_pkey PRIMARY KEY (task_id, repository_id, pr_number);


--
-- Name: github_task_pr_automation_options github_task_pr_automation_options_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_task_pr_automation_options
    ADD CONSTRAINT github_task_pr_automation_options_pkey PRIMARY KEY (task_id, repository_id, pr_number);


--
-- Name: github_task_prs github_task_prs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_task_prs
    ADD CONSTRAINT github_task_prs_pkey PRIMARY KEY (id);


--
-- Name: github_task_prs github_task_prs_task_id_repository_id_pr_number_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_task_prs
    ADD CONSTRAINT github_task_prs_task_id_repository_id_pr_number_key UNIQUE (task_id, repository_id, pr_number);


--
-- Name: github_user_connection_versions github_user_connection_versions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_user_connection_versions
    ADD CONSTRAINT github_user_connection_versions_pkey PRIMARY KEY (workspace_id, user_id);


--
-- Name: github_user_connections github_user_connections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_user_connections
    ADD CONSTRAINT github_user_connections_pkey PRIMARY KEY (workspace_id, user_id);


--
-- Name: github_webhook_deliveries github_webhook_deliveries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_webhook_deliveries
    ADD CONSTRAINT github_webhook_deliveries_pkey PRIMARY KEY (app_registration_id, delivery_id);


--
-- Name: github_workspace_connections github_workspace_connections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_workspace_connections
    ADD CONSTRAINT github_workspace_connections_pkey PRIMARY KEY (workspace_id);


--
-- Name: github_workspace_settings github_workspace_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_workspace_settings
    ADD CONSTRAINT github_workspace_settings_pkey PRIMARY KEY (workspace_id);


--
-- Name: gitlab_action_presets gitlab_action_presets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_action_presets
    ADD CONSTRAINT gitlab_action_presets_pkey PRIMARY KEY (workspace_id);


--
-- Name: gitlab_configs gitlab_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_configs
    ADD CONSTRAINT gitlab_configs_pkey PRIMARY KEY (workspace_id);


--
-- Name: gitlab_issue_watch_tasks gitlab_issue_watch_tasks_issue_watch_id_project_path_issue__key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_issue_watch_tasks
    ADD CONSTRAINT gitlab_issue_watch_tasks_issue_watch_id_project_path_issue__key UNIQUE (issue_watch_id, project_path, issue_iid);


--
-- Name: gitlab_issue_watch_tasks gitlab_issue_watch_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_issue_watch_tasks
    ADD CONSTRAINT gitlab_issue_watch_tasks_pkey PRIMARY KEY (id);


--
-- Name: gitlab_issue_watches gitlab_issue_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_issue_watches
    ADD CONSTRAINT gitlab_issue_watches_pkey PRIMARY KEY (id);


--
-- Name: gitlab_mention_scopes gitlab_mention_scopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_mention_scopes
    ADD CONSTRAINT gitlab_mention_scopes_pkey PRIMARY KEY (workspace_id);


--
-- Name: gitlab_mr_watches gitlab_mr_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_mr_watches
    ADD CONSTRAINT gitlab_mr_watches_pkey PRIMARY KEY (id);


--
-- Name: gitlab_mr_watches gitlab_mr_watches_session_id_repository_id_branch_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_mr_watches
    ADD CONSTRAINT gitlab_mr_watches_session_id_repository_id_branch_key UNIQUE (session_id, repository_id, branch);


--
-- Name: gitlab_review_mr_tasks gitlab_review_mr_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_review_mr_tasks
    ADD CONSTRAINT gitlab_review_mr_tasks_pkey PRIMARY KEY (id);


--
-- Name: gitlab_review_mr_tasks gitlab_review_mr_tasks_review_watch_id_project_path_mr_iid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_review_mr_tasks
    ADD CONSTRAINT gitlab_review_mr_tasks_review_watch_id_project_path_mr_iid_key UNIQUE (review_watch_id, project_path, mr_iid);


--
-- Name: gitlab_review_watches gitlab_review_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_review_watches
    ADD CONSTRAINT gitlab_review_watches_pkey PRIMARY KEY (id);


--
-- Name: gitlab_task_mr_automation_options gitlab_task_mr_automation_options_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_automation_options
    ADD CONSTRAINT gitlab_task_mr_automation_options_pkey PRIMARY KEY (task_id, repository_id, project_path, mr_iid);


--
-- Name: gitlab_task_mr_options gitlab_task_mr_options_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_options
    ADD CONSTRAINT gitlab_task_mr_options_pkey PRIMARY KEY (task_id);


--
-- Name: gitlab_task_mr_state gitlab_task_mr_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_state
    ADD CONSTRAINT gitlab_task_mr_state_pkey PRIMARY KEY (task_id, repository_id, project_path, mr_iid);


--
-- Name: gitlab_task_mrs gitlab_task_mrs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mrs
    ADD CONSTRAINT gitlab_task_mrs_pkey PRIMARY KEY (id);


--
-- Name: gitlab_task_mrs gitlab_task_mrs_task_id_repository_id_project_path_mr_iid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mrs
    ADD CONSTRAINT gitlab_task_mrs_task_id_repository_id_project_path_mr_iid_key UNIQUE (task_id, repository_id, project_path, mr_iid);


--
-- Name: harness_native_session_rebinds harness_native_session_rebinds_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.harness_native_session_rebinds
    ADD CONSTRAINT harness_native_session_rebinds_pkey PRIMARY KEY (id);


--
-- Name: harness_session_generations harness_session_generations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.harness_session_generations
    ADD CONSTRAINT harness_session_generations_pkey PRIMARY KEY (session_id, incarnation_id, generation);


--
-- Name: jira_configs jira_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jira_configs
    ADD CONSTRAINT jira_configs_pkey PRIMARY KEY (workspace_id);


--
-- Name: jira_issue_watch_tasks jira_issue_watch_tasks_issue_watch_id_issue_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jira_issue_watch_tasks
    ADD CONSTRAINT jira_issue_watch_tasks_issue_watch_id_issue_key_key UNIQUE (issue_watch_id, issue_key);


--
-- Name: jira_issue_watch_tasks jira_issue_watch_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jira_issue_watch_tasks
    ADD CONSTRAINT jira_issue_watch_tasks_pkey PRIMARY KEY (id);


--
-- Name: jira_issue_watches jira_issue_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jira_issue_watches
    ADD CONSTRAINT jira_issue_watches_pkey PRIMARY KEY (id);


--
-- Name: kandev_meta kandev_meta_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.kandev_meta
    ADD CONSTRAINT kandev_meta_pkey PRIMARY KEY (key);


--
-- Name: linear_configs linear_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_configs
    ADD CONSTRAINT linear_configs_pkey PRIMARY KEY (workspace_id);


--
-- Name: linear_issue_watch_pending_issues linear_issue_watch_pending_issues_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watch_pending_issues
    ADD CONSTRAINT linear_issue_watch_pending_issues_pkey PRIMARY KEY (issue_watch_id, issue_id);


--
-- Name: linear_issue_watch_tasks linear_issue_watch_tasks_issue_watch_id_issue_identifier_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watch_tasks
    ADD CONSTRAINT linear_issue_watch_tasks_issue_watch_id_issue_identifier_key UNIQUE (issue_watch_id, issue_identifier);


--
-- Name: linear_issue_watch_tasks linear_issue_watch_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watch_tasks
    ADD CONSTRAINT linear_issue_watch_tasks_pkey PRIMARY KEY (id);


--
-- Name: linear_issue_watches linear_issue_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watches
    ADD CONSTRAINT linear_issue_watches_pkey PRIMARY KEY (id);


--
-- Name: llm_proxy_secret_handles llm_proxy_secret_handles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.llm_proxy_secret_handles
    ADD CONSTRAINT llm_proxy_secret_handles_pkey PRIMARY KEY (id);


--
-- Name: mcp_legacy_import_state mcp_legacy_import_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_legacy_import_state
    ADD CONSTRAINT mcp_legacy_import_state_pkey PRIMARY KEY (workspace_id, profile_id);


--
-- Name: mcp_registry_entries mcp_registry_entries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_registry_entries
    ADD CONSTRAINT mcp_registry_entries_pkey PRIMARY KEY (identity);


--
-- Name: mcp_registry_sync_state mcp_registry_sync_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_registry_sync_state
    ADD CONSTRAINT mcp_registry_sync_state_pkey PRIMARY KEY (id);


--
-- Name: mcp_server_definitions mcp_server_definitions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_server_definitions
    ADD CONSTRAINT mcp_server_definitions_pkey PRIMARY KEY (id);


--
-- Name: mcp_server_definitions mcp_server_definitions_workspace_id_normalized_runtime_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_server_definitions
    ADD CONSTRAINT mcp_server_definitions_workspace_id_normalized_runtime_name_key UNIQUE (workspace_id, normalized_runtime_name);


--
-- Name: mcp_task_session_apply_state mcp_task_session_apply_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mcp_task_session_apply_state
    ADD CONSTRAINT mcp_task_session_apply_state_pkey PRIMARY KEY (task_session_id);


--
-- Name: notification_deliveries notification_deliveries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_deliveries
    ADD CONSTRAINT notification_deliveries_pkey PRIMARY KEY (id);


--
-- Name: notification_deliveries notification_deliveries_provider_id_event_type_occurrence_i_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_deliveries
    ADD CONSTRAINT notification_deliveries_provider_id_event_type_occurrence_i_key UNIQUE (provider_id, event_type, occurrence_id);


--
-- Name: notification_formatter_bindings notification_formatter_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_formatter_bindings
    ADD CONSTRAINT notification_formatter_bindings_pkey PRIMARY KEY (provider_id);


--
-- Name: notification_migrations notification_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_migrations
    ADD CONSTRAINT notification_migrations_pkey PRIMARY KEY (name);


--
-- Name: notification_providers notification_providers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_providers
    ADD CONSTRAINT notification_providers_pkey PRIMARY KEY (id);


--
-- Name: notification_subscriptions notification_subscriptions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_subscriptions
    ADD CONSTRAINT notification_subscriptions_pkey PRIMARY KEY (id);


--
-- Name: notification_subscriptions notification_subscriptions_provider_id_event_type_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_subscriptions
    ADD CONSTRAINT notification_subscriptions_provider_id_event_type_key UNIQUE (provider_id, event_type);


--
-- Name: office_activity_log office_activity_log_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_activity_log
    ADD CONSTRAINT office_activity_log_pkey PRIMARY KEY (id);


--
-- Name: office_agent_chat_deliveries office_agent_chat_deliveries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_deliveries
    ADD CONSTRAINT office_agent_chat_deliveries_pkey PRIMARY KEY (comment_id);


--
-- Name: office_agent_chat_handoffs office_agent_chat_handoffs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_handoffs
    ADD CONSTRAINT office_agent_chat_handoffs_pkey PRIMARY KEY (comment_id);


--
-- Name: office_agent_chat_message_projects office_agent_chat_message_projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_message_projects
    ADD CONSTRAINT office_agent_chat_message_projects_pkey PRIMARY KEY (comment_id);


--
-- Name: office_agent_chat_project_access office_agent_chat_project_access_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_project_access
    ADD CONSTRAINT office_agent_chat_project_access_pkey PRIMARY KEY (project_id, agent_profile_id);


--
-- Name: office_agent_chats office_agent_chats_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chats
    ADD CONSTRAINT office_agent_chats_pkey PRIMARY KEY (workspace_id, agent_profile_id);


--
-- Name: office_agent_chats office_agent_chats_task_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chats
    ADD CONSTRAINT office_agent_chats_task_id_key UNIQUE (task_id);


--
-- Name: office_agent_instructions office_agent_instructions_agent_profile_id_filename_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_instructions
    ADD CONSTRAINT office_agent_instructions_agent_profile_id_filename_key UNIQUE (agent_profile_id, filename);


--
-- Name: office_agent_instructions office_agent_instructions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_instructions
    ADD CONSTRAINT office_agent_instructions_pkey PRIMARY KEY (id);


--
-- Name: office_agent_memory office_agent_memory_agent_profile_id_layer_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_memory
    ADD CONSTRAINT office_agent_memory_agent_profile_id_layer_key_key UNIQUE (agent_profile_id, layer, key);


--
-- Name: office_agent_memory office_agent_memory_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_memory
    ADD CONSTRAINT office_agent_memory_pkey PRIMARY KEY (id);


--
-- Name: office_agent_pause_recoveries office_agent_pause_recoveries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_pause_recoveries
    ADD CONSTRAINT office_agent_pause_recoveries_pkey PRIMARY KEY (agent_id, task_id);


--
-- Name: office_agent_runtime office_agent_runtime_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_runtime
    ADD CONSTRAINT office_agent_runtime_pkey PRIMARY KEY (agent_id);


--
-- Name: office_approvals office_approvals_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_approvals
    ADD CONSTRAINT office_approvals_pkey PRIMARY KEY (id);


--
-- Name: office_budget_claims office_budget_claims_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_budget_claims
    ADD CONSTRAINT office_budget_claims_pkey PRIMARY KEY (policy_id, period_key, level, revision);


--
-- Name: office_budget_default_settings office_budget_default_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_budget_default_settings
    ADD CONSTRAINT office_budget_default_settings_pkey PRIMARY KEY (workspace_id);


--
-- Name: office_budget_policies office_budget_policies_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_budget_policies
    ADD CONSTRAINT office_budget_policies_pkey PRIMARY KEY (id);


--
-- Name: office_causation_refusal office_causation_refusal_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_causation_refusal
    ADD CONSTRAINT office_causation_refusal_pkey PRIMARY KEY (id);


--
-- Name: office_channels office_channels_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_channels
    ADD CONSTRAINT office_channels_pkey PRIMARY KEY (id);


--
-- Name: office_config_sync_configs office_config_sync_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_config_sync_configs
    ADD CONSTRAINT office_config_sync_configs_pkey PRIMARY KEY (workspace_id);


--
-- Name: office_config_sync_manifest office_config_sync_manifest_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_config_sync_manifest
    ADD CONSTRAINT office_config_sync_manifest_pkey PRIMARY KEY (workspace_id, kind, entity_key);


--
-- Name: office_cost_events office_cost_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_cost_events
    ADD CONSTRAINT office_cost_events_pkey PRIMARY KEY (id);


--
-- Name: office_deferred_assignments office_deferred_assignments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_deferred_assignments
    ADD CONSTRAINT office_deferred_assignments_pkey PRIMARY KEY (task_id);


--
-- Name: office_gate_failure_state office_gate_failure_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_gate_failure_state
    ADD CONSTRAINT office_gate_failure_state_pkey PRIMARY KEY (workspace_id, gate);


--
-- Name: office_handoff_completion_outbox office_handoff_completion_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_handoff_completion_outbox
    ADD CONSTRAINT office_handoff_completion_outbox_pkey PRIMARY KEY (completion_key);


--
-- Name: office_inbox_dismissals office_inbox_dismissals_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_inbox_dismissals
    ADD CONSTRAINT office_inbox_dismissals_pkey PRIMARY KEY (user_id, item_kind, item_id);


--
-- Name: office_labels office_labels_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_labels
    ADD CONSTRAINT office_labels_pkey PRIMARY KEY (id);


--
-- Name: office_labels office_labels_workspace_id_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_labels
    ADD CONSTRAINT office_labels_workspace_id_name_key UNIQUE (workspace_id, name);


--
-- Name: office_launch_ledger office_launch_ledger_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_launch_ledger
    ADD CONSTRAINT office_launch_ledger_pkey PRIMARY KEY (id);


--
-- Name: office_onboarding office_onboarding_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_onboarding
    ADD CONSTRAINT office_onboarding_pkey PRIMARY KEY (workspace_id);


--
-- Name: office_projects office_projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_projects
    ADD CONSTRAINT office_projects_pkey PRIMARY KEY (id);


--
-- Name: office_provider_health office_provider_health_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_provider_health
    ADD CONSTRAINT office_provider_health_pkey PRIMARY KEY (workspace_id, provider_id, scope, scope_value);


--
-- Name: office_routine_runs office_routine_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_routine_runs
    ADD CONSTRAINT office_routine_runs_pkey PRIMARY KEY (id);


--
-- Name: office_routine_triggers office_routine_triggers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_routine_triggers
    ADD CONSTRAINT office_routine_triggers_pkey PRIMARY KEY (id);


--
-- Name: office_routines office_routines_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_routines
    ADD CONSTRAINT office_routines_pkey PRIMARY KEY (id);


--
-- Name: office_run_route_attempts office_run_route_attempts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_run_route_attempts
    ADD CONSTRAINT office_run_route_attempts_pkey PRIMARY KEY (run_id, seq);


--
-- Name: office_run_sessions office_run_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_run_sessions
    ADD CONSTRAINT office_run_sessions_pkey PRIMARY KEY (id);


--
-- Name: office_run_sessions office_run_sessions_run_id_attempt_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_run_sessions
    ADD CONSTRAINT office_run_sessions_run_id_attempt_key UNIQUE (run_id, attempt);


--
-- Name: office_run_skills office_run_skills_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_run_skills
    ADD CONSTRAINT office_run_skills_pkey PRIMARY KEY (run_id, skill_id);


--
-- Name: office_skills office_skills_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_skills
    ADD CONSTRAINT office_skills_pkey PRIMARY KEY (id);


--
-- Name: office_skills office_skills_workspace_id_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_skills
    ADD CONSTRAINT office_skills_workspace_id_slug_key UNIQUE (workspace_id, slug);


--
-- Name: office_task_labels office_task_labels_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_labels
    ADD CONSTRAINT office_task_labels_pkey PRIMARY KEY (task_id, label_id);


--
-- Name: office_task_tree_hold_members office_task_tree_hold_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_tree_hold_members
    ADD CONSTRAINT office_task_tree_hold_members_pkey PRIMARY KEY (hold_id, task_id);


--
-- Name: office_task_tree_holds office_task_tree_holds_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_tree_holds
    ADD CONSTRAINT office_task_tree_holds_pkey PRIMARY KEY (id);


--
-- Name: office_workspace_governance office_workspace_governance_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_workspace_governance
    ADD CONSTRAINT office_workspace_governance_pkey PRIMARY KEY (workspace_id, key);


--
-- Name: office_workspace_pauses office_workspace_pauses_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_workspace_pauses
    ADD CONSTRAINT office_workspace_pauses_pkey PRIMARY KEY (id);


--
-- Name: office_workspace_routing office_workspace_routing_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_workspace_routing
    ADD CONSTRAINT office_workspace_routing_pkey PRIMARY KEY (workspace_id);


--
-- Name: office_workspace_settings office_workspace_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_workspace_settings
    ADD CONSTRAINT office_workspace_settings_pkey PRIMARY KEY (workspace_id);


--
-- Name: org_secret_workspaces org_secret_workspaces_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.org_secret_workspaces
    ADD CONSTRAINT org_secret_workspaces_pkey PRIMARY KEY (secret_id, workspace_id);


--
-- Name: org_units org_units_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.org_units
    ADD CONSTRAINT org_units_pkey PRIMARY KEY (id);


--
-- Name: orgs orgs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orgs
    ADD CONSTRAINT orgs_pkey PRIMARY KEY (id);


--
-- Name: orgs orgs_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.orgs
    ADD CONSTRAINT orgs_slug_key UNIQUE (slug);


--
-- Name: parent_child_wake_receipts parent_child_wake_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.parent_child_wake_receipts
    ADD CONSTRAINT parent_child_wake_receipts_pkey PRIMARY KEY (parent_task_id);


--
-- Name: plugin_artifact_cleanup_jobs plugin_artifact_cleanup_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_artifact_cleanup_jobs
    ADD CONSTRAINT plugin_artifact_cleanup_jobs_pkey PRIMARY KEY (id);


--
-- Name: plugin_delegated_human_responses plugin_delegated_human_responses_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_delegated_human_responses
    ADD CONSTRAINT plugin_delegated_human_responses_pkey PRIMARY KEY (receipt_id);


--
-- Name: plugin_host_command_intents plugin_host_command_intents_installation_id_workspace_id_me_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_command_intents
    ADD CONSTRAINT plugin_host_command_intents_installation_id_workspace_id_me_key UNIQUE (installation_id, workspace_id, method, idempotency_key);


--
-- Name: plugin_host_command_intents plugin_host_command_intents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_command_intents
    ADD CONSTRAINT plugin_host_command_intents_pkey PRIMARY KEY (operation_id);


--
-- Name: plugin_host_command_receipts plugin_host_command_receipts_operation_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_command_receipts
    ADD CONSTRAINT plugin_host_command_receipts_operation_id_key UNIQUE (operation_id);


--
-- Name: plugin_host_command_receipts plugin_host_command_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_command_receipts
    ADD CONSTRAINT plugin_host_command_receipts_pkey PRIMARY KEY (receipt_id);


--
-- Name: plugin_host_command_result_data plugin_host_command_result_data_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_command_result_data
    ADD CONSTRAINT plugin_host_command_result_data_pkey PRIMARY KEY (operation_id);


--
-- Name: plugin_host_source_writeback_receipts plugin_host_source_writeback_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_source_writeback_receipts
    ADD CONSTRAINT plugin_host_source_writeback_receipts_pkey PRIMARY KEY (operation_id);


--
-- Name: plugin_host_source_writeback_receipts plugin_host_source_writeback_receipts_receipt_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_source_writeback_receipts
    ADD CONSTRAINT plugin_host_source_writeback_receipts_receipt_id_key UNIQUE (receipt_id);


--
-- Name: plugin_host_task_directives plugin_host_task_directives_installation_id_workspace_id_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_task_directives
    ADD CONSTRAINT plugin_host_task_directives_installation_id_workspace_id_id_key UNIQUE (installation_id, workspace_id, idempotency_key);


--
-- Name: plugin_host_task_directives plugin_host_task_directives_operation_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_task_directives
    ADD CONSTRAINT plugin_host_task_directives_operation_id_key UNIQUE (operation_id);


--
-- Name: plugin_host_task_directives plugin_host_task_directives_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_host_task_directives
    ADD CONSTRAINT plugin_host_task_directives_pkey PRIMARY KEY (directive_id);


--
-- Name: plugin_identity_links plugin_identity_links_installation_id_provider_subject_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_identity_links
    ADD CONSTRAINT plugin_identity_links_installation_id_provider_subject_key UNIQUE (installation_id, provider, subject);


--
-- Name: plugin_identity_links plugin_identity_links_installation_id_provider_user_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_identity_links
    ADD CONSTRAINT plugin_identity_links_installation_id_provider_user_id_key UNIQUE (installation_id, provider, user_id);


--
-- Name: plugin_identity_links plugin_identity_links_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_identity_links
    ADD CONSTRAINT plugin_identity_links_pkey PRIMARY KEY (link_id);


--
-- Name: plugin_instance_grants plugin_instance_grants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_instance_grants
    ADD CONSTRAINT plugin_instance_grants_pkey PRIMARY KEY (plugin_instance_id, permission_kind, resource, network_origin);


--
-- Name: plugin_instance_state plugin_instance_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_instance_state
    ADD CONSTRAINT plugin_instance_state_pkey PRIMARY KEY (id);


--
-- Name: plugin_instance_state plugin_instance_state_plugin_instance_id_state_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_instance_state
    ADD CONSTRAINT plugin_instance_state_plugin_instance_id_state_key_key UNIQUE (plugin_instance_id, state_key);


--
-- Name: plugin_instances plugin_instances_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_instances
    ADD CONSTRAINT plugin_instances_pkey PRIMARY KEY (id);


--
-- Name: plugin_marketplace_source plugin_marketplace_source_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_marketplace_source
    ADD CONSTRAINT plugin_marketplace_source_pkey PRIMARY KEY (id);


--
-- Name: plugin_marketplace_source plugin_marketplace_source_url_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_marketplace_source
    ADD CONSTRAINT plugin_marketplace_source_url_key UNIQUE (url);


--
-- Name: plugin_releases plugin_releases_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_releases
    ADD CONSTRAINT plugin_releases_pkey PRIMARY KEY (id);


--
-- Name: plugin_settings plugin_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_settings
    ADD CONSTRAINT plugin_settings_pkey PRIMARY KEY (id);


--
-- Name: plugin_state plugin_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_state
    ADD CONSTRAINT plugin_state_pkey PRIMARY KEY (id);


--
-- Name: plugin_state plugin_state_plugin_id_scope_scope_id_state_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_state
    ADD CONSTRAINT plugin_state_plugin_id_scope_scope_id_state_key_key UNIQUE (plugin_id, scope, scope_id, state_key);


--
-- Name: plugin_storage_reservations plugin_storage_reservations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_storage_reservations
    ADD CONSTRAINT plugin_storage_reservations_pkey PRIMARY KEY (id);


--
-- Name: plugin_task_source_issue_links plugin_task_source_issue_links_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_task_source_issue_links
    ADD CONSTRAINT plugin_task_source_issue_links_pkey PRIMARY KEY (workspace_id, task_id);


--
-- Name: plugin_user_state plugin_user_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_user_state
    ADD CONSTRAINT plugin_user_state_pkey PRIMARY KEY (id);


--
-- Name: plugin_user_state plugin_user_state_plugin_id_user_id_scope_scope_id_state_ke_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_user_state
    ADD CONSTRAINT plugin_user_state_plugin_id_user_id_scope_scope_id_state_ke_key UNIQUE (plugin_id, user_id, scope, scope_id, state_key);


--
-- Name: prompt_sync_config prompt_sync_config_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.prompt_sync_config
    ADD CONSTRAINT prompt_sync_config_pkey PRIMARY KEY (id);


--
-- Name: quick_terminal_tabs quick_terminal_tabs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quick_terminal_tabs
    ADD CONSTRAINT quick_terminal_tabs_pkey PRIMARY KEY (tab_id);


--
-- Name: quick_terminal_tabs quick_terminal_tabs_user_id_workspace_id_sequence_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quick_terminal_tabs
    ADD CONSTRAINT quick_terminal_tabs_user_id_workspace_id_sequence_key UNIQUE (user_id, workspace_id, sequence);


--
-- Name: quick_terminal_workspace_sequences quick_terminal_workspace_sequences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.quick_terminal_workspace_sequences
    ADD CONSTRAINT quick_terminal_workspace_sequences_pkey PRIMARY KEY (user_id, workspace_id);


--
-- Name: repositories repositories_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repositories
    ADD CONSTRAINT repositories_pkey PRIMARY KEY (id);


--
-- Name: repository_branch_policies repository_branch_policies_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_branch_policies
    ADD CONSTRAINT repository_branch_policies_pkey PRIMARY KEY (id);


--
-- Name: repository_mcp_selections repository_mcp_selections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_mcp_selections
    ADD CONSTRAINT repository_mcp_selections_pkey PRIMARY KEY (repository_id, mcp_server_id);


--
-- Name: repository_scripts repository_scripts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_scripts
    ADD CONSTRAINT repository_scripts_pkey PRIMARY KEY (id);


--
-- Name: repository_secret_bindings repository_secret_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_secret_bindings
    ADD CONSTRAINT repository_secret_bindings_pkey PRIMARY KEY (repository_id, key);


--
-- Name: repository_set_items repository_set_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_set_items
    ADD CONSTRAINT repository_set_items_pkey PRIMARY KEY (id);


--
-- Name: repository_set_items repository_set_items_repository_set_id_repository_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_set_items
    ADD CONSTRAINT repository_set_items_repository_set_id_repository_id_key UNIQUE (repository_set_id, repository_id);


--
-- Name: repository_sets repository_sets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_sets
    ADD CONSTRAINT repository_sets_pkey PRIMARY KEY (id);


--
-- Name: repository_sets repository_sets_workspace_id_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_sets
    ADD CONSTRAINT repository_sets_workspace_id_name_key UNIQUE (workspace_id, name);


--
-- Name: run_events run_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.run_events
    ADD CONSTRAINT run_events_pkey PRIMARY KEY (run_id, seq);


--
-- Name: runs runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.runs
    ADD CONSTRAINT runs_pkey PRIMARY KEY (id);


--
-- Name: runtime_flag_overrides runtime_flag_overrides_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.runtime_flag_overrides
    ADD CONSTRAINT runtime_flag_overrides_pkey PRIMARY KEY (key);


--
-- Name: secrets secrets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.secrets
    ADD CONSTRAINT secrets_pkey PRIMARY KEY (id);


--
-- Name: sentry_configs sentry_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_configs
    ADD CONSTRAINT sentry_configs_pkey PRIMARY KEY (id);


--
-- Name: sentry_configs sentry_configs_workspace_id_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_configs
    ADD CONSTRAINT sentry_configs_workspace_id_name_key UNIQUE (workspace_id, name);


--
-- Name: sentry_issue_watch_tasks sentry_issue_watch_tasks_issue_watch_id_issue_short_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_issue_watch_tasks
    ADD CONSTRAINT sentry_issue_watch_tasks_issue_watch_id_issue_short_id_key UNIQUE (issue_watch_id, issue_short_id);


--
-- Name: sentry_issue_watch_tasks sentry_issue_watch_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_issue_watch_tasks
    ADD CONSTRAINT sentry_issue_watch_tasks_pkey PRIMARY KEY (id);


--
-- Name: sentry_issue_watches sentry_issue_watches_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_issue_watches
    ADD CONSTRAINT sentry_issue_watches_pkey PRIMARY KEY (id);


--
-- Name: session_continuation_snapshots session_continuation_snapshots_attempt_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_continuation_snapshots
    ADD CONSTRAINT session_continuation_snapshots_attempt_id_key UNIQUE (attempt_id);


--
-- Name: session_continuation_snapshots session_continuation_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_continuation_snapshots
    ADD CONSTRAINT session_continuation_snapshots_pkey PRIMARY KEY (id);


--
-- Name: session_file_reviews session_file_reviews_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_file_reviews
    ADD CONSTRAINT session_file_reviews_pkey PRIMARY KEY (id);


--
-- Name: session_file_reviews session_file_reviews_session_id_file_path_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_file_reviews
    ADD CONSTRAINT session_file_reviews_session_id_file_path_key UNIQUE (session_id, file_path);


--
-- Name: session_recovery_blocks session_recovery_blocks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_recovery_blocks
    ADD CONSTRAINT session_recovery_blocks_pkey PRIMARY KEY (id);


--
-- Name: session_restore_attempts session_restore_attempts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_restore_attempts
    ADD CONSTRAINT session_restore_attempts_pkey PRIMARY KEY (id);


--
-- Name: session_step_history session_step_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_step_history
    ADD CONSTRAINT session_step_history_pkey PRIMARY KEY (id);


--
-- Name: session_usage_buckets session_usage_buckets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_usage_buckets
    ADD CONSTRAINT session_usage_buckets_pkey PRIMARY KEY (id);


--
-- Name: session_usage_buckets session_usage_buckets_workspace_id_source_source_record_id__key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_usage_buckets
    ADD CONSTRAINT session_usage_buckets_workspace_id_source_source_record_id__key UNIQUE (workspace_id, source, source_record_id, usage_identity, model, provider, coverage_key);


--
-- Name: session_usage_measurements session_usage_measurements_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_usage_measurements
    ADD CONSTRAINT session_usage_measurements_pkey PRIMARY KEY (id);


--
-- Name: session_usage_measurements session_usage_measurements_workspace_id_source_source_recor_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_usage_measurements
    ADD CONSTRAINT session_usage_measurements_workspace_id_source_source_recor_key UNIQUE (workspace_id, source, source_record_id, usage_identity, model, provider);


--
-- Name: settings settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.settings
    ADD CONSTRAINT settings_pkey PRIMARY KEY (key);


--
-- Name: shared_secret_uses shared_secret_uses_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shared_secret_uses
    ADD CONSTRAINT shared_secret_uses_pkey PRIMARY KEY (id);


--
-- Name: ssh_connection_audit ssh_connection_audit_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_connection_audit
    ADD CONSTRAINT ssh_connection_audit_pkey PRIMARY KEY (id);


--
-- Name: ssh_connection_lock ssh_connection_lock_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_connection_lock
    ADD CONSTRAINT ssh_connection_lock_pkey PRIMARY KEY (id);


--
-- Name: ssh_connection_refs ssh_connection_refs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_connection_refs
    ADD CONSTRAINT ssh_connection_refs_pkey PRIMARY KEY (owner_type, owner_id);


--
-- Name: ssh_connection_requests ssh_connection_requests_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_connection_requests
    ADD CONSTRAINT ssh_connection_requests_pkey PRIMARY KEY (actor, request_id);


--
-- Name: ssh_connections ssh_connections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_connections
    ADD CONSTRAINT ssh_connections_pkey PRIMARY KEY (id);


--
-- Name: ssh_enrollments ssh_enrollments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_enrollments
    ADD CONSTRAINT ssh_enrollments_pkey PRIMARY KEY (actor, request_id);


--
-- Name: ssh_identities ssh_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_identities
    ADD CONSTRAINT ssh_identities_pkey PRIMARY KEY (id);


--
-- Name: ssh_identity_requests ssh_identity_requests_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_identity_requests
    ADD CONSTRAINT ssh_identity_requests_pkey PRIMARY KEY (actor, request_id);


--
-- Name: ssh_migrations ssh_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_migrations
    ADD CONSTRAINT ssh_migrations_pkey PRIMARY KEY (executor_id);


--
-- Name: task_blockers task_blockers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_blockers
    ADD CONSTRAINT task_blockers_pkey PRIMARY KEY (task_id, blocker_task_id);


--
-- Name: task_builtin_mcp_preferences task_builtin_mcp_preferences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_builtin_mcp_preferences
    ADD CONSTRAINT task_builtin_mcp_preferences_pkey PRIMARY KEY (task_id);


--
-- Name: task_comments task_comments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_comments
    ADD CONSTRAINT task_comments_pkey PRIMARY KEY (id);


--
-- Name: task_completion_criteria task_completion_criteria_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_criteria
    ADD CONSTRAINT task_completion_criteria_pkey PRIMARY KEY (task_id, criterion_id);


--
-- Name: task_completion_gate_history task_completion_gate_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_gate_history
    ADD CONSTRAINT task_completion_gate_history_pkey PRIMARY KEY (id);


--
-- Name: task_completion_gate_operations task_completion_gate_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_gate_operations
    ADD CONSTRAINT task_completion_gate_operations_pkey PRIMARY KEY (operation_id);


--
-- Name: task_completion_sets task_completion_sets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_sets
    ADD CONSTRAINT task_completion_sets_pkey PRIMARY KEY (task_id);


--
-- Name: task_conversation_dirty task_conversation_dirty_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_conversation_dirty
    ADD CONSTRAINT task_conversation_dirty_pkey PRIMARY KEY (message_id);


--
-- Name: task_conversation_documents task_conversation_documents_message_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_conversation_documents
    ADD CONSTRAINT task_conversation_documents_message_id_key UNIQUE (message_id);


--
-- Name: task_conversation_documents task_conversation_documents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_conversation_documents
    ADD CONSTRAINT task_conversation_documents_pkey PRIMARY KEY (document_id);


--
-- Name: task_conversation_index_state task_conversation_index_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_conversation_index_state
    ADD CONSTRAINT task_conversation_index_state_pkey PRIMARY KEY (id);


--
-- Name: task_creation_attachments task_creation_attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_creation_attachments
    ADD CONSTRAINT task_creation_attachments_pkey PRIMARY KEY (task_id, attachment_id);


--
-- Name: task_creation_attachments task_creation_attachments_task_id_position_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_creation_attachments
    ADD CONSTRAINT task_creation_attachments_task_id_position_key UNIQUE (task_id, "position");


--
-- Name: task_creation_authorizations task_creation_authorizations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_creation_authorizations
    ADD CONSTRAINT task_creation_authorizations_pkey PRIMARY KEY (kind, creation_id);


--
-- Name: task_detached_worktrees task_detached_worktrees_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_detached_worktrees
    ADD CONSTRAINT task_detached_worktrees_pkey PRIMARY KEY (task_id, worktree_path);


--
-- Name: task_document_revisions task_document_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_document_revisions
    ADD CONSTRAINT task_document_revisions_pkey PRIMARY KEY (id);


--
-- Name: task_document_revisions task_document_revisions_task_id_document_key_revision_numbe_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_document_revisions
    ADD CONSTRAINT task_document_revisions_task_id_document_key_revision_numbe_key UNIQUE (task_id, document_key, revision_number);


--
-- Name: task_documents task_documents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_documents
    ADD CONSTRAINT task_documents_pkey PRIMARY KEY (id);


--
-- Name: task_documents task_documents_task_id_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_documents
    ADD CONSTRAINT task_documents_task_id_key_key UNIQUE (task_id, key);


--
-- Name: task_environment_checkout_adoptions task_environment_checkout_adopt_task_environment_id_slot_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_checkout_adoptions
    ADD CONSTRAINT task_environment_checkout_adopt_task_environment_id_slot_id_key UNIQUE (task_environment_id, slot_id);


--
-- Name: task_environment_checkout_adoptions task_environment_checkout_adoptions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_checkout_adoptions
    ADD CONSTRAINT task_environment_checkout_adoptions_pkey PRIMARY KEY (operation_id);


--
-- Name: task_environment_kubernetes task_environment_kubernetes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_kubernetes
    ADD CONSTRAINT task_environment_kubernetes_pkey PRIMARY KEY (environment_id);


--
-- Name: task_environment_kubernetes task_environment_kubernetes_task_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_kubernetes
    ADD CONSTRAINT task_environment_kubernetes_task_id_key UNIQUE (task_id);


--
-- Name: task_environment_recovery_artifacts task_environment_recovery_artifacts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_artifacts
    ADD CONSTRAINT task_environment_recovery_artifacts_pkey PRIMARY KEY (task_environment_id, operation_id, worktree_id);


--
-- Name: task_environment_recovery_claims task_environment_recovery_claims_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_claims
    ADD CONSTRAINT task_environment_recovery_claims_pkey PRIMARY KEY (task_environment_id);


--
-- Name: task_environment_recovery_operations task_environment_recovery_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_operations
    ADD CONSTRAINT task_environment_recovery_operations_pkey PRIMARY KEY (task_environment_id);


--
-- Name: task_environment_repos task_environment_repos_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_repos
    ADD CONSTRAINT task_environment_repos_pkey PRIMARY KEY (id);


--
-- Name: task_environment_repos task_environment_repos_task_environment_id_repository_id_br_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_repos
    ADD CONSTRAINT task_environment_repos_task_environment_id_repository_id_br_key UNIQUE (task_environment_id, repository_id, branch_slug);


--
-- Name: task_environments task_environments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environments
    ADD CONSTRAINT task_environments_pkey PRIMARY KEY (id);


--
-- Name: task_management_claim_history task_management_claim_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_management_claim_history
    ADD CONSTRAINT task_management_claim_history_pkey PRIMARY KEY (id);


--
-- Name: task_management_claims task_management_claims_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_management_claims
    ADD CONSTRAINT task_management_claims_pkey PRIMARY KEY (task_id);


--
-- Name: task_mcp_selections task_mcp_selections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_mcp_selections
    ADD CONSTRAINT task_mcp_selections_pkey PRIMARY KEY (task_id, mcp_server_id);


--
-- Name: task_message_attachments task_message_attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_attachments
    ADD CONSTRAINT task_message_attachments_pkey PRIMARY KEY (id);


--
-- Name: task_message_attachments task_message_attachments_storage_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_attachments
    ADD CONSTRAINT task_message_attachments_storage_key_key UNIQUE (storage_key);


--
-- Name: task_message_payloads task_message_payloads_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_payloads
    ADD CONSTRAINT task_message_payloads_pkey PRIMARY KEY (digest);


--
-- Name: task_message_send_operations task_message_send_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_send_operations
    ADD CONSTRAINT task_message_send_operations_pkey PRIMARY KEY (id);


--
-- Name: task_message_shell_output_chunks task_message_shell_output_chunks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_shell_output_chunks
    ADD CONSTRAINT task_message_shell_output_chunks_pkey PRIMARY KEY (message_id, field, ordinal);


--
-- Name: task_message_shell_output task_message_shell_output_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_shell_output
    ADD CONSTRAINT task_message_shell_output_pkey PRIMARY KEY (message_id);


--
-- Name: task_plan_comment_admissions task_plan_comment_admissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_admissions
    ADD CONSTRAINT task_plan_comment_admissions_pkey PRIMARY KEY (id);


--
-- Name: task_plan_comment_attachments task_plan_comment_attachments_attachment_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_attachments
    ADD CONSTRAINT task_plan_comment_attachments_attachment_id_key UNIQUE (attachment_id);


--
-- Name: task_plan_comment_attachments task_plan_comment_attachments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_attachments
    ADD CONSTRAINT task_plan_comment_attachments_pkey PRIMARY KEY (comment_id, "position");


--
-- Name: task_plan_comments task_plan_comments_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comments
    ADD CONSTRAINT task_plan_comments_pkey PRIMARY KEY (id);


--
-- Name: task_plan_revisions task_plan_revisions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_revisions
    ADD CONSTRAINT task_plan_revisions_pkey PRIMARY KEY (id);


--
-- Name: task_plan_revisions task_plan_revisions_task_id_revision_number_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_revisions
    ADD CONSTRAINT task_plan_revisions_task_id_revision_number_key UNIQUE (task_id, revision_number);


--
-- Name: task_plans task_plans_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plans
    ADD CONSTRAINT task_plans_pkey PRIMARY KEY (id);


--
-- Name: task_plans task_plans_task_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plans
    ADD CONSTRAINT task_plans_task_id_key UNIQUE (task_id);


--
-- Name: task_preview_feedback_admissions task_preview_feedback_admissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback_admissions
    ADD CONSTRAINT task_preview_feedback_admissions_pkey PRIMARY KEY (id);


--
-- Name: task_preview_feedback_collections task_preview_feedback_collections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback_collections
    ADD CONSTRAINT task_preview_feedback_collections_pkey PRIMARY KEY (task_id);


--
-- Name: task_preview_feedback task_preview_feedback_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback
    ADD CONSTRAINT task_preview_feedback_pkey PRIMARY KEY (id);


--
-- Name: task_preview_feedback task_preview_feedback_screenshot_attachment_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback
    ADD CONSTRAINT task_preview_feedback_screenshot_attachment_id_key UNIQUE (screenshot_attachment_id);


--
-- Name: task_relations task_relations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_relations
    ADD CONSTRAINT task_relations_pkey PRIMARY KEY (task_id_low, task_id_high);


--
-- Name: task_repositories task_repositories_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_repositories
    ADD CONSTRAINT task_repositories_pkey PRIMARY KEY (id);


--
-- Name: task_repositories task_repositories_task_id_repository_id_base_branch_checkou_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_repositories
    ADD CONSTRAINT task_repositories_task_id_repository_id_base_branch_checkou_key UNIQUE (task_id, repository_id, base_branch, checkout_branch);


--
-- Name: task_resource_cleanup_jobs task_resource_cleanup_jobs_operation_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_resource_cleanup_jobs
    ADD CONSTRAINT task_resource_cleanup_jobs_operation_id_key UNIQUE (operation_id);


--
-- Name: task_resource_cleanup_jobs task_resource_cleanup_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_resource_cleanup_jobs
    ADD CONSTRAINT task_resource_cleanup_jobs_pkey PRIMARY KEY (id);


--
-- Name: task_review_findings task_review_findings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_review_findings
    ADD CONSTRAINT task_review_findings_pkey PRIMARY KEY (id);


--
-- Name: task_review_runs task_review_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_review_runs
    ADD CONSTRAINT task_review_runs_pkey PRIMARY KEY (id);


--
-- Name: task_session_background_action_receipts task_session_background_action_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_action_receipts
    ADD CONSTRAINT task_session_background_action_receipts_pkey PRIMARY KEY (session_id, id);


--
-- Name: task_session_background_runs task_session_background_runs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_runs
    ADD CONSTRAINT task_session_background_runs_pkey PRIMARY KEY (session_id, id);


--
-- Name: task_session_background_work task_session_background_work_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_work
    ADD CONSTRAINT task_session_background_work_pkey PRIMARY KEY (session_id, id);


--
-- Name: task_session_commits task_session_commits_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_commits
    ADD CONSTRAINT task_session_commits_pkey PRIMARY KEY (id);


--
-- Name: task_session_compactions task_session_compactions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_compactions
    ADD CONSTRAINT task_session_compactions_pkey PRIMARY KEY (session_id, provider, native_session_id, compaction_attempt_id);


--
-- Name: task_session_git_snapshots task_session_git_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_git_snapshots
    ADD CONSTRAINT task_session_git_snapshots_pkey PRIMARY KEY (id);


--
-- Name: task_session_mcp_exclusions task_session_mcp_exclusions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_mcp_exclusions
    ADD CONSTRAINT task_session_mcp_exclusions_pkey PRIMARY KEY (workspace_id, task_session_id, mcp_server_id);


--
-- Name: task_session_mcp_selections task_session_mcp_selections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_mcp_selections
    ADD CONSTRAINT task_session_mcp_selections_pkey PRIMARY KEY (task_session_id, mcp_server_id);


--
-- Name: task_session_messages task_session_messages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_messages
    ADD CONSTRAINT task_session_messages_pkey PRIMARY KEY (id);


--
-- Name: task_session_notices task_session_notices_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_notices
    ADD CONSTRAINT task_session_notices_pkey PRIMARY KEY (session_id, notice_key);


--
-- Name: task_session_prompt_seq task_session_prompt_seq_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_prompt_seq
    ADD CONSTRAINT task_session_prompt_seq_pkey PRIMARY KEY (task_session_id);


--
-- Name: task_session_subagents task_session_subagents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_subagents
    ADD CONSTRAINT task_session_subagents_pkey PRIMARY KEY (id);


--
-- Name: task_session_subagents task_session_subagents_task_session_id_agent_execution_id_t_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_subagents
    ADD CONSTRAINT task_session_subagents_task_session_id_agent_execution_id_t_key UNIQUE (task_session_id, agent_execution_id, tool_call_id);


--
-- Name: task_session_turns task_session_turns_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_turns
    ADD CONSTRAINT task_session_turns_pkey PRIMARY KEY (id);


--
-- Name: task_sessions task_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_sessions
    ADD CONSTRAINT task_sessions_pkey PRIMARY KEY (id);


--
-- Name: task_shares task_shares_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_shares
    ADD CONSTRAINT task_shares_pkey PRIMARY KEY (id);


--
-- Name: task_status_summaries task_status_summaries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_status_summaries
    ADD CONSTRAINT task_status_summaries_pkey PRIMARY KEY (task_id);


--
-- Name: task_step_transitions task_step_transitions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_step_transitions
    ADD CONSTRAINT task_step_transitions_pkey PRIMARY KEY (id);


--
-- Name: task_transfer_audit task_transfer_audit_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_transfer_audit
    ADD CONSTRAINT task_transfer_audit_pkey PRIMARY KEY (id);


--
-- Name: task_transfer_operations task_transfer_operations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_transfer_operations
    ADD CONSTRAINT task_transfer_operations_pkey PRIMARY KEY (id);


--
-- Name: task_transfer_serialization task_transfer_serialization_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_transfer_serialization
    ADD CONSTRAINT task_transfer_serialization_pkey PRIMARY KEY (id);


--
-- Name: task_usage_events task_usage_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_usage_events
    ADD CONSTRAINT task_usage_events_pkey PRIMARY KEY (id);


--
-- Name: task_walkthroughs task_walkthroughs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_walkthroughs
    ADD CONSTRAINT task_walkthroughs_pkey PRIMARY KEY (id);


--
-- Name: task_walkthroughs task_walkthroughs_task_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_walkthroughs
    ADD CONSTRAINT task_walkthroughs_task_id_key UNIQUE (task_id);


--
-- Name: task_workflow_session_bindings task_workflow_session_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workflow_session_bindings
    ADD CONSTRAINT task_workflow_session_bindings_pkey PRIMARY KEY (task_id, target_key);


--
-- Name: task_workspace_folders task_workspace_folders_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_folders
    ADD CONSTRAINT task_workspace_folders_pkey PRIMARY KEY (id);


--
-- Name: task_workspace_folders task_workspace_folders_task_id_display_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_folders
    ADD CONSTRAINT task_workspace_folders_task_id_display_name_key UNIQUE (task_id, display_name);


--
-- Name: task_workspace_folders task_workspace_folders_task_id_local_path_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_folders
    ADD CONSTRAINT task_workspace_folders_task_id_local_path_key UNIQUE (task_id, local_path);


--
-- Name: task_workspace_group_members task_workspace_group_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_group_members
    ADD CONSTRAINT task_workspace_group_members_pkey PRIMARY KEY (workspace_group_id, task_id);


--
-- Name: task_workspace_groups task_workspace_groups_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_groups
    ADD CONSTRAINT task_workspace_groups_pkey PRIMARY KEY (id);


--
-- Name: tasks tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tasks
    ADD CONSTRAINT tasks_pkey PRIMARY KEY (id);


--
-- Name: telemetry_activations telemetry_activations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.telemetry_activations
    ADD CONSTRAINT telemetry_activations_pkey PRIMARY KEY (contract_key, contract_version);


--
-- Name: turn_change_content_leases turn_change_content_leases_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_content_leases
    ADD CONSTRAINT turn_change_content_leases_pkey PRIMARY KEY (id);


--
-- Name: turn_change_content_links turn_change_content_links_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_content_links
    ADD CONSTRAINT turn_change_content_links_pkey PRIMARY KEY (file_change_id, variant);


--
-- Name: turn_change_contents turn_change_contents_digest_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_contents
    ADD CONSTRAINT turn_change_contents_digest_key UNIQUE (digest);


--
-- Name: turn_change_contents turn_change_contents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_contents
    ADD CONSTRAINT turn_change_contents_pkey PRIMARY KEY (id);


--
-- Name: turn_change_sets turn_change_sets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_sets
    ADD CONSTRAINT turn_change_sets_pkey PRIMARY KEY (id);


--
-- Name: turn_change_sets turn_change_sets_task_id_session_id_turn_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_sets
    ADD CONSTRAINT turn_change_sets_task_id_session_id_turn_id_key UNIQUE (task_id, session_id, turn_id);


--
-- Name: turn_file_changes turn_file_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_file_changes
    ADD CONSTRAINT turn_file_changes_pkey PRIMARY KEY (id);


--
-- Name: turn_file_changes turn_file_changes_repository_change_id_path_bytes_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_file_changes
    ADD CONSTRAINT turn_file_changes_repository_change_id_path_bytes_key UNIQUE (repository_change_id, path_bytes);


--
-- Name: turn_history_cleanup_intents turn_history_cleanup_intents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_history_cleanup_intents
    ADD CONSTRAINT turn_history_cleanup_intents_pkey PRIMARY KEY (id);


--
-- Name: turn_repository_changes turn_repository_changes_change_set_id_checkout_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_repository_changes
    ADD CONSTRAINT turn_repository_changes_change_set_id_checkout_id_key UNIQUE (change_set_id, checkout_id);


--
-- Name: turn_repository_changes turn_repository_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_repository_changes
    ADD CONSTRAINT turn_repository_changes_pkey PRIMARY KEY (id);


--
-- Name: workflow_step_entry_markers uniq_workflow_step_entry_markers_entry_position; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entry_markers
    ADD CONSTRAINT uniq_workflow_step_entry_markers_entry_position UNIQUE (entry_id, "position");


--
-- Name: unit_members unit_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.unit_members
    ADD CONSTRAINT unit_members_pkey PRIMARY KEY (unit_id, user_id);


--
-- Name: usage_canonical_facts usage_canonical_facts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_canonical_facts
    ADD CONSTRAINT usage_canonical_facts_pkey PRIMARY KEY (scope_id, generation, build_id, fact_key);


--
-- Name: usage_collection_bindings usage_collection_bindings_binding_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_bindings
    ADD CONSTRAINT usage_collection_bindings_binding_id_key UNIQUE (binding_id);


--
-- Name: usage_collection_bindings usage_collection_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_bindings
    ADD CONSTRAINT usage_collection_bindings_pkey PRIMARY KEY (sequence);


--
-- Name: usage_collection_bindings usage_collection_bindings_subject_id_fingerprint_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_bindings
    ADD CONSTRAINT usage_collection_bindings_subject_id_fingerprint_key UNIQUE (subject_id, fingerprint);


--
-- Name: usage_collection_contexts usage_collection_contexts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_contexts
    ADD CONSTRAINT usage_collection_contexts_pkey PRIMARY KEY (context_id);


--
-- Name: usage_collection_current_targets usage_collection_current_targets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_current_targets
    ADD CONSTRAINT usage_collection_current_targets_pkey PRIMARY KEY (scope_id, subject_id);


--
-- Name: usage_collection_grants usage_collection_grants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_grants
    ADD CONSTRAINT usage_collection_grants_pkey PRIMARY KEY (source, binding_id);


--
-- Name: usage_collection_guard_erasure usage_collection_guard_erasure_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_guard_erasure
    ADD CONSTRAINT usage_collection_guard_erasure_pkey PRIMARY KEY (scope_id);


--
-- Name: usage_collection_guard_workspaces usage_collection_guard_workspaces_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_guard_workspaces
    ADD CONSTRAINT usage_collection_guard_workspaces_pkey PRIMARY KEY (workspace_hash, source_hash);


--
-- Name: usage_collection_preparation usage_collection_preparation_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_preparation
    ADD CONSTRAINT usage_collection_preparation_pkey PRIMARY KEY (scope_id);


--
-- Name: usage_collection_snapshots usage_collection_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_snapshots
    ADD CONSTRAINT usage_collection_snapshots_pkey PRIMARY KEY (snapshot_id);


--
-- Name: usage_collection_source_guards usage_collection_source_guards_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_collection_source_guards
    ADD CONSTRAINT usage_collection_source_guards_pkey PRIMARY KEY (source_hash);


--
-- Name: usage_daily_summaries usage_daily_summaries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_daily_summaries
    ADD CONSTRAINT usage_daily_summaries_pkey PRIMARY KEY (scope_id, generation, summary_key);


--
-- Name: usage_dirty_partitions usage_dirty_partitions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_dirty_partitions
    ADD CONSTRAINT usage_dirty_partitions_pkey PRIMARY KEY (scope_id, subject_id, partition_key);


--
-- Name: usage_execution_bindings usage_execution_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_execution_bindings
    ADD CONSTRAINT usage_execution_bindings_pkey PRIMARY KEY (binding_id);


--
-- Name: usage_history_migration_gaps usage_history_migration_gaps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_history_migration_gaps
    ADD CONSTRAINT usage_history_migration_gaps_pkey PRIMARY KEY (source_key, record_key);


--
-- Name: usage_history_migration_state usage_history_migration_state_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_history_migration_state
    ADD CONSTRAINT usage_history_migration_state_pkey PRIMARY KEY (source_key);


--
-- Name: usage_history_schema_version usage_history_schema_version_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_history_schema_version
    ADD CONSTRAINT usage_history_schema_version_pkey PRIMARY KEY (version_key);


--
-- Name: usage_legacy_adoptions usage_legacy_adoptions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_legacy_adoptions
    ADD CONSTRAINT usage_legacy_adoptions_pkey PRIMARY KEY (task_id, task_created_at, session_id);


--
-- Name: usage_lifetime_summaries usage_lifetime_summaries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_lifetime_summaries
    ADD CONSTRAINT usage_lifetime_summaries_pkey PRIMARY KEY (scope_id, generation, summary_key);


--
-- Name: usage_live_links usage_live_links_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_live_links
    ADD CONSTRAINT usage_live_links_pkey PRIMARY KEY (source_table, observation_id);


--
-- Name: usage_observation_items usage_observation_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_observation_items
    ADD CONSTRAINT usage_observation_items_pkey PRIMARY KEY (source, item_id);


--
-- Name: usage_observation_sets usage_observation_sets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_observation_sets
    ADD CONSTRAINT usage_observation_sets_pkey PRIMARY KEY (source, binding_id, set_id);


--
-- Name: usage_preservation_cursors usage_preservation_cursors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_preservation_cursors
    ADD CONSTRAINT usage_preservation_cursors_pkey PRIMARY KEY (fence_id, source_key);


--
-- Name: usage_preservation_fences usage_preservation_fences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_preservation_fences
    ADD CONSTRAINT usage_preservation_fences_pkey PRIMARY KEY (fence_id);


--
-- Name: usage_projection_applied usage_projection_applied_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_applied
    ADD CONSTRAINT usage_projection_applied_pkey PRIMARY KEY (scope_id, generation, work_key);


--
-- Name: usage_projection_builds usage_projection_builds_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_builds
    ADD CONSTRAINT usage_projection_builds_pkey PRIMARY KEY (scope_id, generation, build_id);


--
-- Name: usage_projection_checkpoints usage_projection_checkpoints_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_checkpoints
    ADD CONSTRAINT usage_projection_checkpoints_pkey PRIMARY KEY (scope_id, generation, source_table);


--
-- Name: usage_projection_contributions usage_projection_contributions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_contributions
    ADD CONSTRAINT usage_projection_contributions_pkey PRIMARY KEY (scope_id, generation, build_id, fact_key, metric_kind, calendar, usage_date);


--
-- Name: usage_projection_generations usage_projection_generations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_generations
    ADD CONSTRAINT usage_projection_generations_pkey PRIMARY KEY (scope_id, generation);


--
-- Name: usage_projection_history usage_projection_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_history
    ADD CONSTRAINT usage_projection_history_pkey PRIMARY KEY (scope_id, generation, work_key);


--
-- Name: usage_projection_items usage_projection_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_items
    ADD CONSTRAINT usage_projection_items_pkey PRIMARY KEY (scope_id, generation, source_table, source_id);


--
-- Name: usage_projection_log usage_projection_log_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_log
    ADD CONSTRAINT usage_projection_log_pkey PRIMARY KEY (scope_id, commit_sequence);


--
-- Name: usage_projection_partitions usage_projection_partitions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_partitions
    ADD CONSTRAINT usage_projection_partitions_pkey PRIMARY KEY (scope_id, work_key);


--
-- Name: usage_projection_provider_options usage_projection_provider_options_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_provider_options
    ADD CONSTRAINT usage_projection_provider_options_pkey PRIMARY KEY (scope_id, generation, work_key, model, source, provider);


--
-- Name: usage_projection_replay_groups usage_projection_replay_groups_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_replay_groups
    ADD CONSTRAINT usage_projection_replay_groups_pkey PRIMARY KEY (scope_id, generation, group_id);


--
-- Name: usage_projection_resolutions usage_projection_resolutions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_resolutions
    ADD CONSTRAINT usage_projection_resolutions_pkey PRIMARY KEY (scope_id, generation, work_key);


--
-- Name: usage_projection_scopes usage_projection_scopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_scopes
    ADD CONSTRAINT usage_projection_scopes_pkey PRIMARY KEY (scope_id);


--
-- Name: usage_projection_source_versions usage_projection_source_versions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_source_versions
    ADD CONSTRAINT usage_projection_source_versions_pkey PRIMARY KEY (scope_id, source_table, source_id);


--
-- Name: usage_projection_summary_queue usage_projection_summary_queue_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_summary_queue
    ADD CONSTRAINT usage_projection_summary_queue_pkey PRIMARY KEY (scope_id, generation, summary_key);


--
-- Name: usage_projection_work usage_projection_work_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_projection_work
    ADD CONSTRAINT usage_projection_work_pkey PRIMARY KEY (scope_id, generation, work_key);


--
-- Name: usage_scope_fences usage_scope_fences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_scope_fences
    ADD CONSTRAINT usage_scope_fences_pkey PRIMARY KEY (fence_kind, fence_id);


--
-- Name: usage_scopes usage_scopes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_scopes
    ADD CONSTRAINT usage_scopes_pkey PRIMARY KEY (scope_id);


--
-- Name: usage_scopes usage_scopes_workspace_id_organization_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_scopes
    ADD CONSTRAINT usage_scopes_workspace_id_organization_id_key UNIQUE (workspace_id, organization_id);


--
-- Name: usage_subjects usage_subjects_incarnation_up_scope_id_task_id_task_incarna_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_subjects
    ADD CONSTRAINT usage_subjects_incarnation_up_scope_id_task_id_task_incarna_key UNIQUE (scope_id, task_id, task_incarnation_id, session_id, session_incarnation_id);


--
-- Name: usage_subjects usage_subjects_incarnation_upgrade_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_subjects
    ADD CONSTRAINT usage_subjects_incarnation_upgrade_pkey PRIMARY KEY (subject_id);


--
-- Name: usage_work_identities usage_work_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.usage_work_identities
    ADD CONSTRAINT usage_work_identities_pkey PRIMARY KEY (scope_id, subject_id, scheme, authority, external_id);


--
-- Name: user_agent_profile_recent_use user_agent_profile_recent_use_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_agent_profile_recent_use
    ADD CONSTRAINT user_agent_profile_recent_use_pkey PRIMARY KEY (user_id, context);


--
-- Name: user_terminals user_terminals_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_terminals
    ADD CONSTRAINT user_terminals_pkey PRIMARY KEY (id);


--
-- Name: user_terminals user_terminals_task_id_seq_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_terminals
    ADD CONSTRAINT user_terminals_task_id_seq_key UNIQUE (task_id, seq);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: utility_agent_calls utility_agent_calls_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.utility_agent_calls
    ADD CONSTRAINT utility_agent_calls_pkey PRIMARY KEY (id);


--
-- Name: utility_agents utility_agents_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.utility_agents
    ADD CONSTRAINT utility_agents_name_key UNIQUE (name);


--
-- Name: utility_agents utility_agents_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.utility_agents
    ADD CONSTRAINT utility_agents_pkey PRIMARY KEY (id);


--
-- Name: webpush_subscriptions webpush_subscriptions_endpoint_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webpush_subscriptions
    ADD CONSTRAINT webpush_subscriptions_endpoint_key UNIQUE (endpoint);


--
-- Name: webpush_subscriptions webpush_subscriptions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webpush_subscriptions
    ADD CONSTRAINT webpush_subscriptions_pkey PRIMARY KEY (id);


--
-- Name: webpush_vapid_keys webpush_vapid_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webpush_vapid_keys
    ADD CONSTRAINT webpush_vapid_keys_pkey PRIMARY KEY (id);


--
-- Name: workflow_step_decisions workflow_step_decisions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_decisions
    ADD CONSTRAINT workflow_step_decisions_pkey PRIMARY KEY (id);


--
-- Name: workflow_step_entries workflow_step_entries_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entries
    ADD CONSTRAINT workflow_step_entries_pkey PRIMARY KEY (id);


--
-- Name: workflow_step_entries workflow_step_entries_task_id_step_id_entry_seq_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entries
    ADD CONSTRAINT workflow_step_entries_task_id_step_id_entry_seq_key UNIQUE (task_id, step_id, entry_seq);


--
-- Name: workflow_step_entry_markers workflow_step_entry_markers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entry_markers
    ADD CONSTRAINT workflow_step_entry_markers_pkey PRIMARY KEY (id);


--
-- Name: workflow_step_participants workflow_step_participants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_participants
    ADD CONSTRAINT workflow_step_participants_pkey PRIMARY KEY (id);


--
-- Name: workflow_steps workflow_steps_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_steps
    ADD CONSTRAINT workflow_steps_pkey PRIMARY KEY (id);


--
-- Name: workflow_sync_configs workflow_sync_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_sync_configs
    ADD CONSTRAINT workflow_sync_configs_pkey PRIMARY KEY (workspace_id);


--
-- Name: workflow_templates workflow_templates_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_templates
    ADD CONSTRAINT workflow_templates_pkey PRIMARY KEY (id);


--
-- Name: workflows workflows_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflows
    ADD CONSTRAINT workflows_pkey PRIMARY KEY (id);


--
-- Name: workspace_agent_profile_mcp_selections workspace_agent_profile_mcp_selections_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_agent_profile_mcp_selections
    ADD CONSTRAINT workspace_agent_profile_mcp_selections_pkey PRIMARY KEY (workspace_id, profile_id, mcp_server_id);


--
-- Name: workspace_builtin_mcp_policies workspace_builtin_mcp_policies_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_builtin_mcp_policies
    ADD CONSTRAINT workspace_builtin_mcp_policies_pkey PRIMARY KEY (workspace_id);


--
-- Name: workspace_collaboration_grants workspace_collaboration_grants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_collaboration_grants
    ADD CONSTRAINT workspace_collaboration_grants_pkey PRIMARY KEY (caller_task_id, source_workspace_id, target_workspace_id);


--
-- Name: workspace_inventory_recovery_receipts workspace_inventory_recovery_receip_task_id_idempotency_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_inventory_recovery_receipts
    ADD CONSTRAINT workspace_inventory_recovery_receip_task_id_idempotency_key_key UNIQUE (task_id, idempotency_key);


--
-- Name: workspace_inventory_recovery_receipts workspace_inventory_recovery_receipts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_inventory_recovery_receipts
    ADD CONSTRAINT workspace_inventory_recovery_receipts_pkey PRIMARY KEY (id);


--
-- Name: workspace_members workspace_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_members
    ADD CONSTRAINT workspace_members_pkey PRIMARY KEY (workspace_id, user_id);


--
-- Name: workspace_profile_secret_bindings workspace_profile_secret_bindings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_profile_secret_bindings
    ADD CONSTRAINT workspace_profile_secret_bindings_pkey PRIMARY KEY (workspace_id, slot_id);


--
-- Name: workspaces workspaces_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspaces
    ADD CONSTRAINT workspaces_pkey PRIMARY KEY (id);


--
-- Name: automation_webhook_receipts_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX automation_webhook_receipts_due ON public.automation_webhook_receipts USING btree (state, next_attempt_at, created_at, id);


--
-- Name: automation_webhook_receipts_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX automation_webhook_receipts_pending ON public.automation_webhook_receipts USING btree (state, created_at);


--
-- Name: coordinator_proposals_open_target; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX coordinator_proposals_open_target ON public.coordinator_proposals USING btree (coordinator_id, kind, target_task_id) WHERE ((kind <> 'create_task'::text) AND (status = ANY (ARRAY['pending'::text, 'approving'::text, 'failed'::text])));


--
-- Name: idx_activity_run_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_activity_run_id ON public.office_activity_log USING btree (run_id) WHERE (run_id <> ''::text);


--
-- Name: idx_activity_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_activity_session_id ON public.office_activity_log USING btree (session_id) WHERE (session_id <> ''::text);


--
-- Name: idx_activity_workspace_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_activity_workspace_created ON public.office_activity_log USING btree (workspace_id, created_at DESC);


--
-- Name: idx_agent_delivery_cleanup_jobs_fair; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_cleanup_jobs_fair ON public.agent_delivery_cleanup_jobs USING btree (updated_at, session_id, incarnation_id);


--
-- Name: idx_agent_delivery_cleanup_jobs_phase; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_cleanup_jobs_phase ON public.agent_delivery_cleanup_jobs USING btree (phase, session_id, incarnation_id);


--
-- Name: idx_agent_delivery_cursors_retirement; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_cursors_retirement ON public.agent_delivery_cursors USING btree (session_id, incarnation_id, stream_id);


--
-- Name: idx_agent_delivery_cursors_session_stream; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_cursors_session_stream ON public.agent_delivery_cursors USING btree (session_id, stream_id);


--
-- Name: idx_agent_delivery_effects_owned_retirement; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_effects_owned_retirement ON public.agent_delivery_effects USING btree (session_id, effect_key) WHERE (session_id <> ''::text);


--
-- Name: idx_agent_delivery_effects_retirement; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_effects_retirement ON public.agent_delivery_effects USING btree (session_id, incarnation_id) WHERE (session_id <> ''::text);


--
-- Name: idx_agent_delivery_effects_stream_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_effects_stream_state ON public.agent_delivery_effects USING btree (stream_id, sequence, state);


--
-- Name: idx_agent_delivery_effects_unbound_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_effects_unbound_workflow ON public.agent_delivery_effects USING btree (effect_key) WHERE ((effect_type = 'workflow.on_turn_complete'::text) AND ((session_id = ''::text) OR (incarnation_id = ''::text)));


--
-- Name: idx_agent_delivery_inbox_retention_eligible; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_retention_eligible ON public.agent_delivery_inbox USING btree (projected_at, stream_id, sequence) WHERE ((payload_pruned_at IS NULL) AND (projected_at IS NOT NULL));


--
-- Name: idx_agent_delivery_inbox_retention_receipts; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_retention_receipts ON public.agent_delivery_inbox USING btree (stream_id, sequence) WHERE (payload_pruned_at IS NOT NULL);


--
-- Name: idx_agent_delivery_inbox_retirement; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_retirement ON public.agent_delivery_inbox USING btree (session_id, incarnation_id, stream_id, sequence);


--
-- Name: idx_agent_delivery_inbox_submission_terminal; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_submission_terminal ON public.agent_delivery_inbox USING btree (submission_id, stream_id) WHERE (terminal <> 0);


--
-- Name: idx_agent_delivery_inbox_terminal_sequence; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_terminal_sequence ON public.agent_delivery_inbox USING btree (stream_id, sequence) WHERE (terminal <> 0);


--
-- Name: idx_agent_delivery_inbox_unprojected; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_inbox_unprojected ON public.agent_delivery_inbox USING btree (stream_id, projected_at, sequence) WHERE (projected_at IS NULL);


--
-- Name: idx_agent_delivery_submissions_retention_eligible; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_submissions_retention_eligible ON public.agent_delivery_submissions USING btree (fully_settled_at, id) WHERE (payload_pruned_at IS NULL);


--
-- Name: idx_agent_delivery_submissions_retirement; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_submissions_retirement ON public.agent_delivery_submissions USING btree (session_id, incarnation_id, id);


--
-- Name: idx_agent_delivery_submissions_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_submissions_session ON public.agent_delivery_submissions USING btree (session_id, created_at DESC);


--
-- Name: idx_agent_delivery_terminal_lookup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_delivery_terminal_lookup ON public.agent_delivery_effects USING btree (effect_type, submission_id, stream_id, sequence);


--
-- Name: idx_agent_profiles_agent_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_profiles_agent_id ON public.agent_profiles USING btree (agent_id);


--
-- Name: idx_agent_profiles_reports_to; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_profiles_reports_to ON public.agent_profiles USING btree (reports_to) WHERE (reports_to <> ''::text);


--
-- Name: idx_agent_profiles_role; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_profiles_role ON public.agent_profiles USING btree (workspace_id, role) WHERE (role <> ''::text);


--
-- Name: idx_agent_profiles_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_profiles_workspace ON public.agent_profiles USING btree (workspace_id);


--
-- Name: idx_agent_wakeup_requests_causation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_agent_wakeup_requests_causation_id ON public.agent_wakeup_requests USING btree (causation_id) WHERE (causation_id <> ''::text);


--
-- Name: idx_agents_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_agents_name ON public.agents USING btree (name);


--
-- Name: idx_auth_api_tokens_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_api_tokens_user ON public.auth_api_tokens USING btree (user_id);


--
-- Name: idx_auth_sessions_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_auth_sessions_user ON public.auth_sessions USING btree (user_id);


--
-- Name: idx_automation_credential_choices_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_credential_choices_task ON public.automation_credential_choices USING btree (automation_id, kind, state);


--
-- Name: idx_automation_repositories_automation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_repositories_automation ON public.automation_repositories USING btree (automation_id);


--
-- Name: idx_automation_retry_groups_automation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_retry_groups_automation ON public.automation_retry_groups USING btree (automation_id, state);


--
-- Name: idx_automation_retry_launches_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_retry_launches_owner ON public.automation_retry_launches USING btree (automation_id, state);


--
-- Name: idx_automation_retry_operations_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_retry_operations_state ON public.automation_run_operations USING btree (state, lease_expires_at);


--
-- Name: idx_automation_retry_outbox_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_retry_outbox_pending ON public.automation_retry_outbox USING btree (state, enqueued_at);


--
-- Name: idx_automation_retry_outbox_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_retry_outbox_state ON public.automation_retry_outbox USING btree (state, lease_expires_at);


--
-- Name: idx_automation_run_intents_run; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_automation_run_intents_run ON public.automation_run_task_intents USING btree (run_id);


--
-- Name: idx_automation_runs_automation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_automation ON public.automation_runs USING btree (automation_id);


--
-- Name: idx_automation_runs_automation_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_automation_created ON public.automation_runs USING btree (automation_id, created_at DESC, id DESC);


--
-- Name: idx_automation_runs_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_created_at ON public.automation_runs USING btree (created_at DESC);


--
-- Name: idx_automation_runs_dedup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_dedup ON public.automation_runs USING btree (automation_id, dedup_key);


--
-- Name: idx_automation_runs_dedup_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_automation_runs_dedup_unique ON public.automation_runs USING btree (automation_id, dedup_key) WHERE (dedup_key <> ''::text);


--
-- Name: idx_automation_runs_retry_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_retry_due ON public.automation_runs USING btree (retry_state, retry_scheduled_at, retry_group_generation);


--
-- Name: idx_automation_runs_retry_group_attempt; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_automation_runs_retry_group_attempt ON public.automation_runs USING btree (retry_group_id, attempt_number) WHERE (retry_group_id <> ''::text);


--
-- Name: idx_automation_runs_task_creator; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_runs_task_creator ON public.automation_runs USING btree (task_id, protected_creator_user_id, created_at DESC);


--
-- Name: idx_automation_task_cleanup_jobs_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_task_cleanup_jobs_due ON public.automation_task_cleanup_jobs USING btree (updated_at, created_at);


--
-- Name: idx_automation_triggers_automation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_automation_triggers_automation ON public.automation_triggers USING btree (automation_id);


--
-- Name: idx_background_action_receipts_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_background_action_receipts_session ON public.task_session_background_action_receipts USING btree (session_id);


--
-- Name: idx_background_action_receipts_session_op; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_background_action_receipts_session_op ON public.task_session_background_action_receipts USING btree (session_id, operation_id);


--
-- Name: idx_background_runs_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_background_runs_session ON public.task_session_background_runs USING btree (session_id);


--
-- Name: idx_background_runs_workload; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_background_runs_workload ON public.task_session_background_runs USING btree (session_id, workload_id);


--
-- Name: idx_background_work_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_background_work_session ON public.task_session_background_work USING btree (session_id);


--
-- Name: idx_background_work_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_background_work_task ON public.task_session_background_work USING btree (task_id);


--
-- Name: idx_canvas_creation_authority_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_canvas_creation_authority_owner ON public.canvas_creation_authority USING btree (owner_user_id, consumed_at);


--
-- Name: idx_canvas_install_receipts_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_canvas_install_receipts_workspace ON public.canvas_install_receipts USING btree (workspace_id, created_at, preparation_id);


--
-- Name: idx_canvas_lifecycle_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_canvas_lifecycle_task ON public.canvas_lifecycle_metadata USING btree (task_id, updated_at, id);


--
-- Name: idx_canvas_lifecycle_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_canvas_lifecycle_workspace ON public.canvas_lifecycle_metadata USING btree (workspace_id, updated_at, id);


--
-- Name: idx_causation_refusal_agent_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_causation_refusal_agent_time ON public.office_causation_refusal USING btree (agent_profile_id, refused_at);


--
-- Name: idx_causation_refusal_ws_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_causation_refusal_ws_time ON public.office_causation_refusal USING btree (workspace_id, refused_at);


--
-- Name: idx_chat_handoffs_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_chat_handoffs_pending ON public.office_agent_chat_handoffs USING btree (queued) WHERE (queued = false);


--
-- Name: idx_commits_session_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_commits_session_time ON public.task_session_commits USING btree (session_id, committed_at);


--
-- Name: idx_continuation_snapshots_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_continuation_snapshots_session ON public.session_continuation_snapshots USING btree (session_id, created_at DESC);


--
-- Name: idx_coordinator_activity_class; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_class ON public.coordinator_activity USING btree (coordinator_id, action_class, created_at);


--
-- Name: idx_coordinator_activity_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_created ON public.coordinator_activity USING btree (created_at);


--
-- Name: idx_coordinator_activity_list; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_list ON public.coordinator_activity USING btree (coordinator_id, created_at DESC, id DESC);


--
-- Name: idx_coordinator_activity_target_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_target_task ON public.coordinator_activity USING btree (target_task_id);


--
-- Name: idx_coordinator_activity_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_turn ON public.coordinator_activity USING btree (turn_id);


--
-- Name: idx_coordinator_activity_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_activity_workspace ON public.coordinator_activity USING btree (workspace_id);


--
-- Name: idx_coordinator_class_changes_class; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_class_changes_class ON public.coordinator_class_changes USING btree (coordinator_id, class, changed_at DESC);


--
-- Name: idx_coordinator_class_reviews_class; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_class_reviews_class ON public.coordinator_class_reviews USING btree (coordinator_id, class, reviewed_at);


--
-- Name: idx_coordinator_dream_items_pos; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_dream_items_pos ON public.coordinator_dream_items USING btree (dream_id, "position");


--
-- Name: idx_coordinator_dreams_list; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_dreams_list ON public.coordinator_dreams USING btree (coordinator_id, started_at, id);


--
-- Name: idx_coordinator_dreams_running; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_dreams_running ON public.coordinator_dreams USING btree (coordinator_id) WHERE (status = 'running'::text);


--
-- Name: idx_coordinator_dreams_skipped; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_dreams_skipped ON public.coordinator_dreams USING btree (coordinator_id, input_hash) WHERE (status = 'skipped'::text);


--
-- Name: idx_coordinator_feedback_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_feedback_created ON public.coordinator_feedback USING btree (coordinator_id, created_at);


--
-- Name: idx_coordinator_feedback_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_feedback_unique ON public.coordinator_feedback USING btree (proposal_id, kind, transition_key);


--
-- Name: idx_coordinator_goals_active; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_goals_active ON public.coordinator_goals USING btree (coordinator_id) WHERE (status = 'active'::text);


--
-- Name: idx_coordinator_goals_history; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_goals_history ON public.coordinator_goals USING btree (coordinator_id, created_at, id);


--
-- Name: idx_coordinator_goals_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_goals_workspace ON public.coordinator_goals USING btree (workspace_id);


--
-- Name: idx_coordinator_moveback_seen_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_moveback_seen_at ON public.coordinator_moveback_seen USING btree (seen_at);


--
-- Name: idx_coordinator_outcomes_decided; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_outcomes_decided ON public.coordinator_outcomes USING btree (coordinator_id, decided_at, proposal_id);


--
-- Name: idx_coordinator_outcomes_final; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_outcomes_final ON public.coordinator_outcomes USING btree (final, graded_at);


--
-- Name: idx_coordinator_outcomes_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_outcomes_task ON public.coordinator_outcomes USING btree (task_id);


--
-- Name: idx_coordinator_pending_changes_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_pending_changes_status ON public.coordinator_pending_changes USING btree (coordinator_id, status, created_at);


--
-- Name: idx_coordinator_proposals_coordinator; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_proposals_coordinator ON public.coordinator_proposals USING btree (coordinator_id, status, created_at, id);


--
-- Name: idx_coordinator_proposals_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_proposals_task ON public.coordinator_proposals USING btree (task_id);


--
-- Name: idx_coordinator_proposals_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_proposals_turn ON public.coordinator_proposals USING btree (turn_id);


--
-- Name: idx_coordinator_replay_results_coord; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_replay_results_coord ON public.coordinator_replay_results USING btree (coordinator_id, created_at, id);


--
-- Name: idx_coordinator_replay_results_item; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_replay_results_item ON public.coordinator_replay_results USING btree (dream_id, item_id) WHERE ((dream_id IS NOT NULL) AND (item_id IS NOT NULL));


--
-- Name: idx_coordinator_replay_results_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_replay_results_status ON public.coordinator_replay_results USING btree (status, created_at);


--
-- Name: idx_coordinator_stalls_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_stalls_workspace ON public.coordinator_stalls USING btree (workspace_id);


--
-- Name: idx_coordinator_standing_orders_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_standing_orders_active ON public.coordinator_standing_orders USING btree (coordinator_id, retired_at, created_at, id);


--
-- Name: idx_coordinator_standing_orders_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_standing_orders_workspace ON public.coordinator_standing_orders USING btree (workspace_id);


--
-- Name: idx_coordinator_turn_calls_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_turn_calls_turn ON public.coordinator_turn_calls USING btree (turn_id, id);


--
-- Name: idx_coordinator_turns_list; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_turns_list ON public.coordinator_turns USING btree (coordinator_id, started_at, id);


--
-- Name: idx_coordinator_turns_session_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_turns_session_turn ON public.coordinator_turns USING btree (session_id, session_turn_id);


--
-- Name: idx_coordinator_unattended_turns_ledger; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_unattended_turns_ledger ON public.coordinator_unattended_turns USING btree (ledger_turn_id) WHERE (ledger_turn_id IS NOT NULL);


--
-- Name: idx_coordinator_unattended_turns_open; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_unattended_turns_open ON public.coordinator_unattended_turns USING btree (coordinator_id) WHERE (outcome IS NULL);


--
-- Name: idx_coordinator_unattended_turns_started; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_unattended_turns_started ON public.coordinator_unattended_turns USING btree (coordinator_id, started_at, id);


--
-- Name: idx_coordinator_wakes_episode; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_coordinator_wakes_episode ON public.coordinator_wakes USING btree (coordinator_id, task_id, kind, episode_key);


--
-- Name: idx_coordinator_wakes_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_wakes_status ON public.coordinator_wakes USING btree (coordinator_id, status, created_at, id);


--
-- Name: idx_coordinator_watch_projects_entry; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_watch_projects_entry ON public.coordinator_watch_projects USING btree (entry_kind, entry_id);


--
-- Name: idx_coordinator_watches_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_watches_workflow ON public.coordinator_watches USING btree (workflow_id);


--
-- Name: idx_coordinator_watches_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinator_watches_workspace ON public.coordinator_watches USING btree (workspace_id);


--
-- Name: idx_coordinators_workspace_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_coordinators_workspace_created ON public.coordinators USING btree (workspace_id, created_at, id);


--
-- Name: idx_desktop_discovery_roots_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_desktop_discovery_roots_state ON public.desktop_discovery_roots USING btree (state);


--
-- Name: idx_dynamic_agent_routes_execution_profile; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_dynamic_agent_routes_execution_profile ON public.dynamic_agent_routes USING btree (execution_profile_id);


--
-- Name: idx_dynamic_route_attempts_history_ordinal; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_dynamic_route_attempts_history_ordinal ON public.dynamic_route_attempts USING btree (COALESCE(history_profile_id, logical_profile_id), selection_ordinal);


--
-- Name: idx_dynamic_route_attempts_owner_generation; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_dynamic_route_attempts_owner_generation ON public.dynamic_route_attempts USING btree (COALESCE(route_id, session_id), route_generation);


--
-- Name: idx_dynamic_route_attempts_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_dynamic_route_attempts_session ON public.dynamic_route_attempts USING btree (session_id, route_generation);


--
-- Name: idx_dynamic_route_states_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_dynamic_route_states_owner ON public.dynamic_route_states USING btree (COALESCE(route_id, session_id));


--
-- Name: idx_dynamic_route_states_session; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_dynamic_route_states_session ON public.dynamic_route_states USING btree (session_id);


--
-- Name: idx_exact_task_command_operations_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_exact_task_command_operations_task ON public.exact_task_command_operations USING btree (workspace_id, task_id, created_at);


--
-- Name: idx_git_snapshots_environment; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_git_snapshots_environment ON public.task_session_git_snapshots USING btree (task_environment_id, created_at DESC);


--
-- Name: idx_git_snapshots_environment_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_git_snapshots_environment_type ON public.task_session_git_snapshots USING btree (task_environment_id, snapshot_type, created_at DESC);


--
-- Name: idx_git_snapshots_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_git_snapshots_session ON public.task_session_git_snapshots USING btree (session_id, created_at DESC);


--
-- Name: idx_git_snapshots_session_digest; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_git_snapshots_session_digest ON public.task_session_git_snapshots USING btree (session_id, content_digest);


--
-- Name: idx_git_snapshots_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_git_snapshots_type ON public.task_session_git_snapshots USING btree (session_id, snapshot_type);


--
-- Name: idx_github_pr_watches_discovered; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_github_pr_watches_discovered ON public.github_pr_watches USING btree (task_id, repository_id, pr_number) WHERE (pr_number <> 0);


--
-- Name: idx_github_pr_watches_searching; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_github_pr_watches_searching ON public.github_pr_watches USING btree (task_id, repository_id, branch) WHERE (pr_number = 0);


--
-- Name: idx_github_pr_watches_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_github_pr_watches_workspace ON public.github_pr_watches USING btree (workspace_id);


--
-- Name: idx_github_task_ci_pr_state_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_github_task_ci_pr_state_task ON public.github_task_ci_pr_state USING btree (task_id);


--
-- Name: idx_github_task_prs_pr_number; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_github_task_prs_pr_number ON public.github_task_prs USING btree (pr_number);


--
-- Name: idx_github_task_prs_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_github_task_prs_workspace ON public.github_task_prs USING btree (workspace_id);


--
-- Name: idx_gitlab_issue_watches_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gitlab_issue_watches_workspace_id ON public.gitlab_issue_watches USING btree (workspace_id);


--
-- Name: idx_gitlab_mr_watches_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gitlab_mr_watches_task_id ON public.gitlab_mr_watches USING btree (task_id);


--
-- Name: idx_gitlab_review_watches_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gitlab_review_watches_workspace_id ON public.gitlab_review_watches USING btree (workspace_id);


--
-- Name: idx_gitlab_task_mrs_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_gitlab_task_mrs_task_id ON public.gitlab_task_mrs USING btree (task_id);


--
-- Name: idx_handoff_completion_outbox_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_handoff_completion_outbox_pending ON public.office_handoff_completion_outbox USING btree (comment_event_pending, wake_pending, last_attempt_at, created_at);


--
-- Name: idx_harness_generations_current; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_harness_generations_current ON public.harness_session_generations USING btree (session_id, incarnation_id, generation DESC);


--
-- Name: idx_harness_native_rebinds_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_harness_native_rebinds_session ON public.harness_native_session_rebinds USING btree (session_id, incarnation_id, generation);


--
-- Name: idx_jira_issue_watches_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_jira_issue_watches_workspace ON public.jira_issue_watches USING btree (workspace_id);


--
-- Name: idx_launch_ledger_routine_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_launch_ledger_routine_time ON public.office_launch_ledger USING btree (routine_id, claimed_at);


--
-- Name: idx_launch_ledger_ws_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_launch_ledger_ws_time ON public.office_launch_ledger USING btree (workspace_id, claimed_at);


--
-- Name: idx_linear_issue_watches_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_linear_issue_watches_workspace ON public.linear_issue_watches USING btree (workspace_id);


--
-- Name: idx_llm_proxy_handles_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_llm_proxy_handles_workspace ON public.llm_proxy_secret_handles USING btree (workspace_id, created_at DESC);


--
-- Name: idx_mcp_registry_entries_name; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mcp_registry_entries_name ON public.mcp_registry_entries USING btree (name);


--
-- Name: idx_mcp_server_definitions_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_mcp_server_definitions_workspace ON public.mcp_server_definitions USING btree (workspace_id);


--
-- Name: idx_messages_author_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_author_type ON public.task_session_messages USING btree (task_session_id, author_type, type);


--
-- Name: idx_messages_clarification_bundle; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_clarification_bundle ON public.task_session_messages USING btree ((((metadata)::jsonb ->> 'pending_id'::text)), task_session_id) WHERE (type = 'clarification_request'::text);


--
-- Name: idx_messages_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_created_at ON public.task_session_messages USING btree (created_at);


--
-- Name: idx_messages_metadata_pending_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_metadata_pending_id ON public.task_session_messages USING btree (task_session_id, (((metadata)::jsonb ->> 'pending_id'::text)));


--
-- Name: idx_messages_metadata_pending_id_lookup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_metadata_pending_id_lookup ON public.task_session_messages USING btree ((((metadata)::jsonb ->> 'pending_id'::text)));


--
-- Name: idx_messages_metadata_pending_id_lookup_ordered; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_metadata_pending_id_lookup_ordered ON public.task_session_messages USING btree ((((metadata)::jsonb ->> 'pending_id'::text)), created_at, id) WHERE (((metadata)::jsonb ->> 'pending_id'::text) IS NOT NULL);


--
-- Name: idx_messages_metadata_tool_call_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_metadata_tool_call_id ON public.task_session_messages USING btree (task_session_id, (((metadata)::jsonb ->> 'tool_call_id'::text)));


--
-- Name: idx_messages_payload_digest; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_payload_digest ON public.task_session_messages USING btree (payload_digest);


--
-- Name: idx_messages_pending_prompt_seq; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_pending_prompt_seq ON public.task_session_messages USING btree (task_session_id) WHERE ((author_type = 'user'::text) AND (prompt_seq = 0));


--
-- Name: idx_messages_prompt_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_prompt_order ON public.task_session_messages USING btree (task_session_id, created_at, id);


--
-- Name: idx_messages_prompt_user_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_prompt_user_order ON public.task_session_messages USING btree (task_session_id, author_type, created_at, id);


--
-- Name: idx_messages_session_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_session_created ON public.task_session_messages USING btree (task_session_id, created_at);


--
-- Name: idx_messages_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_session_id ON public.task_session_messages USING btree (task_session_id);


--
-- Name: idx_messages_session_updated; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_session_updated ON public.task_session_messages USING btree (task_session_id, updated_at);


--
-- Name: idx_messages_task_author_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_task_author_created ON public.task_session_messages USING btree (task_id, author_type, type, created_at DESC);


--
-- Name: idx_messages_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_turn ON public.task_session_messages USING btree (turn_id);


--
-- Name: idx_messages_turn_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_messages_turn_id ON public.task_session_messages USING btree (turn_id);


--
-- Name: idx_notification_deliveries_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notification_deliveries_session_id ON public.notification_deliveries USING btree (task_session_id);


--
-- Name: idx_notification_providers_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notification_providers_user_id ON public.notification_providers USING btree (user_id);


--
-- Name: idx_notification_subscriptions_provider_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notification_subscriptions_provider_id ON public.notification_subscriptions USING btree (provider_id);


--
-- Name: idx_notification_subscriptions_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notification_subscriptions_user_id ON public.notification_subscriptions USING btree (user_id);


--
-- Name: idx_office_agent_pause_recoveries_agent; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_agent_pause_recoveries_agent ON public.office_agent_pause_recoveries USING btree (agent_id);


--
-- Name: idx_office_agent_pause_recoveries_failed_run; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_agent_pause_recoveries_failed_run ON public.office_agent_pause_recoveries USING btree (failed_run_id);


--
-- Name: idx_office_config_sync_manifest_entity; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_config_sync_manifest_entity ON public.office_config_sync_manifest USING btree (workspace_id, entity_id);


--
-- Name: idx_office_cost_agent; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_cost_agent ON public.office_cost_events USING btree (agent_profile_id);


--
-- Name: idx_office_cost_occurred; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_cost_occurred ON public.office_cost_events USING btree (occurred_at DESC);


--
-- Name: idx_office_cost_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_cost_task ON public.office_cost_events USING btree (task_id);


--
-- Name: idx_office_deferred_assignment_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_deferred_assignment_workspace ON public.office_deferred_assignments USING btree (workspace_id);


--
-- Name: idx_office_inbox_dismissals_kind; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_inbox_dismissals_kind ON public.office_inbox_dismissals USING btree (item_kind, item_id);


--
-- Name: idx_office_labels_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_labels_workspace ON public.office_labels USING btree (workspace_id);


--
-- Name: idx_office_routine_run_pause_once; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_office_routine_run_pause_once ON public.office_routine_runs USING btree (routine_id, pause_id) WHERE (pause_id <> ''::text);


--
-- Name: idx_office_routine_runs_active_fingerprint; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_routine_runs_active_fingerprint ON public.office_routine_runs USING btree (routine_id, dispatch_fingerprint, created_at DESC) WHERE (status = 'task_created'::text);


--
-- Name: idx_office_routine_runs_causation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_routine_runs_causation_id ON public.office_routine_runs USING btree (causation_id) WHERE (causation_id <> ''::text);


--
-- Name: idx_office_routine_runs_linked_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_routine_runs_linked_task ON public.office_routine_runs USING btree (linked_task_id, created_at DESC) WHERE (linked_task_id <> ''::text);


--
-- Name: idx_office_routine_runs_retention; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_routine_runs_retention ON public.office_routine_runs USING btree (routine_id, status, COALESCE(completed_at, created_at) DESC, id DESC);


--
-- Name: idx_office_run_sessions_capacity; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_run_sessions_capacity ON public.office_run_sessions USING btree (state, agent_profile_id, id);


--
-- Name: idx_office_run_sessions_live; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_run_sessions_live ON public.office_run_sessions USING btree (workspace_id, state);


--
-- Name: idx_office_run_sessions_run; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_run_sessions_run ON public.office_run_sessions USING btree (run_id, attempt);


--
-- Name: idx_office_task_labels_label; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_task_labels_label ON public.office_task_labels USING btree (label_id);


--
-- Name: idx_office_workspace_pause_active; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_office_workspace_pause_active ON public.office_workspace_pauses USING btree (workspace_id) WHERE (released_at IS NULL);


--
-- Name: idx_office_workspace_pause_history; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_workspace_pause_history ON public.office_workspace_pauses USING btree (workspace_id, created_at DESC);


--
-- Name: idx_org_secret_workspaces_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_org_secret_workspaces_workspace ON public.org_secret_workspaces USING btree (workspace_id);


--
-- Name: idx_org_units_org_parent; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_org_units_org_parent ON public.org_units USING btree (org_id, parent_id);


--
-- Name: idx_org_units_path; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_org_units_path ON public.org_units USING btree (path);


--
-- Name: idx_orgs_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_orgs_status ON public.orgs USING btree (status);


--
-- Name: idx_plugin_artifact_cleanup_jobs_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_artifact_cleanup_jobs_due ON public.plugin_artifact_cleanup_jobs USING btree (status, next_attempt_at);


--
-- Name: idx_plugin_delegated_human_responses_target; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_delegated_human_responses_target ON public.plugin_delegated_human_responses USING btree (target_id, consumed_at);


--
-- Name: idx_plugin_host_command_intents_target; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_host_command_intents_target ON public.plugin_host_command_intents USING btree (installation_id, workspace_id, target_id, created_at);


--
-- Name: idx_plugin_instances_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_instances_task ON public.plugin_instances USING btree (task_id, status);


--
-- Name: idx_plugin_instances_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_instances_workspace ON public.plugin_instances USING btree (workspace_id, status);


--
-- Name: idx_plugin_releases_instance; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_releases_instance ON public.plugin_releases USING btree (instance_id, created_at);


--
-- Name: idx_plugin_storage_reservations_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_plugin_storage_reservations_scope ON public.plugin_storage_reservations USING btree (workspace_id, status);


--
-- Name: idx_quick_terminal_tabs_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_quick_terminal_tabs_session ON public.quick_terminal_tabs USING btree (session_id);


--
-- Name: idx_quick_terminal_tabs_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_quick_terminal_tabs_workspace ON public.quick_terminal_tabs USING btree (user_id, workspace_id, sequence);


--
-- Name: idx_repos_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repos_workspace ON public.repositories USING btree (workspace_id) WHERE (deleted_at IS NULL);


--
-- Name: idx_repositories_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repositories_workspace_id ON public.repositories USING btree (workspace_id);


--
-- Name: idx_repository_branch_policies_repository_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_branch_policies_repository_id ON public.repository_branch_policies USING btree (repository_id);


--
-- Name: idx_repository_mcp_selections_definition; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_mcp_selections_definition ON public.repository_mcp_selections USING btree (mcp_server_id);


--
-- Name: idx_repository_scripts_repo_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_scripts_repo_id ON public.repository_scripts USING btree (repository_id);


--
-- Name: idx_repository_secret_bindings_repository; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_secret_bindings_repository ON public.repository_secret_bindings USING btree (repository_id);


--
-- Name: idx_repository_set_items_repository_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_set_items_repository_id ON public.repository_set_items USING btree (repository_id);


--
-- Name: idx_repository_set_items_set_position; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_set_items_set_position ON public.repository_set_items USING btree (repository_set_id, "position");


--
-- Name: idx_repository_sets_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_repository_sets_workspace_id ON public.repository_sets USING btree (workspace_id);


--
-- Name: idx_restore_attempts_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_restore_attempts_session ON public.session_restore_attempts USING btree (session_id, incarnation_id, created_at DESC);


--
-- Name: idx_run_chain_causation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_chain_causation_id ON public.runs USING btree (chain_causation_id);


--
-- Name: idx_run_claim_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_claim_order ON public.runs USING btree (status, priority_class, requested_at, id);


--
-- Name: idx_run_events_run_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_events_run_created ON public.run_events USING btree (run_id, created_at);


--
-- Name: idx_run_failure_scope_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_failure_scope_status ON public.runs USING btree (agent_profile_id, continuation_scope, status);


--
-- Name: idx_run_idempotency; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_run_idempotency ON public.runs USING btree (idempotency_key) WHERE (idempotency_key IS NOT NULL);


--
-- Name: idx_run_payload_comment_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_payload_comment_id ON public.runs USING btree ((((payload)::jsonb ->> 'comment_id'::text)));


--
-- Name: idx_run_self_trigger_total_window; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_self_trigger_total_window ON public.runs USING btree (agent_profile_id, actor_id, requested_at);


--
-- Name: idx_run_self_trigger_window; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_self_trigger_window ON public.runs USING btree (agent_profile_id, reason, actor_id, requested_at);


--
-- Name: idx_run_status_requested; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_run_status_requested ON public.runs USING btree (status, requested_at);


--
-- Name: idx_run_wake_wave; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_run_wake_wave ON public.runs USING btree (wake_wave_key, agent_profile_id) WHERE (wake_wave_key <> ''::text);


--
-- Name: idx_runs_assignment_rate_reason_requested; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_runs_assignment_rate_reason_requested ON public.runs USING btree (reason, requested_at);


--
-- Name: idx_runs_causation_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_runs_causation_id ON public.runs USING btree (causation_id) WHERE (causation_id <> ''::text);


--
-- Name: idx_runs_retention; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_runs_retention ON public.runs USING btree (agent_profile_id, status, COALESCE(finished_at, requested_at) DESC, id DESC);


--
-- Name: idx_runs_session_claimed; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_runs_session_claimed ON public.runs USING btree (session_id, claimed_at DESC) WHERE (session_id <> ''::text);


--
-- Name: idx_runs_session_recovery_block; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_runs_session_recovery_block ON public.runs USING btree (session_recovery_block_id) WHERE (session_recovery_block_id IS NOT NULL);


--
-- Name: idx_sentry_configs_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sentry_configs_workspace ON public.sentry_configs USING btree (workspace_id);


--
-- Name: idx_sentry_issue_watches_instance; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sentry_issue_watches_instance ON public.sentry_issue_watches USING btree (sentry_instance_id);


--
-- Name: idx_sentry_issue_watches_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sentry_issue_watches_workspace ON public.sentry_issue_watches USING btree (workspace_id);


--
-- Name: idx_session_commits_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_commits_session ON public.task_session_commits USING btree (session_id, committed_at DESC);


--
-- Name: idx_session_commits_sha; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_commits_sha ON public.task_session_commits USING btree (commit_sha);


--
-- Name: idx_session_file_reviews_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_file_reviews_session ON public.session_file_reviews USING btree (session_id);


--
-- Name: idx_session_recovery_blocks_open; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_recovery_blocks_open ON public.session_recovery_blocks USING btree (session_id, incarnation_id, state);


--
-- Name: idx_session_recovery_blocks_open_reason; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_session_recovery_blocks_open_reason ON public.session_recovery_blocks USING btree (session_id, incarnation_id, expected_generation, reason) WHERE (state = 'open'::text);


--
-- Name: idx_session_step_history_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_step_history_session ON public.session_step_history USING btree (session_id);


--
-- Name: idx_session_usage_buckets_coarse_interval_end; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_coarse_interval_end ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, coverage_end, coverage_start) WHERE ((source <> 'native'::text) AND (coverage_key !~~ 'point:%'::text));


--
-- Name: idx_session_usage_buckets_dimensions; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_dimensions ON public.session_usage_buckets USING btree (scope_id, selection_partition, model, provider, token_semantics_version);


--
-- Name: idx_session_usage_buckets_interval; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_interval ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, coverage_start, coverage_end);


--
-- Name: idx_session_usage_buckets_native_accounting_pending_v1; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_native_accounting_pending_v1 ON public.session_usage_buckets USING btree (scope_id, id) WHERE ((source = 'native'::text) AND ((turns IS NOT NULL) OR (native_accounting_version < 1)));


--
-- Name: idx_session_usage_buckets_segment_cost; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_cost ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_cost_bundle, selection_group, id);


--
-- Name: idx_session_usage_buckets_segment_cost_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_cost_range ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_cost_bundle, model, coverage_end, coverage_start);


--
-- Name: idx_session_usage_buckets_segment_dated_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_dated_tokens ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_bundle, selection_segment, id) WHERE ((coverage_start IS NOT NULL) AND ((input_tokens IS NOT NULL) OR (output_tokens IS NOT NULL) OR (cache_read_tokens IS NOT NULL) OR (cache_write_tokens IS NOT NULL) OR (reasoning_tokens IS NOT NULL) OR (total_tokens IS NOT NULL)));


--
-- Name: idx_session_usage_buckets_segment_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_group ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_group, id);


--
-- Name: idx_session_usage_buckets_segment_layout; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_layout ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_layout, selection_segment);


--
-- Name: idx_session_usage_buckets_segment_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_pending ON public.session_usage_buckets USING btree (scope_id, id) WHERE ((selection_bundle = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_session_usage_buckets_segment_priced; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_priced ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_segment, selection_bundle, coverage_start, id) WHERE (cost_subcents IS NOT NULL);


--
-- Name: idx_session_usage_buckets_segment_scan; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_scan ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_scan_key, id);


--
-- Name: idx_session_usage_buckets_segment_scan_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_scan_pending ON public.session_usage_buckets USING btree (scope_id, id) WHERE ((selection_scan_key = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_session_usage_buckets_segment_span; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_span ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_span_seconds);


--
-- Name: idx_session_usage_buckets_segment_token_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_token_range ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_token_bundle, model, coverage_end, coverage_start);


--
-- Name: idx_session_usage_buckets_segment_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_tokens ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_token_bundle, selection_group, id);


--
-- Name: idx_session_usage_buckets_segment_unknown_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_unknown_tokens ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_bundle, selection_segment, id) WHERE ((coverage_start IS NULL) AND (NOT ((input_tokens IS NOT NULL) OR (output_tokens IS NOT NULL) OR (cache_read_tokens IS NOT NULL) OR (cache_write_tokens IS NOT NULL) OR (reasoning_tokens IS NOT NULL) OR (total_tokens IS NOT NULL))) AND (selection_token_bundle <> ''::text));


--
-- Name: idx_session_usage_buckets_segment_unpriced; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_segment_unpriced ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_segment, selection_bundle, coverage_start, id) WHERE ((cost_subcents IS NULL) AND (selection_cost_bundle <> ''::text));


--
-- Name: idx_session_usage_buckets_selection; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_selection ON public.session_usage_buckets USING btree (scope_id, selection_partition, retired, selection_coverage, id);


--
-- Name: idx_session_usage_buckets_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_session ON public.session_usage_buckets USING btree (workspace_id, session_id, coverage_start);


--
-- Name: idx_session_usage_buckets_source_key; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_source_key ON public.session_usage_buckets USING btree (scope_id, id);


--
-- Name: idx_session_usage_buckets_subject_source; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_subject_source ON public.session_usage_buckets USING btree (scope_id, subject_id, id);


--
-- Name: idx_session_usage_buckets_work_version; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_work_version ON public.session_usage_buckets USING btree (scope_id, selection_version, id);


--
-- Name: idx_session_usage_buckets_workspace_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_buckets_workspace_date ON public.session_usage_buckets USING btree (workspace_id, coverage_start, source_date);


--
-- Name: idx_session_usage_measurements_coarse_interval_end; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_coarse_interval_end ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, coverage_end, coverage_start) WHERE ((source <> 'native'::text) AND (coverage_key !~~ 'point:%'::text));


--
-- Name: idx_session_usage_measurements_dimensions; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_dimensions ON public.session_usage_measurements USING btree (scope_id, selection_partition, model, provider, token_semantics_version);


--
-- Name: idx_session_usage_measurements_interval; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_interval ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, coverage_start, coverage_end);


--
-- Name: idx_session_usage_measurements_native_accounting_pending_v1; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_native_accounting_pending_v1 ON public.session_usage_measurements USING btree (scope_id, id) WHERE ((source = 'native'::text) AND ((turns IS NOT NULL) OR (native_accounting_version < 1)));


--
-- Name: idx_session_usage_measurements_segment_cost; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_cost ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_cost_bundle, selection_group, id);


--
-- Name: idx_session_usage_measurements_segment_cost_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_cost_range ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_cost_bundle, model, coverage_end, coverage_start);


--
-- Name: idx_session_usage_measurements_segment_dated_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_dated_tokens ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_bundle, selection_segment, id) WHERE ((coverage_start IS NOT NULL) AND ((input_tokens IS NOT NULL) OR (output_tokens IS NOT NULL) OR (cache_read_tokens IS NOT NULL) OR (cache_write_tokens IS NOT NULL) OR (reasoning_tokens IS NOT NULL) OR (total_tokens IS NOT NULL)));


--
-- Name: idx_session_usage_measurements_segment_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_group ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_group, id);


--
-- Name: idx_session_usage_measurements_segment_layout; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_layout ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_layout, selection_segment);


--
-- Name: idx_session_usage_measurements_segment_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_pending ON public.session_usage_measurements USING btree (scope_id, id) WHERE ((selection_bundle = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_session_usage_measurements_segment_priced; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_priced ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_segment, selection_bundle, coverage_start, id) WHERE (cost_subcents IS NOT NULL);


--
-- Name: idx_session_usage_measurements_segment_scan; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_scan ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_scan_key, id);


--
-- Name: idx_session_usage_measurements_segment_scan_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_scan_pending ON public.session_usage_measurements USING btree (scope_id, id) WHERE ((selection_scan_key = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_session_usage_measurements_segment_span; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_span ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_span_seconds);


--
-- Name: idx_session_usage_measurements_segment_token_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_token_range ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_token_bundle, model, coverage_end, coverage_start);


--
-- Name: idx_session_usage_measurements_segment_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_tokens ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_token_bundle, selection_group, id);


--
-- Name: idx_session_usage_measurements_segment_unknown_tokens; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_unknown_tokens ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_bundle, selection_segment, id) WHERE ((coverage_start IS NULL) AND (NOT ((input_tokens IS NOT NULL) OR (output_tokens IS NOT NULL) OR (cache_read_tokens IS NOT NULL) OR (cache_write_tokens IS NOT NULL) OR (reasoning_tokens IS NOT NULL) OR (total_tokens IS NOT NULL))) AND (selection_token_bundle <> ''::text));


--
-- Name: idx_session_usage_measurements_segment_unpriced; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_segment_unpriced ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_segment, selection_bundle, coverage_start, id) WHERE ((cost_subcents IS NULL) AND (selection_cost_bundle <> ''::text));


--
-- Name: idx_session_usage_measurements_selection; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_selection ON public.session_usage_measurements USING btree (scope_id, selection_partition, retired, selection_coverage, id);


--
-- Name: idx_session_usage_measurements_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_session ON public.session_usage_measurements USING btree (workspace_id, session_id, model);


--
-- Name: idx_session_usage_measurements_source_key; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_source_key ON public.session_usage_measurements USING btree (scope_id, id);


--
-- Name: idx_session_usage_measurements_subject_source; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_subject_source ON public.session_usage_measurements USING btree (scope_id, subject_id, id);


--
-- Name: idx_session_usage_measurements_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_task ON public.session_usage_measurements USING btree (workspace_id, task_id, model);


--
-- Name: idx_session_usage_measurements_work_version; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_work_version ON public.session_usage_measurements USING btree (scope_id, selection_version, id);


--
-- Name: idx_session_usage_measurements_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_session_usage_measurements_workspace ON public.session_usage_measurements USING btree (workspace_id, collected_at);


--
-- Name: idx_sessions_agent_started; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_agent_started ON public.task_sessions USING btree (agent_profile_id, started_at);


--
-- Name: idx_sessions_repo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_repo ON public.task_sessions USING btree (repository_id);


--
-- Name: idx_sessions_task_started; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_task_started ON public.task_sessions USING btree (task_id, started_at);


--
-- Name: idx_shared_secret_uses_secret_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shared_secret_uses_secret_time ON public.shared_secret_uses USING btree (secret_id, used_at DESC);


--
-- Name: idx_shared_secret_uses_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shared_secret_uses_task ON public.shared_secret_uses USING btree (task_id);


--
-- Name: idx_subagents_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_subagents_session_id ON public.task_session_subagents USING btree (task_session_id);


--
-- Name: idx_subagents_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_subagents_task_id ON public.task_session_subagents USING btree (task_id);


--
-- Name: idx_subagents_turn_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_subagents_turn_id ON public.task_session_subagents USING btree (turn_id);


--
-- Name: idx_task_cleanup_workspace_protection; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_cleanup_workspace_protection ON public.task_resource_cleanup_jobs USING btree (workspace_protection, task_id);


--
-- Name: idx_task_comments_task_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_comments_task_created ON public.task_comments USING btree (task_id, created_at);


--
-- Name: idx_task_completion_gate_history_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_completion_gate_history_task ON public.task_completion_gate_history USING btree (workspace_id, task_id, created_at, id);


--
-- Name: idx_task_completion_gate_operations_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_completion_gate_operations_task ON public.task_completion_gate_operations USING btree (workspace_id, task_id, created_at);


--
-- Name: idx_task_creation_attachments_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_creation_attachments_order ON public.task_creation_attachments USING btree (task_id, "position");


--
-- Name: idx_task_document_revisions_task_key; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_document_revisions_task_key ON public.task_document_revisions USING btree (task_id, document_key, revision_number DESC);


--
-- Name: idx_task_documents_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_documents_task_id ON public.task_documents USING btree (task_id);


--
-- Name: idx_task_environment_recovery_artifacts_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_recovery_artifacts_owner ON public.task_environment_recovery_artifacts USING btree (owner_task_id, ownership_generation, task_environment_id);


--
-- Name: idx_task_environment_recovery_claims_operation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_recovery_claims_operation ON public.task_environment_recovery_claims USING btree (operation_id);


--
-- Name: idx_task_environment_recovery_operations_runner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_recovery_operations_runner ON public.task_environment_recovery_operations USING btree (state, runner_instance_id, task_environment_id);


--
-- Name: idx_task_environment_repos_archived_branch_candidates; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_repos_archived_branch_candidates ON public.task_environment_repos USING btree (worktree_branch_owner, worktree_branch_compacted_at, status, deleted_at, updated_at, worktree_id, task_environment_id);


--
-- Name: idx_task_environment_repos_env_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_repos_env_id ON public.task_environment_repos USING btree (task_environment_id);


--
-- Name: idx_task_environment_repos_repository_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environment_repos_repository_id ON public.task_environment_repos USING btree (repository_id);


--
-- Name: idx_task_environments_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environments_status ON public.task_environments USING btree (status);


--
-- Name: idx_task_environments_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_environments_task_id ON public.task_environments USING btree (task_id);


--
-- Name: idx_task_management_claim_history_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_management_claim_history_task ON public.task_management_claim_history USING btree (workspace_id, task_id, created_at, id);


--
-- Name: idx_task_management_claims_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_management_claims_workspace ON public.task_management_claims USING btree (workspace_id, task_id);


--
-- Name: idx_task_mcp_selections_definition; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_mcp_selections_definition ON public.task_mcp_selections USING btree (mcp_server_id);


--
-- Name: idx_task_message_attachments_owner_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_message_attachments_owner_state ON public.task_message_attachments USING btree (owner_id, state, expires_at);


--
-- Name: idx_task_message_attachments_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_message_attachments_scope ON public.task_message_attachments USING btree (workspace_id, task_id, session_id, state);


--
-- Name: idx_task_message_send_operations_retention; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_message_send_operations_retention ON public.task_message_send_operations USING btree (created_at);


--
-- Name: idx_task_plan_comment_admissions_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_plan_comment_admissions_task ON public.task_plan_comment_admissions USING btree (task_id, plan_id);


--
-- Name: idx_task_plan_comments_task_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_plan_comments_task_order ON public.task_plan_comments USING btree (task_id, created_at, id);


--
-- Name: idx_task_plan_revisions_task_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_plan_revisions_task_created ON public.task_plan_revisions USING btree (task_id, created_at DESC);


--
-- Name: idx_task_plan_revisions_task_number; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_plan_revisions_task_number ON public.task_plan_revisions USING btree (task_id, revision_number DESC);


--
-- Name: idx_task_plans_id_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_task_plans_id_task_id ON public.task_plans USING btree (id, task_id);


--
-- Name: idx_task_plans_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_plans_task_id ON public.task_plans USING btree (task_id);


--
-- Name: idx_task_preview_feedback_admissions_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_preview_feedback_admissions_task ON public.task_preview_feedback_admissions USING btree (task_id);


--
-- Name: idx_task_preview_feedback_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_preview_feedback_order ON public.task_preview_feedback USING btree (task_id, created_at, id);


--
-- Name: idx_task_repos_repo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_repos_repo ON public.task_repositories USING btree (repository_id, task_id);


--
-- Name: idx_task_repos_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_repos_task ON public.task_repositories USING btree (task_id, repository_id);


--
-- Name: idx_task_repositories_repository_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_repositories_repository_id ON public.task_repositories USING btree (repository_id);


--
-- Name: idx_task_repositories_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_repositories_task_id ON public.task_repositories USING btree (task_id);


--
-- Name: idx_task_resource_cleanup_jobs_due; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_resource_cleanup_jobs_due ON public.task_resource_cleanup_jobs USING btree (state, next_attempt_at, created_at);


--
-- Name: idx_task_resource_cleanup_jobs_state_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_resource_cleanup_jobs_state_id ON public.task_resource_cleanup_jobs USING btree (state, id);


--
-- Name: idx_task_resource_cleanup_jobs_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_resource_cleanup_jobs_task_id ON public.task_resource_cleanup_jobs USING btree (task_id);


--
-- Name: idx_task_review_findings_anchor; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_review_findings_anchor ON public.task_review_findings USING btree (task_id, repository_name, file_path);


--
-- Name: idx_task_review_findings_run; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_review_findings_run ON public.task_review_findings USING btree (run_id);


--
-- Name: idx_task_review_findings_task_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_review_findings_task_status ON public.task_review_findings USING btree (task_id, status);


--
-- Name: idx_task_review_runs_entry_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_task_review_runs_entry_id ON public.task_review_runs USING btree (entry_id) WHERE (entry_id <> ''::text);


--
-- Name: idx_task_review_runs_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_review_runs_task ON public.task_review_runs USING btree (task_id, created_at);


--
-- Name: idx_task_session_mcp_exclusions_definition; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_session_mcp_exclusions_definition ON public.task_session_mcp_exclusions USING btree (mcp_server_id);


--
-- Name: idx_task_session_mcp_selections_definition; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_session_mcp_selections_definition ON public.task_session_mcp_selections USING btree (mcp_server_id);


--
-- Name: idx_task_session_notices_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_session_notices_time ON public.task_session_notices USING btree (session_id, first_at, notice_key);


--
-- Name: idx_task_sessions_environment_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_sessions_environment_task ON public.task_sessions USING btree (task_environment_id, task_id);


--
-- Name: idx_task_sessions_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_sessions_state ON public.task_sessions USING btree (state);


--
-- Name: idx_task_sessions_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_sessions_task_id ON public.task_sessions USING btree (task_id);


--
-- Name: idx_task_sessions_task_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_sessions_task_state ON public.task_sessions USING btree (task_id, state);


--
-- Name: idx_task_shares_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_shares_session ON public.task_shares USING btree (task_session_id);


--
-- Name: idx_task_status_summaries_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_status_summaries_workspace ON public.task_status_summaries USING btree (workspace_id);


--
-- Name: idx_task_step_transitions_from_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_step_transitions_from_workflow ON public.task_step_transitions USING btree (from_workflow_id, task_id);


--
-- Name: idx_task_step_transitions_occurred; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_step_transitions_occurred ON public.task_step_transitions USING btree (occurred_at);


--
-- Name: idx_task_step_transitions_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_step_transitions_task ON public.task_step_transitions USING btree (task_id, occurred_at, id);


--
-- Name: idx_task_step_transitions_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_step_transitions_task_id ON public.task_step_transitions USING btree (task_id, id);


--
-- Name: idx_task_step_transitions_to_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_step_transitions_to_workflow ON public.task_step_transitions USING btree (to_workflow_id, task_id);


--
-- Name: idx_task_transfer_audit_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_transfer_audit_task ON public.task_transfer_audit USING btree (task_id, created_at);


--
-- Name: idx_task_transfer_operations_idempotency; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_task_transfer_operations_idempotency ON public.task_transfer_operations USING btree (source_workspace_id, idempotency_key);


--
-- Name: idx_task_transfer_operations_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_transfer_operations_task ON public.task_transfer_operations USING btree (task_id, created_at);


--
-- Name: idx_task_usage_events_session_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_usage_events_session_turn ON public.task_usage_events USING btree (session_id, turn_id);


--
-- Name: idx_task_usage_events_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_usage_events_task ON public.task_usage_events USING btree (task_id, occurred_at, id);


--
-- Name: idx_task_walkthroughs_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_walkthroughs_task_id ON public.task_walkthroughs USING btree (task_id);


--
-- Name: idx_task_workflow_session_bindings_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workflow_session_bindings_session ON public.task_workflow_session_bindings USING btree (session_id);


--
-- Name: idx_task_workflow_session_bindings_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workflow_session_bindings_workflow ON public.task_workflow_session_bindings USING btree (workflow_id, target_key);


--
-- Name: idx_task_workspace_folders_task_position; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workspace_folders_task_position ON public.task_workspace_folders USING btree (task_id, "position");


--
-- Name: idx_task_workspace_group_members_cascade; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workspace_group_members_cascade ON public.task_workspace_group_members USING btree (released_by_cascade_id);


--
-- Name: idx_task_workspace_group_members_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workspace_group_members_task ON public.task_workspace_group_members USING btree (task_id);


--
-- Name: idx_task_workspace_groups_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workspace_groups_owner ON public.task_workspace_groups USING btree (owner_task_id);


--
-- Name: idx_task_workspace_groups_workspace; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_task_workspace_groups_workspace ON public.task_workspace_groups USING btree (workspace_id);


--
-- Name: idx_tasks_archived_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_archived_at ON public.tasks USING btree (archived_at);


--
-- Name: idx_tasks_parent_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_parent_id ON public.tasks USING btree (parent_id);


--
-- Name: idx_tasks_project_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_project_id ON public.tasks USING btree (project_id);


--
-- Name: idx_tasks_queued_for_step; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_queued_for_step ON public.tasks USING btree (queued_for_step_id, queued_at);


--
-- Name: idx_tasks_updated; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_updated ON public.tasks USING btree (workspace_id, updated_at);


--
-- Name: idx_tasks_updated_at_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_updated_at_id ON public.tasks USING btree (updated_at, id);


--
-- Name: idx_tasks_workflow_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workflow_id ON public.tasks USING btree (workflow_id);


--
-- Name: idx_tasks_workflow_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workflow_state ON public.tasks USING btree (workflow_step_id, state);


--
-- Name: idx_tasks_workflow_step_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workflow_step_id ON public.tasks USING btree (workflow_step_id);


--
-- Name: idx_tasks_workspace_archived; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workspace_archived ON public.tasks USING btree (workspace_id, archived_at);


--
-- Name: idx_tasks_workspace_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workspace_created ON public.tasks USING btree (workspace_id, created_at);


--
-- Name: idx_tasks_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tasks_workspace_id ON public.tasks USING btree (workspace_id);


--
-- Name: idx_tree_hold_members_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tree_hold_members_task ON public.office_task_tree_hold_members USING btree (task_id);


--
-- Name: idx_tree_holds_root_mode; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tree_holds_root_mode ON public.office_task_tree_holds USING btree (root_task_id, mode, released_at);


--
-- Name: idx_turn_change_content_leases_expiry; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_change_content_leases_expiry ON public.turn_change_content_leases USING btree (change_set_id, expires_at);


--
-- Name: idx_turn_change_content_links_content; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_change_content_links_content ON public.turn_change_content_links USING btree (content_id);


--
-- Name: idx_turn_change_sets_history; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_change_sets_history ON public.turn_change_sets USING btree (task_id, session_id, turn_ordinal, id);


--
-- Name: idx_turn_change_sets_retention; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_change_sets_retention ON public.turn_change_sets USING btree (terminal_at, retain_until);


--
-- Name: idx_turn_file_changes_catalog; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_file_changes_catalog ON public.turn_file_changes USING btree (repository_change_id, id);


--
-- Name: idx_turn_repository_changes_checkout; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_repository_changes_checkout ON public.turn_repository_changes USING btree (checkout_id, created_at);


--
-- Name: idx_turn_repository_changes_export; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turn_repository_changes_export ON public.turn_repository_changes USING btree (export_state, export_next_attempt_at);


--
-- Name: idx_turns_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turns_session_id ON public.task_session_turns USING btree (task_session_id);


--
-- Name: idx_turns_session_started; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turns_session_started ON public.task_session_turns USING btree (task_session_id, started_at);


--
-- Name: idx_turns_session_times; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turns_session_times ON public.task_session_turns USING btree (task_session_id, started_at, completed_at);


--
-- Name: idx_turns_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turns_task ON public.task_session_turns USING btree (task_id);


--
-- Name: idx_turns_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_turns_task_id ON public.task_session_turns USING btree (task_id);


--
-- Name: idx_unit_members_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_unit_members_user ON public.unit_members USING btree (user_id);


--
-- Name: idx_usage_bucket_source_end; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_source_end ON public.session_usage_buckets USING btree (scope_id, source, retired, coverage_end, coverage_start, id);


--
-- Name: idx_usage_bucket_source_page; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_source_page ON public.session_usage_buckets USING btree (scope_id, source, retired, id);


--
-- Name: idx_usage_bucket_source_start; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_source_start ON public.session_usage_buckets USING btree (scope_id, source, retired, coverage_start, coverage_end, id);


--
-- Name: idx_usage_bucket_subject_coverage; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_subject_coverage ON public.session_usage_buckets USING btree (scope_id, subject_id, retired, coverage_start, coverage_end);


--
-- Name: idx_usage_bucket_unindexed; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_unindexed ON public.session_usage_buckets USING btree (scope_id, id) WHERE ((selection_partition = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_usage_bucket_unproven; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_bucket_unproven ON public.session_usage_buckets USING btree (scope_id, subject_id, id) WHERE ((work_status = 'unproven'::text) AND (source <> 'native'::text));


--
-- Name: idx_usage_canonical_lifetime; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_lifetime ON public.usage_canonical_facts USING btree (scope_id, generation, work_key, model, provider, subject_id, build_id) WHERE (coverage_kind = 'lifetime'::text);


--
-- Name: idx_usage_canonical_lifetime_work; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_lifetime_work ON public.usage_canonical_facts USING btree (scope_id, generation, work_key, build_id) WHERE (coverage_kind = 'lifetime'::text);


--
-- Name: idx_usage_canonical_segment_lifetime; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_segment_lifetime ON public.usage_canonical_facts USING btree (scope_id, generation, work_key, segment_key, build_id) WHERE (coverage_kind = 'lifetime'::text);


--
-- Name: idx_usage_canonical_subject; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_subject ON public.usage_canonical_facts USING btree (scope_id, generation, subject_id, coverage_start);


--
-- Name: idx_usage_canonical_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_time ON public.usage_canonical_facts USING btree (scope_id, generation, coverage_start, coverage_end);


--
-- Name: idx_usage_canonical_work; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_canonical_work ON public.usage_canonical_facts USING btree (scope_id, generation, work_key, build_id);


--
-- Name: idx_usage_collection_context_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_collection_context_scope ON public.usage_collection_contexts USING btree (scope_id);


--
-- Name: idx_usage_collection_sequence; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_collection_sequence ON public.usage_collection_bindings USING btree (scope_id, sequence);


--
-- Name: idx_usage_collection_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_collection_session ON public.usage_collection_bindings USING btree (task_id, task_incarnation_id, session_id, source_scope_status, sequence);


--
-- Name: idx_usage_collection_subject; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_collection_subject ON public.usage_collection_bindings USING btree (scope_id, subject_id, sequence);


--
-- Name: idx_usage_collection_subject_version; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_collection_subject_version ON public.usage_collection_bindings USING btree (subject_id, sequence);


--
-- Name: idx_usage_contribution_coarse_range; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_coarse_range ON public.usage_projection_contributions USING btree (scope_id, generation, coverage_end, coverage_start) WHERE (coverage_kind = ANY (ARRAY['calendar'::text, 'interval'::text]));


--
-- Name: idx_usage_contribution_model_provider_points; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_model_provider_points ON public.usage_projection_contributions USING btree (scope_id, generation, model, provider, calendar, coverage_kind, coverage_start) WHERE ((calendar = 'UTC'::text) AND (coverage_kind = 'point'::text));


--
-- Name: idx_usage_contribution_overlap; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_overlap ON public.usage_projection_contributions USING btree (scope_id, generation, coverage_kind, coverage_end, coverage_start);


--
-- Name: idx_usage_contribution_points; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_points ON public.usage_projection_contributions USING btree (scope_id, generation, calendar, coverage_kind, coverage_start);


--
-- Name: idx_usage_contribution_provider_points; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_provider_points ON public.usage_projection_contributions USING btree (scope_id, generation, provider, calendar, coverage_kind, coverage_start, coverage_end);


--
-- Name: idx_usage_contribution_summary; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_summary ON public.usage_projection_contributions USING btree (scope_id, generation, summary_key, build_id);


--
-- Name: idx_usage_contribution_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_time ON public.usage_projection_contributions USING btree (scope_id, generation, coverage_start, coverage_end);


--
-- Name: idx_usage_contribution_undated_interval_options; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_undated_interval_options ON public.usage_projection_contributions USING btree (scope_id, generation, model, source, provider, work_key, build_id) WHERE ((coverage_kind = 'interval'::text) AND (usage_date = ''::text));


--
-- Name: idx_usage_contribution_work; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_contribution_work ON public.usage_projection_contributions USING btree (scope_id, generation, work_key, build_id);


--
-- Name: idx_usage_current_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_current_task ON public.usage_collection_current_targets USING btree (scope_id, task_id, session_id);


--
-- Name: idx_usage_current_transcript; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_current_transcript ON public.usage_collection_current_targets USING btree (scope_id, external_session_id, subject_id);


--
-- Name: idx_usage_daily_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_daily_date ON public.usage_daily_summaries USING btree (scope_id, generation, calendar, usage_date, provider);


--
-- Name: idx_usage_execution_bindings_subject; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_execution_bindings_subject ON public.usage_execution_bindings USING btree (scope_id, subject_id);


--
-- Name: idx_usage_execution_bindings_turn; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_execution_bindings_turn ON public.usage_execution_bindings USING btree (session_id, turn_id);


--
-- Name: idx_usage_items_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_items_scope ON public.usage_observation_items USING btree (scope_id, subject_id);


--
-- Name: idx_usage_items_set; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_items_set ON public.usage_observation_items USING btree (source, binding_id, set_id, retired, item_id);


--
-- Name: idx_usage_legacy_adoption_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_legacy_adoption_scope ON public.usage_legacy_adoptions USING btree (scope_id, task_id, native_upper_bound);


--
-- Name: idx_usage_live_links_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_live_links_session ON public.usage_live_links USING btree (live_session_id);


--
-- Name: idx_usage_live_links_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_live_links_task ON public.usage_live_links USING btree (live_task_id);


--
-- Name: idx_usage_live_resume; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_live_resume ON public.executors_running USING btree (resume_token, session_id);


--
-- Name: idx_usage_live_transcript; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_live_transcript ON public.task_sessions USING btree ((
CASE
    WHEN (metadata IS JSON OBJECT) THEN (((metadata)::json -> 'acp'::text) ->> 'session_id'::text)
    ELSE NULL::text
END));


--
-- Name: idx_usage_measurement_source_end; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_measurement_source_end ON public.session_usage_measurements USING btree (scope_id, source, retired, coverage_end, coverage_start, id);


--
-- Name: idx_usage_measurement_source_page; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_measurement_source_page ON public.session_usage_measurements USING btree (scope_id, source, retired, id);


--
-- Name: idx_usage_measurement_source_start; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_measurement_source_start ON public.session_usage_measurements USING btree (scope_id, source, retired, coverage_start, coverage_end, id);


--
-- Name: idx_usage_measurement_unindexed; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_measurement_unindexed ON public.session_usage_measurements USING btree (scope_id, id) WHERE ((selection_partition = ''::text) AND (scope_id <> ''::text));


--
-- Name: idx_usage_measurement_unproven; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_measurement_unproven ON public.session_usage_measurements USING btree (scope_id, subject_id, id) WHERE ((work_status = 'unproven'::text) AND (source <> 'native'::text));


--
-- Name: idx_usage_migration_gap_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_migration_gap_scope ON public.usage_history_migration_gaps USING btree (workspace_id, organization_id);


--
-- Name: idx_usage_native_accounting_state; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_native_accounting_state ON public.usage_projection_scopes USING btree (native_accounting_source_version, scope_id);


--
-- Name: idx_usage_native_event; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_usage_native_event ON public.session_usage_buckets USING btree (source_record_id) WHERE (source = 'native'::text);


--
-- Name: idx_usage_preservation_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_preservation_task ON public.usage_preservation_fences USING btree (task_id, task_created_at, state);


--
-- Name: idx_usage_projection_build_gc; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_build_gc ON public.usage_projection_builds USING btree (state, scope_id, generation, build_id);


--
-- Name: idx_usage_projection_collected; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_collected ON public.usage_projection_history USING btree (scope_id, generation, collected_at);


--
-- Name: idx_usage_projection_earliest; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_earliest ON public.usage_projection_history USING btree (scope_id, generation, earliest);


--
-- Name: idx_usage_projection_generation_work; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_generation_work ON public.usage_projection_generations USING btree (state, updated_at);


--
-- Name: idx_usage_projection_history_mixed_coverage; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_history_mixed_coverage ON public.usage_projection_history USING btree (scope_id, generation) WHERE ((lifetime_count > 0) AND (dated_count > 0));


--
-- Name: idx_usage_projection_latest; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_latest ON public.usage_projection_history USING btree (scope_id, generation, latest);


--
-- Name: idx_usage_projection_provider_options_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_provider_options_pending ON public.usage_projection_history USING btree (scope_id, generation, work_key) WHERE ((provider_options_ready = 0) OR (provider_options_version = 0));


--
-- Name: idx_usage_projection_provider_options_report; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_provider_options_report ON public.usage_projection_provider_options USING btree (scope_id, generation, model, source, provider, work_key);


--
-- Name: idx_usage_projection_provider_options_work; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_provider_options_work ON public.usage_projection_provider_options USING btree (scope_id, generation, work_key, model, source, provider);


--
-- Name: idx_usage_projection_publication_group; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_publication_group ON public.usage_projection_work USING btree (scope_id, generation, publish_group, state);


--
-- Name: idx_usage_projection_scope_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_scope_active ON public.usage_projection_scopes USING btree (active_generation, updated_at);


--
-- Name: idx_usage_projection_unindexed_buckets; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_unindexed_buckets ON public.session_usage_buckets USING btree (id) WHERE ((selection_partition = ''::text) AND (scope_id <> ''::text) AND (subject_id <> ''::text));


--
-- Name: idx_usage_projection_unindexed_measurements; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_projection_unindexed_measurements ON public.session_usage_measurements USING btree (id) WHERE ((selection_partition = ''::text) AND (scope_id <> ''::text) AND (subject_id <> ''::text));


--
-- Name: idx_usage_scope_projection_registration; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_scope_projection_registration ON public.usage_scopes USING btree (projection_registered, scope_id);


--
-- Name: idx_usage_scope_segment_repair; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_scope_segment_repair ON public.usage_scopes USING btree (segment_version, scope_id);


--
-- Name: idx_usage_source_binding_transcript; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_source_binding_transcript ON public.usage_collection_bindings USING btree (external_session_id, scope_id);


--
-- Name: idx_usage_source_guard_membership; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_source_guard_membership ON public.usage_collection_guard_workspaces USING btree (source_hash, workspace_hash);


--
-- Name: idx_usage_source_guard_scope; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_source_guard_scope ON public.usage_collection_source_guards USING btree (scope_hash);


--
-- Name: idx_usage_source_subject_identity; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_source_subject_identity ON public.usage_subjects USING btree (task_id, task_incarnation_id, session_id, session_incarnation_id, scope_id);


--
-- Name: idx_usage_subject_work_repair; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_subject_work_repair ON public.usage_subjects USING btree (work_repair_pending, scope_id, subject_id);


--
-- Name: idx_usage_subject_work_target; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_subject_work_target ON public.usage_subjects USING btree (scope_id, work_repair_pending, work_repair_new_work, subject_id);


--
-- Name: idx_usage_work_pending; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_usage_work_pending ON public.usage_scopes USING btree (work_pending, scope_id);


--
-- Name: idx_user_terminals_env; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_terminals_env ON public.user_terminals USING btree (environment_id);


--
-- Name: idx_user_terminals_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_terminals_task ON public.user_terminals USING btree (task_id);


--
-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_email ON public.users USING btree (email);


--
-- Name: idx_users_org; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_org ON public.users USING btree (org_id);


--
-- Name: idx_utility_calls_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_utility_calls_created_at ON public.utility_agent_calls USING btree (created_at);


--
-- Name: idx_utility_calls_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_utility_calls_session_id ON public.utility_agent_calls USING btree (session_id);


--
-- Name: idx_utility_calls_utility_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_utility_calls_utility_id ON public.utility_agent_calls USING btree (utility_id);


--
-- Name: idx_wakeup_agent_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_wakeup_agent_status ON public.agent_wakeup_requests USING btree (agent_profile_id, status);


--
-- Name: idx_wakeup_idempotency; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_wakeup_idempotency ON public.agent_wakeup_requests USING btree (idempotency_key) WHERE ((idempotency_key IS NOT NULL) AND (idempotency_key <> ''::text));


--
-- Name: idx_webpush_subscriptions_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_webpush_subscriptions_user_id ON public.webpush_subscriptions USING btree (user_id);


--
-- Name: idx_workflow_step_decisions_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_decisions_active ON public.workflow_step_decisions USING btree (task_id, role) WHERE (superseded_at IS NULL);


--
-- Name: idx_workflow_step_decisions_participant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_decisions_participant ON public.workflow_step_decisions USING btree (participant_id);


--
-- Name: idx_workflow_step_decisions_task_step; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_decisions_task_step ON public.workflow_step_decisions USING btree (task_id, step_id);


--
-- Name: idx_workflow_step_entries_task_step; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_entries_task_step ON public.workflow_step_entries USING btree (task_id, step_id);


--
-- Name: idx_workflow_step_entry_markers_entry; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_entry_markers_entry ON public.workflow_step_entry_markers USING btree (entry_id);


--
-- Name: idx_workflow_step_participants_natural_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workflow_step_participants_natural_key ON public.workflow_step_participants USING btree (step_id, task_id, role, agent_profile_id);


--
-- Name: idx_workflow_step_participants_role; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_participants_role ON public.workflow_step_participants USING btree (step_id, role);


--
-- Name: idx_workflow_step_participants_step; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_participants_step ON public.workflow_step_participants USING btree (step_id);


--
-- Name: idx_workflow_step_participants_task; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_participants_task ON public.workflow_step_participants USING btree (task_id) WHERE (task_id <> ''::text);


--
-- Name: idx_workflow_step_participants_task_role; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_step_participants_task_role ON public.workflow_step_participants USING btree (task_id, role) WHERE (task_id <> ''::text);


--
-- Name: idx_workflow_steps_pull_from; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_steps_pull_from ON public.workflow_steps USING btree (pull_from_step_id);


--
-- Name: idx_workflow_steps_single_start; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_workflow_steps_single_start ON public.workflow_steps USING btree (workflow_id) WHERE (is_start_step = 1);


--
-- Name: idx_workflow_steps_workflow; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflow_steps_workflow ON public.workflow_steps USING btree (workflow_id);


--
-- Name: idx_workflows_workspace_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workflows_workspace_id ON public.workflows USING btree (workspace_id);


--
-- Name: idx_workspace_agent_profile_mcp_selections_definition; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspace_agent_profile_mcp_selections_definition ON public.workspace_agent_profile_mcp_selections USING btree (mcp_server_id);


--
-- Name: idx_workspace_inventory_recovery_environment; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspace_inventory_recovery_environment ON public.workspace_inventory_recovery_receipts USING btree (task_environment_id, created_at);


--
-- Name: idx_workspace_inventory_recovery_environment_repo; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspace_inventory_recovery_environment_repo ON public.workspace_inventory_recovery_receipts USING btree (task_id, environment_repo_id, created_at);


--
-- Name: idx_workspace_members_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspace_members_user ON public.workspace_members USING btree (user_id);


--
-- Name: idx_workspace_profile_secret_bindings_owner; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspace_profile_secret_bindings_owner ON public.workspace_profile_secret_bindings USING btree (profile_kind, profile_id);


--
-- Name: idx_workspaces_org; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspaces_org ON public.workspaces USING btree (org_id);


--
-- Name: idx_workspaces_unit; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_workspaces_unit ON public.workspaces USING btree (unit_id);


--
-- Name: task_conversation_dirty_order; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX task_conversation_dirty_order ON public.task_conversation_dirty USING btree (origin, queued_at, message_id);


--
-- Name: task_conversation_documents_session; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX task_conversation_documents_session ON public.task_conversation_documents USING btree (session_id);


--
-- Name: task_conversation_text; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX task_conversation_text ON public.task_conversation_documents USING gin (index_text public.gin_trgm_ops);


--
-- Name: uniq_improve_kandev_workflows; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_improve_kandev_workflows ON public.workflows USING btree (workspace_id, workflow_template_id, hidden) WHERE (workflow_template_id = ANY (ARRAY['improve-kandev'::text, 'report-kandev-issue'::text]));


--
-- Name: uniq_office_cost_usage_event; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_office_cost_usage_event ON public.office_cost_events USING btree (usage_event_id) WHERE (usage_event_id IS NOT NULL);


--
-- Name: uniq_org_units_personal; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_org_units_personal ON public.org_units USING btree (owner_user_id) WHERE (kind = 'personal'::text);


--
-- Name: uniq_org_units_root; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_org_units_root ON public.org_units USING btree (org_id) WHERE (kind = 'root'::text);


--
-- Name: uniq_repository_branch_policies_repository_lower_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_repository_branch_policies_repository_lower_name ON public.repository_branch_policies USING btree (repository_id, lower(name));


--
-- Name: uniq_repository_sets_workspace_lower_name; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_repository_sets_workspace_lower_name ON public.repository_sets USING btree (workspace_id, lower(name));


--
-- Name: uniq_session_commits_session_sha; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_session_commits_session_sha ON public.task_session_commits USING btree (session_id, commit_sha);


--
-- Name: uniq_task_environments_task_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_task_environments_task_id ON public.task_environments USING btree (task_id) WHERE (retired_at IS NULL);


--
-- Name: uniq_task_environments_worktree_preparation_root; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_task_environments_worktree_preparation_root ON public.task_environments USING btree (lower(worktree_preparation_root)) WHERE (worktree_preparation_root IS NOT NULL);


--
-- Name: uniq_task_message_send_operations_identity; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_task_message_send_operations_identity ON public.task_message_send_operations USING btree (sender_task_id, sender_session_id, operation_id COLLATE "C");


--
-- Name: uniq_task_usage_events_usage_event_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_task_usage_events_usage_event_id ON public.task_usage_events USING btree (usage_event_id);


--
-- Name: uniq_tasks_external_id; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_tasks_external_id ON public.tasks USING btree (workspace_id, external_id) WHERE (external_id IS NOT NULL);


--
-- Name: uniq_workflow_step_decisions_active_decider; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uniq_workflow_step_decisions_active_decider ON public.workflow_step_decisions USING btree (task_id, step_id, decider_id, role) WHERE ((superseded_at IS NULL) AND (decider_id <> ''::text) AND (role <> ''::text));


--
-- Name: automation_runs automation_retry_admission_owner_delete; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_admission_owner_delete BEFORE DELETE ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_admission_owner_guard();


--
-- Name: automation_runs automation_retry_admission_owner_insert; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_admission_owner_insert AFTER INSERT ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_admission_owner_guard();


--
-- Name: automation_runs automation_retry_admission_owner_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_admission_owner_update AFTER UPDATE OF task_id ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_admission_owner_guard();


--
-- Name: automation_runs automation_retry_legacy_quarantine_insert; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_legacy_quarantine_insert AFTER INSERT ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_legacy_quarantine_guard();


--
-- Name: automation_runs automation_retry_legacy_quarantine_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_legacy_quarantine_update AFTER UPDATE OF task_id, session_id, status ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_legacy_quarantine_guard();


--
-- Name: automation_run_operations automation_retry_operation_owner_insert; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_operation_owner_insert AFTER INSERT ON public.automation_run_operations FOR EACH ROW EXECUTE FUNCTION public.automation_retry_operation_owner_guard();


--
-- Name: automation_run_operations automation_retry_operation_owner_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_operation_owner_update AFTER UPDATE OF external_task_id ON public.automation_run_operations FOR EACH ROW EXECUTE FUNCTION public.automation_retry_operation_owner_guard();


--
-- Name: automation_run_operations automation_retry_operation_quarantine_insert; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_operation_quarantine_insert AFTER INSERT ON public.automation_run_operations FOR EACH ROW EXECUTE FUNCTION public.automation_retry_operation_quarantine_guard();


--
-- Name: automation_run_operations automation_retry_operation_quarantine_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_operation_quarantine_update AFTER UPDATE OF external_task_id ON public.automation_run_operations FOR EACH ROW EXECUTE FUNCTION public.automation_retry_operation_quarantine_guard();


--
-- Name: task_sessions automation_retry_retired_session_identity; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_retired_session_identity BEFORE INSERT ON public.task_sessions FOR EACH ROW EXECUTE FUNCTION public.automation_retry_retired_session_identity_guard();


--
-- Name: task_session_turns automation_retry_retired_turn_identity; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_retired_turn_identity BEFORE INSERT ON public.task_session_turns FOR EACH ROW EXECUTE FUNCTION public.automation_retry_retired_turn_identity_guard();


--
-- Name: automation_runs automation_retry_run_identity; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_run_identity BEFORE UPDATE ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_run_identity_guard();


--
-- Name: automation_runs automation_retry_run_retention; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_run_retention BEFORE DELETE ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_run_retention_guard();


--
-- Name: automation_runs automation_retry_run_terminal; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_run_terminal BEFORE UPDATE OF status ON public.automation_runs FOR EACH ROW EXECUTE FUNCTION public.automation_retry_run_terminal_guard();


--
-- Name: task_sessions automation_retry_session_identity; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_session_identity BEFORE INSERT ON public.task_sessions FOR EACH ROW EXECUTE FUNCTION public.automation_retry_session_identity_guard();


--
-- Name: task_session_turns automation_retry_turn_identity; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER automation_retry_turn_identity BEFORE INSERT ON public.task_session_turns FOR EACH ROW EXECUTE FUNCTION public.automation_retry_turn_identity_guard();


--
-- Name: task_session_messages conversation_source_message_revision_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER conversation_source_message_revision_trigger AFTER INSERT OR DELETE OR UPDATE ON public.task_session_messages FOR EACH ROW EXECUTE FUNCTION public.conversation_source_message_revision();


--
-- Name: task_session_turns conversation_source_turn_revision_trigger; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER conversation_source_turn_revision_trigger AFTER INSERT OR DELETE OR UPDATE ON public.task_session_turns FOR EACH ROW EXECUTE FUNCTION public.conversation_source_turn_revision();


--
-- Name: github_user_connections github_user_connections_registration_insert; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER github_user_connections_registration_insert BEFORE INSERT ON public.github_user_connections FOR EACH ROW EXECUTE FUNCTION public.github_validate_user_connection_registration();


--
-- Name: github_user_connections github_user_connections_registration_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER github_user_connections_registration_update BEFORE UPDATE OF workspace_id, app_registration_id ON public.github_user_connections FOR EACH ROW EXECUTE FUNCTION public.github_validate_user_connection_registration();


--
-- Name: github_workspace_connections github_workspace_connections_registration_delete; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER github_workspace_connections_registration_delete BEFORE DELETE ON public.github_workspace_connections FOR EACH ROW EXECUTE FUNCTION public.github_validate_workspace_connection_registration();


--
-- Name: github_workspace_connections github_workspace_connections_registration_update; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER github_workspace_connections_registration_update BEFORE UPDATE OF source, app_registration_id ON public.github_workspace_connections FOR EACH ROW EXECUTE FUNCTION public.github_validate_workspace_connection_registration();


--
-- Name: task_session_messages task_conversation_message_change; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER task_conversation_message_change AFTER INSERT OR DELETE OR UPDATE OF content, type, author_type, task_session_id ON public.task_session_messages FOR EACH ROW EXECUTE FUNCTION public.task_conversation_track();


--
-- Name: agent_profile_mcp_configs agent_profile_mcp_configs_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profile_mcp_configs
    ADD CONSTRAINT agent_profile_mcp_configs_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.agent_profiles(id) ON DELETE CASCADE;


--
-- Name: agent_profile_orders agent_profile_orders_agent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profile_orders
    ADD CONSTRAINT agent_profile_orders_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.agents(id) ON DELETE CASCADE;


--
-- Name: agent_profiles agent_profiles_agent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.agent_profiles
    ADD CONSTRAINT agent_profiles_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.agents(id) ON DELETE CASCADE;


--
-- Name: auth_external_agent_grants auth_external_agent_grants_token_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.auth_external_agent_grants
    ADD CONSTRAINT auth_external_agent_grants_token_id_fkey FOREIGN KEY (token_id) REFERENCES public.auth_api_tokens(id) ON DELETE CASCADE;


--
-- Name: automation_credential_choices automation_credential_choices_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_credential_choices
    ADD CONSTRAINT automation_credential_choices_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_pr_continuations automation_pr_continuations_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_pr_continuations
    ADD CONSTRAINT automation_pr_continuations_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_pr_observations automation_pr_observations_trigger_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_pr_observations
    ADD CONSTRAINT automation_pr_observations_trigger_id_fkey FOREIGN KEY (trigger_id) REFERENCES public.automation_triggers(id) ON DELETE CASCADE;


--
-- Name: automation_repositories automation_repositories_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_repositories
    ADD CONSTRAINT automation_repositories_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_retry_event_receipts automation_retry_event_receipts_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_event_receipts
    ADD CONSTRAINT automation_retry_event_receipts_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.automation_runs(id) ON DELETE SET NULL;


--
-- Name: automation_retry_groups automation_retry_groups_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_groups
    ADD CONSTRAINT automation_retry_groups_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_retry_outbox automation_retry_outbox_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_retry_outbox
    ADD CONSTRAINT automation_retry_outbox_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.automation_runs(id) ON DELETE SET NULL;


--
-- Name: automation_run_operations automation_run_operations_intent_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_operations
    ADD CONSTRAINT automation_run_operations_intent_id_fkey FOREIGN KEY (intent_id) REFERENCES public.automation_run_task_intents(intent_id);


--
-- Name: automation_run_operations automation_run_operations_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_operations
    ADD CONSTRAINT automation_run_operations_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.automation_runs(id) ON DELETE SET NULL;


--
-- Name: automation_run_task_intents automation_run_task_intents_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_run_task_intents
    ADD CONSTRAINT automation_run_task_intents_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.automation_runs(id) ON DELETE SET NULL;


--
-- Name: automation_runs automation_runs_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_runs
    ADD CONSTRAINT automation_runs_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_triggers automation_triggers_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_triggers
    ADD CONSTRAINT automation_triggers_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_webhook_bindings automation_webhook_bindings_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_bindings
    ADD CONSTRAINT automation_webhook_bindings_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_webhook_bindings automation_webhook_bindings_trigger_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_bindings
    ADD CONSTRAINT automation_webhook_bindings_trigger_id_fkey FOREIGN KEY (trigger_id) REFERENCES public.automation_triggers(id) ON DELETE CASCADE;


--
-- Name: automation_webhook_receipts automation_webhook_receipts_automation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_receipts
    ADD CONSTRAINT automation_webhook_receipts_automation_id_fkey FOREIGN KEY (automation_id) REFERENCES public.automations(id) ON DELETE CASCADE;


--
-- Name: automation_webhook_receipts automation_webhook_receipts_binding_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.automation_webhook_receipts
    ADD CONSTRAINT automation_webhook_receipts_binding_id_fkey FOREIGN KEY (binding_id) REFERENCES public.automation_webhook_bindings(id) ON DELETE CASCADE;


--
-- Name: conversation_session_revisions conversation_session_revisions_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.conversation_session_revisions
    ADD CONSTRAINT conversation_session_revisions_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: dynamic_agent_profiles dynamic_agent_profiles_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_agent_profiles
    ADD CONSTRAINT dynamic_agent_profiles_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.agent_profiles(id) ON DELETE CASCADE;


--
-- Name: dynamic_agent_routes dynamic_agent_routes_dynamic_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_agent_routes
    ADD CONSTRAINT dynamic_agent_routes_dynamic_profile_id_fkey FOREIGN KEY (dynamic_profile_id) REFERENCES public.dynamic_agent_profiles(profile_id) ON DELETE CASCADE;


--
-- Name: dynamic_agent_routes dynamic_agent_routes_execution_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_agent_routes
    ADD CONSTRAINT dynamic_agent_routes_execution_profile_id_fkey FOREIGN KEY (execution_profile_id) REFERENCES public.agent_profiles(id) ON DELETE RESTRICT;


--
-- Name: dynamic_route_attempts dynamic_route_attempts_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_route_attempts
    ADD CONSTRAINT dynamic_route_attempts_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: dynamic_route_states dynamic_route_states_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.dynamic_route_states
    ADD CONSTRAINT dynamic_route_states_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: executor_profiles executor_profiles_executor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.executor_profiles
    ADD CONSTRAINT executor_profiles_executor_id_fkey FOREIGN KEY (executor_id) REFERENCES public.executors(id);


--
-- Name: github_app_import_preparations github_app_import_preparations_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_import_preparations
    ADD CONSTRAINT github_app_import_preparations_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: github_app_registration_flows github_app_registration_flows_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_app_registration_flows
    ADD CONSTRAINT github_app_registration_flows_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: github_auth_flows github_auth_flows_app_registration_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_auth_flows
    ADD CONSTRAINT github_auth_flows_app_registration_id_fkey FOREIGN KEY (app_registration_id) REFERENCES public.github_app_registrations(id) ON DELETE RESTRICT;


--
-- Name: github_auth_flows github_auth_flows_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_auth_flows
    ADD CONSTRAINT github_auth_flows_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: github_user_connection_versions github_user_connection_versions_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_user_connection_versions
    ADD CONSTRAINT github_user_connection_versions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: github_user_connections github_user_connections_app_registration_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_user_connections
    ADD CONSTRAINT github_user_connections_app_registration_id_fkey FOREIGN KEY (app_registration_id) REFERENCES public.github_app_registrations(id) ON DELETE RESTRICT;


--
-- Name: github_user_connections github_user_connections_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_user_connections
    ADD CONSTRAINT github_user_connections_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: github_webhook_deliveries github_webhook_deliveries_app_registration_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_webhook_deliveries
    ADD CONSTRAINT github_webhook_deliveries_app_registration_id_fkey FOREIGN KEY (app_registration_id) REFERENCES public.github_app_registrations(id) ON DELETE RESTRICT;


--
-- Name: github_workspace_connections github_workspace_connections_app_registration_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_workspace_connections
    ADD CONSTRAINT github_workspace_connections_app_registration_id_fkey FOREIGN KEY (app_registration_id) REFERENCES public.github_app_registrations(id) ON DELETE RESTRICT;


--
-- Name: github_workspace_connections github_workspace_connections_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.github_workspace_connections
    ADD CONSTRAINT github_workspace_connections_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: gitlab_configs gitlab_configs_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_configs
    ADD CONSTRAINT gitlab_configs_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: gitlab_task_mr_automation_options gitlab_task_mr_automation_options_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_automation_options
    ADD CONSTRAINT gitlab_task_mr_automation_options_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: gitlab_task_mr_options gitlab_task_mr_options_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_options
    ADD CONSTRAINT gitlab_task_mr_options_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: gitlab_task_mr_state gitlab_task_mr_state_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.gitlab_task_mr_state
    ADD CONSTRAINT gitlab_task_mr_state_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: harness_native_session_rebinds harness_native_session_rebinds_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.harness_native_session_rebinds
    ADD CONSTRAINT harness_native_session_rebinds_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: harness_session_generations harness_session_generations_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.harness_session_generations
    ADD CONSTRAINT harness_session_generations_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: jira_issue_watch_tasks jira_issue_watch_tasks_issue_watch_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.jira_issue_watch_tasks
    ADD CONSTRAINT jira_issue_watch_tasks_issue_watch_id_fkey FOREIGN KEY (issue_watch_id) REFERENCES public.jira_issue_watches(id) ON DELETE CASCADE;


--
-- Name: linear_issue_watch_pending_issues linear_issue_watch_pending_issues_issue_watch_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watch_pending_issues
    ADD CONSTRAINT linear_issue_watch_pending_issues_issue_watch_id_fkey FOREIGN KEY (issue_watch_id) REFERENCES public.linear_issue_watches(id) ON DELETE CASCADE;


--
-- Name: linear_issue_watch_tasks linear_issue_watch_tasks_issue_watch_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.linear_issue_watch_tasks
    ADD CONSTRAINT linear_issue_watch_tasks_issue_watch_id_fkey FOREIGN KEY (issue_watch_id) REFERENCES public.linear_issue_watches(id) ON DELETE CASCADE;


--
-- Name: notification_formatter_bindings notification_formatter_bindings_provider_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_formatter_bindings
    ADD CONSTRAINT notification_formatter_bindings_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES public.notification_providers(id) ON DELETE CASCADE;


--
-- Name: notification_subscriptions notification_subscriptions_provider_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_subscriptions
    ADD CONSTRAINT notification_subscriptions_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES public.notification_providers(id) ON DELETE CASCADE;


--
-- Name: office_agent_chat_handoffs office_agent_chat_handoffs_comment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_handoffs
    ADD CONSTRAINT office_agent_chat_handoffs_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.task_comments(id) ON DELETE CASCADE;


--
-- Name: office_agent_chat_handoffs office_agent_chat_handoffs_source_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_handoffs
    ADD CONSTRAINT office_agent_chat_handoffs_source_run_id_fkey FOREIGN KEY (source_run_id) REFERENCES public.runs(id) ON DELETE CASCADE;


--
-- Name: office_agent_chat_project_access office_agent_chat_project_access_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_agent_chat_project_access
    ADD CONSTRAINT office_agent_chat_project_access_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.office_projects(id) ON DELETE CASCADE;


--
-- Name: office_budget_claims office_budget_claims_policy_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_budget_claims
    ADD CONSTRAINT office_budget_claims_policy_id_fkey FOREIGN KEY (policy_id) REFERENCES public.office_budget_policies(id) ON DELETE CASCADE;


--
-- Name: office_routine_runs office_routine_runs_routine_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_routine_runs
    ADD CONSTRAINT office_routine_runs_routine_id_fkey FOREIGN KEY (routine_id) REFERENCES public.office_routines(id) ON DELETE CASCADE;


--
-- Name: office_routine_triggers office_routine_triggers_routine_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_routine_triggers
    ADD CONSTRAINT office_routine_triggers_routine_id_fkey FOREIGN KEY (routine_id) REFERENCES public.office_routines(id) ON DELETE CASCADE;


--
-- Name: office_run_route_attempts office_run_route_attempts_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_run_route_attempts
    ADD CONSTRAINT office_run_route_attempts_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.runs(id) ON DELETE CASCADE;


--
-- Name: office_task_labels office_task_labels_label_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_labels
    ADD CONSTRAINT office_task_labels_label_id_fkey FOREIGN KEY (label_id) REFERENCES public.office_labels(id) ON DELETE CASCADE;


--
-- Name: office_task_labels office_task_labels_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_labels
    ADD CONSTRAINT office_task_labels_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: office_task_tree_hold_members office_task_tree_hold_members_hold_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_tree_hold_members
    ADD CONSTRAINT office_task_tree_hold_members_hold_id_fkey FOREIGN KEY (hold_id) REFERENCES public.office_task_tree_holds(id) ON DELETE CASCADE;


--
-- Name: office_task_tree_hold_members office_task_tree_hold_members_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_tree_hold_members
    ADD CONSTRAINT office_task_tree_hold_members_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: office_task_tree_holds office_task_tree_holds_root_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_task_tree_holds
    ADD CONSTRAINT office_task_tree_holds_root_task_id_fkey FOREIGN KEY (root_task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: plugin_task_source_issue_links plugin_task_source_issue_links_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.plugin_task_source_issue_links
    ADD CONSTRAINT plugin_task_source_issue_links_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: repositories repositories_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repositories
    ADD CONSTRAINT repositories_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: repository_branch_policies repository_branch_policies_repository_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_branch_policies
    ADD CONSTRAINT repository_branch_policies_repository_id_fkey FOREIGN KEY (repository_id) REFERENCES public.repositories(id) ON DELETE CASCADE;


--
-- Name: repository_mcp_selections repository_mcp_selections_mcp_server_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_mcp_selections
    ADD CONSTRAINT repository_mcp_selections_mcp_server_id_fkey FOREIGN KEY (mcp_server_id) REFERENCES public.mcp_server_definitions(id) ON DELETE CASCADE;


--
-- Name: repository_scripts repository_scripts_repository_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_scripts
    ADD CONSTRAINT repository_scripts_repository_id_fkey FOREIGN KEY (repository_id) REFERENCES public.repositories(id) ON DELETE CASCADE;


--
-- Name: repository_secret_bindings repository_secret_bindings_repository_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_secret_bindings
    ADD CONSTRAINT repository_secret_bindings_repository_id_fkey FOREIGN KEY (repository_id) REFERENCES public.repositories(id) ON DELETE CASCADE;


--
-- Name: repository_set_items repository_set_items_repository_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_set_items
    ADD CONSTRAINT repository_set_items_repository_id_fkey FOREIGN KEY (repository_id) REFERENCES public.repositories(id) ON DELETE CASCADE;


--
-- Name: repository_set_items repository_set_items_repository_set_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_set_items
    ADD CONSTRAINT repository_set_items_repository_set_id_fkey FOREIGN KEY (repository_set_id) REFERENCES public.repository_sets(id) ON DELETE CASCADE;


--
-- Name: repository_sets repository_sets_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.repository_sets
    ADD CONSTRAINT repository_sets_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: sentry_issue_watch_tasks sentry_issue_watch_tasks_issue_watch_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_issue_watch_tasks
    ADD CONSTRAINT sentry_issue_watch_tasks_issue_watch_id_fkey FOREIGN KEY (issue_watch_id) REFERENCES public.sentry_issue_watches(id) ON DELETE CASCADE;


--
-- Name: sentry_issue_watches sentry_issue_watches_sentry_instance_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sentry_issue_watches
    ADD CONSTRAINT sentry_issue_watches_sentry_instance_id_fkey FOREIGN KEY (sentry_instance_id) REFERENCES public.sentry_configs(id) ON DELETE RESTRICT;


--
-- Name: session_continuation_snapshots session_continuation_snapshots_attempt_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_continuation_snapshots
    ADD CONSTRAINT session_continuation_snapshots_attempt_id_fkey FOREIGN KEY (attempt_id) REFERENCES public.session_restore_attempts(id) ON DELETE CASCADE;


--
-- Name: session_continuation_snapshots session_continuation_snapshots_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_continuation_snapshots
    ADD CONSTRAINT session_continuation_snapshots_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: session_file_reviews session_file_reviews_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_file_reviews
    ADD CONSTRAINT session_file_reviews_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: session_recovery_blocks session_recovery_blocks_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_recovery_blocks
    ADD CONSTRAINT session_recovery_blocks_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: session_restore_attempts session_restore_attempts_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_restore_attempts
    ADD CONSTRAINT session_restore_attempts_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: session_step_history session_step_history_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.session_step_history
    ADD CONSTRAINT session_step_history_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_builtin_mcp_preferences task_builtin_mcp_preferences_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_builtin_mcp_preferences
    ADD CONSTRAINT task_builtin_mcp_preferences_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_completion_criteria task_completion_criteria_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_criteria
    ADD CONSTRAINT task_completion_criteria_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.task_completion_sets(task_id) ON DELETE CASCADE;


--
-- Name: task_completion_gate_history task_completion_gate_history_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_gate_history
    ADD CONSTRAINT task_completion_gate_history_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_completion_sets task_completion_sets_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_completion_sets
    ADD CONSTRAINT task_completion_sets_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_creation_attachments task_creation_attachments_attachment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_creation_attachments
    ADD CONSTRAINT task_creation_attachments_attachment_id_fkey FOREIGN KEY (attachment_id) REFERENCES public.task_message_attachments(id);


--
-- Name: task_creation_attachments task_creation_attachments_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_creation_attachments
    ADD CONSTRAINT task_creation_attachments_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_detached_worktrees task_detached_worktrees_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_detached_worktrees
    ADD CONSTRAINT task_detached_worktrees_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_document_revisions task_document_revisions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_document_revisions
    ADD CONSTRAINT task_document_revisions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_documents task_documents_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_documents
    ADD CONSTRAINT task_documents_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_environment_checkout_adoptions task_environment_checkout_adoptions_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_checkout_adoptions
    ADD CONSTRAINT task_environment_checkout_adoptions_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_environment_recovery_artifacts task_environment_recovery_artifacts_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_artifacts
    ADD CONSTRAINT task_environment_recovery_artifacts_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_environment_recovery_claims task_environment_recovery_claims_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_claims
    ADD CONSTRAINT task_environment_recovery_claims_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_environment_recovery_operations task_environment_recovery_operations_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_recovery_operations
    ADD CONSTRAINT task_environment_recovery_operations_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_environment_repos task_environment_repos_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environment_repos
    ADD CONSTRAINT task_environment_repos_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_environments task_environments_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_environments
    ADD CONSTRAINT task_environments_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_management_claim_history task_management_claim_history_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_management_claim_history
    ADD CONSTRAINT task_management_claim_history_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_management_claims task_management_claims_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_management_claims
    ADD CONSTRAINT task_management_claims_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_mcp_selections task_mcp_selections_mcp_server_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_mcp_selections
    ADD CONSTRAINT task_mcp_selections_mcp_server_id_fkey FOREIGN KEY (mcp_server_id) REFERENCES public.mcp_server_definitions(id) ON DELETE CASCADE;


--
-- Name: task_message_attachments task_message_attachments_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_attachments
    ADD CONSTRAINT task_message_attachments_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: task_message_shell_output_chunks task_message_shell_output_chunks_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_shell_output_chunks
    ADD CONSTRAINT task_message_shell_output_chunks_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.task_message_shell_output(message_id) ON DELETE CASCADE;


--
-- Name: task_message_shell_output task_message_shell_output_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_message_shell_output
    ADD CONSTRAINT task_message_shell_output_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.task_session_messages(id) ON DELETE CASCADE;


--
-- Name: task_plan_comment_admissions task_plan_comment_admissions_plan_id_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_admissions
    ADD CONSTRAINT task_plan_comment_admissions_plan_id_task_id_fkey FOREIGN KEY (plan_id, task_id) REFERENCES public.task_plans(id, task_id) ON DELETE CASCADE;


--
-- Name: task_plan_comment_admissions task_plan_comment_admissions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_admissions
    ADD CONSTRAINT task_plan_comment_admissions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_plan_comment_attachments task_plan_comment_attachments_attachment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_attachments
    ADD CONSTRAINT task_plan_comment_attachments_attachment_id_fkey FOREIGN KEY (attachment_id) REFERENCES public.task_message_attachments(id) ON DELETE CASCADE;


--
-- Name: task_plan_comment_attachments task_plan_comment_attachments_comment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comment_attachments
    ADD CONSTRAINT task_plan_comment_attachments_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.task_plan_comments(id) ON DELETE CASCADE;


--
-- Name: task_plan_comments task_plan_comments_plan_id_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comments
    ADD CONSTRAINT task_plan_comments_plan_id_task_id_fkey FOREIGN KEY (plan_id, task_id) REFERENCES public.task_plans(id, task_id) ON DELETE CASCADE;


--
-- Name: task_plan_comments task_plan_comments_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_comments
    ADD CONSTRAINT task_plan_comments_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_plan_revisions task_plan_revisions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plan_revisions
    ADD CONSTRAINT task_plan_revisions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_plans task_plans_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_plans
    ADD CONSTRAINT task_plans_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_preview_feedback_admissions task_preview_feedback_admissions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback_admissions
    ADD CONSTRAINT task_preview_feedback_admissions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_preview_feedback_collections task_preview_feedback_collections_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback_collections
    ADD CONSTRAINT task_preview_feedback_collections_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_preview_feedback task_preview_feedback_screenshot_attachment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback
    ADD CONSTRAINT task_preview_feedback_screenshot_attachment_id_fkey FOREIGN KEY (screenshot_attachment_id) REFERENCES public.task_message_attachments(id);


--
-- Name: task_preview_feedback task_preview_feedback_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_preview_feedback
    ADD CONSTRAINT task_preview_feedback_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_repositories task_repositories_repository_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_repositories
    ADD CONSTRAINT task_repositories_repository_id_fkey FOREIGN KEY (repository_id) REFERENCES public.repositories(id) ON DELETE CASCADE;


--
-- Name: task_repositories task_repositories_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_repositories
    ADD CONSTRAINT task_repositories_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_review_findings task_review_findings_run_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_review_findings
    ADD CONSTRAINT task_review_findings_run_id_fkey FOREIGN KEY (run_id) REFERENCES public.task_review_runs(id) ON DELETE CASCADE;


--
-- Name: task_review_findings task_review_findings_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_review_findings
    ADD CONSTRAINT task_review_findings_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_review_runs task_review_runs_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_review_runs
    ADD CONSTRAINT task_review_runs_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_session_background_action_receipts task_session_background_action_receipts_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_action_receipts
    ADD CONSTRAINT task_session_background_action_receipts_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_background_runs task_session_background_runs_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_runs
    ADD CONSTRAINT task_session_background_runs_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_background_work task_session_background_work_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_background_work
    ADD CONSTRAINT task_session_background_work_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_commits task_session_commits_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_commits
    ADD CONSTRAINT task_session_commits_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_compactions task_session_compactions_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_compactions
    ADD CONSTRAINT task_session_compactions_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_git_snapshots task_session_git_snapshots_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_git_snapshots
    ADD CONSTRAINT task_session_git_snapshots_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE SET NULL;


--
-- Name: task_session_git_snapshots task_session_git_snapshots_task_environment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_git_snapshots
    ADD CONSTRAINT task_session_git_snapshots_task_environment_id_fkey FOREIGN KEY (task_environment_id) REFERENCES public.task_environments(id) ON DELETE CASCADE;


--
-- Name: task_session_mcp_exclusions task_session_mcp_exclusions_mcp_server_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_mcp_exclusions
    ADD CONSTRAINT task_session_mcp_exclusions_mcp_server_id_fkey FOREIGN KEY (mcp_server_id) REFERENCES public.mcp_server_definitions(id) ON DELETE CASCADE;


--
-- Name: task_session_mcp_selections task_session_mcp_selections_mcp_server_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_mcp_selections
    ADD CONSTRAINT task_session_mcp_selections_mcp_server_id_fkey FOREIGN KEY (mcp_server_id) REFERENCES public.mcp_server_definitions(id) ON DELETE CASCADE;


--
-- Name: task_session_messages task_session_messages_task_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_messages
    ADD CONSTRAINT task_session_messages_task_session_id_fkey FOREIGN KEY (task_session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_messages task_session_messages_turn_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_messages
    ADD CONSTRAINT task_session_messages_turn_id_fkey FOREIGN KEY (turn_id) REFERENCES public.task_session_turns(id) ON DELETE CASCADE;


--
-- Name: task_session_notices task_session_notices_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_notices
    ADD CONSTRAINT task_session_notices_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_subagents task_session_subagents_task_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_subagents
    ADD CONSTRAINT task_session_subagents_task_session_id_fkey FOREIGN KEY (task_session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_session_turns task_session_turns_task_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_session_turns
    ADD CONSTRAINT task_session_turns_task_session_id_fkey FOREIGN KEY (task_session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: task_sessions task_sessions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_sessions
    ADD CONSTRAINT task_sessions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_status_summaries task_status_summaries_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_status_summaries
    ADD CONSTRAINT task_status_summaries_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_step_transitions task_step_transitions_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_step_transitions
    ADD CONSTRAINT task_step_transitions_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE SET NULL;


--
-- Name: task_step_transitions task_step_transitions_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_step_transitions
    ADD CONSTRAINT task_step_transitions_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_usage_events task_usage_events_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_usage_events
    ADD CONSTRAINT task_usage_events_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE SET NULL;


--
-- Name: task_usage_events task_usage_events_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_usage_events
    ADD CONSTRAINT task_usage_events_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_walkthroughs task_walkthroughs_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_walkthroughs
    ADD CONSTRAINT task_walkthroughs_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_workflow_session_bindings task_workflow_session_bindings_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workflow_session_bindings
    ADD CONSTRAINT task_workflow_session_bindings_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE SET NULL;


--
-- Name: task_workflow_session_bindings task_workflow_session_bindings_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workflow_session_bindings
    ADD CONSTRAINT task_workflow_session_bindings_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_workspace_folders task_workspace_folders_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_folders
    ADD CONSTRAINT task_workspace_folders_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: task_workspace_group_members task_workspace_group_members_workspace_group_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.task_workspace_group_members
    ADD CONSTRAINT task_workspace_group_members_workspace_group_id_fkey FOREIGN KEY (workspace_group_id) REFERENCES public.task_workspace_groups(id) ON DELETE CASCADE;


--
-- Name: turn_change_content_leases turn_change_content_leases_change_set_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_content_leases
    ADD CONSTRAINT turn_change_content_leases_change_set_id_fkey FOREIGN KEY (change_set_id) REFERENCES public.turn_change_sets(id) ON DELETE CASCADE;


--
-- Name: turn_change_content_links turn_change_content_links_content_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_content_links
    ADD CONSTRAINT turn_change_content_links_content_id_fkey FOREIGN KEY (content_id) REFERENCES public.turn_change_contents(id) ON DELETE RESTRICT;


--
-- Name: turn_change_content_links turn_change_content_links_file_change_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_content_links
    ADD CONSTRAINT turn_change_content_links_file_change_id_fkey FOREIGN KEY (file_change_id) REFERENCES public.turn_file_changes(id) ON DELETE CASCADE;


--
-- Name: turn_change_sets turn_change_sets_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_sets
    ADD CONSTRAINT turn_change_sets_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.task_sessions(id) ON DELETE CASCADE;


--
-- Name: turn_change_sets turn_change_sets_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_sets
    ADD CONSTRAINT turn_change_sets_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: turn_change_sets turn_change_sets_turn_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_change_sets
    ADD CONSTRAINT turn_change_sets_turn_id_fkey FOREIGN KEY (turn_id) REFERENCES public.task_session_turns(id) ON DELETE CASCADE;


--
-- Name: turn_file_changes turn_file_changes_repository_change_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_file_changes
    ADD CONSTRAINT turn_file_changes_repository_change_id_fkey FOREIGN KEY (repository_change_id) REFERENCES public.turn_repository_changes(id) ON DELETE CASCADE;


--
-- Name: turn_repository_changes turn_repository_changes_change_set_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.turn_repository_changes
    ADD CONSTRAINT turn_repository_changes_change_set_id_fkey FOREIGN KEY (change_set_id) REFERENCES public.turn_change_sets(id) ON DELETE CASCADE;


--
-- Name: user_agent_profile_recent_use user_agent_profile_recent_use_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_agent_profile_recent_use
    ADD CONSTRAINT user_agent_profile_recent_use_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: utility_agent_calls utility_agent_calls_utility_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.utility_agent_calls
    ADD CONSTRAINT utility_agent_calls_utility_id_fkey FOREIGN KEY (utility_id) REFERENCES public.utility_agents(id) ON DELETE CASCADE;


--
-- Name: workflow_step_entries workflow_step_entries_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entries
    ADD CONSTRAINT workflow_step_entries_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: workflow_step_entry_markers workflow_step_entry_markers_entry_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workflow_step_entry_markers
    ADD CONSTRAINT workflow_step_entry_markers_entry_id_fkey FOREIGN KEY (entry_id) REFERENCES public.workflow_step_entries(id) ON DELETE CASCADE;


--
-- Name: workspace_agent_profile_mcp_selections workspace_agent_profile_mcp_selections_mcp_server_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_agent_profile_mcp_selections
    ADD CONSTRAINT workspace_agent_profile_mcp_selections_mcp_server_id_fkey FOREIGN KEY (mcp_server_id) REFERENCES public.mcp_server_definitions(id) ON DELETE CASCADE;


--
-- Name: workspace_agent_profile_mcp_selections workspace_agent_profile_mcp_selections_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_agent_profile_mcp_selections
    ADD CONSTRAINT workspace_agent_profile_mcp_selections_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.agent_profiles(id) ON DELETE CASCADE;


--
-- Name: workspace_collaboration_grants workspace_collaboration_grants_caller_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_collaboration_grants
    ADD CONSTRAINT workspace_collaboration_grants_caller_task_id_fkey FOREIGN KEY (caller_task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: workspace_collaboration_grants workspace_collaboration_grants_source_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_collaboration_grants
    ADD CONSTRAINT workspace_collaboration_grants_source_workspace_id_fkey FOREIGN KEY (source_workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: workspace_collaboration_grants workspace_collaboration_grants_target_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_collaboration_grants
    ADD CONSTRAINT workspace_collaboration_grants_target_workspace_id_fkey FOREIGN KEY (target_workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: workspace_inventory_recovery_receipts workspace_inventory_recovery_receipts_task_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_inventory_recovery_receipts
    ADD CONSTRAINT workspace_inventory_recovery_receipts_task_id_fkey FOREIGN KEY (task_id) REFERENCES public.tasks(id) ON DELETE CASCADE;


--
-- Name: workspace_members workspace_members_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_members
    ADD CONSTRAINT workspace_members_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- Name: workspace_profile_secret_bindings workspace_profile_secret_bindings_workspace_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.workspace_profile_secret_bindings
    ADD CONSTRAINT workspace_profile_secret_bindings_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES public.workspaces(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict N4VVYWxmlO7gfTBbf1o3ullPOaVVID7y2UUe1o9Jbr9TAf5808Xre4UB3IhG444
