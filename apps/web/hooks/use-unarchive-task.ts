"use client";

import { useCallback, useSyncExternalStore } from "react";
import { unarchiveTask } from "@/lib/api";
import { ApiError } from "@/lib/api/client";
import { useToast } from "@/components/toast-provider";
import { t } from "@/lib/i18n";
import { unarchiveToastPayload } from "@/lib/tasks/unarchive-feedback";

type UnarchiveSettled = (taskId: string, isActive: boolean) => void;

let pendingTaskIds: ReadonlySet<string> = new Set();
const pendingRequests = new Map<string, Promise<boolean>>();
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function getPendingTaskIds() {
  return pendingTaskIds;
}

function setTaskPending(taskId: string, pending: boolean) {
  if (pendingTaskIds.has(taskId) === pending) return;
  const next = new Set(pendingTaskIds);
  if (pending) next.add(taskId);
  else next.delete(taskId);
  pendingTaskIds = next;
  for (const listener of listeners) listener();
}

function unarchiveErrorDescription(error: unknown) {
  if (error instanceof ApiError) {
    if (error.errorCode === "archive_cleanup_in_progress") {
      return t("tasks:unarchiveCleanupInProgress");
    }
    if (error.errorCode === "unarchive_not_restored") {
      return t("tasks:unarchiveNotRestored");
    }
  }
  return error instanceof Error ? error.message : t("common:unknownError");
}

export function useUnarchiveTask() {
  const { toast } = useToast();
  const pendingIds = useSyncExternalStore(subscribe, getPendingTaskIds, getPendingTaskIds);

  const unarchive = useCallback(
    async (taskId: string, onSettled?: UnarchiveSettled) => {
      let request = pendingRequests.get(taskId);
      if (!request) {
        setTaskPending(taskId, true);
        request = (async () => {
          try {
            const result = await unarchiveTask(taskId);
            const isActive =
              result.already_active === true || result.unarchived_ids?.includes(taskId) === true;
            if (!result.success || !isActive) {
              toast({
                title: t("tasks:failedToUnarchiveTask"),
                description: t("tasks:unarchiveNotRestored"),
                variant: "error",
              });
              return false;
            }
            toast(unarchiveToastPayload(result));
            return true;
          } catch (error) {
            toast({
              title: t("tasks:failedToUnarchiveTask"),
              description: unarchiveErrorDescription(error),
              variant: "error",
            });
            return false;
          } finally {
            setTaskPending(taskId, false);
            pendingRequests.delete(taskId);
          }
        })();
        pendingRequests.set(taskId, request);
      }

      const isActive = await request;
      onSettled?.(taskId, isActive);
      return isActive;
    },
    [toast],
  );

  return { pendingTaskIds: pendingIds, unarchive };
}
