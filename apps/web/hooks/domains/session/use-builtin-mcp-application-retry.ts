import { useRef, useState } from "react";
import { retryBuiltinMCPApplication } from "@/lib/api/domains/builtin-mcp-api";
import type { BuiltinMCPSessionView } from "@/lib/types/builtin-mcp";

export function useBuiltinMCPApplicationRetry(
  context: { view?: BuiltinMCPSessionView; refresh: () => void } | null,
) {
  const view = context?.view;
  const application = view?.application;
  const owner = JSON.stringify([
    view?.workspace_id,
    view?.task_id,
    view?.session_id,
    view?.execution_id,
    application?.request_id,
  ]);
  const currentOwner = useRef(owner);
  currentOwner.current = owner;
  const [action, setAction] = useState({ owner: "", pending: false, error: false });
  const pending = action.owner === owner && action.pending;
  const failed = action.owner === owner && action.error;
  const retry = async () => {
    if (!context || !view || !application) return;
    setAction({ owner, pending: true, error: false });
    try {
      await retryBuiltinMCPApplication(
        view.session_id,
        application.request_id,
        application.row_version,
      );
      if (currentOwner.current === owner) context.refresh();
    } catch {
      if (currentOwner.current === owner) {
        setAction({ owner, pending: false, error: true });
        context.refresh();
      }
      return;
    }
    if (currentOwner.current === owner) setAction({ owner, pending: false, error: false });
  };
  return { pending, failed, retry };
}
