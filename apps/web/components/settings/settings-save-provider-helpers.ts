import { useEffect } from "react";

import type { NavigationIntent } from "@/lib/routing/navigation-guard";
import type { SettingsSaveStatus } from "./settings-floating-save";

export function useSettingsBeforeUnloadGuard(enabled: boolean) {
  useEffect(() => {
    if (!enabled) return;
    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", handleBeforeUnload);
    return () => window.removeEventListener("beforeunload", handleBeforeUnload);
  }, [enabled]);
}

export function settlePendingNavigation(
  pendingNavigationRef: { current: NavigationIntent | null },
  setPendingNavigation: (intent: NavigationIntent | null) => void,
) {
  const intent = pendingNavigationRef.current;
  pendingNavigationRef.current = null;
  setPendingNavigation(null);
  intent?.proceed();
}

export function saveCompletionStatus(
  failedIds: Set<string>,
  hasNewerChanges: boolean,
): SettingsSaveStatus {
  if (failedIds.size > 0) return "error";
  return hasNewerChanges ? "dirty" : "saved";
}

export function errorMessageFromUnknown(error: unknown): string | undefined {
  return error instanceof Error && error.message ? error.message : undefined;
}
