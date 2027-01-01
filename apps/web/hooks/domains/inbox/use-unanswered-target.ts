import { useCallback, useEffect, useRef, useState } from "react";
import { listUnansweredClarifications } from "@/lib/api/domains/inbox-api";
import type { UnansweredClarificationBundle } from "@/lib/types/clarification-inbox";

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
  const scope = `${workspaceId ?? ""}|${pendingId}`;
  const [entry, setEntry] = useState<{ scope: string; state: UnansweredTargetState }>(() => ({
    scope,
    state: { status: "idle", info: null },
  }));
  const state: UnansweredTargetState =
    entry.scope === scope ? entry.state : { status: "idle", info: null };
  const controllerRef = useRef<AbortController | null>(null);

  const load = useCallback(async () => {
    if (!enabled) return;
    if (!workspaceId) {
      setEntry({ scope, state: { status: "error", info: null } });
      return;
    }
    controllerRef.current?.abort();
    const controller = new AbortController();
    controllerRef.current = controller;
    setEntry({ scope, state: { status: "loading", info: null } });
    try {
      let cursor: string | undefined;
      let bundle: UnansweredClarificationBundle | undefined;
      do {
        const page = await listUnansweredClarifications(
          workspaceId,
          { init: { signal: controller.signal } },
          cursor,
        );
        if (controller.signal.aborted || controllerRef.current !== controller) return;
        bundle = page.bundles.find((candidate) => candidate.pending_id === pendingId);
        cursor = page.next_cursor;
      } while (!bundle && cursor);
      if (!bundle) throw new Error("unanswered clarification was not found");
      setEntry({
        scope,
        state: {
          status: "ready",
          info: {
            originalSessionTerminal: bundle.original_session_terminal,
            sendToTaskSessionId: bundle.send_to_task_session_id,
          },
        },
      });
    } catch {
      if (!controller.signal.aborted && controllerRef.current === controller) {
        setEntry({ scope, state: { status: "error", info: null } });
      }
    }
  }, [enabled, pendingId, scope, workspaceId]);

  useEffect(() => {
    if (enabled && state.status === "idle") void load();
  }, [enabled, load, scope, state.status]);

  useEffect(
    () => () => {
      controllerRef.current?.abort();
      controllerRef.current = null;
    },
    [scope],
  );

  return { ...state, retry: load };
}
