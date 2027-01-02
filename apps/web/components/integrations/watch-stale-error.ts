"use client";

import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { useToast } from "@/components/toast-provider";

/** Which request a watch dialog sent: editing sends an update. */
export function watchSaveOperation(watch: unknown): "create" | "update" {
  return watch ? "update" : "create";
}

/** Reports a failed watch save whose dialog opening was replaced or closed. */
export function useWatchStaleError(namespace: "jira" | "linear" | "sentry") {
  const { t } = useTranslation();
  const { toast } = useToast();
  return useCallback(
    (error: unknown, operation: "create" | "update" = "update") => {
      toast({
        description: t(`${namespace}:${operation}Failed`, { error: String(error) }),
        variant: "error",
      });
    },
    [namespace, t, toast],
  );
}
