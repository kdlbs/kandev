"use client";

import {
  useEffect,
  useCallback,
  useState,
  useRef,
  type Dispatch,
  type SetStateAction,
} from "react";
import { useAppStore } from "@/components/state-provider";
import { getWebSocketClient } from "@/lib/ws/connection";
import {
  prFilesAuthorityScope,
  prFilesTransportScope,
  requestPRFilesFlight,
} from "@/lib/ws/pr-files-flight";
import { createDebugLogger } from "@/lib/debug/log";
import type { PRDiffFile } from "@/lib/types/github";
import { t } from "@/lib/i18n";

const debug = createDebugLogger("review:pr-diff");

type PRDiffView = {
  files: PRDiffFile[];
  loading: boolean;
  error: string | null;
};

export type KeyedPRDiffState = PRDiffView & {
  identityKey: string;
  hasResolved: boolean;
};

type PRDiffRequest = {
  host: string;
  workspaceId: string;
  owner: string;
  repo: string;
  prNumber: number;
  identityKey: string;
  revision: string | null;
  flightGeneration?: string;
};

// Deliberate refreshes are independent across every mounted consumer. An
// instance-local counter would let two first retries collide on "manual:1".
let manualRefreshSequence = 0;

const INITIAL_STATE: KeyedPRDiffState = {
  identityKey: "",
  hasResolved: false,
  files: [],
  loading: false,
  error: null,
};

export function resolvePRDiffView(state: KeyedPRDiffState, requestedIdentity: string): PRDiffView {
  if (state.identityKey === requestedIdentity) {
    return { files: state.files, loading: state.loading, error: state.error };
  }
  return { files: [], loading: requestedIdentity !== "", error: null };
}

async function fetchPRFiles(
  request: PRDiffRequest,
  setState: Dispatch<SetStateAction<KeyedPRDiffState>>,
  scope: string,
) {
  const { workspaceId, owner, repo, prNumber, identityKey, host, revision, flightGeneration } =
    request;
  const client = getWebSocketClient();
  setState((previous) => {
    const retainResolved = previous.identityKey === identityKey && previous.hasResolved;
    return {
      identityKey,
      hasResolved: retainResolved,
      files: retainResolved ? previous.files : [],
      loading: !retainResolved,
      error: null,
    };
  });
  if (!client) {
    setState((previous) => ({ ...previous, loading: false }));
    return;
  }
  debug("fetch.start", { owner, repo, prNumber });
  try {
    const response = await requestPRFilesFlight(client, scope, {
      workspaceId,
      expectedHost: host,
      owner,
      repo,
      prNumber,
      revision,
      generation: flightGeneration,
    });
    const files = response?.files ?? [];
    setState({
      identityKey,
      hasResolved: true,
      files,
      loading: false,
      error: null,
    });
    debug("fetch.success", { owner, repo, prNumber, fileCount: files.length });
  } catch (err) {
    const message = err instanceof Error ? err.message : t("github:failedToFetchPrFiles");
    setState((previous) => {
      if (previous.identityKey === identityKey && previous.hasResolved) {
        return { ...previous, loading: false, error: null };
      }
      return {
        identityKey,
        hasResolved: false,
        files: [],
        loading: false,
        error: message,
      };
    });
    debug("fetch.error", { owner, repo, prNumber, error: message });
  }
}

/**
 * Fetches the files changed in a pull request via WebSocket.
 * Returns structured diff data from the GitHub API with full unified diff patches.
 */
export function usePRDiff(
  owner: string | null,
  repo: string | null,
  prNumber: number | null,
  refreshKey?: string | null,
  host = "github.com",
) {
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const authority = useAppStore((s) => prFilesAuthorityScope(s));
  const transport = useAppStore((s) => prFilesTransportScope(s));
  const flightScope = `${authority}\u0000${transport}`;
  const connected = useAppStore((s) => s.connection.status === "connected");
  const [state, setState] = useState<KeyedPRDiffState>(INITIAL_STATE);
  const hasParams = !!workspaceId && !!owner && !!repo && !!prNumber;
  const identityKey = hasParams
    ? `${authority}/${workspaceId}/${host}/${owner}/${repo}/${prNumber}`
    : "";
  const requestKey = hasParams ? `${identityKey}/${refreshKey ?? ""}/${transport}` : "";
  const requestKeyRef = useRef<string>("");
  const requestIdRef = useRef(0);
  const latestRevisionRef = useRef<string | null>(refreshKey ?? null);
  const latestScopeRef = useRef(flightScope);
  latestRevisionRef.current = refreshKey ?? null;
  latestScopeRef.current = flightScope;

  const refresh = useCallback(() => {
    if (!connected || !workspaceId || !owner || !repo || !prNumber) return;
    const requestId = ++requestIdRef.current;
    const refreshGeneration = ++manualRefreshSequence;
    void fetchPRFiles(
      {
        workspaceId,
        owner,
        repo,
        prNumber,
        identityKey,
        host,
        revision: latestRevisionRef.current,
        flightGeneration: `manual:${refreshGeneration}`,
      },
      (next) => {
        if (requestId !== requestIdRef.current) return;
        setState(next);
      },
      latestScopeRef.current,
    );
  }, [connected, host, workspaceId, owner, repo, prNumber, identityKey]);

  useEffect(() => {
    if (requestKey === requestKeyRef.current) return;
    requestKeyRef.current = requestKey;
    if (!workspaceId || !owner || !repo || !prNumber) {
      requestIdRef.current++; // invalidate in-flight responses
      return;
    }
    if (!connected) {
      requestIdRef.current++; // clear publication rights before reconnecting
      return;
    }
    const requestId = ++requestIdRef.current;
    void fetchPRFiles(
      {
        workspaceId,
        owner,
        repo,
        prNumber,
        identityKey,
        host,
        revision: refreshKey ?? null,
      },
      (next) => {
        if (requestId !== requestIdRef.current) return;
        setState(next);
      },
      flightScope,
    );
  }, [
    workspaceId,
    owner,
    repo,
    prNumber,
    identityKey,
    requestKey,
    refreshKey,
    host,
    flightScope,
    connected,
  ]);

  return { ...resolvePRDiffView(state, identityKey), refresh };
}
