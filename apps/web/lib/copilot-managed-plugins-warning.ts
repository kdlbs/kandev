import { parseTurnTimestamp } from "@/lib/state/slices/session/turn-actions";

const WARNING_ID_SUFFIX = ":copilot-managed-plugins-warning";

/** Stable frontend-only row id for one session's Copilot plugin warning. */
export function copilotManagedPluginsWarningMessageId(sessionId: string): string {
  return `${sessionId}${WARNING_ID_SUFFIX}`;
}

export function isCopilotManagedPluginsWarningMessageId(id: string): boolean {
  return id.endsWith(WARNING_ID_SUFFIX);
}

/** Keep the earliest committed warning timestamp across live and hydrated state. */
export function mergeCopilotManagedPluginsWarningAt(
  existing: string | undefined,
  incoming: string | undefined,
): string | undefined {
  if (!incoming) return existing;
  if (!existing) return incoming;
  const existingTime = parseTurnTimestamp(existing);
  const incomingTime = parseTurnTimestamp(incoming);
  if (existingTime === null) return incoming;
  if (incomingTime === null) return existing;
  return incomingTime < existingTime ? incoming : existing;
}
