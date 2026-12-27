import type { TaskSession } from "@/lib/types/http";
import { isConfirmedSessionRemoved } from "@/lib/state/session-removal";
import type { ConfirmedSessionRemovals } from "@/lib/state/session-removal";

type AuthoritativeSessionHydration = {
  taskSessions?: {
    items?: Readonly<Record<string, TaskSession>>;
    confirmedRemovals?: ConfirmedSessionRemovals;
  };
  taskSessionsByTask?: {
    itemsByTaskId?: Readonly<Record<string, TaskSession[]>>;
  };
};

/**
 * Resolve per-session authority from hydrated full session rows, excluding
 * client-confirmed removals and ignoring task loaded flags or supplied markers.
 */
export function authoritativeSessionIdsAfterHydration(
  hydration: AuthoritativeSessionHydration,
  base: Readonly<Record<string, true>> = {},
): Record<string, true> {
  const authoritative: Record<string, true> = { ...base };
  const removalState = {
    items: {},
    confirmedRemovals: hydration.taskSessions?.confirmedRemovals,
  };
  const addSession = (session: TaskSession) => {
    if (isConfirmedSessionRemoved(removalState, session.id)) {
      delete authoritative[session.id];
    } else {
      authoritative[session.id] = true;
    }
  };
  for (const session of Object.values(hydration.taskSessions?.items ?? {})) addSession(session);
  for (const sessions of Object.values(hydration.taskSessionsByTask?.itemsByTaskId ?? {})) {
    for (const session of sessions) addSession(session);
  }
  return authoritative;
}
