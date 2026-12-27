import { hasScope, SCOPE } from "@/lib/types/team-access";

/** Owner-protected configuration requires the owner-only secret.manage scope. */
export function canManageProtectedResource(
  authDisabled: boolean,
  scopes: readonly string[] | undefined,
): boolean {
  return authDisabled || hasScope(scopes, SCOPE.secretManage);
}

/** Server capabilities take precedence; older payloads retain owner-only management. */
export function canManageWorkspaceResource(
  authDisabled: boolean,
  scopes: readonly string[] | undefined,
  resource?: { can_manage?: boolean } | null,
): boolean {
  if (authDisabled) return true;
  if (resource?.can_manage !== undefined) return resource.can_manage;
  return canManageProtectedResource(authDisabled, scopes);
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

/** Changing repository secret bindings needs both repository and secret management, as the server checks. */
export function canEditRepositorySecretBindings(
  authDisabled: boolean,
  scopes: readonly string[] | undefined,
): boolean {
  return (
    authDisabled ||
    (hasScope(scopes, SCOPE.repositoryManage) && hasScope(scopes, SCOPE.secretManage))
  );
}
