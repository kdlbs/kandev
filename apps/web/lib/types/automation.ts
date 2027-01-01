import type { BuiltinMCPPackage, BuiltinMCPDescriptor } from "./builtin-mcp";
import type { BackendMessage } from "./backend-message";

/** Workspace-scoped notice that a run row was recorded. Identifiers only. */
export type AutomationRunCreatedPayload = {
  workspace_id: string;
  automation_id: string;
  run_id: string;
  status: string;
};

/** Workspace-scoped notice that an automation definition or its runs changed. */
export type AutomationChangedPayload = {
  workspace_id: string;
  automation_id: string;
};

export type AutomationBackendMessageMap = {
  "automation.run.created": BackendMessage<"automation.run.created", AutomationRunCreatedPayload>;
  "automation.changed": BackendMessage<"automation.changed", AutomationChangedPayload>;
};

export type AutomationMCPSelection = {
  builtin_packages: BuiltinMCPPackage[];
  definition_ids: string[];
};
export type AutomationMCPOptions = {
  packages: BuiltinMCPDescriptor[];
  definitions: { id: string; name: string; enabled: boolean }[];
  inherited: { id: string; name: string; origins: string[] }[];
  task_defaults: BuiltinMCPPackage[];
  task_blocked: BuiltinMCPPackage[];
};
// Automation types matching backend models in internal/automation/models.go

export type TriggerType =
  | "scheduled"
  | "github_pr"
  | "github_pr_merged"
  | "github_push"
  | "github_ci"
  | "webhook"
  | "plugin_event"
  | "manual";

export type RetryMode = "disabled" | "finite" | "infinite";
export type RetryBackoff = "fixed" | "exponential";
export type RetryHistoryMode = "attempts" | "timeline";

export type RetryPolicy = {
  mode: RetryMode;
  max_retries: string;
  delay_seconds: string;
  backoff: RetryBackoff;
  history_mode: RetryHistoryMode;
};

export type RunStatus =
  | "triggered"
  | "task_created"
  | "scheduled_retry"
  | "retry_scheduling_failed"
  | "succeeded"
  | "failed"
  | "skipped"
  | "archived"
  | "cancelled";
export type ManagedDeliveryStatus =
  | "pending_delivery"
  | "accepted"
  | "running"
  | "completed"
  | "failed"
  | "paused"
  | "uncertain"
  | "unavailable";

export type ContinuationPolicy = "new_task" | "reuse_thread" | "reuse_per_pr";

/** What happens to a per-PR task when its pull request ends. */
export type PREndAction = "keep" | "archive" | "delete";

/** reuse_per_pr options; empty or keep for every other policy. */
export type PRContinuationSettings = {
  follow_up_prompt?: string;
  pr_continuation_step_id?: string;
  pr_merged_action?: PREndAction;
  pr_closed_action?: PREndAction;
};
export type TaskMode = "automation_run" | "normal_task" | "managed_conversation";
export type RepositoryMode = "workspace_default" | "selected" | "none";

export type ManagedConversationDestination = {
  plugin_id: string;
  instance_key: string;
  revision: number;
};

export type ManagedConversationDestinationOption = ManagedConversationDestination & {
  plugin_name: string;
  paused: boolean;
  unavailable_reason?: string;
};

export type AutomationRepository = {
  repository_id: string;
  base_branch: string;
};

export type AutomationCredentialChoice = {
  kind: "personal" | "workspace";
  profile_id?: string;
  repository_id?: string;
  key: string;
  state: "selected" | "approval_needed" | "granted" | "revoked" | "stale" | "shared_available";
  secret_id?: string;
  secret_name?: string;
  revision?: number;
  can_grant?: boolean;
  can_revoke?: boolean;
  creator_name?: string;
  binding_updated_at?: string;
  workspace_owner_revision?: number;
};

export type PersonalCredentialBindingInput = {
  profile_id: string;
  key: string;
  secret_id: string;
};

/**
 * Exact plugin tool approval saved for one private automation. The policy
 * version binds it to the installed plugin configuration displayed at save
 * time; a plugin update or configuration change requires review.
 */
export type AutomationPluginToolSelection = {
  plugin_id: string;
  installation_id: string;
  policy_version: string;
  tool_names: string[];
};

export type AutomationPluginToolOption = {
  local_name: string;
  description: string;
  input_schema: Record<string, unknown>;
  output_schema?: Record<string, unknown>;
  read_only_hint: boolean;
  destructive_hint: boolean;
  idempotent_hint: boolean;
  open_world_hint: boolean;
};

export type AutomationPluginToolGroup = {
  plugin_id: string;
  display_name: string;
  version: string;
  installation_id: string;
  policy_version: string;
  tools: AutomationPluginToolOption[];
};

