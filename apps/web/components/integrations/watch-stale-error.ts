"use client";

import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import { useToast } from "@/components/toast-provider";

/** Reports a failed watch save whose dialog opening was replaced or closed. */
export function useWatchStaleError(namespace: "jira" | "linear" | "sentry") {
  const { t } = useTranslation();
  const { toast } = useToast();
  return useCallback(
    (error: unknown) => {
      toast({
        description: t(`${namespace}:updateFailed`, { error: String(error) }),
        variant: "error",
      });
    },
    [namespace, t, toast],
  );
}
