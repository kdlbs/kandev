"use client";

import { useEffect, useMemo, useState } from "react";
import {
  listLLMProxySecretHandles,
  type LLMProxySecretHandle,
} from "@/lib/api/domains/llm-proxy-api";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import {
  evaluateLLMProxyReferenceStatus,
  type LLMProxyBindingsDraft,
  type LLMProxyReferenceMetadata,
  type LLMProxyReferenceStatus,
} from "./llm-proxy-binding-draft";

type ReferenceScopes = {
  globalSecrets: boolean;
  secretWorkspaces: string[];
  handleWorkspaces: string[];
};

function referenceScopes(bindings: LLMProxyBindingsDraft): ReferenceScopes {
  const secretWorkspaces = new Set<string>();
  const handleWorkspaces = new Set<string>();
  let globalSecrets = false;
  for (const binding of Object.values(bindings)) {
    for (const credential of binding.credentials) {
      if (credential.source === "handle") {
        handleWorkspaces.add(credential.workspaceId);
      } else if (credential.workspaceId) {
        secretWorkspaces.add(credential.workspaceId);
      } else {
        globalSecrets = true;
      }
    }
  }
  return {
    globalSecrets,
    secretWorkspaces: [...secretWorkspaces].sort(),
    handleWorkspaces: [...handleWorkspaces].sort(),
  };
}

function bindingFingerprint(bindings: LLMProxyBindingsDraft): string {
  return JSON.stringify(bindings);
}

type AvailabilityOptions = {
  bindings: LLMProxyBindingsDraft;
  authEnabled: boolean;
  identityKey: string;
  enabled?: boolean;
};

/**
 * Loads metadata for saved references and marks confirmed missing handles or
 * secrets unavailable. Failed reads stay unknown so they never become a false
 * repair prompt.
 */
export function useLLMProxyReferenceAvailability({
  bindings,
  authEnabled,
  identityKey,
  enabled = true,
}: AvailabilityOptions) {
  const fingerprint = bindingFingerprint(bindings);
  const scopes = useMemo(() => referenceScopes(bindings), [fingerprint]);
  const contextKey = `${fingerprint}\u0000${identityKey}\u0000${authEnabled}`;
  const [loadedKey, setLoadedKey] = useState("");
  const [metadata, setMetadata] = useState<LLMProxyReferenceMetadata | null>(null);

  useEffect(() => {
    if (!enabled || !fingerprint || fingerprint === "{}") {
      setMetadata(null);
      setLoadedKey(contextKey);
      return;
    }
    const controller = new AbortController();
    const options = { cache: "no-store" as const, init: { signal: controller.signal } };
    const globalRead = scopes.globalSecrets
      ? listSecrets({ scope: "global", ...options })
      : Promise.resolve([]);
    const secretReads = scopes.secretWorkspaces.map((workspaceId) =>
      listSecrets({ scope: "workspace", workspaceId, ...options }).then(
        (items) => [workspaceId, items] as const,
      ),
    );
    const handleReads = scopes.handleWorkspaces.map((workspaceId) =>
      authEnabled
        ? listLLMProxySecretHandles(workspaceId, options).then(
            (items) => [workspaceId, items] as const,
          )
        : Promise.resolve([workspaceId, [] as LLMProxySecretHandle[]] as const),
    );

    Promise.allSettled([globalRead, ...secretReads, ...handleReads])
      .then((results) => {
        if (controller.signal.aborted) return;
        if (results.some((result) => result.status === "rejected")) return;
        const global = results[0];
        if (global.status !== "fulfilled") return;
        const workspaceSecretIds: Record<string, Set<string>> = {};
        const handlesByWorkspace: Record<string, LLMProxySecretHandle[]> = {};
        for (let index = 0; index < scopes.secretWorkspaces.length; index += 1) {
          const result = results[1 + index];
          if (result.status === "fulfilled") {
            const [workspaceId, items] = result.value as readonly [
              string,
              Awaited<ReturnType<typeof listSecrets>>,
            ];
            workspaceSecretIds[workspaceId] = new Set(
              items.filter((item) => item.owner_kind !== "workspace").map((item) => item.id),
            );
          }
        }
        const handleOffset = 1 + scopes.secretWorkspaces.length;
        for (let index = 0; index < scopes.handleWorkspaces.length; index += 1) {
          const result = results[handleOffset + index];
          if (result.status === "fulfilled") {
            const [workspaceId, items] = result.value as readonly [string, LLMProxySecretHandle[]];
            handlesByWorkspace[workspaceId] = items;
          }
        }
        setMetadata({
          globalSecretIds: new Set(
            global.value.filter((item) => item.owner_kind !== "workspace").map((item) => item.id),
          ),
          workspaceSecretIds,
          handlesByWorkspace,
        });
        setLoadedKey(contextKey);
      })
      .catch(() => undefined);

    return () => controller.abort();
  }, [authEnabled, contextKey, enabled, fingerprint, scopes, contextKey]);

  if (loadedKey !== contextKey || !metadata) return {};
  const statuses: Record<string, LLMProxyReferenceStatus> = evaluateLLMProxyReferenceStatus(
    bindings,
    metadata,
  );
  return statuses;
}
