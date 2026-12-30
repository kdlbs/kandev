"use client";

import { useEffect, useRef } from "react";

/**
 * Follows new output while auto-scroll is on. A hidden view has no height, so
 * its scroll is deferred until a ResizeObserver reports the scroller is visible.
 */
export function useOutputFollowing(displayOutput: string, autoScroll: boolean) {
  const outputEndRef = useRef<HTMLDivElement>(null);
  const outputScrollerRef = useRef<HTMLDivElement>(null);
  const hasMountedRef = useRef(false);
  const missedOutputRef = useRef(false);

  useEffect(() => {
    // Keep the complete command and status visible when the detail first opens;
    // later output updates may follow the live tail.
    if (!hasMountedRef.current) {
      hasMountedRef.current = true;
      return;
    }
    if (!autoScroll) return;
    const scroller = outputScrollerRef.current;
    if (!scroller) return;
    if (scroller.clientHeight <= 0) {
      missedOutputRef.current = true;
      return;
    }
    missedOutputRef.current = false;
    outputEndRef.current?.scrollIntoView({ behavior: "instant" });
  }, [displayOutput, autoScroll]);

  useEffect(() => {
    missedOutputRef.current = false;
    const scroller = outputScrollerRef.current;
    if (!autoScroll || !scroller || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => {
      if (!missedOutputRef.current || scroller.clientHeight <= 0) return;
      missedOutputRef.current = false;
      outputEndRef.current?.scrollIntoView({ behavior: "instant" });
    });
    observer.observe(scroller);
    return () => {
      observer.disconnect();
      missedOutputRef.current = false;
    };
  }, [autoScroll]);

  return { outputEndRef, outputScrollerRef };
}
