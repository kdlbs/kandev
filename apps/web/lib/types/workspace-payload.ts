import type { WorkspaceAppPreferences } from "./http";

export type WorkspacePayload = {
  app_preferences?: WorkspaceAppPreferences | null;
  id: string;
  name: string;
  description?: string;
  owner_id?: string;
  unit_id?: string;
  default_executor_id?: string | null;
  default_environment_id?: string | null;
  default_agent_profile_id?: string | null;
  default_config_agent_profile_id?: string | null;
  /**
   * Idle-suspension policy carried on workspace lifecycle events. Both keys
   * are absent from payloads sent by older backends; each consumer checks
   * key presence rather than reading the value, so it can keep its current
   * state when an older backend omits them.
   */
  acp_idle_suspension_enabled?: boolean;
  acp_idle_timeout_minutes?: number;
  created_at?: string;
  updated_at?: string;
};
