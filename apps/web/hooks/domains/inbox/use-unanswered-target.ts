import { useCallback, useEffect, useRef, useState } from "react";
import { listUnansweredClarifications } from "@/lib/api/domains/inbox-api";

export type UnansweredTargetInfo = {
  originalSessionTerminal: boolean;
  sendToTaskSessionId: string | null;
};

export type UnansweredTargetState =
  | { status: "idle" | "loading" | "error"; info: null }
  | { status: "ready"; info: UnansweredTargetInfo };

export function useUnansweredTarget(
  workspaceId: string | null,
  pendingId: string,
  enabled: boolean,
) {
  const [state, setState] = useState<UnansweredTargetState>({ status: "idle", info: null });
  const controllerRef = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    if (!enabled) return;
    if (!workspaceId) {
      setState({ status: "error", info: null });
      return;
    }
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    setState({ status: "loading", info: null });
    try {
      const page = await listUnansweredClarifications(workspaceId, {
        init: { signal: controller.signal },
      });
      if (controller.signal.aborted || controllerRef.current !== controller) return;
      const bundle = page.bundles.find((candidate) => candidate.pending_id === pendingId);
      if (!bundle) throw new Error("unanswered clarification was not found");
      setState({
        status: "ready",
        info: {
          originalSessionTerminal: bundle.original_session_terminal,
          sendToTaskSessionId: bundle.send_to_task_session_id,
        },
      });
    } catch {
      if (!controller.signal.aborted && controllerRef.current === controller) {
        setState({ status: "error", info: null });
      }
    }
  }, [enabled, pendingId, workspaceId]);

  useEffect(() => {
    if (enabled && state.status === "idle") void load();
  }, [enabled, load, state.status]);

  useEffect(
    () => () => {
      controllerRef.current?.abort();
      controllerRef.current = null;
    },
    [pendingId, workspaceId],
  );

  return { ...state, retry: load };
}
