"use client";

import { useAppStore } from "@/components/state-provider";
import { canManageOrgConfig } from "@/lib/auth/org-config-manage";

/** Whether the current caller holds effective org.config.manage. */
export function useCanManageOrgConfig(): boolean {
  const mode = useAppStore((state) => state.auth.mode);
  const role = useAppStore((state) => state.auth.user?.role);
  const orgScopes = useAppStore((state) => state.auth.orgScopes);
  return canManageOrgConfig({ mode, user: { role }, orgScopes });
}
