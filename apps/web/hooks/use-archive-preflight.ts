import { useEffect, useMemo, useState } from "react";
import { getTaskArchivePreflight, type TaskArchivePreflightResponse } from "@/lib/api";

export type ArchivePreflightResult =
  | { status: "idle" | "loading" | "error" }
  | { status: "resolved"; data: TaskArchivePreflightResponse };

type ArchivePreflightState = {
  requestKey: object;
  result: ArchivePreflightResult;
};

export function useArchivePreflight(enabled: boolean, taskId?: string): ArchivePreflightResult {
  const requestKey = useMemo(() => ({}), [enabled, taskId]);
  const [state, setState] = useState<ArchivePreflightState>({
    requestKey,
    result: { status: "idle" },
  });

  useEffect(() => {
    if (!enabled || !taskId) {
      setState({ requestKey, result: { status: "idle" } });
      return;
    }

    let cancelled = false;
    setState({ requestKey, result: { status: "loading" } });
    void getTaskArchivePreflight(taskId)
      .then((data) => {
        if (!cancelled) setState({ requestKey, result: { status: "resolved", data } });
      })
      .catch(() => {
        if (!cancelled) setState({ requestKey, result: { status: "error" } });
      });

    return () => {
      cancelled = true;
    };
  }, [enabled, requestKey, taskId]);

  if (!enabled || !taskId) return { status: "idle" };
  return state.requestKey === requestKey ? state.result : { status: "loading" };
}
