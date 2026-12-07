"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type SetStateAction,
} from "react";
import { ApiError } from "@/lib/api/client";
import {
  createLLMProxySecretHandle,
  listLLMProxySecretHandles,
  revokeLLMProxySecretHandle,
  type CreateLLMProxySecretHandleRequest,
  type LLMProxySecretHandle,
} from "@/lib/api/domains/llm-proxy-api";

/** Localized error classes the handles UI distinguishes. */
export type LLMProxyHandlesError = "auth_required" | "forbidden" | "unavailable" | "failed" | null;

const MULTI_USER_REQUIRED_FRAGMENT = "multi-user authentication";

/** Maps a live request failure without forwarding raw server text to the UI. */
export function classifyLLMProxyHandlesError(error: unknown): LLMProxyHandlesError {
  if (!(error instanceof ApiError)) return "failed";
  if (error.status === 403) {
    return error.message.toLowerCase().includes(MULTI_USER_REQUIRED_FRAGMENT)
      ? "auth_required"
      : "forbidden";
  }
  if (error.status === 404) return "forbidden";
  if (error.status === 503) return "unavailable";
  return "failed";
}

type HandleListOptions = {
  workspaceId?: string;
  active: boolean;
  contextKey: string;
  reloadToken: number;
  setHandles: Dispatch<SetStateAction<LLMProxySecretHandle[]>>;
  setLoaded: Dispatch<SetStateAction<boolean>>;
  setLoading: Dispatch<SetStateAction<boolean>>;
  setError: Dispatch<SetStateAction<LLMProxyHandlesError>>;
  setListedKey: Dispatch<SetStateAction<string>>;
};

/** Loads one workspace's metadata and fences late responses by context. */
function useHandleList({
  workspaceId,
  active,
  contextKey,
  reloadToken,
  setHandles,
  setLoaded,
  setLoading,
  setError,
  setListedKey,
}: HandleListOptions) {
  const generation = useRef(0);

  useEffect(() => {
    generation.current += 1;
    const requestGeneration = generation.current;
    setHandles([]);
    setLoaded(false);
    setError(null);
    if (!active || !workspaceId) {
      setLoading(false);
      setListedKey(contextKey);
      return;
    }

    const controller = new AbortController();
    setLoading(true);
    listLLMProxySecretHandles(workspaceId, { init: { signal: controller.signal } })
      .then((items) => {
        if (generation.current !== requestGeneration) return;
        setHandles(items ?? []);
        setLoaded(true);
        setListedKey(contextKey);
      })
      .catch((failure: unknown) => {
        if (generation.current !== requestGeneration || controller.signal.aborted) return;
        setHandles([]);
        setLoaded(true);
        setError(classifyLLMProxyHandlesError(failure));
        setListedKey(contextKey);
      })
      .finally(() => {
        if (generation.current === requestGeneration) setLoading(false);
      });

    return () => controller.abort();
  }, [
    active,
    contextKey,
    reloadToken,
    setError,
    setHandles,
    setListedKey,
    setLoaded,
    setLoading,
    workspaceId,
  ]);
}

type UseLLMProxyHandlesOptions = {
  /** Workspace whose handle metadata is requested. Empty disables the read. */
  workspaceId?: string;
  /** Whether the live identity and scopes may read handle metadata. */
  enabled: boolean;
  /** Changes when the authenticated identity or auth mode changes. */
  identityKey: string;
};

/** Reconciles a failed revoke against the current authorized metadata. */
async function reconcileFailedRevoke(
  workspaceId: string,
  handleId: string,
  failure: unknown,
): Promise<LLMProxySecretHandle[] | null> {
  if (!(failure instanceof ApiError) || (failure.status !== 403 && failure.status !== 404)) {
    return null;
  }
  try {
    const items = await listLLMProxySecretHandles(workspaceId);
    if (!items.some((item) => item.id === handleId)) return items;
    return null;
  } catch {
    return null;
  }
}

/**
 * Loads metadata-only handles for one workspace and keeps late reads and
 * mutations fenced by workspace and identity. Values never enter this hook.
 */
