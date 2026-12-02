import { useEffect, useState } from "react";
import { useRunLiveSync } from "@/app/office/agents/[id]/runs/[runId]/use-run-live-sync";
import { useAppStore } from "@/components/state-provider";
import { getRunDetail, type RunDetail, type RunEvent } from "@/lib/api/domains/office-runs-api";

const EMPTY_EVENTS: RunEvent[] = [];

// The caller keys this observer by run ID and mounts it only for the newest
// unresolved claim. Reconnects recover activity that arrived while offline.
export function useCommentRun(taskId: string, agentId: string, runId: string) {
  const connection = useAppStore((state) => state.connection.status);
  const [detail, setDetail] = useState<RunDetail>();

  useEffect(() => {
    if (connection !== "connected") return;
    const controller = new AbortController();
    void getRunDetail(agentId, runId, { init: { signal: controller.signal } })
      .then((run) => {
        if (!controller.signal.aborted && run.id === runId && run.task_id === taskId) {
          setDetail(run);
        }
      })
      .catch(() => {
        // The comment's lifecycle is still available when detail cannot be read.
      });
    return () => controller.abort();
  }, [agentId, connection, runId, taskId]);

  const { events } = useRunLiveSync(
    runId,
    detail?.events ?? EMPTY_EVENTS,
    detail?.status ?? "claimed",
  );
  return {
    detail,
    events: detail ? events : EMPTY_EVENTS,
    disconnected:
      connection === "disconnected" || connection === "error" || connection === "reconnecting",
  };
}
