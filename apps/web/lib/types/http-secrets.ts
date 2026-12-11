import type { WorkspaceResourceAuthority } from "./workspace-resource-authority";

/** Scope of a secret: either global or bound to a workspace. */
export type SecretScope = "global" | "workspace";

/** Whether a secret belongs to an account, workspace, or organization. */
export type SecretOwnerKind = "user" | "workspace" | "org";

export type OrgSecretAccessPolicy = "admins_only" | "org" | "selected_workspaces";

/** Runtime use policy for a workspace-owned Shared secret. */
export type SharedSecretUsePolicy = "owner" | "collaborators";

/** A secret as returned by the secrets API. */
export interface SecretListItem extends WorkspaceResourceAuthority {
  id: string;
  name: string;
  has_value: boolean;
  scope?: SecretScope;
  owner_kind?: SecretOwnerKind;
  use_policy?: SharedSecretUsePolicy;
  access_policy?: OrgSecretAccessPolicy;
  allowed_workspace_ids?: string[];
  workspace_id?: string;
  created_at: string;
  updated_at: string;
}

/** One release of a Shared or Org secret value into a task environment. */
export interface SecretUsage {
  id: string;
  secret_id: string;
  workspace_id: string;
  task_id?: string;
  task_title?: string;
  session_id?: string;
  automation_run_id?: string;
  actor_user_id?: string;
  actor_name?: string;
  env_key: string;
  used_at: string;
}

/** A configuration resource that binds an environment key to a secret. */
export interface SecretReference {
  kind: "agent_profile" | "executor_profile" | "repository" | "mcp_server_definition";
  id?: string;
  name?: string;
  key?: string;
}

/** Response from the read-only secret-reference preflight endpoint. */
export interface SecretReferencesResponse {
  references: SecretReference[] | null;
}

/** Request payload for creating a secret. */
export interface CreateSecretRequest {
  team_managed?: boolean;
  name: string;
  value: string;
  scope?: SecretScope;
  owner_kind?: SecretOwnerKind;
  use_policy?: SharedSecretUsePolicy;
  access_policy?: OrgSecretAccessPolicy;
  allowed_workspace_ids?: string[];
  workspace_id?: string;
}

/** Request payload for updating a secret. */
export interface UpdateSecretRequest {
  name?: string;
  value?: string;
  use_policy?: SharedSecretUsePolicy;
  access_policy?: OrgSecretAccessPolicy;
  allowed_workspace_ids?: string[];
}

/**
 * Request body for copy/move operations. `name` is optional with presence
 * semantics matching the backend: omitted means "use the source secret's
 * name". It must never be emitted as `null` (the backend rejects it).
 */
export interface CopyMoveSecretRequest {
  target_scope: SecretScope;
  target_workspace_id?: string;
  name?: string;
}

/** Response payload for revealing a secret's value. */
export interface RevealSecretResponse {
  value: string;
}
