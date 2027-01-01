"use client";

import { useCallback, useRef } from "react";

/**
 * Tracks the newest refresh promise so timer ticks can reuse an in-flight read.
 * Explicit refresh calls always start a new read and supersede the tracked one.
 */
export function useInFlightRefresh(refresh: () => Promise<void>) {
  const inFlightRef = useRef<Promise<void> | null>(null);
  const trackedRefresh = useCallback((): Promise<void> => {
    const request = refresh();
    inFlightRef.current = request;
    const clear = () => {
      if (inFlightRef.current === request) inFlightRef.current = null;
    };
    void request.then(clear, clear);
    return request;
  }, [refresh]);
  const refreshIfIdle = useCallback(
    () => inFlightRef.current ?? trackedRefresh(),
    [trackedRefresh],
  );
  return { refresh: trackedRefresh, refreshIfIdle };
}
