"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useToast } from "@/components/toast-provider";
import { dismissTaskInterruption } from "@/lib/api/domains/task-interruption-api";

const inFlightDismissals = new Set<string>();

/** Sends the observed warning stamp without hiding the marker optimistically. */
export function useTaskInterruption() {
  const { toast } = useToast();
  const { t } = useTranslation();
  const mountedRef = useRef(true);
  const [pendingStamp, setPendingStamp] = useState<string | null>(null);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const dismiss = useCallback(
    async (taskId: string, stamp: string): Promise<void> => {
      const key = `${taskId}\u0000${stamp}`;
      if (!taskId || !stamp || inFlightDismissals.has(key)) return;
      inFlightDismissals.add(key);
      setPendingStamp(stamp);
      try {
        await dismissTaskInterruption(taskId, stamp);
      } catch (error) {
        toast({
          title: t("task:failedToDismissInterruptionWarning"),
          description: error instanceof Error ? error.message : String(error),
          variant: "error",
        });
      } finally {
        inFlightDismissals.delete(key);
        if (mountedRef.current) setPendingStamp(null);
      }
    },
    [t, toast],
  );

  return { dismiss, pendingStamp };
}
