import type { ModelCatalog } from "@kandev/types/model-catalog";
import type {
  BuiltinMCPPackage,
  BuiltinMCPManifest,
  BuiltinMCPAcceptedBinding,
} from "@/lib/types/builtin-mcp";

export type AuthMethodInfoPayload = {
  id: string;
  name: string;
  description?: string;
  terminal_auth?: {
    command: string;
    args?: string[];
    label?: string;
  };
  meta?: Record<string, unknown>;
};

export type AgentCapabilitiesPayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  supports_image: boolean;
  supports_audio: boolean;
  supports_embedded_context: boolean;
  /**
   * Effective session enablement: the provider supports native next-prompt
   * suggestions and this launch or resume asked for them. Only such sessions
   * show suggestions.
   */
  supports_prompt_suggestions?: boolean;
  /**
   * Provider support only, independent of the user preference. Absent when an
   * older producer or another transport did not report it. Never use this to
   * decide whether suggestions are enabled.
   */
  native_prompt_suggestions_supported?: boolean;
  auth_methods: AuthMethodInfoPayload[];
  timestamp: string;
};

export type SessionModelInfoPayload = {
  model_id: string;
  name: string;
  description?: string;
  usage_multiplier?: string;
  meta?: Record<string, unknown>;
};

export type ConfigOptionPayload = {
  type: string;
  id: string;
  name: string;
  description?: string;
  current_value: string;
  category?: string;
  options?: { value: string; name: string; description?: string }[];
  catalog?: ModelCatalog;
};

export type SessionModelsPayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  current_model_id: string;
  models: SessionModelInfoPayload[];
  config_options: ConfigOptionPayload[];
  config_options_settled?: boolean;
  config_options_source?: string;
  agent_execution_id?: string;
  config_baseline?: Record<string, string>;
  session_settings_policy?: "strict" | "provider_restored";
  timestamp: string;
};

export type SessionModelSelectionWarningPayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  warning: {
    kind: string;
    decision_id: string;
    reason: string;
    requested_model?: string;
    effective_model?: string;
    fallback_model?: string;
    agent_id: string;
    executor_type: string;
    executor_profile_id: string;
  };
  timestamp: string;
};

export type MCPAttachmentServerPayload = {
  builtin_package?: BuiltinMCPPackage;
  accepted_at?: string;
  name: string;
  source?: "kandev" | "profile";
  transport?: string;
  target?: string;
  status: "unknown" | "delivered" | "connected" | "active" | "failed" | "filtered" | "unavailable";
  reason_code?: string;
  summary?: string;
  connection_id?: string;
  tool_count?: number;
  tools_listed_at?: string;
  tools?: Array<{
    name: string;
    description?: string;
    input_schema?: unknown;
    input_schema_truncated?: boolean;
    estimated_tokens?: number;
  }>;
  tool_catalog_truncated?: boolean;
  tool_token_estimator?: string;
};

export type MCPAttachmentAttemptPayload = {
  task_id?: string;
  session_id?: string;
  execution_id?: string;
  builtin_packages?: BuiltinMCPManifest;
  attachment_attempt_id: string;
  started_at: string;
  updated_at?: string;
  servers?: MCPAttachmentServerPayload[];
};

export type MCPAttachmentHistoryPayload = {
  builtin_binding?: BuiltinMCPAcceptedBinding;
  version: number;
  current: MCPAttachmentAttemptPayload;
  previous?: MCPAttachmentAttemptPayload[];
};

export type SessionMCPStatusPayload = {
  task_id: string;
  session_id: string;
  history: MCPAttachmentHistoryPayload;
  timestamp: string;
};

/** Native next-prompt suggestion bound to the session turn that produced it. */
export type SessionPromptSuggestionPayload = {
  task_id: string;
  session_id: string;
  turn_id: string;
  text: string;
};

export type SessionInfoPayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  acp_session_id?: string;
  session_title?: string;
  session_updated_at?: string;
  session_meta?: Record<string, unknown>;
  timestamp: string;
};

export type SessionPromptUsagePayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  usage: {
    input_tokens: number;
    output_tokens: number;
    cached_read_tokens?: number;
    cached_write_tokens?: number;
    total_tokens: number;
  };
  timestamp: string;
};

export type SessionUsageUpdatedPayload = {
  task_id: string;
  session_id: string;
  turn_id?: string;
  usage_event_id: string;
};

export type SessionTodosPayload = {
  task_id: string;
  session_id: string;
  agent_id: string;
  entries: Array<{
    description: string;
    status: string;
    priority: string;
  }>;
  timestamp: string;
};

export type SessionRouteEventRow = {
  id: string;
  execution_profile_id: string;
  prior_execution_profile_id?: string;
  route_generation: number;
  reason: string;
  created_at: string;
};

export type SessionRouteCapabilitiesPayload = {
  models?: Array<{
    model_id?: string;
    modelId?: string;
    name?: string;
    description?: string;
  }>;
  current_model?: string;
  current_model_id?: string;
  modes?: Array<{ id: string; name: string; description?: string }>;
  current_mode_id?: string;
  config_options?: Array<{
    type?: string;
    id: string;
    name?: string;
    description?: string;
    current_value?: string;
    category?: string;
    options?: Array<{ value: string; name: string; description?: string }>;
  }>;
  custom_commands?: Array<{
    name: string;
    description?: string;
    input_hint?: string;
    kind?: string;
    action?: {
      kind: string;
      config_id: string;
      value: string;
      reset_value: string;
    };
  }>;
};

export type SessionRouteEventPayload = {
  session_id: string;
  task_id?: string;
  route_generation: number;
  route_state?: string;
  execution_profile_id?: string;
  prior_execution_profile_id?: string;
  provider?: string;
  model?: string;
  reason?: string;
  error_code?: string;
  error_class?: string;
  deadline?: string;
  pending_outcome?: string;
  downstream_action?: "created" | "resumed" | string;
  available_actions?: string[];
  capabilities?: SessionRouteCapabilitiesPayload;
  timestamp?: string;
};
