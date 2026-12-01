"use client";

import { useEffect, useState } from "react";
import { listSecretUses } from "@/lib/api/domains/secrets-api";
import type { SecretUsage } from "@/lib/types/http-secrets";

/** Loads the newest uses of a Shared secret for the usage dialog. */
export function useSecretUsage(
  secretId: string | undefined,
  workspaceId: string | undefined,
  enabled: boolean,
) {
  const [uses, setUses] = useState<SecretUsage[] | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!enabled || !secretId || !workspaceId) {
      setUses(null);
      setFailed(false);
      return;
    }
    const controller = new AbortController();
    setUses(null);
    setFailed(false);
    listSecretUses(secretId, {
      workspaceId,
      cache: "no-store",
      init: { signal: controller.signal },
    })
      .then((result) => setUses(result))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setFailed(true);
      });
    return () => controller.abort();
  }, [enabled, secretId, workspaceId]);

  return { uses, failed };
}
