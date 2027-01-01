"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { FileContentResponse } from "@/lib/types/backend";
import { getWebSocketClient } from "@/lib/ws/connection";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { requestFileContent } from "@/lib/ws/workspace-files";

export type WorkspaceFilePreviewErrorReason = "file_not_found";

export type WorkspaceFilePreviewState =
  | { kind: "idle" }
  | { kind: "loading" }
  | { kind: "error"; reason?: WorkspaceFilePreviewErrorReason }
  | { kind: "loaded"; response: FileContentResponse & { is_binary: boolean } };

function filePreviewError(error: unknown): WorkspaceFilePreviewState {
  if (error instanceof WebSocketRequestError && error.details?.reason === "file_not_found") {
    return { kind: "error", reason: "file_not_found" };
  }
  return { kind: "error" };
}

export function useWorkspaceFilePreview(
  sessionId: string | undefined,
  path: string,
  repo?: string,
) {
  const requestGeneration = useRef(0);
  const [state, setState] = useState<WorkspaceFilePreviewState>({ kind: "idle" });

  useEffect(() => {
    requestGeneration.current += 1;
    setState({ kind: "idle" });
    return () => {
      requestGeneration.current += 1;
    };
  }, [path, repo, sessionId]);

  const load = useCallback(async () => {
    const generation = (requestGeneration.current += 1);
    const client = getWebSocketClient();
    if (!client || !sessionId) {
      setState({ kind: "error" });
      return;
    }
    setState({ kind: "loading" });
    try {
      const response = await requestFileContent(client, sessionId, path, repo);
      if (requestGeneration.current === generation) setState({ kind: "loaded", response });
    } catch (error) {
      if (requestGeneration.current === generation) setState(filePreviewError(error));
    }
  }, [path, repo, sessionId]);

  return { load, state };
}
