"use client";

import { useCallback, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { useToast } from "@/components/toast-provider";
import { dismissTaskInterruption } from "@/lib/api/domains/task-interruption-api";

const pendingDismissals = new Map<string, string>();
const taskDismissalListeners = new Map<string, Set<() => void>>();

function subscribeToTaskDismissal(taskId: string, listener: () => void): () => void {
  if (!taskId) return () => {};
  let listeners = taskDismissalListeners.get(taskId);
  if (!listeners) {
    listeners = new Set();
    taskDismissalListeners.set(taskId, listeners);
  }
  listeners.add(listener);
  return () => {
    listeners?.delete(listener);
    if (listeners?.size === 0) taskDismissalListeners.delete(taskId);
  };
}

function getPendingDismissal(taskId: string): string | null {
  return pendingDismissals.get(taskId) ?? null;
}

function setPendingDismissal(taskId: string, stamp: string | null): void {
  if (stamp) pendingDismissals.set(taskId, stamp);
  else pendingDismissals.delete(taskId);
  taskDismissalListeners.get(taskId)?.forEach((listener) => listener());
}

/** Sends the observed warning stamp without hiding the marker optimistically. */
export function useTaskInterruption(taskId: string) {
  const { toast } = useToast();
  const { t } = useTranslation();
  const subscribe = useCallback(
    (listener: () => void) => subscribeToTaskDismissal(taskId, listener),
    [taskId],
  );
  const getSnapshot = useCallback(() => getPendingDismissal(taskId), [taskId]);
  const pendingStamp = useSyncExternalStore(subscribe, getSnapshot, () => null);

  const dismiss = useCallback(
    async (stamp: string): Promise<void> => {
      if (!taskId || !stamp || getPendingDismissal(taskId) !== null) return;
      setPendingDismissal(taskId, stamp);
      try {
        await dismissTaskInterruption(taskId, stamp);
      } catch (error) {
        toast({
          title: t("task:failedToDismissInterruptionWarning"),
          description: error instanceof Error ? error.message : String(error),
          variant: "error",
        });
      } finally {
        if (getPendingDismissal(taskId) === stamp) setPendingDismissal(taskId, null);
      }
    },
    [taskId, t, toast],
  );

  return { dismiss, pendingStamp };
}
