import { useCallback, useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { getBuiltinMCPSession } from "@/lib/api/domains/builtin-mcp-api";
import type { BuiltinMCPSessionView } from "@/lib/types/builtin-mcp";
import { getBackendConfig } from "@/lib/config";

/**
 * Load and refresh MCP evidence only for the current workspace, task, and session owner.
 */
export function useBuiltinMCPSession(
  taskId: string | null,
  sessionId: string | null,
  workspaceId: string,
  enabled: boolean,
  refreshKey?: object,
) {
  const history = useAppStore((state) =>
    sessionId ? state.sessionMcpStatus.bySessionId[sessionId] : undefined,
  );
  const auth = useAppStore((state) =>
    JSON.stringify([state.auth.mode, state.auth.authenticated, state.auth.user?.id]),
  );
  const key = JSON.stringify([
    taskId,
    sessionId,
    workspaceId,
    auth,
    getBackendConfig().apiBaseUrl,
    history?.current.execution_id,
    history?.current.attachment_attempt_id,
  ]);
  const current = useRef({ key, sequence: 0 });
  if (current.current.key !== key) current.current = { key, sequence: 0 };
  const [loaded, setLoaded] = useState<{
    key: string;
    view?: BuiltinMCPSessionView;
    application?: BuiltinMCPSessionView["application"];
    error?: unknown;
  }>();
  const refresh = useCallback(async () => {
    if (!enabled || !taskId || !sessionId) return;
    const captured = current.current;
    const sequence = ++captured.sequence;
    const live = () => current.current === captured && captured.sequence === sequence;
    try {
      const view = await getBuiltinMCPSession(sessionId);
      if (!live()) return;
      if (
        view.task_id !== taskId ||
        view.session_id !== sessionId ||
        view.workspace_id !== workspaceId
      )
        return;
      setLoaded({ key, view, application: view.application });
    } catch (error) {
      if (live())
        setLoaded((previous) => ({
          key,
          error,
          view: {
            ...(previous?.key === key && previous.view
              ? previous.view
              : {
                  task_id: taskId,
                  session_id: sessionId,
                  workspace_id: workspaceId,
                  binding_state: "unknown" as const,
                  walkthrough_availability: "unknown" as const,
                }),
            provider_available: false,
          },
          application: previous?.key === key ? previous.application : undefined,
        }));
    }
  }, [enabled, key, taskId, sessionId, workspaceId, refreshKey]);
  useEffect(() => {
    void refresh();
    return () => {
      current.current.sequence += 1;
    };
  }, [refresh]);
  useApplicationPolling(
    enabled,
    loaded?.key === key ? loaded.application : undefined,
    key,
    refresh,
  );
  return {
    view: enabled && loaded?.key === key ? loaded.view : undefined,
    error: loaded?.key === key ? loaded.error : undefined,
    refresh,
  };
}

function useApplicationPolling(
  enabled: boolean,
  application: BuiltinMCPSessionView["application"],
  key: string,
  refresh: () => Promise<void>,
) {
  useEffect(() => {
    if (
      !enabled ||
      application?.reason === "acceptance_unconfirmed" ||
      !application?.stage ||
      ["applied", "failed", "superseded"].includes(application.stage)
    )
      return;
    let busy = false;
    const poll = async () => {
      if (busy || document.visibilityState === "hidden") return;
      busy = true;
      try {
        await refresh();
      } finally {
        busy = false;
      }
    };
    const timer = setInterval(() => {
      void poll();
    }, 2000);
    const foreground = () => {
      if (document.visibilityState === "visible") void poll();
    };
    document.addEventListener("visibilitychange", foreground);
    return () => {
      clearInterval(timer);
      document.removeEventListener("visibilitychange", foreground);
    };
  }, [enabled, application?.stage, application?.reason, key, refresh]);
}
