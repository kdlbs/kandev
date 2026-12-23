"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStoreApi } from "@/components/state-provider";
import { useOptionalToast } from "@/components/toast-provider";
import { retryTaskEnvironmentFreshness } from "@/lib/state/task-environment-freshness";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestTaskEnvironmentKeep } from "@/lib/ws/task-environment";

/**
 * Keeps the old environment values for the session's current settings
 * revision, or brings the warning back. The choice is published locally at
 * once, then the shared freshness query confirms it.
 */
export function useKeepOldValues(sessionId: string | null) {
  const store = useAppStoreApi();
  const toast = useOptionalToast()?.toast;
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);

  const setKept = useCallback(
    async (keep: boolean) => {
      const client = getWebSocketClient();
      const view = sessionId
        ? store.getState().environmentFreshnessBySession[sessionId]
        : undefined;
      if (!sessionId || !client || !view?.revision) return;
      setSaving(true);
      try {
        await requestTaskEnvironmentKeep(client, sessionId, view.revision, keep);
        const current = store.getState().environmentFreshnessBySession[sessionId];
        if (current?.revision === view.revision) {
          store.getState().setEnvironmentFreshness(sessionId, { ...current, kept: keep });
        }
      } catch {
        toast?.({ description: t("task:envKeepFailed") });
      } finally {
        setSaving(false);
        void retryTaskEnvironmentFreshness(store, sessionId);
      }
    },
    [sessionId, store, t, toast],
  );

  return {
    saving,
    keep: useCallback(() => setKept(true), [setKept]),
    restore: useCallback(() => setKept(false), [setKept]),
  };
}
