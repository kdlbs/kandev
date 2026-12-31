import { useEffect, useMemo, useState } from "react";
import { parseStrictRfc3339Timestamp } from "@/lib/utils/strict-timestamp";

export type MetricFreshnessObservation = {
  timestamp?: string | null;
  intervalSeconds?: number | null;
};

export function useMetricsFreshnessClock(observations: readonly MetricFreshnessObservation[]) {
  const observationKey = JSON.stringify(
    observations.map(({ timestamp, intervalSeconds }) => [
      timestamp ?? null,
      intervalSeconds ?? null,
    ]),
  );
  const [now, setNow] = useState(Date.now());
  // State lags a render behind: without this, a reading newer than the last tick
  // looks like it comes from the future and is rejected for that render.
  const receivedAt = useMemo(() => Date.now(), [observationKey]);

  useEffect(() => {
    setNow(Date.now());
    const samples = JSON.parse(observationKey) as Array<[string | null, number | null]>;
    let timer: number | undefined;

    const scheduleNextExpiry = () => {
      const currentTime = Date.now();
      const nextExpiry = samples.reduce((next, [timestamp, intervalSeconds]) => {
        if (!timestamp || !intervalSeconds || intervalSeconds <= 0) return next;
        const parsed = parseStrictRfc3339Timestamp(timestamp);
        if (parsed === null) return next;
        const expiresAt = Number(parsed / BigInt(1_000_000)) + intervalSeconds * 2000;
        return expiresAt > currentTime ? Math.min(next, expiresAt) : next;
      }, Number.POSITIVE_INFINITY);

      if (!Number.isFinite(nextExpiry)) return;
      timer = window.setTimeout(
        () => {
          setNow(Date.now());
          scheduleNextExpiry();
        },
        Math.max(0, nextExpiry - currentTime) + 1,
      );
    };

    scheduleNextExpiry();
    return () => {
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [observationKey]);

  return Math.max(now, receivedAt);
}
