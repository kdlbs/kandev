import type { Session } from "./chat-card-session";

const STATE_RETRY_DELAYS_MS = [1_000, 2_000, 5_000, 15_000] as const;

export function clearFetchRetry(session: Session): void {
  if (session.fetchRetryTimer !== null) {
    clearTimeout(session.fetchRetryTimer);
    session.fetchRetryTimer = null;
  }
  session.fetchRetryAttempt = 0;
}

export function scheduleFetchRetry(
  session: Session,
  isCurrent: () => boolean,
  refresh: () => void,
): void {
  if (!isCurrent() || !session.connected || session.fetchRetryTimer !== null) return;
  const delay =
    STATE_RETRY_DELAYS_MS[Math.min(session.fetchRetryAttempt, STATE_RETRY_DELAYS_MS.length - 1)];
  session.fetchRetryAttempt += 1;
  session.fetchRetryTimer = setTimeout(() => {
    session.fetchRetryTimer = null;
    if (isCurrent() && session.connected) refresh();
  }, delay);
}
