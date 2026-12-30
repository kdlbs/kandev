"use client";

import { useEffect, useRef } from "react";
import { AUTOMATION_EVENT_DEBOUNCE_MS } from "./automation-event-debounce";

type AutomationEventRef = {
  workspace_id: string;
  automation_id: string;
};

/** Subscribes to a workspace-scoped automation channel with a shared trailing debounce. */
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
    const unsubscribe = subscribe((event) => {
      if (event.workspace_id !== workspaceId) return;
      if (automationId && event.automation_id !== automationId) return;
      if (timer) clearTimeout(timer);
      timer = setTimeout(() => refreshRef.current(), AUTOMATION_EVENT_DEBOUNCE_MS);
    });
    return () => {
      unsubscribe();
      if (timer) clearTimeout(timer);
    };
  }, [automationId, subscribe, workspaceId]);
}
