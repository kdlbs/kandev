"use client";

import { useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useOptionalToast } from "@/components/toast-provider";
import { hasRecord } from "@/components/task/environment/environment-pending";
import { currentEnvironmentReload } from "@/lib/state/slices/ui/environment-reload";
import {
  currentAgentExecutionId,
  retryTaskEnvironmentFreshness,
} from "@/lib/state/task-environment-freshness";
import type {
  EnvironmentReloadOutcome,
  TaskEnvironmentPendingView,
} from "@/lib/types/task-environment";
import { getWebSocketClient } from "@/lib/ws/connection";
import { requestEnvironmentReload } from "@/lib/ws/task-environment";

const RELOAD_FAILED = "reload_failed"; // i18n-exempt: result code, not copy

export type EnvironmentReloadControl = {
  /** A verified pending change exists and the session can reload in place. */
  available: boolean;
  /** Why reload is unavailable for a verified pending change, when known. */
  unavailableReason?: string;
  reloading: boolean;
  disabled: boolean;
  failure?: EnvironmentReloadOutcome;
  reload: () => Promise<void>;
};

/** Offer reload only for a verified pending change in the current environment. */
export function environmentReloadOffer(
  pending: TaskEnvironmentPendingView | undefined,
  executionId: string | undefined,
): { available: boolean; unavailableReason?: string } {
  if (!pending || !hasRecord(pending) || pending.keys.length === 0 || !pending.reload) {
    return { available: false };
  }
  if (pending.reload.available && executionId) return { available: true };
  return { available: false, unavailableReason: pending.reload.reason ?? "not_running" };
}

/** Shares one reload request and its progress between the chat warning and the panel. */
export function useEnvironmentReload(
  sessionId: string | null | undefined,
): EnvironmentReloadControl {
  const { t } = useTranslation();
  const toast = useOptionalToast()?.toast;
  const store = useAppStoreApi();
  const [requesting, setRequesting] = useState(false);
  const session = useAppStore((state) =>
    sessionId ? state.taskSessions.items[sessionId] : undefined,
  );
  const executionId = useAppStore((state) =>
    sessionId ? currentAgentExecutionId(state, sessionId) : undefined,
  );
  const pending = useAppStore((state) =>
    sessionId ? state.environmentFreshnessBySession[sessionId] : undefined,
  );
  const outcome = useAppStore((state) =>
    sessionId
      ? currentEnvironmentReload(state.environmentReloadBySession[sessionId], executionId)
      : undefined,
  );
  const reloading = requesting || outcome?.state === "running";

  const reload = useCallback(async () => {
    if (!sessionId || !executionId) return;
    const { setEnvironmentReload } = store.getState();
    setRequesting(true);
    setEnvironmentReload(sessionId, { state: "running", executionId });
    try {
      const client = getWebSocketClient();
      // i18n-exempt: internal error, never shown
      if (!client) throw new Error("websocket unavailable");
      const result = await requestEnvironmentReload(client, sessionId, executionId);
      setEnvironmentReload(sessionId, result);
      if (result.state === "succeeded") toast?.({ description: t("task:envReloadSucceeded") });
    } catch {
      setEnvironmentReload(sessionId, { state: "failed", executionId, code: RELOAD_FAILED });
    } finally {
      setRequesting(false);
      void retryTaskEnvironmentFreshness(store, sessionId);
    }
  }, [executionId, sessionId, store, t, toast]);

  return {
    ...environmentReloadOffer(pending, executionId),
    reloading,
    disabled: reloading || session?.state !== "WAITING_FOR_INPUT",
    failure: outcome?.state === "failed" ? outcome : undefined,
    reload,
  };
}
