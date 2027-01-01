"use client";

import { subscribeAutomationRunRecorded } from "@/lib/automation-run-recorded";
import { AUTOMATION_EVENT_DEBOUNCE_MS } from "./automation-event-debounce";
import { useDebouncedAutomationEvent } from "./use-debounced-automation-event";

/** Runs recorded together, such as one GitHub poll, share one refresh. */
export const AUTOMATION_RUN_RECORDED_DEBOUNCE_MS = AUTOMATION_EVENT_DEBOUNCE_MS;

/**
 * Re-run `refresh` when a run is recorded in `workspaceId`, optionally only
 * for `automationId`. The run pages otherwise poll only while a run is open,
 * so a run recorded while nothing was open would stay hidden until a reload.
 */
export function useAutomationRunRecorded(
  workspaceId: string | undefined,
  automationId: string | undefined,
  refresh: () => void,
): void {
  useDebouncedAutomationEvent(subscribeAutomationRunRecorded, workspaceId, automationId, refresh);
}