export type AutomationPluginToolOptionsResponse = {
  groups: AutomationPluginToolGroup[];
};

export type Automation = PRContinuationSettings & {
  mcp_selection?: AutomationMCPSelection | null;
  mcp_selection_revision?: number;
  id: string;
  resource_revision?: number;
  workspace_id: string;
  name: string;
  description: string;
  workflow_id: string;
  workflow_step_id: string;
  agent_profile_id: string;
  executor_profile_id: string;
  task_mode?: TaskMode;
  repository_mode?: RepositoryMode;
  repository_ids: string[];
  repositories?: AutomationRepository[];
  prompt: string;
  task_title_template: string;
  enabled: boolean;
  max_concurrent_runs: number;
  /** How later firings get their task and conversation context. */
  continuation_policy?: ContinuationPolicy;
  managed_destination?: ManagedConversationDestination;
  retry_policy?: RetryPolicy;
  /** Exact plugin tools approved by the last native editor save. */
  plugin_tools?: AutomationPluginToolSelection[];
  last_triggered_at: string | null;
  created_at: string;
  updated_at: string;
  triggers: AutomationTrigger[];
  credential_choices?: AutomationCredentialChoice[];
  can_manage_credential_choices?: boolean;
  can_trigger_now?: boolean;
  /**
   * This automation predates the withdrawal of execution modes and was stored
   * in the `task` mode — the default — so its firings used to put a card on
   * the kanban and no longer do. The server derives it from a column nothing
   * else reads; it exists to explain the change once, not to describe how the
   * automation runs now, which is the same for every automation.
   *
   * Optional because a backend older than the migration doesn't send it, and
   * because it stops being interesting the moment the notice is dismissed —
   * absent means "nothing changed for this automation".
   */
  legacy_board_card?: boolean;
};

export type AutomationTrigger = {
  id: string;
  automation_id: string;
  type: TriggerType;
  config: Record<string, unknown>;
  enabled: boolean;
  last_evaluated_at: string | null;
  created_at: string;
  updated_at: string;
};

export type AutomationRun = {
  id: string;
  automation_id: string;
  trigger_id: string;
  trigger_type: TriggerType;
  task_id: string;
  status: RunStatus;
  dedup_key: string;
  trigger_data: Record<string, unknown>;
  error_message: string;
  created_at: string;
  retry_group_id?: string;
  retry_parent_run_id?: string;
  attempt_number?: number;
  retry_state?:
    | "none"
    | "scheduled"
    | "claimed"
    | "triggered"
    | "superseded"
    | "exhausted"
    | "completed"
    | "cancelled"
    | "scheduling_failed";
  retry_scheduled_at?: string | null;
  retry_failure_phase?: string;
  retry_failure_class?: string;
  /** Tail of the agent's last message on the generated task, truncated server-side. */
  summary?: string;
  session_id?: string;
  turn_id?: string;
  delivery_status?: ManagedDeliveryStatus;
  thread_action?: "created" | "resumed" | "replaced";
  thread_reason?: string;
  display_title?: string;
  /** Why the webhook dedup key ended up empty (unresolved/not configured). Empty when a key was resolved. */
  dedup_reason?: string;
  /** Why the webhook repository selector produced no binding. Empty when a repository was bound. */
  repository_reason?: string;
  can_stop?: boolean;
};

export type AutomationRunsPage = {
  items: AutomationRun[];
  next_cursor?: string;
};

/**
 * A run as it appears in the workspace-wide feed. A per-automation run log can
 * take the automation for granted; a mixed feed cannot, so the server
 * denormalises the name and execution mode onto every row rather than making
 * the client join against the automation list.
 */
export type WorkspaceAutomationRun = AutomationRun & {
  automation_name: string;
};

/**
 * One automation's health, answered per automation.
 *
 * The runs list used to derive this from the workspace feed, which is capped —
 * past the cap a quiet automation's last run falls out of the window and its
 * row claims it has never run. The server answers per automation instead, so a
 * row's two claims do not depend on how noisy its neighbours are.
 */
export type PendingRetrySummary = {
  count: number;
  items: AutomationRun[];
  limit: number;
};

export type RetryHistoryAttempt = {
  retry_group_id: string;
  trigger_ids: string[];
  attempts: AutomationRun[];
  completed: boolean;
};

export type RetryHistoryPage = {
  scope: string;
  items: RetryHistoryAttempt[];
  next_cursor?: string;
  high_water_mark: string;
};

export type AutomationSummary = {
  automation_id: string;
  open_runs: number;
  pending_retries?: PendingRetrySummary;
  last_run?: AutomationRun;
};

// --- Trigger config types ---

