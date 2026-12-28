"use client";

import { useAppStore } from "@/components/state-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";

const ORG_CONFIG_MANAGE = "org.config.manage";

/**
 * Whether the caller holds `org.config.manage`, from an administrator account
 * or from organization authority mapped by single sign-on.
 */
export function useCanManageOrgConfig(): boolean {
  const admin = useIsAdmin();
  const scoped = useAppStore(
    (state) => state.auth.org_scopes?.includes(ORG_CONFIG_MANAGE) ?? false,
  );
  return admin || scoped;
}
