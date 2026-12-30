import { useEffect } from "react";
import { useAppStore } from "@/components/state-provider";

const REFRESH_MS = 5000;
const MAX_REFRESHES = 6;

/**
 * Rereads saved usage while an open view waits for its publication. Changed
 * amounts arrive as events, but the end of a backlog has no event of its own.
 */
export function usePendingUsageRefresh(waiting: boolean, refresh: () => unknown) {
  const connected = useAppStore((state) => state.connection.status) === "connected";
  useEffect(() => {
    if (!waiting || !connected) return;
    let refreshes = 0;
    const timer = setInterval(() => {
      void refresh();
      if (++refreshes >= MAX_REFRESHES) clearInterval(timer);
    }, REFRESH_MS);
    return () => clearInterval(timer);
  }, [connected, refresh, waiting]);
}
