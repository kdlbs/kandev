"use client";

import { useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import type { SecretListItem } from "@/lib/types/http-secrets";

export function useWorkspaceSecretOptions(workspaceId?: string) {
  const auth = useAppStore((state) => state.auth);
  const authKey = JSON.stringify(auth);
  const key = `${workspaceId}:${authKey}`;
  const [result, setResult] = useState({ key: "", items: [] as SecretListItem[], failed: false });
  useEffect(() => {
    if (!workspaceId) return;
    const controller = new AbortController();
    async function load() {
      try {
        const items = await listSecrets({
          scope: "workspace",
          workspaceId,
          includeGlobal: true,
          includeOrg: true,
          cache: "no-store",
          init: { signal: controller.signal },
        });
        if (!controller.signal.aborted) setResult({ key, items: items ?? [], failed: false });
      } catch {
        if (!controller.signal.aborted) setResult({ key, items: [], failed: true });
      }
    }
    void load();
    return () => controller.abort();
  }, [key, workspaceId]);
  const current = Boolean(workspaceId && result.key === key);
  return {
    items: current ? result.items : [],
    loaded: !workspaceId || current,
    loading: Boolean(workspaceId && !current),
    failed: current && result.failed,
  };
}
