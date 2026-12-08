"use client";

import { useEffect, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listSecretUses } from "@/lib/api/domains/secrets-api";
import type { SecretUsage } from "@/lib/types/http-secrets";

/** Loads the newest uses of a Shared secret for the usage dialog. */
export function useSecretUsage(
  secretId: string | undefined,
  workspaceId: string | undefined,
  enabled: boolean,
) {
  const auth = useAppStore((state) => state.auth);
  const key = enabled ? JSON.stringify([secretId, workspaceId, auth]) : "";
  const [result, setResult] = useState({
    key: "",
    uses: null as SecretUsage[] | null,
    failed: false,
  });
  useEffect(() => {
    setResult({ key, uses: null, failed: false });
    if (!enabled || !secretId) return;
    const controller = new AbortController();
    listSecretUses(secretId, {
      workspaceId,
      cache: "no-store",
      init: { signal: controller.signal },
    })
      .then((uses) => {
        if (!controller.signal.aborted) setResult({ key, uses, failed: false });
      })
      .catch(() => {
        if (!controller.signal.aborted) setResult({ key, uses: null, failed: true });
      });
    return () => controller.abort();
  }, [enabled, secretId, workspaceId, key]);
  return {
    uses: result.key === key ? result.uses : null,
    failed: result.key === key && result.failed,
  };
}
