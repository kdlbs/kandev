import { hasScope, SCOPE } from "@/lib/types/team-access";

/** Server capabilities take precedence; older payloads retain owner-only management. */
export function canManageWorkspaceResource(
  authDisabled: boolean,
  scopes: readonly string[] | undefined,
  resource?: { can_manage?: boolean } | null,
): boolean {
  if (authDisabled) return true;
  if (resource?.can_manage !== undefined) return resource.can_manage;
  return hasScope(scopes, SCOPE.secretManage);
}

export function canCreateTeamResource(
  authDisabled: boolean,
  scopes: readonly string[] | undefined,
) {
  return (
    authDisabled || hasScope(scopes, SCOPE.secretManage) || hasScope(scopes, SCOPE.teamConfigManage)
  );
}

export function canManageOrCreateResource(
  access: { canCreate: boolean; canManage: (resource: { can_manage?: boolean }) => boolean },
  resource?: { can_manage?: boolean } | null,
): boolean {
  return resource ? access.canManage(resource) : access.canCreate;
}
