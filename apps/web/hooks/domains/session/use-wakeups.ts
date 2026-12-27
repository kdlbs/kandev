import { useCallback, useEffect, useRef, useState } from "react";
import { executeBackgroundAction } from "@/lib/api/domains/background-work-api";

export type WakeupOwner = {
  sessionId: string;
  stopId: string;
  refresh?: readonly unknown[] | string;
};

export function useWakeups({ sessionId, stopId, refresh }: WakeupOwner) {
  const [mode, setMode] = useState<"available" | "paused" | "none">();
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const revision = useRef(0);
  const confirmed = useRef(stopId);
  const changing = useRef(false);
  const request = useCallback(
    async (data: "inspect" | "paused" | "enabled") => {
      if (changing.current) return;
      const seq = ++revision.current;
      const change = data !== "inspect";
      if (change) {
        changing.current = true;
        setPending(true);
        setFailed(false);
      }
      try {
        const reply = await executeBackgroundAction(sessionId, {
          work_id: sessionId,
          run_id: change ? confirmed.current : stopId,
          action: "wakeups",
          data,
        });
        if (seq !== revision.current) return;
        if (reply.run_id) confirmed.current = reply.run_id;
        if (reply.success && reply.wakeups) {
          setMode(reply.wakeups);
          setFailed(false);
        } else if (change || confirmed.current !== stopId) setFailed(true);
      } catch {
        if (change && seq === revision.current) setFailed(true);
      } finally {
        if (change) {
          changing.current = false;
          setPending(false);
        }
      }
    },
    [sessionId, stopId],
  );
  useEffect(() => {
    const inspect = () => {
      if (!document.hidden) void request("inspect");
    };
    inspect();
    window.addEventListener("focus", inspect);
    return () => window.removeEventListener("focus", inspect);
  }, [request, refresh]);
  // Schedules can expire without a workload update. Once the provider
  // reports exhaustion, rely on focus, reconnect and workload updates.
  useEffect(() => {
    if (mode === "none") return;
    const timer = window.setInterval(() => {
      if (!document.hidden) void request("inspect");
    }, 15000);
    return () => window.clearInterval(timer);
  }, [mode, request]);
  return { mode, pending, failed, apply: () => request(mode === "paused" ? "enabled" : "paused") };
}
