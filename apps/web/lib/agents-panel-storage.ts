import { getSessionStorage, removeSessionStorage, setSessionStorage } from "@/lib/local-storage";

// Agents panel automatic presence + user closure (sessionStorage, per session).
const AGENTS_PANEL_AUTO_SESSION_KEY = "kandev.agents-panel.auto-session";
const AGENTS_PANEL_CLOSED_PREFIX = "kandev.agents-panel.closed.";

/** The session for which the Agents panel was automatically added, if any. */
export function getAgentsPanelAutoSession(): string | null {
  return getSessionStorage<string | null>(AGENTS_PANEL_AUTO_SESSION_KEY, null);
}

/** Record that the Agents panel was automatically added for this session. */
export function setAgentsPanelAutoSession(sessionId: string): void {
  setSessionStorage(AGENTS_PANEL_AUTO_SESSION_KEY, sessionId);
}

/** Clear automatic Agents panel presence (user-opened or removed). */
export function clearAgentsPanelAutoSession(): void {
  removeSessionStorage(AGENTS_PANEL_AUTO_SESSION_KEY);
}

/** Whether the user closed the Agents panel for this session. */
export function wasAgentsPanelClosedByUser(sessionId: string): boolean {
  return getSessionStorage<boolean>(`${AGENTS_PANEL_CLOSED_PREFIX}${sessionId}`, false);
}

/** Remember that the user closed the Agents panel for this session. */
export function markAgentsPanelClosedByUser(sessionId: string): void {
  setSessionStorage(`${AGENTS_PANEL_CLOSED_PREFIX}${sessionId}`, true);
}

/** Forget the user's Agents panel closure for this session. */
export function clearAgentsPanelClosedByUser(sessionId: string): void {
  removeSessionStorage(`${AGENTS_PANEL_CLOSED_PREFIX}${sessionId}`);
}

/** Forget Agents panel state for sessions whose task was removed. */
export function clearAgentsPanelStorage(sessionIds: readonly string[]): void {
  const autoSessionId = getAgentsPanelAutoSession();
  if (autoSessionId && sessionIds.includes(autoSessionId)) clearAgentsPanelAutoSession();
  for (const sessionId of sessionIds) clearAgentsPanelClosedByUser(sessionId);
}
