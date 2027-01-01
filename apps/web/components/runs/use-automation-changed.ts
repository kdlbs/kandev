"use client";

import { subscribeAutomationChanged } from "@/lib/automation-changed";
import { AUTOMATION_EVENT_DEBOUNCE_MS } from "./automation-event-debounce";
import { useDebouncedAutomationEvent } from "./use-debounced-automation-event";

/** Changes committed together share one refresh, on the same cadence as run events. */
export const AUTOMATION_CHANGED_DEBOUNCE_MS = AUTOMATION_EVENT_DEBOUNCE_MS;

/**
 * Re-run `refresh` when an automation changes in `workspaceId`, optionally only
 * for `automationId`. Definitions and run history otherwise wait for the next
 * timer, and an idle surface has no timer.
 */
export function useAutomationChanged(
  workspaceId: string | undefined,
  automationId: string | undefined,
  refresh: () => void,
): void {
  useDebouncedAutomationEvent(subscribeAutomationChanged, workspaceId, automationId, refresh);
}