export type ScheduledTriggerConfig = {
  cron_expression: string;
  timezone?: string;
};

export type GitHubPRTriggerConfig = {
  events: string[];
  repos: Array<{ owner: string; name: string }>;
  branches?: string[];
  authors?: string[];
  labels?: string[];
  exclude_draft?: boolean;
  quiet_period_minutes?: number;
  reviewers?: string[];
  include_existing_prs?: boolean;
};

export type GitHubPushTriggerConfig = {
  repos: Array<{ owner: string; name: string }>;
  branches: string[];
};

export type GitHubCITriggerConfig = {
  repos: Array<{ owner: string; name: string }>;
  conclusions: string[];
  check_names?: string[];
};

export type WebhookFilterOp = "eq" | "ne" | "in" | "not_in" | "exists" | "not_exists" | "contains";

export type WebhookFilter = {
  path: string;
  op: WebhookFilterOp;
  values?: string[];
};

export type WebhookRepositorySelector = {
  selector_path: string;
};

export type WebhookTriggerConfig = {
  /** Inert on the backend; kept only for wire compatibility with older clients. */
  filter_expression?: string;
  /** Dot path into the payload whose resolved, trimmed, non-empty value dedups firings. */
  dedup_key?: string;
  /** Predicates evaluated in order before dedup; every one must pass to fire. */
  filters?: WebhookFilter[];
  /** Selects which already-configured repository a firing binds to. */
  repository?: WebhookRepositorySelector;
};

// --- Trigger type metadata (from backend registry) ---

export type PlaceholderInfo = {
  key: string;
  description: string;
  example: string;
};

export type PluginConditionInfo = {
  config_options?: Record<string, string[]>;
  plugin_id: string;
  provider_label: string;
  available: boolean;
  reason?: string;
  condition: {
    key: string;
    label: string;
    label_key?: string;
    description: string;
    description_key?: string;
    config_version: number;
    config_schema: Record<string, unknown>;
  };
};

export type TriggerTypeInfo = {
  plugin?: PluginConditionInfo;
  type: TriggerType;
  label: string;
  description: string;
  category: string;
  enabled: boolean;
  placeholders: PlaceholderInfo[];
  default_prompt: string;
  default_task_title: string;
  default_config: Record<string, unknown>;
};

// --- Request/response DTOs ---

export type CreateAutomationRequest = PRContinuationSettings & {
  mcp_selection?: AutomationMCPSelection;
  workspace_id: string;
  name: string;
  description?: string;
  enabled?: boolean;
  workflow_id: string;
  workflow_step_id: string;
  agent_profile_id: string;
  executor_profile_id: string;
  repository_ids?: string[];
  repositories?: AutomationRepository[];
  prompt?: string;
  task_title_template?: string;
  max_concurrent_runs?: number;
  continuation_policy?: ContinuationPolicy;
  managed_destination?: ManagedConversationDestination;
  task_mode?: TaskMode;
  repository_mode?: RepositoryMode;
  retry_policy?: RetryPolicy;
  plugin_tools?: AutomationPluginToolSelection[];
  personal_credential_bindings?: PersonalCredentialBindingInput[];
  triggers?: Array<{
    type: TriggerType;
    config: Record<string, unknown>;
    enabled: boolean;
  }>;
};

export type UpdateAutomationRequest = PRContinuationSettings & {
  mcp_selection?: AutomationMCPSelection;
  expected_mcp_selection_revision?: number;
  name?: string;
  description?: string;
  workflow_id?: string;
  workflow_step_id?: string;
  agent_profile_id?: string;
  executor_profile_id?: string;
  repository_ids?: string[];
  repositories?: AutomationRepository[];
  prompt?: string;
  task_title_template?: string;
  enabled?: boolean;
  max_concurrent_runs?: number;
  continuation_policy?: ContinuationPolicy;
  managed_destination?: ManagedConversationDestination;
  task_mode?: TaskMode;
  repository_mode?: RepositoryMode;
  retry_policy?: RetryPolicy;
  plugin_tools?: AutomationPluginToolSelection[];
  personal_credential_bindings?: PersonalCredentialBindingInput[];
};

// CreateAutomationResponse mirrors the backend's one-time webhook secret
// payload — the server returns the plaintext secret in the create response
// only, never in list/get. The reveal endpoint is the way back to it.
export type CreateAutomationResponse = Automation & {
  webhook_secret: string;
};

export type RevealWebhookSecretResponse = {
  webhook_secret: string;
};

export type AddTriggerRequest = {
  automation_id: string;
  type: TriggerType;
  config: Record<string, unknown>;
  enabled: boolean;
};

export type UpdateTriggerRequest = {
  config?: Record<string, unknown>;
  enabled?: boolean;
};
