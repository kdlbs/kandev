import { useCallback, useEffect, useRef, useState } from "react";
import { executeBackgroundAction } from "@/lib/api/domains/background-work-api";
import type { WakeupHoldProjection } from "@/lib/background-work/wakeup-hold";

export type WakeupHoldAction = "allow" | "resume";
type ActionFailure = "failed" | "uncertain";

export function useWakeupHoldAction(
  sessionId: string,
  hold: WakeupHoldProjection,
): {
  pending: boolean;
  failure: ActionFailure | null;
  apply: (action: WakeupHoldAction) => Promise<void>;
} {
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<ActionFailure | null>(null);
  const changing = useRef(false);
  const requestGeneration = useRef(0);

  useEffect(() => {
    requestGeneration.current += 1;
    changing.current = false;
    setPending(false);
    setFailure(null);
    return () => {
      requestGeneration.current += 1;
      changing.current = false;
    };
  }, [sessionId, hold.revision, hold.state]);

  const apply = useCallback(
    async (action: WakeupHoldAction) => {
      if (changing.current) return;
      changing.current = true;
      const requestId = ++requestGeneration.current;
      setPending(true);
      setFailure(null);
      try {
        const reply = await executeBackgroundAction(sessionId, {
          work_id: sessionId,
          run_id: hold.revision,
          action: "wakeups",
          data: action,
        });
        if (requestId !== requestGeneration.current) return;
        if (!reply.success) setFailure(reply.uncertain ? "uncertain" : "failed");
      } catch {
        if (requestId === requestGeneration.current) setFailure("failed");
      } finally {
        if (requestId === requestGeneration.current) {
          changing.current = false;
          setPending(false);
        }
      }
    },
    [hold.revision, sessionId],
  );

  return { pending, failure, apply };
}
