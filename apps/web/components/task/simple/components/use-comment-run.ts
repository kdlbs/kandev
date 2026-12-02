import { useCallback, useEffect, useRef, useState } from "react";
import { useRunLiveSync } from "@/app/office/agents/[id]/runs/[runId]/use-run-live-sync";
import { useAppStore } from "@/components/state-provider";
import { getRunDetail, type RunDetail, type RunEvent } from "@/lib/api/domains/office-runs-api";
import type { TaskRunStatus } from "@/app/office/tasks/[id]/types";

const EMPTY_EVENTS: RunEvent[] = [];

// The caller keys this observer by run ID and mounts it only for the newest
// unresolved claim. Reconnects recover activity that arrived while offline.
export function useCommentRun(agentId: string, runId: string, status: TaskRunStatus) {
  const connection = useAppStore((state) => state.connection.status);
  const [detail, setDetail] = useState<RunDetail>();
  const [detailFailed, setDetailFailed] = useState(false);
  const detailRequestRef = useRef<AbortController | null>(null);

  const fetchDetails = useCallback(() => {
    detailRequestRef.current?.abort();
    const controller = new AbortController();
    detailRequestRef.current = controller;
    setDetailFailed(false);
    void getRunDetail(agentId, runId, { init: { signal: controller.signal } })
      .then((run) => {
        if (controller.signal.aborted) return;
        if (run.id !== runId) {
          setDetailFailed(true);
          return;
        }
        setDetail(run);
        setDetailFailed(false);
      })
      .catch(() => {
        if (!controller.signal.aborted) setDetailFailed(true);
      });
  }, [agentId, runId]);

  const { events } = useRunLiveSync(
    runId,
    detail?.events ?? EMPTY_EVENTS,
    detail?.status ?? status,
    { onSubscriptionReady: fetchDetails },
  );

  useEffect(() => () => detailRequestRef.current?.abort(), []);

  return {
    detail,
    detailFailed,
    events,
    status,
    retryDetails: () => {
      fetchDetails();
    },
    disconnected:
      connection === "disconnected" || connection === "error" || connection === "reconnecting",
  };
}
