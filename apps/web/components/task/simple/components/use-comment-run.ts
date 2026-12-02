import { useEffect, useState } from "react";
import { useRunLiveSync } from "@/app/office/agents/[id]/runs/[runId]/use-run-live-sync";
import { useAppStore } from "@/components/state-provider";
import { getRunDetail, type RunDetail, type RunEvent } from "@/lib/api/domains/office-runs-api";

const EMPTY_EVENTS: RunEvent[] = [];

// The caller keys this observer by run ID and mounts it only for the newest
// unresolved claim. Reconnects recover activity that arrived while offline.
export function useCommentRun(agentId: string, runId: string) {
  const connection = useAppStore((state) => state.connection.status);
  const [detail, setDetail] = useState<RunDetail>();
  const [detailFailed, setDetailFailed] = useState(false);
  const [detailAttempt, setDetailAttempt] = useState(0);

  useEffect(() => {
    if (connection !== "connected") return;
    const controller = new AbortController();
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
    return () => controller.abort();
  }, [agentId, connection, runId, detailAttempt]);

  const { events, status } = useRunLiveSync(
    runId,
    detail?.events ?? EMPTY_EVENTS,
    detail?.status ?? "claimed",
  );
  return {
    detail,
    detailFailed,
    events,
    status,
    retryDetails: () => {
      setDetailFailed(false);
      setDetailAttempt((attempt) => attempt + 1);
    },
    disconnected:
      connection === "disconnected" || connection === "error" || connection === "reconnecting",
  };
}
