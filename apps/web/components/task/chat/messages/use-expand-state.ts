import { useState, useCallback, useContext } from "react";

import { CompactHistory } from "./activity-disclosure";
import { TranscriptInspectionContext } from "../chat-motion";
/**
 * Manages expandable row state for tool message components.
 * Handles manual override, auto-expand behavior, and status-based reset.
 *
 * Uses React's "store previous value in state" pattern to reset manual state
 * when status changes, avoiding ref mutation during render.
 *
 * @param status - Current tool status (used to reset manual state on status change)
 * @param autoExpanded - Whether the row should be auto-expanded (e.g. when running)
 */
export function useExpandState(status: string | undefined, autoExpanded: boolean) {
  const compact = useContext(CompactHistory);
  const inspect = useContext(TranscriptInspectionContext);
  const [manualExpandState, setManualExpandState] = useState<boolean | null>(null);
  const [prevStatus, setPrevStatus] = useState(status);

  // Reset manual state when status changes (allows auto-expand behavior to resume)
  // This uses React's recommended pattern for deriving state from props changes.
  if (!compact && prevStatus !== status) {
    setPrevStatus(status);
    if (manualExpandState !== null) {
      setManualExpandState(null);
    }
  }

  const isExpanded = manualExpandState ?? (!compact && autoExpanded);

  const handleToggle = useCallback(() => {
    if (compact) inspect?.();
    setManualExpandState(!isExpanded);
  }, [compact, inspect, isExpanded]);

  return { isExpanded, handleToggle };
}
