"use client";

import { useEffect, useRef } from "react";
import {
  AUTOMATION_EVENT_DEBOUNCE_MS,
  AUTOMATION_EVENT_MAX_WAIT_MS,
} from "./automation-event-debounce";

type AutomationEventRef = {
  workspace_id: string;
  automation_id: string;
};

/**
 * Subscribes to a workspace-scoped automation channel. A burst refreshes once,
 * after a trailing debounce, and never later than the max wait from its first event.
 */
export function useDebouncedAutomationEvent<T extends AutomationEventRef>(
  subscribe: (listener: (event: T) => void) => () => void,
  workspaceId: string | undefined,
  automationId: string | undefined,
  refresh: () => void,
): void {
  const refreshRef = useRef(refresh);
  refreshRef.current = refresh;

  useEffect(() => {
    if (!workspaceId) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let maxTimer: ReturnType<typeof setTimeout> | undefined;
    const clear = () => {
      if (timer) clearTimeout(timer);
      if (maxTimer) clearTimeout(maxTimer);
      timer = undefined;
      maxTimer = undefined;
    };
    const fire = () => {
      clear();
      refreshRef.current();
    };
    const unsubscribe = subscribe((event) => {
      if (event.workspace_id !== workspaceId) return;
      if (automationId && event.automation_id !== automationId) return;
      if (timer) clearTimeout(timer);
      timer = setTimeout(fire, AUTOMATION_EVENT_DEBOUNCE_MS);
      if (!maxTimer) maxTimer = setTimeout(fire, AUTOMATION_EVENT_MAX_WAIT_MS);
    });
    return () => {
      unsubscribe();
      clear();
    };
  }, [automationId, subscribe, workspaceId]);
}
