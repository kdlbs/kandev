"use client";

import { useEffect, useState } from "react";
import type { SyncProviderEntry } from "@/lib/types/workflow-sync";

// BUILT_IN_SYNC_PROVIDERS is the catalog fallback while the providers endpoint
// is unreadable: the two built-ins are always selectable, so a failed read
// degrades to the pre-catalog picker instead of an empty one.
const BUILT_IN_SYNC_PROVIDERS: SyncProviderEntry[] = [
  { id: "github", plugin_contributed: false },
  { id: "gitlab", plugin_contributed: false },
];

// useSyncProviderCatalog loads the sync provider catalog (built-ins plus
// plugin-contributed providers) each time the surface it feeds opens, so a
// plugin installed while the app runs appears without a reload. A failed or
// empty read keeps the built-in fallback; the next open retries.
export function useSyncProviderCatalog(
  fetchProviders: () => Promise<SyncProviderEntry[]>,
  enabled: boolean,
): SyncProviderEntry[] {
  const [providers, setProviders] = useState<SyncProviderEntry[]>(BUILT_IN_SYNC_PROVIDERS);

  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    fetchProviders()
      .then((entries) => {
        if (cancelled) return;
        setProviders(entries.length > 0 ? entries : BUILT_IN_SYNC_PROVIDERS);
      })
      .catch(() => {
        if (!cancelled) setProviders(BUILT_IN_SYNC_PROVIDERS);
      });
    return () => {
      cancelled = true;
    };
  }, [fetchProviders, enabled]);

  return providers;
}
