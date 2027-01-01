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
  enabled: boolean | "background",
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
    receipt?: object;
    view?: BuiltinMCPSessionView;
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
      setLoaded({ key, view, receipt: refreshKey });
    } catch (error) {
      if (live())
        setLoaded((previous) => ({
          key,
          receipt: previous?.key === key ? previous.receipt : undefined,
          error,
          view:
            previous?.key === key && previous.view
              ? { ...previous.view, provider_available: false }
              : unavailableView(taskId, sessionId, workspaceId),
        }));
    }
  }, [enabled, key, taskId, sessionId, workspaceId, refreshKey]);
  useEffect(() => {
    void refresh();
    return () => {
      current.current.sequence += 1;
    };
  }, [refresh]);
  const latest = loaded?.key === key ? loaded : undefined;
  const awaitingReceipt = !!refreshKey && latest?.receipt !== refreshKey;
  // Never reuse a previous save's success, Retry authority or active catalog.
  const view = awaitingReceipt ? unavailableView(taskId, sessionId, workspaceId) : latest?.view;
  useApplicationPolling(enabled, view?.application, awaitingReceipt && !!latest?.error, refresh);
  return {
    owner: key,
    awaitingReceipt,
    view: enabled ? view : undefined,
    error: latest?.error,
    refresh,
  };
}

function unavailableView(
  taskId: string | null,
  sessionId: string | null,
  workspaceId: string,
): BuiltinMCPSessionView | undefined {
  if (!taskId || !sessionId) return undefined;
  return {
    task_id: taskId,
    session_id: sessionId,
    workspace_id: workspaceId,
    binding_state: "unknown",
    walkthrough_availability: "unknown",
    provider_available: false,
  };
}

function useApplicationPolling(
  enabled: boolean | "background",
  application: BuiltinMCPSessionView["application"],
  retryRead: boolean,
  refresh: () => Promise<void>,
) {
  useEffect(() => {
    if (
      !enabled ||
      application?.reason === "acceptance_unconfirmed" ||
      (!application && !retryRead) ||
      (application && ["applied", "failed", "superseded"].includes(application.stage)) ||
      (enabled === "background" &&
        application?.stage === "pending" &&
        [
          "unsupported_resume",
          "helper_update_required",
          "access_changed",
          "policy_changed",
        ].includes(application.reason ?? ""))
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
  }, [enabled, application?.stage, application?.reason, retryRead, refresh]);
}