type MutationOptions = {
  workspaceId?: string;
  contextKey: string;
  contextRef: { current: string };
  refresh: () => void;
  setHandles: Dispatch<SetStateAction<LLMProxySecretHandle[]>>;
  setLoaded: Dispatch<SetStateAction<boolean>>;
  setError: Dispatch<SetStateAction<LLMProxyHandlesError>>;
  setListedKey: Dispatch<SetStateAction<string>>;
};

function useHandleMutations({
  workspaceId,
  contextKey,
  contextRef,
  refresh,
  setHandles,
  setLoaded,
  setError,
  setListedKey,
}: MutationOptions) {
  const operationSequence = useRef(0);
  const [creating, setCreating] = useState<{ context: string; operation: number } | null>(null);
  const [revoking, setRevoking] = useState<{
    context: string;
    operation: number;
    handleId: string;
  } | null>(null);

  const create = useCallback(
    async (payload: CreateLLMProxySecretHandleRequest): Promise<LLMProxySecretHandle> => {
      if (!workspaceId) throw new Error("workspace is required");
      const requestContext = contextKey;
      const operation = operationSequence.current + 1;
      operationSequence.current = operation;
      setCreating({ context: requestContext, operation });
      try {
        const handle = await createLLMProxySecretHandle(workspaceId, payload);
        if (contextRef.current === requestContext) {
          setHandles((current) => [...current.filter((item) => item.id !== handle.id), handle]);
          setLoaded(true);
          setListedKey(requestContext);
          refresh();
        }
        return handle;
      } catch (failure) {
        if (contextRef.current === requestContext) refresh();
        throw failure;
      } finally {
        setCreating((current) => (current?.operation === operation ? null : current));
      }
    },
    [contextKey, contextRef, refresh, setHandles, setListedKey, setLoaded, workspaceId],
  );

  const revoke = useCallback(
    async (handleId: string): Promise<void> => {
      if (!workspaceId) throw new Error("workspace is required");
      const requestContext = contextKey;
      const operation = operationSequence.current + 1;
      operationSequence.current = operation;
      setRevoking({ context: requestContext, operation, handleId });
      try {
        await revokeLLMProxySecretHandle(workspaceId, handleId);
        if (contextRef.current === requestContext) {
          setHandles((current) => current.filter((item) => item.id !== handleId));
          refresh();
        }
      } catch (failure) {
        const reconciled = await reconcileFailedRevoke(workspaceId, handleId, failure);
        if (reconciled && contextRef.current === requestContext) {
          setHandles(reconciled);
          setLoaded(true);
          setError(null);
          setListedKey(requestContext);
          return;
        }
        throw failure;
      } finally {
        setRevoking((current) => (current?.operation === operation ? null : current));
      }
    },
    [contextKey, contextRef, refresh, setError, setHandles, setListedKey, setLoaded, workspaceId],
  );

  return { create, revoke, creating, revoking };
}

export function useLLMProxyHandles({
  workspaceId,
  enabled,
  identityKey,
}: UseLLMProxyHandlesOptions) {
  const contextKey = `${workspaceId ?? ""}\u0000${identityKey}`;
  const contextRef = useRef(contextKey);
  contextRef.current = contextKey;
  const [handles, setHandles] = useState<LLMProxySecretHandle[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<LLMProxyHandlesError>(null);
  const [listedKey, setListedKey] = useState(contextKey);
  const [reloadToken, setReloadToken] = useState(0);
  const active = enabled && Boolean(workspaceId);
  useHandleList({
    workspaceId,
    active,
    contextKey,
    reloadToken,
    setHandles,
    setLoaded,
    setLoading,
    setError,
    setListedKey,
  });
  const refresh = useCallback(() => setReloadToken((value) => value + 1), []);
  const mutations = useHandleMutations({
    workspaceId,
    contextKey,
    contextRef,
    refresh,
    setHandles,
    setLoaded,
    setError,
    setListedKey,
  });

  const current = listedKey === contextKey;
  return {
    handles: current ? handles : [],
    loaded: current && loaded,
    loading: current && loading,
    error: current ? error : null,
    refresh,
    create: mutations.create,
    revoke: mutations.revoke,
    creating: mutations.creating?.context === contextKey,
    revokingId: mutations.revoking?.context === contextKey ? mutations.revoking.handleId : null,
  };
}
