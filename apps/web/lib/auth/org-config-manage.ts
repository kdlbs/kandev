import type { AuthMode } from "@/lib/state/slices/auth/types";
import { hasScope, SCOPE } from "@/lib/types/team-access";

export type OrgConfigManageAuth = {
  mode?: AuthMode | string;
  user?: { role?: string } | null;
  orgScopes?: readonly string[];
};

/**
 * Effective org.config.manage gate for settings configuration controls.
 *
 * Disabled authentication behaves as the synthetic operator. Enabled
 * authentication follows the server-provided effective org scopes so mapped
 * org admins are included and revoked elevation is dropped immediately.
 */
export function canManageOrgConfig(auth: OrgConfigManageAuth): boolean {
  if (auth.mode === undefined || auth.mode === "disabled") return true;
  if (auth.mode !== "enabled") return false;
  if (auth.user?.role === "admin") return true;
  return hasScope(auth.orgScopes, SCOPE.orgConfigManage);
}
