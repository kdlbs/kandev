import type { AutomationChangedPayload } from "@/lib/types/automation";

type Listener = (change: AutomationChangedPayload) => void;

const listeners = new Set<Listener>();

/** Announces a committed automation change in the active workspace. */
export function emitAutomationChanged(change: AutomationChangedPayload): void {
  for (const listener of [...listeners]) listener(change);
}

export function subscribeAutomationChanged(listener: Listener): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
