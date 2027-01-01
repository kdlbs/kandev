"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ApiError } from "@/lib/api/client";
import {
  fetchLLMProxyCatalog,
  type LLMProxyCatalog,
  type LLMProxyCatalogLimits,
  type LLMProxyRoute,
  type LLMProxyAdapter,
} from "@/lib/api/domains/llm-proxy-api";

export const DEFAULT_LLM_PROXY_CATALOG_LIMITS: LLMProxyCatalogLimits = {
  max_agents: 16,
  max_routes_per_agent: 16,
  max_config_bytes: 8192,
};

/** Load state for route and adapter discovery. */
export type LLMProxyCatalogLoadState = "idle" | "loading" | "ready" | "unavailable" | "failed";

function readArray<T>(value: unknown): T[] {
  return Array.isArray(value) ? (value as T[]) : [];
}

/** Normalizes older backend responses so callers never index missing arrays. */
export function normalizeLLMProxyCatalog(value?: Partial<LLMProxyCatalog> | null): LLMProxyCatalog {
  return {
    routes: readArray<LLMProxyRoute>(value?.routes),
    adapters: readArray<LLMProxyAdapter>(value?.adapters),
    limits: value?.limits ?? DEFAULT_LLM_PROXY_CATALOG_LIMITS,
  };
}

type UseLLMProxyCatalogOptions = {
  enabled?: boolean;
  initialCatalog?: LLMProxyCatalog;
};

function initialState(
  enabled: boolean,
  initialCatalog?: LLMProxyCatalog,
): LLMProxyCatalogLoadState {
  if (initialCatalog) return "ready";
  return enabled ? "loading" : "idle";
}

/**
 * Loads the live route and adapter catalog. A failed discovery is recoverable:
 * callers keep their legacy credential controls and can retry.
 */
export function useLLMProxyCatalog({
  enabled = true,
  initialCatalog,
}: UseLLMProxyCatalogOptions = {}) {
  const [catalog, setCatalog] = useState<LLMProxyCatalog | null>(
    initialCatalog ? normalizeLLMProxyCatalog(initialCatalog) : null,
  );
  const [state, setState] = useState<LLMProxyCatalogLoadState>(() =>
    initialState(enabled, initialCatalog),
  );
  const [reloadToken, setReloadToken] = useState(0);
  const generation = useRef(0);

  useEffect(() => {
    if (!enabled) {
      generation.current += 1;
      setState("idle");
      return;
    }
    const requestGeneration = generation.current + 1;
    generation.current = requestGeneration;
    const controller = new AbortController();
    setState((current) => (current === "ready" ? current : "loading"));
    fetchLLMProxyCatalog({ init: { signal: controller.signal } })
      .then((response) => {
        if (generation.current !== requestGeneration) return;
        setCatalog(normalizeLLMProxyCatalog(response));
        setState("ready");
      })
      .catch((failure: unknown) => {
        if (generation.current !== requestGeneration || controller.signal.aborted) return;
        setCatalog(null);
        setState(
          failure instanceof ApiError && (failure.status === 404 || failure.status === 503)
            ? "unavailable"
            : "failed",
        );
      });
    return () => controller.abort();
  }, [enabled, reloadToken]);

  const retry = useCallback(() => setReloadToken((value) => value + 1), []);

  return {
    catalog,
    state,
    loading: state === "loading",
    loaded: state === "ready",
    error: state === "unavailable" || state === "failed" ? state : null,
    retry,
  };
}
