"use client";
import * as api from "@/lib/api/domains/ssh-connections-api";
import type { SSHRoute } from "@/lib/types/http-ssh-connections";

/** Refresh persisted readiness and sign-in feedback even when the probe fails. */
export function useSSHAuthentication(
  perform: (operation: () => Promise<SSHRoute>, route: SSHRoute) => Promise<SSHRoute>,
  reload: () => Promise<void>,
) {
  const test = (route: SSHRoute) =>
    perform(async () => {
      try {
        return await api.testManagedSSH(route);
      } catch (error) {
        await reload().catch(() => undefined);
        throw error;
      }
    }, route);
  return { test };
}
