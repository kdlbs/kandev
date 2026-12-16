import type {
  ExternalAgentAccess,
  ExternalAgentManagementGrant,
  ExternalAgentWorkspaceScope,
  MintExternalAgentTokenRequest,
  NonEmptyExternalAgentManagementGrants,
} from "@/lib/api/domains/auth-api";

export function buildExternalAgentRequest(
  name: string,
  workspaceScope: ExternalAgentWorkspaceScope,
  access: ExternalAgentAccess,
  managementGrants: ExternalAgentManagementGrant[],
  ttlHours: number | null,
): MintExternalAgentTokenRequest {
  const ttl_hours = ttlHours ?? 0;
  if (
    access !== "manage" &&
    workspaceScope.mode === "selected" &&
    workspaceScope.workspace_ids.length === 1
  ) {
    return { name, workspace_id: workspaceScope.workspace_ids[0], access, ttl_hours };
  }
  if (access === "manage") {
    return {
      name,
      workspace_scope: workspaceScope,
      access,
      management_grants: managementGrants as NonEmptyExternalAgentManagementGrants,
      ttl_hours,
    };
  }
  return { name, workspace_scope: workspaceScope, access, ttl_hours };
}
